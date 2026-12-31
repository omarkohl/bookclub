# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Upgrade notes

- Back up the database before you upgrade

### Added

- Admins can archive read books. Members can rate them (1 to 10 stars) and write reviews, and see those of others after their own rating
- Archived books show how members had voted on them
- A new round after the reveal offers to archive the winning book
- In-app reminder to rate a read book, shown at most twice
- Markdown in book descriptions and reviews

## [0.6.0] - 2026-12-25

### Upgrade notes

- API: `PUT /admin/participants/{id}/email` now sends a confirmation link instead of setting the address at once. Send `"skip_confirmation": true` for the old behavior

### Added

- Confirmation link when an admin sets the email address of a member. The admin can skip it

### Changed

- Better layout on phones: app name and language on one line, admin lists that fit the screen, remaining credits always visible while voting
- "Log out everywhere" is now in the account settings
- Deleting a participant asks for confirmation

## [0.5.0] - 2026-12-25

### Upgrade notes

- Back up the database before you upgrade
- Admins now log in as participants. `BOOKCLUB_ADMIN_SECRET` is no longer used and the admin UI is at `/{club}/admin/`. Open the setup link from the server log to create the first admin
- The API has `phase` (`nominating`, `voting`, `revealed`) instead of `voting_state`; change it with `PUT /admin/phase`. Clubs with open voting move to the nominating phase
- Set `BOOKCLUB_BASE_URL` to the public URL if a reverse proxy changes the `Host` header, or changes can be refused
- Docker: the app no longer runs as root and the container changes the owner of `/data` (see `PUID` and `PGID`). With your own compose file and `cap_drop: ALL`, add `CHOWN`, `DAC_OVERRIDE`, `SETGID` and `SETUID`

### Added

- Login sessions, optional passwords and an admin setting to require them
- Optional email (SMTP): login links, reminders for phases and deadlines, admin test email
- Separate nominating and voting phases, with optional deadlines in the club time zone
- English and German UI and emails
- Help buttons that explain the main concepts
- Favicon, app icons and link preview
- `bookclub reset-login` to recover lost access
- Warning at startup if the club secret is easy to guess

### Changed

- Your own nomination is at the top of the voting list; the other books are shuffled
- The backlog is shuffled and shown in pages of 20
- Book links must use `http` or `https`, and book fields have length limits
- The Docker container runs without root rights, with configurable `PUID` and `PGID`

### Fixed

- Too long book fields caused a server error

### Security

- The server takes the identity from the login session; before, anyone could read or change the votes of another participant
- Only the nominator can delete a nomination; before, any member could delete it and its votes
- Very large credit values can no longer bypass the budget
- Cross-origin changes are refused and security headers are sent
- Request size and connection time are limited
- New database files are readable only by their owner

## [0.4.1] - 2026-11-08

### Fixed

- Credits of a deleted nomination could not be spent again until the page was reloaded
- Saving votes for a book that is no longer nominated now shows an error instead of failing or saving silently

## [0.4.0] - 2026-04-27

### Fixed

- Votes on a deleted book were not removed, causing participants to appear over-budget and unable to vote

## [0.3.0] - 2026-04-22

### Fixed

- Clicking the description text in a book card now expands/collapses it again (regression from 0.2.0)
- Alignment of nomination status in admin participant stats view
- Warning now shown in admin view when credits are not fully distributed

## [0.2.0] - 2026-04-07

### Added

- Auto-save votes after 1s debounce — no manual save needed
- "Already saved" feedback on save button when no changes are pending
- Admin status section showing credits used and nomination status per participant
- Version and build date embedded at compile time, exposed via `/api/version` and shown in footer

### Changed

- Tap-friendly mobile UX: clickable description area, larger buttons
- Renamed "Switch" to "Logout" for clarity

## [0.1.0] - 2026-04-01

### Added

- Single Go binary serving a React SPA with embedded SQLite — no external dependencies
- Secret URL-based access control: separate club and admin URLs
- Participant management: admin can add and remove participants
- Book nominations: one active nomination per participant; replacing a nomination moves the old one to backlog
- Backlog: shared pool of books searchable by title, authors, or description; anyone can add or delete entries
- Admin can add books directly to the backlog and nominate any book for any participant
- Quadratic voting: configurable credit budget (default 100) distributed across nominated books; scores computed as `SUM(sqrt(credits))`
- Voting state toggle: admin switches between "Voting open" and "Results revealed"
- Per-participant credit breakdown visible in results view
- Book detail cards: title, authors, description, link, and nominator
- Credit budget management: admin can change the budget with a warning showing how many users will be affected
- Docker image with multi-stage build; SQLite database on a persistent volume
- Binaries published for Linux, macOS, and Windows (amd64 and arm64)

[0.6.0]: https://github.com/omarkohl/bookclub/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/omarkohl/bookclub/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/omarkohl/bookclub/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/omarkohl/bookclub/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/omarkohl/bookclub/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/omarkohl/bookclub/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/omarkohl/bookclub/releases/tag/v0.1.0
