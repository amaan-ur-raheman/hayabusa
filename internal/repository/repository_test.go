package repository

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/amaan-ur-rahemen/hayabusa/internal/db"
)

func newTestRepo(t *testing.T) *ContactRepository {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return New(conn)
}

func writeCSV(t *testing.T, rows string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "contacts.csv")
	if err := os.WriteFile(path, []byte("name,email\n"+rows), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	return path
}

func TestImportCSV_Valid(t *testing.T) {
	repo := newTestRepo(t)
	path := writeCSV(t, "Alice,alice@example.com\nBob,bob@example.com\n")

	skipped, err := repo.ImportCSV(path)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if skipped != 0 {
		t.Errorf("expected 0 skipped, got %d", skipped)
	}

	all, err := repo.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 contacts, got %d", len(all))
	}
	// Confirm TIMESTAMP columns scan into time.Time.
	if all[0].CreatedAt.IsZero() {
		t.Errorf("created_at was not parsed into time.Time")
	}

	c, err := repo.GetByEmail("bob@example.com")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if c.Name != "Bob" {
		t.Errorf("expected name Bob, got %q", c.Name)
	}
}

func TestImportCSV_DuplicatesSkipped(t *testing.T) {
	repo := newTestRepo(t)
	path := writeCSV(t, "Alice,alice@example.com\nAlice,alice@example.com\nBob,bob@example.com\n")

	skipped, err := repo.ImportCSV(path)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if skipped != 1 {
		t.Errorf("expected 1 skipped, got %d", skipped)
	}

	all, err := repo.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 unique contacts, got %d", len(all))
	}
}

func TestImportCSV_InvalidAbortsTransaction(t *testing.T) {
	repo := newTestRepo(t)
	// First a valid row, then an invalid one -> whole import must roll back.
	path := writeCSV(t, "Alice,alice@example.com\nBad,not-an-email\n")

	_, err := repo.ImportCSV(path)
	if err == nil {
		t.Fatal("expected error for invalid email, got nil")
	}

	all, err := repo.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(all) != 0 {
		t.Fatalf("expected rollback (0 rows), got %d", len(all))
	}
}

func TestGetByEmail_NotFound(t *testing.T) {
	repo := newTestRepo(t)
	if _, err := repo.GetByEmail("missing@example.com"); err != ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}
