package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"wp-autoposter/ai"
	"wp-autoposter/db"
	"wp-autoposter/gdocs"
	"wp-autoposter/models"
	"wp-autoposter/parser"
	"wp-autoposter/scheduler"
	"wp-autoposter/wordpress"

	"github.com/go-chi/chi/v5"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

type Handler struct {
	DB        *db.DB
	Scheduler *scheduler.Scheduler
	funcMap   template.FuncMap
	sessions  *sessionStore
	username  string
	password  string
	dataDir   string
}

func NewHandler(database *db.DB, sched *scheduler.Scheduler, username, password, dataDir string) (*Handler, error) {
	return &Handler{
		DB:        database,
		Scheduler: sched,
		funcMap: template.FuncMap{
			"string": func(v any) string { return fmt.Sprintf("%v", v) },
			"short":  shortString,
			"split":  strings.Split,
			"or":     func(a, b any) bool { return toBool(a) || toBool(b) },
		},
		sessions: newSessionStore(),
		username: username,
		password: password,
		dataDir:  dataDir,
	}, nil
}

func shortString(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	return strings.TrimSpace(s[:limit]) + "..."
}

func toBool(v any) bool {
	switch val := v.(type) {
	case string:
		return val != ""
	case bool:
		return val
	default:
		return false
	}
}

// render parses layout + page template so each page gets its own {{define "content"}}.
func (h *Handler) render(w http.ResponseWriter, page string, data any) {
	tmpl, err := template.New("layout.html").Funcs(h.funcMap).ParseFiles(
		"web/templates/layout.html",
		"web/templates/"+page+".html",
	)
	if err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := tmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// renderPartial renders a named define inside a page template (for HTMX swaps).
func (h *Handler) renderPartial(w http.ResponseWriter, page, name string, data any) {
	tmpl, err := template.New("").Funcs(h.funcMap).ParseFiles("web/templates/" + page + ".html")
	if err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// renderStandalone renders a page that has its own full HTML (no layout).
func (h *Handler) renderStandalone(w http.ResponseWriter, page string, data any) {
	tmpl, err := template.New("").Funcs(h.funcMap).ParseFiles("web/templates/" + page + ".html")
	if err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := tmpl.ExecuteTemplate(w, page+".html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *Handler) Routes(r chi.Router) {
	// Public routes
	r.Get("/login", h.LoginPage)
	r.Post("/login", h.DoLogin)

	// Protected routes
	r.Group(func(r chi.Router) {
		r.Use(h.requireAuth)

		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/queue", http.StatusFound)
		})
		r.Post("/logout", h.DoLogout)

		r.Get("/sites", h.SitesPage)
		r.Get("/queue", h.QueuePage)
		r.Get("/history", h.HistoryPage)
		r.Get("/logs", h.LogsPage)
		r.Get("/settings", h.SettingsPage)
		r.Get("/generate", h.GeneratePage)
		r.Get("/gdocs", h.GDocsPage)

		// Sites CRUD
		r.Post("/api/sites", h.CreateSite)
		r.Post("/api/sites/{id}", h.UpdateSite)
		r.Delete("/api/sites/{id}", h.DeleteSite)
		r.Get("/api/ping/{key}", h.PingSite)
		r.Get("/api/terms/{key}/{taxonomy}", h.ListTerms)

		// Queue
		r.Post("/api/queue/add", h.AddToQueue)
		r.Post("/api/queue/load-file", h.LoadFile)
		r.Post("/api/queue/create", h.CreateJobFromEditor)
		r.Get("/api/queue/{id}/edit", h.EditJob)
		r.Post("/api/queue/{id}/update", h.UpdateJobMeta)
		r.Delete("/api/queue/{id}", h.DeleteJob)
		r.Post("/api/queue/retry/{id}", h.RetryJob)
		r.Post("/api/queue/post-now/{id}", h.PostNow)

		// AI Generate + Google Docs
		r.Post("/api/ai/generate", h.AIGenerate)
		r.Post("/api/gdocs/fetch", h.GDocsFetch)
		r.Post("/api/queue/create-ai", h.CreateJobFromAI)

		// Logs + Settings
		r.Get("/api/logs/stream", h.LogsStream)
		r.Post("/api/settings", h.SaveSettings)
	})
}

func (h *Handler) SitesPage(w http.ResponseWriter, r *http.Request) {
	sites, _ := h.DB.ListSites()
	h.render(w, "sites", map[string]any{"Page": "sites", "Sites": sites})
}

func (h *Handler) QueuePage(w http.ResponseWriter, r *http.Request) {
	jobs, _ := h.DB.ListJobs()
	sites, _ := h.DB.ListSites()
	h.render(w, "queue", map[string]any{"Page": "queue", "Sites": sites, "Jobs": jobs})
}

func (h *Handler) HistoryPage(w http.ResponseWriter, r *http.Request) {
	history, _ := h.DB.ListHistory()
	h.render(w, "history", map[string]any{"Page": "history", "History": history})
}

func (h *Handler) LogsPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "logs", map[string]any{"Page": "logs"})
}

