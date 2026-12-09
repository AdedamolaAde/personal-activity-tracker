package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestGetProfileSuccess(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{7}, Valid: true}
	now := time.Now().UTC()

	mock := &mockUserCreator{
		profileUser: generateddb.User{
			ID:                     userID,
			Email:                  "person@example.com",
			DisplayName:            "Person",
			Timezone:               "Europe/London",
			EmailReminders:         true,
			ReminderOffsetsMinutes: []int32{10080, 2880, 1440},
			CreatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
		},
	}

	profile, err := NewService(mock).GetProfile(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetProfile() error = %v", err)
	}

	if profile.ID != userID {
		t.Fatalf("unexpected id: %s", profile.ID)
	}
	if profile.Email != "person@example.com" || profile.DisplayName != "Person" {
		t.Fatalf("unexpected profile: %+v", profile)
	}
	if !profile.EmailReminders {
		t.Fatal("expected email reminders to be enabled")
	}
	if len(profile.ReminderOffsetsMinutes) != 3 {
		t.Fatalf("unexpected offsets: %v", profile.ReminderOffsetsMinutes)
	}
}

func TestGetProfileNotFound(t *testing.T) {
	mock := &mockUserCreator{profileErr: pgx.ErrNoRows}

	_, err := NewService(mock).GetProfile(context.Background(), pgtype.UUID{Valid: true})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !IsProfileNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestUpdateProfileNormalizesAndReturnsSettings(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{8}, Valid: true}
	now := time.Now().UTC()

	mock := &mockUserCreator{
		updatedUser: generateddb.User{
			ID:                     userID,
			Email:                  "person@example.com",
			DisplayName:            "New Name",
			Timezone:               "Europe/London",
			EmailReminders:         true,
			ReminderOffsetsMinutes: []int32{10080, 2880, 1440},
			CreatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
		},
	}

	displayName := "  New Name  "
	timezone := " Europe/London "
	emailReminders := true
	offsets := []int32{1440, 10080, 2880}

	profile, err := NewService(mock).UpdateProfile(
		context.Background(),
		userID,
		UpdateProfileInput{
			DisplayName:            &displayName,
			Timezone:               &timezone,
			EmailReminders:         &emailReminders,
			ReminderOffsetsMinutes: &offsets,
		},
	)
	if err != nil {
		t.Fatalf("UpdateProfile() error = %v", err)
	}

	if mock.updateArg.DisplayName == nil || *mock.updateArg.DisplayName != "New Name" {
		t.Fatalf("unexpected display name argument: %v", mock.updateArg.DisplayName)
	}
	if mock.updateArg.Timezone == nil || *mock.updateArg.Timezone != "Europe/London" {
		t.Fatalf("unexpected timezone argument: %v", mock.updateArg.Timezone)
	}
	if mock.updateArg.EmailReminders == nil || !*mock.updateArg.EmailReminders {
		t.Fatalf("unexpected email reminders argument: %v", mock.updateArg.EmailReminders)
	}
	if got := mock.updateArg.ReminderOffsetsMinutes; len(got) != 3 ||
		got[0] != 10080 || got[1] != 2880 || got[2] != 1440 {
		t.Fatalf("expected sorted offsets, got %v", got)
	}
	if profile.DisplayName != "New Name" || !profile.EmailReminders {
		t.Fatalf("unexpected returned profile: %+v", profile)
	}
}

func TestUpdateProfileAllowsPartialUpdate(t *testing.T) {
	emailReminders := true

	mock := &mockUserCreator{
		updatedUser: generateddb.User{
			EmailReminders:         true,
			ReminderOffsetsMinutes: []int32{10080},
		},
	}

	_, err := NewService(mock).UpdateProfile(
		context.Background(),
		pgtype.UUID{Valid: true},
		UpdateProfileInput{EmailReminders: &emailReminders},
	)
	if err != nil {
		t.Fatalf("UpdateProfile() error = %v", err)
	}

	if mock.updateArg.DisplayName != nil || mock.updateArg.Timezone != nil {
		t.Fatalf("expected omitted fields to stay nil: %+v", mock.updateArg)
	}
	if mock.updateArg.ReminderOffsetsMinutes != nil {
		t.Fatalf("expected omitted offsets to stay nil")
	}
}

func TestUpdateProfileValidation(t *testing.T) {
	tooManyOffsets := make([]int32, maxReminderOffsets+1)
	for index := range tooManyOffsets {
		tooManyOffsets[index] = int32(index + 1)
	}

	emptyName := "   "
	longName := strings.Repeat("a", maxDisplayNameLength+1)
	localTimezone := "Local"
	unknownTimezone := "Not/AZone"
	emptyTimezone := "   "
	negativeOffset := []int32{-1}
	largeOffset := []int32{maxReminderOffsetMinutes + 1}
	duplicateOffsets := []int32{1440, 1440}
	emptyOffsets := []int32{}

	tests := []struct {
		name  string
		input UpdateProfileInput
	}{
		{name: "empty body", input: UpdateProfileInput{}},
		{name: "blank display name", input: UpdateProfileInput{DisplayName: &emptyName}},
		{name: "long display name", input: UpdateProfileInput{DisplayName: &longName}},
		{name: "blank timezone", input: UpdateProfileInput{Timezone: &emptyTimezone}},
		{name: "local timezone", input: UpdateProfileInput{Timezone: &localTimezone}},
		{name: "unknown timezone", input: UpdateProfileInput{Timezone: &unknownTimezone}},
		{name: "empty offsets", input: UpdateProfileInput{ReminderOffsetsMinutes: &emptyOffsets}},
		{name: "too many offsets", input: UpdateProfileInput{ReminderOffsetsMinutes: &tooManyOffsets}},
		{name: "negative offset", input: UpdateProfileInput{ReminderOffsetsMinutes: &negativeOffset}},
		{name: "large offset", input: UpdateProfileInput{ReminderOffsetsMinutes: &largeOffset}},
		{name: "duplicate offsets", input: UpdateProfileInput{ReminderOffsetsMinutes: &duplicateOffsets}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mock := &mockUserCreator{}

			_, err := NewService(mock).UpdateProfile(
				context.Background(),
				pgtype.UUID{Valid: true},
				test.input,
			)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
			if mock.updateArg.ID != (pgtype.UUID{}) {
				t.Fatal("repository must not be called for invalid input")
			}
		})
	}
}
