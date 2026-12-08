# Indian Cafe — Vercel + private Blob storage (Docker optional)

Complete café website and owner portal, with menu items, photographs, bookings, enquiries and contact map. The production Vercel deployment uses Node functions and a private Vercel Blob store. The original Go/Docker application remains available for local or self-hosted use.

## Vercel deployment

The root `vercel.json` serves the website from `public/`. Vercel functions in `api/` implement booking submission, owner login, listing, updates and deletion. Customer records are stored in a private Vercel Blob object with consistent reads and ETag-protected writes. No Docker origin or `CAFE_BACKEND_URL` is used.

Keep exactly one root configuration: `vercel.json`. Never commit passwords, Blob tokens or customer data.

## Start with Docker Compose

Requires Docker Engine with the Compose plugin (or Docker Desktop).

1. Extract this ZIP and open the extracted project root. On Linux/macOS, `sh start.sh` creates a private `.env` with a random owner password if none exists, starts Docker and waits for health. Read the password privately from `.env`. Alternatively, use the manual steps below.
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

## Production deployment on Vercel

1. In the project dashboard open **Storage**, choose **Create Database → Blob**, and create a **Private** Blob store connected to this project. Vercel adds `BLOB_READ_WRITE_TOKEN` automatically.
2. In **Settings → Environment Variables**, keep `ADMIN_PASSWORD` as a secret Production variable. It must contain 16–500 characters. `PUBLIC_ORIGIN` is optional; when set, use the exact site origin such as `https://indiancafeuk.vercel.app`.
3. Delete the obsolete `CAFE_BACKEND_URL`, `HOST_PORT`, `BIND_ADDRESS` and `COOKIE_SECURE` variables from Vercel; the Node functions do not use them.
4. Use Framework Preset **Other**, Root Directory `./`, Node.js 22, build command `node scripts/build-vercel.mjs`, and output directory `public`.
5. Push the repository and redeploy. Verify `/readyz` returns `{"ready":true}`, then submit a test booking and confirm it appears in `/admin`.

The owner session cookie is signed, HttpOnly, Secure and SameSite=Strict. API writes require the site-specific request header and same-origin validation. Blob reads bypass stale cache and writes use ETag preconditions to prevent concurrent updates from overwriting one another.

Vercel documentation: https://vercel.com/docs/vercel-blob/private-storage and https://vercel.com/docs/functions/runtimes/node-js.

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

The owner portal uses a password, server-side validation, rate limits and a signed HttpOnly SameSite cookie. API writes require a custom request header and same-origin checks. Prices are computed from the embedded menu, not trusted client values. Bookings remain pending until the owner confirms them. No payment is taken. Restrict Vercel project and Blob-store access to authorised staff.

`/readyz` returns `{"ready":true}` when the Production password and private Blob store are available. HTTP 503 indicates a missing environment variable, disconnected store or storage outage.

Run `npm test` and `npm run build` for the Vercel deployment. The tests cover configuration, signed sessions, submission idempotency, listing, updates, deletion and cross-site rejection. The separate Go/Docker application retains its own Go tests.

## Upgrade notes

The Compose file is now named `docker-compose.yml` (a standard default filename). Remove the old `compose.yaml` if replacing files in an existing directory; otherwise Compose may select the old configuration. Keep the original Compose project name (or specify `docker compose -p ORIGINAL_PROJECT_NAME ...`) to reuse the original data volume. If the old volume has incorrect permissions, stop the application, back up the volume and repair ownership to UID/GID 10001 before restarting. Never delete the volume to fix a login issue.

When upgrading from the old relay, remove `CAFE_BACKEND_URL` and connect a private Blob store before redeploying.

### Public contact and footer
The public contact section places the Google Maps embed on the left and contact details and opening hours on the right (stacked on mobile). The customer-facing footer does not link to the owner portal. Owners can access `/admin` directly.