func (h *Handler) SettingsPage(w http.ResponseWriter, r *http.Request) {
	interval := h.DB.GetSetting("interval_minutes", "120")
	h.render(w, "settings", map[string]any{
		"Page":            "settings",
		"IntervalMinutes": interval,
	})
}

// --- Sites CRUD ---

func (h *Handler) CreateSite(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	site := &models.Site{
		Key:         strings.TrimSpace(r.FormValue("key")),
		Name:        strings.TrimSpace(r.FormValue("name")),
		URL:         strings.TrimSpace(r.FormValue("url")),
		Username:    strings.TrimSpace(r.FormValue("username")),
		AppPassword: strings.TrimSpace(r.FormValue("app_password")),
	}
	if err := h.DB.CreateSite(site); err != nil {
		http.Error(w, "Lỗi tạo site: "+err.Error(), http.StatusBadRequest)
		return
	}
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "sites", "site-rows", map[string]any{"Sites": sites})
}

func (h *Handler) UpdateSite(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	r.ParseForm()
	site := &models.Site{
		ID:          id,
		Key:         strings.TrimSpace(r.FormValue("key")),
		Name:        strings.TrimSpace(r.FormValue("name")),
		URL:         strings.TrimSpace(r.FormValue("url")),
		Username:    strings.TrimSpace(r.FormValue("username")),
		AppPassword: strings.TrimSpace(r.FormValue("app_password")),
	}
	if err := h.DB.UpdateSite(site); err != nil {
		http.Error(w, "Lỗi cập nhật site: "+err.Error(), http.StatusBadRequest)
		return
	}
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "sites", "site-rows", map[string]any{"Sites": sites})
}

func (h *Handler) DeleteSite(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	h.DB.DeleteSite(id)
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "sites", "site-rows", map[string]any{"Sites": sites})
}

func (h *Handler) PingSite(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	site, ok, _ := h.DB.FindSiteByKey(key)
	if !ok {
		w.Write([]byte(`<span class="text-xs text-red-500">not found</span>`))
		return
	}
	c := wordpress.NewClient(site.URL, site.Username, site.AppPassword)
	if err := c.Ping(); err != nil {
		w.Write([]byte(fmt.Sprintf(`<span class="text-xs text-red-500" title="%s">● Offline</span>`, html.EscapeString(err.Error()))))
		return
	}
	w.Write([]byte(`<span class="text-xs text-green-600">● Online</span>`))
}

// --- Queue ---

func (h *Handler) ListTerms(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	taxonomy := chi.URLParam(r, "taxonomy")
	if taxonomy != "categories" && taxonomy != "tags" {
		http.Error(w, "invalid taxonomy", http.StatusBadRequest)
		return
	}
	site, ok, _ := h.DB.FindSiteByKey(key)
	if !ok {
		http.Error(w, "site not found", http.StatusNotFound)
		return
	}
	c := wordpress.NewClient(site.URL, site.Username, site.AppPassword)
	var terms []wordpress.WPTermWithCount
	var err error
	if taxonomy == "categories" {
		terms, err = c.ListCategories()
	} else {
		terms, err = c.ListTags()
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(terms)
}

// --- Queue (original) ---

// AddToQueue handles batch upload of multiple .md/.zip files.
func (h *Handler) AddToQueue(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(200 << 20)
	siteKey := r.FormValue("site_key")
	uploadDir := h.dataDir + "/uploads"
	os.MkdirAll(uploadDir, 0755)

	fileHeaders := r.MultipartForm.File["files"]
	if len(fileHeaders) == 0 {
		http.Error(w, "no files", http.StatusBadRequest)
		return
	}

	for _, fh := range fileHeaders {
		file, err := fh.Open()
		if err != nil {
			continue
		}
		mdPath, err := h.saveUploadedFile(file, fh.Filename, uploadDir)
		file.Close()
		if err != nil || mdPath == "" {
			continue
		}
		parsed, err := parser.ParseFile(mdPath)
		if err != nil {
			continue
		}
		job := &models.Job{
			FilePath:    mdPath,
			SiteKey:     siteKey,
			Title:       parsed.Frontmatter.Title,
			Slug:        parsed.Frontmatter.Slug,
			ScheduledAt: h.Scheduler.CalcNextScheduledTime(siteKey),
			Status:      models.StatusPending,
			Categories:  strings.Join(parsed.Frontmatter.Categories, ","),
			Tags:        strings.Join(parsed.Frontmatter.Tags, ","),
			CTAText:     parsed.Frontmatter.CTA.Text,
			CTAURL:      parsed.Frontmatter.CTA.URL,
			CTAStyle:    parsed.Frontmatter.CTA.Style,
		}
		h.DB.CreateJob(job)
	}

	jobs, _ := h.DB.ListJobs()
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "queue", "queue-rows", map[string]any{"Jobs": jobs, "Sites": sites})
}

