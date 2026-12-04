# contact-segments

## Purpose

Group contacts into named segments for targeted delivery. Defines the `segments`
table, the `contact_segments` membership junction with cascade deletion, and the
repository/loader support to target a segment. This is the targeting primitive
that later improvements (campaigns, scheduling) build on.

## ADDED Requirements

### Requirement: Segments persisted
The system SHALL store segments in a `segments` table with columns `id` (UUID
primary key), `name` (text, unique, not null), `description` (text),
`created_at` (timestamp), and `updated_at` (timestamp).

#### Scenario: Segment created
- **WHEN** a segment with a new name is created
- **THEN** it is stored with a generated UUID and timestamps

#### Scenario: Duplicate segment name rejected
- **WHEN** a segment with a name that already exists is created
- **THEN** an error is returned and no duplicate row is stored

### Requirement: Contact membership in segments
The system SHALL record contact membership in a `contact_segments` junction
table with columns `contact_id` and `segment_id` (composite primary key) and
foreign keys to `contacts` and `segments` with `ON DELETE CASCADE`.

#### Scenario: Assigning a contact
- **WHEN** an existing contact is assigned to an existing segment
- **THEN** a membership row is created

#### Scenario: Re-assigning is idempotent
- **WHEN** a contact already in a segment is assigned again
- **THEN** no error occurs and no duplicate membership is created

#### Scenario: Assigning unknown contact fails
- **WHEN** a contact with an unknown email is assigned to a segment
- **THEN** an error is returned

#### Scenario: Deleting a contact cascades
- **WHEN** a contact with segment memberships is deleted
- **THEN** its `contact_segments` rows are removed

#### Scenario: Deleting a segment cascades
- **WHEN** a segment with memberships is deleted
- **THEN** its `contact_segments` rows are removed

### Requirement: List and lookup segments
The repository SHALL list all segments and look up a segment by name.

#### Scenario: Listing segments
- **WHEN** segments exist
- **THEN** `ListSegments` returns all of them

#### Scenario: Lookup by name
- **WHEN** a segment named "Beta Testers" exists
- **THEN** `GetSegmentByName` returns that segment

### Requirement: Load recipients by segment
The producer SHALL be able to stream only the contacts belonging to a given
segment into the `chan types.Recipient` consumed by the worker pool.

#### Scenario: Segment delivery
- **WHEN** a segment contains M contacts and delivery is targeted at that segment
- **THEN** exactly M `types.Recipient` values are emitted and the channel is
  closed when exhausted

#### Scenario: Empty segment
- **WHEN** a segment contains no contacts
- **THEN** the channel is closed immediately with zero recipients emitted

### Requirement: Assign contacts to a segment from CSV
The system SHALL provide a path to assign contacts to a segment from a
name,email CSV, creating the segment if it does not yet exist.

#### Scenario: Assign via CSV
- **WHEN** a CSV of existing contacts is assigned to a segment name
- **THEN** the segment exists (created if needed) and each listed contact is a member
