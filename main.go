package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"wp-autoposter/config"
	"wp-autoposter/db"
	"wp-autoposter/models"
	"wp-autoposter/scheduler"
	"wp-autoposter/web"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfgPath := "config.yaml"
	if len(os.Args) > 1 {
		cfgPath = os.Args[1]
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// DATA_DIR: override for Railway volume mount (default ./data)
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	os.MkdirAll(dataDir, 0755)
	os.MkdirAll(dataDir+"/uploads", 0755)

	database, err := db.Init(dataDir + "/wp-autoposter.db")
	if err != nil {
		log.Fatalf("init db: %v", err)
	}
	defer database.Close()

	// Seed sites from config.yaml on first run
	if count, _ := database.CountSites(); count == 0 && len(cfg.Sites) > 0 {
		log.Printf("Seeding %d site(s) from config.yaml into database...", len(cfg.Sites))
		for _, s := range cfg.Sites {
			database.CreateSite(&models.Site{
				Key:         s.Key,
				Name:        s.Name,
				URL:         s.URL,
				Username:    s.Username,
				AppPassword: s.AppPassword,
			})
		}
	}

	// Seed interval_minutes from config.yaml on first run
	if database.GetSetting("interval_minutes", "") == "" && cfg.Queue.IntervalMinutes > 0 {
		database.SetSetting("interval_minutes", fmt.Sprintf("%d", cfg.Queue.IntervalMinutes))
	}

	sched := scheduler.New(database, cfg)
	sched.Start()
	defer sched.Stop()

	handler, err := web.NewHandler(database, sched, cfg.Auth.Username, cfg.Auth.Password, dataDir)
	if err != nil {
		log.Fatalf("init web handler: %v", err)
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	handler.Routes(r)

	// PORT env var overrides config (Railway injects this)
	port := os.Getenv("PORT")
	if port == "" {
		port = fmt.Sprintf("%d", cfg.Server.Port)
	}
	addr := ":" + port
	log.Printf("WP Autoposter running at http://localhost%s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
