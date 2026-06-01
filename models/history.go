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
