package discovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

type fakeMapper struct {
	result *domain.MapResult
	err    error
}

func (f *fakeMapper) MapRepo(_ domain.MapOptions) (*domain.MapResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

type fakeGraphStore struct {
	savedGraph *domain.RepoGraph
	savedMD    string
}

func (f *fakeGraphStore) SaveGraph(_ string, graph *domain.RepoGraph) error {
	f.savedGraph = graph
	return nil
}
func (f *fakeGraphStore) LoadGraph(_ string) (*domain.RepoGraph, error) {
	if f.savedGraph == nil {
		return nil, os.ErrNotExist
	}
	return f.savedGraph, nil
}
func (f *fakeGraphStore) SaveMarkdownMap(_ string, markdown string) error {
	f.savedMD = markdown
	return nil
}

type fakeConfigStore struct {
	prev *domain.ProjectConfig
	save *domain.ProjectConfig
}

func (f *fakeConfigStore) SaveConfig(_ string, cfg *domain.ProjectConfig) error {
	f.save = cfg
	return nil
}
func (f *fakeConfigStore) LoadConfig(_ string) (*domain.ProjectConfig, error) {
	if f.prev == nil {
		return nil, fmt.Errorf("missing: %w", os.ErrNotExist)
	}
	return f.prev, nil
}

type fakeRulesStore struct {
	files map[string]string
}

func (f *fakeRulesStore) SaveRule(_ string, filename, content string) error {
	if f.files == nil {
		f.files = make(map[string]string)
	}
	f.files[filename] = content
	return nil
}
func (f *fakeRulesStore) LoadRule(_ string, filename string) (string, error) {
	return f.files[filename], nil
}
func (f *fakeRulesStore) ListRules(_ string) ([]string, error) {
	var out []string
	for k := range f.files {
		out = append(out, k)
	}
	slices.Sort(out)
	return out, nil
}
func (f *fakeRulesStore) DeleteRule(_ string, filename string) (bool, error) {
	if _, ok := f.files[filename]; !ok {
		return false, nil
	}
	delete(f.files, filename)
	return true, nil
}

type fakeAIFactory struct {
	provider ports.AIProvider
	cfg      domain.AIConfig
	err      error
}

func (f *fakeAIFactory) ResolveProvider(_ string, _ string, noAI bool) (ports.AIProvider, domain.AIConfig, error) {
	if noAI {
		return nil, domain.AIConfig{Provider: "none"}, nil
	}
	if f.err != nil {
		return nil, domain.AIConfig{}, f.err
	}
	return f.provider, f.cfg, nil
}

type fakeAIProvider struct {
	resp ports.AIResponse
	err  error
}

func (f *fakeAIProvider) Name() string { return "gemini" }
func (f *fakeAIProvider) Complete(_ context.Context, _ ports.AIRequest) (ports.AIResponse, error) {
	if f.err != nil {
		return ports.AIResponse{}, f.err
	}
	return f.resp, nil
}

type fakePrompter struct {
	textAnswers   []string
	choiceAnswers []int
	textIdx       int
	choiceIdx     int
}

func (f *fakePrompter) AskText(_, defaultValue string) (string, error) {
	if f.textIdx >= len(f.textAnswers) {
		return defaultValue, nil
	}
	ans := f.textAnswers[f.textIdx]
	f.textIdx++
	return ans, nil
}

func (f *fakePrompter) AskChoice(_ string, _ []string, defaultIdx int) (int, error) {
	if f.choiceIdx >= len(f.choiceAnswers) {
		return defaultIdx, nil
	}
	ans := f.choiceAnswers[f.choiceIdx]
	f.choiceIdx++
	return ans, nil
}

func sampleMapResult() *domain.MapResult {
	return &domain.MapResult{
		Graph: &domain.RepoGraph{
			SchemaVersion: "1.0",
			RootName:      "erp-fiscal",
			DetectedStack: []string{"Go"},
			TotalFiles:    1,
			Nodes: map[string]*domain.FileNode{
				"billing/tax.go": {
					Path:     "billing/tax.go",
					Language: "Go",
					Kind:     domain.NodeKindCode,
					Lines:    120,
					Rank:     0.9,
				},
			},
			Hotspots: []domain.Hotspot{
				{
					FilePath: "billing/tax.go",
					Line:     42,
					Reason:   "Marcador LEGACY: // LEGACY: arredondamento SEFAZ",
					Code:     "LEGACY_MARKER",
					Severity: domain.SeverityHigh,
					Status:   domain.HotspotPendingReview,
				},
			},
		},
		MarkdownMap: "# SophiaCode Macro Map — erp-fiscal\n",
	}
}

func TestRunInteractiveOfflineLegacyShielding(t *testing.T) {
	gs := &fakeGraphStore{}
	cs := &fakeConfigStore{}
	rs := &fakeRulesStore{}
	svc := NewService(
		&fakeMapper{result: sampleMapResult()},
		gs,
		cs,
		rs,
		&fakeAIFactory{},
	)
	svc.now = func() time.Time { return time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC) }

	prompter := &fakePrompter{
		textAnswers: []string{
			"Motor de cálculo fiscal NF-e",
			"Não alterar layout legado sem aprovação fiscal",
			"Empresas do Simples Nacional",
			"Arredondamento SEFAZ é intocável",
			"Postgres + fila interna",
			"Homologado pela contabilidade",
		},
		choiceAnswers: []int{0}, // Protected business rule
	}

	res, err := svc.RunInteractive(context.Background(), domain.InitOptions{
		RootDir: "erp-fiscal",
		NoAI:    true,
	}, prompter)
	if err != nil {
		t.Fatalf("RunInteractive failed: %v", err)
	}

	if res.UsedAI {
		t.Error("expected UsedAI=false in --no-ai mode")
	}
	if res.ProtectedCount != 1 || res.TechDebtCount != 0 || res.PendingCount != 0 {
		t.Fatalf("unexpected counts: protected=%d debt=%d pending=%d", res.ProtectedCount, res.TechDebtCount, res.PendingCount)
	}
	if gs.savedGraph.Hotspots[0].Status != domain.HotspotProtectedBusinessRule {
		t.Errorf("expected hotspot status protected_business_rule, got %s", gs.savedGraph.Hotspots[0].Status)
	}
	if gs.savedGraph.Hotspots[0].UserNote != "Homologado pela contabilidade" {
		t.Errorf("unexpected user note: %q", gs.savedGraph.Hotspots[0].UserNote)
	}
	if !slices.Contains(gs.savedGraph.Nodes["billing/tax.go"].Tags, "protected-legacy") {
		t.Errorf("expected protected-legacy tag on node, got %v", gs.savedGraph.Nodes["billing/tax.go"].Tags)
	}
	if !strings.Contains(rs.files["protected-legacy.md"], "Homologado pela contabilidade") {
		t.Errorf("expected note in protected-legacy.md, got:\n%s", rs.files["protected-legacy.md"])
	}
	if !strings.Contains(rs.files["business-rules.md"], "Motor de cálculo fiscal NF-e") {
		t.Errorf("expected purpose in business-rules.md, got:\n%s", rs.files["business-rules.md"])
	}
	if !strings.Contains(gs.savedMD, "Protected Business Rules") || !strings.Contains(gs.savedMD, "Homologado pela contabilidade") {
		t.Errorf("expected English protected rule section in MAP.md, got:\n%s", gs.savedMD)
	}
}

