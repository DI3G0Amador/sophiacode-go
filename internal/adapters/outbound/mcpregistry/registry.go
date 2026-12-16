package mcpregistry

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.MCPRegistry = (*LocalMCPRegistry)(nil)

// EnvSource names a read-only environment MCP configuration file.
type EnvSource struct {
	Source string
	Path   string
}

// LocalMCPRegistry manages project .mcp.json and discovers environment MCP configs read-only.
type LocalMCPRegistry struct {
	envSources []EnvSource
}

// NewLocalMCPRegistry constructs a LocalMCPRegistry using standard local agent config paths.
func NewLocalMCPRegistry() *LocalMCPRegistry {
	var sources []EnvSource
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		sources = append(sources,
			EnvSource{Source: "claude", Path: filepath.Join(home, ".claude.json")},
			EnvSource{Source: "cursor", Path: filepath.Join(home, ".cursor", "mcp.json")},
			EnvSource{Source: "antigravity", Path: filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")},
			EnvSource{Source: "antigravity", Path: filepath.Join(home, ".gemini", "config", "mcp_config.json")},
		)
	}
	if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
		sources = append(sources, EnvSource{
			Source: "claude-desktop",
			Path:   filepath.Join(appData, "Claude", "claude_desktop_config.json"),
		})
	}
	return &LocalMCPRegistry{envSources: sources}
}

// NewLocalMCPRegistryWithSources constructs a LocalMCPRegistry with explicit read-only sources (useful for tests).
func NewLocalMCPRegistryWithSources(sources ...EnvSource) *LocalMCPRegistry {
	return &LocalMCPRegistry{envSources: sources}
}

type rawMCPServer struct {
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	URL       string            `json:"url,omitempty"`
	ServerURL string            `json:"serverUrl,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
}

// ListProjectMCPs reads <rootDir>/.mcp.json and returns project-scoped MCP servers without secret env values.
func (r *LocalMCPRegistry) ListProjectMCPs(rootDir string) ([]domain.MCPServer, error) {
	target := filepath.Join(rootDir, ".mcp.json")
	raw, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []domain.MCPServer{}, nil
		}
		return nil, fmt.Errorf("read %s: %w", target, err)
	}

	servers, err := parseMCPServersJSON(raw, domain.MCPScopeProject, ".mcp.json", false)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", target, err)
	}
	return servers, nil
}

// ListEnvironmentMCPs inspects local agent config files read-only and returns discovered MCP servers.
func (r *LocalMCPRegistry) ListEnvironmentMCPs() ([]domain.MCPServer, error) {
	var all []domain.MCPServer
	seen := make(map[string]bool)

	for _, src := range r.envSources {
		if src.Path == "" {
			continue
		}
		raw, err := os.ReadFile(src.Path)
		if err != nil {
			continue
		}
		servers, err := parseMCPServersJSON(raw, domain.MCPScopeEnvironment, src.Source, true)
		if err != nil {
			continue
		}
		for _, srv := range servers {
			dedupeKey := srv.Source + ":" + srv.Name
			if !seen[dedupeKey] {
				seen[dedupeKey] = true
				all = append(all, srv)
			}
		}
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].Source != all[j].Source {
			return all[i].Source < all[j].Source
		}
		return all[i].Name < all[j].Name
	})
	return all, nil
}

// UpsertProjectMCP adds or updates a server entry in <rootDir>/.mcp.json, preserving other top-level keys.
func (r *LocalMCPRegistry) UpsertProjectMCP(rootDir string, input domain.MCPAddInput) error {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return fmt.Errorf("MCP server name is required")
	}
	if strings.TrimSpace(input.Command) == "" && strings.TrimSpace(input.URL) == "" {
		return fmt.Errorf("MCP server %q requires either command or url", name)
	}

	target := filepath.Join(rootDir, ".mcp.json")
	doc := make(map[string]any)
	if raw, err := os.ReadFile(target); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("parse existing .mcp.json: %w", err)
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read existing .mcp.json: %w", err)
	}

	serversMap, ok := doc["mcpServers"].(map[string]any)
	if !ok || serversMap == nil {
		serversMap = make(map[string]any)
	}

	entry := make(map[string]any)
	if cmd := strings.TrimSpace(input.Command); cmd != "" {
		entry["command"] = cmd
		if len(input.Args) > 0 {
			entry["args"] = input.Args
		}
	}
	if u := strings.TrimSpace(input.URL); u != "" {
		entry["url"] = u
	}
	if len(input.Env) > 0 {
		entry["env"] = input.Env
	}

	serversMap[name] = entry
	doc["mcpServers"] = serversMap

	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal .mcp.json: %w", err)
	}
	payload = append(payload, '\n')

	if err := os.WriteFile(target, payload, 0o644); err != nil {
		return fmt.Errorf("write .mcp.json: %w", err)
	}
	return nil
}

// RemoveProjectMCP removes a named server from <rootDir>/.mcp.json.
func (r *LocalMCPRegistry) RemoveProjectMCP(rootDir, name string) (bool, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false, fmt.Errorf("MCP server name is required")
	}

	target := filepath.Join(rootDir, ".mcp.json")
	raw, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("read .mcp.json: %w", err)
	}

	doc := make(map[string]any)
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false, fmt.Errorf("parse .mcp.json: %w", err)
	}

	serversMap, ok := doc["mcpServers"].(map[string]any)
	if !ok || serversMap == nil {
		return false, nil
	}
	if _, exists := serversMap[trimmed]; !exists {
		return false, nil
	}

	delete(serversMap, trimmed)
	doc["mcpServers"] = serversMap

	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, fmt.Errorf("marshal .mcp.json: %w", err)
	}
	payload = append(payload, '\n')

	if err := os.WriteFile(target, payload, 0o644); err != nil {
		return false, fmt.Errorf("write .mcp.json: %w", err)
	}
	return true, nil
}

func parseMCPServersJSON(
	raw []byte,
	scope domain.MCPScope,
	source string,
	readOnly bool,
) ([]domain.MCPServer, error) {
	var wrapper struct {
		MCPServers map[string]rawMCPServer `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return nil, err
	}
	if len(wrapper.MCPServers) == 0 {
		return []domain.MCPServer{}, nil
	}

	names := make([]string, 0, len(wrapper.MCPServers))
	for name := range wrapper.MCPServers {
		names = append(names, name)
	}
	sort.Strings(names)

	servers := make([]domain.MCPServer, 0, len(names))
	for _, name := range names {
		item := wrapper.MCPServers[name]
		u := strings.TrimSpace(item.URL)
		if u == "" {
			u = strings.TrimSpace(item.ServerURL)
		}

		var envKeys []string
		for k := range item.Env {
			envKeys = append(envKeys, k)
		}
		sort.Strings(envKeys)

		servers = append(servers, domain.MCPServer{
			Name:     name,
			Command:  strings.TrimSpace(item.Command),
			Args:     item.Args,
			URL:      u,
			EnvKeys:  envKeys,
			Scope:    scope,
			Source:   source,
			ReadOnly: readOnly,
		})
	}
	return servers, nil
}
