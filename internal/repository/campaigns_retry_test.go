package repository

import (
	"testing"
)

func TestRetryLoopRepository(t *testing.T) {
	repo := newTestRepo(t)
	_ = repo.Insert(Contact{Name: "Al", Email: "al@example.com"})
	c, _ := repo.GetByEmail("al@example.com")
	seg, _ := repo.CreateSegment("News", "")
	_ = repo.AssignContact(seg.ID, c.ID)
	tr := NewTemplateRepository(repo.db)
	tmpl, _ := tr.CreateTemplate("T", "subj", "body")
	cr := NewCampaignRepository(repo.db)
	camp, _ := cr.CreateCampaign("C1", "S", tmpl.ID, seg.ID, nil)

	if err := cr.PopulateDispatches(camp.ID); err != nil {
		t.Fatalf("populate: %v", err)
	}
	if n, err := cr.RetryableDispatchContacts(camp.ID, 3); err != nil || len(n) != 1 {
		t.Fatalf("expected 1 retryable, got %d (err %v)", len(n), err)
	}

	if err := cr.MarkRetry(camp.ID, c.ID, 3, "e1"); err != nil {
		t.Fatalf("mark retry 1: %v", err)
	}
	if n, err := cr.RetryableDispatchContacts(camp.ID, 3); err != nil || len(n) != 1 {
		t.Fatalf("after 1 retry expected 1 retryable, got %d (err %v)", len(n), err)
	}

	_ = cr.MarkRetry(camp.ID, c.ID, 3, "e2")
	_ = cr.MarkRetry(camp.ID, c.ID, 3, "e3") // retry_count = 3 -> FAILED

	if n, err := cr.RetryableDispatchContacts(camp.ID, 3); err != nil || len(n) != 0 {
		t.Fatalf("after max retries expected 0 retryable, got %d (err %v)", len(n), err)
	}
	has, err := cr.CampaignHasFailures(camp.ID)
	if err != nil {
		t.Fatalf("has failures: %v", err)
	}
	if !has {
		t.Error("expected campaign to report failures")
	}
}
