package db

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// OpenPostgres is the single PostgreSQL connection entry point.
// It never creates or falls back to a local SQLite database.
func OpenPostgres() (*gorm.DB, error) {
	engine := strings.TrimSpace(strings.ToLower(os.Getenv("DB_ENGINE")))
	if engine != "" && engine != "postgres" && engine != "postgresql" {
		return nil, fmt.Errorf("unsupported DB_ENGINE %q: PostgreSQL is the only supported runtime database", engine)
	}

	dsn := strings.TrimSpace(os.Getenv("DB_DSN"))
	if dsn == "" {
		return nil, fmt.Errorf("DB_DSN is required; refusing SQLite fallback")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get PostgreSQL connection pool: %w", err)
	}

	sqlDB.SetMaxOpenConns(200)
	sqlDB.SetMaxIdleConns(40)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("PostgreSQL ping failed: %w", err)
	}

	return db, nil
}