func TestRunInteractiveWithAIAndFallback(t *testing.T) {
	t.Run("AI fenced JSON succeeds", func(t *testing.T) {
		gs := &fakeGraphStore{}
		cs := &fakeConfigStore{}
		rs := &fakeRulesStore{}
		aiProv := &fakeAIProvider{
			resp: ports.AIResponse{
				Provider: "gemini",
				Model:    "gemini-2.5-flash",
				Text:     "```json\n{\"detectedPurpose\":\"Sistema Fiscal\",\"questions\":[{\"id\":\"q1\",\"question\":\"Qual UF principal?\"}]}\n```",
			},
		}
		svc := NewService(
			&fakeMapper{result: sampleMapResult()},
			gs,
			cs,
			rs,
			&fakeAIFactory{provider: aiProv, cfg: domain.AIConfig{Provider: "gemini", Model: "gemini-2.5-flash"}},
		)

		res, err := svc.RunInteractive(context.Background(), domain.InitOptions{
			RootDir:        "erp-fiscal",
			NonInteractive: true,
		}, nil)
		if err != nil {
			t.Fatalf("RunInteractive failed: %v", err)
		}
		if !res.UsedAI {
			t.Errorf("expected UsedAI=true, warning=%q", res.AIWarning)
		}
		if res.Config.Purpose != "Sistema Fiscal" {
			t.Errorf("expected AI purpose 'Sistema Fiscal', got %q", res.Config.Purpose)
		}
	})

	t.Run("AI error falls back cleanly to heuristic", func(t *testing.T) {
		gs := &fakeGraphStore{}
		cs := &fakeConfigStore{}
		rs := &fakeRulesStore{}
		aiProv := &fakeAIProvider{err: errors.New("timeout")}
		svc := NewService(
			&fakeMapper{result: sampleMapResult()},
			gs,
			cs,
			rs,
			&fakeAIFactory{provider: aiProv, cfg: domain.AIConfig{Provider: "gemini", Model: "gemini-2.5-flash"}},
		)

		res, err := svc.RunInteractive(context.Background(), domain.InitOptions{
			RootDir:        "erp-fiscal",
			NonInteractive: true,
		}, nil)
		if err != nil {
			t.Fatalf("RunInteractive should not fail on AI fallback: %v", err)
		}
		if res.UsedAI || res.AIWarning == "" {
			t.Fatalf("expected UsedAI=false and non-empty AIWarning, got usedAI=%v warning=%q", res.UsedAI, res.AIWarning)
		}
		if res.PendingCount != 1 {
			t.Errorf("expected 1 pending hotspot in non-interactive mode, got %d", res.PendingCount)
		}
	})
}