// LoadFile parses a single uploaded file and returns the create-job editor form.
func (h *Handler) LoadFile(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(50 << 20)
	file, fh, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	siteKey := r.FormValue("site_key")
	uploadDir := h.dataDir + "/uploads"
	os.MkdirAll(uploadDir, 0755)

	mdPath, err := h.saveUploadedFile(file, fh.Filename, uploadDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	parsed, err := parser.ParseFile(mdPath)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse md: %v", err), http.StatusBadRequest)
		return
	}

	next := h.Scheduler.CalcNextScheduledTime(siteKey)
	job := &models.Job{
		FilePath:    mdPath,
		SiteKey:     siteKey,
		Title:       parsed.Frontmatter.Title,
		Slug:        parsed.Frontmatter.Slug,
		Categories:  strings.Join(parsed.Frontmatter.Categories, ","),
		Tags:        strings.Join(parsed.Frontmatter.Tags, ","),
		CTAText:     parsed.Frontmatter.CTA.Text,
		CTAURL:      parsed.Frontmatter.CTA.URL,
		CTAStyle:    parsed.Frontmatter.CTA.Style,
	}
	h.renderPartial(w, "queue", "job-create-form", map[string]any{
		"Job":         job,
		"ContentHTML": template.HTML(parsed.ContentHTML),
		"Scheduled":   next.Local().Format("2006-01-02T15:04"),
	})
}

// CreateJobFromEditor creates a new job from the single-file editor drawer.
func (h *Handler) CreateJobFromEditor(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	siteKey := r.FormValue("site_key")
	scheduledStr := r.FormValue("scheduled")

	var scheduledAt time.Time
	if scheduledStr != "" {
		scheduledAt, _ = time.ParseInLocation("2006-01-02T15:04", scheduledStr, time.Local)
	}
	if scheduledAt.IsZero() {
		scheduledAt = h.Scheduler.CalcNextScheduledTime(siteKey)
	}

	job := &models.Job{
		FilePath:        strings.TrimSpace(r.FormValue("file_path")),
		SiteKey:         siteKey,
		Title:           strings.TrimSpace(r.FormValue("title")),
		Slug:            strings.TrimSpace(r.FormValue("slug")),
		ScheduledAt:     scheduledAt,
		Status:          models.StatusPending,
		Categories:      strings.TrimSpace(r.FormValue("categories")),
		Tags:            strings.TrimSpace(r.FormValue("tags")),
		CTAText:         strings.TrimSpace(r.FormValue("cta_text")),
		CTAURL:          strings.TrimSpace(r.FormValue("cta_url")),
		CTAStyle:        r.FormValue("cta_style"),
		ContentOverride: strings.TrimSpace(r.FormValue("content_override")),
	}
	h.DB.CreateJob(job)

	jobs, _ := h.DB.ListJobs()
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "queue", "queue-rows", map[string]any{"Jobs": jobs, "Sites": sites})
}

func (h *Handler) saveUploadedFile(file io.Reader, filename, uploadDir string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	data, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("read upload: %w", err)
	}
	switch ext {
	case ".md":
		dest := filepath.Join(uploadDir, filename)
		if err := os.WriteFile(dest, data, 0644); err != nil {
			return "", fmt.Errorf("save file: %w", err)
		}
		return dest, nil
	case ".zip":
		return h.extractZip(bytes.NewReader(data), uploadDir, strings.TrimSuffix(filename, ext))
	default:
		return "", fmt.Errorf("chỉ hỗ trợ .md hoặc .zip")
	}
}

