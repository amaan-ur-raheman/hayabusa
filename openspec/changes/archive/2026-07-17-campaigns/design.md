## Context

We have durable contacts and segments. There is no concept of a *campaign* — a
named, targetable, stateful send. The producer either mails everyone or a
segment, always with the same disk template, and has no record of per-recipient
outcome. This change adds campaigns + a dispatch log and makes templates
database-backed (required by the campaign→template FK).

Key model shift: a campaign run now *records state* (who was attempted, what
happened) rather than fire-and-forget. This is the seam #4 (retries) and #6
(scheduler) hook into.

## Goals / Non-Goals

**Goals:**
- Persist templates, campaigns, and per-recipient dispatches.
- Render email bodies from a DB template string.
- Run a campaign end-to-end: target the segment, send via the existing SMTP
  path, and record SENT/FAILED per recipient.

**Non-Goals:**
- No retry/backoff loop, no `SKIP LOCKED` queue (#4).
- No scheduler daemon (#6).
- No REST API or frontend (#7); only a CLI `-campaign` flag.
- No subject templating beyond storing the literal subject.

## Decisions

- **Two repository types in one package** (`TemplateRepository`,
  `CampaignRepository`) rather than renaming `ContactRepository`. Avoids churn
  across producer/main and avoids an interface-with-one-impl. They share
  `*sql.DB`.
- **Campaigns FK `template_id`/`segment_id` with `ON DELETE SET NULL`**: deleting
  a template or segment orphans the campaign but keeps its history, rather than
  cascading away delivery records. `campaign_dispatches` uses `ON DELETE
  CASCADE` both ways so deleting a campaign or contact scrubs its rows.
- **`UNIQUE(campaign_id, contact_id)` + `INSERT OR IGNORE`** in
  `PopulateDispatches`: re-running a campaign is idempotent and never duplicates
  a recipient's dispatch row.
- **Extract `consumer.SendEmail(recipient, subject, body)`**: the existing
  `EmailWorker` already builds the body, validates, and calls `smtp.SendMail`.
  We lift that into a shared, testable function used by both the worker pool and
  `campaign.Run`. Subject is passed in (campaigns need a custom subject) and is
  stripped of CR/LF to prevent header injection (consistent with the existing
  email-injection guard).
- **`campaign.Run` takes a `Sender` func** (`func(types.Recipient, subject, body
  string) error`) so tests can inject a fake sender and assert dispatch rows
  without a real SMTP server.
- **Keep `main`'s default path unchanged**: with no `-campaign` flag it still
  imports CSV and mails all contacts via the disk template. The campaign path is
  additive.

## Risks / Trade-offs

- [Concurrent campaign runs] → two `Run` calls for the same campaign could double
  send. Mitigation: this change doesn't guard against it; #4/#6 will serialize
  via status transitions (SENDING). Acceptable for now (manual invocation).
- [Segment deleted mid-run] → `PopulateDispatches` snapshots contacts up front;
  later FK `SET NULL` on campaigns doesn't affect already-created dispatches.
- [Subject injection] → CRLF stripped in `SendEmail`.
- [Large segments] → `Run` sends sequentially in this change; parallelism is a
  later optimization once the retry model exists.

## Migration Plan

All three tables added with `CREATE TABLE IF NOT EXISTS`; existing contacts/
segments data untouched. Rollback = drop the three new tables. No migration
tooling (same approach as #1/#2).
