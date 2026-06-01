# WP Autoposter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Go monolith CLI + web server that reads Markdown files with YAML frontmatter and auto-posts them to one or more WordPress sites on a schedule, with image upload, CTA injection, and a real-time web UI.

**Architecture:** Single Go binary embeds a chi HTTP server (web UI + SSE logs) and a robfig/cron scheduler that ticks every minute to drain a SQLite-backed queue. The parser reads `.md` files, uploads local images to WP Media Library, replaces paths with WP URLs, appends a CTA block, then POSTs to WP REST API.

**Tech Stack:** Go 1.22 · `modernc.org/sqlite` (pure-Go SQLite, no CGO) · `github.com/go-chi/chi/v5` · `github.com/robfig/cron/v3` · `gopkg.in/yaml.v3` · `github.com/yuin/goldmark` · HTMX 1.9 CDN · Tailwind CDN

---

## File Map

| File | Responsibility |
|------|---------------|
| `main.go` | Wire all components, start server + scheduler |
| `config/config.go` | Load & validate `config.yaml` → `Config` struct |
| `db/db.go` | SQLite init, schema migration, CRUD for jobs + history |
| `models/job.go` | `Job` struct, `JobStatus` constants |
| `models/history.go` | `HistoryEntry` struct |
| `parser/parser.go` | Parse `.md` frontmatter, markdown→HTML, extract image paths, render CTA HTML |
| `wordpress/client.go` | `Client` struct, Basic Auth, `Ping()` |
| `wordpress/media.go` | `UploadLocalFile()`, detect local vs URL images |
| `wordpress/post.go` | `ResolveTaxonomies()`, `CreatePost()` |
| `scheduler/scheduler.go` | `Scheduler` struct, `Start()`, `processJob()` pipeline |
| `web/handlers.go` | All HTTP handlers: sites, queue, history, logs SSE, add-to-queue |
| `web/templates/*.html` | HTMX + Tailwind templates (layout, sites, queue, history, logs) |

---

## Task 1: Project Scaffold

**Files:**
- Create: `go.mod`
- Create: `config.yaml` (example)

- [ ] **Step 1: Init Go module**

```bash
cd /Users/bruce/Desktop/1products/wp-autoposter
go mod init wp-autoposter
```

Expected: `go.mod` created with `module wp-autoposter`

- [ ] **Step 2: Add dependencies**

```bash
go get modernc.org/sqlite
go get github.com/go-chi/chi/v5
go get github.com/robfig/cron/v3
go get gopkg.in/yaml.v3
go get github.com/yuin/goldmark
```

- [ ] **Step 3: Create example config.yaml**

```yaml
server:
  port: 8080

queue:
  interval_minutes: 120

sites:
  - key: my-blog
    name: "Blog Chính"
    url: https://myblog.com
    username: bruce
    app_password: xxxx-xxxx-xxxx-xxxx-xxxx-xxxx

  - key: review-site
    name: "Site Review"
    url: https://reviews.example.com
    username: bruce
    app_password: yyyy-yyyy-yyyy-yyyy-yyyy-yyyy
```

- [ ] **Step 4: Commit**

```bash
git init
git add go.mod go.sum config.yaml
git commit -m "feat: init wp-autoposter project"
```

---

## Task 2: Config Loading

**Files:**
- Create: `config/config.go`
- Create: `config/config_test.go`
- Create: `testdata/config_valid.yaml`

- [ ] **Step 1: Write failing test**

Create `config/config_test.go`:

```go
package config_test

import (
	"testing"
	"wp-autoposter/config"
)

func TestLoad_Valid(t *testing.T) {
	cfg, err := config.Load("../testdata/config_valid.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.Server.Port)
	}
	if len(cfg.Sites) != 1 {
		t.Errorf("expected 1 site, got %d", len(cfg.Sites))
	}
	if cfg.Sites[0].Key != "test-blog" {
		t.Errorf("expected key test-blog, got %s", cfg.Sites[0].Key)
	}
	if cfg.Queue.IntervalMinutes != 60 {
		t.Errorf("expected interval 60, got %d", cfg.Queue.IntervalMinutes)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := config.Load("nonexistent.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}
```

Create `testdata/config_valid.yaml`:

```yaml
server:
  port: 8080
queue:
  interval_minutes: 60
sites:
  - key: test-blog
    name: "Test Blog"
    url: https://test.example.com
    username: admin
    app_password: test-pass-word
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/bruce/Desktop/1products/wp-autoposter
go test ./config/... -v
```

Expected: compile error (package not found)

- [ ] **Step 3: Implement config.go**

Create `config/config.go`:

```go
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server ServerConfig `yaml:"server"`
	Queue  QueueConfig  `yaml:"queue"`
	Sites  []SiteConfig `yaml:"sites"`
}

type ServerConfig struct {
	Port int `yaml:"port"`
}

type QueueConfig struct {
	IntervalMinutes int `yaml:"interval_minutes"`
}

type SiteConfig struct {
	Key         string `yaml:"key"`
	Name        string `yaml:"name"`
	URL         string `yaml:"url"`
	Username    string `yaml:"username"`
	AppPassword string `yaml:"app_password"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Queue.IntervalMinutes == 0 {
		cfg.Queue.IntervalMinutes = 120
	}
	return &cfg, nil
}

