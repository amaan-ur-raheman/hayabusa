# Hayabusa System Improvements & Modernization Plan

This document outlines the detailed architectural analysis and implementation plan to evolve the [Hayabusa](file:///Users/amaan/Desktop/Programming/go/hayabusa) email campaign system from a simple CLI-based, CSV-driven utility into a robust, database-backed, campaign-scheduling enterprise service with a rich frontend dashboard.

---

## Current Architecture Analysis

The current system is composed of:
1. **Producer ([producer.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/producer/producer.go))**: Reads recipients from a static CSV file ([email.csv](file:///Users/amaan/Desktop/Programming/go/hayabusa/email.csv)) and pipes them into a Go channel of type [Recipient](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/types/types.go#L3).
2. **Consumer ([consumer.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/consumer/consumer.go))**: Spins up multiple concurrent workers using the [EmailWorker](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/consumer/consumer.go#L14) function. It reads from the channel, builds emails, and transmits them using `net/smtp`.
3. **Template ([template.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/template/template.go))**: Compiles and executes a single hardcoded HTML file ([email.html](file:///Users/amaan/Desktop/Programming/go/hayabusa/templates/email.html)) using Go's `html/template` package.
4. **Orchestrator ([main.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/cmd/hayabusa/main.go))**: Connects the producer channel to consumer workers using a `sync.WaitGroup` to block until completion.

### Limitations of the Current Design
* **Memory and State Loss**: If the application crashes, we lose all progress. There is no record of who has already been sent an email.
* **No Segments/Targeting**: Every contact in the CSV gets the exact same email.
* **Single Campaign**: Only one dispatch run can exist at a time.
* **Fragile Error Handling**: If SMTP fails, the error is logged, and that recipient is permanently skipped.
* **Rigid Templates**: Adding a new design or tweaking text requires editing the source code files.
* **No Scheduling**: Campaigns run immediately upon command execution.
* **No User Interface**: Interacting with the application requires writing command-line operations.

---

## Proposed Improvements & Detailed Plan

### 1. Store the Contact List in a Database
To support scalability and persist state, we will migrate from the CSV file to an SQL database. We recommend SQLite for local development/embedded use cases, and PostgreSQL for distributed production deployments. We will design the schema using generic SQL compatible with both.

#### Database Schema (DDL)
```sql
-- Contacts Table
CREATE TABLE contacts (
    id TEXT PRIMARY KEY, -- UUID
    name TEXT NOT NULL,
    email TEXT UNIQUE NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Index for fast retrieval and validation
CREATE INDEX idx_contacts_email ON contacts(email);
```

#### Code Modifications
* Create a repository layer in a new package `internal/repository` to manage database operations.
* Replace the CSV-based [LoadRecipients](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/producer/producer.go#L10) with a database scanner.
* Add support for importing CSV lists directly into the `contacts` table via database transactions.

---

### 2. Add Segments
Segments allow groups of contacts to be categorized together (e.g., "Newsletter Subscribers", "Beta Testers", "Inactive Users").

#### Database Schema (DDL)
```sql
-- Segments Table
CREATE TABLE segments (
    id TEXT PRIMARY KEY, -- UUID
    name TEXT UNIQUE NOT NULL,
    description TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Many-to-Many Join Table
CREATE TABLE contact_segments (
    contact_id TEXT REFERENCES contacts(id) ON DELETE CASCADE,
    segment_id TEXT REFERENCES segments(id) ON DELETE CASCADE,
    PRIMARY KEY (contact_id, segment_id)
);

CREATE INDEX idx_contact_segments_segment ON contact_segments(segment_id);
```

#### Querying Segments
To load recipients from a specific segment in [producer.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/producer/producer.go), we will execute:
```sql
SELECT c.id, c.name, c.email 
FROM contacts c
JOIN contact_segments cs ON c.id = cs.contact_id
WHERE cs.segment_id = ?;
```

---

### 3. Multiple Campaigns
A campaign coordinates a target audience (Segment), a message layout (Template), and delivery metadata.

#### Database Schema (DDL)
```sql
-- Campaigns Table
CREATE TABLE campaigns (
    id TEXT PRIMARY KEY, -- UUID
    name TEXT NOT NULL,
    subject TEXT NOT NULL,
    template_id TEXT REFERENCES templates(id) ON DELETE SET NULL,
    segment_id TEXT REFERENCES segments(id) ON DELETE SET NULL,
    status TEXT NOT NULL CHECK(status IN ('DRAFT', 'SCHEDULED', 'SENDING', 'COMPLETED', 'FAILED')),
    scheduled_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Dispatch log tracking the delivery state of each recipient in a campaign
CREATE TABLE campaign_dispatches (
    id TEXT PRIMARY KEY, -- UUID
    campaign_id TEXT REFERENCES campaigns(id) ON DELETE CASCADE,
    contact_id TEXT REFERENCES contacts(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK(status IN ('PENDING', 'SENT', 'FAILED')),
    retry_count INTEGER DEFAULT 0,
    error_message TEXT,
    sent_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(campaign_id, contact_id)
);
```

#### Campaign Workflow
```mermaid
graph TD
    A[Create Campaign] --> B(Draft)
    B -->|Schedule / Dispatch| C(Scheduled)
    C -->|Triggered by Scheduler| D(Sending)
    D -->|Populate Dispatches & Worker Pool| E{All Sent?}
    E -->|Yes| F(Completed)
    E -->|No / Partial Failures| G(Failed / Partially Failed)
```

---

### 4. Handle Email Failures & Retries
Currently, errors in [EmailWorker](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/consumer/consumer.go#L14) are logged and skipped. We will implement structural error resilience and retry behaviors.

#### Implementation Mechanics
1. **Status Persistency**: When a campaign starts, insert dispatch rows into `campaign_dispatches` with status `'PENDING'`.
2. **Database-backed Queue**: Workers query the next batch of `'PENDING'` dispatches using database locking mechanisms (e.g. `FOR UPDATE SKIP LOCKED` for PostgreSQL or SQLite sequential transactions).
3. **Retry Strategy**:
   * If `smtp.SendMail` fails, log the error message in the dispatch row.
   * If it is a network error or rate limit (5xx SMTP error), increment `retry_count` and mark the dispatch as `'PENDING'` (or `'RETRY'`) to be picked up after a delay.
   * Apply **Exponential Backoff** with jitter:
     $$\text{Delay} = \text{Base Delay} \times 2^{\text{retry\_count}} + \text{jitter}$$
   * If `retry_count` reaches a maximum limit (e.g., 3), mark the status as `'FAILED'`.

---

### 5. Customize Email Templates
Instead of storing template layouts in local files like [email.html](file:///Users/amaan/Desktop/Programming/go/hayabusa/templates/email.html), templates should be dynamically managed via the database and configurable parameters.

#### Database Schema (DDL)
```sql
CREATE TABLE templates (
    id TEXT PRIMARY KEY, -- UUID
    name TEXT UNIQUE NOT NULL,
    subject_template TEXT NOT NULL,
    body_html TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

#### Code Modifications in Go
Modify [template.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/template/template.go) to dynamically execute strings instead of files:
```go
package template

import (
	"bytes"
	"html/template"
	"github.com/amaan-ur-rahemen/hayabusa/internal/types"
)

func ExecuteCustomTemplate(templateBody string, r types.Recipient) (string, error) {
	tmpl, err := template.New("dynamic_email").Parse(templateBody)
	if err != nil {
		return "", err
	}

	var body bytes.Buffer
	if err := tmpl.Execute(&body, r); err != nil {
		return "", err
	}

	return body.String(), nil
}
```

---

### 6. Schedule Campaigns
Campaigns should be able to run in the background at a predetermined date and time.

#### Architecture of the Scheduler
* We will initialize a background goroutine daemon in [main.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/cmd/hayabusa/main.go) that polls the database at periodic intervals (e.g., every 30 seconds).
* The scheduler queries the `campaigns` table for pending dispatches:
  ```sql
  SELECT id, name, template_id, segment_id 
  FROM campaigns 
  WHERE status = 'SCHEDULED' AND scheduled_at <= CURRENT_TIMESTAMP;
  ```
* For each due campaign:
  1. Transactionally update campaign status from `'SCHEDULED'` to `'SENDING'`.
  2. Populate the `campaign_dispatches` table with `'PENDING'` statuses.
  3. Spin up the worker pool to process the campaign.

---

### 7. Build a Frontend
A beautiful, highly interactive frontend web application will make managing campaigns simple.

```
+-------------------------------------------------------------+
|  [HAYABUSA]  Dashboard   Campaigns   Templates   Contacts   |
+-------------------------------------------------------------+
|  SYSTEM HEALTH: ONLINE             ACTIVE CAMPAIGNS: 2      |
|                                                             |
|  +---------------------+  +------------------------------+  |
|  | Delivery Progress   |  | Campaigns Overview           |  |
|  | [===========] 72%   |  | - Promo v2 (Sending)         |  |
|  | Sent: 140 | Fail: 2 |  | - Newsletter (Scheduled)     |  |
|  +---------------------+  +------------------------------+  |
|                                                             |
|  +-------------------------------------------------------+  |
|  | Live Delivery Statistics                              |  |
|  |   *   *    *                                          |  |
|  |  * * * *  * *    <-- Chart showing delivery throughput|  |
|  +-------------------------------------------------------+  |
+-------------------------------------------------------------+
```

#### Tech Stack
* **Backend API**: Restful endpoints built with Go, utilizing standard `net/http` router (or lightweight `github.com/go-chi/chi/v5`).
* **Frontend SPA**: React SPA (Vite-powered) built with TypeScript.
* **Styling**: Tailwind CSS for modern utility-first styling and theme responsiveness.
* **UI Library**: shadcn/ui (reusable components built on Radix UI primitives and Tailwind CSS) for highly polished, accessible, and premium elements (Cards, Buttons, Tables, Progress bars, Modals).

#### REST API Routes

| HTTP Verb | Path | Description |
|---|---|---|
| `GET` | `/api/stats` | Overall delivery performance and worker health |
| `GET` / `POST` | `/api/contacts` | Fetch and create contacts |
| `POST` | `/api/contacts/import` | Upload CSV and parse contacts into the database |
| `GET` / `POST` | `/api/segments` | Fetch and create contact segments |
| `GET` / `POST` | `/api/templates` | Fetch and create customization email templates |
| `GET` / `POST` | `/api/campaigns` | Manage campaigns (creation, execution state) |
| `POST` | `/api/campaigns/:id/dispatch` | Trigger campaign processing immediately |

---

## Step-by-Step Implementation Roadmap

The implementation plan is split into three phases to guarantee stability and minimize breaking changes.

### Phase 1: Database Foundation & Repository Layer (Milestone 1)
* [ ] Integrate database driver (`modernc.org/sqlite` or pgx/stdlib for PostgreSQL) in `go.mod`.
* [ ] Implement database connection manager and schema migrations in `internal/db`.
* [ ] Build repositories in `internal/repository` for:
  * Contacts (with bulk import support)
  * Segments (and junction assignments)
* [ ] Refactor [producer.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/producer/producer.go) to fetch contacts from SQLite instead of [email.csv](file:///Users/amaan/Desktop/Programming/go/hayabusa/email.csv).

### Phase 2: Campaign Scheduling & Retries (Milestone 2)
* [ ] Set up `templates` and `campaigns` tables.
* [ ] Re-engineer [template.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/template/template.go) to parse templates dynamically from database text.
* [ ] Refactor [consumer.go](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/consumer/consumer.go) to update `campaign_dispatches` table status on success/failure.
* [ ] Implement exponential backoff worker loops inside [EmailWorker](file:///Users/amaan/Desktop/Programming/go/hayabusa/internal/consumer/consumer.go#L14).
* [ ] Create a background scheduling daemon in `internal/scheduler` to run scheduled campaigns.

### Phase 3: REST API & React/Tailwind/shadcn Frontend (Milestone 3)
* [ ] Implement JSON REST HTTP API handler in `internal/api`.
* [ ] Setup Vite + React + TypeScript environment in a `/frontend` directory inside the project root.
* [ ] Install and configure Tailwind CSS and PostCSS in the `/frontend` directory.
* [ ] Initialize shadcn/ui components (`npx shadcn@latest init`) and install base components (`Button`, `Card`, `Table`, `Dialog`, `Progress`, `Select`, `Input`, `Toast`).
* [ ] Design UI pages using Tailwind CSS and shadcn/ui:
  * **Dashboard**: Key metrics (Sent, Failed, Success Rate) and active dispatch progress indicators.
  * **Campaigns**: Creation wizard (Segment, Template selection, Scheduler picker).
  * **Templates**: Rich HTML/CSS editor with inline preview.
  * **Contacts**: Grid view with segmentation filters and CSV upload handler.
* [ ] Final tests and deployment documentation.

