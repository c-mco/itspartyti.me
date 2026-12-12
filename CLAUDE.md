# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Run the server (default port 8080)
go run ./cmd/server

# Run all tests
go test ./...

# Run a single test
go test ./internal/db/... -run TestCalculateStreaks

# Coverage report
go test ./internal/... -cover

# Build for production
go build -o bin/server ./cmd/server
```

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | Port to listen on |
| `DB_PATH` | `./data/itspartyti.me.db` | SQLite database path |
| `ORIGIN` | `http://localhost:$PORT` | Allowed CORS origin |
| `ENV` | `development` | Set to `production` for HSTS + strict cookies |
| `BIND_ADDR` | `127.0.0.1` | Must be loopback (see Auth) |
| `AUTH_PROXY_HEADER` | `Remote-Email` | Proxy-asserted user (see Auth) |
| `AUTH_LOGOUT_URL` | (none) | Logout button target (Authelia) |
| `DEV_USER_EMAIL` | (none) | Dev only: act as this user without a proxy (`make run`) |

## Architecture

**Single binary, no build step.** The Go server embeds the entire frontend (`cmd/server/frontend/`) at compile time via `//go:embed`. There is no JS bundler or transpiler.

### Request flow

```
HTTP request
  → h.CORS → h.SecurityHeaders
  → mux (stdlib net/http)
  → handlers.Handler method
  → db.DB method
  → SQLite (modernc.org/sqlite, pure Go, no CGo)
```

### Package layout

- `cmd/server/main.go` — entry point, route registration, loopback check, dev user
- `internal/models/` — plain data structs (User, Log, Session, Stats, WeeklyTotal)
- `internal/db/db.go` — all DB logic: schema migration, CRUD, streak and stats calculation
- `internal/handlers/handlers.go` — all HTTP handlers, CORS/security middleware, header sign-in
- `cmd/server/frontend/` — index.html, style.css, app.js (served as embedded static files)

### Database schema

Tables: `users`, `logs` (and the unused `sessions`). The `username` column in `users` stores the email (legacy naming — do not rename). `display_name` was added via a safe additive migration and may be empty. Migrations run at startup; new columns should follow the `d.conn.Exec(ALTER TABLE ... ADD COLUMN ...)` pattern (errors silently ignored if column already exists).

### Auth

There are no logins in the app. nginx sends every request through Authelia (two-factor) and sets `Remote-Email` to the signed-in person's email; `requireAuth` maps it (case-insensitively) to the `users` row whose `username` is that email, and handlers abort with 401 if there's none. That's only safe because the server listens on loopback (`main` refuses anything else) and nginx always overwrites the header. The email can't be changed in the app (it's the link to the Authelia account); only the display name can. Adding a person = an Authelia user + a `users` row with their email. The `sessions` table and `password_hash` column are unused but kept so an older binary still runs on the DB. Tests: `internal/handlers/auth_test.go`; test helpers pass the email via `doRequest(..., as)`.

### Streak logic

`calculateStreaks` in `db.go` walks calendar days (not just logged days). **Unlogged days are treated as sober** — the user doesn't need to log a zero to keep their streak alive. This is intentional and consistent across streak calculation and `pct_sober_days`. Do not change this behaviour without explicit instruction.

### Deploy

Production (stewart, launchd `me.itspartyti.server` on `127.0.0.1:8090`) deploys itself: launchd `me.itspartyti.deploy` runs `scripts/deploy.sh` every minute and deploys `main` when it moves (backup, vet + test, build with `main.version` = short commit, restart, `/health` must report that version from a new PID, else roll back and alert). Merging to `main` is deploying. CI (`.github/workflows/test.yml`) only tests; never add a workflow that reaches the Mac (the repo is public). Details in README "Deploying".

## Design conventions

- Deep indigo dark theme, sharp corners (`--r: 2px`), vibrant cell fills
- Color-only data encoding on the year grid — drink counts are not displayed as numbers
- The scrub gesture on the year grid is intentionally undiscoverable (no tooltip/hint)
- Week starts on Monday throughout (both backend stats and frontend display)
