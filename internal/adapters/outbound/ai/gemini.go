package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.AIProvider = (*GeminiProvider)(nil)

const (
	defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"
	defaultGeminiModel   = "gemini-2.5-flash"
)

// GeminiProvider calls the Google Gemini generateContent REST API using net/http.
type GeminiProvider struct {
	apiKey     string
	model      string
	baseURL    string
	httpClient *http.Client
	retryDelay time.Duration
}

// NewGeminiProvider constructs a GeminiProvider with sensible defaults.
func NewGeminiProvider(apiKey, model, baseURL string) *GeminiProvider {
	if strings.TrimSpace(model) == "" {
		model = defaultGeminiModel
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultGeminiBaseURL
	}
	return &GeminiProvider{
		apiKey:     strings.TrimSpace(apiKey),
		model:      strings.TrimSpace(model),
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		httpClient: &http.Client{Timeout: 45 * time.Second},
		retryDelay: 1500 * time.Millisecond,
	}
}

// Name returns "gemini".
func (p *GeminiProvider) Name() string {
	return "gemini"
}

// Complete executes a structured or text prompt against Gemini.
func (p *GeminiProvider) Complete(ctx context.Context, req ports.AIRequest) (ports.AIResponse, error) {
	if p.apiKey == "" {
		return ports.AIResponse{}, fmt.Errorf("missing GEMINI_API_KEY")
	}

	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role": "user",
				"parts": []map[string]string{
					{"text": req.UserPrompt},
				},
			},
		},
		"generationConfig": buildGeminiGenConfig(req),
	}
	if strings.TrimSpace(req.SystemPrompt) != "" {
		payload["system_instruction"] = map[string]any{
			"parts": []map[string]string{
				{"text": req.SystemPrompt},
			},
		}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return ports.AIResponse{}, fmt.Errorf("marshal gemini request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent?key=%s", p.baseURL, p.model, p.apiKey)
	respBytes, err := doJSONPostWithRetry(ctx, p.httpClient, endpoint, nil, bodyBytes, p.retryDelay)
	if err != nil {
		return ports.AIResponse{}, fmt.Errorf("gemini request: %w", err)
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return ports.AIResponse{}, fmt.Errorf("decode gemini response: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return ports.AIResponse{}, fmt.Errorf("gemini returned empty candidates")
	}

	var out strings.Builder
	for _, part := range parsed.Candidates[0].Content.Parts {
		out.WriteString(part.Text)
	}

	return ports.AIResponse{
		Text:     strings.TrimSpace(out.String()),
		Provider: p.Name(),
		Model:    p.model,
	}, nil
}

func buildGeminiGenConfig(req ports.AIRequest) map[string]any {
	cfg := map[string]any{
		"temperature": req.Temperature,
	}
	if req.JSONMode {
		cfg["responseMimeType"] = "application/json"
	}
	return cfg
}

func doJSONPostWithRetry(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	headers map[string]string,
	body []byte,
	retryDelay time.Duration,
) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}

	const maxAttempts = 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			httpReq.Header.Set(k, v)
		}

		resp, err := client.Do(httpReq)
		if err != nil {
			return nil, err
		}

		respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}

		if resp.StatusCode == http.StatusTooManyRequests && attempt < maxAttempts {
			wait := retryDelay * time.Duration(attempt)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
				continue
			}
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			snippet := strings.TrimSpace(string(respBody))
			if len(snippet) > 240 {
				snippet = snippet[:237] + "..."
			}
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet)
		}

		return respBody, nil
	}

	return nil, fmt.Errorf("exhausted retries")
}
