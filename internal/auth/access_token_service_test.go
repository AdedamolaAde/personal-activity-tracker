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

type mockAccessTokenRepository struct {
	createdToken generateddb.AccessToken
	foundToken   generateddb.AccessToken

	createErr error
	getErr    error
	listErr   error
	revokeErr error
	updateErr error

	createArg generateddb.CreateAccessTokenParams

	listedTokens []generateddb.ListAccessTokensForUserRow
	listUserID   pgtype.UUID

	revokeArg          generateddb.RevokeAccessTokenForUserParams
	revokeRowsAffected int64

	updatedID pgtype.UUID
}

func (m *mockAccessTokenRepository) CreateAccessToken(
	_ context.Context,
	arg generateddb.CreateAccessTokenParams,
) (generateddb.AccessToken, error) {
	m.createArg = arg
	if m.createErr != nil {
		return generateddb.AccessToken{}, m.createErr
	}

	return m.createdToken, nil
}

func (m *mockAccessTokenRepository) GetAccessTokenByHash(
	_ context.Context,
	_ string,
) (generateddb.AccessToken, error) {
	if m.getErr != nil {
		return generateddb.AccessToken{}, m.getErr
	}

	return m.foundToken, nil
}

func (m *mockAccessTokenRepository) ListAccessTokensForUser(
	_ context.Context,
	userID pgtype.UUID,
) ([]generateddb.ListAccessTokensForUserRow, error) {
	m.listUserID = userID

	if m.listErr != nil {
		return nil, m.listErr
	}

	return m.listedTokens, nil
}

func (m *mockAccessTokenRepository) RevokeAccessTokenForUser(
	_ context.Context,
	arg generateddb.RevokeAccessTokenForUserParams,
) (int64, error) {
	m.revokeArg = arg

	if m.revokeErr != nil {
		return 0, m.revokeErr
	}

	return m.revokeRowsAffected, nil
}

func (m *mockAccessTokenRepository) UpdateAccessTokenLastUsed(
	_ context.Context,
	id pgtype.UUID,
) error {
	m.updatedID = id
	return m.updateErr
}

func TestCreateAccessTokenSuccess(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	tokenID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	mock := &mockAccessTokenRepository{
		createdToken: generateddb.AccessToken{
			ID:     tokenID,
			UserID: userID,
			Name:   "GitHub Integration",
			Scopes: []string{"applications:read"},
		},
	}

	service := NewAccessTokenService(mock)

	created, err := service.Create(
		context.Background(),
		userID,
		" GitHub Integration ",
		[]string{" applications:read "},
		nil,
	)

	if err != nil {
		t.Fatalf("create access token: %v", err)
	}

	if created.Token == "" {
		t.Fatal("expected a raw access token")
	}

	if created.Name != "GitHub Integration" {
		t.Fatalf("expected trimmed name, got %q", created.Name)
	}

	if mock.createArg.UserID != userID {
		t.Fatal("expected token to belong to supplied user")
	}

	if mock.createArg.Name != "GitHub Integration" {
		t.Fatal("expected trimmed name to be stored")
	}

	if len(mock.createArg.Scopes) != 1 || mock.createArg.Scopes[0] != "applications:read" {
		t.Fatalf("expected normalized scopes to be stored, got %v", mock.createArg.Scopes)
	}

	if mock.createArg.TokenHash == created.Token {
		t.Fatal("raw token must not be stored")
	}

	expectedHash, err := HashAccessToken(created.Token)
	if err != nil {
		t.Fatalf("hash created token: %v", err)
	}

	if mock.createArg.TokenHash != expectedHash {
		t.Fatal("expected stored hash to match generated token")
	}

	if created.ID != tokenID {
		t.Fatal("expected returned token ID")
	}
}

func TestCreateAccessTokenEmptyName(t *testing.T) {
	mock := &mockAccessTokenRepository{}
	service := NewAccessTokenService(mock)

	_, err := service.Create(
		context.Background(),
		pgtype.UUID{Bytes: [16]byte{1},
			Valid: true,
		},
		"  ",
		nil,
		nil,
	)

	if !errors.Is(err, ErrInvalidAccessTokenName) {
		t.Fatalf("expected ErrInvalidAccessTokenName, got %v", err)
	}

	if mock.createArg.Name != "" {
		t.Fatal("expected database not to receive a token name")
	}
}

func TestCreateAccessTokenDatabaseError(t *testing.T) {
	mock := &mockAccessTokenRepository{
		createErr: errors.New("database unavailable"),
	}

	service := NewAccessTokenService(mock)

	created, err := service.Create(
		context.Background(),
		pgtype.UUID{
			Bytes: [16]byte{1},
			Valid: true,
		},
		"GitHub Integration",
		[]string{"applications:read"},
		nil,
	)

	if err == nil {
		t.Fatal("expected a database error")
	}

	if created.Token != "" {
		t.Fatal("expected no token to be returned")
	}

	if !errors.Is(err, mock.createErr) {
		t.Fatalf("expected wrapped database error, got %v", err)
	}
}

