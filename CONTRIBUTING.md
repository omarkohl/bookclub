# Contributing

## Prerequisites

- Go 1.24+
- Node.js 22+
- Docker (optional)

## Setup

```sh
# Install frontend dependencies
cd frontend && npm install && cd ..
```

## Common Tasks

Run `make` to see all available targets.

```sh
make build          # Build frontend + Go binary → bin/bookclub
make test           # Run all tests
make lint           # Run all linters
make fmt            # Format all code
make dev            # Start backend + frontend with HMR
```

## Development (iterating on both frontend and backend)

```sh
make dev
```

This starts the Go backend on `:8080` and the Vite dev server on `:5173` with HMR. The Vite dev server proxies `/api/*` requests to the Go backend.

- User UI: `http://localhost:5173/club/`
- Admin UI: `http://localhost:5173/club/admin/`

Uses the default club secret (`club`) and the database `bin/dev.db`, which is deleted and filled with demo data on each start. Log in as the admin `Olga` with password `secret123`; the other members need no password.

To start with an empty database:

```sh
make dev SEED=0
```

The backend then logs a setup link to create the first admin.

To use a custom secret:

```sh
BOOKCLUB_CLUB_SECRET=myclub make dev
```

Then open `http://localhost:5173/myclub/` and `http://localhost:5173/myclub/admin/`.

## Running a Production Build Locally

```sh
make build
BOOKCLUB_CLUB_SECRET=myclub ./bin/bookclub
```

Then open:
- User UI: `http://localhost:8080/myclub/`
- Admin UI: `http://localhost:8080/myclub/admin/`

## Running with Docker

```sh
docker build -t bookclub .
docker run -p 8080:8080 \
  -e BOOKCLUB_CLUB_SECRET=myclub \
  -v bookclub-data:/data \
  -e BOOKCLUB_DB_PATH=/data/bookclub.db \
  bookclub
```

## Environment Variables

| Variable | Default | Description |
|---|---|---|
| `BOOKCLUB_PORT` | `8080` | Server port |
| `BOOKCLUB_CLUB_SECRET` | `club` | URL secret for club access |
| `BOOKCLUB_BASE_URL` | `http://localhost:{PORT}` | Public URL, used in printed links |
| `BOOKCLUB_DB_PATH` | `bookclub.db` | SQLite database path |

## Seeding Test Data

`make dev` does this automatically. To seed another running server, generate a realistic dataset (5 participants, 5 nominated books, 3 backlog books, votes):

```sh
go run ./cmd/seed -admin-name Olga -admin-password secret123
```

The admin must exist (create it with the setup link). Custom server or club secret:

```sh
go run ./cmd/seed -base-url http://localhost:9090 -club myclub -admin-name Olga -admin-password secret123
```

## Inspecting the Database

The runtime Docker image has no `sqlite3` binary. Copy the DB out first — you must grab all three WAL files or the copy will appear empty:

```sh
docker compose cp bookclub:/data/bookclub.db /tmp/bookclub.db
docker compose cp bookclub:/data/bookclub.db-wal /tmp/bookclub.db-wal
docker compose cp bookclub:/data/bookclub.db-shm /tmp/bookclub.db-shm
sqlite3 /tmp/bookclub.db
```

Alternatively, install `sqlite3` in a throwaway shell:

```sh
docker compose exec bookclub sh -c "apk add --no-cache sqlite && sqlite3 /data/bookclub.db"
```

## Releasing

Push a version tag to trigger the [release workflow](.github/workflows/release.yml):

```sh
git tag v1.2.3
git push origin v1.2.3
```

This builds:
- **Binaries** for Linux, macOS, and Windows (amd64 + arm64) — attached to a GitHub release with auto-generated notes
- **Docker image** (multi-arch amd64 + arm64) — pushed to Docker Hub as `omarkohl/bookclub:1.2.3`, `omarkohl/bookclub:1.2`, `omarkohl/bookclub:1`

Required GitHub repository secrets (**Settings → Secrets → Actions**):
- `DOCKERHUB_USERNAME` — Docker Hub username
- `DOCKERHUB_TOKEN` — Docker Hub access token (**Docker Hub → Account Settings → Security → Access Tokens**)

## Project Structure

```
cmd/bookclub/       Entry point
internal/
  handler/          HTTP handlers + embedded SPA
  store/            SQLite data access
  model/            Shared types
  migrations/       SQL migration files
frontend/           React + Vite app
docs/               Design doc
```
