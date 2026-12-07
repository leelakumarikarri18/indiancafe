# Indian Cafe — Go + Docker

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

Use `go build -o indian-cafe .` for a native executable. All website assets and menu data are embedded into the executable at build time. Changes to `public/` or `menu.json` require a rebuild. Go reads environment variables, not dotenv files; Docker Compose loads `.env` automatically. No npm, Node.js, Redis or paid database is required.

## Production VPS deployment

Run one container only. Put an HTTPS reverse proxy (Nginx, Caddy, Traefik, etc.) on the host in front of `127.0.0.1:3000`, with a valid TLS certificate for the site. In `.env` set:

```dotenv
ADMIN_PASSWORD=your-own-long-random-password
PUBLIC_ORIGIN=https://indiancafe.uk
COOKIE_SECURE=true
BIND_ADDRESS=127.0.0.1
HOST_PORT=3000
```

Replace the password before use. Configure your reverse proxy to preserve the request host and set/append X-Forwarded-For correctly; only set `TRUSTED_PROXY_CIDRS` to the verified actual proxy address(es) as seen from the container. Without this setting, rate limiting behind a proxy is shared by the proxy IP, by design. Do not trust arbitrary client-provided forwarding headers. Redirect HTTP to HTTPS at the proxy. Use a single canonical origin (redirect www if necessary). Run `docker compose up -d --build`. Configure your domain DNS and firewall independently. This project replaces the old Node/Vercel runtime; it is designed for a VPS/container host, not a static Vercel upload. No TLS certificate or live DNS configuration is bundled.

## Storage, migration and backup

The Go application stores enquiries in a private JSON file (`.data/requests.json` for direct Go execution, `/data/requests.json` in Docker). Writes use a mutex, a temporary file, fsync and atomic replacement. This is appropriate for a small café with a single running instance. It is **not** a multi-replica database. Do not run multiple containers against the same data volume. Owner sessions and rate limits are in memory and reset when the process restarts; enquiries do not reset. Owner login expires after eight hours and logout revokes the session.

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

Tests cover the API, owner login/session, request validation, duplicate requests, server pricing, saved data across app recreation, private file protection and map placement. Docker execution and live map loading require a Docker-enabled host and internet access respectively.
# indiancafe
