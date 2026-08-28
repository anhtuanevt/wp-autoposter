package wordpress

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type CreatePostRequest struct {
	Title         string
	Content       string
	Excerpt       string
	Status        string
	Slug          string
	Categories    []string
	Tags          []string
	FeaturedMedia int
}

type createPostBody struct {
	Title         string `json:"title"`
	Content       string `json:"content"`
	Excerpt       string `json:"excerpt,omitempty"`
	Status        string `json:"status"`
	Slug          string `json:"slug,omitempty"`
	Categories    []int  `json:"categories,omitempty"`
	Tags          []int  `json:"tags,omitempty"`
	FeaturedMedia int    `json:"featured_media,omitempty"`
}

func (c *Client) CreatePost(req *CreatePostRequest) (*WPPost, error) {
	catIDs, err := c.resolveTerms("categories", req.Categories)
	if err != nil {
		return nil, fmt.Errorf("resolve categories: %w", err)
	}
	tagIDs, err := c.resolveTerms("tags", req.Tags)
	if err != nil {
		return nil, fmt.Errorf("resolve tags: %w", err)
	}

	status := req.Status
	if status == "" {
		status = "publish"
	}

	body := createPostBody{
		Title:         req.Title,
		Content:       req.Content,
		Excerpt:       req.Excerpt,
		Status:        status,
		Slug:          req.Slug,
		Categories:    catIDs,
		Tags:          tagIDs,
		FeaturedMedia: req.FeaturedMedia,
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequest(http.MethodPost, c.BaseURL+"/wp-json/wp/v2/posts", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	httpReq.SetBasicAuth(c.Username, c.AppPassword)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("post request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("create post HTTP %d: %s", resp.StatusCode, string(b))
	}

	var post WPPost
	if err := json.NewDecoder(resp.Body).Decode(&post); err != nil {
		return nil, fmt.Errorf("decode post response: %w", err)
	}
	return &post, nil
}

func (c *Client) resolveTerms(taxonomy string, names []string) ([]int, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var ids []int
	for _, name := range names {
		id, err := c.findOrCreateTerm(taxonomy, name)
		if err != nil {
			return nil, fmt.Errorf("term %q: %w", name, err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (c *Client) findOrCreateTerm(taxonomy, name string) (int, error) {
	searchURL := fmt.Sprintf("%s/wp-json/wp/v2/%s?search=%s", c.BaseURL, taxonomy, url.QueryEscape(name))
	req, _ := http.NewRequest(http.MethodGet, searchURL, nil)
	req.SetBasicAuth(c.Username, c.AppPassword)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return 0, fmt.Errorf("search %s HTTP %d: %s", taxonomy, resp.StatusCode, string(body))
	}
	var terms []WPTerm
	if err := decodeJSON(resp, &terms); err != nil {
		return 0, err
	}
	for _, t := range terms {
		if t.Name == name || t.Slug == name {
			return t.ID, nil
		}
	}

	data, _ := json.Marshal(map[string]string{"name": name})
	createReq, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/wp-json/wp/v2/%s", c.BaseURL, taxonomy), bytes.NewReader(data))
	createReq.SetBasicAuth(c.Username, c.AppPassword)
	createReq.Header.Set("Content-Type", "application/json")

	createResp, err := c.HTTP.Do(createReq)
	if err != nil {
		return 0, err
	}
	if createResp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(createResp.Body)
		createResp.Body.Close()
		return 0, fmt.Errorf("create %s HTTP %d: %s", taxonomy, createResp.StatusCode, string(body))
	}
	var created WPTerm
	if err := decodeJSON(createResp, &created); err != nil {
		return 0, err
	}
	return created.ID, nil
}
