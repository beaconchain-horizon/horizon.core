package main

import (
	coredb "horizon-core/internal/db"

	"gorm.io/gorm"
)

// openDB retains the existing call signature.
// dbPath is intentionally ignored: runtime storage is PostgreSQL only.
func openDB(dbPath string) (*gorm.DB, error) {
	return coredb.OpenPostgres()
}
