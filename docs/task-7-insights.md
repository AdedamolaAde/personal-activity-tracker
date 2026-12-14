# Task 7 implementation: Insights — funnel, heatmap, time in stage, streaks

Date: 13 December 2026

## What changed

The API now exposes read-only analytical insights over a user's application and activity data. Four insight endpoints are available under `GET /api/v1/insights/*`.

## Endpoints

| Method | Path | Scope | Result |
| --- | --- | --- | --- |
| `GET` | `/api/v1/insights/funnel` | `insights:read` | Application count by status |
| `GET` | `/api/v1/insights/heatmap` | `insights:read` | Activity count per day over a range |
| `GET` | `/api/v1/insights/time-in-stage` | `insights:read` | Average days per application status |
| `GET` | `/api/v1/insights/streaks` | `insights:read` | Longest consecutive activity day streaks |

## Query behavior

### Funnel
Groups non-archived applications by `status`, ordered by count descending. Returns each status bucket with its count and a total across all statuses.

### Heatmap
Requires `from` and `to` query parameters (RFC3339 timestamps). Groups `activities` by calendar day (`occurred_at`) over the inclusive range `[from, to]`. Returns each day with its activity count.

### Time in stage
Uses `application_events` of type `status_changed`. For each transition into a status, looks at the next transition out (via `LEAD` window function) and computes the elapsed days. Returns average days per target status, ordered by average days descending. Only completed transitions (where the application has since moved on) are included.

### Streaks
Unions distinct activity days from `activities` and `application_events`, then applies the "islands and gaps" technique (`day - ROW_NUMBER()`) to find consecutive-day runs. Returns up to 10 streaks ordered by length descending, each with length, start date, and end date.

## Implementation

### SQL (`sql/queries/insights.sql`)
- `GetFunnel` — `SELECT status, count(*) FROM applications WHERE user_id = ? AND archived_at IS NULL GROUP BY status`
- `GetHeatmap` — groups `activities` by day over a `from`/`to` range
- `GetTimeInStage` — window-function-based transition timing from `application_events`
- `GetStreaks` — islands-and-gaps consecutive-day detection

### Service (`internal/tracker/insights_service.go`)
- `InsightsService` with an `InsightsRepository` interface (satisfied by `*Store`)
- Methods: `GetFunnel`, `GetHeatmap`, `GetTimeInStage`, `GetStreaks`
- Result types with JSON tags for direct API serialization

### Handler (`internal/tracker/insights_handler.go` in `handler.go`)
- Added to `Handler` via `WithInsights()` (optional dependency, like `ReadModelService`)
- Four GET handlers, each returning the shared success envelope
- Heatmap validates `from`/`to` as RFC3339 timestamps (400 on invalid)

### Routes (`cmd/api/router.go`)
- All four routes under `/api/v1/insights/*`, guarded by `insights:read` scope
- Session-authenticated users have full access (bypass scope check, per existing pattern)

### Auth scopes
- Registered `insights:read` in `allowedAccessTokenScopes` (also added missing `agenda:read` and `dashboard:read`)

### OpenAPI (`api/openapi.yaml`)
- Added `Insights` tag
- Added `insights:read` scope (plus `agenda:read`, `dashboard:read`)
- Added schemas: `FunnelEntry`, `FunnelResult`, `HeatmapEntry`, `HeatmapResult`, `TimeInStageEntry`, `TimeInStageResult`, `StreakEntry`, `StreaksResult`, plus response wrappers
- Added four paths with query parameters for heatmap

## Tests

- Service unit tests: funnel totals, heatmap range, time-in-stage averages, streaks ordering, empty streaks, database error wrapping
- Handler unit tests: all four endpoints return correct data, heatmap invalid `from` returns 400
- Router integration tests: all four endpoints accept `insights:read` scope, missing scope returns 403 (PAT), heatmap invalid `from` returns 400
- PostgreSQL integration tests: funnel counts, cross-user isolation, heatmap day grouping, time-in-stage transitions from status changes, streaks from combined activity days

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
initdb -D /tmp/opencode/tracker-pg-task7 -A trust --no-locale
pg_ctl -D /tmp/opencode/tracker-pg-task7 -o "-p 55432 -k /tmp/opencode" start
createdb -h /tmp/opencode -p 55432 tracker_test
goose -dir sql/migrations postgres \
  "postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" up
DATABASE_URL="postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" \
  go test -race ./...
pg_ctl -D /tmp/opencode/tracker-pg-task7 stop
```

The OpenAPI document was parsed with
`python3 -c "import yaml; yaml.safe_load(open('api/openapi.yaml'))"`.

Verification result: all checks pass (formatting clean, vet clean, no sqlc
diff, OpenAPI parses, and the race-enabled unit, handler, router, and PostgreSQL
integration suites pass).
