# Indian Cafe — Go + Docker + JSON file storage

Complete café website and owner portal, with all existing menu items, photographs, opening animation, bookings, enquiries and contact map. Go serves embedded HTML, CSS, JavaScript, images and menu data. No external database or JavaScript build tools are required.

## Fix: Owner service unavailable on Vercel

The old deployment executed Go directly as a Vercel Function instead of forwarding to Docker. This release has one project root, one Docker application and a root `vercel.mjs` (not a separate Vercel project). The Vercel build checks that the HTTPS Docker origin has writable storage, a protected admin API and a working admin page before publishing. Direct Vercel execution remains blocked to prevent booking loss.

When upgrading an existing repository, extract the project **contents** into its root, preserving the private `.env` and the Docker volume. Review and remove obsolete deployment configurations with:

```sh
node scripts/fix-vercel-config.mjs
node scripts/fix-vercel-config.mjs --clean
node scripts/fix-vercel-config.mjs
```

The first command lists conflicts (and exits nonzero if any exist); the second deletes only the obsolete config files listed by the script. Review and remove any old `compose.yaml` or `compose.yml` after saving needed settings; the supplied `docker-compose.yml` is canonical. Review `git status` before committing, and never commit secrets, customer data or backups. Push the updated root and deleted obsolete Vercel configs. Set the Vercel Root Directory to `./` (repository root), not `vercel-proxy`. See production steps below.

## Start with Docker Compose

Requires Docker Engine with the Compose plugin (or Docker Desktop).

1. Extract this ZIP and open the `indian-cafe` directory. On Linux/macOS, `sh start.sh` creates a private `.env` with a random owner password if none exists, starts Docker and waits for health. Read the password privately from `.env`. Alternatively, use the manual steps below.
2. Run `cp .env.example .env` (PowerShell: `Copy-Item .env.example .env`).
3. Edit `.env` and set `ADMIN_PASSWORD` to your own unique password of at least 16 characters. The example intentionally contains no password.
4. For local testing leave `COOKIE_SECURE=false`, `PUBLIC_ORIGIN=http://localhost:3000,http://127.0.0.1:3000`, `BIND_ADDRESS=127.0.0.1` and `HOST_PORT=3000` unchanged.
   If you change HOST_PORT, update both local PUBLIC_ORIGIN entries to match.
5. Run:

```sh
docker compose up --build -d
docker compose logs -f cafe
```

Website: http://localhost:3000/  
Owner dashboard: http://localhost:3000/admin  
Readiness: http://localhost:3000/readyz  
Process health: http://localhost:3000/healthz

Sign in with the password from `.env`. Submit a test booking from the public site, then check it in the owner portal and remove the test record.

## JSON file storage

All enquiries, table pre-bookings, party orders, callback requests, order details, statuses and owner notes are saved to `/data/requests.json` inside the container. The named Docker volume `cafe-data` persists across ordinary restarts, rebuilds and `docker compose down` / `up`. Docker will usually prefix the actual volume name with the Compose project name. Keep the same project name and volume when upgrading.

The application creates the file on first successful startup. An empty file looks like:

```json
{
  "records": {}
}
```

The `records` object maps record IDs to complete record objects. Writes are serialized by a mutex and use a temporary file, fsync and atomic rename. A corrupt existing JSON file will not be overwritten; the API becomes unavailable until the data file is repaired or restored. Data is private, outside the embedded public assets. Owner login sessions and rate-limit counters are intentionally in memory and reset when the server restarts; customer records persist. Use exactly one application instance per volume. Do not edit the data file manually while the application is running.

View or back up the private JSON file on the host (contains customer personal data; keep the backup secure):

```sh
docker compose cp cafe:/data/requests.json ./requests-backup.json
```

Restore by stopping the container, copying a verified backup into its data directory, ensuring the file is readable and writable by UID/GID 10001 and starting the same container again. Keep an independent backup before restoring. A volume-level backup is also suitable. Do not run `docker compose down -v`, remove the volume or delete the data file unless you deliberately intend to erase stored data. Do not commit customer data or backup files into Git.

Existing JSON data from previous releases uses the same `{"records":{...}}` structure. Keep the old volume or copy the verified file while the server is stopped. Existing records from an external storage service are not automatically migrated; export and migrate separately before retiring the service.

