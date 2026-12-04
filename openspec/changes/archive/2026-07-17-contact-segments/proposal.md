## Why

Every contact currently receives the identical email — there is no way to group
recipients and target a subset. This change adds the segment data model
(`segments` + `contact_segments` junction) and the read path that lets the
producer deliver to a specific segment. It is the targeting primitive that
later improvements (campaigns, scheduling) depend on.

## What Changes

- Enable SQLite foreign keys in `internal/db` (currently off) so the junction's
  `ON DELETE CASCADE` actually fires. Done via the DSN pragma, not a statement.
- Add two tables to the schema:
  - `segments` (`id` UUID PK, `name` UNIQUE, `description`, timestamps)
  - `contact_segments` (`contact_id`, `segment_id`, composite PK, FKs to
    `contacts`/`segments` with `ON DELETE CASCADE`, indexed by `segment_id`)
- Add segment operations to `internal/repository`:
  `CreateSegment`, `GetSegmentByName`, `AssignContact` (by email, idempotent),
  `ListSegments`, `ContactsInSegment`.
- Add a segment-aware loader `producer.LoadRecipientsBySegment` that joins
  `contacts` ↔ `contact_segments` and streams only that segment's recipients.
- Add a minimal assignment path `producer.AssignFromCSV(segmentName, csvPath)`
  that creates the segment if absent and assigns contacts by email — a
  stopgap so segments are usable/testable before the campaigns/API change.
- Extend `cmd/hayabusa/main.go` with a `-segment <name>` flag: when set, only
  that segment's contacts are delivered; when omitted, behavior is unchanged
  (all contacts).

## Capabilities

### New Capabilities
- `contact-segments`: Grouping of contacts into named segments, the junction
  that records membership with cascade deletion, and the repository/loader
  support to target a segment for delivery.

### Modified Capabilities
<!-- none — `contact-storage` is unchanged at the requirement level; only the
     DB connection enables foreign keys (implementation detail) -->

## Impact

- `internal/db`: DSN now requests `foreign_keys` pragma.
- `internal/repository`: new `Segment` type and segment methods.
- `internal/producer`: new `LoadRecipientsBySegment` + `AssignFromCSV`.
- `cmd/hayabusa/main.go`: new `-segment` flag.
- No new dependencies. Builds on the `contact-storage` capability (#1).

## Scope note

This change delivers the segment *data model, assignment, and targeted read*.
It does **not** add a UI or REST API for segment management — that arrives with
the campaigns change (#3), which is what makes segments end-to-end useful
(targeting only matters once a campaign selects a segment). The `AssignFromCSV`
helper is a deliberate stopgap until then.
