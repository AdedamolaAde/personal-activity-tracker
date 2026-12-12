# Task 3 implementation: PATCH, ETag, If-Match, and 412 conflicts

Date: 12 December 2026

## What changed

Application, task, and project updates now use `PATCH` instead of `PUT`. Update
bodies contain only the properties to change, and the record version moved out
of the body into the `If-Match` request header.

| Before | After |
| --- | --- |
| `PUT /api/v1/applications/{id}` | `PATCH /api/v1/applications/{id}` |
| `PUT /api/v1/tasks/{id}` | `PATCH /api/v1/tasks/{id}` |
| `PUT /api/v1/projects/{id}` | `PATCH /api/v1/projects/{id}` |
| Body field `version` | `If-Match: "<version>"` |
| `409 Conflict` for stale writes | `412 Precondition Failed` (`VERSION_CONFLICT`) |
| Full replacement body | Partial merge of supplied fields |

`version` remains in every response body and is also returned as a strong
`ETag` after a successful update.

## Request semantics

- An omitted JSON property leaves the stored value unchanged.
- An explicit `null` clears a nullable property.
- An unknown property, including `version`, is rejected by the existing strict
  JSON decoder with `400 INVALID_REQUEST`.
- A missing `If-Match` header returns `428 PRECONDITION_REQUIRED`.
- A malformed `If-Match` value returns `400 INVALID_REQUEST` with an
  `If-Match` field detail. Only strong quoted positive integers such as `"3"`
  are accepted; weak tags and `*` are rejected.
- A stale version returns `412 VERSION_CONFLICT` before field validation or
  database writes.
- A successful update increments `version` and returns
  `ETag: "<new version>"`.

Example:

```http
PATCH /api/v1/tasks/6f1c9f5e-4e0d-4f7c-9a1e-1c2b3d4e5f60 HTTP/1.1
Content-Type: application/json
If-Match: "4"

{"status": "done"}
```

```http
HTTP/1.1 200 OK
ETag: "5"
Content-Type: application/json

{
  "data": { "...": "...", "status": "done", "version": 5 },
  "meta": { "request_id": "..." }
}
```

## Implementation

### Partial-field type

`internal/tracker/patch.go` adds `patchField[T]`, which distinguishes three
states that `encoding/json` normally collapses:

- property absent (`Present == false`)
- property explicitly `null` (`Present == true`, `Null == true`)
- property with a value (`Present == true`, `Null == false`)

The same file contains merge helpers for required strings, optional strings,
UUIDs, timestamps, dates, tags, and JSON metadata, plus request-to-service
converters for UUIDs, timestamps, and dates.

### Services

`UpdateApplicationInput`, `UpdateTaskInput`, and `UpdateProjectInput` now carry
`patchField` values and the expected version from `If-Match`. Each service:

1. rejects a non-positive expected version;
2. loads the current record scoped to the authenticated user;
3. compares the stored version immediately, returning `ErrVersionConflict`
   when it differs;
4. merges supplied fields with the stored record;
5. validates the merged representation (required text, enums, metadata JSON);
6. runs the existing version-guarded `UPDATE ... WHERE version = $n` query;
7. maps a no-row update to `ErrNotFound` or `ErrVersionConflict` as before.

No schema migration was required because the existing update queries already
guard on `version` and increment it.

### Handlers and router

- `requireIfMatch` parses and validates the header.
- Update handlers set the expected version on the service input and call
  `setETag` with the returned record version.
- `respondServiceError` maps `ErrVersionConflict` to `412`.
- `cmd/api/router.go` registers `.Patch(...)` for the three update routes.
- `apiresponse` gains `PRECONDITION_REQUIRED` and the HTTP 428 mapping.

### OpenAPI and docs

- Update schemas no longer require fields or include `version`.
- Update operations are documented as `PATCH`, require the shared `If-Match`
  parameter, document `ETag` on `200`, and include `412`/`428` responses.
- Nullable update properties document `nullable: true` so clients can clear
  them.
- `README.md` describes partial updates and the concurrency status table.
- `docs/pipeline.md` marks Task 3 complete.

## Tests

New and updated coverage includes:

- ETag parsing: quoted versions, weak tags, `*`, zero, negatives, malformed
  values, missing headers.
- Application handler:
  - missing `If-Match` returns 428 without touching the repository;
  - malformed `If-Match` returns 400 with a field detail;
  - partial update preserves omitted fields and returns the new ETag;
  - explicit `null` clears a nullable field;
  - `version` in the body is rejected;
  - stale task version returns 412 `VERSION_CONFLICT` before the update query.
- Project handler: successful PATCH returns ETag and stale version returns 412.
- Service tests: partial input normalization, metadata validation, version
  conflicts, and missing records.
- Router integration tests: PATCH with write scope, rejection without write
  scope, missing `If-Match` returns 428, and stale `If-Match` returns 412.

## Verification

Run from the repository root:

```sh
gofmt -l .
go vet ./...
sqlc diff
go test -race ./...
```

Integration tests were run against a disposable PostgreSQL cluster with the
migrations applied:

```sh
initdb -D /tmp/opencode/tracker-pg
pg_ctl -D /tmp/opencode/tracker-pg -o "-p 55432 -k /tmp/opencode" start
createdb -h /tmp/opencode -p 55432 tracker_test
goose -dir sql/migrations postgres \
  "postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" up
DATABASE_URL="postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" \
  go test -race ./...
pg_ctl -D /tmp/opencode/tracker-pg stop
```

The OpenAPI document was parsed with `python3 -c "import yaml;
yaml.safe_load(open('api/openapi.yaml'))"`.

Verification result: all checks pass (formatting clean, vet clean, no sqlc
diff, OpenAPI parses, and the race-enabled unit and PostgreSQL integration
suites pass).