func TestUpdateHotspotReconcilesTagsAndFiles(t *testing.T) {
	gs := &fakeGraphStore{
		savedGraph: sampleMapResult().Graph,
	}
	rs := &fakeRulesStore{}
	svc := NewService(&fakeMapper{}, gs, &fakeConfigStore{}, rs, &fakeAIFactory{})

	graph, err := svc.UpdateHotspot("erp-fiscal", domain.HotspotUpdateInput{
		Index:    0,
		Status:   domain.HotspotProtectedBusinessRule,
		UserNote: "Blindado pela UI",
	}, 4000)
	if err != nil {
		t.Fatalf("UpdateHotspot protect failed: %v", err)
	}
	if !slices.Contains(graph.Nodes["billing/tax.go"].Tags, "protected-legacy") {
		t.Fatalf("expected protected-legacy tag added, got %v", graph.Nodes["billing/tax.go"].Tags)
	}
	if !strings.Contains(rs.files["protected-legacy.md"], "Blindado pela UI") {
		t.Fatalf("expected note in protected-legacy.md:\n%s", rs.files["protected-legacy.md"])
	}

	// Reclassify to tech debt — protected-legacy tag should be removed
	graph, err = svc.UpdateHotspot("erp-fiscal", domain.HotspotUpdateInput{
		Index:    0,
		Status:   domain.HotspotTechDebt,
		UserNote: "Pode refatorar",
	}, 4000)
	if err != nil {
		t.Fatalf("UpdateHotspot tech debt failed: %v", err)
	}
	if slices.Contains(graph.Nodes["billing/tax.go"].Tags, "protected-legacy") {
		t.Fatalf("expected protected-legacy tag removed, got %v", graph.Nodes["billing/tax.go"].Tags)
	}
}

type fakeHarnessSyncer struct {
	called   bool
	lastOpts domain.HarnessSyncOptions
}

func (f *fakeHarnessSyncer) Sync(opts domain.HarnessSyncOptions) (*domain.HarnessStatus, error) {
	f.called = true
	f.lastOpts = opts
	return &domain.HarnessStatus{
		ProjectName: "erp-fiscal",
		HasLessons:  true,
		Bridges: []domain.BridgeStatus{
			{Target: domain.HarnessAgents, FilePath: "AGENTS.md", Exists: true, Managed: true},
		},
		Budget: domain.ContextBudget{AlwaysOnTokens: 100, MaxAlwaysOnTokens: 20000, WithinBudget: true},
	}, nil
}

func TestRunInteractiveOneStepHarnessSyncAndLang(t *testing.T) {
	gs := &fakeGraphStore{}
	cs := &fakeConfigStore{}
	rs := &fakeRulesStore{}
	syncer := &fakeHarnessSyncer{}
	svc := NewService(&fakeMapper{result: sampleMapResult()}, gs, cs, rs, &fakeAIFactory{})
	svc.SetHarnessSyncer(syncer)

	res, err := svc.RunInteractive(context.Background(), domain.InitOptions{
		RootDir:        "erp-fiscal",
		NoAI:           true,
		NonInteractive: true,
		Targets:        []domain.HarnessTarget{domain.HarnessAgents},
		Lang:           "pt",
	}, nil)
	if err != nil {
		t.Fatalf("RunInteractive failed: %v", err)
	}
	if !syncer.called || syncer.lastOpts.Lang != "pt" || !syncer.lastOpts.EnsureLessons {
		t.Fatalf("expected harness sync called with lang=pt, got called=%v opts=%+v", syncer.called, syncer.lastOpts)
	}
	if res.HarnessStatus == nil || res.Config.Lang != "pt" {
		t.Fatalf("expected HarnessStatus populated and Config.Lang=pt, got status=%+v lang=%q", res.HarnessStatus, res.Config.Lang)
	}
	if !strings.Contains(rs.files["protected-legacy.md"], "Regras de Negócio Protegidas") {
		t.Errorf("expected Portuguese protected-legacy.md, got:\n%s", rs.files["protected-legacy.md"])
	}

	// Verify --no-sync skips HarnessSyncer.
	syncer2 := &fakeHarnessSyncer{}
	svc.SetHarnessSyncer(syncer2)
	res2, err := svc.RunInteractive(context.Background(), domain.InitOptions{
		RootDir:        "erp-fiscal",
		NoAI:           true,
		NonInteractive: true,
		NoSync:         true,
	}, nil)
	if err != nil {
		t.Fatalf("RunInteractive --no-sync failed: %v", err)
	}
	if syncer2.called || res2.HarnessStatus != nil {
		t.Fatalf("expected --no-sync to skip harness sync, got called=%v status=%+v", syncer2.called, res2.HarnessStatus)
	}
}
