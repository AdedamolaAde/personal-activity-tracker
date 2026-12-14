package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrInvalidAccessToken      = errors.New("invalid or expired access token")
	ErrAccessTokenNotFound     = errors.New("access token not found")
	ErrInvalidAccessTokenName  = errors.New("access token name cannot be empty")
	ErrInvalidAccessTokenScope = errors.New("invalid access token scope")
)

type AccessTokenRepository interface {
	CreateAccessToken(
		ctx context.Context,
		arg generateddb.CreateAccessTokenParams,
	) (generateddb.AccessToken, error)

	GetAccessTokenByHash(
		ctx context.Context,
		tokenHash string,
	) (generateddb.AccessToken, error)

	ListAccessTokensForUser(
		ctx context.Context,
		userID pgtype.UUID,
	) ([]generateddb.ListAccessTokensForUserRow, error)

	RevokeAccessTokenForUser(
		ctx context.Context,
		arg generateddb.RevokeAccessTokenForUserParams,
	) (int64, error)

	UpdateAccessTokenLastUsed(
		ctx context.Context,
		id pgtype.UUID,
	) error
}

type CreatedAccessToken struct {
	ID        pgtype.UUID
	Name      string
	Scopes    []string
	ExpiresAt pgtype.Timestamptz
	CreatedAt pgtype.Timestamptz
	Token     string
}

type AccessTokenService struct {
	repo AccessTokenRepository
}

func NewAccessTokenService(repo AccessTokenRepository) *AccessTokenService {
	return &AccessTokenService{
		repo: repo,
	}
}

func (s *AccessTokenService) Create(
	ctx context.Context,
	userID pgtype.UUID,
	name string,
	scopes []string,
	expiresAt *time.Time,
) (CreatedAccessToken, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return CreatedAccessToken{}, ErrInvalidAccessTokenName
	}

	scopes = normalizeAccessTokenScopes(scopes)
	if err := validateAccessTokenScopes(scopes); err != nil {
		return CreatedAccessToken{}, err
	}

	token, err := GenerateAccessToken()
	if err != nil {
		return CreatedAccessToken{}, fmt.Errorf("generated access token: %w", err)
	}
	tokenHash, err := HashAccessToken(token)
	if err != nil {
		return CreatedAccessToken{}, fmt.Errorf("hash access token: %w", err)
	}

	if scopes == nil {
		scopes = []string{}
	}

	var expiry pgtype.Timestamptz
	if expiresAt != nil {
		expiry = pgtype.Timestamptz{
			Time:  *expiresAt,
			Valid: true,
		}
	}

	created, err := s.repo.CreateAccessToken(ctx, generateddb.CreateAccessTokenParams{
		UserID:    userID,
		Name:      name,
		TokenHash: tokenHash,
		Scopes:    scopes,
		ExpiresAt: expiry,
	})
	if err != nil {
		return CreatedAccessToken{}, fmt.Errorf("create access token: %w", err)
	}

	return CreatedAccessToken{
		ID:        created.ID,
		Name:      created.Name,
		Scopes:    created.Scopes,
		ExpiresAt: created.ExpiresAt,
		CreatedAt: created.CreatedAt,
		Token:     token,
	}, nil
}

func (s *AccessTokenService) Validate(
	ctx context.Context,
	token string,
) (generateddb.AccessToken, error) {
	tokenHash, err := HashAccessToken(token)
	if err != nil {
		return generateddb.AccessToken{}, ErrInvalidAccessToken
	}

	accessToken, err := s.repo.GetAccessTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return generateddb.AccessToken{}, ErrInvalidAccessToken
		}

		return generateddb.AccessToken{}, fmt.Errorf("get access token: %w", err)
	}

	if accessToken.RevokedAt.Valid {
		return generateddb.AccessToken{}, ErrInvalidAccessToken
	}

	if accessToken.ExpiresAt.Valid &&
		!accessToken.ExpiresAt.Time.After(time.Now()) {
		return generateddb.AccessToken{}, ErrInvalidAccessToken
	}

	if err := s.repo.UpdateAccessTokenLastUsed(ctx, accessToken.ID); err != nil {
		return generateddb.AccessToken{}, fmt.Errorf("update access token last used: %w", err)
	}

	return accessToken, nil
}

func (s *AccessTokenService) List(
	ctx context.Context,
	userID pgtype.UUID,
) ([]generateddb.ListAccessTokensForUserRow, error) {
	tokens, err := s.repo.ListAccessTokensForUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list access tokens: %w", err)
	}

	return tokens, nil
}

func (s *AccessTokenService) Revoke(
	ctx context.Context,
	tokenID pgtype.UUID,
	userID pgtype.UUID,
) error {
	rowsAffected, err := s.repo.RevokeAccessTokenForUser(
		ctx,
		generateddb.RevokeAccessTokenForUserParams{
			ID:     tokenID,
			UserID: userID,
		},
	)
	if err != nil {
		return fmt.Errorf("revoke access token: %w", err)
	}

	if rowsAffected == 0 {
		return ErrAccessTokenNotFound
	}

	return nil
}

var allowedAccessTokenScopes = map[string]struct{}{
	"activities:read":    {},
	"activities:write":   {},
	"agenda:read":        {},
	"insights:read":      {},
	"applications:read":  {},
	"applications:write": {},
	"companies:read":     {},
	"companies:write":    {},
	"dashboard:read":     {},
	"profile:read":       {},
	"profile:write":      {},
	"projects:read":      {},
	"projects:write":     {},
	"reminders:read":     {},
	"reminders:write":    {},
	"tasks:read":         {},
	"tasks:write":        {},
}

func normalizeAccessTokenScopes(scopes []string) []string {
	if scopes == nil {
		return nil
	}

	normalized := make([]string, len(scopes))
	for i, scope := range scopes {
		normalized[i] = strings.TrimSpace(scope)
	}

	return normalized
}

func validateAccessTokenScopes(scopes []string) error {
	seen := make(map[string]struct{}, len(scopes))

	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)

		if _, ok := allowedAccessTokenScopes[scope]; !ok {
			return fmt.Errorf("%w: %s", ErrInvalidAccessTokenScope, scope)
		}

		if _, exists := seen[scope]; exists {
			return fmt.Errorf("%w: duplicate scope %s", ErrInvalidAccessTokenScope, scope)
		}

		seen[scope] = struct{}{}
	}

	return nil
}
