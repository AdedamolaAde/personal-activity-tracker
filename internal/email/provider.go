// Package email provides an email sending abstraction and an SMTP
// implementation for delivering reminders and other transactional email.
package email

import "context"

// Message is an email message ready to be sent.
type Message struct {
	From     string
	To       string
	Subject  string
	Body     string
	HTMLBody string
}

// Provider sends email messages.
type Provider interface {
	// Send delivers the message. Implementations must be safe for concurrent
	// use.
	Send(ctx context.Context, msg Message) error
}
