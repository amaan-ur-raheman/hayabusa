## 1. Database Foundation

- [x] 1.1 Add `modernc.org/sqlite` to `go.mod` (`go get modernc.org/sqlite`)
- [x] 1.2 Create `internal/db` package: open SQLite file, register driver, run
      `CREATE TABLE IF NOT EXISTS contacts (...)` at startup, expose `*sql.DB`

## 2. Repository

- [x] 2.1 Create `internal/repository` with `ContactRepository` wrapping `*sql.DB`
- [x] 2.2 Implement single-row insert with UUID id and `created_at`/`updated_at`
- [x] 2.3 Implement bulk CSV import in one transaction; skip duplicate emails,
      count skips, roll back on malformed row
- [x] 2.4 Implement `List` (scan all contacts) and `GetByEmail` (not-found error)

## 3. Producer Refactor

- [x] 3.1 Replace `producer.LoadRecipients(filepath, ch)` CSV read with a
      DB-backed loader that streams `contacts` rows into `chan types.Recipient`
- [x] 3.2 Add a CSV-import entry point (e.g. `producer.ImportCSV`) used by main
      to populate the DB before delivery

## 4. Wiring & Verification

- [x] 4.1 Update `cmd/hayabusa/main.go` to open the DB, run import, then start
      the producer→consumer pipeline
- [x] 4.2 Add a unit test for `ContactRepository` import (duplicate + invalid
      row scenarios) using an in-memory or temp DB
- [x] 4.3 Run `go build ./...` and `go test ./...` to confirm green
