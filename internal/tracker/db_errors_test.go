package tracker

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapDatabaseErrorUniqueViolation(t *testing.T) {
	err := mapDatabaseError(&pgconn.PgError{Code: "23505"})

	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

func TestMapDatabaseErrorForeignKeyViolation(t *testing.T) {
	err := mapDatabaseError(&pgconn.PgError{Code: "23503"})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestMapDatabaseErrorCheckViolation(t *testing.T) {
	err := mapDatabaseError(&pgconn.PgError{Code: "23514"})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestMapDatabaseErrorPassesThroughOtherErrors(t *testing.T) {
	original := errors.New("connection reset")
	err := mapDatabaseError(original)

	if !errors.Is(err, original) {
		t.Fatalf("expected original error, got %v", err)
	}
}
