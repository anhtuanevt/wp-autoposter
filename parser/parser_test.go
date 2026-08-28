package parser_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wp-autoposter/parser"
)

func TestParse_Frontmatter(t *testing.T) {
	p, err := parser.ParseFile("../testdata/sample.md")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p.Frontmatter.Title != "Sample Post" {
		t.Errorf("title: got %q", p.Frontmatter.Title)
	}
	if p.Frontmatter.Site != "my-blog" {
		t.Errorf("site: got %q", p.Frontmatter.Site)
	}
	if p.Frontmatter.CTA.Style != "button" {
		t.Errorf("cta style: got %q", p.Frontmatter.CTA.Style)
	}
}

func TestParse_ContentHTML(t *testing.T) {
	p, _ := parser.ParseFile("../testdata/sample.md")
	if !strings.Contains(p.ContentHTML, "<h1>") && !strings.Contains(p.ContentHTML, "<p>") {
		t.Error("expected HTML in content")
	}
}

func TestParse_LocalImages(t *testing.T) {
	p, _ := parser.ParseFile("../testdata/sample.md")
	if len(p.LocalImages) == 0 {
		t.Error("expected at least one local image")
	}
	for _, img := range p.LocalImages {
		if strings.HasPrefix(img, "http") {
			t.Errorf("local images should not contain URLs: %s", img)
		}
	}
}

func TestParse_PlainMarkdownDefaults(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "post.md")
	err := os.WriteFile(tmp, []byte(`# Plain Markdown Title

Meta Title: SEO Plain Markdown Title

Meta Description: A short SEO summary for this post.

Slug:
plain-markdown-title

Affiliate Disclosure:
This article may contain affiliate links.

Body text.

CTA:
Check the latest pricing.
`), 0644)
	if err != nil {
		t.Fatalf("write temp post: %v", err)
	}

	p, err := parser.ParseFile(tmp)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p.Frontmatter.Title != "Plain Markdown Title" {
		t.Fatalf("title: got %q", p.Frontmatter.Title)
	}
	if p.Frontmatter.Slug != "plain-markdown-title" {
		t.Fatalf("slug: got %q", p.Frontmatter.Slug)
	}
	if p.Frontmatter.MetaTitle != "SEO Plain Markdown Title" {
		t.Fatalf("meta title: got %q", p.Frontmatter.MetaTitle)
	}
	if p.Frontmatter.MetaDescription != "A short SEO summary for this post." {
		t.Fatalf("meta description: got %q", p.Frontmatter.MetaDescription)
	}
	if p.Frontmatter.AffiliateDisclosure != "This article may contain affiliate links." {
		t.Fatalf("affiliate disclosure: got %q", p.Frontmatter.AffiliateDisclosure)
	}
	if p.Frontmatter.CTA.Text != "Check the latest pricing." {
		t.Fatalf("cta: got %q", p.Frontmatter.CTA.Text)
	}
	if strings.Contains(p.ContentHTML, "Meta Title") || strings.Contains(p.ContentHTML, "Affiliate Disclosure") || strings.Contains(p.ContentHTML, "CTA:") {
		t.Fatalf("metadata should be stripped from content: %s", p.ContentHTML)
	}
	if !strings.Contains(p.ContentHTML, "Body text.") {
		t.Fatalf("content missing body text: %s", p.ContentHTML)
	}
}

func TestRenderCTA_Button(t *testing.T) {
	html := parser.RenderCTA("Click me", "https://example.com", "button")
	if !strings.Contains(html, "https://example.com") {
		t.Error("CTA missing URL")
	}
	if !strings.Contains(html, "Click me") {
		t.Error("CTA missing text")
	}
	if !strings.Contains(html, "background") {
		t.Error("button style should have background")
	}
}

func TestRenderCTA_Text(t *testing.T) {
	html := parser.RenderCTA("Click me", "https://example.com", "text")
	if !strings.Contains(html, "<a ") {
		t.Error("text CTA should have anchor tag")
	}
	if strings.Contains(html, "background:#") {
		t.Error("text style should not have background")
	}
}
