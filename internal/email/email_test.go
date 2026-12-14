package email

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeProvider struct {
	sent []Message
	err  error
}

func (f *fakeProvider) Send(_ context.Context, msg Message) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, msg)
	return nil
}

func TestProviderSendRecordsMessage(t *testing.T) {
	f := &fakeProvider{}

	err := f.Send(context.Background(), Message{
		From:    "sender@example.com",
		To:      "recipient@example.com",
		Subject: "Hello",
		Body:    "World",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(f.sent) != 1 {
		t.Fatalf("expected 1 sent message, got %d", len(f.sent))
	}
	if f.sent[0].To != "recipient@example.com" || f.sent[0].Subject != "Hello" {
		t.Fatalf("unexpected message: %+v", f.sent[0])
	}
}

func TestProviderSendPropagatesError(t *testing.T) {
	f := &fakeProvider{err: errors.New("smtp failure")}

	err := f.Send(context.Background(), Message{
		To:      "recipient@example.com",
		Subject: "Hello",
		Body:    "World",
	})
	if err == nil || !strings.Contains(err.Error(), "smtp failure") {
		t.Fatalf("expected error to propagate, got %v", err)
	}
}
