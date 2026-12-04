package main

import (
	"flag"
	"log"
	"sync"

	"github.com/amaan-ur-rahemen/hayabusa/internal/campaign"
	"github.com/amaan-ur-rahemen/hayabusa/internal/consumer"
	"github.com/amaan-ur-rahemen/hayabusa/internal/db"
	"github.com/amaan-ur-rahemen/hayabusa/internal/producer"
	"github.com/amaan-ur-rahemen/hayabusa/internal/repository"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func main() {
	segmentName := flag.String("segment", "", "deliver only to this segment (default: all contacts)")
	campaignName := flag.String("campaign", "", "run the named campaign (default: CSV import + deliver all)")
	flag.Parse()

	conn, err := db.Open("hayabusa.db")
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	repo := repository.New(conn)
	templateRepo := repository.NewTemplateRepository(conn)
	campaignRepo := repository.NewCampaignRepository(conn)

	skipped, err := producer.ImportCSV(repo, "email.csv")
	if err != nil {
		log.Fatalf("import failed: %v", err)
	}
	log.Printf("imported contacts (skipped %d duplicate(s))", skipped)

	if *campaignName != "" {
		runCampaign(campaignRepo, templateRepo, *campaignName)
		return
	}

	recipientChannel := make(chan types.Recipient)
	go func() {
		if *segmentName != "" {
			seg, err := repo.GetSegmentByName(*segmentName)
			if err != nil {
				log.Fatalf("segment %q: %v", *segmentName, err)
			}
			if err := producer.LoadRecipientsBySegment(repo, seg.ID, recipientChannel); err != nil {
				log.Fatal(err)
			}
			return
		}
		if err := producer.LoadRecipients(repo, recipientChannel); err != nil {
			log.Fatal(err)
		}
	}()

	var wg sync.WaitGroup
	workerCount := 5

	for i := range workerCount {
		wg.Add(1)
		go consumer.EmailWorker(i+1, recipientChannel, &wg)
	}

	wg.Wait()
}

func runCampaign(campaignRepo *repository.CampaignRepository, templateRepo *repository.TemplateRepository, name string) {
	c, err := campaignRepo.GetCampaignByName(name)
	if err != nil {
		log.Fatalf("campaign %q: %v", name, err)
	}

	sender := func(rcp types.Recipient, subject, body string) error {
		return consumer.SendEmail(rcp, subject, body)
	}

	if err := campaign.Run(campaign.Repos{Campaigns: campaignRepo, Templates: templateRepo}, c.ID, sender); err != nil {
		log.Fatalf("campaign run failed: %v", err)
	}
	log.Printf("campaign %q completed", name)
}
