# email-templates

## Purpose

Store email templates (subject + HTML body) in the database and render them
dynamically from strings. Replaces the hardcoded disk template so campaigns can
carry their own message. Covers the data model and rendering core of improvement
#5; full template management moves to the REST/frontend change.

## ADDED Requirements

### Requirement: Templates persisted
The system SHALL store email templates in a `templates` table with columns `id`
(UUID primary key), `name` (text, unique, not null), `subject_template` (text,
not null), `body_html` (text, not null), `created_at` (timestamp), and
`updated_at` (timestamp).

#### Scenario: Template created
- **WHEN** a template with name, subject, and body is created
- **THEN** it is stored with a generated UUID and timestamps

#### Scenario: Duplicate template name rejected
- **WHEN** a template with a name that already exists is created
- **THEN** an error is returned and no duplicate row is stored

### Requirement: Dynamic template rendering
The system SHALL render an email body by executing an HTML template string
against a recipient, using Go's `html/template`.

#### Scenario: Render from string
- **WHEN** a template body containing `{{.Name}}` is rendered for a recipient
- **THEN** the output contains the recipient's name substituted in place of the
  template directive
