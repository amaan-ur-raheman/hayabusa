## Context

The current system reads `email.csv` in `producer.LoadRecipients` and streams
`types.Recipient` over a channel to the worker pool. There is no durable state.
This change introduces SQLite-backed contact storage so later improvements
(segments, campaigns, retries, scheduling) have something to query.

The codebase is ~152 LOC with one unit test (email validation). We keep the
same small, boring shape: `database/sql` + a single repository package, no
frameworks, no migration tooling.

## Goals / Non-Goals

**Goals:**
- Persist contacts in a SQLite `contacts` table.
- Provide a repository for bulk import, list, and lookup-by-email.
- Replace the CSV-only producer with a DB-backed loader, preserving the
  `chan types.Recipient` interface the consumer already consumes.

**Non-Goals:**
- No segments, campaigns, templates, retries, scheduling, or frontend (later
  changes).
- No Postgres support, no multi-driver abstraction, no `SKIP LOCKED` (deferred).
- No external migration framework.

## Decisions

- **Driver: `modernc.org/sqlite`** — pure Go, no CGO, cross-compiles cleanly.
  Alternative `mattn/go-sqlite3` requires CGO (build friction). `pgx`/Postgres
  is the eventual prod target but not needed for contacts alone.
- **Schema setup at startup with `CREATE TABLE IF NOT EXISTS`** — a single
  table does not justify a migration tool. Alternative (Atlas/golang-migrate)
  adds a dependency for one DDL statement; rejected as premature.
- **Repository package `internal/repository`** — one `ContactRepository` over
  `database/sql`, not per-entity interface hierarchies. Single implementation,
  so no interface-with-one-impl abstraction.
- **UUID ids** — generated in Go (`crypto/rand` or a small helper) rather than
  relying on SQLite's autoincrement, so ids stay portable when Postgres arrives.
- **Producer still emits `chan types.Recipient`** — the consumer is untouched.
  Only the *source* of recipients changes (DB scan instead of CSV read).

## Risks / Trade-offs

- [Concurrent writers] → SQLite serializes writes; bulk import is a single
  transaction so contention is bounded. Fine at this scale.
- [DB file location] → Default to `hayabusa.db` in the working dir; make it
  configurable later if needed.
- [Email uniqueness] → `email` is UNIQUE; duplicate CSV rows must be skipped or
  the import aborts. We skip duplicates and count them (see spec).
- [CGO later] → If Postgres is adopted in a future change, `database/sql` calls
  stay identical; only the driver import and DSN change.
