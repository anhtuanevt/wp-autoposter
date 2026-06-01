package parser_test

import (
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
