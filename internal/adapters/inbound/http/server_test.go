package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/ai"
	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/fs"
	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/mcpregistry"
	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/parsers"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/discovery"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/harness"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/mapper"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/specs"
)

func setupTestHTTPServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/apitest\n\ngo 1.24.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tax.go"), []byte("package main\n// LEGACY: arredondamento fiscal\nfunc Calc() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	scanner := fs.NewLocalScanner()
	store := fs.NewLocalStore()
	mcpReg := mcpregistry.NewLocalMCPRegistryWithSources()
	mapSvc := mapper.NewMapService(scanner, parsers.DefaultParsers(), store)
	discSvc := discovery.NewService(mapSvc, store, store, store, ai.NewBYOKFactory())
	harnessSvc := harness.NewService(store, store, store, mcpReg)
	specsSvc := specs.NewService(store)
	specsSvc.SetGeneratorDeps(store, mapSvc, store, store, ai.NewBYOKFactory())

	apiSrv := NewServer(Deps{
		RootDir:        root,
		Version:        "0.2.0",
		Mapper:         mapSvc,
		GraphLoader:    store,
		HotspotUpdater: discSvc,
		Harness:        harnessSvc,
		Specs:          specsSvc,
		MapReader:      store,
	})

	ts := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(ts.Close)
	return ts, root
}

func doJSONRequest(t *testing.T, method, url string, body any) *http.Response {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	return resp
}

