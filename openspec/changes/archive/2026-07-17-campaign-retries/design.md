## Context

Campaign delivery (#3) records each recipient's outcome but never retries. The
dispatch log's `retry_count`/`error_message`/`sent_at` columns are unused.
Transient SMTP failures (5xx, network, rate limits) should be retried, not
abandoned. We extend `campaign.Run` — the only path that has a dispatch log — to
retry recoverable failures with backoff.

Constraint: the driver is `modernc.org/sqlite`, which has no `SKIP LOCKED` and
serializes writes. The plan's "workers poll PENDING with row locks" model does
not apply here. `Run` is already a sequential single pass, so a retry loop in
the same process is the natural fit.

## Goals / Non-Goals

**Goals:**
- Classify send errors as retryable (transient) vs permanent.
- Retry retryable failures up to `MaxRetries` with exponential backoff + jitter.
- Record final outcome per recipient and final campaign status correctly.

**Non-Goals:**
- No concurrent DB-locked worker queue / `SKIP LOCKED` (needs Postgres; #6).
- No retry on the legacy all-contacts `EmailWorker` path (no dispatch log).
- No new `RETRY` status — schema `CHECK` allows only `PENDING`/`SENT`/`FAILED`;
  `retry_count` tracks attempts instead.

## Decisions

- **Retry inside `Run`, sequentially.** No new goroutines, no locking. The loop
  terminates because every retryable failure increments `retry_count` until it
  exceeds `MaxRetries` and flips to `FAILED`. Bounded by construction.
- **`RetryableDispatchContacts(campaignID, max)`** queries
  `status='PENDING' AND retry_count < max`. This is the loop's work set each
  round; it naturally shrinks as attempts are consumed.
- **`MarkRetry` does the flip atomically**: one `UPDATE` increments
  `retry_count` and sets `status = FAILED` when `retry_count+1 >= max`, else
  leaves it `PENDING`. No read-modify-write race within a single connection.
- **Permanent vs retryable classification** (`isRetryable`):
  - `*smtp.SMTPError` with `Code >= 500` → retryable (5xx / rate limit).
  - `net.Error` (timeout) or "connection refused"/"i/o timeout" → retryable.
  - 4xx (`Code < 500`) or any other error → permanent (bad address, auth) →
    `FAILED` immediately, no retry.
  Conservative: only clear transient signals are retried; unknown errors are
  treated as permanent rather than looping forever.
- **Backoff**: `Delay = BaseBackoff × 2^(attempt-1) + jitter(0..BaseBackoff)`.
  `BaseBackoff` and `MaxRetries` are package vars (defaults 1s / 3) so tests set
  `BaseBackoff = 0` to avoid sleeping.
- **Final status from outcomes, not mid-loop tracking**: after the loop,
  `CampaignHasFailures` decides `COMPLETED` (no failures) vs `FAILED` (any
  failure). Cleaner than mutating a flag during iteration.

## Risks / Trade-offs

- [Loop never terminates] → impossible: each round either empties the
  retryable set (success/permanent) or increments `retry_count` past `max`
  (→FAILED, dropped from next query). Bounded by `MaxRetries`.
- [Tests sleep] → `BaseBackoff` overridable; set to 0 in tests.
- [Misclassified permanent error → lost email] → acceptable; retryable set is
  deliberately narrow. Can widen later without schema change.
- [Campaign partially failed but "COMPLETED"] → prevented: any `FAILED`
  dispatch forces campaign `FAILED`.

## Migration Plan

No schema or migration change — the required columns already exist from #3.
Rollback = revert the code; data model unchanged.
