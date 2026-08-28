package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type ClaudeGenerator struct {
	apiKey    string
	model     string
	maxTokens int
	client    *http.Client
}

type claudeRequest struct {
	Model     string        `json:"model"`
	MaxTokens int           `json:"max_tokens"`
	Messages  []claudeMsg   `json:"messages"`
	System    string        `json:"system,omitempty"`
}

type claudeMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type claudeResponse struct {
	Content []struct {
		Text string `json:"text"`
		Type string `json:"type"`
	} `json:"content"`
	Usage struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func NewClaude(apiKey, model string) *ClaudeGenerator {
	if model == "" {
		model = "claude-sonnet-4-20250514"
	}
	return &ClaudeGenerator{
		apiKey:    apiKey,
		model:     model,
		maxTokens: 4096,
		client:    &http.Client{},
	}
}

func (g *ClaudeGenerator) Name() string {
	return "claude"
}

func (g *ClaudeGenerator) Generate(ctx context.Context, req *GenerateRequest) (*GenerateResponse, error) {
	prompt := buildPrompt(req)

	maxTokens := g.maxTokens
	if req.MaxTokens > 0 {
		maxTokens = req.MaxTokens
	}

	body := claudeRequest{
		Model:     g.model,
		MaxTokens: maxTokens,
		System:    "You are an expert content writer. Output only markdown. No meta-commentary or explanations outside the article content.",
		Messages: []claudeMsg{
			{Role: "user", Content: prompt},
		},
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal claude request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("create claude request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", g.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("claude api call: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read claude response: %w", err)
	}

	var claudeResp claudeResponse
	if err := json.Unmarshal(respBody, &claudeResp); err != nil {
		return nil, fmt.Errorf("unmarshal claude response: %w", err)
	}

	if claudeResp.Error != nil {
		return nil, fmt.Errorf("claude error (%s): %s", claudeResp.Error.Type, claudeResp.Error.Message)
	}

	if len(claudeResp.Content) == 0 {
		return nil, fmt.Errorf("claude: no content returned")
	}

	var content string
	for _, block := range claudeResp.Content {
		if block.Type == "text" {
			content += block.Text
		}
	}
	content = strings.TrimSpace(content)

	totalTokens := claudeResp.Usage.InputTokens + claudeResp.Usage.OutputTokens

	return &GenerateResponse{
		Content: content,
		Model:   g.model,
		Tokens:  totalTokens,
	}, nil
}
