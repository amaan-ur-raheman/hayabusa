package db

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS contacts (
	id         TEXT PRIMARY KEY,
	name       TEXT NOT NULL,
	email      TEXT UNIQUE NOT NULL,
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS segments (
	id          TEXT PRIMARY KEY,
	name        TEXT UNIQUE NOT NULL,
	description TEXT,
	created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS contact_segments (
	contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
	segment_id TEXT NOT NULL REFERENCES segments(id) ON DELETE CASCADE,
	PRIMARY KEY (contact_id, segment_id)
);

CREATE INDEX IF NOT EXISTS idx_contact_segments_segment
	ON contact_segments(segment_id);

CREATE TABLE IF NOT EXISTS templates (
	id              TEXT PRIMARY KEY,
	name            TEXT UNIQUE NOT NULL,
	subject_template TEXT NOT NULL,
	body_html       TEXT NOT NULL,
	created_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS campaigns (
	id          TEXT PRIMARY KEY,
	name        TEXT NOT NULL,
	subject     TEXT NOT NULL,
	template_id TEXT REFERENCES templates(id) ON DELETE SET NULL,
	segment_id  TEXT REFERENCES segments(id) ON DELETE SET NULL,
	status      TEXT NOT NULL CHECK(status IN ('DRAFT', 'SCHEDULED', 'SENDING', 'COMPLETED', 'FAILED'))
					DEFAULT 'DRAFT',
	scheduled_at TIMESTAMP,
	created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS campaign_dispatches (
	id            TEXT PRIMARY KEY,
	campaign_id   TEXT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
	contact_id    TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
	status        TEXT NOT NULL CHECK(status IN ('PENDING', 'SENT', 'FAILED')) DEFAULT 'PENDING',
	retry_count   INTEGER NOT NULL DEFAULT 0,
	error_message TEXT,
	sent_at       TIMESTAMP,
	created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE(campaign_id, contact_id)
);`

const dsnPragmas = "?_pragma=foreign_keys(1)"

// Open opens the SQLite database at path and ensures the schema exists.
// Foreign keys are enabled via the DSN pragma so ON DELETE CASCADE is honored
// on every pooled connection.
func Open(path string) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", path+dsnPragmas)
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := conn.Exec(schema); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}
