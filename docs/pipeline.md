# Delivery Pipeline: Next 5 Tasks

Baseline: 11 December 2026.

Current state after `a3a8f7d` and `1e93487`:

- Implemented: auth/sessions/tokens, profile settings, applications, tasks,
  activities, reminders, projects, companies, dashboard, agenda, idempotency,
  insights, CSRF, rate limiting, registration-disable, email delivery,
  observability.
- Projects, companies, dashboard, agenda, and insights are documented in
  OpenAPI and covered by handler, router, and PostgreSQL integration tests.
- Applications validate that a linked `company_id` belongs to the authenticated
  user; cross-tenant IDs return `404`.
- `EMAIL_DELIVERY_ENABLED` (default `false`) gates the email channel for both
  manually scheduled and automatically generated reminders.
- Email reminders are delivered via SMTP when `SMTP_HOST` is configured on the
  worker; otherwise they remain pending.
- The API uses the shared `data`/`meta` and `error` envelopes, with request IDs
  and pagination metadata on every list response.
- Application, task, and project updates use `PATCH` with partial bodies,
  `If-Match` preconditions, `ETag` responses, and `412 VERSION_CONFLICT`
  responses for stale versions.
- Application detail includes the full event timeline, and manual timeline
  events can be appended with `POST /api/v1/applications/{applicationID}/events`.
- Mutating endpoints accept an `Idempotency-Key` header for safe retries;
  responses are stored and replayed per `(user, key)`, and key reuse with a
  different body returns `409`.
- Insights expose funnel, heatmap, time in stage, and streaks read models.
- Session-authenticated mutating requests require double-submit cookie CSRF
  protection (`X-CSRF-Token` header matching `csrf_token` cookie).
- Login is rate limited per client IP (`429` with `Retry-After`).
- Registration can be disabled with `REGISTRATION_ENABLED=false` (`403`).
- Not implemented yet: import/export and the remaining frontend workflows.

Each task below is independently shippable. Complete them in order.

---

## Task 1 — ✅ Complete: stabilize the projects slice and reminder channels

**Goal:** leave the newly added projects module fully documented and verified,
and remove the email-reminder inconsistency.

Scope:

- Add `/api/v1/projects` and `/api/v1/projects/{projectID}` to
  `api/openapi.yaml`, including request/response schemas and the
  `projects:read` / `projects:write` access-token scopes.
- Add real-PostgreSQL integration tests for projects: create, list, search,
  get, version-conflict update, archive, tenant isolation, and project links
  from tasks/activities.
- Remove the `strconv.IntSize` placeholder hack in
  `internal/tracker/project_handler.go`.
- Reconcile reminder channel selection:
  - manual scheduling rejects `email`,
  - automatic generation still chooses `email` when `email_reminders` is true.
  - Introduce an explicit `EMAIL_DELIVERY_ENABLED` setting (default false) or
    force automatic generation to `in_app` until a provider exists. Use one
    rule for manual and automatic reminders and document it.

Acceptance:

- `sqlc diff`, `gofmt`, `go vet`, and `go test -race ./...` pass.
- Project SQL passes against a disposable PostgreSQL cluster.
- OpenAPI parses and documents every project route and scope.
- Enabling `email_reminders` cannot produce undeliverable email reminders
  before an email provider is configured.

---

## Task 2 — ✅ Complete: API envelopes, request IDs, and pagination metadata

**Goal:** make success and error responses match the design's single contract.

Scope:

- Success: `{ "data": ..., "meta": { "request_id": ... } }`.
- Lists: add `page`, `page_size`, and `total` to `meta`.
- Errors: `{ "error": { "code", "message", "fields", "request_id" } }`.
- Read the request ID from `requestmeta` so headers and bodies agree.
- Update `writeJSON`, `writeError`, `writeAPIError`, and every handler.
- Update OpenAPI response schemas and all handler/router tests.

Acceptance:

- No endpoint returns a bare DTO or a bare `{ "error": "..." }`.
- Errors carry `request_id`, a stable machine-readable code, and field details
  where validation failed.
- Pagination metadata is present and documented for every list endpoint.

Delivered:

- `internal/apiresponse` owns the success, list, and error envelopes and the
  stable error codes: `INVALID_REQUEST`, `VALIDATION_FAILED`, `UNAUTHORIZED`,
  `FORBIDDEN`, `NOT_FOUND`, `CONFLICT`, `VERSION_CONFLICT`, `RATE_LIMITED`,
  `METHOD_NOT_ALLOWED`, and `INTERNAL_ERROR`.