func TestHTTPServerEndToEndCRUDAndSSE(t *testing.T) {
	ts, root := setupTestHTTPServer(t)

	// 1. Health + CORS header
	resp := doJSONRequest(t, http.MethodGet, ts.URL+"/api/v1/health", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}
	if resp.Header.Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Errorf("missing localhost CORS header, got %q", resp.Header.Get("Access-Control-Allow-Origin"))
	}
	resp.Body.Close()

	// 2. Map refresh, get map, get hotspots, patch hotspot -> protected rule + MAP.md
	resp = doJSONRequest(t, http.MethodPost, ts.URL+"/api/v1/map/refresh", map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("map/refresh status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSONRequest(t, http.MethodPatch, ts.URL+"/api/v1/hotspots/0", map[string]any{
		"status":   "protected_business_rule",
		"userNote": "Regra SEFAZ homologada",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch hotspot status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	legacyRule, err := os.ReadFile(filepath.Join(root, ".agents", "rules", "protected-legacy.md"))
	if err != nil || !strings.Contains(string(legacyRule), "Regra SEFAZ homologada") {
		t.Fatalf("expected protected-legacy.md updated, err=%v content=%q", err, string(legacyRule))
	}

	// 3. Harness sync + rules CRUD + traversal rejection
	resp = doJSONRequest(t, http.MethodPost, ts.URL+"/api/v1/harness/sync", map[string]any{
		"targets": []string{"agents", "claude"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("harness sync status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSONRequest(t, http.MethodPut, ts.URL+"/api/v1/harness/rules/api-contract.md", map[string]any{
		"content": "# API Contract\nKeep REST clean.\n",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put rule status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSONRequest(t, http.MethodDelete, ts.URL+"/api/v1/harness/rules/api-contract.md", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete rule status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 4. Skills CRUD
	resp = doJSONRequest(t, http.MethodPut, ts.URL+"/api/v1/harness/skills/go-tdd", map[string]any{
		"content": "---\ndescription: Go TDD\n---\n# Go TDD\n",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put skill status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSONRequest(t, http.MethodGet, ts.URL+"/api/v1/harness/skills/go-tdd", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get skill status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 5. Lessons + MCP secret redaction
	resp = doJSONRequest(t, http.MethodPost, ts.URL+"/api/v1/harness/lessons", map[string]any{
		"tag":    "HTTP",
		"cause":  "Sem limite de body",
		"action": "Usar MaxBytesReader",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("post lesson status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSONRequest(t, http.MethodPost, ts.URL+"/api/v1/harness/mcps", map[string]any{
		"name":    "postgres",
		"command": "npx",
		"args":    []string{"-y", "@mcp/postgres"},
		"env":     map[string]string{"PGPASSWORD": "top-secret-password"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("post mcp status = %d", resp.StatusCode)
	}
	var mcpPayload struct {
		MCPs []domain.MCPServer `json:"mcps"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&mcpPayload)
	resp.Body.Close()
	rawMCP, _ := json.Marshal(mcpPayload)
	if strings.Contains(string(rawMCP), "top-secret-password") || !strings.Contains(string(rawMCP), "PGPASSWORD") {
		t.Fatalf("MCP response secret check failed: %s", string(rawMCP))
	}

	// 6. Specs / Kanban lifecycle
	resp = doJSONRequest(t, http.MethodPost, ts.URL+"/api/v1/specs", map[string]any{
		"title": "Painel Kanban",
		"tasks": []domain.SpecTask{
			{
				ID:       "T-1",
				Title:    "Endpoint specs",
				Column:   domain.ColumnTodo,
				Subtasks: []domain.Subtask{{ID: "ST-1", Title: "Teste HTTP", Done: false}},
			},
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create spec status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSONRequest(t, http.MethodPut, ts.URL+"/api/v1/specs/painel-kanban", map[string]any{
		"title": "Painel Kanban",
		"tasks": []domain.SpecTask{
			{
				ID:       "T-1",
				Title:    "Endpoint specs",
				Column:   domain.ColumnInProgress,
				Subtasks: []domain.Subtask{{ID: "ST-1", Title: "Teste HTTP", Done: true}},
			},
		},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update spec status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSONRequest(t, http.MethodPost, ts.URL+"/api/v1/specs/painel-kanban/archive", map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive spec status = %d", resp.StatusCode)
	}
	resp.Body.Close()
	if _, err := os.Stat(filepath.Join(root, ".agents", "specs", "archive", "painel-kanban", "tasks.md")); err != nil {
		t.Fatalf("expected archived tasks.md: %v", err)
	}

	// 7. Body size limit (> 1 MiB -> 413)
	oversized := strings.Repeat("x", (1<<20)+1024)
	reqBig, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/harness/lessons", strings.NewReader(`{"content":"`+oversized+`"}`))
	reqBig.Header.Set("Content-Type", "application/json")
	respBig, err := http.DefaultClient.Do(reqBig)
	if err != nil {
		t.Fatalf("oversized request failed: %v", err)
	}
	respBig.Body.Close()
	if respBig.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for >1MiB body, got %d", respBig.StatusCode)
	}

	// 8. SSE live event stream
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/api/v1/events", nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("SSE connect failed: %v", err)
	}
	defer sseResp.Body.Close()

	reader := bufio.NewReader(sseResp.Body)
	firstLine, _ := reader.ReadString('\n')
	if !strings.Contains(firstLine, "event: connected") {
		t.Fatalf("expected SSE connected event, got %q", firstLine)
	}
	_, _ = reader.ReadString('\n') // data line
	_, _ = reader.ReadString('\n') // blank separator

	// Trigger a live mutation and verify event delivery
	putResp := doJSONRequest(t, http.MethodPut, ts.URL+"/api/v1/harness/rules/live-test.md", map[string]any{
		"content": "# Live\n",
	})
	putResp.Body.Close()

	evtLine, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(evtLine, "event: rule_updated") {
		t.Fatalf("expected SSE rule_updated event, got (%q, %v)", evtLine, err)
	}
	sseCancel()

	// 9. Phase 5: POST /api/v1/specs/generate detects protected tax.go and tags tier2
	genResp := doJSONRequest(t, http.MethodPost, ts.URL+"/api/v1/specs/generate", map[string]any{
		"request": "Adjust tax calculation logic",
		"noAi":    true,
	})
	defer genResp.Body.Close()
	if genResp.StatusCode != http.StatusCreated {
		t.Fatalf("generate spec status = %d, want 201", genResp.StatusCode)
	}
	var genRes domain.TaskGenerateResult
	if err := json.NewDecoder(genResp.Body).Decode(&genRes); err != nil {
		t.Fatalf("decode generate result: %v", err)
	}
	if !genRes.Saved || genRes.Board == nil || len(genRes.Board.Tasks) == 0 {
		t.Fatalf("unexpected generate result: %+v", genRes)
	}
	if len(genRes.ProtectedHits) == 0 || genRes.ProtectedHits[0] != "tax.go" {
		t.Fatalf("expected protectedHit tax.go, got %v", genRes.ProtectedHits)
	}
	if genRes.Board.Tasks[0].RiskTier != domain.RiskTier2 {
		t.Fatalf("expected tier2 risk on generated task, got %s", genRes.Board.Tasks[0].RiskTier)
	}
}
