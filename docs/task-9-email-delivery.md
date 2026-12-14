# Task 9 implementation: Email delivery provider

Date: 14 December 2026

## What changed

The API and worker can now deliver reminders by email via SMTP. Previously, the
`InAppReminderDeliverer` rejected email reminders with "email delivery is not
configured"; now a configurable SMTP provider handles them.

## New packages

### `internal/email`

- `provider.go` — `Provider` interface (`Send(ctx, Message) error`) and
  `Message` struct (`From`, `To`, `Subject`, `Body`, `HTMLBody`).
- `smtp.go` — `SMTPProvider`, a `Provider` implementation that sends via
  `net/smtp`. Supports `PLAIN` auth when username and password are both set;
  unauthenticated delivery otherwise. Includes optional `SMTP_PORT` and
  `SMTP_FROM` configuration.

### `internal/tracker/email_reminder_deliverer.go`

- `EmailReminderDeliverer` — implements `ReminderDeliverer`. Looks up the
  reminder owner's email via `GetUserByID`, formats a reminder email, and sends
  it through an `email.Provider`.
- `ChannelDeliverer` — routes reminders by channel: `email` goes to the email
  deliverer; everything else (`in_app`) goes to the in-app deliverer.
- `NewChannelDeliverer(inApp, email)` constructor.

## Wiring

### `cmd/worker/main.go`

- Reads SMTP configuration from environment variables.
- When `SMTP_HOST` is set, creates an `SMTPProvider` and an
  `EmailReminderDeliverer`, then wraps both in a `ChannelDeliverer`.
- When `SMTP_HOST` is not set, uses `InAppReminderDeliverer` only (previous
  behavior).
- Logs whether email delivery is configured at startup.

## Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `SMTP_HOST` | empty | SMTP server host. When set, email reminders are delivered via SMTP. |
| `SMTP_PORT` | `25` | SMTP server port. |
| `SMTP_USERNAME` | empty | SMTP username (plain auth). Empty disables auth. |
| `SMTP_PASSWORD` | empty | SMTP password (plain auth). Empty disables auth. |
| `SMTP_FROM` | empty | From address for outgoing email. |

`EMAIL_DELIVERY_ENABLED` (existing) continues to gate whether the `email`
channel can be selected at all. SMTP configuration is only consulted by the
worker for actual delivery.

## Behavior

1. A reminder with `channel: email` is created and stored as `pending`.
2. The worker claims the due reminder and calls the `ChannelDeliverer`.
3. `ChannelDeliverer` routes to `EmailReminderDeliverer`.
4. The deliverer looks up the reminder owner's email address.
5. If no email address exists, the delivery fails and the reminder is retried
   per the standard backoff state machine.
6. If delivery succeeds, the reminder is marked `sent`.
7. Delivery failures are recorded as `failed` or `retry` depending on attempt
   count, matching existing in-app behavior.

## Tests

- `internal/email/email_test.go` — fake provider records sent messages and
  propagates errors.
- `internal/tracker/email_reminder_deliverer_test.go` — deliverer sends email,
  rejects missing email addresses, propagates resolver and provider errors;
  channel deliverer routes `email` and `in_app` correctly, rejects unknown
  channels.

## Verification

Run from the repository root:

```sh
gofmt -l .
go vet ./...
sqlc diff
go test -race ./...
```

Integration tests were run against a disposable PostgreSQL cluster:

```sh
initdb -D /tmp/opencode/tracker-pg-task9 -A trust --no-locale
pg_ctl -D /tmp/opencode/tracker-pg-task9 -o "-p 55432 -k /tmp/opencode" start
createdb -h /tmp/opencode -p 55432 tracker_test
goose -dir sql/migrations postgres \
  "postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" up
DATABASE_URL="postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" \
  go test -race ./...
pg_ctl -D /tmp/opencode/tracker-pg-task9 stop
```

Verification result: all checks pass (formatting clean, vet clean, no sqlc
diff, and the race-enabled unit and PostgreSQL integration suites pass).

## Documentation

- `README.md` — added `REGISTRATION_ENABLED`, `RATE_LIMIT_LOGIN_*`, and SMTP
  environment variables; documented SMTP-based email delivery for the worker.
