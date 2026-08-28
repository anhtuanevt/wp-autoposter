package parser

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"gopkg.in/yaml.v3"
)

type Frontmatter struct {
	Title               string    `yaml:"title"`
	MetaTitle           string    `yaml:"meta_title"`
	MetaDescription     string    `yaml:"meta_description"`
	Site                string    `yaml:"site"`
	Status              string    `yaml:"status"`
	Scheduled           string    `yaml:"scheduled"`
	Categories          []string  `yaml:"categories"`
	Tags                []string  `yaml:"tags"`
	Slug                string    `yaml:"slug"`
	CTA                 CTAConfig `yaml:"cta"`
	AffiliateDisclosure string    `yaml:"affiliate_disclosure"`
	FeaturedImage       string    `yaml:"featured_image"`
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
var headingRegex = regexp.MustCompile(`(?m)^#\s+(.+?)\s*$`)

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
	body = applyPlainMarkdownDefaults(&front, body)

	dir := filepath.Dir(filePath)
	localImages := extractLocalImages(body, dir)

	var buf bytes.Buffer
	md := goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough),
	)
	if err := md.Convert(body, &buf); err != nil {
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

func applyPlainMarkdownDefaults(front *Frontmatter, body []byte) []byte {
	text := string(body)
	meta, cleaned := extractPlainMetadata(text)

	if strings.TrimSpace(front.Title) == "" {
		if title := meta["title"]; title != "" {
			front.Title = title
		} else if match := headingRegex.FindStringSubmatch(text); len(match) == 2 {
			front.Title = strings.TrimSpace(match[1])
		}
	}
	if strings.TrimSpace(front.MetaTitle) == "" {
		front.MetaTitle = meta["meta title"]
	}
	if strings.TrimSpace(front.MetaDescription) == "" {
		front.MetaDescription = meta["meta description"]
	}
	if strings.TrimSpace(front.Slug) == "" {
		front.Slug = meta["slug"]
	}
	if strings.TrimSpace(front.AffiliateDisclosure) == "" {
		front.AffiliateDisclosure = meta["affiliate disclosure"]
	}
	if strings.TrimSpace(front.CTA.Text) == "" {
		front.CTA.Text = meta["cta"]
	}

	return cleaned
}

func extractPlainMetadata(text string) (map[string]string, []byte) {
	lines := strings.Split(text, "\n")
	remove := make([]bool, len(lines))
	meta := map[string]string{}

	firstContent := firstNonBlankLine(lines)
	if firstContent >= 0 {
		if match := headingRegex.FindStringSubmatch(lines[firstContent]); len(match) == 2 {
			meta["title"] = strings.TrimSpace(match[1])
		}
	}

	foundMetadata := false
	for i := 0; i < len(lines); i++ {
		key, inline, ok := parseMetadataLabel(lines[i])
		if !ok {
			continue
		}
		foundMetadata = true
		remove[i] = true
		if inline != "" {
			meta[key] = inline
			continue
		}

		valueLines := []string{}
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
			remove[j] = true
			j++
		}
		for j < len(lines) {
			trimmed := strings.TrimSpace(lines[j])
			if trimmed == "" {
				break
			}
			if _, _, ok := parseMetadataLabel(lines[j]); ok {
				break
			}
			if strings.HasPrefix(trimmed, "#") {
				break
			}
			valueLines = append(valueLines, trimmed)
			remove[j] = true
			j++
		}
		meta[key] = strings.TrimSpace(strings.Join(valueLines, " "))
		i = j - 1
	}

	if foundMetadata && firstContent >= 0 && meta["title"] != "" {
		remove[firstContent] = true
	}

	cleanedLines := make([]string, 0, len(lines))
	for i, line := range lines {
		if remove[i] {
			continue
		}
		cleanedLines = append(cleanedLines, line)
	}
	return meta, []byte(strings.TrimLeft(strings.Join(cleanedLines, "\n"), "\n\r"))
}

func parseMetadataLabel(line string) (key, value string, ok bool) {
	trimmed := strings.TrimSpace(line)
	idx := strings.Index(trimmed, ":")
	if idx < 0 {
		return "", "", false
	}
	key = strings.ToLower(strings.TrimSpace(trimmed[:idx]))
	switch key {
	case "meta title", "meta description", "slug", "affiliate disclosure", "cta":
		return key, strings.TrimSpace(trimmed[idx+1:]), true
	default:
		return "", "", false
	}
}

func firstNonBlankLine(lines []string) int {
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			return i
		}
	}
	return -1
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
	esc := html.EscapeString
	switch style {
	case "button":
		return fmt.Sprintf(`<div style="margin-top:2rem;padding:1.5rem;background:#f8f9fa;border-radius:8px;text-align:center;"><a href="%s" style="display:inline-block;padding:0.75rem 2rem;background:#2563eb;color:#fff;text-decoration:none;border-radius:6px;font-weight:600;">%s</a></div>`, url, esc(text))
	case "outline":
		return fmt.Sprintf(`<div style="margin-top:2rem;padding:1.5rem;border:2px solid #2563eb;border-radius:8px;text-align:center;"><a href="%s" style="display:inline-block;padding:0.75rem 2rem;border:2px solid #2563eb;color:#2563eb;background:#fff;text-decoration:none;border-radius:6px;font-weight:600;">%s</a></div>`, url, esc(text))
	case "banner":
		return fmt.Sprintf(`<div style="margin-top:2rem;padding:1.5rem 2rem;background:linear-gradient(135deg,#1e3a8a,#2563eb);border-radius:10px;text-align:center;"><a href="%s" style="display:inline-block;padding:0.8rem 2.5rem;background:#fff;color:#1e3a8a;text-decoration:none;border-radius:6px;font-weight:700;font-size:1.05rem;">%s</a></div>`, url, esc(text))
	case "card":
		return fmt.Sprintf(`<div style="margin-top:2rem;padding:1.25rem 1.5rem;background:#f0f9ff;border:1px solid #bae6fd;border-radius:10px;display:flex;align-items:center;gap:1rem;"><span style="font-size:1.75rem;flex-shrink:0;">🛒</span><a href="%s" style="font-weight:700;color:#0284c7;font-size:1rem;text-decoration:underline;">%s</a></div>`, url, esc(text))
	case "minimal":
		return fmt.Sprintf(`<div style="margin-top:1.5rem;"><a href="%s" style="color:#2563eb;font-weight:600;text-decoration:underline;">%s →</a></div>`, url, esc(text))
	default: // "text"
		return fmt.Sprintf(`<div style="margin-top:2rem;"><a href="%s">%s</a></div>`, url, esc(text))
	}
}

func RenderDisclosure(text string) string {
	return fmt.Sprintf(`<div style="margin-bottom:1.5rem;padding:0.9rem 1rem;background:#fff7ed;border-left:4px solid #f97316;color:#7c2d12;font-size:0.95rem;"><strong>Affiliate Disclosure:</strong> %s</div>`, html.EscapeString(text))
}

func RenderTextCTA(text string) string {
	return fmt.Sprintf(`<div style="margin-top:2rem;padding:1.25rem;background:#f8fafc;border-radius:8px;font-weight:600;">%s</div>`, html.EscapeString(text))
}
