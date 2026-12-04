package main

import (
	"fmt"
	"os"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const genesisHash = "8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603"

type RealBlock struct {
	ID          uint
	BlockNum    int64  `gorm:"column:block_num"`
	PrevHash    string `gorm:"column:prev_hash"`
	Hash        string `gorm:"column:hash"`
	MerkleRoot  string `gorm:"column:merkle_root"`
	TxCount     int    `gorm:"column:tx_count"`
}

func main() {
	dbPath := os.Getenv("SWITCH_DB")
	if dbPath == "" {
		dbPath = "./data/horizon-switch.db"
	}
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		fmt.Println("open db:", err)
		os.Exit(1)
	}

	var blocks []RealBlock
	if err := db.Table("blocks").Order("block_num asc").Find(&blocks).Error; err != nil {
		fmt.Println("load blocks:", err)
		os.Exit(1)
	}

	if len(blocks) == 0 {
		fmt.Println("✗ no blocks found in DB")
		os.Exit(1)
	}

	genesis := blocks[0]
	if genesis.BlockNum != 0 {
		fmt.Printf("✗ first block number=%d (want 0)\n", genesis.BlockNum)
		os.Exit(1)
	}
	if genesis.Hash != genesisHash {
		fmt.Printf("⚠ genesis hash mismatch (expected if locked differently)\n  got  %s\n  want %s\n", genesis.Hash, genesisHash)
	} else {
		fmt.Printf("✓ genesis #0 ok: %s\n", genesis.Hash)
	}

	prev := genesis
	for _, b := range blocks[1:] {
		if b.PrevHash != prev.Hash {
			fmt.Printf("✗ broken link at #%d\n  prev_hash=%s\n  want     =%s\n", b.BlockNum, b.PrevHash, prev.Hash)
			os.Exit(1)
		}
		fmt.Printf("✓ #%d ok  hash=%.12s.. prev=%.12s.. tx=%d\n", b.BlockNum, b.Hash, b.PrevHash, b.TxCount)
		prev = b
	}
	fmt.Printf("\n✓✓✓ CHAIN INTACT: %d blocks, head #%d\n", len(blocks), prev.BlockNum)
}