- Every success and error path, including the panic recoverer, router 404s, and
  router 405s, writes through that package.
- List handlers run matching `Count*` queries and return `page`, `page_size`,
  and `total`; `page_size` stays capped at 100.
- OpenAPI defines `Meta`, `ListMeta`, `ErrorBody`, and a response wrapper for
  each resource and list.

---

## Task 3 — ✅ Complete: PATCH, ETag, If-Match, and 412 conflicts

**Goal:** implement optimistic concurrency the way the design specifies.

Scope:

- Convert application, task, and project updates from `PUT` with a body
  `version` to `PATCH` with partial fields.
- Require `If-Match` for versioned updates, return the new `ETag`, and return
  `412 VERSION_CONFLICT` when the stored version is stale.
- Remove `version` from update request bodies; keep it in responses.
- Define and document behavior when `If-Match` is missing.
- Update OpenAPI, handlers, services, and conflict tests.

Acceptance:

- Stale writes return `412`, not `409`.
- Successful updates return the new `ETag` and version.
- Two-tab/two-client conflict scenarios are covered by tests.
- `PUT` is no longer documented for these resources.

Result:

- Updates use `PATCH` and merge only the JSON properties that were sent;
  explicit `null` clears nullable fields.
- Missing `If-Match` returns `428 PRECONDITION_REQUIRED`, malformed tags return
  `400 INVALID_REQUEST`, and stale versions return `412 VERSION_CONFLICT`.
- Successful updates return `ETag: "<new version>"` and keep `version` in the
  response body.
- Handler, service, router, and OpenAPI tests cover partial merges, null
  clearing, missing/malformed tags, stale versions, and write-scope routing.
- Implementation notes are in `docs/task-3-patch-etag.md`.

---

## Task 4 — ✅ Complete: Companies CRUD and application company linkage

**Goal:** add the last missing core record and make `applications.company_id`
usable.

Status:

- `sql/queries/companies.sql` and sqlc-generated methods cover create, get,
  list, count, update, and archive.
- `GET`/`POST /api/v1/companies` and
  `GET`/`PATCH`/`DELETE /api/v1/companies/{companyID}` are wired with
  `companies:read` / `companies:write` scopes.
- Name search, watch-status and tag filters, pagination, optimistic versioning,
  and archive are implemented.
- Applications validate `company_id` ownership and return `404` for foreign IDs.
- OpenAPI, unit/handler/router tests, and PostgreSQL integration tests cover the
  module.
- Implementation notes are in `docs/task-4-companies.md`.

Scope:

- Add `sql/queries/companies.sql`, sqlc-generated methods, a company service,
  handlers, and routes for list/get/create/update/archive.
- Support name search, watch status, tags, pagination, versioning, and archive.
- Add `companies:read` / `companies:write` token scopes and OpenAPI schemas.
- Verify application create/update validates that `company_id` belongs to the
  authenticated user, and add tests for cross-tenant rejection.
- Add real-PostgreSQL integration tests.

Acceptance:

- Companies can be created, watched, searched, updated, and archived.
- Applications can only reference the caller's companies.
- Cross-tenant IDs return `404`, not `403`.
- OpenAPI and integration tests cover the module.

---

## Task 5 — ✅ Complete: Application timeline and events

**Goal:** expose the history that application writes already record.

Status:

- `sql/queries/application_events.sql` lists events chronologically and inserts
  manual events with an ownership check.
- `GET /api/v1/applications/{applicationID}` now returns the application with
  its `events` timeline, including generated `created` and `status_changed`
  events.
- `POST /api/v1/applications/{applicationID}/events` accepts `note_added`,
  `follow_up`, `interview`, `assessment`, and `other`.
- Event type and description are validated. Foreign, missing, or archived
  applications return `404`.
- OpenAPI, service/handler/router tests, and PostgreSQL integration tests cover
  ordering, tenant isolation, and generated history.
- Implementation notes are in `docs/task-5-application-events.md`.

Scope:

- Add queries to list application events in chronological order and insert a
  manual event.
- Include status history in `GET /api/v1/applications/{applicationID}`.
- Add `POST /api/v1/applications/{applicationID}/events` for `note_added`,
  `follow_up`, `interview`, `assessment`, and `other`.
- Validate event type, description, and ownership.
- Update OpenAPI with event schemas and tests for ordering, tenant isolation,
  and created/status-changed history.

Acceptance:

- Application detail shows the full event history.
- Manual events persist in the correct application timeline.
- Event creation cannot cross tenant boundaries.
- Status changes already written by existing queries appear in history.

