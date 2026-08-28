package wordpress_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wp-autoposter/wordpress"
)

func TestClient_Ping_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wp-json/wp/v2/users/me" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{"id": 1, "name": "admin"})
		} else {
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := wordpress.NewClient(srv.URL, "admin", "test-pass")
	if err := c.Ping(); err != nil {
		t.Fatalf("expected ping to succeed: %v", err)
	}
}

func TestClient_Ping_Unauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := wordpress.NewClient(srv.URL, "admin", "wrong-pass")
	if err := c.Ping(); err == nil {
		t.Fatal("expected error for unauthorized")
	}
}

func TestIsLocalPath(t *testing.T) {
	cases := []struct {
		path  string
		local bool
	}{
		{"./images/photo.png", true},
		{"images/photo.png", true},
		{"https://cdn.example.com/photo.png", false},
		{"http://example.com/img.jpg", false},
	}
	for _, c := range cases {
		got := wordpress.IsLocalPath(c.path)
		if got != c.local {
			t.Errorf("IsLocalPath(%q) = %v, want %v", c.path, got, c.local)
		}
	}
}

func TestUploadLocalFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wp-json/wp/v2/media" && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(map[string]any{
				"id":         42,
				"source_url": "https://myblog.com/wp-content/uploads/cover.png",
			})
		}
	}))
	defer srv.Close()

	tmpFile := filepath.Join(t.TempDir(), "cover.png")
	os.WriteFile(tmpFile, []byte("fake png"), 0644)

	c := wordpress.NewClient(srv.URL, "admin", "pass")
	media, err := c.UploadLocalFile(tmpFile)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if media.ID != 42 {
		t.Errorf("expected media id 42, got %d", media.ID)
	}
	if media.SourceURL != "https://myblog.com/wp-content/uploads/cover.png" {
		t.Errorf("unexpected source_url: %s", media.SourceURL)
	}
}

func TestCreatePost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wp-json/wp/v2/categories":
			json.NewEncoder(w).Encode([]wordpress.WPTerm{{ID: 5, Name: "Tech", Slug: "tech"}})
		case "/wp-json/wp/v2/tags":
			json.NewEncoder(w).Encode([]wordpress.WPTerm{{ID: 10, Name: "go", Slug: "go"}})
		case "/wp-json/wp/v2/posts":
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(wordpress.WPPost{ID: 101, Link: "https://myblog.com/?p=101"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := wordpress.NewClient(srv.URL, "admin", "pass")
	req := &wordpress.CreatePostRequest{
		Title:      "Test Post",
		Content:    "<p>Hello</p>",
		Status:     "publish",
		Categories: []string{"Tech"},
		Tags:       []string{"go"},
	}
	post, err := c.CreatePost(req)
	if err != nil {
		t.Fatalf("create post: %v", err)
	}
	if post.ID != 101 {
		t.Errorf("expected post ID 101, got %d", post.ID)
	}
}

func TestCreatePost_TermSearchError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wp-json/wp/v2/categories" {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	c := wordpress.NewClient(srv.URL, "admin", "wrong-pass")
	_, err := c.CreatePost(&wordpress.CreatePostRequest{
		Title:      "Test Post",
		Content:    "<p>Hello</p>",
		Status:     "publish",
		Categories: []string{"Tech"},
	})
	if err == nil || !strings.Contains(err.Error(), "search categories HTTP 401") {
		t.Fatalf("expected term HTTP error, got %v", err)
	}
}
