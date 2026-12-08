# Indian Cafe — one repository, server JSON only

The public site and owner dashboard retain the original design and assets. The single Go application owns all booking and admin logic. Vercel hosts the static site and relays `/api/cafe` and `/readyz` to that application over HTTPS. No Blob, Redis, database, or browser storage is used for customer records. Vercel Functions do not have persistent writable filesystems; do not save bookings in `/tmp` or in the Git repository.

## Existing Vercel project: upgrade without recreating it

Follow `START-HERE.txt` for the server and Vercel settings. In brief:

1. Back up the current data and preserve the existing Docker volume. Extract this release outside your existing Git checkout. From the extracted folder run `node scripts/upgrade-repository.mjs /path/to/existing/indian-cafe` (Windows: `UPDATE-EXISTING-REPO.cmd "C:\path\to\indian-cafe"`). This copies release files, removes obsolete configs and stages only the release changes. Review `git diff --cached`, then commit and push from the existing checkout. It does not overwrite `.env` or customer records. If the old `.env` is tracked, untrack it before pushing (`git rm --cached .env`) and rotate any exposed secrets.
2. Run the Go application on an always-on VPS or Docker server with a persistent volume and a publicly reachable HTTPS origin. The optional Caddy configuration provides HTTPS if you have a DNS hostname pointing to the VPS and ports 80/443 available. If your server already uses an HTTPS reverse proxy, configure that proxy to reach the Go container instead. Do not expose the JSON directory. Use a separate origin hostname, not the Vercel site's hostname.
3. Add the Production environment variable `CAFE_BACKEND_URL=https://YOUR-REAL-ORIGIN-HOST` in the existing Vercel project. Use the actual server URL, not the placeholder, and no path or query. Vercel does not require the admin password or any storage tokens. Remove obsolete storage credentials from Vercel after backing up any existing records.
4. Vercel Settings → Build and Deployment: Framework Preset Other, Root Directory repository root (`./`), Node.js 22.x, Build Command `npm run build`, Output Directory `public`. Keep only the root `vercel.json`. Redeploy the latest commit.
5. Verify `https://YOUR-ORIGIN/readyz` and `https://YOUR-VERCEL-SITE/readyz` both return HTTP 200 and `{"ready":true}`. Sign in at `/admin` with the password from the server's `.env`. Submit a test booking, confirm it appears in the portal, update it and delete it.

## Local development / direct Docker use

Docker Engine with Compose is required. On Linux/macOS run `sh start.sh` to generate a new private `.env` if missing, start the container and wait for readiness. On Windows copy `.env.example` to `.env` and set `ADMIN_PASSWORD` to a unique password of at least 16 characters, then run:

```sh
docker compose up -d --build --wait
```

Local website: http://localhost:3000/; admin: http://localhost:3000/admin; health: http://localhost:3000/readyz. Local settings use `COOKIE_SECURE=false` for HTTP. The admin password is configured only on the Go server, never in public JavaScript.

Alternatively, with Go 1.23 or later, set environment variables `ADMIN_PASSWORD`, `COOKIE_SECURE=false`, `PUBLIC_ORIGIN=http://localhost:3000`, and run `go run .`. The file defaults to `.data/requests.json`. Go does not automatically read `.env`; Docker Compose does.

## Storage and upgrades

The only customer storage is `/data/requests.json` inside the Docker container, in the named volume `cafe-data`. The Go application creates the file automatically. Format: `{"records":{}}` with IDs as object keys. The file is private, separate from public assets, written under a mutex with fsync and atomic rename. Keep exactly one Go instance per file. Restarting the server preserves customer records but clears login sessions and rate counters. Keep the same Compose project name so upgrades reuse the old volume; never run `docker compose down -v` unless intentionally deleting data.

Back up privately: `docker compose cp cafe:/data/requests.json ./requests-backup.json`. To restore, stop the application, back up the old file, put a validated replacement into the volume and ensure UID/GID 10001 has read/write access, then restart. A corrupt existing file is not overwritten. No live customer data or passwords are included in this ZIP. Existing records stored in Blob or another service are NOT migrated automatically; export and validate them in the JSON schema before disconnecting any old storage. Existing compatible Go JSON files need no conversion.

## Troubleshooting

- `/readyz` on the origin fails: run `docker compose logs --tail=100 cafe`; verify the server password, exact HTTPS origins, and writable data volume. An invalid file is deliberately preserved. Do not delete it to fix login.
- Origin readiness passes but Vercel readiness fails: check `CAFE_BACKEND_URL`, DNS, TLS, firewall, Vercel production deployment settings and redeploy. It must be a public HTTPS origin reachable from Vercel, never `localhost` or the same Vercel URL.
- Login returns 401: use the actual Go server password. If you changed it, restart the container. Never commit `.env`.
- Login/submit returns 403: set `PUBLIC_ORIGIN` on the Go server to the exact public Vercel URL, actual custom domain (if used), and origin hostname (comma-separated; HTTPS when `COOKIE_SECURE=true`). Restart the server. Preview URLs must be explicitly allowed if used.
- If deploying with a shared reverse proxy, the origin may see multiple Vercel users as one IP. Default rate limits remain conservative. Do not trust arbitrary forwarded IP headers; only configure `TRUSTED_PROXY_CIDRS` for networks exclusively controlled by your trusted proxy.
- Keep existing `.env` private. The previous release supplied conflicting settings, so check for duplicated `COOKIE_SECURE` or `PUBLIC_ORIGIN` entries and retain only the correct production values. Rotate passwords if they were shared or committed.

## Verification

`go test ./...`, `npm test` (requires Node 22 and Go), `npm run build`. Node tests execute the Vercel relay against a real Go server, including login, unauthorized requests, bookings, duplicate submission, update, persistence across restart, deletion, logout and page/asset checks. Local HTTP is allowed in tests only. Docker image build and live Vercel/HTTPS deployment require your actual server and account; they are not implied by local test success.
