package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type mockSessionRepository struct {
	createdSession generateddb.Session
	foundSession   generateddb.Session

	createErr error
	getErr    error
	deleteErr error
	updateErr error

	createArg generateddb.CreateSessionParams

	deletedID pgtype.UUID
	updatedID pgtype.UUID

	listedSessions []generateddb.ListActiveSessionsForUserRow
	listErr        error
	listUserID     pgtype.UUID

	deleteForUserErr          error
	deleteForUserRowsAffected int64
	deleteForUserArg          generateddb.DeleteSessionForUserParams
}

func (m *mockSessionRepository) CreateSession(
	_ context.Context,
	arg generateddb.CreateSessionParams,
) (generateddb.Session, error) {
	m.createArg = arg

	if m.createErr != nil {
		return generateddb.Session{}, m.createErr
	}

	return m.createdSession, nil
}

func (m *mockSessionRepository) GetSessionByTokenHash(
	_ context.Context,
	_ string,
) (generateddb.Session, error) {
	if m.getErr != nil {
		return generateddb.Session{}, m.getErr
	}

	return m.foundSession, nil
}

func (m *mockSessionRepository) DeleteSession(
	_ context.Context,
	id pgtype.UUID,
) error {
	m.deletedID = id
	return m.deleteErr
}

func (m *mockSessionRepository) UpdateSessionLastUsed(
	_ context.Context,
	id pgtype.UUID,
) error {
	m.updatedID = id
	return m.updateErr
}

func (m *mockSessionRepository) ListActiveSessionsForUser(
	_ context.Context,
	userID pgtype.UUID,
) ([]generateddb.ListActiveSessionsForUserRow, error) {
	m.listUserID = userID
	if m.listErr != nil {
		return nil, m.listErr
	}

	return m.listedSessions, nil
}

func (m *mockSessionRepository) DeleteSessionForUser(
	_ context.Context,
	arg generateddb.DeleteSessionForUserParams,
) (int64, error) {
	m.deleteForUserArg = arg

	if m.deleteForUserErr != nil {
		return 0, m.deleteForUserErr
	}

	return m.deleteForUserRowsAffected, nil
}

func TestCreateSessionSuccess(t *testing.T) {
	mock := &mockSessionRepository{}
	service := NewSessionService(mock)

	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	token, err := service.Create(context.Background(), userID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	if token == "" {
		t.Fatal("expected a session token")
	}

	if mock.createArg.UserID != userID {
		t.Fatal("expected the session to belong to the supplied user")
	}

	if mock.createArg.TokenHash != HashSessionToken(token) {
		t.Fatal("expected the database to receive the token hash")
	}

	if mock.createArg.TokenHash == token {
		t.Fatal("raw token must not be stored")
	}

	if !mock.createArg.ExpiresAt.Valid {
		t.Fatal("expected a valid expiry timestamp")
	}

	if !mock.createArg.ExpiresAt.Time.After(time.Now()) {
		t.Fatal("expected session expiry to be in the future")
	}
}

func TestCreateSessionDatabaseError(t *testing.T) {
	mock := &mockSessionRepository{
		createErr: errors.New("database unavailable"),
	}

	service := NewSessionService(mock)

	_, err := service.Create(context.Background(), pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	})

	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestValidateSessionSuccess(t *testing.T) {
	sessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	token := "valid-session-token"

	mock := &mockSessionRepository{
		foundSession: generateddb.Session{
			ID: sessionID,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	service := NewSessionService(mock)

	session, err := service.Validate(context.Background(), token)
	if err != nil {
		t.Fatalf("validate session: %v", err)
	}

	if session.ID != sessionID {
		t.Fatal("expected the validated session ID")
	}

	if mock.updatedID != sessionID {
		t.Fatal("expected last-used timestamp to be updated")
	}
}

func TestValidateSessionEmptyToken(t *testing.T) {
	service := NewSessionService(&mockSessionRepository{})

	_, err := service.Validate(context.Background(), "")

	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected ErrInvalidSession, got %v", err)
	}
}

func TestValidateSessionNotFound(t *testing.T) {
	mock := &mockSessionRepository{
		getErr: pgx.ErrNoRows,
	}

	service := NewSessionService(mock)

	_, err := service.Validate(context.Background(), "unknown-token")

	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected ErrInvalidSession, got %v", err)
	}
}

func TestValidateExpiredSession(t *testing.T) {
	mock := &mockSessionRepository{
		foundSession: generateddb.Session{
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(-time.Hour),
				Valid: true,
			},
		},
	}

	service := NewSessionService(mock)

	_, err := service.Validate(context.Background(), "expired-token")

	if !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected ErrInvalidSession, got %v", err)
	}
}

