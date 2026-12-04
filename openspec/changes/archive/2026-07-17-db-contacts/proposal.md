## Why

Today contacts live only in `email.csv` and are streamed through an in-memory
channel. There is no persisted state, so the system cannot support multiple
campaigns, segments, retries, or resume-after-crash — every later improvement in
`IMPROVEMENTS.md` assumes a database-backed contact store. This change lays that
foundation: contacts become a first-class, queryable, durable resource.

## What Changes

- Add the `modernc.org/sqlite` driver (pure Go, no CGO) as a dependency.
- Add a database connection/manager in a new `internal/db` package that opens the
  SQLite file and runs schema setup (`CREATE TABLE IF NOT EXISTS`).
- Create the `contacts` table:
  `id` (UUID PK), `name`, `email` (UNIQUE), `created_at`, `updated_at`.
- Add `internal/repository` with a `ContactRepository` providing:
  - bulk insert (CSV import inside a single transaction),
  - list/all scan,
  - lookup by email.
- Add a CSV import path that reads `email.csv` and persists rows into `contacts`.
- **BREAKING**: `producer.LoadRecipients` no longer reads the CSV file directly.
  It is replaced by a DB-backed loader that streams contacts from the repository
  into the existing `chan types.Recipient`.

## Capabilities

### New Capabilities
- `contact-storage`: Durable SQLite storage for contacts, a repository
  abstraction for read/write, and CSV-to-DB import.

### Modified Capabilities
<!-- none — there are no existing specs to modify -->

## Impact

- `go.mod`: new `modernc.org/sqlite` dependency.
- New packages: `internal/db`, `internal/repository`.
- `internal/producer`: `LoadRecipients` signature/behavior changes to load from DB.
- `cmd/hayabusa/main.go`: must initialize the DB (and optionally run CSV import)
  before starting the pipeline. `types.Recipient` is unchanged.

## Decisions (defaults, overridable)

- **Driver**: SQLite via `modernc.org/sqlite` for this change. The
  Postgres-vs-SQLite and `SKIP LOCKED` question is deferred to the later
  campaign/retry change where it actually matters. No multi-driver abstraction
  is added yet (ponytail: don't build for a backend that doesn't exist).
- **Migrations**: schema created with `CREATE TABLE IF NOT EXISTS` at startup.
  No external migration tool — the single table does not warrant one yet.
