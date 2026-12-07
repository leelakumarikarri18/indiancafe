# Indian Cafe — Go + Docker + JSON file storage

Complete café website and owner portal, with all existing menu items, photographs, opening animation, bookings, enquiries and contact map. Go serves embedded HTML, CSS, JavaScript, images and menu data. No external database or JavaScript build tools are required.

## Start with Docker Compose

Requires Docker Engine with the Compose plugin (or Docker Desktop).

1. Extract this ZIP and open the `indian-cafe` directory.
2. Run `cp .env.example .env` (PowerShell: `Copy-Item .env.example .env`).
3. Edit `.env` and set `ADMIN_PASSWORD` to your own unique password of at least 16 characters. The example intentionally contains no password.
4. For local testing leave `COOKIE_SECURE=false`, `PUBLIC_ORIGIN=http://localhost:3000`, `BIND_ADDRESS=127.0.0.1` and `HOST_PORT=3000` unchanged.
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

### Vercel compatibility

This release intentionally removes the previous native Vercel container deployment configuration. Vercel Functions have stateless, temporary filesystems and cannot provide the persistent Docker volume this application requires. A direct Vercel deployment is not supported for live JSON-only bookings. The server deliberately rejects owner login and submissions when `VERCEL=1` rather than risk losing customer records. The website and login screen may still render in this state.

Move the entire site to a persistent Docker host and point your custom domain there. If you need to retain a Vercel frontend/domain, a separate deployment that proxies to a persistent backend would need configuration and testing; this ZIP is designed for the single Docker host approach. See https://vercel.com/kb/guide/does-vercel-support-docker-deployments and https://vercel.com/i/can-you-run-docker-compose-on-vercel.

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

Run automated tests with `go test -race ./...`, static checks with `go vet ./...`, and build with `go build .`. Tests cover booking/order submission, duplicate protection, price validation, authorization, updates/deletes, restart persistence, corrupt-file protection, private file access, menu and map routes. Docker execution and production deployment require a Docker-enabled host.
