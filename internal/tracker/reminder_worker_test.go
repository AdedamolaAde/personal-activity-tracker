package tracker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5/pgtype"
)

type fakeReminderDeliverer struct {
	delivered []pgtype.UUID
	failures  map[pgtype.UUID]error
}

func (d *fakeReminderDeliverer) Deliver(
	_ context.Context,
	reminder generateddb.Reminder,
) error {
	d.delivered = append(d.delivered, reminder.ID)
	if d.failures == nil {
		return nil
	}

	return d.failures[reminder.ID]
}

func testWorkerLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestReminderWorkerRunOnceDeliversAndRecordsOutcomes(t *testing.T) {
	first := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	second := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	var (
		sentIDs    []pgtype.UUID
		failedArgs []generateddb.MarkReminderFailedParams
	)

	repo := &reminderRepoMock{
		recoverFn: func(context.Context) (int64, error) {
			return 1, nil
		},
		claimFn: func(context.Context, int32) ([]generateddb.Reminder, error) {
			return []generateddb.Reminder{
				{ID: first, Channel: "in_app"},
				{ID: second, Channel: "in_app"},
			}, nil
		},
		sentFn: func(_ context.Context, id pgtype.UUID) (int64, error) {
			sentIDs = append(sentIDs, id)
			return 1, nil
		},
		failedFn: func(
			_ context.Context,
			params generateddb.MarkReminderFailedParams,
		) (generateddb.Reminder, error) {
			failedArgs = append(failedArgs, params)
			return generateddb.Reminder{ID: params.ID, Status: "pending"}, nil
		},
	}

	deliverer := &fakeReminderDeliverer{
		failures: map[pgtype.UUID]error{
			second: errors.New("provider unavailable"),
		},
	}

	worker := NewReminderWorker(
		NewReminderService(repo),
		deliverer,
		testWorkerLogger(),
		ReminderWorkerConfig{BatchSize: 10},
	)

	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("run once: %v", err)
	}

	if len(deliverer.delivered) != 2 {
		t.Fatalf("expected 2 delivery attempts, got %d", len(deliverer.delivered))
	}
	if len(sentIDs) != 1 || sentIDs[0] != first {
		t.Fatalf("expected only the first reminder to be marked sent, got %v", sentIDs)
	}
	if len(failedArgs) != 1 || failedArgs[0].ID != second {
		t.Fatalf("expected the second reminder to be marked failed, got %v", failedArgs)
	}
	if failedArgs[0].LastError == nil || *failedArgs[0].LastError != "provider unavailable" {
		t.Fatalf("expected failure message to be recorded, got %v", failedArgs[0].LastError)
	}
}

func TestReminderWorkerRunOnceReturnsClaimError(t *testing.T) {
	repo := &reminderRepoMock{
		claimFn: func(context.Context, int32) ([]generateddb.Reminder, error) {
			return nil, errors.New("database unavailable")
		},
	}

	worker := NewReminderWorker(
		NewReminderService(repo),
		&fakeReminderDeliverer{},
		testWorkerLogger(),
		ReminderWorkerConfig{},
	)

	if err := worker.RunOnce(context.Background()); err == nil {
		t.Fatal("expected claim error")
	}
}

func TestInAppReminderDelivererChannels(t *testing.T) {
	deliverer := NewInAppReminderDeliverer(testWorkerLogger())

	if err := deliverer.Deliver(context.Background(), generateddb.Reminder{Channel: "in_app"}); err != nil {
		t.Fatalf("expected in_app delivery to succeed, got %v", err)
	}

	if err := deliverer.Deliver(context.Background(), generateddb.Reminder{Channel: "email"}); err == nil {
		t.Fatal("expected email delivery to fail without a provider")
	}

	if err := deliverer.Deliver(context.Background(), generateddb.Reminder{Channel: "sms"}); err == nil {
		t.Fatal("expected unsupported channel to fail")
	}
}
