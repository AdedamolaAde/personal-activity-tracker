package db_test

import (
	"strings"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestIdempotencyKeysQueriesIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	user := createDisposableUser(t, ctx, pool, queries, "idem-user")

	now := time.Now().UTC().Truncate(time.Microsecond)

	// Insert a new idempotency key.
	status := int32(201)
	err := queries.CreateIdempotencyKey(ctx, generateddb.CreateIdempotencyKeyParams{
		UserID:         user.ID,
		Key:            "idem-key-1",
		RequestHash:    "hash-abc",
		ResponseStatus: &status,
		ResponseBody:   []byte(`{"data":{"id":"app-1"}}`),
		CreatedAt:      pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		t.Fatalf("create idempotency key: %v", err)
	}

	// Retrieve it by user and key.
	stored, err := queries.GetIdempotencyKey(ctx, generateddb.GetIdempotencyKeyParams{
		UserID: user.ID,
		Key:    "idem-key-1",
	})
	if err != nil {
		t.Fatalf("get idempotency key: %v", err)
	}
	if stored.Key != "idem-key-1" || stored.RequestHash != "hash-abc" {
		t.Fatalf("unexpected stored key: %+v", stored)
	}
	if stored.ResponseStatus == nil || *stored.ResponseStatus != 201 {
		t.Fatalf("unexpected response status: %v", stored.ResponseStatus)
	}
	if !strings.Contains(string(stored.ResponseBody), `"app-1"`) {
		t.Fatalf("unexpected response body: %s", stored.ResponseBody)
	}

	// A different user cannot retrieve the key.
	other := createDisposableUser(t, ctx, pool, queries, "idem-other")
	_, err = queries.GetIdempotencyKey(ctx, generateddb.GetIdempotencyKeyParams{
		UserID: other.ID,
		Key:    "idem-key-1",
	})
	if err == nil {
		t.Fatal("expected no rows for cross-user idempotency key lookup")
	}

	// A missing key returns no rows.
	_, err = queries.GetIdempotencyKey(ctx, generateddb.GetIdempotencyKeyParams{
		UserID: user.ID,
		Key:    "nonexistent-key",
	})
	if err == nil {
		t.Fatal("expected no rows for missing idempotency key")
	}
}
