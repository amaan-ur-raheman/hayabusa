## ADDED Requirements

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
