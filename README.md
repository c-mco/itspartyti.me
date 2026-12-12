# itspartyti.me

A personal drink tracking web app. Log your daily alcohol consumption, visualise it as a heatmap calendar, and view personal stats — streaks, averages, weekly trends.

Multi-user, self-hosted, no analytics, no tracking.

## Features

- Monthly heatmap calendar (green → yellow → orange → red)
- Current and longest sober streaks
- Weekly trend bar chart (last 12 weeks)
- Per-user data isolation
- Responsive, mobile-first UI
- No external fonts or trackers (Chart.js via CDN only)

## Running locally

```bash
git clone https://github.com/c-mco/itspartyti.me
cd itspartyti.me

go run ./cmd/server
```

The server starts on `http://localhost:8080` by default.

## Building for production

```bash
go build -o bin/server ./cmd/server
./bin/server
```

Set environment variables for production:

```bash
PORT=443 ENV=production DB_PATH=/var/data/itspartyti.me.db ./bin/server
```

## Deploying

Production runs on stewart (Cam's Mac Mini) as the launchd service `me.itspartyti.server`
(`127.0.0.1:8090`, behind nginx + Authelia). It deploys itself: the launchd job
`me.itspartyti.deploy` runs `scripts/deploy.sh` every minute, and when `main` on GitHub has a new
commit it fast-forwards `~/itspartyti.me`, backs up the DB and the running binary to
`data/deploy/backups/` (newest 5 kept), runs `go vet` and `go test`, builds, restarts the service and
waits for `/health` to report the new version from a new process. If that fails it puts the previous
binary back and pushes an alert to Cam's phone (`~/stewart/scripts/alert.sh`). A failed commit isn't
retried until `main` moves again. Nothing reaches into the Mac: it only reads this public repo over
https, so no port, SSH key or runner is needed. GitHub Actions (`.github/workflows/test.yml`) only
runs the tests.

`/health` reports the deployed commit as `version`, so `curl -s 127.0.0.1:8090/health` on stewart
shows which commit is live.

On stewart:

```bash
make deploy-status            # what's deployed, what main is, what's running
make deploy                   # deploy main now (scripts/deploy.sh --force)
scripts/deploy.sh --rollback  # back to the previous binary until main moves again
tail -f logs/deploy.log       # the job's log
launchctl bootout gui/$(id -u)/me.itspartyti.deploy   # pause auto-deploy
```

One-time setup (after this lands on `main`; the checkout must be a clean `main`):

```bash
cd ~/itspartyti.me
git pull --ff-only origin main
scripts/deploy.sh --force
cp deploy/me.itspartyti.deploy.plist ~/Library/LaunchAgents/
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/me.itspartyti.deploy.plist
make logs-setup               # optional: rotate logs/deploy.log too (sudo)
```

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | Port to listen on |
| `DB_PATH` | `./data/itspartyti.me.db` | Path to SQLite database file |
| `ORIGIN` | `http://localhost:$PORT` | Allowed CORS origin (set to your domain in production) |
| `ENV` | `development` | Set to `production` to enable HSTS and strict cookie settings |
| `BIND_ADDR` | `127.0.0.1` | Listen address; must be loopback (the app trusts the sign-in header) |
| `AUTH_PROXY_HEADER` | `Remote-Email` | Header the reverse proxy (nginx + Authelia) sets to the signed-in person's email |
| `AUTH_LOGOUT_URL` | (none) | Where the logout button goes (Authelia's logout) |
| `DEV_USER_EMAIL` | (none) | Local dev only: act as this user without a proxy. Refused when `ENV=production`. `make run` sets it |

## Running tests

```bash
go test ./...
```

Coverage report:

```bash
go test ./internal/... -cover
```

## Stack

- **Backend**: Go standard library + `modernc.org/sqlite` (pure Go, no CGo)
- **Database**: SQLite with WAL mode
- **Frontend**: Vanilla HTML/CSS/JS, no build step
- **Charts**: Chart.js via CDN

## Security

- No logins in the app: Authelia (two-factor) signs people in at nginx, which passes their email
  in `Remote-Email`; the app maps it to an account and listens on 127.0.0.1 only, so nothing else
  can send that header. New people get an account by adding a `users` row with their Authelia email
- Security headers: CSP, X-Frame-Options, X-Content-Type-Options
- All queries parameterised — no string concatenation
- User data strictly isolated at query level
