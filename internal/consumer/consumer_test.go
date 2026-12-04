package consumer

import (
	"strings"
	"testing"
)

func TestValidateAndFormatEmail(t *testing.T) {
	tests := []struct {
		name        string
		email       string
		body        string
		expectError bool
		expectedTo  string
	}{
		{
			name:        "valid normal email",
			email:       "test@example.com",
			body:        "<p>Hello World</p>",
			expectError: false,
			expectedTo:  "test@example.com",
		},
		{
			name:        "valid email with name",
			email:       "John Doe <john@example.com>",
			body:        "<p>Hello John</p>",
			expectError: false,
			expectedTo:  "john@example.com",
		},
		{
			name:        "email with CR control character",
			email:       "test@example.com\rBcc: attacker@example.com",
			body:        "<p>Hello</p>",
			expectError: true,
		},
		{
			name:        "email with LF control character",
			email:       "test@example.com\nBcc: attacker@example.com",
			body:        "<p>Hello</p>",
			expectError: true,
		},
		{
			name:        "email with null control character",
			email:       "test\x00@example.com",
			body:        "<p>Hello</p>",
			expectError: true,
		},
		{
			name:        "invalid email format",
			email:       "not-an-email",
			body:        "<p>Hello</p>",
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cleanEmail, formatted, err := validateAndFormatEmail(tc.email, "Welcome to Hayabusa!", tc.body)
			if tc.expectError {
				if err == nil {
					t.Errorf("expected error but got none")
				}
			} else {
				if err != nil {
					t.Fatalf("expected no error, got: %v", err)
				}
				if cleanEmail != tc.expectedTo {
					t.Errorf("expected clean email %q, got %q", tc.expectedTo, cleanEmail)
				}
				// Verify From header exists and is correct
				if !strings.Contains(formatted, "From: noctura@gmail.com\r\n") {
					t.Errorf("formatted message missing correct From header: %q", formatted)
				}
				// Verify To header matches
				expectedToHeader := "To: " + tc.expectedTo + "\r\n"
				if !strings.Contains(formatted, expectedToHeader) {
					t.Errorf("formatted message missing correct To header: %q", formatted)
				}
			}
		})
	}
}
