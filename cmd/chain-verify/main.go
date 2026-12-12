package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const lockedGenesisHash = "8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603"

type blockRow struct {
	Number int64
	Prev   string
	Hash   string
}

func columns(ctx context.Context, db *sql.DB, table string) (map[string]bool, error) {
	if table != "blocks" && table != "chain_blocks" {
		return nil, fmt.Errorf("unsupported table %q", table)
	}
	rows, err := db.QueryContext(ctx, `PRAGMA table_info("`+table+`")`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, typ string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		out[strings.ToLower(name)] = true
	}
	return out, rows.Err()
}

func firstExisting(cols map[string]bool, names ...string) (string, error) {
	for _, name := range names {
		if cols[name] {
			return name, nil
		}
	}
	return "", fmt.Errorf("required column missing (accepted names: %s)", strings.Join(names, ", "))
}

func readBlocks(ctx context.Context, db *sql.DB, table string) ([]blockRow, bool, error) {
	cols, err := columns(ctx, db, table)
	if err != nil {
		return nil, false, err
	}
	if len(cols) == 0 {
		return nil, false, nil
	}

	var numberCol, prevCol, hashCol string
	if table == "blocks" {
		numberCol, err = firstExisting(cols, "number", "block_num")
		if err == nil {
			prevCol, err = firstExisting(cols, "previous_hash", "prev_hash")
		}
		if err == nil {
			hashCol, err = firstExisting(cols, "block_hash", "hash")
		}
	} else {
		numberCol, err = firstExisting(cols, "block_num", "number")
		if err == nil {
			prevCol, err = firstExisting(cols, "prev_hash", "previous_hash")
		}
		if err == nil {
			hashCol, err = firstExisting(cols, "block_hash", "hash")
		}
	}
	if err != nil {
		return nil, true, fmt.Errorf("%s schema: %w", table, err)
	}

	query := fmt.Sprintf(`SELECT "%s", COALESCE("%s", ''), COALESCE("%s", '') FROM "%s" ORDER BY "%s" ASC`, numberCol, prevCol, hashCol, table, numberCol)
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, true, err
	}
	defer rows.Close()

	var result []blockRow
	for rows.Next() {
		var row blockRow
		if err := rows.Scan(&row.Number, &row.Prev, &row.Hash); err != nil {
			return nil, true, err
		}
		result = append(result, row)
	}
	return result, true, rows.Err()
}

func validate(name string, blocks []blockRow, requireLockedGenesis bool) error {
	if len(blocks) == 0 {
		return fmt.Errorf("%s contains no blocks", name)
	}
	if blocks[0].Number != 0 {
		return fmt.Errorf("%s starts at block %d, expected 0", name, blocks[0].Number)
	}
	if requireLockedGenesis && !strings.EqualFold(blocks[0].Hash, lockedGenesisHash) {
		return fmt.Errorf("%s Genesis hash does not match the locked v1.5 hash", name)
	}
	for i, b := range blocks {
		if b.Number != int64(i) {
			return fmt.Errorf("%s sequence gap: index %d has number %d", name, i, b.Number)
		}
		if strings.TrimSpace(b.Hash) == "" {
			return fmt.Errorf("%s block %d has an empty hash", name, b.Number)
		}
		if i > 0 && !strings.EqualFold(b.Prev, blocks[i-1].Hash) {
			return fmt.Errorf("%s previous-hash mismatch at block %d", name, b.Number)
		}
	}
	return nil
}

func main() {
	path := os.Getenv("SWITCH_DB")
	if path == "" {
		path = "./data/horizon-switch.db"
	}
	gdb, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		fmt.Println("CHAIN BROKEN: open database:", err)
		os.Exit(1)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		fmt.Println("CHAIN BROKEN: database handle:", err)
		os.Exit(1)
	}
	defer sqlDB.Close()

	ctx := context.Background()
	mainBlocks, exists, err := readBlocks(ctx, sqlDB, "blocks")
	if err != nil || !exists {
		fmt.Println("CHAIN BROKEN: main blocks table/schema unavailable:", err)
		os.Exit(1)
	}
	if err := validate("main chain", mainBlocks, true); err != nil {
		fmt.Println("CHAIN BROKEN:", err)
		os.Exit(1)
	}
	fmt.Printf("MAIN CHAIN STRUCTURALLY INTACT: %d blocks; head #%d\n", len(mainBlocks), mainBlocks[len(mainBlocks)-1].Number)

	licenseBlocks, licenseExists, err := readBlocks(ctx, sqlDB, "chain_blocks")
	if err != nil {
		fmt.Println("CHAIN BROKEN: license-chain schema/read error:", err)
		os.Exit(1)
	}
	if !licenseExists {
		fmt.Println("CHAIN BROKEN: required chain_blocks table is missing")
		os.Exit(1)
	}
	if err := validate("license chain", licenseBlocks, false); err != nil {
		fmt.Println("CHAIN BROKEN:", err)
		os.Exit(1)
	}
	fmt.Printf("LICENSE CHAIN STRUCTURALLY INTACT: %d blocks; head #%d\n", len(licenseBlocks), licenseBlocks[len(licenseBlocks)-1].Number)
	fmt.Printf("\nCHAIN INTACT (STRUCTURAL CHECK ONLY): main=%d license=%d\n", len(mainBlocks), len(licenseBlocks))
}
