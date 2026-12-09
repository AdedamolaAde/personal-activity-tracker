package database

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestMinSchemaVersionMatchesLatestMigration catches the easy mistake of adding
// a migration without bumping the readiness expectation.
func TestMinSchemaVersionMatchesLatestMigration(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join("..", "..", "sql", "migrations"))
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}

	var latest int64

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		prefix, _, found := strings.Cut(entry.Name(), "_")
		if !found {
			continue
		}

		version, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil {
			t.Fatalf("parse migration %q: %v", entry.Name(), err)
		}

		if version > latest {
			latest = version
		}
	}

	if latest != MinSchemaVersion {
		t.Fatalf(
			"MinSchemaVersion is %d but the latest migration is %d",
			MinSchemaVersion,
			latest,
		)
	}
}