func (h *Handler) extractZip(src io.ReaderAt, uploadDir, baseName string) (string, error) {
	size := int64(50 << 20)
	zr, err := zip.NewReader(src, size)
	if err != nil {
		return "", err
	}

	jobDir := filepath.Join(uploadDir, baseName)
	os.MkdirAll(jobDir, 0755)

	var mdFile string
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, ".") || strings.Contains(f.Name, "/__MACOSX") {
			continue
		}
		outPath := filepath.Join(jobDir, f.Name)
		if f.FileInfo().IsDir() {
			os.MkdirAll(outPath, 0755)
			continue
		}
		os.MkdirAll(filepath.Dir(outPath), 0755)
		rc, err := f.Open()
		if err != nil {
			continue
		}
		out, err := os.Create(outPath)
		if err != nil {
			rc.Close()
			continue
		}
		io.Copy(out, rc)
		out.Close()
		rc.Close()

		if strings.HasSuffix(strings.ToLower(f.Name), ".md") && mdFile == "" {
			mdFile = outPath
		}
	}

	if mdFile == "" {
		return "", fmt.Errorf("không tìm thấy file .md trong zip")
	}
	return mdFile, nil
}

func (h *Handler) EditJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	job, err := h.DB.GetJob(id)
	if err != nil || job == nil {
		http.Error(w, "job not found", http.StatusNotFound)
		return
	}
	var contentHTML template.HTML
	if job.ContentOverride != "" {
		contentHTML = template.HTML(job.ContentOverride)
	} else if job.FilePath != "" {
		if parsed, err := parser.ParseFile(job.FilePath); err == nil {
			contentHTML = template.HTML(parsed.ContentHTML)
		}
	}
	h.renderPartial(w, "queue", "job-edit-form", map[string]any{
		"Job":         job,
		"ContentHTML": contentHTML,
	})
}

func (h *Handler) UpdateJobMeta(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	r.ParseForm()
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		http.Error(w, "title required", http.StatusBadRequest)
		return
	}
	job := &models.Job{
		ID:              id,
		Title:           title,
		Slug:            strings.TrimSpace(r.FormValue("slug")),
		Categories:      strings.TrimSpace(r.FormValue("categories")),
		Tags:            strings.TrimSpace(r.FormValue("tags")),
		CTAText:         strings.TrimSpace(r.FormValue("cta_text")),
		CTAURL:          strings.TrimSpace(r.FormValue("cta_url")),
		CTAStyle:        r.FormValue("cta_style"),
		ContentOverride: strings.TrimSpace(r.FormValue("content_override")),
	}
	if err := h.DB.UpdateJob(job); err != nil {
		http.Error(w, "update failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	jobs, _ := h.DB.ListJobs()
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "queue", "queue-rows", map[string]any{"Jobs": jobs, "Sites": sites})
}

func (h *Handler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	h.DB.DeleteJob(id)
	jobs, _ := h.DB.ListJobs()
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "queue", "queue-rows", map[string]any{"Jobs": jobs, "Sites": sites})
}

func (h *Handler) RetryJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	h.DB.UpdateJobStatus(id, models.StatusPending, "", 0, "")
	jobs, _ := h.DB.ListJobs()
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "queue", "queue-rows", map[string]any{"Jobs": jobs, "Sites": sites})
}

func (h *Handler) PostNow(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	h.Scheduler.ProcessNow(id)
	jobs, _ := h.DB.ListJobs()
	sites, _ := h.DB.ListSites()
	h.renderPartial(w, "queue", "queue-rows", map[string]any{"Jobs": jobs, "Sites": sites})
}

// --- Settings ---

func (h *Handler) SaveSettings(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	interval := strings.TrimSpace(r.FormValue("interval_minutes"))
	if _, err := strconv.Atoi(interval); err != nil || interval == "" {
		interval = "120"
	}
	h.DB.SetSetting("interval_minutes", interval)
	h.renderPartial(w, "settings", "settings-saved", map[string]any{"IntervalMinutes": interval})
}

// --- Logs ---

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

// --- AI Generate ---

func (h *Handler) GeneratePage(w http.ResponseWriter, r *http.Request) {
	sites, _ := h.DB.ListSites()
	h.render(w, "generate", map[string]any{"Page": "generate", "Sites": sites})
}

