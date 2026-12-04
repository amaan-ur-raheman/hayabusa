package campaign

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/amaan-ur-rahemen/hayabusa/internal/db"
	"github.com/amaan-ur-rahemen/hayabusa/internal/repository"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func testDB(t *testing.T) *sql.DB {
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestRun_RecordsOutcomes(t *testing.T) {
	conn := testDB(t)
	crepo := repository.New(conn)
	trepo := repository.NewTemplateRepository(conn)
	cr := repository.NewCampaignRepository(conn)

	_ = crepo.Insert(repository.Contact{Name: "Al", Email: "al@example.com"})
	_ = crepo.Insert(repository.Contact{Name: "Bo", Email: "bo@example.com"})
	cAl, _ := crepo.GetByEmail("al@example.com")
	cBo, _ := crepo.GetByEmail("bo@example.com")

	seg, _ := crepo.CreateSegment("News", "")
	_ = crepo.AssignContact(seg.ID, cAl.ID)
	_ = crepo.AssignContact(seg.ID, cBo.ID)

	tmpl, _ := trepo.CreateTemplate("T", "Subj", "<p>Hi {{.Name}}</p>")
	camp, _ := cr.CreateCampaign("C1", "Hello", tmpl.ID, seg.ID, nil)

	// Sender fails for Bo only; Al succeeds.
	sender := func(rcp types.Recipient, subject, body string) error {
		if rcp.Email == "bo@example.com" {
			return errors.New("smtp down")
		}
		return nil
	}

	if err := Run(Repos{Campaigns: cr, Templates: trepo}, camp.ID, sender); err != nil {
		t.Fatalf("run: %v", err)
	}

	if st, _, _ := cr.DispatchStatus(camp.ID, cAl.ID); st != "SENT" {
		t.Errorf("al: expected SENT, got %s", st)
	}
	if st, msg, _ := cr.DispatchStatus(camp.ID, cBo.ID); st != "FAILED" {
		t.Errorf("bo: expected FAILED, got %s", st)
	} else if msg == "" {
		t.Error("bo: expected error message recorded")
	}

	got, _ := cr.GetCampaign(camp.ID)
	if got.Status != "FAILED" {
		t.Errorf("campaign: expected FAILED, got %s", got.Status)
	}
}
