# Indian Cafe — Go + Docker + Vercel

## Fix the owner service configuration error

The screenshot error means the cloud service has not been configured, not that the owner password is necessarily incorrect. The site now identifies missing settings without exposing credentials. On Vercel add `ADMIN_PASSWORD` (16–500 characters), `UPSTASH_REDIS_REST_URL`, `UPSTASH_REDIS_REST_TOKEN`, and `CAFE_STORAGE=redis` for Production. The Redis integration may instead supply `KV_REST_API_URL` and `KV_REST_API_TOKEN`; a complete pair is accepted. Set `COOKIE_SECURE=true`. Set `PUBLIC_ORIGIN=https://indiancafeuk.vercel.app` for Production, or omit it to use same-host origin validation. A preview-only variable does not apply to Production. Do not include a path. `BIND_ADDRESS` and `HOST_PORT` are Docker Compose settings and are unnecessary in Vercel. Use separate Redis storage or prefix and password for Preview.

Create/connect Redis using the Vercel Storage/Marketplace integration or https://console.upstash.com/ and copy the REST URL and full-access token. Redeploy Production after saving variables. Open `/readyz` to check configuration and Redis connectivity (HTTP 200 and `{"ready":true}` means the check passed; 503 indicates missing configuration or unavailable Redis). This is distinct from `/healthz`, which checks the web process only. `/readyz` does not guarantee write permissions; verify with a real test enquiry and admin login. No live credentials are bundled.

For a self-contained Docker deployment, use `.env.example` and `docker compose up --build -d`; file storage requires no Redis. Do not use file storage on Vercel because container storage is temporary.

The existing responsive website, real café photos, 48 menu entries, official menu PDFs, enquiry forms and owner dashboard are included. The Google Maps iframe is now **inside the left location/contact card**, adjacent to opening hours on desktop. On mobile the cards stack. The separate map row is removed. The map requires network access to Google; the directions link remains usable if embedding fails.

## Quick start: Docker Compose

Install Docker with the Compose plugin. From this directory:

```sh
cp .env.example .env
```

Edit `.env` and set a unique `ADMIN_PASSWORD` of at least 16 characters. The example is configured for local HTTP testing at `http://localhost:3000`. Keep `COOKIE_SECURE=false` only for that private local test. If changing the port, also change `PUBLIC_ORIGIN` to match the browser URL.

```sh
docker compose up --build -d
docker compose logs -f cafe
```

- Website: http://localhost:3000
- Owner login: http://localhost:3000/admin
- Health check: http://localhost:3000/healthz

Stop with `docker compose down`. **Do not use `docker compose down -v` unless you intend to delete the stored enquiries.** The named volume `cafe-data` preserves data across restarts, container replacements and image upgrades.

## Run directly with Go (no Docker)

Go 1.23+; the project has no third-party Go modules. Bash example:

```sh
export ADMIN_PASSWORD='replace-with-your-own-long-password'
export COOKIE_SECURE=false
export PUBLIC_ORIGIN=http://localhost:3000
go run .
```

PowerShell example:

```powershell
$env:ADMIN_PASSWORD = 'replace-with-your-own-long-password'
$env:COOKIE_SECURE = 'false'
$env:PUBLIC_ORIGIN = 'http://localhost:3000'
go run .
```

Use `go build -o indian-cafe .` for a native executable. All website assets and menu data are embedded into the executable at build time. Changes to `public/` or `menu.json` require a rebuild. Go reads environment variables, not dotenv files; Docker Compose loads `.env` automatically. No npm, Node.js, Redis or paid database is required for local Docker/file mode. Vercel requires durable cloud storage.

## Production VPS deployment

Run one container only. Put an HTTPS reverse proxy (Nginx, Caddy, Traefik, etc.) on the host in front of `127.0.0.1:3000`, with a valid TLS certificate for the site. In `.env` set:

```dotenv
ADMIN_PASSWORD=your-own-long-random-password
PUBLIC_ORIGIN=https://indiancafe.uk
COOKIE_SECURE=true
BIND_ADDRESS=127.0.0.1
HOST_PORT=3000
```

Replace the password before use. Configure your reverse proxy to preserve the request host and set/append X-Forwarded-For correctly; only set `TRUSTED_PROXY_CIDRS` to the verified actual proxy address(es) as seen from the container. Without this setting, rate limiting behind a proxy is shared by the proxy IP, by design. Do not trust arbitrary client-provided forwarding headers. Redirect HTTP to HTTPS at the proxy. Use a single canonical origin (redirect www if necessary). Run `docker compose up -d --build`. Configure your domain DNS and firewall independently. This project replaces the old Node/Vercel runtime. Deploy with Docker Compose on a VPS, or use the separate Vercel Container runtime configuration below. No TLS certificate or live DNS configuration is bundled.

## Storage, migration and backup

The Go application stores enquiries in a private JSON file (`.data/requests.json` for direct Go execution, `/data/requests.json` in Docker). Writes use a mutex, a temporary file, fsync and atomic replacement. This is appropriate for a small café with a single running instance. It is **not** a multi-replica database. Do not run multiple containers against the same data volume. In file mode, owner sessions and rate limits are in memory and reset when the process restarts; enquiries do not reset. In Redis mode all three are shared across instances. Owner login expires after eight hours and logout revokes the session.

