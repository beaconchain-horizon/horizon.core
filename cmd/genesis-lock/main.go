package main

import (
	"fmt"
	"os"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const (
	genesisHx  = "8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603"
	pubkeyHx   = "04cf6aaaba8e7a6fddde63a2e2588553dc95503d2de6b2a5c78f4a30a0b91b0aca4d28d06fc1ccbaf730abe1dcda7c29726dab18008353b521c9253c04b1641214"
	compactSig = "afac005b7f7565fe69ca9d58dabdf0a3914fce0854ee05f214d788e9e478b02f7c82a05b35d1456b605a128e4074ed9d3c4e55932cc7b368516c0681d236face"
)

func main() {
	dbPath := os.Getenv("SWITCH_DB")
	if dbPath == "" { dbPath = "./data/horizon-switch.db" }

	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil { fmt.Println("db:", err); os.Exit(1) }

	var count int64
	db.Table("blocks").Where("block_num = 0").Count(&count)
	
	if count == 0 {
		ts := time.Now()
		err = db.Table("blocks").Create(map[string]interface{}{
			"block_num":     0,
			"prev_hash":     "0000000000000000000000000000000000000000000000000000000000000000",
			"hash":          genesisHx,
			"merkle_root":   genesisHx,
			"merkle_algo":   "genesis",
			"tx_count":      0,
			"timestamp":     ts,
			"signature":     compactSig,
			"signer_addr":   pubkeyHx,
		}).Error
		if err != nil {
			fmt.Println("insert genesis failed:", err)
			os.Exit(1)
		}
		fmt.Println("✓ genesis block created in:", dbPath)
	} else {
		fmt.Println("✓ genesis already exists in:", dbPath)
	}
}
