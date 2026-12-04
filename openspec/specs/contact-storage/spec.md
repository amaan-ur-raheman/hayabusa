# contact-storage

## Purpose

Durable SQLite storage for contacts, a repository abstraction for read/write,
and CSV-to-DB import. This is the foundational capability that later
improvements (segments, campaigns, retries, scheduling) build on.

## ADDED Requirements

### Requirement: Contacts persisted in SQLite
The system SHALL store contacts in a SQLite `contacts` table with columns
`id` (UUID primary key), `name` (text), `email` (text, unique, not null),
`created_at` (timestamp), and `updated_at` (timestamp).

#### Scenario: Database initialized
- **WHEN** the application starts
- **THEN** the `contacts` table exists (created if absent) and the database
  file is opened via `modernc.org/sqlite`

### Requirement: Bulk import from CSV
The system SHALL import contacts from a CSV file (name, email header row) into
the `contacts` table inside a single database transaction.

#### Scenario: Successful import
- **WHEN** a CSV with valid, non-duplicate rows is imported
- **THEN** each row is inserted as a contact and the transaction is committed

#### Scenario: Duplicate email skipped
- **WHEN** the CSV contains a row whose email already exists in `contacts`
- **THEN** that row is skipped without aborting the import, and the number of
  skipped rows is reported

#### Scenario: Invalid row aborts transaction
- **WHEN** the CSV contains a row with a malformed email or missing field
- **THEN** the entire import transaction is rolled back and an error is returned

### Requirement: Contacts loaded for delivery
The producer SHALL load recipients from the `contacts` table and stream them
into the existing `chan types.Recipient` consumed by the worker pool.

#### Scenario: Loading from database
- **WHEN** the pipeline starts and the `contacts` table has N rows
- **THEN** exactly N `types.Recipient` values are emitted on the channel and the
  channel is closed when exhausted

### Requirement: Lookup contact by email
The repository SHALL support retrieving a single contact by email address.

#### Scenario: Existing email
- **WHEN** a contact with email `x@example.com` exists
- **THEN** the repository returns that contact

#### Scenario: Unknown email
- **WHEN** no contact has email `missing@example.com`
- **THEN** the repository returns a not-found error