func (c *Config) FindSite(key string) (*SiteConfig, bool) {
	for i := range c.Sites {
		if c.Sites[i].Key == key {
			return &c.Sites[i], true
		}
	}
	return nil, false
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./config/... -v
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add config/ testdata/
git commit -m "feat: config loading from yaml"
```

---

## Task 3: Models

**Files:**
- Create: `models/job.go`
- Create: `models/history.go`

- [ ] **Step 1: Create models/job.go**

```go
package models

import "time"

type JobStatus string

const (
	StatusPending    JobStatus = "pending"
	StatusProcessing JobStatus = "processing"
	StatusDone       JobStatus = "done"
	StatusFailed     JobStatus = "failed"
)

type Job struct {
	ID          int64
	FilePath    string
	SiteKey     string
	Title       string
	ScheduledAt time.Time
	Status      JobStatus
	ErrorMsg    string
	WPPostID    int64
	WPPostURL   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
```

- [ ] **Step 2: Create models/history.go**

```go
package models

import "time"

type HistoryEntry struct {
	ID          int64
	JobID       int64
	Title       string
	SiteKey     string
	WPPostID    int64
	WPPostURL   string
	PublishedAt time.Time
}
```

- [ ] **Step 3: Commit**

```bash
git add models/
git commit -m "feat: Job and HistoryEntry models"
```

---

## Task 4: Database Layer

**Files:**
- Create: `db/db.go`
- Create: `db/db_test.go`

- [ ] **Step 1: Write failing tests**

Create `db/db_test.go`:

```go
package db_test

import (
	"testing"
	"time"
	"wp-autoposter/db"
	"wp-autoposter/models"
)

func TestDB_JobCRUD(t *testing.T) {
	d, err := db.Init(":memory:")
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	defer d.Close()

	job := &models.Job{
		FilePath:    "/tmp/test.md",
		SiteKey:     "my-blog",
		Title:       "Test Post",
		ScheduledAt: time.Now().Add(time.Hour),
		Status:      models.StatusPending,
	}

	id, err := d.CreateJob(job)
	if err != nil {
		t.Fatalf("create job: %v", err)
	}
	if id == 0 {
		t.Fatal("expected non-zero id")
	}

	jobs, err := d.ListJobs()
	if err != nil {
		t.Fatalf("list jobs: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	if jobs[0].Title != "Test Post" {
		t.Errorf("expected title 'Test Post', got %s", jobs[0].Title)
	}

	err = d.UpdateJobStatus(id, models.StatusDone, "", 42, "https://example.com/post/1")
	if err != nil {
		t.Fatalf("update job: %v", err)
	}

	jobs, _ = d.ListJobs()
	if jobs[0].Status != models.StatusDone {
		t.Errorf("expected status done, got %s", jobs[0].Status)
	}
}

func TestDB_PendingJobs(t *testing.T) {
	d, _ := db.Init(":memory:")
	defer d.Close()

	past := &models.Job{
		FilePath: "/tmp/past.md", SiteKey: "blog", Title: "Past",
		ScheduledAt: time.Now().Add(-time.Minute), Status: models.StatusPending,
	}
	future := &models.Job{
		FilePath: "/tmp/future.md", SiteKey: "blog", Title: "Future",
		ScheduledAt: time.Now().Add(time.Hour), Status: models.StatusPending,
	}
	d.CreateJob(past)
	d.CreateJob(future)

	due, err := d.GetDueJobs()
	if err != nil {
		t.Fatalf("get due jobs: %v", err)
	}
	if len(due) != 1 {
		t.Fatalf("expected 1 due job, got %d", len(due))
	}
	if due[0].Title != "Past" {
		t.Errorf("expected 'Past', got %s", due[0].Title)
	}
}

func TestDB_HistoryCRUD(t *testing.T) {
	d, _ := db.Init(":memory:")
	defer d.Close()

	entry := &models.HistoryEntry{
		JobID: 1, Title: "Published Post", SiteKey: "my-blog",
		WPPostID: 99, WPPostURL: "https://myblog.com/post/99",
	}
	if err := d.CreateHistory(entry); err != nil {
		t.Fatalf("create history: %v", err)
	}

	history, err := d.ListHistory()
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(history) != 1 || history[0].WPPostID != 99 {
		t.Fatalf("unexpected history: %+v", history)
	}
}
```

- [ ] **Step 2: Run to verify it fails**

```bash
go test ./db/... -v
```

Expected: compile error

- [ ] **Step 3: Implement db.go**

Create `db/db.go`:

```go
package db

import (
	"database/sql"
	"fmt"
	"time"
	"wp-autoposter/models"

	_ "modernc.org/sqlite"
)

type DB struct {
	conn *sql.DB
}

func Init(dsn string) (*DB, error) {
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := migrate(conn); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &DB{conn: conn}, nil
}

func (d *DB) Close() error { return d.conn.Close() }

func migrate(conn *sql.DB) error {
	_, err := conn.Exec(`
		CREATE TABLE IF NOT EXISTS queue_jobs (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			file_path    TEXT    NOT NULL,
			site_key     TEXT    NOT NULL,
			title        TEXT    NOT NULL,
			scheduled_at DATETIME NOT NULL,
			status       TEXT    NOT NULL DEFAULT 'pending',
			error_msg    TEXT    NOT NULL DEFAULT '',
			wp_post_id   INTEGER NOT NULL DEFAULT 0,
			wp_post_url  TEXT    NOT NULL DEFAULT '',
			created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS history (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id       INTEGER NOT NULL,
			title        TEXT    NOT NULL,
			site_key     TEXT    NOT NULL,
			wp_post_id   INTEGER NOT NULL,
			wp_post_url  TEXT    NOT NULL,
			published_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`)
	return err
}

func (d *DB) CreateJob(j *models.Job) (int64, error) {
	res, err := d.conn.Exec(
		`INSERT INTO queue_jobs (file_path, site_key, title, scheduled_at, status) VALUES (?, ?, ?, ?, ?)`,
		j.FilePath, j.SiteKey, j.Title, j.ScheduledAt.UTC().Format(time.RFC3339), string(j.Status),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) ListJobs() ([]models.Job, error) {
	rows, err := d.conn.Query(`SELECT id, file_path, site_key, title, scheduled_at, status, error_msg, wp_post_id, wp_post_url, created_at, updated_at FROM queue_jobs ORDER BY scheduled_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanJobs(rows)
}

func (d *DB) GetDueJobs() ([]models.Job, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := d.conn.Query(
		`SELECT id, file_path, site_key, title, scheduled_at, status, error_msg, wp_post_id, wp_post_url, created_at, updated_at FROM queue_jobs WHERE status = 'pending' AND scheduled_at <= ? ORDER BY scheduled_at ASC`,
		now,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanJobs(rows)
}

func (d *DB) UpdateJobStatus(id int64, status models.JobStatus, errMsg string, wpPostID int64, wpPostURL string) error {
	_, err := d.conn.Exec(
		`UPDATE queue_jobs SET status=?, error_msg=?, wp_post_id=?, wp_post_url=?, updated_at=? WHERE id=?`,
		string(status), errMsg, wpPostID, wpPostURL, time.Now().UTC().Format(time.RFC3339), id,
	)
	return err
}

func (d *DB) DeleteJob(id int64) error {
	_, err := d.conn.Exec(`DELETE FROM queue_jobs WHERE id=?`, id)
	return err
}

func (d *DB) GetLatestScheduledTime(siteKey string) (time.Time, bool, error) {
	var raw string
	err := d.conn.QueryRow(
		`SELECT scheduled_at FROM queue_jobs WHERE site_key=? AND status IN ('pending','processing') ORDER BY scheduled_at DESC LIMIT 1`,
		siteKey,
	).Scan(&raw)
	if err == sql.ErrNoRows {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	t, err := time.Parse(time.RFC3339, raw)
	return t, true, err
}

func (d *DB) CreateHistory(e *models.HistoryEntry) error {
	_, err := d.conn.Exec(
		`INSERT INTO history (job_id, title, site_key, wp_post_id, wp_post_url) VALUES (?, ?, ?, ?, ?)`,
		e.JobID, e.Title, e.SiteKey, e.WPPostID, e.WPPostURL,
	)
	return err
}

func (d *DB) ListHistory() ([]models.HistoryEntry, error) {
	rows, err := d.conn.Query(`SELECT id, job_id, title, site_key, wp_post_id, wp_post_url, published_at FROM history ORDER BY published_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []models.HistoryEntry
	for rows.Next() {
		var e models.HistoryEntry
		var raw string
		if err := rows.Scan(&e.ID, &e.JobID, &e.Title, &e.SiteKey, &e.WPPostID, &e.WPPostURL, &raw); err != nil {
			return nil, err
		}
		e.PublishedAt, _ = time.Parse("2006-01-02T15:04:05Z", raw)
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func scanJobs(rows *sql.Rows) ([]models.Job, error) {
	var jobs []models.Job
	for rows.Next() {
		var j models.Job
		var scheduledRaw, createdRaw, updatedRaw string
		if err := rows.Scan(&j.ID, &j.FilePath, &j.SiteKey, &j.Title, &scheduledRaw, (*string)(&j.Status), &j.ErrorMsg, &j.WPPostID, &j.WPPostURL, &createdRaw, &updatedRaw); err != nil {
			return nil, err
		}
		j.ScheduledAt, _ = time.Parse(time.RFC3339, scheduledRaw)
		j.CreatedAt, _ = time.Parse(time.RFC3339, createdRaw)
		j.UpdatedAt, _ = time.Parse(time.RFC3339, updatedRaw)
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}
```

- [ ] **Step 4: Run tests**

```bash
go test ./db/... -v
```

Expected: all 3 tests PASS

- [ ] **Step 5: Commit**

```bash
git add db/ models/
git commit -m "feat: SQLite db layer with job queue and history CRUD"
```

---

## Task 5: Markdown Parser

**Files:**
- Create: `parser/parser.go`
- Create: `parser/parser_test.go`
- Create: `testdata/sample.md`
- Create: `testdata/images/cover.png` (1x1 white PNG placeholder)

- [ ] **Step 1: Write failing tests**

Create `parser/parser_test.go`:

```go
package parser_test

import (
	"strings"
	"testing"
	"wp-autoposter/parser"
)

func TestParse_Frontmatter(t *testing.T) {
	p, err := parser.ParseFile("../testdata/sample.md")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p.Frontmatter.Title != "Sample Post" {
		t.Errorf("title: got %q", p.Frontmatter.Title)
	}
	if p.Frontmatter.Site != "my-blog" {
		t.Errorf("site: got %q", p.Frontmatter.Site)
	}
	if p.Frontmatter.CTA.Style != "button" {
		t.Errorf("cta style: got %q", p.Frontmatter.CTA.Style)
	}
}

func TestParse_ContentHTML(t *testing.T) {
	p, _ := parser.ParseFile("../testdata/sample.md")
	if !strings.Contains(p.ContentHTML, "<h1>") && !strings.Contains(p.ContentHTML, "<p>") {
		t.Error("expected HTML in content")
	}
}

func TestParse_LocalImages(t *testing.T) {
	p, _ := parser.ParseFile("../testdata/sample.md")
	if len(p.LocalImages) == 0 {
		t.Error("expected at least one local image")
	}
	for _, img := range p.LocalImages {
		if strings.HasPrefix(img, "http") {
			t.Errorf("local images should not contain URLs: %s", img)
		}
	}
}

func TestRenderCTA_Button(t *testing.T) {
	html := parser.RenderCTA("Click me", "https://example.com", "button")
	if !strings.Contains(html, "https://example.com") {
		t.Error("CTA missing URL")
	}
	if !strings.Contains(html, "Click me") {
		t.Error("CTA missing text")
	}
	if !strings.Contains(html, "background") {
		t.Error("button style should have background")
	}
}

func TestRenderCTA_Text(t *testing.T) {
	html := parser.RenderCTA("Click me", "https://example.com", "text")
	if !strings.Contains(html, "<a ") {
		t.Error("text CTA should have anchor tag")
	}
	if strings.Contains(html, "background:#") {
		t.Error("text style should not have background")
	}
}
```

Create `testdata/sample.md`:

```markdown
---
title: "Sample Post"
site: my-blog
status: publish
categories: [Tech, AI]
tags: [go, automation]
slug: sample-post

cta:
  text: "Try it free →"
  url: "https://example.com/tool"
  style: button

featured_image: ./images/cover.png
---

# Hello World

This is the content.

![Local image](./images/cover.png)
![Remote image](https://cdn.example.com/photo.jpg)
```

Create a 1x1 white PNG for testing:

```bash
mkdir -p /Users/bruce/Desktop/1products/wp-autoposter/testdata/images
# Create minimal valid PNG (1x1 white pixel)
printf '\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde\x00\x00\x00\x0cIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82' > /Users/bruce/Desktop/1products/wp-autoposter/testdata/images/cover.png
```

- [ ] **Step 2: Run tests to verify fail**

```bash
go test ./parser/... -v
```

Expected: compile error

- [ ] **Step 3: Implement parser.go**

Create `parser/parser.go`:

```go
package parser

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"gopkg.in/yaml.v3"
)

type Frontmatter struct {
	Title         string    `yaml:"title"`
	Site          string    `yaml:"site"`
	Status        string    `yaml:"status"`
	Scheduled     string    `yaml:"scheduled"`
	Categories    []string  `yaml:"categories"`
	Tags          []string  `yaml:"tags"`
	Slug          string    `yaml:"slug"`
	CTA           CTAConfig `yaml:"cta"`
	FeaturedImage string    `yaml:"featured_image"`
}

type CTAConfig struct {
	Text  string `yaml:"text"`
	URL   string `yaml:"url"`
	Style string `yaml:"style"`
}

type ParsedPost struct {
	Frontmatter   Frontmatter
	ContentHTML   string
	LocalImages   []string
	FeaturedLocal string
	ScheduledTime time.Time
	Dir           string
}

var imgRegex = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]+)\)`)

func ParseFile(filePath string) (*ParsedPost, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	fm, body, err := splitFrontmatter(data)
	if err != nil {
		return nil, fmt.Errorf("split frontmatter: %w", err)
	}

	var front Frontmatter
	if err := yaml.Unmarshal(fm, &front); err != nil {
		return nil, fmt.Errorf("parse frontmatter: %w", err)
	}

	dir := filepath.Dir(filePath)
	localImages := extractLocalImages(body, dir)

	var buf bytes.Buffer
	if err := goldmark.Convert(body, &buf); err != nil {
		return nil, fmt.Errorf("markdown convert: %w", err)
	}

	var scheduledTime time.Time
	if front.Scheduled != "" {
		scheduledTime, err = time.ParseInLocation("2006-01-02 15:04", front.Scheduled, time.Local)
		if err != nil {
			return nil, fmt.Errorf("parse scheduled time: %w", err)
		}
	}

	featuredLocal := ""
	if front.FeaturedImage != "" && !strings.HasPrefix(front.FeaturedImage, "http") {
		featuredLocal = filepath.Join(dir, front.FeaturedImage)
	}

	return &ParsedPost{
		Frontmatter:   front,
		ContentHTML:   buf.String(),
		LocalImages:   localImages,
		FeaturedLocal: featuredLocal,
		ScheduledTime: scheduledTime,
		Dir:           dir,
	}, nil
}

func splitFrontmatter(data []byte) (fm []byte, body []byte, err error) {
	s := string(data)
	if !strings.HasPrefix(s, "---") {
		return nil, data, nil
	}
	parts := strings.SplitN(s[3:], "---", 2)
	if len(parts) != 2 {
		return nil, data, fmt.Errorf("invalid frontmatter: missing closing ---")
	}
	return []byte(parts[0]), []byte(strings.TrimLeft(parts[1], "\n\r")), nil
}

func extractLocalImages(body []byte, dir string) []string {
	matches := imgRegex.FindAllSubmatch(body, -1)
	var locals []string
	for _, m := range matches {
		path := string(m[2])
		if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
			continue
		}
		abs := filepath.Join(dir, path)
		locals = append(locals, abs)
	}
	return locals
}

func ReplaceImagePaths(html string, replacements map[string]string) string {
	for local, wpURL := range replacements {
		html = strings.ReplaceAll(html, local, wpURL)
	}
	return html
}

func RenderCTA(text, url, style string) string {
	if style == "button" {
		return fmt.Sprintf(`<div style="margin-top:2rem;padding:1.5rem;background:#f8f9fa;border-radius:8px;text-align:center;"><a href="%s" style="display:inline-block;padding:0.75rem 2rem;background:#2563eb;color:#fff;text-decoration:none;border-radius:6px;font-weight:600;">%s</a></div>`, url, text)
	}
	return fmt.Sprintf(`<div style="margin-top:2rem;"><a href="%s">%s</a></div>`, url, text)
}
```

- [ ] **Step 4: Run tests**

```bash
go test ./parser/... -v
```

Expected: all tests PASS

- [ ] **Step 5: Commit**

```bash
git add parser/ testdata/
git commit -m "feat: markdown parser with frontmatter, image extraction, CTA render"
```

---

## Task 6: WordPress Client + Media Upload

**Files:**
- Create: `wordpress/client.go`
- Create: `wordpress/media.go`
- Create: `wordpress/client_test.go`

- [ ] **Step 1: Write failing tests**

Create `wordpress/client_test.go`:

```go
package wordpress_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"wp-autoposter/wordpress"
)

func TestClient_Ping_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wp-json/wp/v2/users/me" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{"id": 1, "name": "admin"})
		} else {
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := wordpress.NewClient(srv.URL, "admin", "test-pass")
	if err := c.Ping(); err != nil {
		t.Fatalf("expected ping to succeed: %v", err)
	}
}

func TestClient_Ping_Unauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := wordpress.NewClient(srv.URL, "admin", "wrong-pass")
	if err := c.Ping(); err == nil {
		t.Fatal("expected error for unauthorized")
	}
}

func TestIsLocalPath(t *testing.T) {
	cases := []struct {
		path  string
		local bool
	}{
		{"./images/photo.png", true},
		{"images/photo.png", true},
		{"https://cdn.example.com/photo.png", false},
		{"http://example.com/img.jpg", false},
	}
	for _, c := range cases {
		got := wordpress.IsLocalPath(c.path)
		if got != c.local {
			t.Errorf("IsLocalPath(%q) = %v, want %v", c.path, got, c.local)
		}
	}
}

func TestUploadLocalFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wp-json/wp/v2/media" && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]any{
				"id":         42,
				"source_url": "https://myblog.com/wp-content/uploads/cover.png",
			})
		}
	}))
	defer srv.Close()

	tmpFile := filepath.Join(t.TempDir(), "cover.png")
	os.WriteFile(tmpFile, []byte("fake png"), 0644)

	c := wordpress.NewClient(srv.URL, "admin", "pass")
	media, err := c.UploadLocalFile(tmpFile)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if media.ID != 42 {
		t.Errorf("expected media id 42, got %d", media.ID)
	}
	if media.SourceURL != "https://myblog.com/wp-content/uploads/cover.png" {
		t.Errorf("unexpected source_url: %s", media.SourceURL)
	}
}
```

- [ ] **Step 2: Run to verify fail**

```bash
go test ./wordpress/... -v
```

Expected: compile error

- [ ] **Step 3: Implement client.go**

Create `wordpress/client.go`:

```go
package wordpress

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	BaseURL     string
	Username    string
	AppPassword string
	HTTP        *http.Client
}

type WPMedia struct {
	ID        int    `json:"id"`
	SourceURL string `json:"source_url"`
}

type WPPost struct {
	ID   int    `json:"id"`
	Link string `json:"link"`
}

type WPTerm struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func NewClient(baseURL, username, appPassword string) *Client {
	return &Client{
		BaseURL:     baseURL,
		Username:    username,
		AppPassword: appPassword,
		HTTP:        &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) newRequest(method, path string) (*http.Request, error) {
	req, err := http.NewRequest(method, c.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.Username, c.AppPassword)
	return req, nil
}

func (c *Client) Ping() error {
	req, err := c.newRequest(http.MethodGet, "/wp-json/wp/v2/users/me")
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("ping request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ping failed: HTTP %d", resp.StatusCode)
	}
	return nil
}

func decodeJSON(resp *http.Response, v any) error {
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(v)
}
```

- [ ] **Step 4: Implement media.go**

Create `wordpress/media.go`:

```go
package wordpress

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func IsLocalPath(path string) bool {
	return !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://")
}

func (c *Client) UploadLocalFile(filePath string) (*WPMedia, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file %s: %w", filePath, err)
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	req, err := http.NewRequest(http.MethodPost, c.BaseURL+"/wp-json/wp/v2/media", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.Username, c.AppPassword)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(filePath)))

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upload request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("upload failed HTTP %d: %s", resp.StatusCode, string(body))
	}

	var media WPMedia
	if err := decodeJSON(resp, &media); err != nil {
		return nil, fmt.Errorf("decode media response: %w", err)
	}
	return &media, nil
}
```

- [ ] **Step 5: Run tests**

```bash
go test ./wordpress/... -v
```

Expected: all tests PASS

- [ ] **Step 6: Commit**

```bash
git add wordpress/
git commit -m "feat: WordPress client with ping and media upload"
```

---

## Task 7: WordPress Post Creation

**Files:**
- Create: `wordpress/post.go`
- Create: `wordpress/post_test.go`

- [ ] **Step 1: Write failing tests**

Create `wordpress/post_test.go`:

```go
package wordpress_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"wp-autoposter/wordpress"
)

func TestCreatePost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wp-json/wp/v2/categories":
			json.NewEncoder(w).Encode([]wordpress.WPTerm{{ID: 5, Name: "Tech", Slug: "tech"}})
		case "/wp-json/wp/v2/tags":
			json.NewEncoder(w).Encode([]wordpress.WPTerm{{ID: 10, Name: "go", Slug: "go"}})
		case "/wp-json/wp/v2/posts":
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(wordpress.WPPost{ID: 101, Link: "https://myblog.com/?p=101"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := wordpress.NewClient(srv.URL, "admin", "pass")
	req := &wordpress.CreatePostRequest{
		Title:      "Test Post",
		Content:    "<p>Hello</p>",
		Status:     "publish",
		Categories: []string{"Tech"},
		Tags:       []string{"go"},
	}
	post, err := c.CreatePost(req)
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if post.ID != 101 {
		t.Errorf("expected post ID 101, got %d", post.ID)
	}
}
```

- [ ] **Step 2: Run to verify fail**

```bash
go test ./wordpress/... -run TestCreatePost -v
```

Expected: compile error

- [ ] **Step 3: Implement post.go**

Create `wordpress/post.go`:

```go
package wordpress

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type CreatePostRequest struct {
	Title         string
	Content       string
	Status        string
	Slug          string
	Categories    []string
	Tags          []string
	FeaturedMedia int
}

type createPostBody struct {
	Title         string `json:"title"`
	Content       string `json:"content"`
	Status        string `json:"status"`
	Slug          string `json:"slug,omitempty"`
	Categories    []int  `json:"categories,omitempty"`
	Tags          []int  `json:"tags,omitempty"`
	FeaturedMedia int    `json:"featured_media,omitempty"`
}

func (c *Client) CreatePost(req *CreatePostRequest) (*WPPost, error) {
	catIDs, err := c.resolveTerms("categories", req.Categories)
	if err != nil {
		return nil, fmt.Errorf("resolve categories: %w", err)
	}
	tagIDs, err := c.resolveTerms("tags", req.Tags)
	if err != nil {
		return nil, fmt.Errorf("resolve tags: %w", err)
	}

	body := createPostBody{
		Title:         req.Title,
		Content:       req.Content,
		Status:        req.Status,
		Slug:          req.Slug,
		Categories:    catIDs,
		Tags:          tagIDs,
		FeaturedMedia: req.FeaturedMedia,
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequest(http.MethodPost, c.BaseURL+"/wp-json/wp/v2/posts", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	httpReq.SetBasicAuth(c.Username, c.AppPassword)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("post request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("create post HTTP %d: %s", resp.StatusCode, string(b))
	}

	var post WPPost
	if err := json.NewDecoder(resp.Body).Decode(&post); err != nil {
		return nil, fmt.Errorf("decode post response: %w", err)
	}
	return &post, nil
}

func (c *Client) resolveTerms(taxonomy string, names []string) ([]int, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var ids []int
	for _, name := range names {
		id, err := c.findOrCreateTerm(taxonomy, name)
		if err != nil {
			return nil, fmt.Errorf("term %q: %w", name, err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (c *Client) findOrCreateTerm(taxonomy, name string) (int, error) {
	searchURL := fmt.Sprintf("%s/wp-json/wp/v2/%s?search=%s", c.BaseURL, taxonomy, url.QueryEscape(name))
	req, _ := http.NewRequest(http.MethodGet, searchURL, nil)
	req.SetBasicAuth(c.Username, c.AppPassword)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	var terms []WPTerm
	if err := decodeJSON(resp, &terms); err != nil {
		return 0, err
	}
	for _, t := range terms {
		if t.Name == name || t.Slug == name {
			return t.ID, nil
		}
	}

	// Create term
	data, _ := json.Marshal(map[string]string{"name": name})
	createReq, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/wp-json/wp/v2/%s", c.BaseURL, taxonomy), bytes.NewReader(data))
	createReq.SetBasicAuth(c.Username, c.AppPassword)
	createReq.Header.Set("Content-Type", "application/json")

	createResp, err := c.HTTP.Do(createReq)
	if err != nil {
		return 0, err
	}
	var created WPTerm
	if err := decodeJSON(createResp, &created); err != nil {
		return 0, err
	}
	return created.ID, nil
}
```

- [ ] **Step 4: Run all WordPress tests**

```bash
go test ./wordpress/... -v
```

Expected: all tests PASS

- [ ] **Step 5: Commit**

```bash
git add wordpress/post.go wordpress/post_test.go
git commit -m "feat: WordPress post creation with category/tag resolution"
```

---

## Task 8: Scheduler

**Files:**
- Create: `scheduler/scheduler.go`

- [ ] **Step 1: Create scheduler.go**

```go
package scheduler

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"
	"wp-autoposter/config"
	"wp-autoposter/db"
	"wp-autoposter/models"
	"wp-autoposter/parser"
	"wp-autoposter/wordpress"

	"github.com/robfig/cron/v3"
)

type LogEntry struct {
	Time    time.Time
	Message string
}

type Scheduler struct {
	db     *db.DB
	cfg    *config.Config
	cron   *cron.Cron
	LogCh  chan LogEntry
}

func New(database *db.DB, cfg *config.Config) *Scheduler {
	return &Scheduler{
		db:    database,
		cfg:   cfg,
		cron:  cron.New(),
		LogCh: make(chan LogEntry, 100),
	}
}

func (s *Scheduler) Start() {
	s.cron.AddFunc("* * * * *", s.tick)
	s.cron.Start()
	s.log("Scheduler started, checking queue every minute")
}

func (s *Scheduler) Stop() { s.cron.Stop() }

func (s *Scheduler) log(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	log.Println(msg)
	entry := LogEntry{Time: time.Now(), Message: msg}
	select {
	case s.LogCh <- entry:
	default:
	}
}

func (s *Scheduler) tick() {
	jobs, err := s.db.GetDueJobs()
	if err != nil {
		s.log("ERROR get due jobs: %v", err)
		return
	}
	if len(jobs) == 0 {
		return
	}
	s.log("Found %d due job(s)", len(jobs))
	for _, job := range jobs {
		s.processJob(job)
	}
}

func (s *Scheduler) processJob(job models.Job) {
	s.log("Processing job %d: %s", job.ID, job.Title)
	s.db.UpdateJobStatus(job.ID, models.StatusProcessing, "", 0, "")

	site, ok := s.cfg.FindSite(job.SiteKey)
	if !ok {
		s.failJob(job.ID, fmt.Sprintf("site key %q not found in config", job.SiteKey))
		return
	}

	parsed, err := parser.ParseFile(job.FilePath)
	if err != nil {
		s.failJob(job.ID, fmt.Sprintf("parse file: %v", err))
		return
	}

	client := wordpress.NewClient(site.URL, site.Username, site.AppPassword)

	// Upload local images and collect replacements
	replacements := map[string]string{}
	for _, localPath := range parsed.LocalImages {
		media, err := client.UploadLocalFile(localPath)
		if err != nil {
			s.log("WARN upload image %s: %v", localPath, err)
			continue
		}
		// Replace both absolute and relative references in HTML
		replacements[localPath] = media.SourceURL
		rel := "./" + filepath.Base(localPath)
		replacements[rel] = media.SourceURL
		s.log("Uploaded image %s → %s", filepath.Base(localPath), media.SourceURL)
	}

	content := parser.ReplaceImagePaths(parsed.ContentHTML, replacements)

	// Append CTA
	fm := parsed.Frontmatter
	if fm.CTA.URL != "" && fm.CTA.Text != "" {
		content += parser.RenderCTA(fm.CTA.Text, fm.CTA.URL, fm.CTA.Style)
	}

	// Upload featured image
	featuredMediaID := 0
	if parsed.FeaturedLocal != "" {
		media, err := client.UploadLocalFile(parsed.FeaturedLocal)
		if err != nil {
			s.log("WARN upload featured image: %v", err)
		} else {
			featuredMediaID = media.ID
		}
	}

	// Determine slug
	slug := fm.Slug
	if slug == "" {
		slug = slugify(fm.Title)
	}

	postReq := &wordpress.CreatePostRequest{
		Title:         fm.Title,
		Content:       content,
		Status:        fm.Status,
		Slug:          slug,
		Categories:    fm.Categories,
		Tags:          fm.Tags,
		FeaturedMedia: featuredMediaID,
	}

	if postReq.Status == "" {
		postReq.Status = "publish"
	}

	post, err := client.CreatePost(postReq)
	if err != nil {
		s.failJob(job.ID, fmt.Sprintf("create post: %v", err))
		return
	}

	s.db.UpdateJobStatus(job.ID, models.StatusDone, "", int64(post.ID), post.Link)
	s.db.CreateHistory(&models.HistoryEntry{
		JobID: job.ID, Title: fm.Title, SiteKey: job.SiteKey,
		WPPostID: int64(post.ID), WPPostURL: post.Link,
	})
	s.log("SUCCESS job %d published: %s", job.ID, post.Link)
}

func (s *Scheduler) failJob(id int64, errMsg string) {
	s.log("FAIL job %d: %s", id, errMsg)
	s.db.UpdateJobStatus(id, models.StatusFailed, errMsg, 0, "")
}

func slugify(s string) string {
	s = strings.ToLower(s)
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, s)
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return strings.Trim(s, "-")
}

// CalcNextScheduledTime returns when the next queued post should be scheduled
// for a given site, based on existing queue and interval config.
func (s *Scheduler) CalcNextScheduledTime(siteKey string) time.Time {
	latest, found, err := s.db.GetLatestScheduledTime(siteKey)
	if err != nil || !found {
		return time.Now().Add(time.Minute)
	}
	interval := time.Duration(s.cfg.Queue.IntervalMinutes) * time.Minute
	next := latest.Add(interval)
	if next.Before(time.Now()) {
		return time.Now().Add(time.Minute)
	}
	return next
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./scheduler/...
```

Expected: no errors

- [ ] **Step 3: Commit**

```bash
git add scheduler/
git commit -m "feat: scheduler with cron tick, job pipeline, image upload, CTA inject"
```

---

## Task 9: HTML Templates

**Files:**
- Create: `web/templates/layout.html`
- Create: `web/templates/sites.html`
- Create: `web/templates/queue.html`
- Create: `web/templates/history.html`
- Create: `web/templates/logs.html`

- [ ] **Step 1: Create layout.html**

Create `web/templates/layout.html`:

```html
<!DOCTYPE html>
<html lang="vi">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>WP Autoposter</title>
  <script src="https://cdn.tailwindcss.com"></script>
  <script src="https://unpkg.com/htmx.org@1.9.12"></script>
</head>
<body class="bg-gray-50 text-gray-900 min-h-screen">
  <nav class="bg-white border-b border-gray-200 px-6 py-3 flex items-center gap-6">
    <span class="font-bold text-blue-600 text-lg">WP Autoposter</span>
    <a href="/sites" class="text-sm text-gray-600 hover:text-blue-600">Sites</a>
    <a href="/queue" class="text-sm text-gray-600 hover:text-blue-600">Queue</a>
    <a href="/history" class="text-sm text-gray-600 hover:text-blue-600">History</a>
    <a href="/logs" class="text-sm text-gray-600 hover:text-blue-600">Logs</a>
  </nav>
  <main class="max-w-5xl mx-auto px-6 py-8">
    {{template "content" .}}
  </main>
</body>
</html>
```

- [ ] **Step 2: Create sites.html**

Create `web/templates/sites.html`:

```html
{{define "content"}}
<h1 class="text-2xl font-bold mb-6">WordPress Sites</h1>
<div class="grid gap-4">
  {{range .Sites}}
  <div class="bg-white rounded-lg border border-gray-200 p-4 flex items-center justify-between">
    <div>
      <div class="font-semibold">{{.Name}} <span class="text-xs text-gray-400 ml-2">{{.Key}}</span></div>
      <div class="text-sm text-gray-500">{{.URL}}</div>
    </div>
    <div hx-get="/api/ping/{{.Key}}" hx-trigger="load" hx-swap="innerHTML">
      <span class="text-xs text-gray-400">Checking...</span>
    </div>
  </div>
  {{end}}
</div>
<p class="mt-4 text-sm text-gray-400">Thêm site: chỉnh sửa <code>config.yaml</code> rồi restart.</p>
{{end}}
```

- [ ] **Step 3: Create queue.html**

Create `web/templates/queue.html`:

```html
{{define "content"}}
<div class="flex items-center justify-between mb-6">
  <h1 class="text-2xl font-bold">Queue</h1>
  <button onclick="document.getElementById('add-form').classList.toggle('hidden')"
    class="bg-blue-600 text-white px-4 py-2 rounded-lg text-sm font-medium hover:bg-blue-700">
    + Add Post
  </button>
</div>

<div id="add-form" class="hidden bg-white border border-gray-200 rounded-lg p-4 mb-6">
  <form hx-post="/api/queue/add" hx-target="#queue-table" hx-swap="outerHTML" enctype="multipart/form-data">
    <div class="grid grid-cols-2 gap-4">
      <div>
        <label class="text-sm font-medium text-gray-700">File .md</label>
        <input type="file" name="file" accept=".md" required class="mt-1 block w-full text-sm border border-gray-300 rounded px-3 py-2">
      </div>
      <div>
        <label class="text-sm font-medium text-gray-700">Site</label>
        <select name="site_key" required class="mt-1 block w-full text-sm border border-gray-300 rounded px-3 py-2">
          {{range .Sites}}<option value="{{.Key}}">{{.Name}}</option>{{end}}
        </select>
      </div>
      <div>
        <label class="text-sm font-medium text-gray-700">Scheduled (để trống = queue tự động)</label>
        <input type="datetime-local" name="scheduled" class="mt-1 block w-full text-sm border border-gray-300 rounded px-3 py-2">
      </div>
    </div>
    <button type="submit" class="mt-4 bg-blue-600 text-white px-4 py-2 rounded text-sm font-medium hover:bg-blue-700">Add to Queue</button>
  </form>
</div>

<div id="queue-table">
  {{template "queue-rows" .}}
</div>
{{end}}

{{define "queue-rows"}}
<table class="w-full bg-white rounded-lg border border-gray-200 text-sm">
  <thead class="bg-gray-50 border-b border-gray-200">
    <tr>
      <th class="text-left px-4 py-3 font-medium text-gray-600">Title</th>
      <th class="text-left px-4 py-3 font-medium text-gray-600">Site</th>
      <th class="text-left px-4 py-3 font-medium text-gray-600">Scheduled</th>
      <th class="text-left px-4 py-3 font-medium text-gray-600">Status</th>
      <th class="px-4 py-3"></th>
    </tr>
  </thead>
  <tbody class="divide-y divide-gray-100">
    {{range .Jobs}}
    <tr>
      <td class="px-4 py-3 font-medium">{{.Title}}</td>
      <td class="px-4 py-3 text-gray-500">{{.SiteKey}}</td>
      <td class="px-4 py-3 text-gray-500">{{.ScheduledAt.Format "02/01 15:04"}}</td>
      <td class="px-4 py-3">
        {{if eq (string .Status) "pending"}}<span class="bg-yellow-100 text-yellow-700 px-2 py-0.5 rounded text-xs">pending</span>
        {{else if eq (string .Status) "processing"}}<span class="bg-blue-100 text-blue-700 px-2 py-0.5 rounded text-xs">processing</span>
        {{else if eq (string .Status) "done"}}<span class="bg-green-100 text-green-700 px-2 py-0.5 rounded text-xs">done</span>
        {{else}}<span class="bg-red-100 text-red-700 px-2 py-0.5 rounded text-xs">failed</span>{{end}}
      </td>
      <td class="px-4 py-3 text-right">
        {{if eq (string .Status) "failed"}}
        <button hx-post="/api/queue/retry/{{.ID}}" hx-target="#queue-table" hx-swap="outerHTML"
          class="text-xs text-blue-600 hover:underline mr-3">Retry</button>
        {{end}}
        {{if ne (string .Status) "done"}}
        <button hx-delete="/api/queue/{{.ID}}" hx-target="#queue-table" hx-swap="outerHTML" hx-confirm="Xóa job này?"
          class="text-xs text-red-500 hover:underline">Cancel</button>
        {{end}}
      </td>
    </tr>
    {{else}}
    <tr><td colspan="5" class="px-4 py-8 text-center text-gray-400">Queue trống</td></tr>
    {{end}}
  </tbody>
</table>
{{end}}
```

- [ ] **Step 4: Create history.html**

Create `web/templates/history.html`:

```html
{{define "content"}}
<h1 class="text-2xl font-bold mb-6">History</h1>
<table class="w-full bg-white rounded-lg border border-gray-200 text-sm">
  <thead class="bg-gray-50 border-b border-gray-200">
    <tr>
      <th class="text-left px-4 py-3 font-medium text-gray-600">Title</th>
      <th class="text-left px-4 py-3 font-medium text-gray-600">Site</th>
      <th class="text-left px-4 py-3 font-medium text-gray-600">Published</th>
      <th class="text-left px-4 py-3 font-medium text-gray-600">Link</th>
    </tr>
  </thead>
  <tbody class="divide-y divide-gray-100">
    {{range .History}}
    <tr>
      <td class="px-4 py-3 font-medium">{{.Title}}</td>
      <td class="px-4 py-3 text-gray-500">{{.SiteKey}}</td>
      <td class="px-4 py-3 text-gray-500">{{.PublishedAt.Format "02/01/2006 15:04"}}</td>
      <td class="px-4 py-3"><a href="{{.WPPostURL}}" target="_blank" class="text-blue-600 hover:underline">View →</a></td>
    </tr>
    {{else}}
    <tr><td colspan="4" class="px-4 py-8 text-center text-gray-400">Chưa có bài nào được đăng</td></tr>
    {{end}}
  </tbody>
</table>
{{end}}
```

- [ ] **Step 5: Create logs.html**

Create `web/templates/logs.html`:

```html
{{define "content"}}
<h1 class="text-2xl font-bold mb-4">Live Logs</h1>
<div id="log-box" class="bg-gray-900 text-green-400 font-mono text-xs rounded-lg p-4 h-96 overflow-y-auto">
  <div id="log-entries"></div>
</div>
<script>
  const es = new EventSource('/api/logs/stream');
  const box = document.getElementById('log-entries');
  es.onmessage = (e) => {
    const line = document.createElement('div');
    line.textContent = e.data;
    box.appendChild(line);
    document.getElementById('log-box').scrollTop = 99999;
  };
</script>
{{end}}
```

- [ ] **Step 6: Commit**

```bash
git add web/templates/
git commit -m "feat: HTMX + Tailwind templates for sites, queue, history, logs"
```

---

## Task 10: Web Handlers

**Files:**
- Create: `web/handlers.go`

- [ ] **Step 1: Create handlers.go**

Create `web/handlers.go`:

```go
package web

import (
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"wp-autoposter/config"
	"wp-autoposter/db"
	"wp-autoposter/models"
	"wp-autoposter/parser"
	"wp-autoposter/scheduler"
	"wp-autoposter/wordpress"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	DB        *db.DB
	Config    *config.Config
	Scheduler *scheduler.Scheduler
	tmpl      *template.Template
}

func NewHandler(database *db.DB, cfg *config.Config, sched *scheduler.Scheduler) (*Handler, error) {
	funcMap := template.FuncMap{
		"string": func(v any) string { return fmt.Sprintf("%v", v) },
	}
	tmpl, err := template.New("").Funcs(funcMap).ParseGlob("web/templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	return &Handler{DB: database, Config: cfg, Scheduler: sched, tmpl: tmpl}, nil
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/queue", http.StatusFound)
	})
	r.Get("/sites", h.SitesPage)
	r.Get("/queue", h.QueuePage)
	r.Get("/history", h.HistoryPage)
	r.Get("/logs", h.LogsPage)

	r.Get("/api/ping/{key}", h.PingSite)
	r.Post("/api/queue/add", h.AddToQueue)
	r.Delete("/api/queue/{id}", h.DeleteJob)
	r.Post("/api/queue/retry/{id}", h.RetryJob)
	r.Get("/api/logs/stream", h.LogsStream)
}

func (h *Handler) render(w http.ResponseWriter, name string, data any) {
	if err := h.tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *Handler) SitesPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "layout.html", map[string]any{"Sites": h.Config.Sites})
}

func (h *Handler) QueuePage(w http.ResponseWriter, r *http.Request) {
	jobs, _ := h.DB.ListJobs()
	h.render(w, "layout.html", map[string]any{"Sites": h.Config.Sites, "Jobs": jobs})
}

func (h *Handler) HistoryPage(w http.ResponseWriter, r *http.Request) {
	history, _ := h.DB.ListHistory()
	h.render(w, "layout.html", map[string]any{"History": history})
}

func (h *Handler) LogsPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "layout.html", map[string]any{})
}

func (h *Handler) PingSite(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	site, ok := h.Config.FindSite(key)
	if !ok {
		w.Write([]byte(`<span class="text-xs text-red-500">not found</span>`))
		return
	}
	c := wordpress.NewClient(site.URL, site.Username, site.AppPassword)
	if err := c.Ping(); err != nil {
		w.Write([]byte(`<span class="text-xs text-red-500">● Offline</span>`))
		return
	}
	w.Write([]byte(`<span class="text-xs text-green-600">● Online</span>`))
}

func (h *Handler) AddToQueue(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(10 << 20)
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	siteKey := r.FormValue("site_key")
	scheduledStr := r.FormValue("scheduled")

	// Save uploaded file to data/uploads/
	uploadDir := "data/uploads"
	os.MkdirAll(uploadDir, 0755)
	dest := filepath.Join(uploadDir, header.Filename)
	f, err := os.Create(dest)
	if err != nil {
		http.Error(w, "save file failed", http.StatusInternalServerError)
		return
	}
	io.Copy(f, file)
	f.Close()

	// Parse to get title
	parsed, err := parser.ParseFile(dest)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse md: %v", err), http.StatusBadRequest)
		return
	}

	// Determine scheduled time
	var scheduledAt time.Time
	if scheduledStr != "" {
		scheduledAt, _ = time.ParseInLocation("2006-01-02T15:04", scheduledStr, time.Local)
	}
	if scheduledAt.IsZero() {
		scheduledAt = h.Scheduler.CalcNextScheduledTime(siteKey)
	}

	job := &models.Job{
		FilePath:    dest,
		SiteKey:     siteKey,
		Title:       parsed.Frontmatter.Title,
		ScheduledAt: scheduledAt,
		Status:      models.StatusPending,
	}
	h.DB.CreateJob(job)

	// Return updated queue table
	jobs, _ := h.DB.ListJobs()
	h.render(w, "queue-rows", map[string]any{"Jobs": jobs})
}

func (h *Handler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	h.DB.DeleteJob(id)
	jobs, _ := h.DB.ListJobs()
	h.render(w, "queue-rows", map[string]any{"Jobs": jobs})
}

func (h *Handler) RetryJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	h.DB.UpdateJobStatus(id, models.StatusPending, "", 0, "")
	jobs, _ := h.DB.ListJobs()
	h.render(w, "queue-rows", map[string]any{"Jobs": jobs})
}

func (h *Handler) LogsStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}
	fmt.Fprintf(w, "data: [connected] log stream started\n\n")
	flusher.Flush()
	for {
		select {
		case entry := <-h.Scheduler.LogCh:
			line := strings.ReplaceAll(entry.Message, "\n", " ")
			fmt.Fprintf(w, "data: [%s] %s\n\n", entry.Time.Format("15:04:05"), line)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}
```

- [ ] **Step 2: Verify compilation**

```bash
go build ./web/...
```

Expected: no errors

- [ ] **Step 3: Commit**

```bash
git add web/handlers.go
git commit -m "feat: web handlers for sites, queue, history, logs SSE"
```

---

## Task 11: main.go — Wire Everything

**Files:**
- Create: `main.go`

- [ ] **Step 1: Create main.go**

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"wp-autoposter/config"
	"wp-autoposter/db"
	"wp-autoposter/scheduler"
	"wp-autoposter/web"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfgPath := "config.yaml"
	if len(os.Args) > 1 {
		cfgPath = os.Args[1]
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	os.MkdirAll("data", 0755)
	database, err := db.Init("data/wp-autoposter.db")
	if err != nil {
		log.Fatalf("init db: %v", err)
	}
	defer database.Close()

	sched := scheduler.New(database, cfg)
	sched.Start()
	defer sched.Stop()

	handler, err := web.NewHandler(database, cfg, sched)
	if err != nil {
		log.Fatalf("init web handler: %v", err)
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	handler.Routes(r)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("WP Autoposter running at http://localhost%s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
```

- [ ] **Step 2: Build the binary**

```bash
cd /Users/bruce/Desktop/1products/wp-autoposter
go build -o wp-autoposter .
```

Expected: `wp-autoposter` binary created, no errors

- [ ] **Step 3: Smoke test**

```bash
./wp-autoposter config.yaml
```

Open browser at `http://localhost:8080` — should see the Queue page.
Open `http://localhost:8080/sites` — should see site list with ping status.
Open `http://localhost:8080/logs` — should see live log terminal.
Stop with Ctrl+C.

- [ ] **Step 4: Commit**

```bash
git add main.go
git commit -m "feat: main.go wires config, db, scheduler, web server"
```

---

## Task 12: Deploy Files

**Files:**
- Create: `Makefile`
- Create: `deploy/wp-autoposter.service`
- Create: `.gitignore`

- [ ] **Step 1: Create Makefile**

```makefile
.PHONY: build test run clean

build:
	go build -o wp-autoposter .

test:
	go test ./... -v

run: build
	./wp-autoposter config.yaml

clean:
	rm -f wp-autoposter

# Cross-compile for Linux VPS
build-linux:
	GOOS=linux GOARCH=amd64 go build -o wp-autoposter-linux .
```

- [ ] **Step 2: Create systemd service file**

Create `deploy/wp-autoposter.service`:

```ini
[Unit]
Description=WP Autoposter
After=network.target

[Service]
Type=simple
User=ubuntu
WorkingDirectory=/opt/wp-autoposter
ExecStart=/opt/wp-autoposter/wp-autoposter config.yaml
Restart=always
RestartSec=5
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

VPS setup commands (run on VPS after scp):

```bash
# Copy files to VPS
scp wp-autoposter-linux user@vps:/opt/wp-autoposter/wp-autoposter
scp config.yaml user@vps:/opt/wp-autoposter/config.yaml

# Install systemd service
sudo cp deploy/wp-autoposter.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable wp-autoposter
sudo systemctl start wp-autoposter

# Check status
sudo systemctl status wp-autoposter
sudo journalctl -u wp-autoposter -f
```

- [ ] **Step 3: Create .gitignore**

```
wp-autoposter
wp-autoposter-linux
data/
*.db
```

- [ ] **Step 4: Run all tests**

```bash
go test ./... -v
```

Expected: all tests PASS

- [ ] **Step 5: Final commit**

```bash
git add Makefile deploy/ .gitignore
git commit -m "feat: Makefile, systemd service file, .gitignore"
```

---

## Self-Review Checklist

- [x] **Config loading** → Task 2
- [x] **Multi-site support** → Task 2 (`FindSite`), Task 8 (scheduler uses site key)
- [x] **Markdown frontmatter parse** → Task 5 (`ParseFile`)
- [x] **Local image upload** → Task 6 (`UploadLocalFile`), Task 8 (scheduler pipeline)
- [x] **URL image pass-through** → Task 8 (`IsLocalPath` check in scheduler)
- [x] **Featured image** → Task 8 (`FeaturedLocal` → upload → `FeaturedMedia` ID)
- [x] **CTA append** → Task 5 (`RenderCTA`), Task 8 (appended to content)
- [x] **Specific-time schedule** → Task 4 (`GetDueJobs`), Task 5 (`ParseFile` returns `ScheduledTime`)
- [x] **Queue-auto schedule** → Task 8 (`CalcNextScheduledTime`), Task 10 (`AddToQueue` handler)
- [x] **Category/tag resolution** → Task 7 (`resolveTerms`, `findOrCreateTerm`)
- [x] **Sites page + ping** → Task 9 (template), Task 10 (`PingSite`)
- [x] **Queue page + add/cancel/retry** → Task 9 (template), Task 10 (handlers)
- [x] **History page** → Task 9, Task 10
- [x] **Live logs SSE** → Task 8 (`LogCh`), Task 9 (template), Task 10 (`LogsStream`)
- [x] **Single binary build** → Task 11
- [x] **VPS deploy** → Task 12 (systemd service + Makefile)
