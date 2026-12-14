# Task 10 implementation: Idempotency key cleanup job

Date: 14 December 2026

## What changed

The worker now periodically deletes expired idempotency keys, preventing the
`idempotency_keys` table from growing without bound.

## SQL

`sql/queries/idempotency_keys.sql` adds:

```sql
-- name: DeleteExpiredIdempotencyKeys :exec
DELETE FROM idempotency_keys
WHERE created_at < sqlc.arg(cutoff);
```

## Service

`internal/idempotency.Service` gained:

- `CleanupExpired(ctx, cutoff)` — deletes keys older than `cutoff`, wrapping
  database errors.
- `DefaultIdempotencyKeyTTL` constant (30 days / 720 hours).
- `Store` interface extended with `DeleteExpiredIdempotencyKeys(ctx, cutoff)`.

## Worker

`cmd/worker/main.go`:

- Reads `IDEMPOTENCY_CLEANUP_INTERVAL` (default `1h`) and
  `IDEMPOTENCY_KEY_TTL` (default `720h` / 30 days).
- Runs cleanup immediately on startup, then every cleanup interval.
- Logs cleanup completion or errors.

## Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `IDEMPOTENCY_CLEANUP_INTERVAL` | `1h` | How often expired keys are deleted. |
| `IDEMPOTENCY_KEY_TTL` | `720h` (30 days) | How long keys are retained before cleanup. |

## Tests

- `internal/idempotency/service_test.go` — `CleanupExpired` delegates to the
  store with the correct cutoff and propagates errors.
- `internal/idempotency/middleware_test.go` — mock updated with the new
  `DeleteExpiredIdempotencyKeys` method.
- `cmd/api/main_test.go` — `integrationIdempotencyStore` updated with the new
  method.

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
initdb -D /tmp/opencode/tracker-pg-task10 -A trust --no-locale
pg_ctl -D /tmp/opencode/tracker-pg-task10 -o "-p 55432 -k /tmp/opencode" start
createdb -h /tmp/opencode -p 55432 tracker_test
goose -dir sql/migrations postgres \
  "postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" up
DATABASE_URL="postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" \
  go test -race ./...
pg_ctl -D /tmp/opencode/tracker-pg-task10 stop
```

Verification result: all checks pass (formatting clean, vet clean, no sqlc
diff, and the race-enabled unit and PostgreSQL integration suites pass).

## Documentation

- `README.md` — added `IDEMPOTENCY_CLEANUP_INTERVAL` and `IDEMPOTENCY_KEY_TTL`
  environment variables; documented idempotency key cleanup behavior.
- `docs/pipeline.md` — marked Task 10 complete; queue now lists only frontend
  and CLI.
