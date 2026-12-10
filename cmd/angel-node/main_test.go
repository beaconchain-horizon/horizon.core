package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
)

func TestHashValidatorUsesCanonicalHZBLK1(t *testing.T) {
	oldRole := role
	role = "Hash"
	t.Cleanup(func() { role = oldRole })
	p := ConsensusPayload{BlockNumber: 7, PrevHash: strings.Repeat("a", 64), MerkleRoot: strings.Repeat("b", 64), Timestamp: 1793473000}
	canonical := fmt.Sprintf("HZBLK1|%d|%s|%s|%d", p.BlockNumber, p.PrevHash, p.MerkleRoot, p.Timestamp)
	digest := sha256.Sum256([]byte(canonical))
	p.BlockHash = hex.EncodeToString(digest[:])
	if vote := evaluate(p); vote.Vote != "ACCEPT" { t.Fatalf("canonical HZBLK1 hash rejected: %+v", vote) }
}

func TestHashValidatorRejectsLegacyHashFormula(t *testing.T) {
	oldRole := role
	role = "Hash"
	t.Cleanup(func() { role = oldRole })
	p := ConsensusPayload{BlockNumber: 7, PrevHash: strings.Repeat("a", 64), MerkleRoot: strings.Repeat("b", 64), Timestamp: 1793473000}
	legacy := sha256.Sum256([]byte(p.PrevHash + p.MerkleRoot + fmt.Sprintf("%d", p.Timestamp) + fmt.Sprintf("%d", p.TxCount)))
	p.BlockHash = hex.EncodeToString(legacy[:])
	if vote := evaluate(p); vote.Vote != "REJECT" { t.Fatalf("legacy hash unexpectedly accepted: %+v", vote) }
}

func TestNodeRolePortIsPinned(t *testing.T) {
	if expectedNodePort("Merkle") != "9001" || expectedNodePort("User") != "9007" { t.Fatal("consensus role/port map changed unexpectedly") }
	if expectedNodePort("AgentGuardian") != "" { t.Fatal("AgentGuardian must remain outside the seven voting nodes") }
}

func TestConsensusEndpointRequiresPOST(t *testing.T) {
	oldRole := role
	role = "Hash"
	t.Cleanup(func() { role = oldRole })
	recorder := httptest.NewRecorder()
	handleConsensus(recorder, httptest.NewRequest(http.MethodGet, "/consensus", nil))
	if recorder.Code != http.StatusMethodNotAllowed { t.Fatalf("GET /consensus status=%d, want %d", recorder.Code, http.StatusMethodNotAllowed) }
}

func TestNodeRejectsHighSSignatures(t *testing.T) {
	raw := make([]byte, 64)
	raw[31], raw[63] = 1, 1
	if !isCanonicalLowS(raw) { t.Fatal("valid low-S sample rejected") }
	n := secp256k1.S256().Params().N
	highS := new(big.Int).Sub(n, big.NewInt(1))
	highS.FillBytes(raw[32:])
	if isCanonicalLowS(raw) { t.Fatal("high-S signature accepted") }
}
