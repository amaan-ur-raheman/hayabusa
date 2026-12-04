package repository

import (
	"testing"
)

func TestSegment_CreateAndDuplicate(t *testing.T) {
	repo := newTestRepo(t)

	s, err := repo.CreateSegment("Beta Testers", "early access")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if s.ID == "" {
		t.Error("expected generated id")
	}

	if _, err := repo.CreateSegment("Beta Testers", ""); err == nil {
		t.Error("expected duplicate-name error, got nil")
	}
}

func TestSegment_GetByNameAndList(t *testing.T) {
	repo := newTestRepo(t)
	if _, err := repo.GetSegmentByName("nope"); err != ErrSegmentNotFound {
		t.Errorf("expected ErrSegmentNotFound, got %v", err)
	}

	_, _ = repo.CreateSegment("A", "")
	_, _ = repo.CreateSegment("B", "")

	got, err := repo.GetSegmentByName("B")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "B" {
		t.Errorf("expected B, got %q", got.Name)
	}

	all, err := repo.ListSegments()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 segments, got %d", len(all))
	}
}

func TestSegment_AssignIdempotent(t *testing.T) {
	repo := newTestRepo(t)
	_ = repo.Insert(Contact{Name: "Al", Email: "al@example.com"})
	c, _ := repo.GetByEmail("al@example.com")
	seg, _ := repo.CreateSegment("News", "")

	if err := repo.AssignContact(seg.ID, c.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	// Re-assign: must be a no-op, not an error.
	if err := repo.AssignContact(seg.ID, c.ID); err != nil {
		t.Fatalf("re-assign: %v", err)
	}

	recips, err := repo.ContactsInSegment(seg.ID)
	if err != nil {
		t.Fatalf("contacts in segment: %v", err)
	}
	if len(recips) != 1 {
		t.Fatalf("expected 1 recipient, got %d", len(recips))
	}
	if recips[0].Email != "al@example.com" {
		t.Errorf("unexpected recipient %q", recips[0].Email)
	}
}

func TestSegment_AssignUnknownContactFails(t *testing.T) {
	repo := newTestRepo(t)
	seg, _ := repo.CreateSegment("X", "")
	if err := repo.AssignContact(seg.ID, "does-not-exist"); err == nil {
		t.Error("expected FK error for unknown contact, got nil")
	}
}

func TestSegment_CascadeOnContactDelete(t *testing.T) {
	repo := newTestRepo(t)
	_ = repo.Insert(Contact{Name: "Bo", Email: "bo@example.com"})
	c, _ := repo.GetByEmail("bo@example.com")
	seg, _ := repo.CreateSegment("Y", "")
	_ = repo.AssignContact(seg.ID, c.ID)

	if _, err := repo.db.Exec("DELETE FROM contacts WHERE id = ?", c.ID); err != nil {
		t.Fatalf("delete contact: %v", err)
	}
	if n := membershipCount(t, repo, seg.ID); n != 0 {
		t.Fatalf("expected cascade delete, got %d memberships", n)
	}
}

func TestSegment_CascadeOnSegmentDelete(t *testing.T) {
	repo := newTestRepo(t)
	_ = repo.Insert(Contact{Name: "Cy", Email: "cy@example.com"})
	c, _ := repo.GetByEmail("cy@example.com")
	seg, _ := repo.CreateSegment("Z", "")
	_ = repo.AssignContact(seg.ID, c.ID)

	if _, err := repo.db.Exec("DELETE FROM segments WHERE id = ?", seg.ID); err != nil {
		t.Fatalf("delete segment: %v", err)
	}
	if n := membershipCount(t, repo, seg.ID); n != 0 {
		t.Fatalf("expected cascade delete, got %d memberships", n)
	}
}

func membershipCount(t *testing.T, repo *ContactRepository, segmentID string) int {
	t.Helper()
	var n int
	err := repo.db.QueryRow(
		"SELECT COUNT(*) FROM contact_segments WHERE segment_id = ?", segmentID).Scan(&n)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}
