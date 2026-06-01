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
	"wp-autoposter/config"
	"wp-autoposter/db"
	"wp-autoposter/models"
	"wp-autoposter/parser"
	"wp-autoposter/scheduler"
	"wp-autoposter/wordpress"

	"github.com/go-chi/chi/v5"
)

type Handler struct {
	DB        *db.DB
	Config    *config.Config
	Scheduler *scheduler.Scheduler
	tmpl      *template.Template
}

func NewHandler(database *db.DB, cfg *config.Config, sched *scheduler.Scheduler) (*Handler, error) {
	funcMap := template.FuncMap{
		"string": func(v any) string { return fmt.Sprintf("%v", v) },
	}
	tmpl, err := template.New("").Funcs(funcMap).ParseGlob("web/templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}
	return &Handler{DB: database, Config: cfg, Scheduler: sched, tmpl: tmpl}, nil
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/queue", http.StatusFound)
	})
	r.Get("/sites", h.SitesPage)
	r.Get("/queue", h.QueuePage)
	r.Get("/history", h.HistoryPage)
	r.Get("/logs", h.LogsPage)

	r.Get("/api/ping/{key}", h.PingSite)
	r.Post("/api/queue/add", h.AddToQueue)
	r.Delete("/api/queue/{id}", h.DeleteJob)
	r.Post("/api/queue/retry/{id}", h.RetryJob)
	r.Get("/api/logs/stream", h.LogsStream)
}

func (h *Handler) render(w http.ResponseWriter, name string, data any) {
	if err := h.tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *Handler) SitesPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "layout.html", map[string]any{"Sites": h.Config.Sites})
}

func (h *Handler) QueuePage(w http.ResponseWriter, r *http.Request) {
	jobs, _ := h.DB.ListJobs()
	h.render(w, "layout.html", map[string]any{"Sites": h.Config.Sites, "Jobs": jobs})
}

func (h *Handler) HistoryPage(w http.ResponseWriter, r *http.Request) {
	history, _ := h.DB.ListHistory()
	h.render(w, "layout.html", map[string]any{"History": history})
}

func (h *Handler) LogsPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "layout.html", map[string]any{})
}

func (h *Handler) PingSite(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	site, ok := h.Config.FindSite(key)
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

	uploadDir := "data/uploads"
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
	h.render(w, "queue-rows", map[string]any{"Jobs": jobs})
}

func (h *Handler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	h.DB.DeleteJob(id)
	jobs, _ := h.DB.ListJobs()
	h.render(w, "queue-rows", map[string]any{"Jobs": jobs})
}

func (h *Handler) RetryJob(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	h.DB.UpdateJobStatus(id, models.StatusPending, "", 0, "")
	jobs, _ := h.DB.ListJobs()
	h.render(w, "queue-rows", map[string]any{"Jobs": jobs})
}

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
