## Why

Today a campaign send is fire-and-forget: if `smtp.SendMail` fails, the
recipient is marked `FAILED` and never retried. Transient failures (network
blips, SMTP 5xx, rate limits) are common and recoverable, so a single failure
should not be the end of the line. The `campaign_dispatches` table already has
`retry_count`, `error_message`, and `sent_at` columns waiting for exactly this.
This change adds retry-with-backoff to campaign delivery.

## What Changes

- Add repository methods to the `CampaignRepository`:
  - `RetryableDispatchContacts(campaignID, maxRetries)` — returns `PENDING`
    dispatches whose `retry_count` is still below the limit.
  - `MarkRetry(campaignID, contactID, maxRetries, errMsg)` — increments
    `retry_count`; flips the dispatch to `FAILED` once the limit is reached,
    otherwise keeps it `PENDING` for another attempt.
  - `CampaignHasFailures(campaignID)` — true if any dispatch ended `FAILED`.
- Add an `isRetryable(err)` classifier in the `campaign` package: retryable =
  `*smtp.SMTPError` with code ≥ 500, a `net.Error` timeout, or a
  connection-refused/timeout error; everything else (e.g. 4xx) is permanent.
- Enhance `campaign.Run` with an in-process retry loop: after the initial send
  pass, it keeps re-sending `PENDING` (retryable) dispatches with exponential
  backoff + jitter (`Delay = BaseDelay × 2^attempt + jitter`), up to
  `MaxRetries`. Permanent failures are recorded `FAILED` immediately; exhausted
  retries become `FAILED`; successes become `SENT`. Final campaign status is
  `COMPLETED` only if no dispatch failed.
- Expose `MaxRetries` (default 3) and `BaseBackoff` (default 1s) as package
  vars so tests can disable sleeps.

## Capabilities

### New Capabilities
<!-- none — retries extend the existing `campaigns` capability -->

### Modified Capabilities
- `campaigns`: adds retry behavior to "Run a campaign" (and new requirements
  for retrying failed dispatches and exponential backoff).

## Impact

- `internal/repository`: three new `CampaignRepository` methods.
- `internal/campaign`: `isRetryable` classifier + retry loop inside `Run`.
- No schema change (columns already exist). No new dependencies.
- The legacy all-contacts `EmailWorker` path remains fire-and-forget (it has no
  dispatch log); retries are a campaign-only feature.

## Key constraint (SQLite)

The `IMPROVEMENTS.md` plan mentions `FOR UPDATE SKIP LOCKED` for a concurrent
DB-backed queue. `modernc.org/sqlite` (our pure-Go driver) does **not** support
`SKIP LOCKED`. The current `Run` is already a single sequential pass, so an
in-process retry loop is the minimal coherent design and needs no locking. A
concurrent worker-pool queue is deferred to #6 (scheduler), where a Postgres
backend could use `SKIP LOCKED`. This is documented, not silently skipped.
