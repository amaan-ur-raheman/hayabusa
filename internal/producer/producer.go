package producer

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/amaan-ur-rahemen/hayabusa/internal/repository"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

// LoadRecipients streams every contact from the repository into the channel.
func LoadRecipients(repo *repository.ContactRepository, ch chan<- types.Recipient) error {
	defer close(ch)

	contacts, err := repo.List()
	if err != nil {
		return err
	}

	for _, c := range contacts {
		ch <- types.Recipient{Name: c.Name, Email: c.Email}
	}
	return nil
}

// ImportCSV imports a CSV file of contacts into the repository.
func ImportCSV(repo *repository.ContactRepository, path string) (int, error) {
	return repo.ImportCSV(path)
}

// LoadRecipientsBySegment streams only the contacts in the given segment.
func LoadRecipientsBySegment(repo *repository.ContactRepository, segmentID string, ch chan<- types.Recipient) error {
	defer close(ch)

	recipients, err := repo.ContactsInSegment(segmentID)
	if err != nil {
		return err
	}

	for _, rcp := range recipients {
		ch <- rcp
	}
	return nil
}

// AssignFromCSV assigns contacts from a name,email CSV to the named segment,
// creating the segment if it does not exist. An unknown email aborts the whole
// assignment. This is a stopgap until segment management moves to the API.
func AssignFromCSV(repo *repository.ContactRepository, segmentName, csvPath string) error {
	seg, err := repo.GetSegmentByName(segmentName)
	if errors.Is(err, repository.ErrSegmentNotFound) {
		seg, err = repo.CreateSegment(segmentName, "")
	}
	if err != nil {
		return err
	}

	f, err := os.Open(csvPath)
	if err != nil {
		return err
	}
	defer f.Close()

	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return err
	}

	for i, record := range records[1:] {
		if len(record) < 2 {
			return fmt.Errorf("row %d: missing name or email field", i+2)
		}
		email := strings.TrimSpace(record[1])
		contact, err := repo.GetByEmail(email)
		if err != nil {
			return fmt.Errorf("row %d: %w", i+2, err)
		}
		if err := repo.AssignContact(seg.ID, contact.ID); err != nil {
			return err
		}
	}
	return nil
}
