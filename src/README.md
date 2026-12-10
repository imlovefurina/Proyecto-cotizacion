# alc - Team Support Peru

Server-rendered Go web application for **Team Support Peru** (`alc`): a public
website and e‑commerce/warranty portal with an admin back office. It serves an
online store, warranty (garantía) catalog, checkout with the **Izipay** payment
gateway, transactional email, PDF generation, surveys, and a bulk product
loader.

---

## Tech stack

| Concern            | Technology |
| ------------------ | ---------- |
| Language / runtime | **Go 1.26** |
| HTTP framework     | [Echo v4](https://echo.labstack.com) |
| HTML templating    | [templ](https://templ.guide) (`.templ` → generated `_templ.go`) |
| Database           | PostgreSQL via [pgx/v5](https://github.com/jackc/pgx) (`pgxpool`) |
| Sessions           | `gorilla/sessions` cookie store |
| CSS                | Tailwind CSS (standalone CLI) |
| JS bundling        | esbuild (bundles htmx + app JS into `main.js`) |
| Email              | `wneessen/go-mail` (SMTP, TLS) |
| PDF                | `johnfercher/maroto/v2` |
| Payments           | Izipay |
| Captcha            | Google reCAPTCHA v3 |
| Live reload (dev)  | [air](https://github.com/air-verse/air) + a WebSocket reload script |
| DB migrations      | [golang-migrate](https://github.com/golang-migrate/migrate) |

## Repository layout

```
cmd/server/        Entry point (main.go), build-tag'd dev/prod variants
cmd/seeder/        CLI to create/reset an admin user
handler/           HTTP handlers (public + admin sub-packages)
service/           Business logic / data access (one service per domain)
model/             Domain types
middleware/        Auth, cart, role middleware
view/              templ templates (+ generated *_templ.go), JS source, layouts
assets/            Embedded static assets (embed.go → assets/static/**)
config/            Static config (paths, currency, pagination, ASUS codes)
db/init.sql        Baseline database schema (source of truth for a fresh DB)
db/migrations/     Incremental go-migrate migrations (new changes only)
scripts/           Helper scripts (tailwind, live-reload, docker entrypoint)
Makefile           Build / asset / migration targets
default.nix        Nix package (used by ../prod.nix to build the production image)
```

---

## Prerequisites

The following binaries must be on `PATH` (already installed in this environment):

- Go 1.26+
- `templ` - keep it in sync with the `github.com/a-h/templ` version in `go.mod`
  (currently **v0.3.1001**). A mismatch makes the generated `_templ.go` files
  fail to compile.
- `tailwindcss` and `esbuild` (asset pipeline)
- `air` (dev live reload)
- `migrate` (golang-migrate CLI)
- `node` / `npm` (dev tooling for the live-reload WebSocket)
- A reachable PostgreSQL instance (hostname `db`, port `5432`, user `postgres`)

---

## Environment variables

All variables below are read at startup. The app **fails fast** if
`COMPANY_EMAIL`, `BOOK_EMAIL`, or `SESSION_KEY` are missing.

| Variable            | Required | Description |
| ------------------- | :------: | ----------- |
| `APP_ENV`           | yes | `production` or `development`. In `development`, Echo debug is on and payments run in Izipay **TEST** mode. |
| `WEBSERVER_HOSTNAME`| yes | Public base host/URL of the site. Used to build absolute links in emails and Izipay return URLs. |
| `DB_NAME`           | yes | PostgreSQL database name. Connection string is `postgres://postgres:$DB_PASSWORD@db:5432/$DB_NAME?sslmode=disable`. |
| `DB_PASSWORD`       | yes | Password for the `postgres` user. |
| `SESSION_KEY`       | yes | Secret key for the `gorilla/sessions` cookie store. |
| `PORT`              | no  | HTTP listen port. Defaults to `8080`. |
| `REL`              | no  | Release/version tag appended as `?v=$REL` to the `main.js` and `tailwind.css` URLs for cache-busting. |
| `SMTP_HOSTNAME`     | yes | Outbound SMTP host (TLS mandatory, PLAIN auth). |
| `SMTP_USER`         | yes | SMTP username; also used as the **From** address. |
| `SMTP_PASS`         | yes | SMTP password. |
| `IZIPAY_STOREID`    | yes | Izipay store identifier. |
| `IZIPAY_APIKEY`     | yes | Izipay API key. |
| `COMPANY_EMAIL`     | yes | Destination for company notification emails. |
| `BOOK_EMAIL`        | yes | Destination for "book" (appointment/contact) form submissions. |
| `CAPTCHA_SITE_KEY`  | yes | Google reCAPTCHA v3 site key. |
| `CAPTCHA_SECRET_KEY`| yes | Google reCAPTCHA v3 secret key (server-side verification). |
| `ASUS_SKIP_SERIAL_CHECK` | no | `true`/`1` temporarily lets the ASUS warranty form accept any **syntactically valid** serial not yet on the authorized list (see the ASUS module section). Absent/anything else = strict list check. |

> The database connection assumes user `postgres` on host `db`. Only the
> password and database name are configurable via env vars.

---

## Database

The schema lives in **`db/init.sql`** and is the source of truth for a fresh
database. It enables the `uuid-ossp`, `pg_trgm`, `hstore`, and `pgcrypto`
extensions, defines helper functions/triggers, and creates all tables. The
production database already has this schema applied.

**Do not edit `init.sql` for ongoing changes.** It represents the baseline.
All new schema changes go through go-migrate (below).

### Provisioning a fresh database

```sh
# 1. Apply the baseline schema
psql "postgres://postgres:$DB_PASSWORD@db:5432/$DB_NAME" -f db/init.sql

# 2. Apply any incremental migrations on top
make migrate-up
```

An existing/production database already has the baseline, so only step 2 is
needed there.

---

## Migrations (go-migrate)

Incremental schema changes are versioned SQL migrations under
**`db/migrations/`**, applied on top of the `init.sql` baseline. Because the
baseline is not itself a migration, migrations must contain **only new changes**
- never re-create objects that already exist in `init.sql`.

The Makefile wires the `migrate` CLI to the same connection string the app uses
(`DATABASE_URL` is derived from `DB_PASSWORD` / `DB_NAME`, host `db`).

| Command | Description |
| ------- | ----------- |
| `make migrate-create name=<slug>` | Create a new sequential `*.up.sql` / `*.down.sql` pair. |
| `make migrate-up` | Apply all pending migrations. `make migrate-up n=1` applies one. |
| `make migrate-down` | Roll back one migration. `n=2` rolls back two; `all=1` rolls back everything. |
| `make migrate-version` | Print the current version and dirty state. |
| `make migrate-force v=<version>` | Force the version (recover from a dirty state). |

Example - add a column:

```sh
make migrate-create name=add_phone_to_users
# edit db/migrations/000001_add_phone_to_users.up.sql   (ALTER TABLE users ADD COLUMN ...)
# edit db/migrations/000001_add_phone_to_users.down.sql (ALTER TABLE users DROP COLUMN ...)
make migrate-up
```

go-migrate tracks state in a `schema_migrations` table it manages
automatically.

---

## Building & running

The `Makefile` drives the full pipeline: generate templ Go code, bundle JS with
esbuild, build CSS with Tailwind, then compile the Go binary. Output goes to
`./build/server`, and assets are written to `assets/static/**` (embedded into
the binary for production builds).

```sh
# Production build (minified assets, embedded static files)
make ./build/server

# Run
./build/server            # listens on $PORT (default 8080)
```

Behavior is controlled by `APP_ENV` (passed to `make` or set in the
environment):

- `APP_ENV=production` (default) - minified assets, static files embedded via
  `go:embed`.
- `APP_ENV=development` - builds with `-tags=dev`; static files are served from
  `assets/static` on disk and the live-reload hook is enabled.

Other targets:

```sh
make clean     # remove generated _templ.go, built assets, build/ and tmp/
```

## Seeding an admin user

The app only creates `NORMAL` accounts via signup and `RECORDER` accounts via
the admin panel; there is no self-serve way to create the first `ADMIN`. Use the
seeder (`cmd/seeder`) for that. It hashes the password with bcrypt (same cost as
the app) and upserts by email - running it again for an existing email promotes
that user to `ADMIN` and resets its name/password, so it doubles as a
password-reset tool.

```sh
# via flags
go run ./cmd/seeder -name "Jane Doe" -email admin@example.com -password 'S3cret!!'

# or via environment (handy to keep the password out of shell history)
ADMIN_EMAIL=admin@example.com ADMIN_PASSWORD='S3cret!!' go run ./cmd/seeder
```

It reads `DB_PASSWORD` / `DB_NAME` (host `db`) for the connection, just like the
server. Password must be at least 8 characters. Build a binary with
`make ./build/seeder` if you prefer.

## Development (live reload)

```sh
make live APP_ENV=development
```

This starts Tailwind in watch mode, the Node WebSocket live-reload server, and
`air` (which rebuilds via `make tmp/server` on change). Watched extensions:
`.go`, `.templ`, `.js`, `.html`, `.css` (config in `.air.toml`). The browser
reloads automatically on rebuild.

## Container images (Nix)

Images are built with Nix from the repository root, not with a Dockerfile:
`dev.nix` (development, used by `dev_run.sh` with Podman) and `prod.nix`
(production, run by `prod_run.sh` / `proxy_run.sh` with Docker). See
[`../docs/ARQUITECTURA.md`](../docs/ARQUITECTURA.md) for the full setup and
deployment steps.

---

## ASUS extended warranty module ("ASUS TE DA +MÁS")

- **Public form at `/asus`** - two-step wizard (personal data → serial number +
  purchase receipt), protected with the existing reCAPTCHA v3 module. The
  serial number is validated inline against the `asus_serials` table; one
  registration per serial. Receipts (`.jpg/.jpeg/.png/.pdf`, ≤ 5 MB) are stored
  in the **private** `./uploads/garantias/` directory - not publicly served, so
  it must be a persistent writable volume in deployments.
- **Admin panel at `/admin/garantias`** - for the campaign-specific `GARANTIAS`
  role ("Gestor de Garantías") and `ADMIN`: registrations table with search,
  status filter and pagination; per-registration detail with secure receipt
  view/download; inline status updates; CSV export; authorized-serials
  management (manual and CSV upload); and gestor user management (`ADMIN`
  only, at `/admin/garantias/gestores`). A `GARANTIAS` user sees only this
  module in the `/admin` index and is blocked from every other admin section.
- **Database** - migrations `000001` (tables `asus_serials`,
  `asus_registrations`, enum `asus_registration_status`) and `000002` (adds
  `GARANTIAS` to `user_role`). Apply with `make migrate-up`.
- **Provisional serials (temporary):** while ASUS's authorized-serial list is
  not yet available, set `ASUS_SKIP_SERIAL_CHECK=true` to let the public form
  accept any **syntactically valid** serial (exactly 15 characters, starting
  with a letter; uppercased and space-stripped on input) that is not on the
  list. Duplicates are still rejected - one registration per serial. Such
  serials are stored in `asus_serials` flagged `auto_added` and shown with a
  **provisional** tag in the admin "Series autorizadas" table, so they can be
  reconciled once the real list arrives. Leave the variable unset for the
  strict list check.
- **No other new environment variables**, and - per a strict campaign
  requirement - the system **never emails ASUS automatically**; that action is
  manual and belongs to the Gestor de Garantías.

## Routes (overview)

- **Public:** `/`, `/ticket`, `/landing`, `/book`, `/asus` (ASUS warranty
  form), `/store/**`, `/garantia/**`, `/cart`, `/checkout/**`, auth (`/login`,
  `/signup`, `/logout`).
- **Notifications:** `/notification/izipay/pay` (Izipay payment webhook).
- **Admin** (`/admin`, requires auth + admin role): store/catalog management
  (`/admin/tienda`), users (`/admin/usuarios`), devices
  (`/admin/dispositivos`), currency (`/admin/currency`), and page/survey/landing
  content (`/admin/page`).
- **ASUS warranty panel** (`/admin/garantias`, roles `ADMIN`/`GARANTIAS`):
  registrations, receipts, CSV export, authorized serials, gestor users.

See `cmd/server/main.go` for the full routing table.
