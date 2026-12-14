package auth

import (
	"context"
	"errors"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type mockUserCreator struct {
	user         generateddb.User
	existingUser generateddb.User
	profileUser  generateddb.User
	updatedUser  generateddb.User
	err          error
	lookupErr    error
	profileErr   error
	updateErr    error
	arg          generateddb.CreateUserParams
	updateArg    generateddb.UpdateUserProfileParams
	created      bool
}

func (m *mockUserCreator) CreateUser(
	ctx context.Context,
	arg generateddb.CreateUserParams,
) (generateddb.User, error) {
	m.created = true
	m.arg = arg
	return m.user, m.err
}

func (m *mockUserCreator) GetUserByEmail(
	ctx context.Context,
	email string,
) (generateddb.User, error) {
	return m.existingUser, m.lookupErr
}

func (m *mockUserCreator) GetUserByID(
	ctx context.Context,
	id pgtype.UUID,
) (generateddb.User, error) {
	if m.profileErr != nil {
		return generateddb.User{}, m.profileErr
	}

	user := m.profileUser
	if user.ID == (pgtype.UUID{}) {
		user.ID = id
	}

	return user, nil
}

func (m *mockUserCreator) UpdateUserProfile(
	ctx context.Context,
	arg generateddb.UpdateUserProfileParams,
) (generateddb.User, error) {
	m.updateArg = arg
	return m.updatedUser, m.updateErr
}

func TestRegisterSuccess(t *testing.T) {
	mock := &mockUserCreator{
		user: generateddb.User{
			ID:          pgtype.UUID{Valid: true},
			Email:       "test@example.com",
			DisplayName: "Test User",
			Timezone:    "Africa/Lagos",
		},
	}

	service := NewService(mock)

	result, err := service.Register(context.Background(), RegisterInput{
		Email:       " TEST@EXAMPLE.COM ",
		Password:    "SecurePassword123",
		DisplayName: " Test User ",
	})

	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if result.Email != "test@example.com" {
		t.Errorf("unexpected email: %s", result.Email)
	}

	if result.DisplayName != "Test User" {
		t.Errorf("unexpected display name: %s", result.DisplayName)
	}

	if result.Timezone != "Africa/Lagos" {
		t.Errorf("unexpected timezone: %s", result.Timezone)
	}

	if mock.arg.PasswordHash == "SecurePassword123" ||
		mock.arg.PasswordHash == "" {
		t.Error("password was not properly hashed")
	}
}

func TestRegisterInvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		input RegisterInput
	}{
		{
			name: "empty email",
			input: RegisterInput{
				Password:    "SecurePassword123",
				DisplayName: "Test User",
			},
		},
		{
			name: "empty password",
			input: RegisterInput{
				Email:       "test@example.com",
				DisplayName: "Test User",
			},
		},
		{
			name: "empty display name",
			input: RegisterInput{
				Email:    "test@example.com",
				Password: "SecurePassword123",
			},
		},
		{
			name: "short password",
			input: RegisterInput{
				Email:       "test@example.com",
				Password:    "short",
				DisplayName: "Test User",
			},
		},
		{
			name: "invalid email",
			input: RegisterInput{
				Email:       "not-an-email",
				Password:    "SecurePassword123",
				DisplayName: "Test User",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockUserCreator{}
			service := NewService(mock)

			_, err := service.Register(context.Background(), tt.input)

			if !errors.Is(err, ErrInvalidInput) {
				t.Errorf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestRegisterDuplicateEmail(t *testing.T) {
	mock := &mockUserCreator{
		err: &pgconn.PgError{
			Code:           "23505",
			ConstraintName: "users_email_idx",
		},
	}

	service := NewService(mock)

	_, err := service.Register(context.Background(), RegisterInput{
		Email:       "test@example.com",
		Password:    "SecurePassword123",
		DisplayName: "Test User",
	})

	if !errors.Is(err, ErrEmailAlreadyExists) {
		t.Errorf("expected ErrEmailAlreadyExists, got %v", err)
	}
}

func TestRegisterOtherUniqueViolation(t *testing.T) {
	mock := &mockUserCreator{
		err: &pgconn.PgError{
			Code:           "23505",
			ConstraintName: "some_other_unique_constraint",
		},
	}

	service := NewService(mock)

	_, err := service.Register(context.Background(), RegisterInput{
		Email:       "test@example.com",
		Password:    "SecurePassword123",
		DisplayName: "Test User",
	})

	if errors.Is(err, ErrEmailAlreadyExists) {
		t.Fatal("unrelated unique violation should not be treated as duplicate email")
	}

	if err == nil {
		t.Fatal("expected database error")
	}
}

func TestLoginSuccess(t *testing.T) {
	password := "SecurePassword123"

	passwordHash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	mock := &mockUserCreator{
		existingUser: generateddb.User{
			Email:        "test@example.com",
			PasswordHash: passwordHash,
			DisplayName:  "Test User",
			Timezone:     "Africa/Lagos",
		},
	}

	service := NewService(mock)

	result, err := service.Login(context.Background(), LoginInput{
		Email:    "TEST@EXAMPLE.COM ",
		Password: password,
	})

	if err != nil {
		t.Fatalf("Login() error =%v", err)
	}

	if result.Email != "test@example.com" {
		t.Errorf("unexpected email: %s", result.Email)
	}

	if result.DisplayName != "Test User" {
		t.Errorf("unexpected display name: %s", result.DisplayName)
	}

	if result.Timezone != "Africa/Lagos" {
		t.Errorf("unexpected timezone: %s", result.Timezone)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	passwordHash, err := HashPassword("SecurePassword123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	mock := &mockUserCreator{
		existingUser: generateddb.User{
			Email:        "test@example.com",
			PasswordHash: passwordHash,
		},
	}

	service := NewService(mock)

	_, err = service.Login(context.Background(), LoginInput{
		Email:    "test@example.com",
		Password: "WrongPassword123",
	})

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentails, got %v", err)
	}
}

func TestLoginUserNotFound(t *testing.T) {
	mock := &mockUserCreator{
		lookupErr: pgx.ErrNoRows,
	}

	service := NewService(mock)

	_, err := service.Login(context.Background(), LoginInput{
		Email:    "unknown@example.com",
		Password: "SecurePassword123",
	})

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestLoginInvalidInput(t *testing.T) {
	test := []struct {
		name  string
		input LoginInput
	}{
		{
			name: "empty email",
			input: LoginInput{
				Password: "SecurePassword123",
			},
		},
		{
			name: "empty password",
			input: LoginInput{
				Email: "test@example.com",
			},
		},
		{
			name: "invalid email",
			input: LoginInput{
				Email:    "not-an-email",
				Password: "SecurePassword123",
			},
		},
	}

	for _, test := range test {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(&mockUserCreator{})

			_, err := service.Login(
				context.Background(),
				test.input,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}
