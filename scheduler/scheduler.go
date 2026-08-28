package scheduler

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"wp-autoposter/ai"
	"wp-autoposter/config"
	"wp-autoposter/db"
	"wp-autoposter/gdocs"
	"wp-autoposter/models"
	"wp-autoposter/parser"
	"wp-autoposter/wordpress"

	"github.com/robfig/cron/v3"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

type LogEntry struct {
	Time    time.Time
	Message string
}

type Scheduler struct {
	db    *db.DB
	cron  *cron.Cron
	cfg   *config.Config
	LogCh chan LogEntry
}

func New(database *db.DB, cfg *config.Config) *Scheduler {
	return &Scheduler{
		db:    database,
		cron:  cron.New(),
		cfg:   cfg,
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

	client := wordpress.NewClient(site.URL, site.Username, site.AppPassword)

	var content string
	var fm parser.Frontmatter
	featuredMediaID := 0

	if job.Source == "ai" && job.Topic != "" && job.AIVendor != "" && job.ContentOverride == "" {
		// AI-generated content
		generated, err := s.generateAIContent(job)
		if err != nil {
			s.failJob(job.ID, fmt.Sprintf("ai generate: %v", err))
			return
		}
		content = generated
	} else if job.ContentOverride != "" && strings.Contains(job.ContentOverride, "docs.google.com") {
		// Google Docs URL — fetch and convert
		docID, err := gdocs.ExtractDocID(job.ContentOverride)
		if err != nil {
			s.failJob(job.ID, fmt.Sprintf("extract gdocs id: %v", err))
			return
		}
		gdocsResult, err := gdocs.Fetch(docID)
		if err != nil {
			if s.cfg.AI.GDocsCredentialsFile != "" {
				gdocsResult, err = gdocs.FetchWithServiceAccount(docID, s.cfg.AI.GDocsCredentialsFile)
			}
			if err != nil {
				s.failJob(job.ID, fmt.Sprintf("fetch gdocs: %v", err))
				return
			}
		}
		content = gdocsResult.ContentHTML
		if gdocsResult.Title != "" && job.Title == "" {
			job.Title = gdocsResult.Title
		}
		if gdocsResult.CTAText != "" {
			job.CTAText = gdocsResult.CTAText
		}
		if gdocsResult.CTAURL != "" {
			job.CTAURL = gdocsResult.CTAURL
		}
	} else if job.ContentOverride != "" {
		// Manually overridden content — use directly
		content = job.ContentOverride
	} else {
		parsed, err := parser.ParseFile(job.FilePath)
		if err != nil {
			s.failJob(job.ID, fmt.Sprintf("parse file: %v", err))
			return
		}
		fm = parsed.Frontmatter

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

		content = parser.ReplaceImagePaths(parsed.ContentHTML, replacements)

		if fm.AffiliateDisclosure != "" {
			content = parser.RenderDisclosure(fm.AffiliateDisclosure) + content
		}
		if fm.CTA.Text != "" {
			if fm.CTA.URL != "" {
				content += parser.RenderCTA(fm.CTA.Text, fm.CTA.URL, fm.CTA.Style)
			} else {
				content += parser.RenderTextCTA(fm.CTA.Text)
			}
		}

		if parsed.FeaturedLocal != "" {
			media, err := client.UploadLocalFile(parsed.FeaturedLocal)
			if err != nil {
				s.log("WARN upload featured image: %v", err)
			} else {
				featuredMediaID = media.ID
			}
		}
	}

	slug := job.Slug
	if slug == "" {
		slug = fm.Slug
	}
	if slug == "" {
		slug = slugify(job.Title)
	}

	categories := fm.Categories
	if job.Categories != "" {
		categories = strings.Split(job.Categories, ",")
	}
	tags := fm.Tags
	if job.Tags != "" {
		tags = strings.Split(job.Tags, ",")
	}

	// Apply per-job CTA (overrides frontmatter CTA)
	ctaText := job.CTAText
	ctaURL := job.CTAURL
	ctaStyle := job.CTAStyle
	if ctaText == "" {
		ctaText = fm.CTA.Text
		ctaURL = fm.CTA.URL
		ctaStyle = fm.CTA.Style
	}
	if ctaText != "" {
		if ctaStyle == "" {
			ctaStyle = "button"
		}
		if ctaURL != "" {
			content += parser.RenderCTA(ctaText, ctaURL, ctaStyle)
		} else {
			content += parser.RenderTextCTA(ctaText)
		}
	}
	// Affiliate disclosure: if a CTA URL is set, prepend standard disclosure
	if ctaURL != "" && job.ContentOverride != "" {
		content = parser.RenderDisclosure("Bài viết có chứa liên kết affiliate. Nếu bạn mua hàng qua liên kết này, tôi có thể nhận được hoa hồng nhỏ — không phát sinh thêm chi phí cho bạn.") + content
	}

	postReq := &wordpress.CreatePostRequest{
		Title:         job.Title,
		Content:       content,
		Excerpt:       fm.MetaDescription,
		Status:        fm.Status,
		Slug:          slug,
		Categories:    categories,
		Tags:          tags,
		FeaturedMedia: featuredMediaID,
	}

	if postReq.Status == "" {
		if job.DraftMode {
			postReq.Status = "draft"
		} else {
			postReq.Status = "publish"
		}
	}

	post, err := client.CreatePost(postReq)
	if err != nil {
		s.failJob(job.ID, fmt.Sprintf("create post: %v", err))
		return
	}

	s.db.UpdateJobStatus(job.ID, models.StatusDone, "", int64(post.ID), post.Link)
	s.db.CreateHistory(&models.HistoryEntry{
		JobID: job.ID, Title: job.Title, SiteKey: job.SiteKey,
		WPPostID: int64(post.ID), WPPostURL: post.Link,
	})
	s.log("SUCCESS job %d published: %s", job.ID, post.Link)
}

func (s *Scheduler) generateAIContent(job models.Job) (string, error) {
	vendor := job.AIVendor
	if vendor == "" {
		vendor = s.cfg.AI.DefaultVendor
	}
	if vendor == "" {
		vendor = "openai"
	}

	language := job.Language
	if language == "" {
		language = s.cfg.AI.DefaultLanguage
	}

	contentType := ai.ContentType(job.ContentType)
	if contentType == "" {
		contentType = ai.ContentTypeProductReview
	}

	var gen ai.Generator
	switch vendor {
	case "claude":
		if s.cfg.AI.ClaudeAPIKey == "" {
			return "", fmt.Errorf("claude api key not configured")
		}
		gen = ai.NewClaude(s.cfg.AI.ClaudeAPIKey, s.cfg.AI.ClaudeModel)
	default:
		if s.cfg.AI.OpenAIAPIKey == "" {
			return "", fmt.Errorf("openai api key not configured")
		}
		gen = ai.NewOpenAI(s.cfg.AI.OpenAIAPIKey, s.cfg.AI.OpenAIModel)
	}

	req := &ai.GenerateRequest{
		Topic:       job.Topic,
		Outline:     job.Outline,
		ContentType: contentType,
		Language:    language,
	}

	resp, err := gen.Generate(context.Background(), req)
	if err != nil {
		return "", fmt.Errorf("ai generate (%s): %w", gen.Name(), err)
	}

	s.log("AI generated %d tokens via %s for job %d", resp.Tokens, gen.Name(), job.ID)

	var buf bytes.Buffer
	md := goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough),
	)
	if err := md.Convert([]byte(resp.Content), &buf); err != nil {
		return "", fmt.Errorf("markdown convert: %w", err)
	}

	return buf.String(), nil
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