func (h *Handler) AIGenerate(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	topic := strings.TrimSpace(r.FormValue("topic"))
	if topic == "" {
		http.Error(w, "topic is required", http.StatusBadRequest)
		return
	}
	outline := strings.TrimSpace(r.FormValue("outline"))
	contentType := r.FormValue("content_type")
	language := r.FormValue("language")
	vendor := r.FormValue("vendor")

	if contentType == "" {
		contentType = "product_review"
	}
	if language == "" {
		language = "en"
	}

	var gen ai.Generator
	switch vendor {
	case "claude":
		apiKey := h.DB.GetSetting("claude_api_key", "")
		if apiKey == "" {
			http.Error(w, "Claude API key not configured in Settings", http.StatusBadRequest)
			return
		}
		gen = ai.NewClaude(apiKey, "")
	default:
		apiKey := h.DB.GetSetting("openai_api_key", "")
		if apiKey == "" {
			http.Error(w, "OpenAI API key not configured in Settings", http.StatusBadRequest)
			return
		}
		gen = ai.NewOpenAI(apiKey, "")
	}

	req := &ai.GenerateRequest{
		Topic:       topic,
		Outline:     outline,
		ContentType: ai.ContentType(contentType),
		Language:    language,
	}

	resp, err := gen.Generate(r.Context(), req)
	if err != nil {
		http.Error(w, "AI generation failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Extract title from first H1
	title := topic
	if lines := strings.SplitN(resp.Content, "\n", 10); len(lines) > 0 {
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "# ") {
				title = strings.TrimPrefix(trimmed, "# ")
				break
			}
		}
	}

	// Convert markdown to HTML
	htmlContent := markdownToHTML(resp.Content)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"html":    template.HTML(htmlContent),
		"content": resp.Content,
		"title":   title,
		"model":   resp.Model,
		"tokens":  resp.Tokens,
	})
}

// --- Google Docs ---

func (h *Handler) GDocsPage(w http.ResponseWriter, r *http.Request) {
	sites, _ := h.DB.ListSites()
	h.render(w, "gdocs", map[string]any{"Page": "gdocs", "Sites": sites})
}

func (h *Handler) GDocsFetch(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	docURL := strings.TrimSpace(r.FormValue("url"))
	if docURL == "" {
		http.Error(w, "URL is required", http.StatusBadRequest)
		return
	}

	docID, err := gdocs.ExtractDocID(docURL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	result, err := gdocs.Fetch(docID)
	if err != nil {
		http.Error(w, "Failed to fetch document: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"html":     template.HTML(result.ContentHTML),
		"content":  result.ContentHTML,
		"title":    result.Title,
		"cta_text": result.CTAText,
		"cta_url":  result.CTAURL,
	})
}

// --- Create Job from AI/GDocs ---

func (h *Handler) CreateJobFromAI(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	siteKey := r.FormValue("site_key")
	scheduledStr := r.FormValue("scheduled")

	var scheduledAt time.Time
	if scheduledStr != "" {
		scheduledAt, _ = time.ParseInLocation("2006-01-02T15:04", scheduledStr, time.Local)
	}
	if scheduledAt.IsZero() {
		scheduledAt = h.Scheduler.CalcNextScheduledTime(siteKey)
	}

	draftMode := r.FormValue("draft_mode") == "1"

	job := &models.Job{
		SiteKey:         siteKey,
		Title:           strings.TrimSpace(r.FormValue("title")),
		ScheduledAt:     scheduledAt,
		Status:          models.StatusPending,
		ContentOverride: strings.TrimSpace(r.FormValue("content")),
		Source:          "ai",
		AIVendor:        strings.TrimSpace(r.FormValue("vendor")),
		Language:        strings.TrimSpace(r.FormValue("language")),
		DraftMode:       draftMode,
		Topic:           strings.TrimSpace(r.FormValue("topic")),
		Outline:         strings.TrimSpace(r.FormValue("outline")),
		ContentType:     strings.TrimSpace(r.FormValue("content_type")),
		CTAText:         strings.TrimSpace(r.FormValue("cta_text")),
		CTAURL:          strings.TrimSpace(r.FormValue("cta_url")),
	}

	id, err := h.DB.CreateJob(job)
	if err != nil {
		http.Error(w, "Failed to create job: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"id": id})
}

// markdownToHTML converts markdown string to HTML using goldmark.
func markdownToHTML(md string) string {
	var buf bytes.Buffer
	mdRenderer := goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough),
	)
	if err := mdRenderer.Convert([]byte(md), &buf); err != nil {
		return "<p>Error rendering markdown</p>"
	}
	return buf.String()
}
