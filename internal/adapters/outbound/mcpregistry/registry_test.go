package mcpregistry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

func TestLocalMCPRegistryProjectCRUDAndRedaction(t *testing.T) {
	root := t.TempDir()
	reg := NewLocalMCPRegistryWithSources()

	// Missing .mcp.json returns empty slice
	list, err := reg.ListProjectMCPs(root)
	if err != nil || len(list) != 0 {
		t.Fatalf("expected empty project MCPs, got (%v, %v)", list, err)
	}

	// Preserve existing top-level keys in .mcp.json
	if err := os.WriteFile(filepath.Join(root, ".mcp.json"), []byte(`{"customFlag":true,"mcpServers":{}}`), 0o644); err != nil {
		t.Fatalf("write initial .mcp.json: %v", err)
	}

	err = reg.UpsertProjectMCP(root, domain.MCPAddInput{
		Name:    "sqlite",
		Command: "npx",
		Args:    []string{"-y", "@modelcontextprotocol/server-sqlite"},
		Env: map[string]string{
			"DB_PASSWORD": "super-secret-value-123",
			"API_TOKEN":   "tok-xyz",
		},
	})
	if err != nil {
		t.Fatalf("UpsertProjectMCP failed: %v", err)
	}

	list, err = reg.ListProjectMCPs(root)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 project MCP, got (%+v, %v)", list, err)
	}

	srv := list[0]
	if srv.Name != "sqlite" || srv.Scope != domain.MCPScopeProject || srv.ReadOnly {
		t.Fatalf("unexpected server metadata: %+v", srv)
	}
	if !slices.Equal(srv.EnvKeys, []string{"API_TOKEN", "DB_PASSWORD"}) {
		t.Fatalf("expected sorted EnvKeys, got %v", srv.EnvKeys)
	}

	// Ensure secret values are never exposed in serialized domain.MCPServer
	serialized, _ := json.Marshal(srv)
	if strings.Contains(string(serialized), "super-secret-value-123") || strings.Contains(string(serialized), "tok-xyz") {
		t.Fatalf("secret env value leaked into MCPServer: %s", string(serialized))
	}

	// Verify unrelated key preserved
	rawAfter, _ := os.ReadFile(filepath.Join(root, ".mcp.json"))
	if !strings.Contains(string(rawAfter), `"customFlag": true`) {
		t.Fatalf("expected customFlag preserved, got:\n%s", string(rawAfter))
	}

	// Remove
	removed, err := reg.RemoveProjectMCP(root, "sqlite")
	if err != nil || !removed {
		t.Fatalf("expected removed=true, got (%v, %v)", removed, err)
	}
	removedAgain, err := reg.RemoveProjectMCP(root, "sqlite")
	if err != nil || removedAgain {
		t.Fatalf("expected removed=false on second call, got (%v, %v)", removedAgain, err)
	}
}

func TestLocalMCPRegistryEnvironmentDiscovery(t *testing.T) {
	envDir := t.TempDir()
	cursorPath := filepath.Join(envDir, "cursor.json")
	antigravityPath := filepath.Join(envDir, "antigravity.json")
	brokenPath := filepath.Join(envDir, "broken.json")

	if err := os.WriteFile(cursorPath, []byte(`{
  "mcpServers": {
    "github": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {"GITHUB_TOKEN": "ghp_secret"}
    }
  }
}`), 0o644); err != nil {
		t.Fatalf("write cursor.json: %v", err)
	}

	if err := os.WriteFile(antigravityPath, []byte(`{
  "mcpServers": {
    "remote-mcp": {
      "serverUrl": "https://api.example.com/mcp"
    }
  }
}`), 0o644); err != nil {
		t.Fatalf("write antigravity.json: %v", err)
	}

	if err := os.WriteFile(brokenPath, []byte(`{not-json`), 0o644); err != nil {
		t.Fatalf("write broken.json: %v", err)
	}

	reg := NewLocalMCPRegistryWithSources(
		EnvSource{Source: "cursor", Path: cursorPath},
		EnvSource{Source: "antigravity", Path: antigravityPath},
		EnvSource{Source: "broken", Path: brokenPath},
		EnvSource{Source: "missing", Path: filepath.Join(envDir, "does-not-exist.json")},
	)

	envMCPs, err := reg.ListEnvironmentMCPs()
	if err != nil {
		t.Fatalf("ListEnvironmentMCPs failed: %v", err)
	}
	if len(envMCPs) != 2 {
		t.Fatalf("expected 2 environment MCPs, got %+v", envMCPs)
	}
	if envMCPs[0].Source != "antigravity" || envMCPs[0].URL != "https://api.example.com/mcp" || !envMCPs[0].ReadOnly {
		t.Fatalf("unexpected antigravity MCP: %+v", envMCPs[0])
	}
	if envMCPs[1].Source != "cursor" || !slices.Equal(envMCPs[1].EnvKeys, []string{"GITHUB_TOKEN"}) || !envMCPs[1].ReadOnly {
		t.Fatalf("unexpected cursor MCP: %+v", envMCPs[1])
	}
}
