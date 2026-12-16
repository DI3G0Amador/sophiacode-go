package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

func TestGeminiProviderCompleteAndRetry(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&attempts, 1)
		if !strings.Contains(r.URL.Path, "/v1beta/models/gemini-2.5-flash:generateContent") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("key") != "secret-gem" {
			t.Errorf("expected key query param, got %q", r.URL.Query().Get("key"))
		}
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("invalid json payload: %v", err)
		}
		if payload["system_instruction"] == nil {
			t.Errorf("expected system_instruction in payload")
		}
		genCfg, _ := payload["generationConfig"].(map[string]any)
		if genCfg["responseMimeType"] != "application/json" {
			t.Errorf("expected responseMimeType=application/json, got %v", genCfg)
		}

		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"detectedPurpose\":\"API\"}"}]}}]}`))
	}))
	defer srv.Close()

	p := NewGeminiProvider("secret-gem", "", srv.URL)
	p.retryDelay = 5 * time.Millisecond

	resp, err := p.Complete(context.Background(), ports.AIRequest{
		SystemPrompt: "Be concise",
		UserPrompt:   "Analyze repo",
		Temperature:  0.2,
		JSONMode:     true,
	})
	if err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	if resp.Text != `{"detectedPurpose":"API"}` || resp.Provider != "gemini" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if atomic.LoadInt32(&attempts) != 2 {
		t.Errorf("expected 2 attempts (1 retry on 429), got %d", attempts)
	}
}

func TestOpenAIAndOllamaProviders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); !strings.HasPrefix(auth, "Bearer ") {
			t.Errorf("expected Bearer Authorization header, got %q", auth)
		}
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		rf, _ := payload["response_format"].(map[string]any)
		if rf["type"] != "json_object" {
			t.Errorf("expected response_format json_object, got %v", payload["response_format"])
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"ok\":true}"}}]}`))
	}))
	defer srv.Close()

	oai := NewOpenAIProvider("openai", "sk-test", "", srv.URL)
	resp, err := oai.Complete(context.Background(), ports.AIRequest{
		SystemPrompt: "sys",
		UserPrompt:   "usr",
		JSONMode:     true,
	})
	if err != nil {
		t.Fatalf("OpenAI Complete failed: %v", err)
	}
	if resp.Text != `{"ok":true}` || resp.Provider != "openai" || resp.Model != "gpt-4o-mini" {
		t.Fatalf("unexpected OpenAI response: %+v", resp)
	}

	oll := NewOpenAIProvider("ollama", "", "", srv.URL)
	resp2, err := oll.Complete(context.Background(), ports.AIRequest{
		UserPrompt: "usr",
		JSONMode:   true,
	})
	if err != nil {
		t.Fatalf("Ollama Complete failed: %v", err)
	}
	if resp2.Provider != "ollama" || resp2.Model != "llama3.1" {
		t.Fatalf("unexpected Ollama response: %+v", resp2)
	}
}

func TestProviderHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
	}))
	defer srv.Close()

	p := NewGeminiProvider("bad-key", "", srv.URL)
	if _, err := p.Complete(context.Background(), ports.AIRequest{UserPrompt: "hi"}); err == nil {
		t.Fatal("expected error on 401 response, got nil")
	}
}

func TestBYOKFactoryResolveProvider(t *testing.T) {
	cases := []struct {
		name         string
		env          map[string]string
		provider     string
		model        string
		noAI         bool
		wantProvider string
		wantNil      bool
		wantErr      bool
	}{
		{
			name:         "no-ai flag overrides everything",
			env:          map[string]string{"GEMINI_API_KEY": "g-key"},
			provider:     "gemini",
			noAI:         true,
			wantProvider: "none",
			wantNil:      true,
		},
		{
			name:         "auto without keys falls back cleanly to none",
			env:          map[string]string{},
			provider:     "auto",
			wantProvider: "none",
			wantNil:      true,
		},
		{
			name:         "auto picks gemini when GEMINI_API_KEY present",
			env:          map[string]string{"GEMINI_API_KEY": "g-key"},
			provider:     "auto",
			wantProvider: "gemini",
		},
		{
			name:         "auto picks openai when only OPENAI_API_KEY present",
			env:          map[string]string{"OPENAI_API_KEY": "o-key"},
			provider:     "",
			wantProvider: "openai",
		},
		{
			name:     "explicit gemini without key returns error",
			env:      map[string]string{},
			provider: "gemini",
			wantErr:  true,
		},
		{
			name:     "explicit openai without key returns error",
			env:      map[string]string{},
			provider: "openai",
			wantErr:  true,
		},
		{
			name:         "explicit ollama works without key",
			env:          map[string]string{"OLLAMA_BASE_URL": "http://127.0.0.1:11434/v1"},
			provider:     "ollama",
			model:        "qwen2.5-coder",
			wantProvider: "ollama",
		},
		{
			name:     "unknown provider errors",
			env:      map[string]string{},
			provider: "unknown-llm",
			wantErr:  true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			factory := &BYOKFactory{
				getenv: func(k string) string { return c.env[k] },
			}
			prov, cfg, err := factory.ResolveProvider(c.provider, c.model, c.noAI)
			if c.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if (prov == nil) != c.wantNil {
				t.Fatalf("provider nil = %v, want %v", prov == nil, c.wantNil)
			}
			if cfg.Provider != c.wantProvider {
				t.Errorf("cfg.Provider = %q, want %q", cfg.Provider, c.wantProvider)
			}
		})
	}
}
