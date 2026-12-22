package mapper

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

type fakeScanner struct {
	files map[string]string
}

func (f *fakeScanner) Scan(_ string) ([]string, error) {
	out := make([]string, 0, len(f.files))
	for k := range f.files {
		out = append(out, k)
	}
	slices.Sort(out)
	return out, nil
}

func (f *fakeScanner) ReadFile(_ string, relPath string) ([]byte, error) {
	content, ok := f.files[relPath]
	if !ok {
		return nil, os.ErrNotExist
	}
	return []byte(content), nil
}

type fakeStore struct {
	savedGraph *domain.RepoGraph
	prevGraph  *domain.RepoGraph
	savedMD    string
}

func (f *fakeStore) SaveGraph(_ string, graph *domain.RepoGraph) error {
	f.savedGraph = graph
	return nil
}

func (f *fakeStore) LoadGraph(_ string) (*domain.RepoGraph, error) {
	if f.prevGraph == nil {
		return nil, fmt.Errorf("missing: %w", os.ErrNotExist)
	}
	return f.prevGraph, nil
}

func (f *fakeStore) SaveMarkdownMap(_ string, markdown string) error {
	f.savedMD = markdown
	return nil
}

type stubParser struct {
	parsed map[string]ports.ParsedFile
}

func (s *stubParser) Supports(_ string) bool { return true }
func (s *stubParser) Language() string       { return "Stub" }
func (s *stubParser) Parse(relPath string, content []byte) (ports.ParsedFile, error) {
	if pf, ok := s.parsed[relPath]; ok {
		return pf, nil
	}
	return ports.ParsedFile{
		Language: "Text",
		Lines:    strings.Count(string(content), "\n") + 1,
	}, nil
}

func TestResolveInternalDepsGoAndTS(t *testing.T) {
	nodes := map[string]*domain.FileNode{
		"main.go": {
			Path:     "main.go",
			Language: "Go",
			Kind:     domain.NodeKindCode,
			Imports:  []string{"example.com/app/internal/billing"},
		},
		"internal/billing/calc.go": {
			Path:     "internal/billing/calc.go",
			Language: "Go",
			Kind:     domain.NodeKindCode,
		},
		"internal/billing/calc_test.go": {
			Path:     "internal/billing/calc_test.go",
			Language: "Go",
			Kind:     domain.NodeKindTest,
		},
		"src/index.ts": {
			Path:     "src/index.ts",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
			Imports:  []string{"./core/engine.js", "./utils"},
		},
		"src/core/engine.ts": {
			Path:     "src/core/engine.ts",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
		},
		"src/utils/index.ts": {
			Path:     "src/utils/index.ts",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
		},
	}

	edges := ResolveInternalDeps(nodes, "example.com/app")

	wantEdges := []domain.Edge{
		{From: "main.go", To: "internal/billing/calc.go", Kind: "import"},
		{From: "src/index.ts", To: "src/core/engine.ts", Kind: "import"},
		{From: "src/index.ts", To: "src/utils/index.ts", Kind: "import"},
	}
	if !slices.Equal(edges, wantEdges) {
		t.Fatalf("edges mismatch:\ngot:  %+v\nwant: %+v", edges, wantEdges)
	}
	if len(nodes["main.go"].InternalDeps) != 1 || nodes["main.go"].InternalDeps[0] != "internal/billing/calc.go" {
		t.Fatalf("unexpected Go internal deps: %v", nodes["main.go"].InternalDeps)
	}
}

