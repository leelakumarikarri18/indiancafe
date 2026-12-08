# Indian Cafe — Vercel deployment

This repository contains the public cafe website, online enquiries, menu ordering and the private owner portal. Production runs entirely on the existing `indiancafeuk.vercel.app` project:

- Static pages and assets are served from `public/`.
- Node functions in `api/` handle bookings and owner actions on the same origin.
- Customer records are kept in a private Vercel Blob store.
- No second domain, Go server, `CAFE_BACKEND_URL`, Redis service or browser storage is used in production.

The Go/Docker application remains available only for local or self-hosted use.

## Deploy to the existing Vercel project

1. In the existing Vercel project, open Storage and create or connect a **private Blob store**. Vercel supplies its storage credentials to the project automatically.
2. In Settings → Environment Variables, add `ADMIN_PASSWORD` for Production. Use a unique value containing 16–500 characters.
3. Optionally set `PUBLIC_ORIGIN=https://indiancafeuk.vercel.app`. Do not add any other domain.
4. Remove obsolete variables such as `CAFE_BACKEND_URL`, `CAFE_ORIGIN_HOST`, `HOST_PORT`, `BIND_ADDRESS`, `COOKIE_SECURE`, Redis URLs and Redis tokens from Vercel.
5. Use Framework Preset **Other**, Root Directory `./`, Node.js 22.x, Build Command `npm run build`, and Output Directory `public`.
6. Deploy the repository to Production.

Verify these URLs after deployment:

- `https://indiancafeuk.vercel.app/readyz` returns `{"ready":true}`.
- `https://indiancafeuk.vercel.app/admin` accepts the Production `ADMIN_PASSWORD`.
- A test booking submitted on the public site appears in the owner portal and can be updated and deleted.

The owner session cookie is signed, HttpOnly, Secure and SameSite=Strict. API writes require a site-specific request header and same-origin validation. Blob writes use optimistic concurrency so simultaneous owner/customer actions do not silently overwrite one another.

## Local verification

Use Node.js 22.x and Go 1.23 or newer:

```sh
npm install
npm test
npm run build
go test ./...
```

The Node tests use an in-memory private store and do not contact Production. They cover configuration, signed sessions, idempotent submissions, owner listing, updates, deletion and cross-site rejection.

## Optional Docker deployment

Docker is not used by the Vercel deployment. For a separate local/self-hosted instance, copy `.env.example` to `.env`, choose a unique `ADMIN_PASSWORD`, set `COOKIE_SECURE` and `PUBLIC_ORIGIN` for that environment, then run:

```sh
docker compose up -d --build
```

The Docker app stores records in its named `cafe-data` volume. Back up the volume before upgrades and never commit `.env` or customer records.

## Owner portal and customer forms update

The owner portal now has a responsive sidebar, dedicated request-type views, clickable status totals, customer/reference/menu-item search, received/requested date filters, sorting, and 15-row table pages. Refresh loads all existing API pages before replacing the current list; if loading fails, counts are marked incomplete. Use View to inspect customer details, update status, write private notes, or delete a request. The website now uses Order and a two-column checkout, with confirmation still handled by the café. No payment or delivery service was added.

For an existing working Vercel deployment, keep the same repository, Vercel project, environment variables and private Blob store. Copy the updated files over your existing repository (preserve its .git and local environment files), commit and push. No storage migration is required.

## Customer website refresh

The public site now uses a clearer homepage, straightforward UK English, a compact offer strip, menu categories and search, a collection checkout, a mobile order bar, separate booking and group-order actions, and a collapsible gallery. Existing photographs, menu prices, owner portal, API routes and storage are retained. The canonical URL and privacy notice match the existing Vercel deployment. Fonts use Georgia and the operating system UI font stack; no external font downloads are required.

Local verification: the Vercel build, six Node API tests, and Go tests passed. Chromium frontend interaction checks at 1440, 390 and 320 pixels passed using simulated API responses, with map loading excluded. Live production submission and Google Maps availability must be checked after deploying.

This ZIP intentionally excludes `.git`, `.env`, `.env.local`, `node_modules` and obsolete proxy configuration files. Preserve your existing Git repository, Vercel environment variables and private Blob store. No data migration is required.
