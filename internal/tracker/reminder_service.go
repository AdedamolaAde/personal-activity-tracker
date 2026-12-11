package tracker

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

var reminderChannels = []string{"in_app", "email"}

var reminderStatuses = []string{
	"pending", "processing", "sent", "failed", "cancelled",
}

const (
	defaultReminderPageLimit = 20
	maxReminderBatchSize     = 100
	defaultReminderBatchSize = 50
)

// ReminderRepository is the persistence surface used by the reminder service
// and the reminder worker.
type ReminderRepository interface {
	CreateReminder(context.Context, generateddb.CreateReminderParams) (generateddb.Reminder, error)
	GetReminderByID(context.Context, generateddb.GetReminderByIDParams) (generateddb.Reminder, error)
	ListReminders(context.Context, generateddb.ListRemindersParams) ([]generateddb.Reminder, error)
	CountReminders(context.Context, generateddb.CountRemindersParams) (int64, error)
	AcknowledgeReminder(context.Context, generateddb.AcknowledgeReminderParams) (generateddb.Reminder, error)
	CancelReminder(context.Context, generateddb.CancelReminderParams) (generateddb.Reminder, error)
	ClaimDueReminders(context.Context, int32) ([]generateddb.Reminder, error)
	MarkReminderSent(context.Context, pgtype.UUID) (int64, error)
	MarkReminderFailed(context.Context, generateddb.MarkReminderFailedParams) (generateddb.Reminder, error)
	RecoverStuckReminders(context.Context) (int64, error)
	GetReminderQueueStats(context.Context) (generateddb.GetReminderQueueStatsRow, error)
	GetUserByID(context.Context, pgtype.UUID) (generateddb.User, error)
}

// ReminderService manages user-facing reminders and the state transitions the
// worker needs to deliver them safely.
type ReminderService struct {
	reminders            ReminderRepository
	emailDeliveryEnabled bool
}

func NewReminderService(
	repo ReminderRepository,
	options ...ServiceOption,
) *ReminderService {
	return &ReminderService{
		reminders:            repo,
		emailDeliveryEnabled: newServiceOptions(options).emailDeliveryEnabled,
	}
}

type ScheduleReminderInput struct {
	TaskID        pgtype.UUID
	ApplicationID pgtype.UUID
	RemindAt      time.Time
	DeliverAfter  pgtype.Timestamptz
	Channel       *string
}

type ListRemindersInput struct {
	Status        *string
	Channel       *string
	ApplicationID pgtype.UUID
	TaskID        pgtype.UUID
	Unread        *bool
	RemindFrom    pgtype.Timestamptz
	RemindTo      pgtype.Timestamptz
	PageOffset    int32
	PageLimit     int32
}

func (s *ReminderService) Schedule(
	ctx context.Context,
	userID pgtype.UUID,
	input ScheduleReminderInput,
) (generateddb.Reminder, error) {
	if input.RemindAt.IsZero() {
		return generateddb.Reminder{}, fmt.Errorf(
			"%w: remind_at is required",
			ErrInvalidInput,
		)
	}

	if input.TaskID.Valid == input.ApplicationID.Valid {
		return generateddb.Reminder{}, fmt.Errorf(
			"%w: exactly one of task_id or application_id is required",
			ErrInvalidInput,
		)
	}

	if input.Channel != nil {
		trimmed := strings.TrimSpace(*input.Channel)
		input.Channel = &trimmed
	}

	if err := validateOptionalEnum("channel", input.Channel, reminderChannels...); err != nil {
		return generateddb.Reminder{}, err
	}

	user, err := s.reminders.GetUserByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Reminder{}, ErrNotFound
	}
	if err != nil {
		return generateddb.Reminder{}, fmt.Errorf("load reminder owner: %w", err)
	}

	channel := "in_app"
	if s.emailDeliveryEnabled && user.EmailReminders {
		channel = "email"
	}

	if input.Channel != nil {
		channel = *input.Channel
	}

	if channel == "email" && !s.emailDeliveryEnabled {
		return generateddb.Reminder{}, fmt.Errorf(
			"%w: email reminder delivery is not configured",
			ErrInvalidInput,
		)
	}

	deliverAfter := input.DeliverAfter
	if !deliverAfter.Valid {
		deliverAfter = pgtype.Timestamptz{
			Time:  input.RemindAt,
			Valid: true,
		}
	}

	result, err := s.reminders.CreateReminder(ctx, generateddb.CreateReminderParams{
		UserID:        userID,
		TaskID:        optionalUUID(input.TaskID),
		ApplicationID: optionalUUID(input.ApplicationID),
		RemindAt: pgtype.Timestamptz{
			Time:  input.RemindAt,
			Valid: true,
		},
		DeliverAfter: deliverAfter,
		Channel:      &channel,
	})
	if err != nil {
		return generateddb.Reminder{}, mapDatabaseError(fmt.Errorf("create reminder: %w", err))
	}

	return result, nil
}

