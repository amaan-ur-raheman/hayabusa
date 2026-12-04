## Context

`contact-storage` (#1) persists a flat contact list. There is no grouping, so
every campaign would mail the entire list. Segments let us target subsets. The
producer today streams all contacts via `LoadRecipients`; we add a parallel
segment-filtered loader.

SQLite nuance: foreign-key constraints (and thus `ON DELETE CASCADE`) are
**disabled by default** and must be enabled per connection. The current
`db.Open` does not enable them — fine for #1's keyless `contacts` table, but the
new junction needs them. We enable via the DSN pragma so every pooled
connection honors it.

## Goals / Non-Goals

**Goals:**
- Persist segments and their contact memberships with cascade deletion.
- Provide repository methods to create, find, assign, list, and query segments.
- Let the producer deliver to a single segment.
- Make segments usable now via a CSV assignment helper (stopgap).

**Non-Goals:**
- No segment management UI or REST API (arrives with campaigns, #3).
- No automatic/rule-based segmentation (e.g. "inactive users") — membership is
  explicit assignment only.
- No changes to `contact-storage` requirements.

## Decisions

- **Enable FK via DSN pragma** (`?_pragma=foreign_keys(1)`): modernc.org/sqlite
  applies it per connection from the DSN, surviving `database/sql` pooling.
  Alternative `PRAGMA foreign_keys=ON` executed after open only affects one
  pooled connection and is silently lost — rejected.
- **Composite PK on `contact_segments(contact_id, segment_id)`** with FKs
  `ON DELETE CASCADE` both ways: deleting a contact or a segment cleans up
  memberships automatically. Alternative: app-level cleanup — more code, easy to
  forget. Rejected.
- **`AssignContact` is idempotent** (INSERT OR IGNORE): re-assigning a contact
  already in a segment is a no-op, not an error. Simpler callers, matches
  import semantics.
- **Assignment keyed by email** (`AssignFromCSV`): contacts are imported by
  email in #1, so email is the natural external key. Requires the contact to
  already exist; unknown email → error (can't assign a ghost).
- **`name` UNIQUE on segments**: segment identity is its name. `CreateSegment`
  rejects duplicates; `AssignFromCSV` creates the segment if missing.
- **Parallel loader, not a replacement**: `LoadRecipientsBySegment` is added
  alongside `LoadRecipients`. `main`'s `-segment` flag switches between them,
  preserving existing "mail everyone" behavior when unset.

## Risks / Trade-offs

- [FK pragma forgotten] → cascade silently no-ops, orphan rows accumulate.
  Mitigation: DSN pragma (above); covered by a cascade test.
- [Assigning unknown email] → returns error, aborts the CSV assignment
  transaction (consistent with #1's import-aborts-on-invalid rule).
- [Stopgap assignment] → `AssignFromCSV` will be superseded by the campaigns
  API; kept minimal so it's cheap to delete later.
- [Duplicate segment names] → UNIQUE constraint; `CreateSegment` returns the
  error rather than masking it.

## Migration Plan

Schema added with `CREATE TABLE IF NOT EXISTS` at startup (same approach as #1).
Existing `contacts` data is untouched. Rollback = drop the two new tables (no
data loss for contacts). No migration tooling introduced.
