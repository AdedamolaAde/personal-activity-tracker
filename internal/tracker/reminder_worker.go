package tracker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
)

// ReminderDeliverer sends one reminder through its channel. The worker only
// calls it after the reminder has been claimed, so an error means the row
// should be retried with backoff.
type ReminderDeliverer interface {
	Deliver(context.Context, generateddb.Reminder) error
}

// ReminderWorkerMetrics receives delivery and backlog observations from the
// worker. Implementations must be safe for concurrent use.
type ReminderWorkerMetrics interface {
	ObserveReminderDelivery(channel string, outcome string, lag time.Duration)
	SetReminderQueueStats(pending int64, processing int64, oldestDueAge time.Duration)
}

// ReminderWorkerConfig controls polling. Zero values fall back to production
// defaults, which makes the zero value safe.
type ReminderWorkerConfig struct {
	BatchSize    int32
	PollInterval time.Duration
	Metrics      ReminderWorkerMetrics
}

const defaultReminderBatchTimeout = 30 * time.Second

// ReminderWorker claims due reminders and hands them to a deliverer.
type ReminderWorker struct {
	reminders    *ReminderService
	deliverer    ReminderDeliverer
	logger       *slog.Logger
	metrics      ReminderWorkerMetrics
	batchSize    int32
	pollInterval time.Duration
	batchTimeout time.Duration
}

func NewReminderWorker(
	reminders *ReminderService,
	deliverer ReminderDeliverer,
	logger *slog.Logger,
	config ReminderWorkerConfig,
) *ReminderWorker {
	if config.BatchSize <= 0 {
		config.BatchSize = defaultReminderBatchSize
	}
	if config.BatchSize > maxReminderBatchSize {
		config.BatchSize = maxReminderBatchSize
	}
	if config.PollInterval <= 0 {
		config.PollInterval = 15 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}

	return &ReminderWorker{
		reminders:    reminders,
		deliverer:    deliverer,
		logger:       logger,
		metrics:      config.Metrics,
		batchSize:    config.BatchSize,
		pollInterval: config.PollInterval,
		batchTimeout: defaultReminderBatchTimeout,
	}
}

// Run polls until the context is cancelled. Cancellation stops further polls;
// an in-progress batch gets a short grace period to record its outcomes.
func (w *ReminderWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		if err := w.RunOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
			w.logger.Error("reminder batch failed", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RunOnce recovers abandoned reminders, claims one due batch, and records the
// outcome of every delivery. Delivery failures are retried by the database
// state machine rather than returned as batch errors.
func (w *ReminderWorker) RunOnce(ctx context.Context) error {
	recovered, err := w.reminders.RecoverStuck(ctx)
	if err != nil {
		return err
	}
	if recovered > 0 {
		w.logger.Warn("recovered abandoned reminders", "count", recovered)
	}

	claimed, err := w.reminders.ClaimDue(ctx, w.batchSize)
	if err != nil {
		return err
	}

	// Let an already claimed batch finish even if shutdown began during
	// delivery, so rows are not left in processing until the janitor runs.
	batchCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		w.batchTimeout,
	)
	defer cancel()

	for _, reminder := range claimed {
		if err := batchCtx.Err(); err != nil {
			return err
		}

		if err := w.deliverer.Deliver(batchCtx, reminder); err != nil {
			failed, markErr := w.reminders.MarkFailed(batchCtx, reminder.ID, err.Error())
			if markErr != nil {
				w.observeDelivery(reminder.Channel, "error", 0)
				w.logger.Error(
					"record reminder failure",
					"reminder_id", reminder.ID.String(),
					"error", markErr,
				)
				continue
			}

			outcome := "retry"
			if failed.Status == "failed" {
				outcome = "failed"
			}
			w.observeDelivery(reminder.Channel, outcome, 0)

			w.logger.Warn(
				"reminder delivery failed",
				"reminder_id", reminder.ID.String(),
				"attempts", failed.Attempts,
				"status", failed.Status,
				"error", err,
			)
			continue
		}

		if err := w.reminders.MarkSent(batchCtx, reminder.ID); err != nil {
			w.observeDelivery(reminder.Channel, "error", 0)
			w.logger.Error(
				"record reminder delivery",
				"reminder_id", reminder.ID.String(),
				"error", err,
			)
			continue
		}

		var lag time.Duration
		if reminder.DeliverAfter.Valid {
			lag = time.Since(reminder.DeliverAfter.Time)
		}
		w.observeDelivery(reminder.Channel, "sent", lag)

		w.logger.Info(
			"reminder delivered",
			"reminder_id", reminder.ID.String(),
			"channel", reminder.Channel,
		)
	}

	w.refreshQueueStats(batchCtx)

	return nil
}

func (w *ReminderWorker) observeDelivery(
	channel string,
	outcome string,
	lag time.Duration,
) {
	if w.metrics == nil {
		return
	}

	w.metrics.ObserveReminderDelivery(channel, outcome, lag)
}

func (w *ReminderWorker) refreshQueueStats(ctx context.Context) {
	if w.metrics == nil {
		return
	}

	stats, err := w.reminders.QueueStats(ctx)
	if err != nil {
		w.logger.Debug("refresh reminder queue metrics", "error", err)
		return
	}

	w.metrics.SetReminderQueueStats(
		stats.Pending,
		stats.Processing,
		stats.OldestDueAge,
	)
}

// InAppReminderDeliverer treats delivery as publishing to the in-app inbox,
// which the API already reads from the same table. Email is deliberately
// rejected until a provider is configured.
type InAppReminderDeliverer struct {
	logger *slog.Logger
}

func NewInAppReminderDeliverer(logger *slog.Logger) *InAppReminderDeliverer {
	if logger == nil {
		logger = slog.Default()
	}

	return &InAppReminderDeliverer{logger: logger}
}

func (d *InAppReminderDeliverer) Deliver(
	_ context.Context,
	reminder generateddb.Reminder,
) error {
	switch reminder.Channel {
	case "in_app":
		d.logger.Debug(
			"in-app reminder ready for inbox",
			"reminder_id", reminder.ID.String(),
		)
		return nil
	case "email":
		return fmt.Errorf("email delivery is not configured")
	default:
		return fmt.Errorf("unsupported reminder channel %q", reminder.Channel)
	}
}
