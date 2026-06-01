package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"wp-autoposter/config"
	"wp-autoposter/db"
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

	os.MkdirAll("data", 0755)
	database, err := db.Init("data/wp-autoposter.db")
	if err != nil {
		log.Fatalf("init db: %v", err)
	}
	defer database.Close()

	sched := scheduler.New(database, cfg)
	sched.Start()
	defer sched.Stop()

	handler, err := web.NewHandler(database, cfg, sched)
	if err != nil {
		log.Fatalf("init web handler: %v", err)
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	handler.Routes(r)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Printf("WP Autoposter running at http://localhost%s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
