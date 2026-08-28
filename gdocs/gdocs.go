package gdocs

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type Result struct {
	Title       string
	ContentHTML string
	CTAText     string
	CTAURL      string
}

// CSS properties we keep from Google Docs inline styles.
var allowedStyleProps = []string{"font-weight", "font-style", "text-align", "color", "text-decoration"}

var (
	docIDRe            = regexp.MustCompile(`/d/([a-zA-Z0-9_-]{20,})`)
	titleRe            = regexp.MustCompile(`(?si)<title[^>]*>([^<]+)</title>`)
	bodyRe             = regexp.MustCompile(`(?si)<body[^>]*>(.*)</body>`)
	styleAttrRe        = regexp.MustCompile(`(?i) style="([^"]*)"`)
	base64ImgRe        = regexp.MustCompile(`(?si)<img[^>]+src="data:[^"]*"[^>]*/?>`)
	affiliateHeadingRe = regexp.MustCompile(`(?si)<h[1-6][^>]*>(?:<[^>]+>)*[^<]*[Aa]ffiliate[^<]*(?:</[^>]+>)*</h[1-6]>`)
	linkRe             = regexp.MustCompile(`(?si)<a[^>]+href="(https?://[^"]+)"[^>]*>(.*?)</a>`)
	stripTagsRe        = regexp.MustCompile(`<[^>]+>`)
)

// ExtractDocID parses a Google Docs URL and returns the document ID.
func ExtractDocID(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if m := docIDRe.FindStringSubmatch(rawURL); len(m) >= 2 {
		return m[1], nil
	}
	// Maybe user pasted the ID directly
	if len(rawURL) >= 20 && !strings.Contains(rawURL, "/") && !strings.Contains(rawURL, ".") {
		return rawURL, nil
	}
	return "", fmt.Errorf("cannot extract document ID — paste the full Google Docs URL")
}

// Fetch downloads a public Google Doc and returns structured result.
func Fetch(docID string) (*Result, error) {
	exportURL := fmt.Sprintf("https://docs.google.com/document/d/%s/export?format=html", docID)

	client := &http.Client{Timeout: 30 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, exportURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; wp-autoposter/1.0)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch doc: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google returned HTTP %d — check that the doc is shared as 'Anyone with the link'", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	var htmlData []byte
	ct := resp.Header.Get("Content-Type")
	cd := resp.Header.Get("Content-Disposition")

	if strings.Contains(ct, "zip") || strings.Contains(cd, ".zip") || isZip(body) {
		htmlData, err = extractHTMLFromZip(body)
		if err != nil {
			return nil, fmt.Errorf("extract zip: %w", err)
		}
	} else {
		htmlData = body
	}

	return parseHTML(htmlData)
}

func isZip(data []byte) bool {
	return len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4
}

func extractHTMLFromZip(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if strings.HasSuffix(strings.ToLower(f.Name), ".html") {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			content, err := io.ReadAll(rc)
			rc.Close()
			return content, err
		}
	}
	return nil, fmt.Errorf("no HTML file in zip")
}

func parseHTML(data []byte) (*Result, error) {
	res := &Result{}

	if m := titleRe.FindSubmatch(data); len(m) >= 2 {
		res.Title = strings.TrimSpace(string(m[1]))
	}

	bodyM := bodyRe.FindSubmatch(data)
	if len(bodyM) < 2 {
		return nil, fmt.Errorf("could not extract body from document")
	}
	body := string(bodyM[1])

	// Extract and remove the affiliate links section
	body, res.CTAText, res.CTAURL = extractAffiliateSection(body)

	// Remove base64 images; filter inline styles to keep only allowed properties.
	body = base64ImgRe.ReplaceAllString(body, "")
	body = filterStyles(body)
	res.ContentHTML = strings.TrimSpace(body)

	if res.ContentHTML == "" {
		return nil, fmt.Errorf("document appears to be empty")
	}
	return res, nil
}

// filterStyles rewrites each style="..." attribute, keeping only the allowed CSS properties.
// If none of the allowed properties are present, the attribute is removed entirely.
func filterStyles(html string) string {
	return styleAttrRe.ReplaceAllStringFunc(html, func(match string) string {
		// match is the full ` style="..."` attribute
		inner := styleAttrRe.FindStringSubmatch(match)
		if len(inner) < 2 {
			return ""
		}
		kept := []string{}
		for _, decl := range strings.Split(inner[1], ";") {
			decl = strings.TrimSpace(decl)
			if decl == "" {
				continue
			}
			parts := strings.SplitN(decl, ":", 2)
			if len(parts) != 2 {
				continue
			}
			prop := strings.ToLower(strings.TrimSpace(parts[0]))
			for _, allowed := range allowedStyleProps {
				if prop == allowed {
					kept = append(kept, decl)
					break
				}
			}
		}
		if len(kept) == 0 {
			return ""
		}
		return ` style="` + strings.Join(kept, "; ") + `"`
	})
}

// extractAffiliateSection finds an "Affiliate Links" heading and the first link below it.
// It returns the content with that section removed, plus the CTA text and URL.
func extractAffiliateSection(html string) (cleanHTML, ctaText, ctaURL string) {
	loc := affiliateHeadingRe.FindStringIndex(html)
	if loc == nil {
		return html, "", ""
	}

	cleanHTML = strings.TrimSpace(html[:loc[0]])
	affiliateSection := html[loc[1]:]

	// Find the first external link in the affiliate section
	if m := linkRe.FindStringSubmatch(affiliateSection); len(m) >= 3 {
		ctaURL = m[1]
		// Strip any inner tags from link text
		ctaText = strings.TrimSpace(stripTagsRe.ReplaceAllString(m[2], ""))
		if ctaText == "" {
			ctaText = "Xem sản phẩm"
		}
	}

	return cleanHTML, ctaText, ctaURL
}