---

## Task 6 — ✅ Complete: Capture with Idempotency-Key replay protection

**Goal:** support safe retries of mutating requests via client-supplied
idempotency keys.

Status:

- `sql/queries/idempotency_keys.sql` with `GetIdempotencyKey` and
  `CreateIdempotencyKey` queries.
- `internal/idempotency` package with `Service` and HTTP middleware.
- Middleware captures and replays responses for mutating requests that supply
  an `Idempotency-Key` header; key reuse with a different body returns 409.
- Applied to all authenticated mutating routes (POST, PATCH, DELETE).
- OpenAPI `Idempotency-Key` header documented on all mutating endpoints.
- Unit, handler/router, and PostgreSQL integration tests cover the module.
- Implementation notes are in `docs/task-6-idempotency.md`.

## Task 7 — ✅ Complete: Insights — funnel, heatmap, time in stage, streaks

**Goal:** expose read-only analytical views over a user's data.

Status:

- `sql/queries/insights.sql` with `GetFunnel`, `GetHeatmap`,
  `GetTimeInStage`, and `GetStreaks` queries.
- `InsightsService` with an `InsightsRepository` interface and four read-only
  methods.
- `GET /api/v1/insights/funnel`, `/api/v1/insights/heatmap`,
  `/api/v1/insights/time-in-stage`, `/api/v1/insights/streaks`.
- Guarded by the `insights:read` access-token scope.
- OpenAPI schemas, paths, and tag documented.
- Unit, handler/router, and PostgreSQL integration tests cover all four
  endpoints.
- Implementation notes are in `docs/task-7-insights.md`.

## Task 8 — ✅ Complete: CSRF, login rate limiting, registration-disable switch

**Goal:** harden the API against CSRF, brute-force login, and unwanted
registrations.

Status:

- `internal/ratelimit/rate_limit.go` — fixed-window rate limiter with
  `ClientIP` extraction and HTTP middleware returning 429.
- `internal/csrf/csrf.go` — double-submit cookie CSRF middleware
  (`X-CSRF-Token` header vs `csrf_token` cookie) for session-authenticated
  mutating requests.
- `REGISTRATION_ENABLED` env var (default `true`); when `false`,
  `POST /api/v1/auth/register` returns 403.
- Login (`POST /api/v1/auth/login`) rate limited per client IP; configurable
  via `RATE_LIMIT_LOGIN_MAX_ATTEMPTS` and `RATE_LIMIT_LOGIN_WINDOW`.
- Login handler sets `csrf_token` cookie on successful authentication.
- OpenAPI `CSRFTokenParam`, `TooManyRequests` response, `429` on login,
  `403` on register.
- Unit and router integration tests cover all three features.
- Implementation notes are in `docs/task-8-security.md`.

## Task 9 — ✅ Complete: Email delivery provider

**Goal:** deliver email reminders via SMTP.

Status:

- `internal/email` package with `Provider` interface, `Message` struct, and
  `SMTPProvider` implementation.
- `EmailReminderDeliverer` implements `ReminderDeliverer`: looks up the
  reminder owner's email and sends the reminder through an email provider.
- `ChannelDeliverer` routes reminders by channel: `email` to the email
  deliverer, everything else to the in-app deliverer.
- Worker reads `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`,
  `SMTP_FROM`; when `SMTP_HOST` is set, email reminders are delivered.
- Unit tests for the provider, deliverer, and channel routing.
- Implementation notes are in `docs/task-9-email-delivery.md`.

## Task 10 — ✅ Complete: Idempotency key cleanup job

**Goal:** periodically delete expired idempotency keys from the worker.

Status:

- `sql/queries/idempotency_keys.sql` adds `DeleteExpiredIdempotencyKeys`
  query keyed by `created_at` cutoff.
- `internal/idempotency.Service.CleanupExpired` deletes keys older than a
  configurable TTL.
- Worker runs cleanup every hour (configurable via
  `IDEMPOTENCY_CLEANUP_INTERVAL`) with a 30-day TTL
  (configurable via `IDEMPOTENCY_KEY_TTL`), plus an immediate run on startup.
- Unit tests for cleanup and error propagation.

## Queued after this pipeline

- CLI (`cmd/track`) is implemented.
- React/TypeScript frontend has started with session auth, dashboard and
  insights views, paginated record lists, and quick task/activity/reminder
  creation. Remaining frontend work includes full record detail/edit flows.
- Import/export is still outstanding.
