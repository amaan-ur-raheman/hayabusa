package repository

import (
	"testing"
	"time"
)

func TestTemplate_CreateAndDuplicate(t *testing.T) {
	repo := newTestRepo(t)
	tr := NewTemplateRepository(repo.db)

	tmpl, err := tr.CreateTemplate("Promo", "Hi {{.Name}}", "<p>Hello {{.Name}}</p>")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if tmpl.ID == "" {
		t.Error("expected generated id")
	}

	if _, err := tr.CreateTemplate("Promo", "x", "y"); err == nil {
		t.Error("expected duplicate-name error, got nil")
	}
}

func TestCampaign_CreatePopulateAndStatus(t *testing.T) {
	repo := newTestRepo(t)
	_ = repo.Insert(Contact{Name: "Al", Email: "al@example.com"})
	c, _ := repo.GetByEmail("al@example.com")
	seg, _ := repo.CreateSegment("News", "")
	_ = repo.AssignContact(seg.ID, c.ID)

	tr := NewTemplateRepository(repo.db)
	tmpl, _ := tr.CreateTemplate("T", "subj", "body")
	cr := NewCampaignRepository(repo.db)

	camp, err := cr.CreateCampaign("C1", "Subject", tmpl.ID, seg.ID, nil)
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	if camp.Status != "DRAFT" {
		t.Errorf("expected DRAFT, got %s", camp.Status)
	}

	if err := cr.PopulateDispatches(camp.ID); err != nil {
		t.Fatalf("populate: %v", err)
	}
	targets, err := cr.PendingDispatchContacts(camp.ID)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected 1 pending, got %d", len(targets))
	}

	// Re-populate must be idempotent.
	if err := cr.PopulateDispatches(camp.ID); err != nil {
		t.Fatalf("re-populate: %v", err)
	}
	targets2, _ := cr.PendingDispatchContacts(camp.ID)
	if len(targets2) != 1 {
		t.Fatalf("expected still 1 after re-populate, got %d", len(targets2))
	}

	now := time.Now()
	if err := cr.SetDispatchStatus(camp.ID, c.ID, "SENT", "", &now); err != nil {
		t.Fatalf("set dispatch: %v", err)
	}
	if err := cr.SetCampaignStatus(camp.ID, "COMPLETED"); err != nil {
		t.Fatalf("set campaign: %v", err)
	}

	status, _, err := cr.DispatchStatus(camp.ID, c.ID)
	if err != nil {
		t.Fatalf("dispatch status: %v", err)
	}
	if status != "SENT" {
		t.Errorf("expected SENT, got %s", status)
	}
}
