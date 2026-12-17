# Render and Cloudflare deployment

The production request path is:

```text
Browser → Cloudflare Worker → Render Go API → Render PostgreSQL
```

The Worker serves the Vite build and proxies `/api/*` to Render. The browser
therefore uses the same origin for the frontend and API; the app's session and
CSRF cookies work without cross-origin credentials or CORS configuration.

## Before deploying

- Push the source branch to GitHub so Render and Cloudflare can build it.
- The API reads Render's `PORT` environment variable and falls back to `8080`
  for local development.
- Do not commit database credentials or put `DATABASE_URL` in Cloudflare.
- The included Render Blueprint uses Frankfurt and free plans as a temporary
  setup. Render free web services sleep after inactivity, and free Postgres
  expires after 30 days. Do not rely on it for durable user data.

## Render

1. In the Render Dashboard choose **New → Blueprint Instance**, connect this
   repository, and select the `adedamolaade-go-api-cli` branch. Render reads
   `render.yaml` to create the Go service and PostgreSQL database in Frankfurt.
2. Confirm the free plans and environment settings in the Blueprint review
   before creating the resources. The API starts Goose migrations before
   startup; this is suitable for the single free instance.

3. After the first deploy, copy the service's **public HTTPS URL** (for example,
   `https://personal-activity-tracker-api.onrender.com`) for the Cloudflare
   Worker. Do not use Render's internal URL for this cross-provider connection.

## Cloudflare Workers

The Worker entry point and Wrangler configuration are in `frontend/src/worker.ts`
and `frontend/wrangler.jsonc`. The Worker forwards API requests to the
`API_ORIGIN` variable and serves other requests from the built frontend assets.
It replaces `X-Forwarded-For` with Cloudflare's `CF-Connecting-IP` so the API's
login rate limiter uses the originating client IP rather than a caller-supplied
forwarded header.

1. Connect the GitHub repository under **Workers & Pages → Workers Builds**.
   Select the `adedamolaade-go-api-cli` branch and set the root directory to
   `frontend`.
2. Set the build command to `npm ci`; set the deploy command to
   `npm run deploy:worker`.
3. Set the Worker variable `API_ORIGIN` to the Render API's public HTTPS origin,
   without a path suffix. The current value is in `frontend/wrangler.jsonc`.
4. Bind the desired custom domain to the Worker.
5. Deploy. The frontend calls relative `/api/v1/...` paths; do not set a
   browser-facing API URL to the Render hostname.

## Verify

- `https://<render-service>.onrender.com/health/ready` returns a successful
  health response.
- The Cloudflare custom domain loads the frontend and its client-side routes.
- Registration, login, refresh, logout, and one authenticated write work.
- In browser developer tools, API requests go to the Cloudflare hostname and
  the session and CSRF cookies are set with `Secure`.

The Render service's public URL remains reachable directly. Keep authorization
and validation in the API; do not treat the Cloudflare Worker URL or an
unpublished origin URL as a security boundary.
