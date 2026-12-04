package campaign

import (
	"errors"
	"net"
	"net/textproto"
	"testing"

	"github.com/amaan-ur-rahemen/hayabusa/internal/repository"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"smtp 421 rate limit", &textproto.Error{Code: 421, Msg: "try again later"}, true},
		{"smtp 450 mailbox busy", &textproto.Error{Code: 450, Msg: "mailbox busy"}, true},
		{"smtp 550 no such user", &textproto.Error{Code: 550, Msg: "no such user"}, false},
		{"smtp 554 rejected", &textproto.Error{Code: 554, Msg: "rejected"}, false},
		{"connection refused", errors.New("dial tcp: connection refused"), true},
		{"random", errors.New("kablooey"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRetryable(tc.err); got != tc.want {
				t.Errorf("isRetryable(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
	// net.Error (timeout) is retryable.
	var ne net.Error = &net.DNSError{IsTimeout: true}
	if !isRetryable(ne) {
		t.Error("net.Error timeout should be retryable")
	}
}

func TestRun_RetriesThenFails(t *testing.T) {
	conn := testDB(t)
	crepo := repository.New(conn)
	trepo := repository.NewTemplateRepository(conn)
	cr := repository.NewCampaignRepository(conn)
	seedCampaign(t, crepo, trepo, cr)

	BaseBackoff = 0 // no sleeps
	var calls int
	sender := func(rcp types.Recipient, subject, body string) error {
		calls++
		return errors.New("connection refused")
	}

	camp := mustCampaign(t, cr, "C1")
	if err := Run(Repos{Campaigns: cr, Templates: trepo}, camp.ID, sender); err != nil {
		t.Fatalf("run: %v", err)
	}
	if calls != MaxRetries {
		t.Errorf("expected %d send attempts, got %d", MaxRetries, calls)
	}
	if st, _, _ := cr.DispatchStatus(camp.ID, mustContactID(t, crepo, "al@example.com")); st != "FAILED" {
		t.Errorf("expected FAILED, got %s", st)
	}
	if got, _ := cr.GetCampaign(camp.ID); got.Status != "FAILED" {
		t.Errorf("expected campaign FAILED, got %s", got.Status)
	}
}

func TestRun_SucceedsOnRetry(t *testing.T) {
	conn := testDB(t)
	crepo := repository.New(conn)
	trepo := repository.NewTemplateRepository(conn)
	cr := repository.NewCampaignRepository(conn)
	seedCampaign(t, crepo, trepo, cr)

	BaseBackoff = 0
	var calls int
	sender := func(rcp types.Recipient, subject, body string) error {
		calls++
		if calls < 3 {
			return errors.New("connection refused")
		}
		return nil
	}

	camp := mustCampaign(t, cr, "C1")
	if err := Run(Repos{Campaigns: cr, Templates: trepo}, camp.ID, sender); err != nil {
		t.Fatalf("run: %v", err)
	}
	if calls != 3 {
		t.Errorf("expected 3 send attempts, got %d", calls)
	}
	if st, _, _ := cr.DispatchStatus(camp.ID, mustContactID(t, crepo, "al@example.com")); st != "SENT" {
		t.Errorf("expected SENT, got %s", st)
	}
	if got, _ := cr.GetCampaign(camp.ID); got.Status != "COMPLETED" {
		t.Errorf("expected campaign COMPLETED, got %s", got.Status)
	}
}

func TestRun_PermanentFailureNotRetried(t *testing.T) {
	conn := testDB(t)
	crepo := repository.New(conn)
	trepo := repository.NewTemplateRepository(conn)
	cr := repository.NewCampaignRepository(conn)
	seedCampaign(t, crepo, trepo, cr)

	BaseBackoff = 0
	var calls int
	sender := func(rcp types.Recipient, subject, body string) error {
		calls++
		return &textproto.Error{Code: 550, Msg: "no such user"}
	}

	camp := mustCampaign(t, cr, "C1")
	if err := Run(Repos{Campaigns: cr, Templates: trepo}, camp.ID, sender); err != nil {
		t.Fatalf("run: %v", err)
	}
	if calls != 1 {
		t.Errorf("expected 1 send attempt (no retry), got %d", calls)
	}
	if st, _, _ := cr.DispatchStatus(camp.ID, mustContactID(t, crepo, "al@example.com")); st != "FAILED" {
		t.Errorf("expected FAILED, got %s", st)
	}
}

// --- shared test helpers ---

func seedCampaign(t *testing.T, crepo *repository.ContactRepository, trepo *repository.TemplateRepository, cr *repository.CampaignRepository) {
	t.Helper()
	_ = crepo.Insert(repository.Contact{Name: "Al", Email: "al@example.com"})
	cAl, _ := crepo.GetByEmail("al@example.com")
	seg, _ := crepo.CreateSegment("News", "")
	_ = crepo.AssignContact(seg.ID, cAl.ID)
	tmpl, _ := trepo.CreateTemplate("T", "Subj", "<p>Hi {{.Name}}</p>")
	_, _ = cr.CreateCampaign("C1", "Hello", tmpl.ID, seg.ID, nil)
}

func mustCampaign(t *testing.T, cr *repository.CampaignRepository, name string) repository.Campaign {
	t.Helper()
	c, err := cr.GetCampaignByName(name)
	if err != nil {
		t.Fatalf("get campaign: %v", err)
	}
	return c
}

func mustContactID(t *testing.T, crepo *repository.ContactRepository, email string) string {
	t.Helper()
	c, err := crepo.GetByEmail(email)
	if err != nil {
		t.Fatalf("get contact: %v", err)
	}
	return c.ID
}