func TestPageRankFocusBoostAndTestPenalty(t *testing.T) {
	nodes := map[string]*domain.FileNode{
		"src/core.ts": {
			Path:     "src/core.ts",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
		},
		"src/a.ts": {
			Path:     "src/a.ts",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
		},
		"src/auth.ts": {
			Path:     "src/auth.ts",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
			Symbols:  []domain.Symbol{{Name: "validateSession", Line: 10, Exported: true}},
		},
		"tests/auth.test.ts": {
			Path:     "tests/auth.test.ts",
			Language: "TypeScript",
			Kind:     domain.NodeKindTest,
		},
	}
	edges := []domain.Edge{
		{From: "src/a.ts", To: "src/core.ts", Kind: "import"},
		{From: "src/auth.ts", To: "src/core.ts", Kind: "import"},
	}

	// Without focus: core.ts receives inbound links, tests/auth.test.ts is penalized.
	ComputePageRank(nodes, edges, domain.MapOptions{IncludeTests: false})
	if nodes["src/core.ts"].Rank <= nodes["src/a.ts"].Rank {
		t.Errorf("expected core.ts (%v) > a.ts (%v)", nodes["src/core.ts"].Rank, nodes["src/a.ts"].Rank)
	}
	if nodes["tests/auth.test.ts"].Rank >= nodes["src/a.ts"].Rank {
		t.Errorf("expected test file (%v) penalized below a.ts (%v)", nodes["tests/auth.test.ts"].Rank, nodes["src/a.ts"].Rank)
	}

	// With focus on "validateSession": auth.ts gets 10x boost.
	ComputePageRank(nodes, edges, domain.MapOptions{FocusTerms: []string{"validateSession"}})
	if nodes["src/auth.ts"].Rank <= nodes["src/core.ts"].Rank {
		t.Errorf("expected focused auth.ts (%v) > core.ts (%v)", nodes["src/auth.ts"].Rank, nodes["src/core.ts"].Rank)
	}
}

func TestMapServiceAnnotationsPreservedAndBudgetRespected(t *testing.T) {
	scanner := &fakeScanner{
		files: map[string]string{
			"go.mod":           "module example.com/demo\n\ngo 1.24.0\n",
			"main.go":          "package main\nfunc main() {}\n",
			"billing/tax.go":   "package billing\n// LEGACY: keep exact rounding\nfunc CalcTax() {}\n",
			"billing/extra.go": "package billing\nfunc Helper() {}\n",
		},
	}
	parser := &stubParser{
		parsed: map[string]ports.ParsedFile{
			"main.go": {
				Language: "Go",
				Lines:    2,
				Imports:  []string{"example.com/demo/billing"},
				Symbols:  []domain.Symbol{{Name: "main", Kind: domain.SymbolKindFunc, Line: 2, Exported: false}},
			},
			"billing/tax.go": {
				Language:   "Go",
				Lines:      450,
				MaxNesting: 6,
				Symbols:    []domain.Symbol{{Name: "CalcTax", Kind: domain.SymbolKindFunc, Line: 3, EndLine: 95, Exported: true}},
				Markers:    []ports.LegacyMarker{{Line: 2, Kind: "LEGACY", Text: "// LEGACY: keep exact rounding"}},
			},
			"billing/extra.go": {
				Language: "Go",
				Lines:    10,
				Symbols:  []domain.Symbol{{Name: "Helper", Kind: domain.SymbolKindFunc, Line: 2, Exported: true}},
			},
		},
	}

	store := &fakeStore{
		prevGraph: &domain.RepoGraph{
			Nodes: map[string]*domain.FileNode{
				"billing/tax.go": {Tags: []string{"fiscal-core"}},
			},
			Hotspots: []domain.Hotspot{
				{
					FilePath: "billing/tax.go",
					Line:     2,
					Code:     "LEGACY_MARKER",
					Status:   domain.HotspotProtectedBusinessRule,
					UserNote: "Regra fiscal homologada pela contabilidade",
				},
			},
		},
	}

	svc := NewMapService(scanner, []ports.LanguageParser{parser}, store)
	svc.now = func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) }

	res, err := svc.MapRepo(domain.MapOptions{
		RootDir:      "demo",
		TokenBudget:  250,
		WriteOutputs: true,
	})
	if err != nil {
		t.Fatalf("MapRepo failed: %v", err)
	}

	if store.savedGraph == nil || store.savedMD == "" {
		t.Fatal("expected WriteOutputs=true to save graph and MAP.md")
	}

	taxNode := res.Graph.Nodes["billing/tax.go"]
	if !slices.Contains(taxNode.Tags, "fiscal-core") {
		t.Errorf("expected previous tag 'fiscal-core' to be preserved, got %v", taxNode.Tags)
	}

	var foundProtected bool
	for _, h := range res.Graph.Hotspots {
		if h.Code == "LEGACY_MARKER" && h.Status == domain.HotspotProtectedBusinessRule {
			foundProtected = true
			if !strings.Contains(res.MarkdownMap, "Regra fiscal homologada pela contabilidade") {
				t.Errorf("expected protected rule note in MAP.md, got:\n%s", res.MarkdownMap)
			}
		}
	}
	if !foundProtected {
		t.Fatalf("expected LEGACY_MARKER hotspot status to be preserved, got %+v", res.Graph.Hotspots)
	}

	if res.EstimatedTokens > 250 && res.IncludedFiles > 1 {
		t.Errorf("expected token budget 250 to bound output, got %d tokens with %d files", res.EstimatedTokens, res.IncludedFiles)
	}
}

