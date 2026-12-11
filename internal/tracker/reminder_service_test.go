package tracker

import (
	"context"
	"errors"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestScheduleReminderDefaultsToInApp(t *testing.T) {
	var received generateddb.CreateReminderParams

	repo := &reminderRepoMock{
		createFn: func(_ context.Context, p generateddb.CreateReminderParams) (generateddb.Reminder, error) {
			received = p
			return generateddb.Reminder{ID: handlerTestRecordID, Status: "pending"}, nil
		},
	}

	service := NewReminderService(repo)
	remindAt := time.Now().Add(time.Hour)

	_, err := service.Schedule(context.Background(), handlerTestUserID, ScheduleReminderInput{
		ApplicationID: handlerTestRecordID,
		RemindAt:      remindAt,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if received.Channel == nil || *received.Channel != "in_app" {
		t.Fatalf("expected in_app channel, got %v", received.Channel)
	}
	if !received.DeliverAfter.Valid || !received.DeliverAfter.Time.Equal(remindAt) {
		t.Fatalf("expected deliver_after to default to remind_at")
	}
	if received.TaskID.Valid {
		t.Fatalf("expected no task id")
	}
	if !received.ApplicationID.Valid {
		t.Fatalf("expected application id")
	}
}

func TestScheduleReminderDefaultsToInAppWhenEmailPreferenceEnabled(t *testing.T) {
	var received generateddb.CreateReminderParams

	repo := &reminderRepoMock{
		userFn: func(_ context.Context, id pgtype.UUID) (generateddb.User, error) {
			return generateddb.User{
				ID:             id,
				EmailReminders: true,
			}, nil
		},
		createFn: func(
			_ context.Context,
			p generateddb.CreateReminderParams,
		) (generateddb.Reminder, error) {
			received = p
			return generateddb.Reminder{ID: handlerTestRecordID}, nil
		},
	}

	service := NewReminderService(repo)

	_, err := service.Schedule(
		context.Background(),
		handlerTestUserID,
		ScheduleReminderInput{
			TaskID:   handlerTestRecordID,
			RemindAt: time.Now().Add(time.Hour),
		},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if received.Channel == nil || *received.Channel != "in_app" {
		t.Fatalf("expected in_app channel, got %v", received.Channel)
	}
}

func TestScheduleReminderRejectsEmailWhenDisabled(t *testing.T) {
	repo := &reminderRepoMock{}
	service := NewReminderService(repo)
	channel := "email"

	_, err := service.Schedule(context.Background(), handlerTestUserID, ScheduleReminderInput{
		TaskID:   handlerTestRecordID,
		RemindAt: time.Now().Add(time.Hour),
		Channel:  &channel,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestScheduleReminderRequiresExactlyOneParent(t *testing.T) {
	repo := &reminderRepoMock{}
	service := NewReminderService(repo)

	_, err := service.Schedule(context.Background(), handlerTestUserID, ScheduleReminderInput{
		TaskID:        handlerTestRecordID,
		ApplicationID: handlerTestRecordID,
		RemindAt:      time.Now().Add(time.Hour),
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for two parents, got %v", err)
	}

	_, err = service.Schedule(context.Background(), handlerTestUserID, ScheduleReminderInput{
		RemindAt: time.Now().Add(time.Hour),
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for no parent, got %v", err)
	}
}

func TestScheduleReminderRequiresRemindAt(t *testing.T) {
	service := NewReminderService(&reminderRepoMock{})

	_, err := service.Schedule(context.Background(), handlerTestUserID, ScheduleReminderInput{
		TaskID: handlerTestRecordID,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestScheduleReminderMapsForeignKeyViolationToNotFound(t *testing.T) {
	repo := &reminderRepoMock{
		createFn: func(
			context.Context,
			generateddb.CreateReminderParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{}, &pgconn.PgError{Code: "23503"}
		},
	}

	service := NewReminderService(repo)

	_, err := service.Schedule(context.Background(), handlerTestUserID, ScheduleReminderInput{
		ApplicationID: handlerTestRecordID,
		RemindAt:      time.Now().Add(time.Hour),
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestAcknowledgeReminderNotSentIsInvalid(t *testing.T) {
	repo := &reminderRepoMock{
		ackFn: func(
			context.Context,
			generateddb.AcknowledgeReminderParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{}, pgx.ErrNoRows
		},
		getFn: func(
			context.Context,
			generateddb.GetReminderByIDParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{Status: "pending"}, nil
		},
	}

	service := NewReminderService(repo)

	_, err := service.Acknowledge(context.Background(), handlerTestRecordID, handlerTestUserID)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestAcknowledgeReminderMissingIsNotFound(t *testing.T) {
	repo := &reminderRepoMock{
		ackFn: func(
			context.Context,
			generateddb.AcknowledgeReminderParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{}, pgx.ErrNoRows
		},
		getFn: func(
			context.Context,
			generateddb.GetReminderByIDParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{}, pgx.ErrNoRows
		},
	}

	service := NewReminderService(repo)

	_, err := service.Acknowledge(context.Background(), handlerTestRecordID, handlerTestUserID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCancelReminderMissingIsNotFound(t *testing.T) {
	repo := &reminderRepoMock{
		cancelFn: func(
			context.Context,
			generateddb.CancelReminderParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{}, pgx.ErrNoRows
		},
		getFn: func(
			context.Context,
			generateddb.GetReminderByIDParams,
		) (generateddb.Reminder, error) {
			return generateddb.Reminder{}, pgx.ErrNoRows
		},
	}

	service := NewReminderService(repo)

	_, err := service.Cancel(context.Background(), handlerTestRecordID, handlerTestUserID)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestClaimDueClampsBatchSize(t *testing.T) {
	var received int32

	repo := &reminderRepoMock{
		claimFn: func(_ context.Context, batchSize int32) ([]generateddb.Reminder, error) {
			received = batchSize
			return nil, nil
		},
	}

	service := NewReminderService(repo)

	if _, err := service.ClaimDue(context.Background(), 0); err != nil {
		t.Fatalf("claim due: %v", err)
	}
	if received != defaultReminderBatchSize {
		t.Fatalf("expected default batch size %d, got %d", defaultReminderBatchSize, received)
	}

	if _, err := service.ClaimDue(context.Background(), 1000); err != nil {
		t.Fatalf("claim due: %v", err)
	}
	if received != maxReminderBatchSize {
		t.Fatalf("expected max batch size %d, got %d", maxReminderBatchSize, received)
	}
}

func TestListRemindersValidatesFilters(t *testing.T) {
	service := NewReminderService(&reminderRepoMock{})

	status := "unknown"
	_, err := service.List(context.Background(), handlerTestUserID, ListRemindersInput{
		Status: &status,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for status, got %v", err)
	}

	channel := "sms"
	_, err = service.List(context.Background(), handlerTestUserID, ListRemindersInput{
		Channel: &channel,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for channel, got %v", err)
	}
}

func TestScheduleReminderRejectsEmailWhenEnabled(t *testing.T) {
	repo := &reminderRepoMock{
		userFn: func(_ context.Context, id pgtype.UUID) (generateddb.User, error) {
			return generateddb.User{
				ID:             id,
				EmailReminders: true,
			}, nil
		},
	}

	service := NewReminderService(repo)
	channel := "email"

	_, err := service.Schedule(
		context.Background(),
		handlerTestUserID,
		ScheduleReminderInput{
			TaskID:   handlerTestRecordID,
			RemindAt: time.Now().Add(time.Hour),
			Channel:  &channel,
		},
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestScheduleReminderUsesEmailPreferenceWhenDeliveryEnabled(t *testing.T) {
	var received generateddb.CreateReminderParams

	repo := &reminderRepoMock{
		userFn: func(_ context.Context, id pgtype.UUID) (generateddb.User, error) {
			return generateddb.User{
				ID:             id,
				EmailReminders: true,
			}, nil
		},
		createFn: func(
			_ context.Context,
			p generateddb.CreateReminderParams,
		) (generateddb.Reminder, error) {
			received = p
			return generateddb.Reminder{ID: handlerTestRecordID}, nil
		},
	}

	service := NewReminderService(repo, WithEmailDeliveryEnabled(true))

	_, err := service.Schedule(
		context.Background(),
		handlerTestUserID,
		ScheduleReminderInput{
			TaskID:   handlerTestRecordID,
			RemindAt: time.Now().Add(time.Hour),
		},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if received.Channel == nil || *received.Channel != "email" {
		t.Fatalf("expected email channel, got %v", received.Channel)
	}
}

func TestScheduleReminderAllowsExplicitEmailWhenDeliveryEnabled(t *testing.T) {
	var received generateddb.CreateReminderParams

	repo := &reminderRepoMock{
		createFn: func(
			_ context.Context,
			p generateddb.CreateReminderParams,
		) (generateddb.Reminder, error) {
			received = p
			return generateddb.Reminder{ID: handlerTestRecordID}, nil
		},
	}

	service := NewReminderService(repo, WithEmailDeliveryEnabled(true))
	channel := "email"

	_, err := service.Schedule(
		context.Background(),
		handlerTestUserID,
		ScheduleReminderInput{
			TaskID:   handlerTestRecordID,
			RemindAt: time.Now().Add(time.Hour),
			Channel:  &channel,
		},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if received.Channel == nil || *received.Channel != "email" {
		t.Fatalf("expected email channel, got %v", received.Channel)
	}
}
