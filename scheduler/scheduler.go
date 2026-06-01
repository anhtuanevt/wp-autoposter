package scheduler

import (
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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
	db    *db.DB
	cron  *cron.Cron
	LogCh chan LogEntry
}

func New(database *db.DB) *Scheduler {
	return &Scheduler{
		db:    database,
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

	site, ok, err := s.db.FindSiteByKey(job.SiteKey)
	if err != nil || !ok {
		s.failJob(job.ID, fmt.Sprintf("site key %q not found", job.SiteKey))
		return
	}

	parsed, err := parser.ParseFile(job.FilePath)
	if err != nil {
		s.failJob(job.ID, fmt.Sprintf("parse file: %v", err))
		return
	}

	client := wordpress.NewClient(site.URL, site.Username, site.AppPassword)


	replacements := map[string]string{}
	for _, localPath := range parsed.LocalImages {
		media, err := client.UploadLocalFile(localPath)
		if err != nil {
			s.log("WARN upload image %s: %v", localPath, err)
			continue
		}
		replacements[localPath] = media.SourceURL
		rel := "./" + filepath.Base(localPath)
		replacements[rel] = media.SourceURL
		s.log("Uploaded image %s → %s", filepath.Base(localPath), media.SourceURL)
	}

	content := parser.ReplaceImagePaths(parsed.ContentHTML, replacements)

	fm := parsed.Frontmatter
	if fm.CTA.URL != "" && fm.CTA.Text != "" {
		content += parser.RenderCTA(fm.CTA.Text, fm.CTA.URL, fm.CTA.Style)
	}

	featuredMediaID := 0
	if parsed.FeaturedLocal != "" {
		media, err := client.UploadLocalFile(parsed.FeaturedLocal)
		if err != nil {
			s.log("WARN upload featured image: %v", err)
		} else {
			featuredMediaID = media.ID
		}
	}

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

func (s *Scheduler) ProcessNow(id int64) {
	job, err := s.db.GetJob(id)
	if err != nil || job == nil {
		s.log("ERROR ProcessNow: job %d not found", id)
		return
	}
	if job.Status != models.StatusPending && job.Status != models.StatusFailed {
		s.log("SKIP ProcessNow: job %d status=%s", id, job.Status)
		return
	}
	go s.processJob(*job)
}

func (s *Scheduler) CalcNextScheduledTime(siteKey string) time.Time {
	intervalMin := 120
	if val := s.db.GetSetting("interval_minutes", "120"); val != "" {
		if n, err := strconv.Atoi(val); err == nil && n > 0 {
			intervalMin = n
		}
	}
	latest, found, err := s.db.GetLatestScheduledTime(siteKey)
	if err != nil || !found {
		return time.Now().Add(time.Minute)
	}
	next := latest.Add(time.Duration(intervalMin) * time.Minute)
	if next.Before(time.Now()) {
		return time.Now().Add(time.Minute)
	}
	return next
}
