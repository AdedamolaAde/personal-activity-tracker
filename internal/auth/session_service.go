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

var (
	ErrInvalidSession  = errors.New("invalid or expired session")
	ErrSessionNotFound = errors.New("session not found")
)

type ActiveSession struct {
	ID         pgtype.UUID
	CreatedAt  pgtype.Timestamptz
	LastUsedAt pgtype.Timestamptz
	ExpiresAt  pgtype.Timestamptz
}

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

	ListActiveSessionsForUser(
		ctx context.Context,
		userID pgtype.UUID,
	) ([]generateddb.ListActiveSessionsForUserRow, error)

	DeleteSessionForUser(
		ctx context.Context,
		arg generateddb.DeleteSessionForUserParams,
	) (int64, error)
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

func (s *SessionService) ListActiveSessions(
	ctx context.Context,
	userID pgtype.UUID,
) ([]ActiveSession, error) {
	sessions, err := s.sessions.ListActiveSessionsForUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list active session: %w", err)
	}

	result := make([]ActiveSession, 0, len(sessions))

	for _, session := range sessions {
		result = append(result, ActiveSession{
			ID:         session.ID,
			CreatedAt:  session.CreatedAt,
			LastUsedAt: session.LastUsedAt,
			ExpiresAt:  session.ExpiresAt,
		})
	}

	return result, nil
}

func (s *SessionService) RevokeForUser(
	ctx context.Context,
	sessionID pgtype.UUID,
	userID pgtype.UUID,
) error {
	rowsAffected, err := s.sessions.DeleteSessionForUser(
		ctx,
		generateddb.DeleteSessionForUserParams{
			ID:     sessionID,
			UserID: userID,
		},
	)

	if err != nil {
		return fmt.Errorf("revoke user session: %w", err)
	}

	if rowsAffected == 0 {
		return ErrSessionNotFound
	}

	return nil
}
