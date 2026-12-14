package tracker

import (
	"context"
	"fmt"
	"log/slog"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/email"
	"github.com/jackc/pgx/v5/pgtype"
)

// userEmailResolver resolves a user's email address by ID. *Store satisfies
// this via the embedded sqlc-generated Queries.
type userEmailResolver interface {
	GetUserByID(ctx context.Context, id pgtype.UUID) (generateddb.User, error)
}

// EmailReminderDeliverer delivers reminders by email. It looks up the
// reminder owner's email address and sends the reminder through an email
// provider.
type EmailReminderDeliverer struct {
	provider email.Provider
	from     string
	resolver userEmailResolver
	logger   *slog.Logger
}

// NewEmailReminderDeliverer returns a deliverer that sends reminders by email.
func NewEmailReminderDeliverer(
	provider email.Provider,
	from string,
	resolver userEmailResolver,
	logger *slog.Logger,
) *EmailReminderDeliverer {
	if logger == nil {
		logger = slog.Default()
	}

	return &EmailReminderDeliverer{
		provider: provider,
		from:     from,
		resolver: resolver,
		logger:   logger,
	}
}

// Deliver looks up the reminder owner's email and sends the reminder.
func (d *EmailReminderDeliverer) Deliver(
	ctx context.Context,
	reminder generateddb.Reminder,
) error {
	user, err := d.resolver.GetUserByID(ctx, reminder.UserID)
	if err != nil {
		return fmt.Errorf("lookup reminder owner: %w", err)
	}

	if user.Email == "" {
		return fmt.Errorf("user %q has no email address", reminder.UserID.String())
	}

	subject, body := reminderEmailContent(reminder)

	msg := email.Message{
		From:    d.from,
		To:      user.Email,
		Subject: subject,
		Body:    body,
	}

	if err := d.provider.Send(ctx, msg); err != nil {
		return fmt.Errorf("send email reminder: %w", err)
	}

	d.logger.Info(
		"email reminder delivered",
		"reminder_id", reminder.ID.String(),
		"channel", reminder.Channel,
		"to", user.Email,
	)

	return nil
}

func reminderEmailContent(reminder generateddb.Reminder) (string, string) {
	subject := "Personal Activity Tracker reminder"

	var body string
	switch {
	case reminder.TaskID.Valid:
		body = fmt.Sprintf(
			"Reminder: %s\n\nThis is a reminder for your task, scheduled for %s.",
			reminderTitle(reminder),
			reminder.RemindAt.Time.Format("January 2, 2006 at 3:04 PM"),
		)
	case reminder.ApplicationID.Valid:
		body = fmt.Sprintf(
			"Reminder: %s\n\nThis is a reminder for your job application, scheduled for %s.",
			reminderTitle(reminder),
			reminder.RemindAt.Time.Format("January 2, 2006 at 3:04 PM"),
		)
	default:
		body = fmt.Sprintf(
			"Reminder: %s\n\nThis is a reminder scheduled for %s.",
			reminderTitle(reminder),
			reminder.RemindAt.Time.Format("January 2, 2006 at 3:04 PM"),
		)
	}

	return subject, body
}

func reminderTitle(reminder generateddb.Reminder) string {
	if reminder.LastError != nil && *reminder.LastError != "" {
		return *reminder.LastError
	}
	return "Reminder"
}

var _ ReminderDeliverer = (*EmailReminderDeliverer)(nil)

// channelDeliverer routes reminders to the in-app or email deliverer based on
// the reminder's channel.
// ChannelDeliverer routes reminders to the in-app or email deliverer based on
// the reminder's channel.
type ChannelDeliverer struct {
	inApp *InAppReminderDeliverer
	email *EmailReminderDeliverer
}

func (d *ChannelDeliverer) Deliver(
	ctx context.Context,
	reminder generateddb.Reminder,
) error {
	switch reminder.Channel {
	case "email":
		return d.email.Deliver(ctx, reminder)
	default:
		return d.inApp.Deliver(ctx, reminder)
	}
}

// NewChannelDeliverer returns a deliverer that routes in-app reminders to the
// in-app deliverer and email reminders to the email deliverer.
func NewChannelDeliverer(
	inApp *InAppReminderDeliverer,
	email *EmailReminderDeliverer,
) *ChannelDeliverer {
	return &ChannelDeliverer{
		inApp: inApp,
		email: email,
	}
}

var _ ReminderDeliverer = (*ChannelDeliverer)(nil)
var _ ReminderDeliverer = (*EmailReminderDeliverer)(nil)