func (s *ReminderService) Get(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Reminder, error) {
	result, err := s.reminders.GetReminderByID(ctx, generateddb.GetReminderByIDParams{
		ID:     id,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Reminder{}, ErrNotFound
	}
	if err != nil {
		return generateddb.Reminder{}, fmt.Errorf("get reminder: %w", err)
	}

	return result, nil
}

func (s *ReminderService) List(
	ctx context.Context,
	userID pgtype.UUID,
	input ListRemindersInput,
) ([]generateddb.Reminder, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("status", input.Status, reminderStatuses...); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("channel", input.Channel, reminderChannels...); err != nil {
		return nil, err
	}

	if input.PageLimit == 0 {
		input.PageLimit = defaultReminderPageLimit
	}

	result, err := s.reminders.ListReminders(ctx, generateddb.ListRemindersParams{
		UserID:        userID,
		Status:        optionalString(input.Status),
		Channel:       optionalString(input.Channel),
		ApplicationID: optionalUUID(input.ApplicationID),
		TaskID:        optionalUUID(input.TaskID),
		Unread:        input.Unread,
		RemindFrom:    input.RemindFrom,
		RemindTo:      input.RemindTo,
		PageOffset:    input.PageOffset,
		PageLimit:     input.PageLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("list reminders: %w", err)
	}

	return result, nil
}

func (s *ReminderService) Count(
	ctx context.Context,
	userID pgtype.UUID,
	input ListRemindersInput,
) (int64, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("status", input.Status, reminderStatuses...); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("channel", input.Channel, reminderChannels...); err != nil {
		return 0, err
	}

	result, err := s.reminders.CountReminders(ctx, generateddb.CountRemindersParams{
		UserID:        userID,
		Status:        optionalString(input.Status),
		Channel:       optionalString(input.Channel),
		ApplicationID: optionalUUID(input.ApplicationID),
		TaskID:        optionalUUID(input.TaskID),
		Unread:        input.Unread,
		RemindFrom:    input.RemindFrom,
		RemindTo:      input.RemindTo,
	})
	if err != nil {
		return 0, fmt.Errorf("count reminders: %w", err)
	}

	return result, nil
}

func (s *ReminderService) Acknowledge(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Reminder, error) {
	result, err := s.reminders.AcknowledgeReminder(
		ctx,
		generateddb.AcknowledgeReminderParams{
			ID:     id,
			UserID: userID,
		},
	)
	if err == nil {
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Reminder{}, fmt.Errorf("acknowledge reminder: %w", err)
	}

	_, lookupErr := s.reminders.GetReminderByID(
		ctx,
		generateddb.GetReminderByIDParams{
			ID:     id,
			UserID: userID,
		},
	)
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		return generateddb.Reminder{}, ErrNotFound
	}
	if lookupErr != nil {
		return generateddb.Reminder{}, fmt.Errorf(
			"check reminder after acknowledge: %w",
			lookupErr,
		)
	}

	return generateddb.Reminder{}, fmt.Errorf(
		"%w: only sent reminders can be acknowledged",
		ErrInvalidInput,
	)
}

func (s *ReminderService) Cancel(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Reminder, error) {
	result, err := s.reminders.CancelReminder(
		ctx,
		generateddb.CancelReminderParams{
			ID:     id,
			UserID: userID,
		},
	)
	if err == nil {
		return result, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Reminder{}, fmt.Errorf("cancel reminder: %w", err)
	}

	_, lookupErr := s.reminders.GetReminderByID(
		ctx,
		generateddb.GetReminderByIDParams{
			ID:     id,
			UserID: userID,
		},
	)
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		return generateddb.Reminder{}, ErrNotFound
	}
	if lookupErr != nil {
		return generateddb.Reminder{}, fmt.Errorf(
			"check reminder after cancel: %w",
			lookupErr,
		)
	}

	return generateddb.Reminder{}, fmt.Errorf(
		"%w: only pending or processing reminders can be cancelled",
		ErrInvalidInput,
	)
}