To export a consistent backup (even while running, because the file is atomically replaced):

```sh
docker compose cp cafe:/data/requests.json ./requests-backup.json
```

The file is created on the first successful submission. Protect backups as personal data. To restore, stop the café service, mount the same named volume in a temporary helper container, copy the backup into `/data/requests.json` with owner UID/GID 10001 and mode 0600, and restart. Verify records in the owner dashboard. Back up regularly and before upgrades.

The previous Node local store format (`{"records":{...},"limits":{...}}`) can be imported using the same restore procedure; the Go server ignores old rate-limit data. Existing Upstash production records are **not automatically migrated**: export their record objects into `{"records":{"record-id":{...}}}` first. Keep an independent backup of the old database. No customer data was supplied or bundled in this ZIP.

## Owner functionality

Customers can submit a table pre-booking, party order, callback or menu order enquiry. No payment is taken and a booking is not confirmed automatically. The owner can sign in, view and filter requests, call/email customers, add private notes, update status and delete records. Menu prices are determined on the server from the shared embedded `menu.json`, not client-submitted prices. Four dishes without official prices remain unpriced. All supplied real food photographs, existing hours and contact details are retained.

## Tests

```sh
go test -race ./...
go vet ./...
```

Tests cover the API, owner login/session, request validation, duplicate requests, server pricing, saved data across app recreation, private file protection and map placement. Docker execution and live map loading require a Docker-enabled host and internet access respectively. The Redis REST integration is tested against a simulated HTTPS service; it still needs verification against your live Redis database.

## Deploy on Vercel (Go container, no Node.js)

Vercel's Container runtime is beta and runs containers as stateless Functions. It does not run the Docker Compose volume; use the supplied `Dockerfile.vercel` and `vercel.json` (Container framework), plus an Upstash Redis database for permanent records, sessions and rate limiting. See https://vercel.com/kb/guide/docker and https://vercel.com/changelog/deploy-a-container-from-a-plain-dockerfile.

1. Push the **contents** of this project directory (including `Dockerfile.vercel`, `vercel.json`, `remote.go`, `public/`) to your Git repository. Replace the old project files; do not keep the old `api/` Node/Go Functions or legacy rewrites.
2. Import/select that repository in Vercel. Set Root Directory to the folder containing `vercel.json`; use the Container framework (not static/Other). Remove previous custom build, install and output-directory overrides. Do not set `public` as the root.
3. Create an Upstash Redis database (Vercel Marketplace or Upstash). Choose a region appropriate for UK customer data, configure suitable retention and backups, and ensure eviction is disabled for enquiry data. Copy its REST URL and full-access REST token. Do not put these in code or in browser variables.
4. In Vercel Project Settings → Environment Variables set the following for Production. Use distinct credentials/database or prefix for previews.

| Variable | Value |
|---|---|
| `ADMIN_PASSWORD` | A unique strong password (16–500 characters) |
| `UPSTASH_REDIS_REST_URL` | Your database HTTPS REST URL |
| `UPSTASH_REDIS_REST_TOKEN` | Your database REST token |
| `CAFE_STORAGE` | `redis` |
| `PORT` | `3000` |
| `COOKIE_SECURE` | `true` |
| `PUBLIC_ORIGIN` | `https://indiancafeuk.vercel.app` (change to your actual canonical domain) |
| `CAFE_REDIS_PREFIX` | `indiancafe:v1` (optional; unique per environment) |

Do not reuse a localhost `PUBLIC_ORIGIN` for production. If using multiple domains, redirect alternate domains to your configured origin. For preview deployments set their actual origin or leave `PUBLIC_ORIGIN` unset and use same-host validation.

5. Redeploy from the new commit. Visit `/`, `/#menu`, `/admin`, `/healthz`, `/readyz`. The public menu and admin login screen now load even if the Redis settings are absent; submissions and login deliberately return a clear service-unavailable error instead of saving data to temporary disk or silently dropping records. Submit a test enquiry, log in, confirm the enquiry appears, then delete the test record. Verify it survives a redeployment.

Vercel's native Container support must be available for your project/plan. If it is unavailable, deploy the exact same Go app via Docker Compose on a VPS and point your domain there. Vercel is not required for that route. No live Vercel deployment or live Redis connection was performed for this package.

### Cloud storage behavior

Redis hash `<prefix>:records` stores enquiry JSON by ID. Atomic HSETNX prevents duplicate records; conditional updates avoid overwriting concurrent edits. Sessions expire after 8 hours and rate counters after 15 minutes. Cloud mode does not use the container filesystem. Current owner list scans the records hash, then paginates 50 at a time; suitable for a small café, not an unbounded high-volume database. Export/backup the database regularly. Existing file-mode records or legacy Upstash records require a deliberate migration to the new hash format; never clear the old database before verifying migration.

`public/menu.js` is a bundled copy of `menu.json`, so the menu is available in the container or in a static preview. After editing `menu.json`, regenerate it using `python3 -c 'from pathlib import Path; Path("public/menu.js").write_bytes(b"window.CAFE_MENU = "+Path("menu.json").read_bytes()+b";")'` and run `go test ./...` to verify both agree. The marked three-item strip under the homepage hero has been removed.
