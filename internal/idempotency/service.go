package idempotency

import (
	"context"
	"errors"
	"fmt"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Store is the narrow repository interface the idempotency layer needs.
// It is satisfied by *tracker.Store, which embeds the sqlc-generated Queries.
type Store interface {
	GetIdempotencyKey(context.Context, generateddb.GetIdempotencyKeyParams) (generateddb.IdempotencyKey, error)
	CreateIdempotencyKey(context.Context, generateddb.CreateIdempotencyKeyParams) error
}

// Service manages idempotency-key storage and lookup.
type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

// Get returns the stored idempotency key for the user, or ErrNotFound when no
// matching key exists.
func (s *Service) Get(
	ctx context.Context,
	userID pgtype.UUID,
	key string,
) (generateddb.IdempotencyKey, error) {
	result, err := s.store.GetIdempotencyKey(ctx, generateddb.GetIdempotencyKeyParams{
		UserID: userID,
		Key:    key,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.IdempotencyKey{}, ErrNotFound
	}
	if err != nil {
		return generateddb.IdempotencyKey{}, fmt.Errorf("get idempotency key: %w", err)
	}

	return result, nil
}

// Create stores a completed response for an idempotency key. The response
// body is stored as raw JSON bytes so it can be replayed verbatim.
func (s *Service) Create(
	ctx context.Context,
	userID pgtype.UUID,
	key string,
	requestHash string,
	responseStatus int,
	responseBody []byte,
) error {
	status := int32(responseStatus)

	err := s.store.CreateIdempotencyKey(ctx, generateddb.CreateIdempotencyKeyParams{
		UserID:         userID,
		Key:            key,
		RequestHash:    requestHash,
		ResponseStatus: &status,
		ResponseBody:   responseBody,
		CreatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("create idempotency key: %w", err)
	}

	return nil
}