// ClaimDue claims a batch of due reminders for delivery.
func (s *ReminderService) ClaimDue(
	ctx context.Context,
	batchSize int32,
) ([]generateddb.Reminder, error) {
	if batchSize <= 0 {
		batchSize = defaultReminderBatchSize
	}
	if batchSize > maxReminderBatchSize {
		batchSize = maxReminderBatchSize
	}

	result, err := s.reminders.ClaimDueReminders(ctx, batchSize)
	if err != nil {
		return nil, fmt.Errorf("claim due reminders: %w", err)
	}

	return result, nil
}

// MarkSent records a successful delivery.
func (s *ReminderService) MarkSent(
	ctx context.Context,
	id pgtype.UUID,
) error {
	if _, err := s.reminders.MarkReminderSent(ctx, id); err != nil {
		return fmt.Errorf("mark reminder sent: %w", err)
	}

	// A zero row count means the reminder was cancelled or recovered while it
	// was being delivered, which is expected and not an error for the worker.
	return nil
}

// MarkFailed records a failed delivery and schedules a retry with exponential
// backoff, or moves the reminder to failed after five attempts.
func (s *ReminderService) MarkFailed(
	ctx context.Context,
	id pgtype.UUID,
	message string,
) (generateddb.Reminder, error) {
	result, err := s.reminders.MarkReminderFailed(
		ctx,
		generateddb.MarkReminderFailedParams{
			ID:        id,
			LastError: &message,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Reminder{}, ErrNotFound
	}
	if err != nil {
		return generateddb.Reminder{}, fmt.Errorf("mark reminder failed: %w", err)
	}

	return result, nil
}

// RecoverStuck returns reminders abandoned by a crashed worker to the queue.
func (s *ReminderService) RecoverStuck(ctx context.Context) (int64, error) {
	rows, err := s.reminders.RecoverStuckReminders(ctx)
	if err != nil {
		return 0, fmt.Errorf("recover stuck reminders: %w", err)
	}

	return rows, nil
}

// ReminderQueueStats describes the delivery backlog for operational metrics.
type ReminderQueueStats struct {
	Pending      int64
	Processing   int64
	OldestDueAge time.Duration
}

// QueueStats reads the current reminder backlog.
func (s *ReminderService) QueueStats(
	ctx context.Context,
) (ReminderQueueStats, error) {
	row, err := s.reminders.GetReminderQueueStats(ctx)
	if err != nil {
		return ReminderQueueStats{}, fmt.Errorf("get reminder queue stats: %w", err)
	}

	return ReminderQueueStats{
		Pending:      row.PendingCount,
		Processing:   row.ProcessingCount,
		OldestDueAge: time.Duration(row.OldestDueAgeSeconds * float64(time.Second)),
	}, nil
}