func TestEntrypointsDunderGeneratedAndStackDeterminism(t *testing.T) {
	pkgJSON := `{"dependencies":{"react":"19","@tanstack/react-router":"1","@tanstack/react-query":"5"},"devDependencies":{"tailwindcss":"4","oxlint":"1"}}`
	stack1 := DetectStack([]string{"package.json", "src/main.tsx"}, func(_ string) ([]byte, error) {
		return []byte(pkgJSON), nil
	})
	stack2 := DetectStack([]string{"package.json", "src/main.tsx"}, func(_ string) ([]byte, error) {
		return []byte(pkgJSON), nil
	})
	if !slices.Equal(stack1, stack2) {
		t.Fatalf("DetectStack is non-deterministic: %v vs %v", stack1, stack2)
	}
	for _, want := range []string{"TanStack Query", "TanStack Router", "React", "Tailwind CSS", "Oxlint"} {
		if !slices.Contains(stack1, want) {
			t.Errorf("expected stack to include %q, got %v", want, stack1)
		}
	}

	nodes := map[string]*domain.FileNode{
		"src/main.tsx":          {Path: "src/main.tsx", Language: "TypeScript", Kind: domain.NodeKindCode, Lines: 20},
		"src/routes/__root.tsx": {Path: "src/routes/__root.tsx", Language: "TypeScript", Kind: domain.NodeKindCode, Lines: 50},
		"src/_internal.ts":      {Path: "src/_internal.ts", Language: "TypeScript", Kind: domain.NodeKindCode, Lines: 50},
		"src/routeTree.gen.ts":  {Path: "src/routeTree.gen.ts", Language: "TypeScript", Kind: domain.NodeKindCode, Lines: 900},
	}

	ComputePageRank(nodes, nil, domain.MapOptions{})
	if !slices.Contains(nodes["src/main.tsx"].Tags, "entrypoint") {
		t.Errorf("expected src/main.tsx to have entrypoint tag, got %v", nodes["src/main.tsx"].Tags)
	}
	if !slices.Contains(nodes["src/routeTree.gen.ts"].Tags, "generated") {
		t.Errorf("expected src/routeTree.gen.ts to have generated tag, got %v", nodes["src/routeTree.gen.ts"].Tags)
	}
	if nodes["src/routes/__root.tsx"].Rank <= nodes["src/_internal.ts"].Rank {
		t.Errorf("expected __root.tsx (%v) not penalized like _internal.ts (%v)",
			nodes["src/routes/__root.tsx"].Rank, nodes["src/_internal.ts"].Rank)
	}

	hotspots := DetectHotspots(nodes, nil, map[string]ports.ParsedFile{})
	for _, h := range hotspots {
		if h.FilePath == "src/routeTree.gen.ts" {
			t.Errorf("expected generated file src/routeTree.gen.ts to have no hotspots, got %+v", h)
		}
	}
}

