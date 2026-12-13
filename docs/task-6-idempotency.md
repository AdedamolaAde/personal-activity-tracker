# Task 6 implementation: Capture with Idempotency-Key replay protection

Date: 13 December 2026

## What changed

The API now supports client-supplied idempotency keys for safe retries of mutating requests. The `idempotency_keys` table that already existed in the schema is now wired up end to end.

- Added `sql/queries/idempotency_keys.sql` with `GetIdempotencyKey` and `CreateIdempotencyKey` queries.
- Added `internal/idempotency` package with a `Service` and HTTP middleware.
- Middleware captures the response of mutating requests that carry an `Idempotency-Key` header, stores it keyed by `(user_id, key)`, and replays it on subsequent requests with the same key.
- Reusing a key with a different request body returns `409 Conflict`.
- Applied the middleware to all authenticated mutating routes (POST, PATCH, DELETE).
- Registered the missing `dashboard:read` and `agenda:read` access-token scopes.
- Added OpenAPI `Idempotency-Key` header parameter documentation to all mutating endpoints.
- Added unit, handler/router, and PostgreSQL integration tests.

## How it works

1. Client sends `POST /api/v1/applications` with `Idempotency-Key: idem-key-1` and a body.
2. Middleware checks the `idempotency_keys` table for `(user_id, "idem-key-1")`.
3. On a miss, the handler executes normally. The middleware captures the status code and body, then stores them.
4. The response is sent to the client.
5. On a retry with the same key and same body, the middleware returns the stored status and body without invoking the handler.
6. On a retry with the same key but a different body, the middleware returns `409 Conflict`.

Idempotency is opt-in per request: it only applies to mutating methods (POST, PATCH, PUT, DELETE) that include the `Idempotency-Key` header. GET requests and requests without the header pass through unchanged.

## Endpoints

All authenticated mutating endpoints accept the optional `Idempotency-Key` header:

| Method | Path |
| --- | --- |
| `POST` | `/api/v1/applications` |
| `PATCH` | `/api/v1/applications/{applicationID}` |
| `DELETE` | `/api/v1/applications/{applicationID}` |
| `POST` | `/api/v1/applications/{applicationID}/events` |
| `POST` | `/api/v1/applications/{applicationID}/reminders` |
| `POST` | `/api/v1/tasks` |
| `PATCH` | `/api/v1/tasks/{taskID}` |
| `DELETE` | `/api/v1/tasks/{taskID}` |
| `POST` | `/api/v1/activities` |
| `POST` | `/api/v1/companies` |
| `PATCH` | `/api/v1/companies/{companyID}` |
| `DELETE` | `/api/v1/companies/{companyID}` |
| `POST` | `/api/v1/projects` |
| `PATCH` | `/api/v1/projects/{projectID}` |
| `DELETE` | `/api/v1/projects/{projectID}` |
| `POST` | `/api/v1/reminders` |
| `POST` | `/api/v1/tasks/{taskID}/reminders` |
| `PATCH` | `/api/v1/reminders/{reminderID}` |
| `DELETE` | `/api/v1/reminders/{reminderID}` |
| `PATCH` | `/api/v1/me` |
| `POST` | `/api/v1/auth/tokens` |
| `POST` | `/api/v1/auth/logout` |
| `DELETE` | `/api/v1/auth/sessions/{sessionID}` |
| `DELETE` | `/api/v1/auth/tokens/{tokenID}` |

## Tests

- Service tests: not-found mapping, stored key retrieval, database error wrapping, create with status/body.
- Middleware tests: GET pass-through, no-key pass-through, cache miss (executes + stores), cache hit (replays without handler), key reuse with different body (409), no authenticated user (pass-through).
- Router integration tests: cache miss stores response, cache hit replays cached body, key-body mismatch returns 409, GET ignores the key, no key passes through.
- PostgreSQL integration tests: create and get by user/key, cross-user lookup returns no rows, missing key returns no rows.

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
initdb -D /tmp/opencode/tracker-pg-idem -A trust --no-locale
pg_ctl -D /tmp/opencode/tracker-pg-idem -o "-p 55432 -k /tmp/opencode" start
createdb -h /tmp/opencode -p 55432 tracker_test
goose -dir sql/migrations postgres \
  "postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" up
DATABASE_URL="postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" \
  go test -race ./...
pg_ctl -D /tmp/opencode/tracker-pg-idem stop
```

The OpenAPI document was parsed with
`python3 -c "import yaml; yaml.safe_load(open('api/openapi.yaml'))"`.

Verification result: all checks pass (formatting clean, vet clean, no sqlc
diff, OpenAPI parses, and the race-enabled unit, handler, router, and PostgreSQL
integration suites pass).