func TestValidateAccessTokenSuccess(t *testing.T) {
	rawToken, err := GenerateAccessToken()
	if err != nil {
		t.Fatalf("generate access token: %v", err)
	}

	tokenHash, err := HashAccessToken(rawToken)
	if err != nil {
		t.Fatalf("hash access token: %v", err)
	}

	tokenID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	mock := &mockAccessTokenRepository{
		foundToken: generateddb.AccessToken{
			ID:        tokenID,
			UserID:    userID,
			Name:      "GitHub Integration",
			TokenHash: tokenHash,
		},
	}

	service := NewAccessTokenService(mock)

	validated, err := service.Validate(context.Background(), rawToken)
	if err != nil {
		t.Fatalf("validate access token: %v", err)
	}

	if validated.ID != tokenID {
		t.Fatal("expected the validated token ID")
	}

	if mock.updatedID != tokenID {
		t.Fatal("expected last-used timestamp to be updated")
	}
}
func TestValidateAccessTokenNotFound(t *testing.T) {
	mock := &mockAccessTokenRepository{
		getErr: pgx.ErrNoRows,
	}

	service := NewAccessTokenService(mock)

	_, err := service.Validate(
		context.Background(),
		"unknown-access-token",
	)

	if !errors.Is(err, ErrInvalidAccessToken) {
		t.Fatalf("expected ErrInvalidAccessToken, got %v", err)
	}

	if mock.updatedID.Valid {
		t.Fatal("expected last-used timestamp not to be updated")
	}
}

func TestValidateRevokedAccessToken(t *testing.T) {
	rawToken, err := GenerateAccessToken()
	if err != nil {
		t.Fatalf("generate access token: %v", err)
	}

	tokenHash, err := HashAccessToken(rawToken)
	if err != nil {
		t.Fatalf("hash access token: %v", err)
	}

	mock := &mockAccessTokenRepository{
		foundToken: generateddb.AccessToken{
			ID: pgtype.UUID{
				Bytes: [16]byte{2},
				Valid: true,
			},
			TokenHash: tokenHash,
			RevokedAt: pgtype.Timestamptz{
				Time:  time.Now(),
				Valid: true,
			},
		},
	}

	service := NewAccessTokenService(mock)

	_, err = service.Validate(context.Background(), rawToken)

	if !errors.Is(err, ErrInvalidAccessToken) {
		t.Fatalf("expected ErrInvalidAccessToken, got %v", err)
	}

	if mock.updatedID.Valid {
		t.Fatal("expected last-used timestamp not to be updated")
	}
}

func TestValidateExpiredAccessToken(t *testing.T) {
	rawToken, err := GenerateAccessToken()
	if err != nil {
		t.Fatalf("generate access token: %v", err)
	}

	tokenHash, err := HashAccessToken(rawToken)
	if err != nil {
		t.Fatalf("hash access token: %v", err)
	}

	mock := &mockAccessTokenRepository{
		foundToken: generateddb.AccessToken{
			ID: pgtype.UUID{
				Bytes: [16]byte{2},
				Valid: true,
			},
			TokenHash: tokenHash,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(-time.Hour),
				Valid: true,
			},
		},
	}

	service := NewAccessTokenService(mock)

	_, err = service.Validate(context.Background(), rawToken)

	if !errors.Is(err, ErrInvalidAccessToken) {
		t.Fatalf("expected ErrInvalidAccessToken, got %v", err)
	}

	if mock.updatedID.Valid {
		t.Fatal("expected last-used timestamp not to be updated")
	}
}

func TestListAccessTokensSuccess(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	mock := &mockAccessTokenRepository{
		listedTokens: []generateddb.ListAccessTokensForUserRow{
			{
				ID: pgtype.UUID{
					Bytes: [16]byte{2},
					Valid: true,
				},
				UserID: userID,
				Name:   "GitHub Integration",
				Scopes: []string{"applications:read"},
			},
			{
				ID: pgtype.UUID{
					Bytes: [16]byte{3},
					Valid: true,
				},
				UserID: userID,
				Name:   "CLI Integration",
				Scopes: []string{"applications:read", "applications:write"},
			},
		},
	}

	service := NewAccessTokenService(mock)

	tokens, err := service.List(context.Background(), userID)
	if err != nil {
		t.Fatalf("list access tokens: %v", err)
	}

	if len(tokens) != 2 {
		t.Fatalf("expected 2 access tokens, got %d", len(tokens))
	}

	if mock.listUserID != userID {
		t.Fatal("expected tokens to be listed for the supplied user")
	}

	if tokens[0].Name != "GitHub Integration" {
		t.Fatalf("unexpected first token: %q", tokens[0].Name)
	}
}

