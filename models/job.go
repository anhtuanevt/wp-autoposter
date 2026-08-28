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
	ID              int64
	FilePath        string
	SiteKey         string
	Title           string
	Slug            string
	ScheduledAt     time.Time
	Status          JobStatus
	ErrorMsg        string
	WPPostID        int64
	WPPostURL       string
	Categories      string
	Tags            string
	ContentOverride string
	CTAText         string
	CTAURL          string
	CTAStyle        string
	Source          string
	AIVendor        string
	Language        string
	DraftMode       bool
	Topic           string
	Outline         string
	ContentType     string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
