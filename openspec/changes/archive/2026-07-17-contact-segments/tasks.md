## 1. Database Foundation

- [x] 1.1 Enable SQLite foreign keys in `internal/db` via the DSN pragma
      (`?_pragma=foreign_keys(1)`) so `ON DELETE CASCADE` works on pooled connections
- [x] 1.2 Add `segments` and `contact_segments` tables (with FKs + index) to the
      `CREATE TABLE IF NOT EXISTS` schema in `internal/db`

## 2. Repository

- [x] 2.1 Add a `Segment` type and `CreateSegment(name, description)` (reject duplicate name)
- [x] 2.2 Add `GetSegmentByName(name)` and `ListSegments()`
- [x] 2.3 Add `AssignContact(segmentID, contactID)` (idempotent, INSERT OR IGNORE)
- [x] 2.4 Add `ContactsInSegment(segmentID)` returning `[]types.Recipient`

## 3. Producer

- [x] 3.1 Add `LoadRecipientsBySegment(repo, segmentID, ch)` joining
      `contacts` ↔ `contact_segments` and streaming only that segment
- [x] 3.2 Add `AssignFromCSV(repo, segmentName, csvPath)` — create segment if
      absent, assign each contact by email (abort on unknown email)

## 4. Wiring

- [x] 4.1 Add a `-segment <name>` flag to `cmd/hayabusa/main.go`; when set,
      resolve the segment and use `LoadRecipientsBySegment`, else existing behavior

## 5. Verification

- [x] 5.1 Add repository tests: segment create/duplicate, assign/idempotent,
      unknown-contact error, cascade on delete, list, ContactsInSegment
- [x] 5.2 Run `go build ./...` and `go test ./...` to confirm green
