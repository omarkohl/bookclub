# Bookclub

A self-hosted book club voting app. Members nominate books and vote using [quadratic voting](https://en.wikipedia.org/wiki/Quadratic_voting) to pick what to read next.

- Single binary, no external dependencies — Go backend with embedded React frontend and SQLite storage
- Quadratic voting lets members express how strongly they feel about each book
- Optional book backlog for collecting suggestions
- Simple deployment via Docker with a single volume mount
- Access via a secret club URL; every member logs in, optionally with a password
- English and German UI and emails

See [docs/design.md](docs/design.md) for the full design document.

| Vote | Results | Admin | Login (German) |
|---|---|---|---|
| <img src="docs/screenshots/voting.png" alt="A member spreads 100 credits over the nominated books" width="200"> | <img src="docs/screenshots/results.png" alt="Results with the credits each member gave the winner" width="200"> | <img src="docs/screenshots/admin.png" alt="The admin sets the phase and deadlines and sees who has not voted" width="200"> | <img src="docs/screenshots/login.png" alt="The German login page with password or email link" width="200"> |
| Spread your credits. A book gets the square root of each member's credits. | Middlemarch wins with √49 + √36 + √25 + √25 + √16 = 27. | Phases with deadlines and a time zone. See who has not voted or nominated. | Log in by name, password or email link. English and German. |

The screenshots come from `npm run screenshots` in `frontend/` (after `make build`).

## Installation

### Docker Compose (recommended)

1. Copy `.env.example` to `.env` and set your secrets:

   ```bash
   cp .env.example .env
   # edit .env — at minimum set BOOKCLUB_CLUB_SECRET
   ```

2. Start the service:

   ```bash
   docker compose up -d
   ```

The app is now running at `http://localhost:8080`. The database is persisted in a Docker volume.

- **Member UI:** `http://localhost:8080/{BOOKCLUB_CLUB_SECRET}/`
- **Admin UI:** `http://localhost:8080/{BOOKCLUB_CLUB_SECRET}/admin/` (admins only)

#### User and group

The app does not run as root. Set `PUID` and `PGID` in `.env` to choose the user and group ID that own the files in `/data` (default `10001`). This is useful if you mount a host directory: use the output of `id -u` and `id -g`. The container changes the owner of `/data` at the start, also for volumes of older versions.

If you use your own compose file with `cap_drop: ALL`, add the capabilities `CHOWN`, `DAC_OVERRIDE`, `SETGID` and `SETUID`. With `user:` the container never has root rights, but then you must set the owner of `/data` yourself.

### First admin

On first start the server logs a one-time link to create the first admin:

```
no admin exists. Open this link to create the first admin: http://localhost:8080/{club}/setup/{token}
```

Open it, choose a name and a password. Admins can make other participants admins in the admin UI. An admin must have a password or an email address.

### Lost password

```bash
bookclub reset-login --name Alice              # Docker: docker compose exec bookclub bookclub reset-login --name Alice
bookclub reset-login --name Alice --make-admin # also make Alice an admin
```

This clears the password and sessions of the participant and prints a one-time link (valid 1 hour) to set a new password. Use it also when email was turned off and someone could log in only by email.

### Pre-built binary

Download the binary for your platform from the [latest release](https://github.com/omarkohl/bookclub/releases/latest):

```bash
# Linux (amd64)
curl -L https://github.com/omarkohl/bookclub/releases/latest/download/bookclub-linux-amd64 -o bookclub
chmod +x bookclub

# Run
BOOKCLUB_CLUB_SECRET=mysecret ./bookclub
```

### From source

Requires Go 1.21+ and Node 22+.

```bash
git clone https://github.com/omarkohl/bookclub
cd bookclub
make build
./bin/bookclub
```

## Configuration

All configuration is via environment variables (see `.env.example`):

| Variable | Default | Description |
|---|---|---|
| `BOOKCLUB_PORT` | `8080` | HTTP port |
| `BOOKCLUB_CLUB_SECRET` | `club` | URL segment for member access |
| `BOOKCLUB_BASE_URL` | `http://localhost:{PORT}` | Public URL, used in printed links. Set it if a reverse proxy changes the `Host` header, or changes can be refused as cross-origin |
| `BOOKCLUB_DB_PATH` | `bookclub.db` | SQLite database path |
| `TZ` | `UTC` | Default club time zone for deadlines (admins can change it), e.g. `Europe/Berlin` |

### Email (optional)

Set `BOOKCLUB_SMTP_HOST` to turn on email. Then `BOOKCLUB_BASE_URL` and `BOOKCLUB_SMTP_FROM` are required. Without `BOOKCLUB_SMTP_HOST` all email features are hidden.

| Variable | Default | Description |
|---|---|---|
| `BOOKCLUB_SMTP_HOST` | — | SMTP server; turns email on |
| `BOOKCLUB_SMTP_PORT` | `587` | SMTP port |
| `BOOKCLUB_SMTP_USER` / `BOOKCLUB_SMTP_PASSWORD` | — | Login (optional) |
| `BOOKCLUB_SMTP_FROM` | — | Sender, e.g. `Book Club <club@example.com>` |
| `BOOKCLUB_SMTP_TLS` | `starttls` | `starttls`, `tls` (implicit, port 465) or `none` |

Use **Send test email** in the admin UI to check the settings.

With email on, members can add an email address in **Account** and then log in with a link sent by email. If they open the link on another device (e.g. their phone), it shows a code to enter on the device where they started. Admins can also add an address for a member in the admin UI; the member gets a confirmation link, unless the admin skips the confirmation. Email addresses are visible only to their owner and to admins.

Members with an address also get reminder emails: when a phase starts, and 24 hours before a deadline if they have not nominated or have credits left. Each member chooses which ones in **Account**; every email has an unsubscribe link.

The club secret forms the URL — pick something unguessable, e.g. from `openssl rand -hex 16`. Members select their name to log in; members with a password must also enter it, and members with an email address log in with a link (or their password). The admin can require a password for everyone.

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md).
