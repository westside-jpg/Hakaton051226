# Agent guide

## Project state

This repository is a hackathon starter, not a finished product. The current React UI and Go API are placeholders. Keep changes small and easy to replace when the real product requirements arrive. Do not treat the sample `items` routes, data model, or response shapes as a stable product contract.

## Architecture and entry points

- `frontend/` — React 19, TypeScript, Vite, Tailwind CSS. Main UI is in `frontend/src`; API calls use relative `/api/...` paths.
- `backend/` — Go/Gin API. Entry point `backend/main.go`; configuration in `backend/config`; routes in `backend/routers`; PostgreSQL/Redis setup in `backend/database`; sample seed code in `backend/seed`.
- `nginx/default.conf` — public gateway. It sends `/api/` to the backend and other requests to the frontend service.
- `frontend/nginx.conf` — serves built SPA files with fallback to `index.html`.
- `docker-compose.yml` — app services plus PostgreSQL and Redis. Internal service addresses use Compose DNS (`postgres:5432`, `redis:6379`). Host ports default to gateway `8081`, PostgreSQL `5433`, Redis `6379`.
- `migrations/` — SQL migration area, currently intentionally empty because the real schema is not defined yet. See `migrations/README.md`.

## Running locally

The checked-in `.env.example` is a development template, not a secret. Copy it to `.env` before starting the Go backend; `backend/config/config.go` loads the root `.env` when the working directory is `backend/`.

```sh
cp .env.example .env
docker compose up -d postgres redis
cd backend && go run .
```

In another terminal:

```sh
cd frontend
npm ci
npm run dev
```

Open `http://localhost:5173`. Vite proxies `/api` to `http://localhost:8080`. Use Node.js 22+ and the Go version specified in `backend/go.mod`. For a fully containerized run use `docker compose up --build`; open `http://localhost:8081`.

If PostgreSQL is installed natively rather than run through Compose, set `DATABASE_URL` in `.env` to the native host port (usually `5432`). Compose publishes PostgreSQL on host port `5433`, while backend containers connect to `postgres:5432`.

## Database and migrations

- The current backend creates its sample table during startup and runs sample seed data. `RESET_DB=true` drops that table. Keep `RESET_DB=false` unless a developer explicitly wants to reset disposable sample data.
- Do not add a migration for the temporary `items` table unless explicitly requested. Do not use the test schema as the real application's migration baseline.
- Migration files use `golang-migrate` paired SQL files: `<version>_<name>.up.sql` and `<version>_<name>.down.sql`. Do not edit a migration after it has been shared or applied; add a new version instead.
- The Compose `migrate` service is under the `tools` profile and runs once on demand: `docker compose --profile tools run --rm migrate`. It requires at least one migration file; the directory is empty today, so this command is not useful until the real backend schema is defined.
- When the real backend replaces the stub, move schema DDL out of application startup and into the initial migration. Apply migrations before starting the new backend. Never enable `RESET_DB=true` in an environment using migration history.

## Change guidelines

- Preserve the separation between the frontend, Go API, and nginx gateway. Browser requests should stay on relative `/api/...` URLs so Vite and nginx can route them in their respective environments.
- Keep backend-only names (`postgres`, `redis`) inside Compose. Local processes use `localhost` and the published host ports.
- Both application images use multi-stage Dockerfiles. Keep build dependencies in builder stages and runtime contents minimal.
- Add environment variable names and safe local defaults to `.env.example`; never put real credentials in tracked files. `.env.example` must remain trackable.
- Keep generated files and dependencies out of commits. `node_modules/`, build output, `.env`, and TypeScript build state are ignored. `frontend/node_modules` was previously tracked and is being removed from the index; do not restore or re-add it.
- The README is the user-facing setup guide. Update it when service ports, setup commands, or migration workflow change.
- Do not run destructive database commands or set `RESET_DB=true` unless explicitly required. Do not add or run tests unless the user asks for testing; report build or runtime checks separately.
