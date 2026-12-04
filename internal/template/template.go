package template

import (
	"bytes"
	"html/template"

	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func ExecuteTemplate(r types.Recipient) (string, error) {
	tmpl, err := template.ParseFiles("templates/email.html")
	if err != nil {
		return "", err
	}

	var body bytes.Buffer
	if err := tmpl.Execute(&body, r); err != nil {
		return "", err
	}

	return body.String(), nil
}

// ExecuteString renders an email body from an HTML template string and a
// recipient, instead of reading a file from disk.
func ExecuteString(bodyHTML string, r types.Recipient) (string, error) {
	tmpl, err := template.New("dynamic_email").Parse(bodyHTML)
	if err != nil {
		return "", err
	}

	var body bytes.Buffer
	if err := tmpl.Execute(&body, r); err != nil {
		return "", err
	}

	return body.String(), nil
}
