package ports

import (
	"context"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

// AIRequest represents a prompt payload sent to a configured LLM provider.
type AIRequest struct {
	SystemPrompt string
	UserPrompt   string
	Temperature  float64
	JSONMode     bool
}

// AIResponse holds the generated response from an LLM provider.
type AIResponse struct {
	Text     string
	Provider string
	Model    string
}

// AIProvider abstracts external or local LLM completion endpoints (BYOK or Cloud).
type AIProvider interface {
	Name() string
	Complete(ctx context.Context, req AIRequest) (AIResponse, error)
}

// AIProviderFactory resolves an AIProvider from configuration and environment variables.
type AIProviderFactory interface {
	ResolveProvider(provider, model string, noAI bool) (AIProvider, domain.AIConfig, error)
}

// ConfigStore persists and loads .sophiacode/config.json.
type ConfigStore interface {
	SaveConfig(rootDir string, cfg *domain.ProjectConfig) error
	LoadConfig(rootDir string) (*domain.ProjectConfig, error)
}

// RulesStore persists, loads, lists, and deletes modular rule files under .agents/rules/.
type RulesStore interface {
	SaveRule(rootDir, filename, content string) error
	LoadRule(rootDir, filename string) (string, error)
	ListRules(rootDir string) ([]string, error)
	DeleteRule(rootDir, filename string) (bool, error)
}

// Prompter decouples interactive Q&A from terminal I/O, tests, or future Web UI flows.
type Prompter interface {
	AskText(prompt, defaultValue string) (string, error)
	AskChoice(prompt string, options []string, defaultIdx int) (int, error)
}
