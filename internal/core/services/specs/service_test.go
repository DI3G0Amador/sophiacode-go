package specs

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

type memSpecStore struct {
	boards map[string]domain.SpecBoard
	md     map[string]string
}

func (m *memSpecStore) ListSpecs(_ string) ([]domain.SpecBoard, error) {
	var out []domain.SpecBoard
	for _, b := range m.boards {
		out = append(out, b)
	}
	return out, nil
}
func (m *memSpecStore) LoadSpec(_ string, slug string) (*domain.SpecBoard, error) {
	b, ok := m.boards[slug]
	if !ok {
		return nil, fmt.Errorf("missing: %w", os.ErrNotExist)
	}
	return &b, nil
}
func (m *memSpecStore) SaveSpec(_ string, board *domain.SpecBoard, tasksMarkdown string) error {
	if m.boards == nil {
		m.boards = make(map[string]domain.SpecBoard)
		m.md = make(map[string]string)
	}
	m.boards[board.Slug] = *board
	m.md[board.Slug] = tasksMarkdown
	return nil
}
func (m *memSpecStore) ArchiveSpec(_ string, slug string) error {
	b, ok := m.boards[slug]
	if !ok {
		return os.ErrNotExist
	}
	b.Status = domain.SpecStatusArchived
	m.boards[slug] = b
	return nil
}

