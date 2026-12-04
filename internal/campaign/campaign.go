package campaign

import (
	"errors"
	"math/rand"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"time"

	emailtemplate "github.com/amaan-ur-rahemen/hayabusa/internal/template"
	"github.com/amaan-ur-rahemen/hayabusa/internal/repository"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

// Retry-loop configuration. Overridable in tests (e.g. BaseBackoff = 0).
var (
	MaxRetries  = 3
	BaseBackoff = 1 * time.Second
	Workers     = 5 // concurrent SMTP senders per round
)

// sendResult is one worker's outcome, written to the DB by a single goroutine
// so SQLite never sees concurrent writes.
type sendResult struct {
	contactID string
	sendErr   error
	renderErr error
}

// Sender transmits a rendered email. Injected so tests can fake SMTP.
type Sender func(recipient types.Recipient, subject, body string) error

// Repos bundles the repositories Run needs.
type Repos struct {
	Campaigns *repository.CampaignRepository
	Templates *repository.TemplateRepository
}

// Run executes a campaign with retry-on-transient-failure. It populates the
// dispatch log, sends each recipient (rendering from the campaign template),
// and retries retryable failures with exponential backoff + jitter up to
// MaxRetries. Final campaign status is COMPLETED only if no dispatch failed.
func Run(repos Repos, campaignID string, sender Sender) error {
	c, err := repos.Campaigns.GetCampaign(campaignID)
	if err != nil {
		return err
	}

	tmpl, err := repos.Templates.GetTemplate(c.TemplateID)
	if err != nil {
		return err
	}

	if err := repos.Campaigns.PopulateDispatches(campaignID); err != nil {
		return err
	}

	round := 0
	for {
		targets, err := repos.Campaigns.RetryableDispatchContacts(campaignID, MaxRetries)
		if err != nil {
			return err
		}
		if len(targets) == 0 {
			break
		}
		if round > 0 {
			time.Sleep(backoff(round))
		}
		// Workers render and send concurrently; this goroutine records results.
		jobs := make(chan int)
		results := make(chan sendResult)
		var wg sync.WaitGroup
		for range max(1, Workers) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					t := targets[i]
					body, err := emailtemplate.ExecuteString(tmpl.BodyHTML, t.Recipient)
					if err != nil {
						results <- sendResult{contactID: t.ContactID, renderErr: err}
						continue
					}
					results <- sendResult{contactID: t.ContactID, sendErr: sender(t.Recipient, c.Subject, body)}
				}
			}()
		}
		go func() {
			for i := range targets {
				jobs <- i
			}
			close(jobs)
			wg.Wait()
			close(results)
		}()

		for r := range results {
			switch {
			case r.renderErr != nil:
				_ = repos.Campaigns.SetDispatchStatus(campaignID, r.contactID, "FAILED", r.renderErr.Error(), nil)
			case r.sendErr == nil:
				now := time.Now()
				_ = repos.Campaigns.SetDispatchStatus(campaignID, r.contactID, "SENT", "", &now)
			case isRetryable(r.sendErr):
				_ = repos.Campaigns.MarkRetry(campaignID, r.contactID, MaxRetries, r.sendErr.Error())
			default:
				_ = repos.Campaigns.SetDispatchStatus(campaignID, r.contactID, "FAILED", r.sendErr.Error(), nil)
			}
		}
		round++
	}

	hasFailures, err := repos.Campaigns.CampaignHasFailures(campaignID)
	if err != nil {
		return err
	}
	status := "COMPLETED"
	if hasFailures {
		status = "FAILED"
	}
	return repos.Campaigns.SetCampaignStatus(campaignID, status)
}

// isRetryable reports whether a send error is transient and worth retrying.
func isRetryable(err error) bool {
	var tpErr *textproto.Error
	if errors.As(err, &tpErr) {
		// SMTP 4xx (e.g. 421 rate limit, 450 mailbox busy) is transient; 5xx is permanent.
		return tpErr.Code >= 400 && tpErr.Code < 500
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true // timeout / transient
	}
	msg := err.Error()
	if strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "timeout") {
		return true
	}
	return false
}

// backoff returns BaseBackoff * 2^(attempt-1) + jitter in [0, BaseBackoff).
// Returns 0 when backoff is disabled (BaseBackoff <= 0).
func backoff(attempt int) time.Duration {
	if BaseBackoff <= 0 {
		return 0
	}
	exp := BaseBackoff * time.Duration(1<<uint(attempt-1))
	jitter := time.Duration(rand.Int63n(int64(BaseBackoff)))
	return exp + jitter
}
