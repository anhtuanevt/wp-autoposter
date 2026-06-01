package config_test

import (
	"testing"
	"wp-autoposter/config"
)

func TestLoad_Valid(t *testing.T) {
	cfg, err := config.Load("../testdata/config_valid.yaml")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.Server.Port)
	}
	if len(cfg.Sites) != 1 {
		t.Errorf("expected 1 site, got %d", len(cfg.Sites))
	}
	if cfg.Sites[0].Key != "test-blog" {
		t.Errorf("expected key test-blog, got %s", cfg.Sites[0].Key)
	}
	if cfg.Queue.IntervalMinutes != 60 {
		t.Errorf("expected interval 60, got %d", cfg.Queue.IntervalMinutes)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := config.Load("nonexistent.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}
