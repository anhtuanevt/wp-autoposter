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

type OpenAIGenerator struct {
	apiKey  string
	model   string
	client  *http.Client
}

type openAIRequest struct {
	Model       string         `json:"model"`
	Messages    []openAIMsg    `json:"messages"`
	MaxTokens   int            `json:"max_tokens"`
	Temperature float64        `json:"temperature"`
}

type openAIMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

func NewOpenAI(apiKey, model string) *OpenAIGenerator {
	if model == "" {
		model = "gpt-4o"
	}
	return &OpenAIGenerator{
		apiKey: apiKey,
		model:  model,
		client: &http.Client{},
	}
}

func (g *OpenAIGenerator) Name() string {
	return "openai"
}

func (g *OpenAIGenerator) Generate(ctx context.Context, req *GenerateRequest) (*GenerateResponse, error) {
	prompt := buildPrompt(req)

	body := openAIRequest{
		Model:       g.model,
		MaxTokens:   req.maxTokens(),
		Temperature: req.temperature(),
		Messages: []openAIMsg{
			{Role: "system", Content: "You are an expert content writer. Output only markdown. No meta-commentary or explanations outside the article content."},
			{Role: "user", Content: prompt},
		},
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal openai request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/chat/completions", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("create openai request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+g.apiKey)

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai api call: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read openai response: %w", err)
	}

	var openAIResp openAIResponse
	if err := json.Unmarshal(respBody, &openAIResp); err != nil {
		return nil, fmt.Errorf("unmarshal openai response: %w", err)
	}

	if openAIResp.Error != nil {
		return nil, fmt.Errorf("openai error (%s): %s", openAIResp.Error.Type, openAIResp.Error.Message)
	}

	if len(openAIResp.Choices) == 0 {
		return nil, fmt.Errorf("openai: no choices returned")
	}

	content := strings.TrimSpace(openAIResp.Choices[0].Message.Content)

	return &GenerateResponse{
		Content: content,
		Model:   g.model,
		Tokens:  openAIResp.Usage.TotalTokens,
	}, nil
}
