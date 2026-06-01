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
