package tracker

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// mapDatabaseError translates PostgreSQL constraint failures into the
// tracker package's domain errors so the HTTP layer can choose a useful
// status code instead of returning 500 for every database rejection.
func mapDatabaseError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}

	switch pgErr.Code {
	case "23505": // unique_violation
		return fmt.Errorf("%w: a record with the same unique value already exists", ErrConflict)

	case "23503": // foreign_key_violation
		// Composite foreign keys also enforce ownership, so a missing or
		// non-owned related record is deliberately reported as not found.
		return fmt.Errorf("%w: related record does not exist", ErrNotFound)

	case "23514": // check_violation
		return fmt.Errorf("%w: value violates a database constraint", ErrInvalidInput)

	default:
		return err
	}
}
