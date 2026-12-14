package tracker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/email"
	"github.com/jackc/pgx/v5/pgtype"
)

type fakeEmailProvider struct {
	sent []email.Message
	err  error
}

func (f *fakeEmailProvider) Send(_ context.Context, msg email.Message) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, msg)
	return nil
}

type fakeUserResolver struct {
	user   generateddb.User
	err    error
	called bool
}

func (f *fakeUserResolver) GetUserByID(
	_ context.Context,
	_ pgtype.UUID,
) (generateddb.User, error) {
	f.called = true
	return f.user, f.err
}

func testReminder(channel string) generateddb.Reminder {
	now := time.Now().UTC()
	return generateddb.Reminder{
		ID:        pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
		UserID:    pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		RemindAt:  pgtype.Timestamptz{Time: now.Add(time.Hour), Valid: true},
		Channel:   channel,
		Status:    "pending",
		Attempts:  0,
		CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
	}
}

func TestEmailReminderDelivererSendsEmail(t *testing.T) {
	provider := &fakeEmailProvider{}
	resolver := &fakeUserResolver{
		user: generateddb.User{
			ID:    pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
			Email: "user@example.com",
		},
	}

	d := NewEmailReminderDeliverer(provider, "noreply@example.com", resolver, nil)

	reminder := testReminder("email")
	err := d.Deliver(context.Background(), reminder)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !resolver.called {
		t.Fatal("expected user resolver to be called")
	}
	if len(provider.sent) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(provider.sent))
	}
	if provider.sent[0].To != "user@example.com" {
		t.Fatalf("expected email to user@example.com, got %q", provider.sent[0].To)
	}
	if provider.sent[0].Subject == "" {
		t.Fatal("expected non-empty subject")
	}
	if provider.sent[0].Body == "" {
		t.Fatal("expected non-empty body")
	}
}

func TestEmailReminderDelivererNoEmail(t *testing.T) {
	provider := &fakeEmailProvider{}
	resolver := &fakeUserResolver{
		user: generateddb.User{
			ID: pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
		},
	}

	d := NewEmailReminderDeliverer(provider, "noreply@example.com", resolver, nil)

	err := d.Deliver(context.Background(), testReminder("email"))
	if err == nil {
		t.Fatal("expected error for user with no email")
	}
}

func TestEmailReminderDelivererResolverError(t *testing.T) {
	provider := &fakeEmailProvider{}
	resolver := &fakeUserResolver{
		err: errors.New("db error"),
	}

	d := NewEmailReminderDeliverer(provider, "noreply@example.com", resolver, nil)

	err := d.Deliver(context.Background(), testReminder("email"))
	if err == nil || !strings.Contains(err.Error(), "db error") {
		t.Fatalf("expected wrapped db error, got %v", err)
	}
}

func TestEmailReminderDelivererProviderError(t *testing.T) {
	provider := &fakeEmailProvider{err: errors.New("smtp down")}
	resolver := &fakeUserResolver{
		user: generateddb.User{
			ID:    pgtype.UUID{Bytes: [16]byte{2}, Valid: true},
			Email: "user@example.com",
		},
	}

	d := NewEmailReminderDeliverer(provider, "noreply@example.com", resolver, nil)

	err := d.Deliver(context.Background(), testReminder("email"))
	if err == nil || !strings.Contains(err.Error(), "smtp down") {
		t.Fatalf("expected wrapped smtp error, got %v", err)
	}
}

func TestChannelDelivererRoutesEmail(t *testing.T) {
	provider := &fakeEmailProvider{}
	resolver := &fakeUserResolver{
		user: generateddb.User{Email: "user@example.com"},
	}

	emailDeliverer := NewEmailReminderDeliverer(
		provider,
		"noreply@example.com",
		resolver,
		nil,
	)

	channelD := NewChannelDeliverer(
		NewInAppReminderDeliverer(nil),
		emailDeliverer,
	)

	err := channelD.Deliver(context.Background(), testReminder("email"))
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(provider.sent) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(provider.sent))
	}
	if provider.sent[0].To != "user@example.com" {
		t.Fatalf("expected email to user@example.com, got %q", provider.sent[0].To)
	}
}

func TestChannelDelivererRoutesInApp(t *testing.T) {
	d := NewChannelDeliverer(
		NewInAppReminderDeliverer(nil),
		NewEmailReminderDeliverer(
			&fakeEmailProvider{},
			"noreply@example.com",
			&fakeUserResolver{},
			nil,
		),
	)

	err := d.Deliver(context.Background(), testReminder("in_app"))
	if err != nil {
		t.Fatalf("expected no error for in_app, got %v", err)
	}
}

func TestChannelDelivererRoutesUnknownToInApp(t *testing.T) {
	d := NewChannelDeliverer(
		NewInAppReminderDeliverer(nil),
		NewEmailReminderDeliverer(
			&fakeEmailProvider{},
			"noreply@example.com",
			&fakeUserResolver{},
			nil,
		),
	)

	err := d.Deliver(context.Background(), testReminder("unknown"))
	if err == nil {
		t.Fatal("expected error for unknown channel")
	}
}
