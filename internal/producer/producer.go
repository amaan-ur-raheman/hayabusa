package producer

import (
	"encoding/csv"
	"os"

	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func LoadRecipients(filepath string, ch chan<- types.Recipient) error {
	defer close(ch)

	f, err := os.Open(filepath)
	if err != nil {
		return err
	}

	defer f.Close()

	reader := csv.NewReader(f)
	records, err := reader.ReadAll()
	if err != nil {
		return err
	}

	for _, record := range records[1:] {
		ch <- types.Recipient{
			Name:  record[0],
			Email: record[1],
		}
	}

	return nil
}
