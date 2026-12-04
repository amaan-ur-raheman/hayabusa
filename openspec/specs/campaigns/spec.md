# campaigns

## Purpose

Create campaigns that target a segment with a template and track per-recipient
delivery via a dispatch log. This is the unit that makes segments and templates
useful, and the foundation that retries (#4) and scheduling (#6) build on.

## ADDED Requirements

### Requirement: Campaigns persisted
The system SHALL store campaigns in a `campaigns` table with columns `id` (UUID
primary key), `name` (text, not null), `subject` (text, not null),
`template_id` (UUID referencing `templates(id)` on delete set null), `segment_id`
(UUID referencing `segments(id)` on delete set null), `status` (text, `CHECK`
in `DRAFT`, `SCHEDULED`, `SENDING`, `COMPLETED`, `FAILED`), `scheduled_at`
(timestamp), `created_at` (timestamp), and `updated_at` (timestamp).

#### Scenario: Campaign created
- **WHEN** a campaign is created with a name, subject, template, and segment
- **THEN** it is stored with status `DRAFT` and a generated UUID

#### Scenario: Deleting a template orphans the campaign
- **WHEN** the template a campaign references is deleted
- **THEN** the campaign's `template_id` becomes null but the campaign remains

### Requirement: Dispatch log persisted
The system SHALL record per-recipient delivery for a campaign in a
`campaign_dispatches` table with columns `id` (UUID primary key), `campaign_id`
(references `campaigns(id)` on delete cascade), `contact_id` (references
`contacts(id)` on delete cascade), `status` (text, `CHECK` in `PENDING`, `SENT`,
`FAILED`), `retry_count` (integer default 0), `error_message` (text),
`sent_at` (timestamp), `created_at` (timestamp), `updated_at` (timestamp), and a
`UNIQUE(campaign_id, contact_id)` constraint.

#### Scenario: Deleting a campaign cascades
- **WHEN** a campaign with dispatch rows is deleted
- **THEN** its `campaign_dispatches` rows are removed

### Requirement: Populate campaign dispatches
The system SHALL, for a campaign's segment, insert a `PENDING` dispatch row for
each contact, skipping any already present.

#### Scenario: Populate from segment
- **WHEN** a campaign targets a segment with K contacts and has no dispatches yet
- **THEN** K `PENDING` dispatch rows are created

#### Scenario: Re-populate is idempotent
- **WHEN** dispatches are populated again for the same campaign
- **THEN** no duplicate dispatch rows are created

### Requirement: Run a campaign
The system SHALL be able to execute a campaign: populate its dispatches, render
each recipient's email from the campaign's template, send it, and record the
outcome.

#### Scenario: Successful send
- **WHEN** a campaign runs and a recipient's email is sent successfully
- **THEN** that recipient's dispatch status becomes `SENT` with `sent_at` set and
  the campaign status becomes `COMPLETED`

#### Scenario: Failed send recorded
- **WHEN** a campaign runs and a recipient's email fails to send
- **THEN** that recipient's dispatch status becomes `FAILED` with the error
  message recorded, and the campaign status becomes `FAILED`

### Requirement: Trigger campaign from CLI
The system SHALL support running a named campaign via a `-campaign <name>` flag
without changing the default (mail-all) behavior when the flag is omitted.

#### Scenario: Run via flag
- **WHEN** the binary is invoked with `-campaign "Promo"`
- **THEN** the campaign named "Promo" is executed

#### Scenario: Default unchanged
- **WHEN** the binary is invoked without `-campaign`
- **THEN** all contacts are delivered using the existing disk template

### Requirement: Retry failed dispatches
The system SHALL retry dispatches that fail with a transient (network or SMTP
5xx/rate-limit) error, up to a maximum number of attempts, rather than
abandoning them as failed on the first error.

#### Scenario: Retryable failure is retried
- **WHEN** a dispatch fails with a retryable error and attempts remain
- **THEN** its `retry_count` increments and it remains `PENDING` for another attempt

#### Scenario: Max retries exceeded
- **WHEN** a dispatch has failed retryable attempts up to the maximum
- **THEN** its status becomes `FAILED`

#### Scenario: Permanent failure is not retried
- **WHEN** a dispatch fails with a non-retryable error (e.g. SMTP 4xx)
- **THEN** its status becomes `FAILED` without further attempts

### Requirement: Exponential backoff with jitter
The system SHALL wait between retry attempts using exponential backoff with
jitter, where `Delay = BaseDelay × 2^(attempt-1) + jitter` and jitter is a
random value in `[0, BaseDelay)`.

#### Scenario: Backoff grows between attempts
- **WHEN** a retryable dispatch is retried
- **THEN** the wait before the next attempt grows exponentially with a random
  jitter added
