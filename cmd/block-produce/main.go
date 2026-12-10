package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"horizon-core/internal/chain"
)

type License struct {
	LicenseID  string `json:"license_id"`
	UserID     string `json:"user_id"`
	Status     string `json:"status"`
	Volume     int    `json:"volume"`
	ECDSASig   string `json:"ecdsa_signature"`
	WOTSSig    string `json:"wots_signature"`
	WOTSPubKey string `json:"wots_pubkey"`
}

type BlockPayload struct {
	MerkleRoot string    `json:"merkle_root"`
	Licenses   []License `json:"licenses"`
}

func main() {
	fmt.Fprintln(os.Stderr, "DISABLED: standalone block producer bypasses the canonical seven-validator and AgentGuardian path")
	os.Exit(1)
	licensesFile := flag.String("file", "licenses.json", "Path to licenses JSON file")
	flag.Parse()

	dbPath := os.Getenv("SWITCH_DB")
	if dbPath == "" {
		dbPath = "./horizon-dev.db"
	}
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		fmt.Println("open db:", err)
		os.Exit(1)
	}

	latest, err := chain.LatestBlock(db)
	if err != nil || latest == nil {
		fmt.Println("latest block:", err)
		os.Exit(2)
	}
	fmt.Printf("head: block #%d hash=%s\n", latest.Number, latest.BlockHash)

	// Read licenses
	var licenses []License
	data, err := os.ReadFile(*licensesFile)
	if err != nil {
		fmt.Println("error reading licenses file:", err)
		os.Exit(1)
	}
	if err := json.Unmarshal(data, &licenses); err != nil {
		fmt.Println("error parsing licenses JSON:", err)
		os.Exit(1)
	}

	// Compute Merkle Root (Simplified SHA256 for the batch)
	licensesData, _ := json.Marshal(licenses)
	hash := sha256.Sum256(licensesData)
	merkleRoot := hex.EncodeToString(hash[:])

	// Create Payload
	payloadStruct := BlockPayload{
		MerkleRoot: merkleRoot,
		Licenses:   licenses,
	}
	payloadBytes, _ := json.Marshal(payloadStruct)

	tx := chain.PendingTx{
		TxID:      fmt.Sprintf("license-batch-%d", latest.Number+1),
		TxType:    "license_batch",
		Payload:   string(payloadBytes),
		Signature: "",
		PublicKey: "",
	}

	blk, err := chain.AppendBlock(db, []chain.PendingTx{tx})
	if err != nil {
		fmt.Println("append:", err)
		os.Exit(5)
	}

	fmt.Printf("✓✓✓ block #%d appended with %d licenses\n", blk.Number, len(licenses))
	fmt.Printf("  hash      = %s\n", blk.BlockHash)
	fmt.Printf("  prev_hash = %s\n", blk.PreviousHash)
	fmt.Printf("  merkle    = %s\n", merkleRoot)
}
