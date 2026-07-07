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