func TestSpecsServiceLifecycle(t *testing.T) {
	store := &memSpecStore{}
	svc := NewService(store)
	svc.now = func() time.Time { return time.Date(2026, 12, 15, 18, 30, 0, 0, time.UTC) }

	created, err := svc.Create("repo", domain.SpecBoard{
		Title: "Checkout Pix",
		Tasks: []domain.SpecTask{
			{
				ID:          "T-1",
				Title:       "Criar webhook Pix",
				Column:      domain.ColumnTodo,
				TargetFiles: []string{"internal/billing/pix.go"},
				Subtasks:    []domain.Subtask{{ID: "ST-1", Title: "Validar assinatura", Done: false}},
			},
		},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.Slug != "checkout-pix" || created.Status != domain.SpecStatusActive {
		t.Fatalf("unexpected created spec: %+v", created)
	}

	// Update moving task to done
	created.Tasks[0].Column = domain.ColumnDone
	created.Tasks[0].Subtasks[0].Done = true
	updated, err := svc.Update("repo", "checkout-pix", *created)
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if !strings.Contains(store.md["checkout-pix"], "- [x] `ST-1` Validar assinatura") {
		t.Fatalf("expected checked subtask in tasks.md:\n%s", store.md["checkout-pix"])
	}
	if updated.Tasks[0].Column != domain.ColumnDone {
		t.Fatalf("expected done column, got %s", updated.Tasks[0].Column)
	}

	// Invalid column rejected
	bad := *created
	bad.Tasks = []domain.SpecTask{{ID: "T-2", Title: "X", Column: "bogus"}}
	if _, err := svc.Update("repo", "checkout-pix", bad); err == nil {
		t.Fatal("expected error for invalid column")
	}

	summaries, err := svc.List("repo", "active")
	if err != nil || len(summaries) != 1 || summaries[0].DoneCount != 1 {
		t.Fatalf("unexpected summaries: %+v (err=%v)", summaries, err)
	}

	if err := svc.Archive("repo", "checkout-pix"); err != nil {
		t.Fatalf("Archive failed: %v", err)
	}
	arch, err := svc.List("repo", "archived")
	if err != nil || len(arch) != 1 {
		t.Fatalf("expected 1 archived spec, got %+v", arch)
	}
}

type stubGraphStore struct {
	graph *domain.RepoGraph
}

func (s *stubGraphStore) SaveGraph(_ string, g *domain.RepoGraph) error { s.graph = g; return nil }
func (s *stubGraphStore) LoadGraph(_ string) (*domain.RepoGraph, error) {
	if s.graph == nil {
		return nil, os.ErrNotExist
	}
	return s.graph, nil
}
func (s *stubGraphStore) SaveMarkdownMap(_ string, _ string) error { return nil }

type stubMapper struct {
	called bool
	graph  *domain.RepoGraph
}

func (m *stubMapper) MapRepo(_ domain.MapOptions) (*domain.MapResult, error) {
	m.called = true
	return &domain.MapResult{Graph: m.graph}, nil
}

type stubConfigStore struct {
	cfg *domain.ProjectConfig
}

func (c *stubConfigStore) SaveConfig(_ string, cfg *domain.ProjectConfig) error {
	c.cfg = cfg
	return nil
}
func (c *stubConfigStore) LoadConfig(_ string) (*domain.ProjectConfig, error) {
	if c.cfg == nil {
		return nil, os.ErrNotExist
	}
	return c.cfg, nil
}

type stubRulesStore struct {
	rules map[string]string
}

func (r *stubRulesStore) SaveRule(_ string, name, content string) error {
	if r.rules == nil {
		r.rules = map[string]string{}
	}
	r.rules[name] = content
	return nil
}
func (r *stubRulesStore) LoadRule(_ string, name string) (string, error) {
	v, ok := r.rules[name]
	if !ok {
		return "", os.ErrNotExist
	}
	return v, nil
}
func (r *stubRulesStore) ListRules(_ string) ([]string, error) { return nil, nil }
func (r *stubRulesStore) DeleteRule(_ string, _ string) (bool, error) {
	return false, nil
}

type stubAIFactory struct {
	provider ports.AIProvider
	err      error
}

func (f *stubAIFactory) ResolveProvider(_ string, _ string, noAI bool) (ports.AIProvider, domain.AIConfig, error) {
	if noAI {
		return nil, domain.AIConfig{Provider: "none"}, nil
	}
	if f.err != nil {
		return nil, domain.AIConfig{}, f.err
	}
	return f.provider, domain.AIConfig{Provider: "gemini", Model: "test"}, nil
}

type stubAIProvider struct {
	text string
	err  error
}

func (p *stubAIProvider) Name() string { return "gemini" }
func (p *stubAIProvider) Complete(_ context.Context, _ ports.AIRequest) (ports.AIResponse, error) {
	if p.err != nil {
		return ports.AIResponse{}, p.err
	}
	return ports.AIResponse{Text: p.text, Provider: "gemini", Model: "test"}, nil
}

func sampleGeneratorGraph() *domain.RepoGraph {
	return &domain.RepoGraph{
		SchemaVersion: "1.0",
		RootName:      "erp-web",
		DetectedStack: []string{"Go", "React", "Tailwind CSS"},
		TotalFiles:    4,
		Nodes: map[string]*domain.FileNode{
			"internal/core/ports/billing.go": {
				Path:     "internal/core/ports/billing.go",
				Language: "Go",
				Kind:     domain.NodeKindCode,
				Rank:     0.4,
				Tags:     []string{"tier2-contract"},
				Symbols:  []domain.Symbol{{Name: "BillingStore", Line: 10}},
			},
			"internal/billing/tax.go": {
				Path:     "internal/billing/tax.go",
				Language: "Go",
				Kind:     domain.NodeKindCode,
				Rank:     0.3,
				Tags:     []string{"protected-legacy"},
				Symbols:  []domain.Symbol{{Name: "CalcTax", Line: 42}},
			},
			"src/components/BillingForm.tsx": {
				Path:     "src/components/BillingForm.tsx",
				Language: "TypeScript",
				Kind:     domain.NodeKindCode,
				Rank:     0.2,
				Symbols:  []domain.Symbol{{Name: "BillingForm", Line: 5}},
			},
			"internal/billing/tax_test.go": {
				Path:     "internal/billing/tax_test.go",
				Language: "Go",
				Kind:     domain.NodeKindTest,
				Rank:     0.05,
			},
		},
		Hotspots: []domain.Hotspot{
			{
				FilePath: "internal/billing/tax.go",
				Line:     42,
				Code:     "LEGACY_MARKER",
				Status:   domain.HotspotProtectedBusinessRule,
				UserNote: "SEFAZ rounding rule",
			},
		},
	}
}

func TestGenerateHeuristicPreservationAndDryRun(t *testing.T) {
	store := &memSpecStore{}
	gs := &stubGraphStore{graph: sampleGeneratorGraph()}
	svc := NewService(store)
	svc.SetGeneratorDeps(gs, nil, &stubConfigStore{}, &stubRulesStore{}, &stubAIFactory{})

	res, err := svc.Generate(context.Background(), domain.TaskGenerateOptions{
		RootDir: "erp-web",
		Request: "Add Pix billing checkout form",
		NoAI:    true,
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if !res.Saved || res.UsedAI {
		t.Fatalf("expected Saved=true UsedAI=false, got saved=%v usedAI=%v", res.Saved, res.UsedAI)
	}
	if !res.FrontendUIReuseTip {
		t.Errorf("expected FrontendUIReuseTip=true for React stack")
	}
	if !slices.Contains(res.ProtectedHits, "internal/billing/tax.go") {
		t.Errorf("expected protected hit tax.go, got %v", res.ProtectedHits)
	}
	if !slices.Contains(res.Tier2ContractHits, "internal/core/ports/billing.go") {
		t.Errorf("expected tier2 contract hit billing.go, got %v", res.Tier2ContractHits)
	}
	if len(res.Board.Tasks) != 4 {
		t.Fatalf("expected 4 tasks including Tier 2 safety gate, got %d", len(res.Board.Tasks))
	}
	if res.Board.Tasks[0].RiskTier != domain.RiskTier2 {
		t.Errorf("expected tier2 risk on task 1, got %q", res.Board.Tasks[0].RiskTier)
	}
	if !strings.Contains(store.md[res.Board.Slug], "Risk Tier:") || !strings.Contains(store.md[res.Board.Slug], "Preservation:") {
		t.Errorf("expected Risk Tier and Preservation in tasks.md:\n%s", store.md[res.Board.Slug])
	}

	// Dry-run must not persist to store.
	resDry, err := svc.Generate(context.Background(), domain.TaskGenerateOptions{
		RootDir: "erp-web",
		Request: "Update README copy",
		NoAI:    true,
		DryRun:  true,
		Slug:    "readme-copy",
	})
	if err != nil {
		t.Fatalf("Generate dry-run failed: %v", err)
	}
	if resDry.Saved {
		t.Errorf("expected Saved=false on dry-run")
	}
	if _, exists := store.boards["readme-copy"]; exists {
		t.Errorf("dry-run should not write spec to store")
	}
}

func TestGenerateMapsWhenGraphMissingAndSupportsPT(t *testing.T) {
	store := &memSpecStore{}
	mp := &stubMapper{graph: sampleGeneratorGraph()}
	svc := NewService(store)
	svc.SetGeneratorDeps(
		&stubGraphStore{graph: nil},
		mp,
		&stubConfigStore{cfg: &domain.ProjectConfig{Lang: "pt"}},
		&stubRulesStore{},
		nil,
	)

	res, err := svc.Generate(context.Background(), domain.TaskGenerateOptions{
		RootDir: "erp-web",
		Request: "Implementar cobrança Pix",
		NoAI:    true,
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if !mp.called {
		t.Fatal("expected mapper fallback when graph.json is absent")
	}
	if !strings.Contains(store.md[res.Board.Slug], "# Tarefas —") || !strings.Contains(store.md[res.Board.Slug], "Preservação:") {
		t.Errorf("expected Portuguese tasks.md, got:\n%s", store.md[res.Board.Slug])
	}
}

func TestGenerateAIEnrichmentGuardsAndFallback(t *testing.T) {
	t.Run("AI JSON is enforced with preservation guards", func(t *testing.T) {
		store := &memSpecStore{}
		aiProv := &stubAIProvider{
			text: "```json\n{\"title\":\"Tax Refactor\",\"specContent\":\"# Tax Refactor\\n\",\"tasks\":[{\"id\":\"T-1\",\"title\":\"Adjust rounding\",\"riskTier\":\"tier1\",\"targetFiles\":[\"internal/billing/tax.go\",\"src/components/BillingForm.tsx\"],\"subtasks\":[{\"title\":\"Verify edge case\"}]}]}\n```",
		}
		svc := NewService(store)
		svc.SetGeneratorDeps(&stubGraphStore{graph: sampleGeneratorGraph()}, nil, &stubConfigStore{}, &stubRulesStore{}, &stubAIFactory{provider: aiProv})

		res, err := svc.Generate(context.Background(), domain.TaskGenerateOptions{
			RootDir: "erp-web",
			Request: "Adjust billing tax rounding UI",
		})
		if err != nil {
			t.Fatalf("Generate AI failed: %v", err)
		}
		if !res.UsedAI {
			t.Fatalf("expected UsedAI=true, warning=%q", res.AIWarning)
		}
		task := res.Board.Tasks[0]
		if task.RiskTier != domain.RiskTier2 {
			t.Errorf("expected preservation guard to upgrade riskTier to tier2, got %s", task.RiskTier)
		}
		if len(task.PreservationNotes) < 2 {
			t.Errorf("expected protected legacy and UI reuse notes, got %v", task.PreservationNotes)
		}
		if task.Subtasks[0].ID != "ST-1.1" {
			t.Errorf("expected auto-assigned subtask ID ST-1.1, got %q", task.Subtasks[0].ID)
		}
	})

	t.Run("AI error falls back cleanly to heuristic", func(t *testing.T) {
		store := &memSpecStore{}
		svc := NewService(store)
		svc.SetGeneratorDeps(&stubGraphStore{graph: sampleGeneratorGraph()}, nil, &stubConfigStore{}, &stubRulesStore{}, &stubAIFactory{
			provider: &stubAIProvider{err: errors.New("rate limit")},
		})

		res, err := svc.Generate(context.Background(), domain.TaskGenerateOptions{
			RootDir: "erp-web",
			Request: "Add OAuth login",
		})
		if err != nil {
			t.Fatalf("expected graceful fallback, got error: %v", err)
		}
		if res.UsedAI || res.AIWarning == "" {
			t.Fatalf("expected fallback with warning, got usedAI=%v warning=%q", res.UsedAI, res.AIWarning)
		}
	})
}

func TestMoveTaskAndToggleSubtask(t *testing.T) {
	store := &memSpecStore{}
	svc := NewService(store)
	_, err := svc.Create("repo", domain.SpecBoard{
		Slug:  "auth-oauth",
		Title: "OAuth Login",
		Tasks: []domain.SpecTask{
			{
				ID:       "T-1",
				Title:    "Add callback",
				Column:   domain.ColumnTodo,
				RiskTier: domain.RiskTier2,
				Subtasks: []domain.Subtask{{ID: "ST-1.1", Title: "Validate state param", Done: false}},
			},
		},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	moved, err := svc.MoveTask("repo", "auth-oauth", "t-1", domain.ColumnInProgress)
	if err != nil || moved.Tasks[0].Column != domain.ColumnInProgress {
		t.Fatalf("MoveTask failed: err=%v board=%+v", err, moved)
	}

	checked, err := svc.ToggleSubtask("repo", "auth-oauth", "st-1.1", true)
	if err != nil || !checked.Tasks[0].Subtasks[0].Done {
		t.Fatalf("ToggleSubtask failed: err=%v board=%+v", err, checked)
	}
	if !strings.Contains(store.md["auth-oauth"], "- [x] `ST-1.1`") {
		t.Errorf("expected checked subtask in tasks.md:\n%s", store.md["auth-oauth"])
	}

	if _, err := svc.MoveTask("repo", "auth-oauth", "T-99", domain.ColumnDone); err == nil {
		t.Error("expected error for missing task")
	}
	if _, err := svc.Create("repo", domain.SpecBoard{
		Title: "Bad",
		Tasks: []domain.SpecTask{{Title: "X", RiskTier: "tier9"}},
	}); err == nil {
		t.Error("expected error for invalid risk tier")
	}
}
