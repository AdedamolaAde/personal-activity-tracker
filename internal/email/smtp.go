package email

import (
	"context"
	"fmt"
	"net/smtp"
	"strings"
)

// SMTPProvider sends email via an SMTP server.
type SMTPProvider struct {
	host     string
	port     int
	username string
	password string
	from     string
	auth     smtp.Auth
}

// NewSMTPProvider returns an SMTP email provider. When username and password
// are both empty, authentication is skipped.
func NewSMTPProvider(
	host string,
	port int,
	username, password, from string,
) *SMTPProvider {
	var auth smtp.Auth
	if username != "" && password != "" {
		auth = smtp.PlainAuth("", username, password, host)
	}

	return &SMTPProvider{
		host:     host,
		port:     port,
		username: username,
		password: password,
		from:     from,
		auth:     auth,
	}
}

// Send delivers the message via SMTP.
func (p *SMTPProvider) Send(_ context.Context, msg Message) error {
	from := p.from
	if from == "" {
		from = msg.From
	}
	if from == "" {
		return fmt.Errorf("no from address configured")
	}

	to := strings.TrimSpace(msg.To)
	if to == "" {
		return fmt.Errorf("no recipient address")
	}

	subject := strings.TrimSpace(msg.Subject)
	if subject == "" {
		subject = "(no subject)"
	}

	body := msg.Body
	if body == "" && msg.HTMLBody != "" {
		body = msg.HTMLBody
	}

	msgStr := "From: " + from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"\r\n" +
		body

	addr := p.host
	if p.port != 0 {
		addr = netHostPort(p.host, p.port)
	}

	if p.auth != nil {
		if err := smtp.SendMail(
			addr,
			p.auth,
			from,
			[]string{to},
			[]byte(msgStr),
		); err != nil {
			return fmt.Errorf("smtp send mail: %w", err)
		}
	} else {
		if err := smtp.SendMail(
			addr,
			nil,
			from,
			[]string{to},
			[]byte(msgStr),
		); err != nil {
			return fmt.Errorf("smtp send mail: %w", err)
		}
	}

	return nil
}

// netHostPort joins host and port like net.JoinPort but without importing net
// for a single helper.
func netHostPort(host string, port int) string {
	return host + ":" + itoa(port)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}

	var buf []byte
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}

	return string(buf)
}
