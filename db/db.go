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
			categories   TEXT    NOT NULL DEFAULT '',
			tags         TEXT    NOT NULL DEFAULT '',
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
		CREATE TABLE IF NOT EXISTS sites (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			key          TEXT    NOT NULL UNIQUE,
			name         TEXT    NOT NULL,
			url          TEXT    NOT NULL,
			username     TEXT    NOT NULL,
			app_password TEXT    NOT NULL,
			created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS settings (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);
	`)
	if err != nil {
		return err
	}
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN categories TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN tags TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN slug TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN content_override TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN cta_text TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN cta_url TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN cta_style TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN source TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN ai_vendor TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN language TEXT NOT NULL DEFAULT 'en'`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN draft_mode INTEGER NOT NULL DEFAULT 0`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN topic TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN outline TEXT NOT NULL DEFAULT ''`)
	conn.Exec(`ALTER TABLE queue_jobs ADD COLUMN content_type TEXT NOT NULL DEFAULT ''`)
	return err
}

// --- Sites ---

func (d *DB) ListSites() ([]models.Site, error) {
	rows, err := d.conn.Query(`SELECT id, key, name, url, username, app_password, created_at FROM sites ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sites []models.Site
	for rows.Next() {
		var s models.Site
		var raw string
		if err := rows.Scan(&s.ID, &s.Key, &s.Name, &s.URL, &s.Username, &s.AppPassword, &raw); err != nil {
			return nil, err
		}
		s.CreatedAt, _ = time.Parse("2006-01-02T15:04:05Z", raw)
		sites = append(sites, s)
	}
	return sites, rows.Err()
}

func (d *DB) FindSiteByKey(key string) (*models.Site, bool, error) {
	var s models.Site
	var raw string
	err := d.conn.QueryRow(`SELECT id, key, name, url, username, app_password, created_at FROM sites WHERE key=?`, key).
		Scan(&s.ID, &s.Key, &s.Name, &s.URL, &s.Username, &s.AppPassword, &raw)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	s.CreatedAt, _ = time.Parse("2006-01-02T15:04:05Z", raw)
	return &s, true, nil
}

func (d *DB) CreateSite(s *models.Site) error {
	_, err := d.conn.Exec(
		`INSERT INTO sites (key, name, url, username, app_password) VALUES (?, ?, ?, ?, ?)`,
		s.Key, s.Name, s.URL, s.Username, s.AppPassword,
	)
	return err
}

func (d *DB) UpdateSite(s *models.Site) error {
	_, err := d.conn.Exec(
		`UPDATE sites SET key=?, name=?, url=?, username=?, app_password=? WHERE id=?`,
		s.Key, s.Name, s.URL, s.Username, s.AppPassword, s.ID,
	)
	return err
}

func (d *DB) DeleteSite(id int64) error {
	_, err := d.conn.Exec(`DELETE FROM sites WHERE id=?`, id)
	return err
}

func (d *DB) CountSites() (int, error) {
	var n int
	err := d.conn.QueryRow(`SELECT COUNT(*) FROM sites`).Scan(&n)
	return n, err
}

// --- Settings ---

func (d *DB) GetSetting(key, defaultVal string) string {
	var val string
	err := d.conn.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&val)
	if err != nil {
		return defaultVal
	}
	return val
}

func (d *DB) SetSetting(key, value string) error {
	_, err := d.conn.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func (d *DB) CreateJob(j *models.Job) (int64, error) {
	draftMode := 0
	if j.DraftMode {
		draftMode = 1
	}
	res, err := d.conn.Exec(
		`INSERT INTO queue_jobs (file_path, site_key, title, slug, scheduled_at, status, categories, tags, content_override, cta_text, cta_url, cta_style, source, ai_vendor, language, draft_mode, topic, outline, content_type) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.FilePath, j.SiteKey, j.Title, j.Slug, j.ScheduledAt.UTC().Format(time.RFC3339), string(j.Status), j.Categories, j.Tags, j.ContentOverride, j.CTAText, j.CTAURL, j.CTAStyle, j.Source, j.AIVendor, j.Language, draftMode, j.Topic, j.Outline, j.ContentType,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) ListJobs() ([]models.Job, error) {
	rows, err := d.conn.Query(`SELECT id, file_path, site_key, title, slug, scheduled_at, status, error_msg, wp_post_id, wp_post_url, categories, tags, content_override, cta_text, cta_url, cta_style, source, ai_vendor, language, draft_mode, topic, outline, content_type, created_at, updated_at FROM queue_jobs ORDER BY scheduled_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanJobs(rows)
}

func (d *DB) GetJob(id int64) (*models.Job, error) {
	rows, err := d.conn.Query(
		`SELECT id, file_path, site_key, title, slug, scheduled_at, status, error_msg, wp_post_id, wp_post_url, categories, tags, content_override, cta_text, cta_url, cta_style, source, ai_vendor, language, draft_mode, topic, outline, content_type, created_at, updated_at FROM queue_jobs WHERE id=?`, id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs, err := scanJobs(rows)
	if err != nil || len(jobs) == 0 {
		return nil, err
	}
	return &jobs[0], nil
}

func (d *DB) GetDueJobs() ([]models.Job, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := d.conn.Query(
		`SELECT id, file_path, site_key, title, slug, scheduled_at, status, error_msg, wp_post_id, wp_post_url, categories, tags, content_override, cta_text, cta_url, cta_style, source, ai_vendor, language, draft_mode, topic, outline, content_type, created_at, updated_at FROM queue_jobs WHERE status = 'pending' AND scheduled_at <= ? ORDER BY scheduled_at ASC`,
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

func (d *DB) UpdateJob(j *models.Job) error {
	draftMode := 0
	if j.DraftMode {
		draftMode = 1
	}
	_, err := d.conn.Exec(
		`UPDATE queue_jobs SET title=?, slug=?, categories=?, tags=?, cta_text=?, cta_url=?, cta_style=?, content_override=?, source=?, ai_vendor=?, language=?, draft_mode=?, topic=?, outline=?, content_type=?, updated_at=? WHERE id=?`,
		j.Title, j.Slug, j.Categories, j.Tags, j.CTAText, j.CTAURL, j.CTAStyle, j.ContentOverride, j.Source, j.AIVendor, j.Language, draftMode, j.Topic, j.Outline, j.ContentType, time.Now().UTC().Format(time.RFC3339), j.ID,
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
		var draftMode int
		if err := rows.Scan(&j.ID, &j.FilePath, &j.SiteKey, &j.Title, &j.Slug, &scheduledRaw, (*string)(&j.Status), &j.ErrorMsg, &j.WPPostID, &j.WPPostURL, &j.Categories, &j.Tags, &j.ContentOverride, &j.CTAText, &j.CTAURL, &j.CTAStyle, &j.Source, &j.AIVendor, &j.Language, &draftMode, &j.Topic, &j.Outline, &j.ContentType, &createdRaw, &updatedRaw); err != nil {
			return nil, err
		}
		j.DraftMode = draftMode != 0
		j.ScheduledAt, _ = time.Parse(time.RFC3339, scheduledRaw)
		j.CreatedAt, _ = time.Parse(time.RFC3339, createdRaw)
		j.UpdatedAt, _ = time.Parse(time.RFC3339, updatedRaw)
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}
