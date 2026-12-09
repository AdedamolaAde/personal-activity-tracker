package auth

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	maxDisplayNameLength     = 100
	maxTimezoneLength        = 64
	maxReminderOffsets       = 20
	maxReminderOffsetMinutes = 365 * 24 * 60
)

// UserProfile is the settings surface returned by GET /api/v1/me. It never
// includes the password hash.
type UserProfile struct {
	ID                     pgtype.UUID `json:"id"`
	Email                  string      `json:"email"`
	DisplayName            string      `json:"display_name"`
	Timezone               string      `json:"timezone"`
	EmailReminders         bool        `json:"email_reminders"`
	ReminderOffsetsMinutes []int32     `json:"reminder_offsets_minutes"`
	CreatedAt              time.Time   `json:"created_at"`
	UpdatedAt              time.Time   `json:"updated_at"`
}

// UpdateProfileInput uses pointers so an omitted field keeps its stored value
// while an explicit false or zero-length value is visible to validation.
type UpdateProfileInput struct {
	DisplayName            *string
	Timezone               *string
	EmailReminders         *bool
	ReminderOffsetsMinutes *[]int32
}

// GetProfile returns the authenticated user's profile and settings.
func (s *Service) GetProfile(
	ctx context.Context,
	userID pgtype.UUID,
) (UserProfile, error) {
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return UserProfile{}, fmt.Errorf("get user profile: %w", err)
	}

	return profileFromUser(user), nil
}

// UpdateProfile validates and applies a partial settings update.
func (s *Service) UpdateProfile(
	ctx context.Context,
	userID pgtype.UUID,
	input UpdateProfileInput,
) (UserProfile, error) {
	params := generateddb.UpdateUserProfileParams{ID: userID}

	if input.DisplayName != nil {
		displayName := strings.TrimSpace(*input.DisplayName)
		if displayName == "" {
			return UserProfile{}, fmt.Errorf(
				"%w: display_name is required",
				ErrInvalidInput,
			)
		}
		if utf8.RuneCountInString(displayName) > maxDisplayNameLength {
			return UserProfile{}, fmt.Errorf(
				"%w: display_name must be at most %d characters",
				ErrInvalidInput,
				maxDisplayNameLength,
			)
		}

		params.DisplayName = &displayName
	}

	if input.Timezone != nil {
		timezone := strings.TrimSpace(*input.Timezone)
		if err := validateTimezone(timezone); err != nil {
			return UserProfile{}, err
		}

		params.Timezone = &timezone
	}

	if input.EmailReminders != nil {
		params.EmailReminders = input.EmailReminders
	}

	if input.ReminderOffsetsMinutes != nil {
		offsets, err := normalizeReminderOffsets(*input.ReminderOffsetsMinutes)
		if err != nil {
			return UserProfile{}, err
		}

		params.ReminderOffsetsMinutes = offsets
	}

	if params.DisplayName == nil &&
		params.Timezone == nil &&
		params.EmailReminders == nil &&
		params.ReminderOffsetsMinutes == nil {
		return UserProfile{}, fmt.Errorf(
			"%w: at least one profile field is required",
			ErrInvalidInput,
		)
	}

	user, err := s.users.UpdateUserProfile(ctx, params)
	if err != nil {
		return UserProfile{}, fmt.Errorf("update user profile: %w", err)
	}

	return profileFromUser(user), nil
}

func profileFromUser(user generateddb.User) UserProfile {
	offsets := user.ReminderOffsetsMinutes
	if offsets == nil {
		offsets = []int32{}
	}

	return UserProfile{
		ID:                     user.ID,
		Email:                  user.Email,
		DisplayName:            user.DisplayName,
		Timezone:               user.Timezone,
		EmailReminders:         user.EmailReminders,
		ReminderOffsetsMinutes: offsets,
		CreatedAt:              user.CreatedAt.Time,
		UpdatedAt:              user.UpdatedAt.Time,
	}
}

func validateTimezone(timezone string) error {
	if timezone == "" {
		return fmt.Errorf("%w: timezone is required", ErrInvalidInput)
	}
	if len(timezone) > maxTimezoneLength {
		return fmt.Errorf(
			"%w: timezone must be at most %d characters",
			ErrInvalidInput,
			maxTimezoneLength,
		)
	}
	if timezone == "Local" {
		return fmt.Errorf(
			"%w: timezone must be an IANA name such as Africa/Lagos",
			ErrInvalidInput,
		)
	}
	if _, err := time.LoadLocation(timezone); err != nil {
		return fmt.Errorf(
			"%w: unknown timezone %q",
			ErrInvalidInput,
			timezone,
		)
	}

	return nil
}

func normalizeReminderOffsets(offsets []int32) ([]int32, error) {
	if len(offsets) == 0 {
		return nil, fmt.Errorf(
			"%w: reminder_offsets_minutes must contain at least one offset",
			ErrInvalidInput,
		)
	}
	if len(offsets) > maxReminderOffsets {
		return nil, fmt.Errorf(
			"%w: reminder_offsets_minutes may contain at most %d offsets",
			ErrInvalidInput,
			maxReminderOffsets,
		)
	}

	normalized := make([]int32, len(offsets))
	seen := make(map[int32]struct{}, len(offsets))

	for index, offset := range offsets {
		if offset < 0 || offset > maxReminderOffsetMinutes {
			return nil, fmt.Errorf(
				"%w: reminder offset must be between 0 and %d minutes",
				ErrInvalidInput,
				maxReminderOffsetMinutes,
			)
		}
		if _, duplicate := seen[offset]; duplicate {
			return nil, fmt.Errorf(
				"%w: duplicate reminder offset %d",
				ErrInvalidInput,
				offset,
			)
		}

		seen[offset] = struct{}{}
		normalized[index] = offset
	}

	sort.Slice(normalized, func(i, j int) bool {
		return normalized[i] > normalized[j]
	})

	return normalized, nil
}

// IsProfileNotFound reports whether the service could not find the user.
func IsProfileNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