## Production deployment (VPS or Docker hosting with persistent disk)

Use a long-running Docker server with a persistent volume. Configure HTTPS at a reverse proxy such as Caddy or Nginx, set DNS for your domain to the server, and forward traffic to the Go service on port 3000. If the proxy is on the host, keep `BIND_ADDRESS=127.0.0.1`. If it runs in Docker, connect it to the application network and use the service address instead; do not expose the backend publicly without HTTPS.

Set `.env` for production:

```dotenv
ADMIN_PASSWORD=replace-with-your-own-unique-long-password
COOKIE_SECURE=true
PUBLIC_ORIGIN=https://indiancafe.uk
BIND_ADDRESS=127.0.0.1
HOST_PORT=3000
TRUSTED_PROXY_CIDRS=
```

Use your actual canonical HTTPS origin. Redirect other hostnames to it. Configure the proxy to preserve the host and handle forwarded IPs safely; only set `TRUSTED_PROXY_CIDRS` to the verified actual proxy IP/range seen by the application. Otherwise all requests arriving through that proxy share its rate limit. Restart with `docker compose up --build -d` after changing `.env`. TLS certificates and reverse proxy setup depend on the hosting environment and are not bundled.

## Keep your Vercel website address (recommended for the reported error)

Vercel cannot persist a local JSON file across function instances. This project now uses Vercel only as a reverse proxy; all website pages, menu assets, API requests and admin sessions are handled by the same Go service on Docker. No Redis, database, Vercel Blob or temporary storage is used. Do not deploy the Go binary as a Vercel Function. The original protective guard remains for accidental direct execution on Vercel.

### 1. Deploy the Docker origin

Use a VPS or persistent Docker host. Choose a DNS hostname for the origin, for example `origin.indiancafe.uk` (example only; create an A/AAAA record pointing to your server). Do not use the Vercel hostname as the origin. Copy `.env.example` to `.env` and configure:

```dotenv
ADMIN_PASSWORD=replace-with-your-own-unique-long-password
COOKIE_SECURE=true
PUBLIC_ORIGIN=https://indiancafeuk.vercel.app,https://origin.indiancafe.uk
CAFE_ORIGIN_HOST=origin.indiancafe.uk
BIND_ADDRESS=127.0.0.1
HOST_PORT=3000
TRUSTED_PROXY_CIDRS=
```

Add `https://indiancafe.uk` to the comma-separated PUBLIC_ORIGIN list if that domain is also attached to the Vercel project. Only exact HTTPS origins are allowed; do not use wildcards. Set the actual admin password privately on Docker, not in Vercel. Keep the existing Compose project name and data volume if upgrading.

For a dedicated host with ports 80 and 443 free and DNS already configured, use the included Caddy HTTPS gateway:

```sh
docker compose -f docker-compose.yml -f compose.https.yaml up --build -d
docker compose -f docker-compose.yml -f compose.https.yaml logs -f cafe caddy
```

Alternatively, if an HTTPS reverse proxy is already installed, run `docker compose up --build -d` and configure that proxy for your origin hostname to forward to `127.0.0.1:3000`. Do not launch another gateway on occupied ports. Keep port 3000 private. Test `https://origin.indiancafe.uk/readyz` first; it must return HTTP 200 with `{"ready":true}`. Test owner login on the origin before proceeding.

### 2. Configure and redeploy Vercel

1. Replace the old repository files with this project, keep the new root `vercel.mjs` and `vercel-static/`, and run the cleanup script above to remove conflicting Vercel configurations. Keep your private `.env` and existing persistent volume. Rotate any old example password. Remove obsolete Go files from earlier implementations only after reviewing them.
2. In Vercel project settings select Framework Preset **Other**, set **Root Directory to `./` (repository root)**, and clear outdated custom install/build/output overrides. The single root `vercel.mjs` selects the static output `vercel-static` and proxies all application paths to Docker. Do not use the Go framework or create `Dockerfile.vercel`.
3. In Settings → Environment Variables add `CAFE_BACKEND_URL` with the actual HTTPS origin, e.g. `https://origin.indiancafe.uk` (no path, trailing path, credentials or port). Set it for Production; configure Preview separately if required. Redeploy after setting it. The build intentionally fails if this variable is missing or invalid or if the origin does not return expected responses at `/readyz`, `/api/cafe?action=session`, and `/admin`. This is a deployment check, not a guarantee against later outages.
4. Check `https://indiancafeuk.vercel.app/readyz`, then open `https://indiancafeuk.vercel.app/admin.html`. Sign in using the password set on Docker. Submit a test booking, verify that it appears in admin, restart Docker, sign in again and verify that the record remains. Delete only the test record. Menu, map and assets are delivered by Docker via the Vercel proxy.

