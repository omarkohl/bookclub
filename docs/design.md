# Bookclub App — Design Document

## Overview

A self-hosted book club voting app using quadratic voting. Single Go binary serving a React SPA with SQLite storage. One book club per deployment, no external dependencies.

## Tech Stack

- **Backend:** Go 1.24, stdlib `net/http` router, `modernc.org/sqlite`
- **Frontend:** React 19, Vite, TanStack Query, Zustand (if needed)
- **Testing:** Playwright (e2e), Vitest (frontend), Go `testing` + `httptest` (backend integration)
- **Deployment:** Single binary with `go:embed`, Docker with multi-stage build, SQLite on volume mount
- **Code quality:** Strict linting, formatting, and TDD (red-green-refactor)

## Architecture

Single Go binary serves the API and the embedded React SPA.

```
/clubsecret/                              → React SPA (user-facing)
/clubsecret/admin/                        → React SPA (admin panel, admins only)
/clubsecret/setup/{token}                 → React SPA (one-time setup link)
/api/clubsecret/...                       → JSON API (user endpoints)
/api/clubsecret/admin/...                 → JSON API (admin endpoints, admin session required)
```

### Env Vars

```
BOOKCLUB_CLUB_SECRET=asdf90871234
BOOKCLUB_PORT=8080
BOOKCLUB_DB_PATH=/data/bookclub.db
```

Everything else (participants, credit budget, voting state) is configured through the admin UI and stored in SQLite.

### First-Time Setup

On first launch the database is empty and no admin exists. The server logs a one-time setup link (`/{club}/setup/{token}`, valid while no admin exists). The operator opens it, picks an existing participant or a new name, sets a password and becomes admin. Then the admin adds participants.

`bookclub reset-login --name X [--make-admin]` is the recovery path: it clears X's password and sessions and prints a one-time link (1 hour) where X sets a new password.

## Security Model

Access is controlled via secret URL path segments:

- **Club access:** `example.com/{club_secret}/`
- **Admin access:** `example.com/{club_secret}/admin/` with a session of an admin participant

Admins are participants with `is_admin` — they nominate and vote like anyone else. There can be several admins. An admin must have a login method (a password or a confirmed email address), so promoting a participant without one is refused, and nobody can remove the only one of an admin in the UI. Login never lets an admin without a login method set a password, because anyone with the club link could then become admin; use `bookclub reset-login`. The last admin cannot be demoted or deleted.

### Sessions

Every participant logs in and gets a server-side session. The server never trusts a `participant_id` sent by the client; identity comes from the session.

- Login: `POST /api/{club}/login` with `{ "participant_id": N }`. Logout: `POST /logout` (this device) and `POST /logout-all` (all devices). `GET /me` returns the logged-in participant or 401.
- Cookie `bookclub_session`: `HttpOnly`, `SameSite=Lax`, `Path=/`, 30 days. `Secure` is set when the request came over HTTPS (`r.TLS` or `X-Forwarded-Proto`). Lax, not Strict, so that links from email clients carry the cookie.
- Sessions are stored as SHA-256 hashes of the token. Use extends the expiry (sliding, at most one write per hour). Expired sessions are removed hourly.
- All user endpoints except `participants`, `login`, `logout` and `health` require a session.

### Passwords

Passwords are optional. Each participant can set, change or remove their own password in the Account panel.

- At least 8 characters, at most 72 bytes (bcrypt limit). No other rules. bcrypt cost 12.
- A participant with a password must send it at login (`password_required`). Wrong passwords answer `invalid_password`. After 5 failures the participant is locked out for 1 minute (429 `locked_out`, in memory).
- A new or changed login method ends the earlier access: all other sessions of the participant and their pending email confirmations. This applies to setting or changing a password, confirming, changing or removing an address, setup links, and changes by an admin. Reason: until then anyone with the club link could log in by name.
- Promoting a participant to admin ends all of their sessions, so only someone who can use the login method gets admin rights.
- Admin setting **require login method**: participants without a password must set one at login (`setup_required`, then send `new_password`). They cannot remove their only login method while it is on.
- The admin can clear a participant's password (not the only login method of an admin). This also ends all of their sessions.

### Email

