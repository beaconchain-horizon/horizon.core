package main

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"testing"

	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
)

func signGuardianTestDigest(t *testing.T, key *secp256k1.PrivateKey, digest []byte) string {
	t.Helper()
	ecdsaKey := key.ToECDSA()
	r, s, err := ecdsa.Sign(rand.Reader, ecdsaKey, digest)
	if err != nil {
		t.Fatalf("sign digest: %v", err)
	}
	halfOrder := new(big.Int).Rsh(new(big.Int).Set(ecdsaKey.Params().N), 1)
	if s.Cmp(halfOrder) > 0 {
		s.Sub(ecdsaKey.Params().N, s)
	}
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	s.FillBytes(raw[32:])
	return hex.EncodeToString(raw)
}

func makeGuardianTestPayload(t *testing.T) (P, *secp256k1.PublicKey) {
	t.Helper()
	key, err := secp256k1.GeneratePrivateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	lic := GuardianLicense{
		LicenseID: "LIC-TEST-1", UserID: "user-1", ProductID: "horizon-core",
		Volume: 10, Duration: 365, IssuedAt: 1700000000, ExpiresAt: 1731536000,
		Status: "pending", LicenseType: "test", MerkleRoot: strings.Repeat("b", 64),
	}
	canonical := licenseSigningPayload{
		LicenseID: lic.LicenseID, UserID: lic.UserID, ProductID: lic.ProductID,
		Volume: lic.Volume, LicenseType: lic.LicenseType, Duration: lic.Duration,
		MerkleRoot: lic.MerkleRoot, WOTSPubKey: lic.WOTSPubKey,
		IssuedAt: lic.IssuedAt, ExpiresAt: lic.ExpiresAt, HardwareID: lic.HardwareID,
	}
	canonicalBytes, _ := json.Marshal(canonical)
	licenseDigest := sha256.Sum256(canonicalBytes)
	lic.Signature = signGuardianTestDigest(t, key, licenseDigest[:])
	licenseHash, err := guardianLicenseHash(lic)
	if err != nil {
		t.Fatalf("license commitment: %v", err)
	}
	tx := GuardianTx{
		TxID: "tx-test-1", From: "system", To: lic.UserID,
		LicenseID: lic.LicenseID, LicenseHash: licenseHash,
		Type: "license.issue", Payload: "{}",
	}
	txBytes, _ := json.Marshal(tx)
	leaf := sha256.Sum256(txBytes)
	p := P{
		BlockNumber: 2, PrevHash: strings.Repeat("a", 64), Timestamp: 1700000100,
		TxCount: 1, MerkleType: "binary", SignerAddr: "test-authority",
		Txs: []GuardianTx{tx}, Licenses: []GuardianLicense{lic},
	}
	p.MerkleRoot = guardianBinaryRoot([][]byte{leaf[:]})
	canonicalMessage := fmt.Sprintf("HZBLK1|%d|%s|%s|%d", p.BlockNumber, p.PrevHash, p.MerkleRoot, p.Timestamp)
	blockDigest := sha256.Sum256([]byte(canonicalMessage))
	p.BlockHash = hex.EncodeToString(blockDigest[:])
	p.Signature = signGuardianTestDigest(t, key, blockDigest[:])
	return p, key.PubKey()
}

func TestGuardianAcceptsValidCryptographicEnvelope(t *testing.T) {
	p, pub := makeGuardianTestPayload(t)
	if err := verifyGuardianPayloadWithPubKey(p, pub); err != nil {
		t.Fatalf("valid payload rejected: %v", err)
	}
}

func TestGuardianRejectsTamperedMerkleAndBlockHash(t *testing.T) {
	p, pub := makeGuardianTestPayload(t)
	p.Txs[0].Payload = "tampered"
	if err := verifyGuardianPayloadWithPubKey(p, pub); err == nil || !strings.Contains(err.Error(), "Merkle root mismatch") {
		t.Fatalf("expected Merkle rejection, got %v", err)
	}

	p, pub = makeGuardianTestPayload(t)
	p.BlockHash = strings.Repeat("0", 64)
	if err := verifyGuardianPayloadWithPubKey(p, pub); err == nil || !strings.Contains(err.Error(), "block hash mismatch") {
		t.Fatalf("expected block-hash rejection, got %v", err)
	}
}

func TestGuardianRejectsTamperedBlockAndLicenseSignatures(t *testing.T) {
	p, pub := makeGuardianTestPayload(t)
	p.Signature = strings.Repeat("0", 128)
	if err := verifyGuardianPayloadWithPubKey(p, pub); err == nil || !strings.Contains(err.Error(), "block ECDSA signature invalid") {
		t.Fatalf("expected block-signature rejection, got %v", err)
	}

	p, pub = makeGuardianTestPayload(t)
	p.Licenses[0].Signature = strings.Repeat("0", 128)
	if err := verifyGuardianPayloadWithPubKey(p, pub); err == nil || !strings.Contains(err.Error(), "license ECDSA signature invalid") {
		t.Fatalf("expected license-signature rejection, got %v", err)
	}
}

func TestGuardianRejectsLicenseCommitmentMismatchAndWOTSEnvelope(t *testing.T) {
	p, pub := makeGuardianTestPayload(t)
	p.Txs[0].LicenseHash = strings.Repeat("0", 64)
	if err := verifyGuardianPayloadWithPubKey(p, pub); err == nil || !strings.Contains(err.Error(), "license commitment mismatch") {
		t.Fatalf("expected license commitment rejection, got %v", err)
	}

	p, pub = makeGuardianTestPayload(t)
	p.Licenses[0].WOTSPubKey = "partial"
	if err := verifyGuardianPayloadWithPubKey(p, pub); err == nil || !strings.Contains(err.Error(), "WOTS+") {
		t.Fatalf("expected quarantined WOTS rejection, got %v", err)
	}
}

func TestGuardianRejectsWrongAuthorityKey(t *testing.T) {
	p, _ := makeGuardianTestPayload(t)
	other, err := secp256k1.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyGuardianPayloadWithPubKey(p, other.PubKey()); err == nil {
		t.Fatal("expected wrong authority key rejection")
	}
}

func TestGuardianRejectsHighSSignature(t *testing.T) {
	p, pub := makeGuardianTestPayload(t)
	raw, err := hex.DecodeString(p.Signature)
	if err != nil { t.Fatal(err) }
	order := secp256k1.S256().Params().N
	s := new(big.Int).SetBytes(raw[32:])
	s.Sub(order, s)
	s.FillBytes(raw[32:])
	p.Signature = hex.EncodeToString(raw)
	if err := verifyGuardianPayloadWithPubKey(p, pub); err == nil { t.Fatal("high-S block signature unexpectedly accepted") }
}
