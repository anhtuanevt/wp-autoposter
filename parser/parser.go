package parser

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"gopkg.in/yaml.v3"
)

type Frontmatter struct {
	Title         string    `yaml:"title"`
	Site          string    `yaml:"site"`
	Status        string    `yaml:"status"`
	Scheduled     string    `yaml:"scheduled"`
	Categories    []string  `yaml:"categories"`
	Tags          []string  `yaml:"tags"`
	Slug          string    `yaml:"slug"`
	CTA           CTAConfig `yaml:"cta"`
	FeaturedImage string    `yaml:"featured_image"`
}

type CTAConfig struct {
	Text  string `yaml:"text"`
	URL   string `yaml:"url"`
	Style string `yaml:"style"`
}

type ParsedPost struct {
	Frontmatter   Frontmatter
	ContentHTML   string
	LocalImages   []string
	FeaturedLocal string
	ScheduledTime time.Time
	Dir           string
}

var imgRegex = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]+)\)`)

func ParseFile(filePath string) (*ParsedPost, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	fm, body, err := splitFrontmatter(data)
	if err != nil {
		return nil, fmt.Errorf("split frontmatter: %w", err)
	}

	var front Frontmatter
	if err := yaml.Unmarshal(fm, &front); err != nil {
		return nil, fmt.Errorf("parse frontmatter: %w", err)
	}

	dir := filepath.Dir(filePath)
	localImages := extractLocalImages(body, dir)

	var buf bytes.Buffer
	if err := goldmark.Convert(body, &buf); err != nil {
		return nil, fmt.Errorf("markdown convert: %w", err)
	}

	var scheduledTime time.Time
	if front.Scheduled != "" {
		scheduledTime, err = time.ParseInLocation("2006-01-02 15:04", front.Scheduled, time.Local)
		if err != nil {
			return nil, fmt.Errorf("parse scheduled time: %w", err)
		}
	}

	featuredLocal := ""
	if front.FeaturedImage != "" && !strings.HasPrefix(front.FeaturedImage, "http") {
		featuredLocal = filepath.Join(dir, front.FeaturedImage)
	}

	return &ParsedPost{
		Frontmatter:   front,
		ContentHTML:   buf.String(),
		LocalImages:   localImages,
		FeaturedLocal: featuredLocal,
		ScheduledTime: scheduledTime,
		Dir:           dir,
	}, nil
}

func splitFrontmatter(data []byte) (fm []byte, body []byte, err error) {
	s := string(data)
	if !strings.HasPrefix(s, "---") {
		return nil, data, nil
	}
	parts := strings.SplitN(s[3:], "---", 2)
	if len(parts) != 2 {
		return nil, data, fmt.Errorf("invalid frontmatter: missing closing ---")
	}
	return []byte(parts[0]), []byte(strings.TrimLeft(parts[1], "\n\r")), nil
}

func extractLocalImages(body []byte, dir string) []string {
	matches := imgRegex.FindAllSubmatch(body, -1)
	var locals []string
	for _, m := range matches {
		path := string(m[2])
		if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
			continue
		}
		abs := filepath.Join(dir, path)
		locals = append(locals, abs)
	}
	return locals
}

func ReplaceImagePaths(html string, replacements map[string]string) string {
	for local, wpURL := range replacements {
		html = strings.ReplaceAll(html, local, wpURL)
	}
	return html
}

func RenderCTA(text, url, style string) string {
	if style == "button" {
		return fmt.Sprintf(`<div style="margin-top:2rem;padding:1.5rem;background:#f8f9fa;border-radius:8px;text-align:center;"><a href="%s" style="display:inline-block;padding:0.75rem 2rem;background:#2563eb;color:#fff;text-decoration:none;border-radius:6px;font-weight:600;">%s</a></div>`, url, text)
	}
	return fmt.Sprintf(`<div style="margin-top:2rem;"><a href="%s">%s</a></div>`, url, text)
}
