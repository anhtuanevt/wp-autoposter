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
