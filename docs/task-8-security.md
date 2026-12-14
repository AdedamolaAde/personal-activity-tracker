# Task 8 implementation: CSRF, login rate limiting, registration-disable switch

Date: 14 December 2026

## What changed

The API now has three security hardening features:

- **CSRF protection** via double-submit cookies for session-authenticated,
  state-changing requests.
- **Login rate limiting** via a fixed-window counter per client IP.
- **Registration-disable switch** controlled by the `REGISTRATION_ENABLED`
  environment variable.

## Endpoints and behavior

### Registration-disable switch (`REGISTRATION_ENABLED`)

Default: `true`. When set to `false`, `POST /api/v1/auth/register` returns
`403 FORBIDDEN` before validating input or touching the database. No user is
created.

### Login rate limiting

Applied to `POST /api/v1/auth/login`. Rate limit key is `login:<client-ip>`.
Client IP is taken from `X-Forwarded-For` (leftmost entry) when present,
falling back to `RemoteAddr`.

Configurable via environment variables:

| Variable | Default | Description |
| --- | --- | --- |
| `RATE_LIMIT_LOGIN_MAX_ATTEMPTS` | `5` | Max login attempts per window |
| `RATE_LIMIT_LOGIN_WINDOW` | `1m` | Fixed-window duration |

When the limit is exceeded, the endpoint returns `429 TOO MANY REQUESTS` with
a `Retry-After` header indicating seconds until the window resets.

### CSRF protection

Uses the double-submit cookie pattern:

1. On successful login, the server sets a `csrf_token` cookie
   (HttpOnly=false so clients can read it, SameSite=Lax) alongside the
   `session` cookie.
2. On mutating requests (POST, PATCH, PUT, DELETE) that carry a session
   cookie, the client must send an `X-CSRF-Token` header whose value matches
   the `csrf_token` cookie.
3. Missing or mismatched tokens return `403 FORBIDDEN`.

CSRF only applies to cookie-based (session) authentication. Personal access
tokens sent via `Authorization: Bearer` are not vulnerable to CSRF because
browsers do not attach them automatically, so they are exempt. Safe methods
(GET, HEAD, OPTIONS) are also exempt.

The CSRF middleware is applied to the session-authenticated routes group.

## Implementation

### `internal/ratelimit/rate_limit.go`
- `Limiter` — fixed-window counter keyed by string, with `Allow(key)`
- `ClientIP(r)` — extracts client IP preferring `X-Forwarded-For`
- `Middleware(limiter, keyFn)` — HTTP middleware returning 429 on limit
  exceeded with `Retry-After` header

### `internal/csrf/csrf.go`
- `Middleware()` — double-submit cookie CSRF middleware
- Checks `X-CSRF-Token` header against `csrf_token` cookie on mutating
  requests with a session cookie
- Exempts safe methods and requests without a session cookie (PAT auth)

### `internal/auth/service.go`
- `ErrRegistrationDisabled` error
- `WithRegistrationEnabled(enabled)` service option
- `registrationEnabled` field on `Service` (default `true`)
- `Register` returns `ErrRegistrationDisabled` when disabled

### `internal/auth/handler.go`
- Maps `ErrRegistrationDisabled` to `403 FORBIDDEN`
- Login handler sets `csrf_token` cookie on successful authentication

### Routes (`cmd/api/router.go`)
- Login route wrapped with `ratelimit.Middleware`
- Session-authenticated routes group wrapped with `csrf.Middleware()`

### OpenAPI (`api/openapi.yaml`)
- `CSRFTokenParam` shared parameter
- `TooManyRequests` response schema
- `429` on login endpoint
- `403` on register endpoint
- Updated login description to mention `csrf_token` cookie

## Tests

- Rate limiter unit tests: within-limit, over-limit, key independence,
  window reset, client IP extraction, middleware behavior
- CSRF middleware unit tests: safe methods pass through, no session cookie
  passes through, missing/mismatched token rejected, matching token accepted
- Auth handler tests: registration disabled returns 403, login sets both
  session and csrf_token cookies, CSRF cookie is not HttpOnly
- Existing auth, cmd/api, and all other package tests continue to pass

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
initdb -D /tmp/opencode/tracker-pg-task8 -A trust --no-locale
pg_ctl -D /tmp/opencode/tracker-pg-task8 -o "-p 55432 -k /tmp/opencode" start
createdb -h /tmp/opencode -p 55432 tracker_test
goose -dir sql/migrations postgres \
  "postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" up
DATABASE_URL="postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" \
  go test -race ./...
pg_ctl -D /tmp/opencode/tracker-pg-task8 stop
```

The OpenAPI document was parsed with
`python3 -c "import yaml; yaml.safe_load(open('api/openapi.yaml'))"`.

Verification result: all checks pass (formatting clean, vet clean, no sqlc
diff, OpenAPI parses, and the race-enabled unit and PostgreSQL integration
suites pass).
