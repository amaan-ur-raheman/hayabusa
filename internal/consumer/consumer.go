package consumer

import (
	"fmt"
	"log"
	"net/mail"
	"net/smtp"
	"sync"
	"time"
	"unicode"

	emailtemplate "github.com/amaan-ur-rahemen/hayabusa/internal/template"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func validateAndFormatEmail(email string, body string) (string, string, error) {
	for _, r := range email {
		if unicode.IsControl(r) {
			return "", "", fmt.Errorf("email contains control characters")
		}
	}

	addr, err := mail.ParseAddress(email)
	if err != nil {
		return "", "", fmt.Errorf("invalid email address: %w", err)
	}

	formattedMessage := fmt.Sprintf(
		"From: noctura@gmail.com\r\nTo: %s\r\nSubject: Welcome to Hayabusa!\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\n\r\n%s",
		addr.Address, body,
	)

	return addr.Address, formattedMessage, nil
}

func EmailWorker(id int, ch <-chan types.Recipient, wg *sync.WaitGroup) {
	defer wg.Done()

	smtpHost := "localhost"
	smtpPort := "1025"

	for recipient := range ch {
		emailBody, err := emailtemplate.ExecuteTemplate(recipient)
		if err != nil {
			log.Printf("Worker %d: failed to execute template for %s: %v", id, recipient.Email, err)
			continue
		}

		cleanEmail, formattedMessage, err := validateAndFormatEmail(recipient.Email, emailBody)
		if err != nil {
			log.Printf("Worker %d: email validation failed for %s: %v", id, recipient.Email, err)
			continue
		}

		err = smtp.SendMail(smtpHost+":"+smtpPort, nil, "noctura@gmail.com", []string{cleanEmail}, []byte(formattedMessage))
		if err != nil {
			log.Printf("Worker %d: failed to send email to %s: %v", id, cleanEmail, err)
			continue
		}

		time.Sleep(50 * time.Millisecond)

		fmt.Printf("Worker %d sent email to %s\n", id, cleanEmail)
	}
}
