package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.AIProvider = (*OpenAIProvider)(nil)

const (
	defaultOpenAIBaseURL = "https://api.openai.com/v1"
	defaultOpenAIModel   = "gpt-4o-mini"
	defaultOllamaBaseURL = "http://localhost:11434/v1"
	defaultOllamaModel   = "llama3.1"
)

// OpenAIProvider calls OpenAI-compatible chat/completions endpoints (OpenAI and Ollama).
type OpenAIProvider struct {
	providerName string
	apiKey       string
	model        string
	baseURL      string
	httpClient   *http.Client
	retryDelay   time.Duration
}

// NewOpenAIProvider constructs an OpenAI or Ollama provider.
func NewOpenAIProvider(providerName, apiKey, model, baseURL string) *OpenAIProvider {
	name := strings.ToLower(strings.TrimSpace(providerName))
	if name == "" {
		name = "openai"
	}

	if name == "ollama" {
		if strings.TrimSpace(baseURL) == "" {
			baseURL = defaultOllamaBaseURL
		}
		if strings.TrimSpace(model) == "" {
			model = defaultOllamaModel
		}
		if strings.TrimSpace(apiKey) == "" {
			apiKey = "ollama"
		}
	} else {
		if strings.TrimSpace(baseURL) == "" {
			baseURL = defaultOpenAIBaseURL
		}
		if strings.TrimSpace(model) == "" {
			model = defaultOpenAIModel
		}
	}

	return &OpenAIProvider{
		providerName: name,
		apiKey:       strings.TrimSpace(apiKey),
		model:        strings.TrimSpace(model),
		baseURL:      strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		httpClient:   &http.Client{Timeout: 45 * time.Second},
		retryDelay:   1500 * time.Millisecond,
	}
}

// Name returns "openai" or "ollama".
func (p *OpenAIProvider) Name() string {
	return p.providerName
}

// Complete executes a chat completion against an OpenAI-compatible API.
func (p *OpenAIProvider) Complete(ctx context.Context, req ports.AIRequest) (ports.AIResponse, error) {
	if p.providerName == "openai" && p.apiKey == "" {
		return ports.AIResponse{}, fmt.Errorf("missing OPENAI_API_KEY")
	}

	messages := make([]map[string]string, 0, 2)
	if strings.TrimSpace(req.SystemPrompt) != "" {
		messages = append(messages, map[string]string{
			"role":    "system",
			"content": req.SystemPrompt,
		})
	}
	messages = append(messages, map[string]string{
		"role":    "user",
		"content": req.UserPrompt,
	})

	payload := map[string]any{
		"model":       p.model,
		"messages":    messages,
		"temperature": req.Temperature,
	}
	if req.JSONMode {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return ports.AIResponse{}, fmt.Errorf("marshal %s request: %w", p.providerName, err)
	}

	headers := map[string]string{}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}

	endpoint := p.baseURL + "/chat/completions"
	respBytes, err := doJSONPostWithRetry(ctx, p.httpClient, endpoint, headers, bodyBytes, p.retryDelay)
	if err != nil {
		return ports.AIResponse{}, fmt.Errorf("%s request: %w", p.providerName, err)
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return ports.AIResponse{}, fmt.Errorf("decode %s response: %w", p.providerName, err)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return ports.AIResponse{}, fmt.Errorf("%s returned empty completion", p.providerName)
	}

	return ports.AIResponse{
		Text:     strings.TrimSpace(parsed.Choices[0].Message.Content),
		Provider: p.providerName,
		Model:    p.model,
	}, nil
}
