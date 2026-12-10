package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"

	horizoncrypto "horizon-core/internal/crypto"
)

const (
	lockedGenesisChainID = "horizon-core-v1.4"
	lockedGenesisHash = "8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603"
	lockedAuthorityPublicKey = "04cf6aaaba8e7a6fddde63a2e2588553dc95503d2de6b2a5c78f4a30a0b91b0aca4d28d06fc1ccbaf730abe1dcda7c29726dab18008353b521c9253c04b1641214"
	lockedGenesisTimestamp = "2026-10-31T18:43:01.8552524Z"
	lockedGenesisAt = "2026-11-03T04:15:32Z"
	zeroHash = "0000000000000000000000000000000000000000000000000000000000000000"
)

type genesisDocument struct {
	AuthorityPubKey string `json:"authority_pub_key"`
	AuthoritySig string `json:"authority_sig"`
	ChainID string `json:"chain_id"`
	GenesisHash string `json:"genesis_hash"`
	GenesisNumber int64 `json:"genesis_number"`
	LockedAt string `json:"locked_at"`
	MerkleRoot string `json:"merkle_root"`
	MerkleType string `json:"merkle_type"`
	PreviousHash string `json:"previous_hash"`
	Timestamp string `json:"timestamp"`
	TxCount int `json:"tx_count"`
}

func verifyGenesis(data []byte) error {
	var g genesisDocument
	if err := json.Unmarshal(data, &g); err != nil {
		return fmt.Errorf("decode Genesis JSON: %w", err)
	}
	if g.ChainID != lockedGenesisChainID {
		return fmt.Errorf("Genesis chain_id mismatch: got %q, want %q", g.ChainID, lockedGenesisChainID)
	}
	if g.GenesisHash != lockedGenesisHash || g.MerkleRoot != lockedGenesisHash {
		return fmt.Errorf("Genesis hash or Merkle root differs from locked reference")
	}
	if g.AuthorityPubKey != lockedAuthorityPublicKey {
		return fmt.Errorf("Genesis Authority public key differs from pinned trust anchor")
	}
	if g.GenesisNumber != 0 || g.PreviousHash != zeroHash || g.TxCount != 0 ||
		g.MerkleType != "genesis" || g.Timestamp != lockedGenesisTimestamp || g.LockedAt != lockedGenesisAt {
		return fmt.Errorf("Genesis header fields differ from locked reference")
	}
	hashBytes, err := hex.DecodeString(g.GenesisHash)
	if err != nil || len(hashBytes) != 32 {
		return fmt.Errorf("invalid locked Genesis hash encoding")
	}
	sigBytes, err := hex.DecodeString(g.AuthoritySig)
	if err != nil || len(sigBytes) != horizoncrypto.Secp256k1SignatureSize {
		return fmt.Errorf("Genesis authority_sig must be exactly 64-byte raw R||S hex")
	}
	pub, err := horizoncrypto.Secp256k1PublicKeyFromHex(g.AuthorityPubKey)
	if err != nil {
		return fmt.Errorf("parse pinned Authority public key: %w", err)
	}
	if !horizoncrypto.VerifyHashRS(pub, hashBytes, sigBytes) {
		return fmt.Errorf("Genesis raw R||S signature verification failed")
	}
	return nil
}

func main() {
	path := os.Getenv("HORIZON_GENESIS_FILE")
	if path == "" {
		path = "GENESIS.json"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Genesis file read failed (%s): %v\n", path, err)
		os.Exit(1)
	}
	if err := verifyGenesis(data); err != nil {
		fmt.Fprintln(os.Stderr, "✗ INVALID —", err)
		os.Exit(2)
	}
	fmt.Printf("✓ VALID — locked %s Genesis, Authority signature verified from %s\n", lockedGenesisChainID, path)
	fmt.Println("Genesis hash:", lockedGenesisHash)
	fmt.Println("Signature format: raw 64-byte R||S (file-backed)")
}
