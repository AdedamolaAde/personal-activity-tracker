package idempotency

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type idempotencyStoreMock struct {
	getFn    func(context.Context, generateddb.GetIdempotencyKeyParams) (generateddb.IdempotencyKey, error)
	createFn func(context.Context, generateddb.CreateIdempotencyKeyParams) error
}

func (m *idempotencyStoreMock) GetIdempotencyKey(
	ctx context.Context,
	p generateddb.GetIdempotencyKeyParams,
) (generateddb.IdempotencyKey, error) {
	if m.getFn != nil {
		return m.getFn(ctx, p)
	}
	return generateddb.IdempotencyKey{}, pgx.ErrNoRows
}

func (m *idempotencyStoreMock) CreateIdempotencyKey(
	ctx context.Context,
	p generateddb.CreateIdempotencyKeyParams,
) error {
	if m.createFn != nil {
		return m.createFn(ctx, p)
	}
	return nil
}

func TestServiceGetNotFound(t *testing.T) {
	svc := NewService(&idempotencyStoreMock{})

	_, err := svc.Get(context.Background(), pgtype.UUID{}, "key-1")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestServiceGetReturnsStoredKey(t *testing.T) {
	stored := generateddb.IdempotencyKey{
		UserID:         pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
		Key:            "key-1",
		RequestHash:    "abc123",
		ResponseStatus: int32Ptr(201),
		ResponseBody:   []byte(`{"data":{"id":"x"}}`),
		CreatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}

	svc := NewService(&idempotencyStoreMock{
		getFn: func(_ context.Context, p generateddb.GetIdempotencyKeyParams) (generateddb.IdempotencyKey, error) {
			if p.Key != "key-1" {
				return generateddb.IdempotencyKey{}, pgx.ErrNoRows
			}
			return stored, nil
		},
	})

	result, err := svc.Get(context.Background(), pgtype.UUID{}, "key-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Key != "key-1" || result.RequestHash != "abc123" {
		t.Fatalf("unexpected stored key: %+v", result)
	}
}

func TestServiceGetMapsDatabaseError(t *testing.T) {
	svc := NewService(&idempotencyStoreMock{
		getFn: func(context.Context, generateddb.GetIdempotencyKeyParams) (generateddb.IdempotencyKey, error) {
			return generateddb.IdempotencyKey{}, errors.New("connection refused")
		},
	})

	_, err := svc.Get(context.Background(), pgtype.UUID{}, "key-1")
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("expected wrapped database error, got %v", err)
	}
}

func TestServiceCreateStoresResponse(t *testing.T) {
	var received generateddb.CreateIdempotencyKeyParams

	svc := NewService(&idempotencyStoreMock{
		createFn: func(_ context.Context, p generateddb.CreateIdempotencyKeyParams) error {
			received = p
			return nil
		},
	})

	err := svc.Create(
		context.Background(),
		pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
		"key-1",
		"hash-abc",
		201,
		[]byte(`{"data":{}}`),
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.Key != "key-1" || received.RequestHash != "hash-abc" {
		t.Fatalf("unexpected params: %+v", received)
	}
	if received.ResponseStatus == nil || *received.ResponseStatus != 201 {
		t.Fatalf("unexpected status: %v", received.ResponseStatus)
	}
	if string(received.ResponseBody) != `{"data":{}}` {
		t.Fatalf("unexpected body: %s", received.ResponseBody)
	}
}

func TestServiceCreatePropagatesError(t *testing.T) {
	svc := NewService(&idempotencyStoreMock{
		createFn: func(context.Context, generateddb.CreateIdempotencyKeyParams) error {
			return errors.New("insert failed")
		},
	})

	err := svc.Create(
		context.Background(),
		pgtype.UUID{},
		"key-1",
		"hash",
		200,
		[]byte(`{}`),
	)
	if err == nil || !strings.Contains(err.Error(), "insert failed") {
		t.Fatalf("expected wrapped error, got %v", err)
	}
}

func int32Ptr(v int32) *int32 { return &v }