func TestListAccessTokensDatabaseError(t *testing.T) {
	mock := &mockAccessTokenRepository{
		listErr: errors.New("database unavailable"),
	}

	service := NewAccessTokenService(mock)

	_, err := service.List(
		context.Background(),
		pgtype.UUID{
			Bytes: [16]byte{1},
			Valid: true,
		},
	)

	if err == nil {
		t.Fatal("expected a database error")
	}

	if !errors.Is(err, mock.listErr) {
		t.Fatalf("expected wrapped database error, got %v", err)
	}
}

func TestRevokeAccessTokenSuccess(t *testing.T) {
	tokenID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	mock := &mockAccessTokenRepository{
		revokeRowsAffected: 1,
	}

	service := NewAccessTokenService(mock)

	err := service.Revoke(
		context.Background(),
		tokenID,
		userID,
	)
	if err != nil {
		t.Fatalf("revoke access token: %v", err)
	}

	if mock.revokeArg.ID != tokenID {
		t.Fatal("expected the supplied token ID")
	}

	if mock.revokeArg.UserID != userID {
		t.Fatal("expected the supplied user ID")
	}
}

func TestRevokeAccessTokenNotFound(t *testing.T) {
	mock := &mockAccessTokenRepository{
		revokeRowsAffected: 0,
	}

	service := NewAccessTokenService(mock)

	err := service.Revoke(
		context.Background(),
		pgtype.UUID{
			Bytes: [16]byte{2},
			Valid: true,
		},
		pgtype.UUID{
			Bytes: [16]byte{1},
			Valid: true,
		},
	)

	if !errors.Is(err, ErrAccessTokenNotFound) {
		t.Fatalf("expected ErrAccessTokenNotFound, got %v", err)
	}
}

func TestRevokeAccessTokenDatabaseError(t *testing.T) {
	mock := &mockAccessTokenRepository{
		revokeErr: errors.New("database unavailable"),
	}

	service := NewAccessTokenService(mock)

	err := service.Revoke(
		context.Background(),
		pgtype.UUID{
			Bytes: [16]byte{2},
			Valid: true,
		},
		pgtype.UUID{
			Bytes: [16]byte{1},
			Valid: true,
		},
	)

	if err == nil {
		t.Fatal("expected a database error")
	}

	if !errors.Is(err, mock.revokeErr) {
		t.Fatalf("expected wrapped database error, got %v", err)
	}
}

func TestValidateAccessTokenUpdateLastUsedError(t *testing.T) {
	rawToken, err := GenerateAccessToken()
	if err != nil {
		t.Fatalf("generate access token: %v", err)
	}

	tokenHash, err := HashAccessToken(rawToken)
	if err != nil {
		t.Fatalf("hash access token: %v", err)
	}

	tokenID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	mock := &mockAccessTokenRepository{
		foundToken: generateddb.AccessToken{
			ID:        tokenID,
			TokenHash: tokenHash,
		},
		updateErr: errors.New("database unavailable"),
	}

	service := NewAccessTokenService(mock)

	_, err = service.Validate(context.Background(), rawToken)

	if err == nil {
		t.Fatal("expected an update error")
	}

	if !errors.Is(err, mock.updateErr) {
		t.Fatalf("expected wrapped update error, got %v", err)
	}

	if mock.updatedID != tokenID {
		t.Fatal("expected last-used update to be attempted")
	}
}

func TestCreateAccessTokenInvalidScope(t *testing.T) {
	mock := &mockAccessTokenRepository{}
	service := NewAccessTokenService(mock)

	_, err := service.Create(
		context.Background(),
		pgtype.UUID{
			Bytes: [16]byte{1},
			Valid: true,
		},
		"GitHub Integration",
		[]string{"admin:delete"},
		nil,
	)

	if !errors.Is(err, ErrInvalidAccessTokenScope) {
		t.Fatalf("expected ErrInvalidAccessTokenScope, got %v", err)
	}

	if mock.createArg.Name != "" {
		t.Fatal("expected database not to receive an invalid token")
	}
}

func TestCreateAccessTokenDuplicateScopes(t *testing.T) {
	mock := &mockAccessTokenRepository{}
	service := NewAccessTokenService(mock)

	_, err := service.Create(
		context.Background(),
		pgtype.UUID{
			Bytes: [16]byte{1},
			Valid: true,
		},
		"GitHub Integration",
		[]string{"applications:read", "applications:read"},
		nil,
	)

	if !errors.Is(err, ErrInvalidAccessTokenScope) {
		t.Fatalf("expected ErrInvalidAccessTokenScope, got %v", err)
	}

	if mock.createArg.Name != "" {
		t.Fatal("expected database not to receive duplicate scopes")
	}
}
