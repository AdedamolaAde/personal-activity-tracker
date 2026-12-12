# Task 4 implementation: Companies CRUD and application company linkage

Date: 12 December 2026

## What changed

The tracker now exposes a complete companies module and applications can link to
the caller's companies safely.

- Added `sql/queries/companies.sql` with create, get, list, count, update, and
  archive queries.
- Added a `CompanyService` and `CompanyHandler` following the existing project
  patterns: partial `PATCH`, `If-Match`, `ETag`, pagination metadata, and
  archive-to-hide semantics.
- Added `companies:read` and `companies:write` access-token scopes.
- Added `/api/v1/companies` and `/api/v1/companies/{companyID}` to OpenAPI with
  request/response schemas, shared responses, and scope documentation.
- Application create/update now verifies that a supplied `company_id` belongs to
  the authenticated user. A missing, archived, or foreign company returns `404`
  (`NOT_FOUND`) instead of leaking a `403` or a raw database constraint error.
- Added unit, handler, router, and real-PostgreSQL integration tests.

## Endpoints

| Method | Path | Scope | Result |
| --- | --- | --- | --- |
| `GET` | `/api/v1/companies` | `companies:read` | Paginated, searchable list |
| `POST` | `/api/v1/companies` | `companies:write` | `201` with the new company |
| `GET` | `/api/v1/companies/{companyID}` | `companies:read` | Company with `ETag` |
| `PATCH` | `/api/v1/companies/{companyID}` | `companies:write` | Partial update with `If-Match` |
| `DELETE` | `/api/v1/companies/{companyID}` | `companies:write` | `204`, archives the company |

Session-authenticated requests keep working without token scopes, matching the
rest of the API.

## Query behavior

- `search` matches the company name with a case-insensitive substring.
- `watch_status` filters one of `watching`, `interested`, `not_interested`, or
  `archived`.
- `tag` matches one exact tag from the company's `tags` array.
- `limit` and `offset` use the shared pagination rules; `page`, `page_size`, and
  `total` appear in `meta`.
- Listing is ordered by lower-cased name, then newest first.
- Archived companies are hidden from get and list. Archiving sets
  `watch_status = 'archived'`, `archived_at`, increments `version`, and is
  idempotent: a second archive returns `404`.

## Validation and concurrency

- `name` is trimmed and must be non-empty.
- `watch_status` must be one of the allowed enum values. It defaults to
  `watching` on create.
- `notes` defaults to an empty string and `tags` to an empty array.
- Update bodies are strict partial objects. Omitted fields stay unchanged; an
  explicit `null` clears nullable fields.
- Updates require a strong `If-Match: "<version>"` header:
  - missing header → `428 PRECONDITION_REQUIRED`;
  - malformed header → `400 INVALID_REQUEST`;
  - stale version → `412 VERSION_CONFLICT`;
  - success → `ETag: "<new version>"`.
- `version` is response-only and is rejected in request bodies by the strict
  decoder.

## Application linkage

`applications.company_id` already had a composite foreign key to
`companies (id, user_id)`. The service now checks ownership before writing, so
cross-tenant IDs become a deterministic `404 NOT_FOUND`. The composite foreign
key remains the database-level backstop, and `mapDatabaseError` maps foreign-key
violations to `ErrNotFound` as well.

When updating an application, ownership is checked only when the request
supplies `company_id`; omitted fields preserve the existing link.

## Tests

- Service tests:
  - create trims input, defaults watch status, and normalizes URLs;
  - empty names and invalid watch statuses are rejected before the repository;
  - list defaults `limit` to 20 and validates filters;
  - update preserves omitted fields, clears null fields, detects stale versions,
    and maps missing rows to `ErrNotFound`;
  - archive returns `ErrNotFound` when no row is affected;
  - application create/update reject a company owned by another user.
- Handler tests: create/list/get/update/archive, field-level validation errors,
  default watch status, `ETag`, `428` without `If-Match`, and `412` for a stale
  version.
- Router integration tests: authentication, session access, read/write scopes,
  insufficient scopes, cross-tenant-safe company lookups, update preconditions,
  and archive.
- PostgreSQL integration tests:
  - create defaults, get, tenant isolation, name search, watch-status and tag
    filters, pagination;
  - optimistic update and stale-update rejection;
  - applications linking to the owner's company;
  - cross-tenant application links rejected by the composite foreign key;
  - archive hides the company and is idempotent.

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
initdb -D /tmp/opencode/tracker-pg-task4 -A trust --no-locale
pg_ctl -D /tmp/opencode/tracker-pg-task4 -o "-p 55432 -k /tmp/opencode" start
createdb -h /tmp/opencode -p 55432 tracker_test
goose -dir sql/migrations postgres \
  "postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" up
DATABASE_URL="postgres://$(id -un)@localhost:55432/tracker_test?sslmode=disable" \
  go test -race ./...
pg_ctl -D /tmp/opencode/tracker-pg-task4 stop
```

The OpenAPI document was parsed with
`python3 -c "import yaml; yaml.safe_load(open('api/openapi.yaml'))"`.

Verification result: all checks pass (formatting clean, vet clean, no sqlc
diff, OpenAPI parses, and the race-enabled unit, handler, router, and PostgreSQL
integration suites pass).
