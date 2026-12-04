## Why

Contacts (#1) and segments (#2) exist, but there is still only one undifferentiated
send: every run mails the whole list with the same hardcoded template. A
*campaign* is the unit that ties a target audience (segment), a message
(template), and delivery state together — and it is the concept that makes
segments and templates actually useful. This change introduces campaigns plus
the dispatch log that records per-recipient delivery state (the foundation
retries and scheduling will build on).

Because a campaign references a template via foreign key, the `templates`
capability (improvement #5's data model + dynamic rendering) is established
here as a prerequisite. This matches `IMPROVEMENTS.md` Phase 2, which groups
"templates and campaigns tables" together.

## What Changes

- Add three tables to the schema:
  - `templates` (`id` UUID PK, `name` UNIQUE, `subject_template`,
    `body_html`, timestamps)
  - `campaigns` (`id` UUID PK, `name`, `subject`, `template_id` → `templates`
    `ON DELETE SET NULL`, `segment_id` → `segments` `ON DELETE SET NULL`,
    `status` `CHECK`, `scheduled_at`, timestamps)
  - `campaign_dispatches` (`id` UUID PK, `campaign_id` → `campaigns`
    `ON DELETE CASCADE`, `contact_id` → `contacts` `ON DELETE CASCADE`,
    `status` `CHECK`, `retry_count`, `error_message`, `sent_at`, timestamps,
    `UNIQUE(campaign_id, contact_id)`)
- Add `template.ExecuteString(bodyHTML, recipient)` to render a template from a
  string instead of a file (the dynamic rendering from improvement #5).
- Add `TemplateRepository` (`CreateTemplate`, `GetTemplate`, `ListTemplates`).
- Add `CampaignRepository` (`CreateCampaign`, `GetCampaign`, `ListCampaigns`,
  `PopulateDispatches`, `SetDispatchStatus`, `SetCampaignStatus`).
- Extract `consumer.SendEmail(recipient, subject, body)` so both the existing
  worker pool and the campaign runner share one SMTP path (no behavior change).
- Add `internal/campaign.Run` orchestration: load campaign + template + segment
  contacts, populate `PENDING` dispatches, render + send each, record
  `SENT`/`FAILED`, and set the campaign `COMPLETED`/`FAILED`.
- Add a `-campaign <name>` flag to `main`: when set, run that campaign; otherwise
  existing behavior (all contacts, disk template) is unchanged.

## Capabilities

### New Capabilities
- `email-templates`: Store email templates (subject + HTML body) in the database
  and render them dynamically from strings (improvement #5 core).
- `campaigns`: Create campaigns that target a segment with a template, and track
  per-recipient delivery via a dispatch log (improvement #3).

### Modified Capabilities
<!-- none — contact-storage / contact-segments requirements unchanged -->

## Impact

- `internal/db`: three new tables (FKs + CHECK constraints).
- `internal/template`: new `ExecuteString`.
- `internal/repository`: new `TemplateRepository` and `CampaignRepository` types.
- `internal/consumer`: extracted `SendEmail`; `EmailWorker` now calls it.
- `internal/campaign` (new): `Run` orchestration.
- `cmd/hayabusa/main.go`: new `-campaign` flag.
- No new dependencies.

## Deliberately deferred (separate changes)

- **#4 Retries/backoff**: the dispatch log has `status`/`retry_count` columns
  ready; the retry loop and `SKIP LOCKED` queue are a follow-up.
- **#6 Scheduler**: a background daemon that flips `SCHEDULED`→`SENDING` and calls
  `Run`; deferred until the dispatch/retry model is settled.
- **#5 management UI/API**: only the template *data model + rendering* lands here;
  full template management moves to the REST/frontend change (#7).
- **Dynamic `subject_template`**: stored but rendered as a plain string for now
  (no templating of the subject yet).
