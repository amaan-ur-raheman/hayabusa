package repository

import (
	"crypto/rand"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"strings"
	"time"

	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

// ErrNotFound is returned when a contact does not exist.
var ErrNotFound = errors.New("contact not found")

// Contact is a persisted recipient.
type Contact struct {
	ID        string
	Name      string
	Email     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ContactRepository reads and writes contacts in the database.
type ContactRepository struct {
	db *sql.DB
}

// New builds a ContactRepository over an open *sql.DB.
func New(db *sql.DB) *ContactRepository {
	return &ContactRepository{db: db}
}

const insertSQL = `INSERT INTO contacts (id, name, email, created_at, updated_at)
	VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`

// Insert adds a single contact, generating a UUID id when none is set.
func (r *ContactRepository) Insert(c Contact) error {
	if c.ID == "" {
		c.ID = newUUID()
	}
	_, err := r.db.Exec(insertSQL, c.ID, c.Name, c.Email)
	return err
}

// ImportCSV reads a CSV (header: name,email) and inserts every row inside a
// single transaction. Duplicate emails are skipped (counted in the return
// value); a row with a missing field or invalid email aborts and rolls back.
func (r *ContactRepository) ImportCSV(path string) (skipped int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return 0, err
	}

	tx, err := r.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()

	// INSERT OR IGNORE makes duplicates no-ops; RowsAffected==0 tells us so.
	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO contacts (id, name, email, created_at, updated_at)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	for i, record := range records[1:] {
		if len(record) < 2 {
			return 0, fmt.Errorf("row %d: missing name or email field", i+2)
		}
		name, email := strings.TrimSpace(record[0]), strings.TrimSpace(record[1])
		if !isValidEmail(email) {
			return 0, fmt.Errorf("row %d: invalid email %q", i+2, email)
		}
		res, err := stmt.Exec(newUUID(), name, email)
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			skipped++
		}
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return skipped, nil
}

// List returns every contact.
func (r *ContactRepository) List() ([]Contact, error) {
	rows, err := r.db.Query(`SELECT id, name, email, created_at, updated_at
		FROM contacts ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Contact
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.ID, &c.Name, &c.Email, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetByEmail returns the contact with the given email, or ErrNotFound.
func (r *ContactRepository) GetByEmail(email string) (Contact, error) {
	var c Contact
	err := r.db.QueryRow(`SELECT id, name, email, created_at, updated_at
		FROM contacts WHERE email = ?`, email).
		Scan(&c.ID, &c.Name, &c.Email, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	if err != nil {
		return Contact{}, err
	}
	return c, nil
}

// ErrSegmentNotFound is returned when a segment does not exist.
var ErrSegmentNotFound = errors.New("segment not found")

// Segment groups contacts for targeted delivery.
type Segment struct {
	ID          string
	Name        string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

const insertSegmentSQL = `INSERT INTO segments (id, name, description, created_at, updated_at)
	VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`

// CreateSegment adds a new segment. A duplicate name violates the UNIQUE
// constraint and is returned as an error.
func (r *ContactRepository) CreateSegment(name, description string) (Segment, error) {
	s := Segment{ID: newUUID(), Name: name, Description: description}
	if _, err := r.db.Exec(insertSegmentSQL, s.ID, s.Name, s.Description); err != nil {
		return Segment{}, err
	}
	return s, nil
}

// GetSegmentByName returns the segment with the given name, or ErrSegmentNotFound.
func (r *ContactRepository) GetSegmentByName(name string) (Segment, error) {
	var s Segment
	err := r.db.QueryRow(`SELECT id, name, description, created_at, updated_at
		FROM segments WHERE name = ?`, name).
		Scan(&s.ID, &s.Name, &s.Description, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Segment{}, ErrSegmentNotFound
	}
	if err != nil {
		return Segment{}, err
	}
	return s, nil
}

// ListSegments returns all segments.
func (r *ContactRepository) ListSegments() ([]Segment, error) {
	rows, err := r.db.Query(`SELECT id, name, description, created_at, updated_at
		FROM segments ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Segment
	for rows.Next() {
		var s Segment
		if err := rows.Scan(&s.ID, &s.Name, &s.Description, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// AssignContact adds a contact to a segment. Re-assigning is a no-op.
func (r *ContactRepository) AssignContact(segmentID, contactID string) error {
	_, err := r.db.Exec(`INSERT OR IGNORE INTO contact_segments (contact_id, segment_id)
		VALUES (?, ?)`, contactID, segmentID)
	return err
}

// ContactsInSegment returns the recipients belonging to a segment.
func (r *ContactRepository) ContactsInSegment(segmentID string) ([]types.Recipient, error) {
	rows, err := r.db.Query(`SELECT c.name, c.email
		FROM contacts c
		JOIN contact_segments cs ON c.id = cs.contact_id
		WHERE cs.segment_id = ?`, segmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []types.Recipient
	for rows.Next() {
		var rcp types.Recipient
		if err := rows.Scan(&rcp.Name, &rcp.Email); err != nil {
			return nil, err
		}
		out = append(out, rcp)
	}
	return out, rows.Err()
}

func isValidEmail(email string) bool {
	if email == "" {
		return false
	}
	_, err := mail.ParseAddress(email)
	return err == nil
}

// newUUID returns an RFC 4122 v4 UUID string without external dependencies.
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand failure is fatal
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Template is a stored email template.
type Template struct {
	ID              string
	Name            string
	SubjectTemplate string
	BodyHTML        string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// TemplateRepository reads and writes email templates.
type TemplateRepository struct {
	db *sql.DB
}

// NewTemplateRepository builds a TemplateRepository over an open *sql.DB.
func NewTemplateRepository(db *sql.DB) *TemplateRepository {
	return &TemplateRepository{db: db}
}

const insertTemplateSQL = `INSERT INTO templates (id, name, subject_template, body_html, created_at, updated_at)
	VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`

// CreateTemplate stores a new template. A duplicate name violates the UNIQUE
// constraint and is returned as an error.
func (r *TemplateRepository) CreateTemplate(name, subject, body string) (Template, error) {
	t := Template{ID: newUUID(), Name: name, SubjectTemplate: subject, BodyHTML: body}
	if _, err := r.db.Exec(insertTemplateSQL, t.ID, t.Name, t.SubjectTemplate, t.BodyHTML); err != nil {
		return Template{}, err
	}
	return t, nil
}

// GetTemplate returns the template with the given id, or ErrNotFound.
func (r *TemplateRepository) GetTemplate(id string) (Template, error) {
	var t Template
	err := r.db.QueryRow(`SELECT id, name, subject_template, body_html, created_at, updated_at
		FROM templates WHERE id = ?`, id).
		Scan(&t.ID, &t.Name, &t.SubjectTemplate, &t.BodyHTML, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Template{}, ErrNotFound
	}
	if err != nil {
		return Template{}, err
	}
	return t, nil
}

// ListTemplates returns all templates.
func (r *TemplateRepository) ListTemplates() ([]Template, error) {
	rows, err := r.db.Query(`SELECT id, name, subject_template, body_html, created_at, updated_at
		FROM templates ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Template
	for rows.Next() {
		var t Template
		if err := rows.Scan(&t.ID, &t.Name, &t.SubjectTemplate, &t.BodyHTML, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Campaign is a targeted, stateful send.
type Campaign struct {
	ID          string
	Name        string
	Subject     string
	TemplateID  string
	SegmentID   string
	Status      string
	ScheduledAt time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CampaignRepository reads and writes campaigns and their dispatch logs.
type CampaignRepository struct {
	db *sql.DB
}

// NewCampaignRepository builds a CampaignRepository over an open *sql.DB.
func NewCampaignRepository(db *sql.DB) *CampaignRepository {
	return &CampaignRepository{db: db}
}

const insertCampaignSQL = `INSERT INTO campaigns (id, name, subject, template_id, segment_id, status, scheduled_at, created_at, updated_at)
	VALUES (?, ?, ?, ?, ?, 'DRAFT', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`

// CreateCampaign stores a new campaign in DRAFT status.
func (r *CampaignRepository) CreateCampaign(name, subject, templateID, segmentID string, scheduledAt *time.Time) (Campaign, error) {
	c := Campaign{ID: newUUID(), Name: name, Subject: subject, TemplateID: templateID, SegmentID: segmentID, Status: "DRAFT"}
	var sched interface{}
	if scheduledAt != nil {
		sched = *scheduledAt
	}
	if _, err := r.db.Exec(insertCampaignSQL, c.ID, c.Name, c.Subject, c.TemplateID, c.SegmentID, sched); err != nil {
		return Campaign{}, err
	}
	return c, nil
}

// GetCampaignByName returns the campaign with the given name, or ErrNotFound.
func (r *CampaignRepository) GetCampaignByName(name string) (Campaign, error) {
	var c Campaign
	var scheduled sql.NullTime
	err := r.db.QueryRow(`SELECT id, name, subject, template_id, segment_id, status, scheduled_at, created_at, updated_at
		FROM campaigns WHERE name = ?`, name).
		Scan(&c.ID, &c.Name, &c.Subject, &c.TemplateID, &c.SegmentID, &c.Status, &scheduled, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Campaign{}, ErrNotFound
	}
	if err != nil {
		return Campaign{}, err
	}
	if scheduled.Valid {
		c.ScheduledAt = scheduled.Time
	}
	return c, nil
}

// GetCampaign returns the campaign with the given id, or ErrNotFound.
func (r *CampaignRepository) GetCampaign(id string) (Campaign, error) {
	var c Campaign
	var scheduled sql.NullTime
	err := r.db.QueryRow(`SELECT id, name, subject, template_id, segment_id, status, scheduled_at, created_at, updated_at
		FROM campaigns WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &c.Subject, &c.TemplateID, &c.SegmentID, &c.Status, &scheduled, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Campaign{}, ErrNotFound
	}
	if err != nil {
		return Campaign{}, err
	}
	if scheduled.Valid {
		c.ScheduledAt = scheduled.Time
	}
	return c, nil
}

// ListCampaigns returns all campaigns.
func (r *CampaignRepository) ListCampaigns() ([]Campaign, error) {
	rows, err := r.db.Query(`SELECT id, name, subject, template_id, segment_id, status, scheduled_at, created_at, updated_at
		FROM campaigns ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Campaign
	for rows.Next() {
		var c Campaign
		var scheduled sql.NullTime
		if err := rows.Scan(&c.ID, &c.Name, &c.Subject, &c.TemplateID, &c.SegmentID, &c.Status, &scheduled, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if scheduled.Valid {
			c.ScheduledAt = scheduled.Time
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// PopulateDispatches inserts a PENDING dispatch row for every contact in the
// campaign's segment. Existing rows are skipped (idempotent re-runs).
func (r *CampaignRepository) PopulateDispatches(campaignID string) error {
	c, err := r.GetCampaign(campaignID)
	if err != nil {
		return err
	}
	rows, err := r.db.Query(`SELECT c.id FROM contacts c
		JOIN contact_segments cs ON c.id = cs.contact_id
		WHERE cs.segment_id = ?`, c.SegmentID)
	if err != nil {
		return err
	}
	var contactIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		contactIDs = append(contactIDs, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	stmt, err := r.db.Prepare(`INSERT OR IGNORE INTO campaign_dispatches
		(id, campaign_id, contact_id, status, created_at, updated_at)
		VALUES (?, ?, ?, 'PENDING', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, contactID := range contactIDs {
		if _, err := stmt.Exec(newUUID(), campaignID, contactID); err != nil {
			return err
		}
	}
	return nil
}

// DispatchTarget pairs a contact id with its recipient details for sending.
type DispatchTarget struct {
	ContactID string
	Recipient types.Recipient
}

// PendingDispatchContacts returns the recipients with a PENDING dispatch in a
// campaign, for use by the campaign runner.
func (r *CampaignRepository) PendingDispatchContacts(campaignID string) ([]DispatchTarget, error) {
	rows, err := r.db.Query(`SELECT c.id, c.name, c.email
		FROM contacts c
		JOIN campaign_dispatches d ON c.id = d.contact_id
		WHERE d.campaign_id = ? AND d.status = 'PENDING'`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DispatchTarget
	for rows.Next() {
		var t DispatchTarget
		if err := rows.Scan(&t.ContactID, &t.Recipient.Name, &t.Recipient.Email); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetDispatchStatus records the outcome of a single recipient's send.
func (r *CampaignRepository) SetDispatchStatus(campaignID, contactID, status, errMsg string, sentAt *time.Time) error {
	var sa interface{}
	if sentAt != nil {
		sa = *sentAt
	}
	_, err := r.db.Exec(`UPDATE campaign_dispatches
		SET status = ?, error_message = ?, sent_at = ?, updated_at = CURRENT_TIMESTAMP
		WHERE campaign_id = ? AND contact_id = ?`,
		status, errMsg, sa, campaignID, contactID)
	return err
}

// SetCampaignStatus updates a campaign's status.
func (r *CampaignRepository) SetCampaignStatus(campaignID, status string) error {
	_, err := r.db.Exec(`UPDATE campaigns SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		status, campaignID)
	return err
}

// DispatchStatus returns the current status and error message for one
// recipient's dispatch in a campaign.
func (r *CampaignRepository) DispatchStatus(campaignID, contactID string) (status, errMsg string, err error) {
	err = r.db.QueryRow(`SELECT status, error_message FROM campaign_dispatches
		WHERE campaign_id = ? AND contact_id = ?`, campaignID, contactID).
		Scan(&status, &errMsg)
	return
}

// RetryableDispatchContacts returns PENDING dispatches in a campaign whose
// retry_count is still below the limit, for use by the retry loop.
func (r *CampaignRepository) RetryableDispatchContacts(campaignID string, maxRetries int) ([]DispatchTarget, error) {
	rows, err := r.db.Query(`SELECT c.id, c.name, c.email
		FROM contacts c
		JOIN campaign_dispatches d ON c.id = d.contact_id
		WHERE d.campaign_id = ? AND d.status = 'PENDING' AND d.retry_count < ?`, campaignID, maxRetries)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DispatchTarget
	for rows.Next() {
		var t DispatchTarget
		if err := rows.Scan(&t.ContactID, &t.Recipient.Name, &t.Recipient.Email); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MarkRetry records a retryable failure: it increments retry_count and flips
// the dispatch to FAILED once the limit is reached, otherwise keeps it PENDING.
func (r *CampaignRepository) MarkRetry(campaignID, contactID string, maxRetries int, errMsg string) error {
	_, err := r.db.Exec(`UPDATE campaign_dispatches
		SET retry_count = retry_count + 1,
		    status = CASE WHEN retry_count + 1 >= ? THEN 'FAILED' ELSE 'PENDING' END,
		    error_message = ?,
		    updated_at = CURRENT_TIMESTAMP
		WHERE campaign_id = ? AND contact_id = ?`,
		maxRetries, errMsg, campaignID, contactID)
	return err
}

// CampaignHasFailures reports whether any dispatch in the campaign ended FAILED.
func (r *CampaignRepository) CampaignHasFailures(campaignID string) (bool, error) {
	var n int
	err := r.db.QueryRow(`SELECT COUNT(*) FROM campaign_dispatches WHERE campaign_id = ? AND status = 'FAILED'`, campaignID).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
