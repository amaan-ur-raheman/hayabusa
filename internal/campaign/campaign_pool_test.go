package campaign

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/amaan-ur-rahemen/hayabusa/internal/repository"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

// seedN creates a campaign "C1" targeting n contacts.
func seedN(t testing.TB, n int) (Repos, *repository.CampaignRepository, string) {
	conn := testDB(t.(*testing.T))
	crepo := repository.New(conn)
	trepo := repository.NewTemplateRepository(conn)
	cr := repository.NewCampaignRepository(conn)
	seg, _ := crepo.CreateSegment("All", "")
	for i := range n {
		email := fmt.Sprintf("u%d@example.com", i)
		_ = crepo.Insert(repository.Contact{Name: fmt.Sprintf("U%d", i), Email: email})
		c, _ := crepo.GetByEmail(email)
		_ = crepo.AssignContact(seg.ID, c.ID)
	}
	tmpl, _ := trepo.CreateTemplate("T", "Subj", "<p>Hi {{.Name}}</p>")
	camp, _ := cr.CreateCampaign("C1", "Hello", tmpl.ID, seg.ID, nil)
	return Repos{Campaigns: cr, Templates: trepo}, cr, camp.ID
}

func TestRun_SendsConcurrentlyAndRecordsEveryRecipient(t *testing.T) {
	const n, latency = 50, 20 * time.Millisecond
	repos, cr, id := seedN(t, n)

	var inFlight, peak, sent int32
	sender := func(types.Recipient, string, string) error {
		cur := atomic.AddInt32(&inFlight, 1)
		for {
			p := atomic.LoadInt32(&peak)
			if cur <= p || atomic.CompareAndSwapInt32(&peak, p, cur) {
				break
			}
		}
		time.Sleep(latency) // simulated SMTP round trip
		atomic.AddInt32(&inFlight, -1)
		atomic.AddInt32(&sent, 1)
		return nil
	}

	start := time.Now()
	if err := Run(repos, id, sender); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)

	if sent != n {
		t.Fatalf("sent %d, want %d", sent, n)
	}
	if peak < 2 || int(peak) > Workers {
		t.Fatalf("peak concurrency %d, want 2..%d", peak, Workers)
	}
	if serial := n * latency; elapsed > serial/2 {
		t.Fatalf("took %v; serial would be %v, expected at least 2x faster", elapsed, serial)
	}
	if got, _ := cr.GetCampaign(id); got.Status != "COMPLETED" {
		t.Fatalf("campaign status %s, want COMPLETED", got.Status)
	}
}
