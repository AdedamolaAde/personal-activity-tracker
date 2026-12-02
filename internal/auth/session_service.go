package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
)

const defaultSessionExpiry = 7 * 24 * time.Hour

var ErrInvalidSession = errors.New("invalid or expired session")

type SessionRepository interface {
	CreateSession(
		ctx context.Context,
		arg generateddb.CreateSessionParams,
	) (generateddb.Session, error)

	GetSessionByTokenHash(
		ctx context.Context,
		tokenHash string,
	) (generateddb.Session, error)

	DeleteSession(
		ctx context.Context,
		id pgtype.UUID,
	) error

	UpdateSessionLastUsed(
		ctx context.Context,
		id pgtype.UUID,
	) error
}

type SessionService struct {
	sessions      SessionRepository
	sessionExpiry time.Duration
}

func NewSessionService(sessions SessionRepository) *SessionService {
	return &SessionService{
		sessions:      sessions,
		sessionExpiry: defaultSessionExpiry,
	}
}

func (s *SessionService) Create(
	ctx context.Context,
	userID pgtype.UUID,
) (string, error) {
	token, err := GenerateSessionToken()
	if err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}

	tokenHash := HashSessionToken(token)

	_, err = s.sessions.CreateSession(ctx, generateddb.CreateSessionParams{
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: pgtype.Timestamptz{
			Time:  time.Now().Add(s.sessionExpiry),
			Valid: true,
		},
	})
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}

	return token, nil
}

func (s *SessionService) Validate(
	ctx context.Context,
	token string,
) (generateddb.Session, error) {
	if token == "" {
		return generateddb.Session{}, ErrInvalidSession
	}

	tokenHash := HashSessionToken(token)

	session, err := s.sessions.GetSessionByTokenHash(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Session{}, ErrInvalidSession
	}
	if err != nil {
		return generateddb.Session{}, fmt.Errorf("find session: %w", err)
	}

	if !session.ExpiresAt.Valid || !session.ExpiresAt.Time.After(time.Now()) {
		return generateddb.Session{}, ErrInvalidSession
	}

	if err := s.sessions.UpdateSessionLastUsed(ctx, session.ID); err != nil {
		return generateddb.Session{}, fmt.Errorf("update session activity: %w", err)
	}

	return session, nil
}

func (s *SessionService) Revoke(
	ctx context.Context,
	id pgtype.UUID,
) error {
	if err := s.sessions.DeleteSession(ctx, id); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}

	return nil
}
