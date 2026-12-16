package ai

import (
	"fmt"
	"os"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.AIProviderFactory = (*BYOKFactory)(nil)

// BYOKFactory resolves an AI provider from explicit CLI flags or environment variables.
type BYOKFactory struct {
	getenv func(string) string
}

// NewBYOKFactory constructs a BYOKFactory backed by os.Getenv.
func NewBYOKFactory() *BYOKFactory {
	return &BYOKFactory{getenv: os.Getenv}
}

// ResolveProvider selects the AI provider without persisting secrets to ProjectConfig.
func (f *BYOKFactory) ResolveProvider(provider, model string, noAI bool) (ports.AIProvider, domain.AIConfig, error) {
	if noAI {
		return nil, domain.AIConfig{Provider: "none"}, nil
	}

	norm := strings.ToLower(strings.TrimSpace(provider))
	normModel := strings.TrimSpace(model)

	switch norm {
	case "none":
		return nil, domain.AIConfig{Provider: "none"}, nil

	case "", "auto":
		if key := strings.TrimSpace(f.getenv("GEMINI_API_KEY")); key != "" {
			p := NewGeminiProvider(key, normModel, f.getenv("GEMINI_BASE_URL"))
			return p, domain.AIConfig{Provider: p.Name(), Model: p.model}, nil
		}
		if key := strings.TrimSpace(f.getenv("OPENAI_API_KEY")); key != "" {
			p := NewOpenAIProvider("openai", key, normModel, f.getenv("OPENAI_BASE_URL"))
			return p, domain.AIConfig{Provider: p.Name(), Model: p.model}, nil
		}
		return nil, domain.AIConfig{Provider: "none"}, nil

	case "gemini":
		key := strings.TrimSpace(f.getenv("GEMINI_API_KEY"))
		if key == "" {
			return nil, domain.AIConfig{}, fmt.Errorf("GEMINI_API_KEY não definida no ambiente (use --no-ai para continuar offline)")
		}
		p := NewGeminiProvider(key, normModel, f.getenv("GEMINI_BASE_URL"))
		return p, domain.AIConfig{Provider: p.Name(), Model: p.model}, nil

	case "openai":
		key := strings.TrimSpace(f.getenv("OPENAI_API_KEY"))
		if key == "" {
			return nil, domain.AIConfig{}, fmt.Errorf("OPENAI_API_KEY não definida no ambiente (use --no-ai para continuar offline)")
		}
		p := NewOpenAIProvider("openai", key, normModel, f.getenv("OPENAI_BASE_URL"))
		return p, domain.AIConfig{Provider: p.Name(), Model: p.model}, nil

	case "ollama":
		baseURL := strings.TrimSpace(f.getenv("OLLAMA_BASE_URL"))
		p := NewOpenAIProvider("ollama", "ollama", normModel, baseURL)
		return p, domain.AIConfig{Provider: p.Name(), Model: p.model, BaseURL: p.baseURL}, nil

	default:
		return nil, domain.AIConfig{}, fmt.Errorf("provedor de IA desconhecido %q (suportados: auto, none, gemini, openai, ollama)", provider)
	}
}
