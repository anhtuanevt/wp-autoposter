package models

import "time"

type Site struct {
	ID          int64
	Key         string
	Name        string
	URL         string
	Username    string
	AppPassword string
	CreatedAt   time.Time
}