func TestValidateSessionDatabaseError(t *testing.T) {
	mock := &mockSessionRepository{
		getErr: errors.New("database unavailable"),
	}

	service := NewSessionService(mock)

	_, err := service.Validate(context.Background(), "some-token")

	if err == nil {
		t.Fatal("expected a database error")
	}
}

func TestRevokeSessionSuccess(t *testing.T) {
	sessionID := pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	}

	mock := &mockSessionRepository{}
	service := NewSessionService(mock)

	err := service.Revoke(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("revoke session: %v", err)
	}

	if mock.deletedID != sessionID {
		t.Fatal("expected the supplied session ID to be deleted")
	}
}

func TestRevokeSessionDatabaseError(t *testing.T) {
	mock := &mockSessionRepository{
		deleteErr: errors.New("database unavailable"),
	}

	service := NewSessionService(mock)

	err := service.Revoke(context.Background(), pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	})

	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestListActiveSessionsSuccess(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	expected := []generateddb.ListActiveSessionsForUserRow{
		{
			ID: pgtype.UUID{
				Bytes: [16]byte{2},
				Valid: true,
			},
			UserID: userID,
		},
	}

	mock := &mockSessionRepository{
		listedSessions: expected,
	}

	service := NewSessionService(mock)

	sessions, err := service.ListActiveSessions(context.Background(), userID)
	if err != nil {
		t.Fatalf("list active session: %v", err)
	}

	if mock.listUserID != userID {
		t.Fatal("expected the supplied user ID to be used")
	}

	if len(sessions) != len(expected) {
		t.Fatalf("expected %d sessions, got %d", len(expected), len(sessions))
	}

	if sessions[0].ID != expected[0].ID {
		t.Fatal("expected the returned session ID")
	}
}

func TestListActiveSessionsDatabaseError(t *testing.T) {
	mock := &mockSessionRepository{
		listErr: errors.New("database unavailable"),
	}

	service := NewSessionService(mock)

	_, err := service.ListActiveSessions(
		context.Background(),
		pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
	)

	if err == nil {
		t.Fatal("expected a database error")
	}
}

func TestRevokeSessionForUserSuccess(t *testing.T) {
	sessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	mock := &mockSessionRepository{deleteForUserRowsAffected: 1}

	service := NewSessionService(mock)

	err := service.RevokeForUser(context.Background(), sessionID, userID)
	if err != nil {
		t.Fatalf("revoke session: %v", err)
	}

	if mock.deleteForUserArg.ID != sessionID {
		t.Fatal("expected the supplied session ID")
	}

	if mock.deleteForUserArg.UserID != userID {
		t.Fatal("expected the supplied user ID")
	}
}

func TestRevokeSessionForUserNotFound(t *testing.T) {
	mock := &mockSessionRepository{
		deleteForUserRowsAffected: 0,
	}

	service := NewSessionService(mock)

	err := service.RevokeForUser(
		context.Background(),
		pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
	)

	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestRevokeSessionForUserDatabaseError(t *testing.T) {
	mock := &mockSessionRepository{
		deleteForUserErr: errors.New("database unavailable"),
	}

	service := NewSessionService(mock)

	err := service.RevokeForUser(
		context.Background(),
		pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
	)

	if err == nil {
		t.Fatal("expected a databse error")
	}
}
