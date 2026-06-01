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
	"wp-autoposter/db"
	"wp-autoposter/models"
	"wp-autoposter/parser"
	"wp-autoposter/scheduler"
	"wp-autoposter/wordpress"

	"github.com/go-chi/chi/v5"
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
		funcMap:   template.FuncMap{"string": func(v any) string { return fmt.Sprintf("%v", v) }},
		sessions:  newSessionStore(),
		username:  username,
		password:  password,
		dataDir:   dataDir,
	}, nil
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

		// Sites CRUD
		r.Post("/api/sites", h.CreateSite)
		r.Post("/api/sites/{id}", h.UpdateSite)
		r.Delete("/api/sites/{id}", h.DeleteSite)
		r.Get("/api/ping/{key}", h.PingSite)

		// Queue
		r.Post("/api/queue/add", h.AddToQueue)
		r.Delete("/api/queue/{id}", h.DeleteJob)
		r.Post("/api/queue/retry/{id}", h.RetryJob)
		r.Post("/api/queue/post-now/{id}", h.PostNow)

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
		w.Write([]byte(`<span class="text-xs text-red-500">● Offline</span>`))
		return
	}
	w.Write([]byte(`<span class="text-xs text-green-600">● Online</span>`))
}

// --- Queue ---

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

	uploadDir := h.dataDir + "/uploads"
	os.MkdirAll(uploadDir, 0755)
	dest := filepath.Join(uploadDir, header.Filename)
	f, err := os.Create(dest)
	if err != nil {
		http.Error(w, "save file failed", http.StatusInternalServerError)
		return
	}
	io.Copy(f, file)
	f.Close()

	parsed, err := parser.ParseFile(dest)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse md: %v", err), http.StatusBadRequest)
		return
	}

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