func TestKotlinAndroidStackAndTier2Hotspots(t *testing.T) {
	files := []string{
		"settings.gradle.kts",
		"app/build.gradle.kts",
		"app/src/main/AndroidManifest.xml",
		"app/src/main/java/AppDatabase.kt",
		"internal/core/ports/store.go",
		"migrations/001_init.sql",
		"openapi.yaml",
	}
	stack := DetectStack(files, nil)
	for _, want := range []string{"Kotlin", "Gradle", "Android"} {
		if !slices.Contains(stack, want) {
			t.Errorf("expected stack to include %q, got %v", want, stack)
		}
	}

	nodes := map[string]*domain.FileNode{
		"internal/core/ports/store.go":     {Path: "internal/core/ports/store.go", Language: "Go", Kind: domain.NodeKindCode, Lines: 30},
		"migrations/001_init.sql":          {Path: "migrations/001_init.sql", Language: "SQL", Kind: domain.NodeKindCode, Lines: 20},
		"openapi.yaml":                     {Path: "openapi.yaml", Language: "YAML", Kind: domain.NodeKindConfig, Lines: 100},
		"app/src/main/java/AppDatabase.kt": {Path: "app/src/main/java/AppDatabase.kt", Language: "Kotlin", Kind: domain.NodeKindCode, Lines: 50},
	}
	parsed := map[string]ports.ParsedFile{
		"app/src/main/java/AppDatabase.kt": {
			Language: "Kotlin",
			Lines:    50,
			Markers:  []ports.LegacyMarker{{Line: 44, Kind: "DESTRUCTIVE_MIGRATION", Text: "fallbackToDestructiveMigration().build()"}},
		},
	}

	hotspots := DetectHotspots(nodes, nil, parsed)

	for _, contractFile := range []string{"internal/core/ports/store.go", "migrations/001_init.sql", "openapi.yaml"} {
		if !slices.Contains(nodes[contractFile].Tags, "tier2-contract") {
			t.Errorf("expected %s to have tier2-contract tag, got %v", contractFile, nodes[contractFile].Tags)
		}
		found := false
		for _, h := range hotspots {
			if h.FilePath == contractFile && h.Code == "CONTRACT_SURFACE" && h.Severity == domain.SeverityMedium {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected CONTRACT_SURFACE hotspot for %s, got %+v", contractFile, hotspots)
		}
	}

	foundDestructive := false
	for _, h := range hotspots {
		if h.FilePath == "app/src/main/java/AppDatabase.kt" && h.Code == "DESTRUCTIVE_MIGRATION" && h.Severity == domain.SeverityHigh {
			foundDestructive = true
			break
		}
	}
	if !foundDestructive {
		t.Fatalf("expected high-severity DESTRUCTIVE_MIGRATION hotspot, got %+v", hotspots)
	}
}

func TestResolveInternalDepsPython(t *testing.T) {
	if ClassifyNodeKind("tests/test_billing.py") != domain.NodeKindTest || ClassifyNodeKind("billing_test.py") != domain.NodeKindTest {
		t.Errorf("expected Python test files classified as NodeKindTest")
	}
	if !isEntrypoint("main.py") || !isEntrypoint("src/app.py") {
		t.Errorf("expected main.py and src/app.py recognized as entrypoints")
	}

	nodes := map[string]*domain.FileNode{
		"main.py": {
			Path:     "main.py",
			Language: "Python",
			Kind:     domain.NodeKindCode,
			Imports:  []string{"app.billing.service", "core.config"},
		},
		"app/billing/service.py": {
			Path:     "app/billing/service.py",
			Language: "Python",
			Kind:     domain.NodeKindCode,
			Imports:  []string{".helpers", "..shared"},
		},
		"app/billing/helpers.py": {
			Path:     "app/billing/helpers.py",
			Language: "Python",
			Kind:     domain.NodeKindCode,
		},
		"app/shared/__init__.py": {
			Path:     "app/shared/__init__.py",
			Language: "Python",
			Kind:     domain.NodeKindCode,
		},
		"src/core/config.py": {
			Path:     "src/core/config.py",
			Language: "Python",
			Kind:     domain.NodeKindCode,
		},
	}

	edges := ResolveInternalDeps(nodes, "")
	wantEdges := []domain.Edge{
		{From: "app/billing/service.py", To: "app/billing/helpers.py", Kind: "import"},
		{From: "app/billing/service.py", To: "app/shared/__init__.py", Kind: "import"},
		{From: "main.py", To: "app/billing/service.py", Kind: "import"},
		{From: "main.py", To: "src/core/config.py", Kind: "import"},
	}
	if !slices.Equal(edges, wantEdges) {
		t.Fatalf("Python edges mismatch:\ngot:  %+v\nwant: %+v", edges, wantEdges)
	}
}
