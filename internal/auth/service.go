package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrInvalidInput         = errors.New("invalid input")
	ErrEmailAlreadyExists   = errors.New("email already exists")
	ErrInvalidCredentials   = errors.New("invalid email or password")
	ErrRegistrationDisabled = errors.New("registration is disabled")
)

// ServiceOption customizes auth services at construction time.
type ServiceOption func(*Service)

// WithRegistrationEnabled enables or disables user registration. Registration
// is enabled by default; disable it when new accounts should not be created.
func WithRegistrationEnabled(enabled bool) ServiceOption {
	return func(s *Service) {
		s.registrationEnabled = enabled
	}
}

type UserRepository interface {
	CreateUser(
		ctx context.Context,
		arg generateddb.CreateUserParams,
	) (generateddb.User, error)

	GetUserByEmail(
		ctx context.Context,
		email string,
	) (generateddb.User, error)

	GetUserByID(
		ctx context.Context,
		id pgtype.UUID,
	) (generateddb.User, error)

	UpdateUserProfile(
		ctx context.Context,
		arg generateddb.UpdateUserProfileParams,
	) (generateddb.User, error)
}

type Service struct {
	users               UserRepository
	registrationEnabled bool
}

func NewService(users UserRepository, options ...ServiceOption) *Service {
	s := &Service{
		users:               users,
		registrationEnabled: true,
	}

	for _, option := range options {
		option(s)
	}

	return s
}

type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
}

type RegisteredUser struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Timezone    string `json:"timezone"`
}

type AuthenticatedUser struct {
	ID          pgtype.UUID `json:"-"`
	Email       string      `json:"email"`
	DisplayName string      `json:"display_name"`
	Timezone    string      `json:"timezone"`
}

func (s *Service) Register(
	ctx context.Context,
	input RegisterInput,
) (RegisteredUser, error) {
	if !s.registrationEnabled {
		return RegisteredUser{}, ErrRegistrationDisabled
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))
	displayName := strings.TrimSpace(input.DisplayName)

	if email == "" || displayName == "" || input.Password == "" {
		return RegisteredUser{}, ErrInvalidInput
	}

	if utf8.RuneCountInString(input.Password) < 12 {
		return RegisteredUser{}, fmt.Errorf(
			"%w: password must contain at least 12 characters",
			ErrInvalidInput,
		)
	}

	parsedEmail, err := mail.ParseAddress(email)
	if err != nil || parsedEmail.Address != email {
		return RegisteredUser{}, fmt.Errorf(
			"%w: invalid email address",
			ErrInvalidInput,
		)
	}

	passwordHash, err := HashPassword(input.Password)
	if err != nil {
		return RegisteredUser{}, fmt.Errorf("hash password: %w", err)
	}

	user, err := s.users.CreateUser(ctx, generateddb.CreateUserParams{
		Email:        email,
		PasswordHash: passwordHash,
		DisplayName:  displayName,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" &&
			pgErr.ConstraintName == "users_email_idx" {
			return RegisteredUser{}, ErrEmailAlreadyExists
		}

		return RegisteredUser{}, fmt.Errorf("create user: %w", err)
	}

	return RegisteredUser{
		Email:       user.Email,
		DisplayName: user.DisplayName,
		Timezone:    user.Timezone,
	}, nil
}

type LoginInput struct {
	Email    string
	Password string
}

func (s *Service) Login(
	ctx context.Context,
	input LoginInput,
) (AuthenticatedUser, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))

	if email == "" || input.Password == "" {
		return AuthenticatedUser{}, ErrInvalidInput
	}

	parsedEmail, err := mail.ParseAddress(email)
	if err != nil || parsedEmail.Address != email {
		return AuthenticatedUser{}, ErrInvalidInput
	}

	user, err := s.users.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return AuthenticatedUser{}, ErrInvalidCredentials
	}

	if err != nil {
		return AuthenticatedUser{}, fmt.Errorf(
			"find user by email: %w",
			err,
		)
	}

	passwordMatches, err := VerifyPassword(
		input.Password,
		user.PasswordHash,
	)

	if err != nil {
		return AuthenticatedUser{}, fmt.Errorf(
			"verify stored password hash: %w",
			err,
		)
	}

	if !passwordMatches {
		return AuthenticatedUser{}, ErrInvalidCredentials
	}

	return AuthenticatedUser{
		ID:          user.ID,
		Email:       user.Email,
		DisplayName: user.DisplayName,
		Timezone:    user.Timezone,
	}, nil
}
