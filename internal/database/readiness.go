package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MinSchemaVersion is the newest goose migration the application expects.
// Bump it whenever a migration is added so /health/ready can refuse traffic
// against an outdated schema. readiness_test.go keeps it in sync with
// sql/migrations.
const MinSchemaVersion int64 = 20261208090000

// CheckReady verifies both connectivity and that migrations have been applied
// through MinSchemaVersion.
func CheckReady(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return fmt.Errorf("database pool is not configured")
	}

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	var appliedVersion int64
	err := pool.QueryRow(ctx, `
		SELECT COALESCE(max(version_id), 0)
		FROM goose_db_version
		WHERE is_applied = true
	`).Scan(&appliedVersion)
	if err != nil {
		return fmt.Errorf("read migration state: %w", err)
	}

	if appliedVersion < MinSchemaVersion {
		return fmt.Errorf(
			"database schema is out of date: applied %d, expected %d",
			appliedVersion,
			MinSchemaVersion,
		)
	}

	return nil
}
