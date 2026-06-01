package wordpress

import (
	"encoding/json"
	"fmt"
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
		return fmt.Errorf("ping failed: HTTP %d", resp.StatusCode)
	}
	return nil
}

func decodeJSON(resp *http.Response, v any) error {
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(v)
}
