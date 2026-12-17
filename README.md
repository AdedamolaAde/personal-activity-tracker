# Personal Activity & Application Tracker

A Go API for tracking job applications, companies, projects, tasks, activities,
and reminders.

## Configuration

The API and worker read configuration from environment variables.

| Variable | Default | Description |
| --- | --- | --- |
| `DATABASE_URL` | none (required) | PostgreSQL connection string. |
| `LOG_LEVEL` | `info` | Structured log level (`debug`, `info`, `warn`, `error`). |
| `COOKIE_SECURE` | `false` | Set `true` to mark session cookies `Secure` behind HTTPS. |
| `EMAIL_DELIVERY_ENABLED` | `false` | Allow reminders to use the `email` channel. Leave `false` until an email provider is configured. |
| `REGISTRATION_ENABLED` | `true` | Set to `false` to reject new user registrations with `403`. |
| `RATE_LIMIT_LOGIN_MAX_ATTEMPTS` | `5` | Max login attempts per window per client IP. |
| `RATE_LIMIT_LOGIN_WINDOW` | `1m` | Fixed-window duration for login rate limiting. |
| `SMTP_HOST` | empty | SMTP server host. When set, email reminders are delivered via SMTP. |
| `SMTP_PORT` | `25` | SMTP server port. |
| `SMTP_USERNAME` | empty | SMTP username (plain auth). Empty disables auth. |
| `SMTP_PASSWORD` | empty | SMTP password (plain auth). Empty disables auth. |
| `SMTP_FROM` | empty | From address for outgoing email. |
| `IDEMPOTENCY_CLEANUP_INTERVAL` | `1h` | How often the worker deletes expired idempotency keys. |
| `IDEMPOTENCY_KEY_TTL` | `720h` (30 days) | How long idempotency keys are retained before cleanup. |
| `WORKER_METRICS_ADDR` | `:9091` | Worker metrics and health server address. |

### Email reminders

`EMAIL_DELIVERY_ENABLED` gates the email channel for both manually scheduled
and automatically generated reminders. When it is `false`, automatically
generated reminders use `in_app` even if a user has `email_reminders` enabled,
and manual scheduling with `channel: email` returns a validation error.

To deliver email reminders, configure SMTP on the worker:

```sh
SMTP_HOST=smtp.example.com SMTP_PORT=587 \
  SMTP_USERNAME=user SMTP_PASSWORD=pass \
  SMTP_FROM=noreply@example.com \
  go run ./cmd/worker
```

When `SMTP_HOST` is not set, the worker only delivers in-app reminders and
email reminders remain pending until the channel is changed or the worker is
restarted with SMTP configured.

### Idempotency key cleanup

Idempotency keys stored for `POST`, `PATCH`, `PUT`, and `DELETE` requests are
retained for 30 days by default. The worker deletes expired keys every hour
(configured via `IDEMPOTENCY_CLEANUP_INTERVAL` and `IDEMPOTENCY_KEY_TTL`).

## API responses

Success responses wrap the resource in `data` and include the effective request
id in `meta`. The same id is returned in the `X-Request-ID` header.

```json
{ "data": { "id": "..." }, "meta": { "request_id": "..." } }
```

List responses add pagination metadata. `page` starts at 1 and `page_size` is
capped at 100.

```json
{
  "data": [],
  "meta": { "request_id": "...", "page": 1, "page_size": 20, "total": 0 }
}
```

Errors use one shape with a stable machine-readable `code`, a human-readable
`message`, optional field-level `fields`, and the request id.

```json
{
  "error": {
    "code": "VALIDATION_FAILED",
    "message": "invalid request body",
    "fields": { "body": "must be a single valid JSON object" },
    "request_id": "..."
  }
}
```

## Partial updates and optimistic concurrency

Application, task, and project updates use `PATCH` with partial JSON bodies.
Omitted properties keep their current values; sending `null` clears a nullable
property. `version` is read-only and appears only in responses, not in update
requests.

Every update must include a strong `If-Match` entity tag containing the version
returned by the previous read or write:

```http
PATCH /api/v1/tasks/6f1c... HTTP/1.1
If-Match: "4"
Content-Type: application/json

{"status": "done"}
```

| Condition | Status | Error code |
| --- | --- | --- |
| `If-Match` missing | `428` | `PRECONDITION_REQUIRED` |
| `If-Match` malformed | `400` | `INVALID_REQUEST` |
| Stored version no longer matches | `412` | `VERSION_CONFLICT` |
| Update succeeds | `200` | — |

Successful updates return the new version in both the response body and the
`ETag` header, for example `ETag: "5"`.

## Web frontend

The React and TypeScript frontend lives in `frontend/`. Start the API with a
configured `DATABASE_URL`, then run the frontend in a second terminal:

```sh
cd frontend
npm install
npm run dev
```

Vite proxies `/api` requests to `http://localhost:8080` by default. Set
`API_PROXY_TARGET` when the API is listening elsewhere. The initial frontend
includes session sign-in and registration, an API-backed dashboard and insights
view, paginated lists for tracker records, task completion, and quick creation
of tasks, activities, and task reminders.

## Hosting

The recommended deployment hosts the Go API and PostgreSQL on Render, with the
Vite frontend and same-origin `/api` proxy on Cloudflare Workers. See
[the deployment guide](docs/deployment.md) for setup, required environment
variables, and deployment checks.

## Go CLI

The `track` CLI calls the API directly and prints the API's JSON response,
including pagination metadata. Configure the API URL and a personal access
token through environment variables:

```sh
export TRACKER_API_URL=http://localhost:8080
export TRACKER_TOKEN=your_personal_access_token
go run ./cmd/track list applications --limit 20 --offset 0 --filter status=applied
go run ./cmd/track get tasks TASK_ID
go run ./cmd/track create applications --file application.json
go run ./cmd/track update tasks TASK_ID --data '{"status":"done"}'
go run ./cmd/track delete applications APPLICATION_ID
```

Resources supported by the CRUD commands are `applications`, `tasks`,
`activities`, `companies`, `projects`, and `reminders`. `profile` is available
with `track get profile`. Create and update bodies may be supplied as JSON with
`--data`, or read from a file with `--file` (`-` reads standard input). List
filters use the query parameter names documented by the API; pagination uses
`limit` and `offset`. Use `track request METHOD /api/v1/path` for endpoints
outside the resource shortcuts, such as agenda, insights, application events,
and reminder scheduling.

To create a personal access token without using the browser, set
`TRACKER_EMAIL` and `TRACKER_PASSWORD`, then run:

```sh
TRACKER_EMAIL=you@example.com TRACKER_PASSWORD='your password' \
  go run ./cmd/track auth token create \
  --name personal-cli \
  --scopes applications:read,applications:write,tasks:read,tasks:write
```

Token creation logs in using a session cookie and the API's CSRF token flow.
The new token is displayed only in the creation response; save it as
`TRACKER_TOKEN` for subsequent commands. Choose only the scopes the CLI needs.
The API requires `If-Match` on updates, so the CLI first reads the resource's
current ETag and sends it with the update.

## Development

```sh
go build ./...
go test ./...
sqlc generate
```

Integration tests require `DATABASE_URL` and are skipped otherwise.