Email is optional. It is on when `BOOKCLUB_SMTP_HOST` is set (SMTP only, no provider APIs); then `BOOKCLUB_BASE_URL` is required, because emails need absolute links and the `Host` header must not be trusted. Settings responses carry `email_enabled` so the UI can hide email features. Admins can send a test email (`POST /admin/test-email`); SMTP errors are shown to the admin. Emails have a plain text and a simple HTML part, no images, no tracking.

#### Email addresses

- Optional, at most one per participant, unique across participants (trimmed, lower-case).
- A participant sets their own address in the Account panel (`PUT /email`). It becomes active only after they open the confirmation link (`/{club}/confirm-email/{token}`, 24 h); the old address stays active until then. A participant with a password must send it (`current_password`) to change or remove the address, because an address is a login method. The browser that asked stays logged in. Limit: 5 confirmation emails per participant per hour (in memory). An address in use by someone else is refused with a generic error that does not name the owner.
- An admin can set an address for a participant (`PUT /admin/participants/{id}/email`). By default the participant gets a confirmation link, with the same rules and limit as above; until then nothing changes and the admin list shows the address as `pending_email`. With `skip_confirmation` the address is active at once. An active new address or an empty address ends all sessions of the participant (account recovery).
- Privacy: addresses go only to their owner (`/me`) and to admins. The public participant list carries only `can_email` (address set and email on).
- A participant with an address can never log in by name only (`email_login_required`). An address counts as a login method.
- Changing or removing an address ends pending magic links and pending confirmations. Clearing the password (admin or `reset-login`) also ends pending confirmations: an intruder must not regain access with a link they asked for earlier.
- A password cannot be removed while email is off if the only other login method is the address.

#### Magic link login

Like the Claude login: by default only the browser that asked is logged in.

