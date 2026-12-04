package consumer

import (
	"fmt"
	"log"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"time"
	"unicode"

	emailtemplate "github.com/amaan-ur-rahemen/hayabusa/internal/template"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func validateAndFormatEmail(email, subject, body string) (string, string, error) {
	for _, r := range email {
		if unicode.IsControl(r) {
			return "", "", fmt.Errorf("email contains control characters")
		}
	}

	addr, err := mail.ParseAddress(email)
	if err != nil {
		return "", "", fmt.Errorf("invalid email address: %w", err)
	}

	// Strip CR/LF from the subject to prevent header injection.
	subject = strings.ReplaceAll(subject, "\r", "")
	subject = strings.ReplaceAll(subject, "\n", "")

	formattedMessage := fmt.Sprintf(
		"From: noctura@gmail.com\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=utf-8\r\n\r\n%s",
		addr.Address, subject, body,
	)

	return addr.Address, formattedMessage, nil
}

// SendEmail validates, formats, and transmits a single email. Shared by the
// worker pool and the campaign runner.
func SendEmail(recipient types.Recipient, subject, body string) error {
	cleanEmail, formattedMessage, err := validateAndFormatEmail(recipient.Email, subject, body)
	if err != nil {
		return err
	}
	smtpHost := "localhost"
	smtpPort := "1025"
	return smtp.SendMail(smtpHost+":"+smtpPort, nil, "noctura@gmail.com", []string{cleanEmail}, []byte(formattedMessage))
}

func EmailWorker(id int, ch <-chan types.Recipient, wg *sync.WaitGroup) {
	defer wg.Done()

	for recipient := range ch {
		emailBody, err := emailtemplate.ExecuteTemplate(recipient)
		if err != nil {
			log.Printf("Worker %d: failed to execute template for %s: %v", id, recipient.Email, err)
			continue
		}

		if err := SendEmail(recipient, "Welcome to Hayabusa!", emailBody); err != nil {
			log.Printf("Worker %d: failed to send email to %s: %v", id, recipient.Email, err)
			continue
		}

		time.Sleep(50 * time.Millisecond)

		fmt.Printf("Worker %d sent email to %s\n", id, recipient.Email)
	}
}
