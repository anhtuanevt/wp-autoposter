package wordpress

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	BaseURL     string
	Username    string
	AppPassword string
	HTTP        *http.Client
}

type WPMedia struct {
	ID        int    `json:"id"`
	SourceURL string `json:"source_url"`
}

type WPPost struct {
	ID   int    `json:"id"`
	Link string `json:"link"`
}

type WPTerm struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type WPTermWithCount struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Count int    `json:"count"`
}

func NewClient(baseURL, username, appPassword string) *Client {
	return &Client{
		BaseURL:     baseURL,
		Username:    username,
		AppPassword: appPassword,
		HTTP:        &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) newRequest(method, path string) (*http.Request, error) {
	req, err := http.NewRequest(method, c.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.Username, c.AppPassword)
	return req, nil
}

func (c *Client) Ping() error {
	req, err := c.newRequest(http.MethodGet, "/wp-json/wp/v2/users/me")
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("ping request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("ping failed HTTP %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

func (c *Client) ListCategories() ([]WPTermWithCount, error) {
	return c.listTerms("categories")
}

func (c *Client) ListTags() ([]WPTermWithCount, error) {
	return c.listTerms("tags")
}

func (c *Client) listTerms(taxonomy string) ([]WPTermWithCount, error) {
	req, err := http.NewRequest(http.MethodGet, c.BaseURL+"/wp-json/wp/v2/"+taxonomy+"?per_page=100&orderby=count&order=desc", nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.Username, c.AppPassword)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", taxonomy, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("list %s HTTP %d: %s", taxonomy, resp.StatusCode, string(body))
	}
	var terms []WPTermWithCount
	if err := json.NewDecoder(resp.Body).Decode(&terms); err != nil {
		return nil, fmt.Errorf("decode %s: %w", taxonomy, err)
	}
	return terms, nil
}

func decodeJSON(resp *http.Response, v any) error {
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(v)
}
