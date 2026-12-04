## 1. Database

- [x] 1.1 Add `templates`, `campaigns`, `campaign_dispatches` tables to the schema
      in `internal/db` (FKs: template_id/segment_id `ON DELETE SET NULL`;
      campaign_id/contact_id `ON DELETE CASCADE`; `CHECK` constraints on status;
      `UNIQUE(campaign_id, contact_id)`)

## 2. Template rendering (#5 core)

- [x] 2.1 Add `template.ExecuteString(bodyHTML string, r types.Recipient) (string, error)`

## 3. Template repository

- [x] 3.1 Add `TemplateRepository` type with `CreateTemplate`, `GetTemplate`, `ListTemplates`

## 4. Campaign repository

- [x] 4.1 Add `CampaignRepository` type with `CreateCampaign`, `GetCampaign`, `ListCampaigns`
- [x] 4.2 Add `PopulateDispatches(campaignID)` — insert `PENDING` rows for each
      contact in the campaign's segment (`INSERT OR IGNORE`)
- [x] 4.3 Add `SetDispatchStatus(campaignID, contactID, status, errMsg, sentAt)`
      and `SetCampaignStatus(campaignID, status)`

## 5. Send refactor

- [x] 5.1 Extract `consumer.SendEmail(recipient, subject, body string) error`
      (validate + SMTP send; strip CRLF from subject); have `EmailWorker` call it

## 6. Campaign orchestration

- [x] 6.1 Add `internal/campaign` package with `Run(repos, campaignID, sender)`:
      load campaign + template + segment contacts, populate dispatches, render
      each via `ExecuteString`, send via `sender`, record SENT/FAILED, set
      campaign COMPLETED/FAILED

## 7. Wiring

- [x] 7.1 Add `-campaign <name>` flag to `main`: when set, resolve and `Run` the
      campaign; default (all contacts, disk template) unchanged

## 8. Verification

- [x] 8.1 Add tests: template repo (create/duplicate), campaign repo
      (create/populate idempotent/status), `campaign.Run` with a fake sender
      asserting SENT/FAILED dispatch rows
- [x] 8.2 Run `go build ./...` and `go test ./...` to confirm green