The browser uses same-origin requests, and the Go server keeps secure HttpOnly cookies and no-store API responses. No cross-origin browser access is necessary. Preview deployment URLs are not automatically trusted; explicitly allow a preview origin in Docker only if needed. By default the backend does not trust forwarded client IPs. When using Caddy/Vercel, clients can therefore share the conservative per-peer limit; configure a verified trusted proxy chain (Caddy and actual upstream proxies) if necessary, never trust arbitrary forwarded headers. API requests are not cached. Do not enable Vercel external rewrite caching for the owner or booking APIs. Vercel must be able to reach the origin over publicly trusted HTTPS.

Vercel documentation: https://vercel.com/docs/routing/rewrites and https://vercel.com/docs/project-configuration/vercel-ts. The ZIP does not provision a VPS, DNS or Vercel account. A live Docker origin and the Vercel environment setting are required; the ZIP by itself cannot make Vercel's local filesystem persistent.

## Run without Docker (development)

Go 1.23 or newer is required. Run from the project directory:

```sh
export ADMIN_PASSWORD='replace-with-your-own-unique-long-password'
export COOKIE_SECURE=false
export PUBLIC_ORIGIN=http://localhost:3000
go run .
```

For direct Go execution the default file is `.data/requests.json`. Set `CAFE_DATA_FILE` to an alternative private writable path if desired. Go reads actual environment variables, not `.env` automatically. Docker Compose reads `.env` automatically. All website assets are embedded at build time, so changes require a rebuild.

## Security and verification

The owner portal uses a password, server-side validation, rate limits and HttpOnly SameSite cookies (Secure under HTTPS). API writes require a custom request header and same-origin checks. Prices are computed from the embedded menu, not trusted client values. Bookings remain pending until the owner confirms them. No payment is taken. Backups and hosting access must be secured; JSON files are not encrypted by the application. Configure server disk encryption where needed.

`/readyz` returns `{"ready":true}` if startup configuration succeeded, the data file exists and its directory can accept a temporary write. HTTP 503 indicates a setup or storage problem. `/healthz` only confirms the server is running. If owner login reports a setup error, check `.env`, password length, canonical origin, HTTPS cookie settings, data volume permissions and `docker compose logs cafe`.

Run automated tests with `go test -race ./...`, static checks with `go vet ./...`, and build with `go build .`. Tests cover booking/order submission, duplicate protection, price validation, authorization, updates/deletes, restart persistence, corrupt-file protection, private file access, menu and map routes. Docker execution and production deployment require a Docker-enabled host. The optional Caddy gateway is a separate infrastructure container only if you need HTTPS; the complete application itself runs in a single container.

## Upgrade notes

The Compose file is now named `docker-compose.yml` (a standard default filename). Remove the old `compose.yaml` if replacing files in an existing directory; otherwise Compose may select the old configuration. Keep the original Compose project name (or specify `docker compose -p ORIGINAL_PROJECT_NAME ...`) to reuse the original data volume. If the old volume has incorrect permissions, stop the application, back up the volume and repair ownership to UID/GID 10001 before restarting. Never delete the volume to fix a login issue.

For the Vercel-only proxy, run `node --test vercel.test.mjs scripts/fix-vercel-config.test.mjs` to verify configuration locally. The real Vercel origin must be reachable over HTTPS.

### Public contact and footer
The public contact section places the Google Maps embed on the left and contact details and opening hours on the right (stacked on mobile). The customer-facing footer no longer links to the owner portal. Owners can still access `/admin.html` directly; the existing authentication and JSON storage are unchanged.