1. Browser A: `POST /login/email {participant_id}`. The server mails a link `/{club}/login/{token}` (15 min, single use) and sets a binding cookie `bookclub_login_binding` (`HttpOnly`, `SameSite=Lax`) in A. A waits, polls `/me`, and offers a code field.
2. The link page POSTs `/login/link/{token}` (a GET never logs in, so email scanners cannot use the link).
   - Same browser (binding cookie matches): logged in.
   - Other device B: the answer is a 6-digit code; B stays logged out. A enters the code (`POST /login/email/code`, needs A's binding cookie). 5 wrong codes end the request. B can choose "Log in on this device instead" (`POST /login/link/{token}/here`).
3. Limits: 1 login email per participant per 60 s, 10 per hour. A new request ends older ones. Only hashes of the token, the binding value and the code are stored.

#### Reminder emails

Sent by the background job (every minute), only to confirmed addresses and only while email is on.

| Kind | When | To | Default |
|---|---|---|---|
| `nominating_started` | 5 min after the phase became Nominating | everyone | on |
| `nominating_reminder` | 24 h before the nominating deadline | members without a nomination | off |
| `voting_started` | 5 min after the phase became Voting | everyone (with own credits used) | on |
| `voting_reminder` | 24 h before the voting deadline | members with credits left | on |
| `revealed` | 5 min after the phase became Revealed | everyone (no results in the email) | on |

- The 5 minutes let an admin undo a mistake: only the latest phase change counts, so an email about a phase that changed again is skipped. Emails about phase changes older than 24 h are not sent (e.g. when email is turned on later). The initial phase of a new or migrated club sends nothing.
- `notifications_sent` (phase change, kind, participant) makes sending idempotent across restarts. A failed email is tried again on the next tick, at most 3 times.
- Members turn each kind on or off in the Account panel (`GET`/`PUT /notifications`). Login and confirmation emails cannot be turned off.
- Every reminder has an unsubscribe link `/{club}/unsubscribe/{participant}.{kind}.{hmac}` (HMAC-SHA256 with a random key from `app_secrets`, no login needed) and `List-Unsubscribe` / `List-Unsubscribe-Post` headers for one-click unsubscribe (`POST /api/{club}/unsubscribe/{token}`).

If email is turned off, participants who have only an address cannot log in; the server logs a warning for such admins. Use `bookclub reset-login` to give them a password.

### HTTP Protections

`internal/handler/security.go` applies these to every request:

- Headers: Content-Security-Policy (own scripts and styles only, no framing), `nosniff`, `Referrer-Policy: same-origin` (URLs contain the club secret), `X-Robots-Tag: noindex`; API answers are not cached.
- Browsers can send changes only from the app's own origin (`Sec-Fetch-Site` / `Origin` check). `BOOKCLUB_BASE_URL` is also trusted, for proxies that change the `Host` header.
- Request bodies are limited to 1 MiB. The server has read and write timeouts.
- Book links must be `http://` or `https://`.
- Book descriptions and reviews are Markdown (`react-markdown`): raw HTML is shown as text, unsafe link targets are removed, and images are not loaded (tracking).

A new database file is readable only by its owner (mode 0600).

### Documented Limitations

- URLs appear in browser history, server logs, referrer headers, and shared screenshots.
- Anyone with the club URL can log in as any participant who has no password and no email address by selecting their name.
- The admin can peek at results by switching to "revealed" and back — this is by design for a small trusted group.

## Data Model (SQLite)

SQLite with WAL mode enabled. Key PRAGMAs: `busy_timeout=5000`, `synchronous=NORMAL`, `foreign_keys=ON`.

Schema is auto-migrated on startup. Migrations are embedded in the Go binary and run sequentially. Each migration is idempotent and forward-only (no rollbacks).

### Tables

**settings** — single row enforced by `id INTEGER PRIMARY KEY CHECK(id = 1)`
- `credit_budget` (integer, default: 100)
- `phase` (text, CHECK: `nominating` | `voting` | `revealed`, default: `nominating`)
- `timezone` (text, nullable) — IANA name; NULL = server default (`TZ`, else UTC)
- `nominating_deadline`, `voting_deadline` (integer, nullable, Unix seconds UTC)
- `require_login_method` (boolean, default: false)

**participants**
- `id` (integer, PK)
- `name` (text, unique, max 100 chars)
- `password_hash` (text, nullable) — bcrypt
- `is_admin` (boolean, default: false)
- `email` (text, nullable, unique) — confirmed address, lower-case
- `created_at` (timestamp)

**books**
- `id` (integer, PK)
- `title` (text, max 500 chars)
- `authors` (text, max 500 chars)
- `description` (text, nullable, max 5000 chars)
- `link` (text, nullable, max 2000 chars)
- `nominated_by` (FK → participants, nullable, ON DELETE RESTRICT) — nullable because backlog books have no nominator; RESTRICT ensures the app must move the book to backlog before deleting the participant, failing loudly if it doesn't
- `status` (text, CHECK: `nominated` | `backlog`)
- `archived_at` (integer, nullable, Unix seconds) — set = read book; status is `backlog` in the table and `archived` in the API
- `created_at` (timestamp)

**votes**
- `participant_id` (FK → participants, ON DELETE CASCADE)
- `book_id` (FK → books, ON DELETE CASCADE)
- `credits` (integer, CHECK: > 0) — credits assigned by this user to this book; row is deleted when credits reach 0
- Primary key on `(participant_id, book_id)`

**ratings** — PK `(participant_id, book_id)`, both CASCADE; `stars` (1–10), `review` (text, max 10000 chars, "" = none)

**archived_votes** — like `votes`, for archived books only

**rating_reminders** — PK `(participant_id, book_id)`, both CASCADE; `shown` (1–2), `last_shown_at` (Unix seconds)

**setup_tokens** — one-time links
- `token_hash` (text, PK)
- `participant_id` (FK → participants, nullable, ON DELETE CASCADE) — NULL = bootstrap link for the first admin; set = reset link for that participant
- `expires_at` (integer, Unix seconds)

**email_confirmations** — pending address changes
- `token_hash` (text, PK), `participant_id` (FK, CASCADE), `email`, `expires_at` (Unix seconds)

**login_requests** — magic link logins; kept 1 hour for rate limits
- `id` (PK), `participant_id` (FK, CASCADE), `token_hash` (unique), `binding_hash`, `code_hash` (nullable), `attempts`, `used`, `created_at`, `expires_at` (Unix seconds)

**phase_changes** — one row per phase change (the first row is made by the migration)
- `id` (integer, PK) — `phase_change_id` in settings responses; seeds per-round things
- `phase` (text), `changed_at` (integer, Unix seconds)
- `notify` (boolean) — false for the initial row of a migration, so it sends no email

**notifications_sent** — PK `(phase_change_id, kind, participant_id)`, `attempts`, `sent_at` (nullable)

**notification_prefs** — PK `(participant_id, kind)`, `enabled`; a missing row means the default of the kind

**app_secrets** — `name` (PK), `value`; e.g. the key that signs unsubscribe links

**sessions**
- `token_hash` (text, PK) — SHA-256 of the cookie token
- `participant_id` (FK → participants, ON DELETE CASCADE)
- `created_at` (timestamp)
- `last_used_at`, `expires_at` (integer, Unix seconds)

## Phases

| Phase          | Nominate | Vote | Results visible |
|----------------|----------|------|-----------------|
| **Nominating** | Yes      | Yes  | No              |
| **Voting**     | No (frozen) | Yes | No            |
| **Revealed**   | No       | No   | Yes             |

The admin changes the phase in any direction (`PUT /admin/phase`). Each change is recorded in `phase_changes`. Setting the current phase again is not a change. `PUT /admin/settings` does not change the phase.

#### Deadlines

Optional, one for Nominating and one for Voting (`PUT /admin/schedule` with the club `timezone` and wall times like `2030-01-31T18:00`; `""` clears). They must be in the future, and the voting deadline after the nominating one. Responses give deadlines in club time with offset. A background job (every minute) ends a phase at its deadline: Nominating → Voting → Revealed. The deadline of a phase is cleared when the phase ends (by deadline or by hand). Entering a phase whose deadline has passed is refused until the admin moves or clears it. The wall times always belong to the time zone sent with them, so a new time zone moves the instants.

There is no formal "round" concept. After the group picks a book, the admin typically archives it once it is read (or deletes it) and switches back to Nominating. Existing nominations and votes carry over — users likely haven't changed their minds about what they want to read next.

## Read Books (Archive)

- Only admins archive a book (nominated or backlog): `POST /admin/books/{id}/archive`.
- When an admin switches from Revealed to Nominating, the admin UI offers to archive the winner (highest score; each one on a tie). The admin confirms or declines. The server never archives by itself. Its nominator is removed. It cannot be moved back.
- The votes it has at that moment move to `archived_votes`: history that every member sees (names, credits, score). They do not count against any budget. A book without votes at that moment (e.g. moved to the backlog before) has none.
- Members cannot edit, delete or nominate archived books. Admins can edit and delete them; deleting also deletes all ratings and reviews.
- Each member can rate an archived book with 1–10 stars and add a review (`PUT`/`DELETE /books/{id}/rating`). A review needs a rating. Deleting the rating deletes the review. The UI warns before review text is lost.
- `GET /archive` returns the ratings and reviews of others (with names) only for books the member has rated. Without an own rating, not even their number is sent.
- In-app reminder to rate, never by email: `POST /rating-reminders` returns the books to remind of and counts them as shown. Per member and book: at the first visit after archiving, then at the first visit 7 days or more later, then never. Members who joined after the book was archived get none.

## Quadratic Voting

Each user gets a configurable credit budget (default: 100). Users distribute integer credits across nominated books. Total credits assigned must not exceed the budget. A book's effective vote score is computed as `SUM(sqrt(credits))` across all users — this is the quadratic voting mechanism. Scores are computed dynamically, not stored.

- No negative credit assignments.
- Users are warned if they don't use all credits, but it's allowed.
- Server-side validation always enforced. Input constraints (max lengths, credit bounds, etc.) are validated at the API layer and return descriptive 400 errors — not left to DB constraint failures.
- Tie-breaking is out of scope — the group decides.
- A "?" help button explains QV and why it's used. Help buttons also explain phases, nominations, the backlog and login methods (texts in `frontend/src/help.ts`).

## User Flow

1. Open club URL → select who you are (creates a session; log out to switch).
2. If no active nomination → prompted to nominate (can skip).
3. Nominate: enter a new book or choose one from the backlog. One active nomination per user.
4. Vote: distribute credits across all nominated books.
5. See book list with total votes (when revealed) and own credit distribution.
6. Click a book to see details (title, authors, description, link, nominator).
7. Cannot see other users' credit distributions.

## Key Behaviors

### Nominations
- One active nomination per user at a time, enforced by a partial unique index: `CREATE UNIQUE INDEX idx_one_nomination ON books(nominated_by) WHERE status = 'nominated'`.
- Setting a new nomination for a user who already has one replaces it (the old nomination is moved to backlog and its votes deleted). Other users who voted on the replaced book lose those votes without notification — their credits are simply returned. This applies to both user self-service and admin actions.
- A user can nominate a new book or pick from the backlog.
- A user can move their nomination back to the backlog, or delete it entirely.
- When a nomination is removed (moved to backlog or deleted), all votes on that book are deleted and credits returned.
- After a book is deleted or moved to backlog, the user can nominate again.
- **Nominating:** users can nominate, modify, move to backlog, or delete their nomination freely.
- **Voting and Revealed:** nominations are frozen — no nominating, moving or deleting nominations. Fixing the text of a nomination is allowed. Admin actions are not limited by the phase.
- **List order:** the user's own nomination comes first. The other books come in a random order that is stable for each user and phase (seeded by user and phase change), so the position of a book does not bias votes. After the reveal, books are sorted by score.

### Backlog
- Anyone can add books to the backlog, and delete backlog entries, in every phase.
- Books are either nominated or in the backlog, never both.
- A user nominates from the backlog for themselves. The admin can do so for any user.
- Backlog is searchable by title, authors, and description. A search shows all matches: title matches first, then authors, then description.
- The backlog uses the same stable random order as the voting list. It shows 20 books and a "Show more" button for the next 20. Books the user adds come first until the next page load.

### Admin Capabilities
- Configure the participant list (add/remove users).
- Set the credit budget.
- Change the phase.
- Delete books permanently.
- Move nominations to the backlog.
- Set nominations for any user.

### Removing a Participant

Handled as a single transaction in application code:

1. Move their nominated book (if any) to backlog and delete all votes on it.
2. Delete the participant (cascades their own votes and sessions via FK constraints).

### Credit Budget Changes
- If the admin decreases the credit budget and a user's total spent exceeds the new budget, that user's votes are cleared entirely. The user re-votes on their next visit.
- The admin UI warns how many users will be affected before confirming the change.

## UI Requirements

- Mobile responsive (primary concern).
- Accessible and keyboard-navigable. Keyboard shortcuts where appropriate, made discoverable.
- Overview table stays uncluttered — click a book to expand details.
- Real-time updates not required — data refreshes on page load and on window focus.
- Favicon, app icons, web manifest and a link preview (Open Graph) image. Sources: `frontend/public/favicon.svg` and `frontend/images/og-image.svg`; `npm run images` renders the PNGs, which are committed. The server makes the `og:image` URL absolute with `BOOKCLUB_BASE_URL`.

### Languages
- English and German. A switcher at the top of every page; the choice is kept in `localStorage`. Without a choice the first supported browser language is used, else English.
- Texts live in `frontend/src/locales/` (`en.ts` defines the keys; the type system forces `de.ts` to have the same keys). Email texts live in `internal/i18n` (a test checks that every language has every key).
- `participants.language` (`en`/`de`, default `en`) sets the language of a participant's emails. The UI sends its language with `PUT /language` when a logged-in member uses it, so emails follow the language the member last used. Only the participant and admins see it.
- Server error messages are English only.

## Testing Strategy

Strict TDD: write a failing test first, then implement.

- **Go integration tests:** `httptest.Server` with a temp SQLite file. Test full HTTP request/response cycles covering all API endpoints and business logic.
- **Playwright e2e:** full stack (Go server + built React app). Test complete user journeys — select user, nominate, vote, admin reveals, see results.
- **Vitest + React Testing Library:** only for complex UI logic (credit calculator, QV cost validation). Do not test every component in isolation.

## Docker

Multi-stage build: build frontend → build Go binary with embedded frontend → minimal Alpine runtime image.

```yaml
services:
  bookclub:
    image: bookclub
    ports: ["8080:8080"]
    volumes:
      - bookclub-data:/data
    environment:
      - BOOKCLUB_CLUB_SECRET=changeme
      - BOOKCLUB_DB_PATH=/data/bookclub.db

volumes:
  bookclub-data:
```

The SQLite database, WAL, and SHM files must all reside on the mounted volume — never on Docker's overlay filesystem.
