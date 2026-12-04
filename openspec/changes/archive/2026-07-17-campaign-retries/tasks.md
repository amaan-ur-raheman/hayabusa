## 1. Repository

- [x] 1.1 Add `RetryableDispatchContacts(campaignID, maxRetries int)` returning
      `PENDING` dispatches with `retry_count < maxRetries`
- [x] 1.2 Add `MarkRetry(campaignID, contactID, maxRetries int, errMsg string)`
      — increment `retry_count`; flip to `FAILED` when `retry_count+1 >= max`,
      else keep `PENDING`
- [x] 1.3 Add `CampaignHasFailures(campaignID string) (bool, error)`

## 2. Retry classification

- [x] 2.1 Add `isRetryable(err error) bool` in `internal/campaign`: retryable =
      `*textproto.Error` code ≥ 500, `net.Error` timeout, or
      connection-refused/timeout; otherwise permanent

## 3. Run retry loop

- [x] 3.1 Enhance `campaign.Run`: after the initial pass, loop over
      `RetryableDispatchContacts` up to `MaxRetries`, sleeping
      `backoff(attempt)` between rounds; on success → `SENT`, on permanent
      failure → `FAILED`, on retryable failure → `MarkRetry`; set final campaign
      status via `CampaignHasFailures`

## 4. Config

- [x] 4.1 Expose `MaxRetries` (default 3) and `BaseBackoff` (default 1s) as
      package vars in `internal/campaign`

## 5. Verification

- [x] 5.1 Tests: repo `RetryableDispatchContacts`/`MarkRetry`/`CampaignHasFailures`;
      `isRetryable` classification; `Run` retries a retryable error up to max
      then `FAILED`; `Run` succeeds on a later attempt; permanent failure not
      retried
- [x] 5.2 Run `go build ./...` and `go test ./...` to confirm green
