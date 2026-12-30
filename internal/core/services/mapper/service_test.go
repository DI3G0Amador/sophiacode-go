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

func TestHotspotCalibrationTSXCSSAndLeafUtility(t *testing.T) {
	nodes := map[string]*domain.FileNode{
		"src/index.css": {
			Path:     "src/index.css",
			Language: "CSS",
			Kind:     domain.NodeKindCode,
			Lines:    478,
		},
		"src/components/SmallCard.tsx": {
			Path:     "src/components/SmallCard.tsx",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
			Lines:    145,
			Symbols:  []domain.Symbol{{Name: "SmallCard", Line: 1, EndLine: 141}},
		},
		"src/components/MediumForm.tsx": {
			Path:     "src/components/MediumForm.tsx",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
			Lines:    260,
			Symbols:  []domain.Symbol{{Name: "MediumForm", Line: 1, EndLine: 251}},
		},
		"src/components/HugeSection.tsx": {
			Path:     "src/components/HugeSection.tsx",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
			Lines:    410,
			Symbols:  []domain.Symbol{{Name: "HugeSection", Line: 1, EndLine: 401}},
		},
		"internal/billing/tax.go": {
			Path:     "internal/billing/tax.go",
			Language: "Go",
			Kind:     domain.NodeKindCode,
			Lines:    120,
			Symbols:  []domain.Symbol{{Name: "CalcTax", Line: 1, EndLine: 101}},
		},
		"src/utils/audio.ts": {
			Path:     "src/utils/audio.ts",
			Language: "TypeScript",
			Kind:     domain.NodeKindCode,
			Lines:    99,
		},
		"src/context/AppContext.tsx": {
			Path:         "src/context/AppContext.tsx",
			Language:     "TypeScript",
			Kind:         domain.NodeKindCode,
			Lines:        80,
			InternalDeps: []string{"src/utils/audio.ts"},
		},
	}

	var edges []domain.Edge
	for i := 0; i < 16; i++ {
		caller := fmt.Sprintf("src/components/Item%02d.tsx", i)
		nodes[caller] = &domain.FileNode{
			Path:         caller,
			Language:     "TypeScript",
			Kind:         domain.NodeKindCode,
			Lines:        40,
			InternalDeps: []string{"src/utils/audio.ts", "src/context/AppContext.tsx"},
		}
		edges = append(edges,
			domain.Edge{From: caller, To: "src/utils/audio.ts", Kind: "import"},
			domain.Edge{From: caller, To: "src/context/AppContext.tsx", Kind: "import"},
		)
	}
	edges = append(edges, domain.Edge{From: "src/context/AppContext.tsx", To: "src/utils/audio.ts", Kind: "import"})

	hotspots := DetectHotspots(nodes, edges, map[string]ports.ParsedFile{})
	find := func(file, code string) (domain.Hotspot, bool) {
		for _, h := range hotspots {
			if h.FilePath == file && h.Code == code {
				return h, true
			}
		}
		return domain.Hotspot{}, false
	}

	if h, ok := find("src/index.css", "LARGE_FILE"); ok {
		t.Errorf("expected CSS file to skip LARGE_FILE, got %+v", h)
	}
	if h, ok := find("src/components/SmallCard.tsx", "LONG_FUNCTION"); ok {
		t.Errorf("expected 140L TSX component to skip LONG_FUNCTION, got %+v", h)
	}
	if h, ok := find("src/components/MediumForm.tsx", "LONG_FUNCTION"); !ok || h.Severity != domain.SeverityMedium {
		t.Errorf("expected 250L TSX component to emit MEDIUM LONG_FUNCTION, got ok=%v h=%+v", ok, h)
	}
	if h, ok := find("src/components/HugeSection.tsx", "LONG_FUNCTION"); !ok || h.Severity != domain.SeverityHigh {
		t.Errorf("expected 400L TSX component to emit HIGH LONG_FUNCTION, got ok=%v h=%+v", ok, h)
	}
	if h, ok := find("internal/billing/tax.go", "LONG_FUNCTION"); !ok || h.Severity != domain.SeverityMedium {
		t.Errorf("expected 100L Go func to keep MEDIUM LONG_FUNCTION, got ok=%v h=%+v", ok, h)
	}
	if h, ok := find("src/utils/audio.ts", "HIGH_COUPLING"); ok {
		t.Errorf("expected leaf utility src/utils/audio.ts to skip HIGH_COUPLING, got %+v", h)
	}
	if h, ok := find("src/context/AppContext.tsx", "HIGH_COUPLING"); !ok {
		t.Errorf("expected core hub AppContext.tsx to still emit HIGH_COUPLING")
	} else if h.Severity != domain.SeverityHigh {
		t.Errorf("expected AppContext.tsx HIGH_COUPLING severity high, got %s", h.Severity)
	}

	ComputePageRank(nodes, edges, domain.MapOptions{})
	if nodes["src/utils/audio.ts"].Rank >= nodes["src/context/AppContext.tsx"].Rank {
		t.Errorf("expected leaf utility audio.ts (%v) damped below core hub AppContext.tsx (%v)",
			nodes["src/utils/audio.ts"].Rank, nodes["src/context/AppContext.tsx"].Rank)
	}
}

type stubBlueprintRegistry struct {
	bps []domain.LanguageBlueprint
}

func (s *stubBlueprintRegistry) List(_ string) ([]domain.LanguageBlueprint, error) {
	return s.bps, nil
}
func (s *stubBlueprintRegistry) MatchForFiles(_ string, _ []string) ([]domain.LanguageBlueprint, error) {
	return s.bps, nil
}
func (s *stubBlueprintRegistry) ValidateFile(_ string) (*domain.LanguageBlueprint, error) {
	return nil, nil
}

func TestMapperWithBlueprints(t *testing.T) {
	rustBP := domain.LanguageBlueprint{
		ID:               "rust",
		Name:             "Rust",
		Language:         "Rust",
		Extensions:       []string{".rs"},
		DetectFiles:      []string{"Cargo.toml"},
		Entrypoints:      []string{"src/main.rs"},
		TestPatterns:     []string{"tests/*", "*_test.rs"},
		ContractSurfaces: []string{"proto/*"},
	}

	scanner := &fakeScanner{
		files: map[string]string{
			"Cargo.toml":            "[package]\nname = \"demo\"\n",
			"src/main.rs":           "fn main() {}\n",
			"src/service.rs":        "pub fn run() {}\n",
			"tests/service_test.rs": "fn test_run() {}\n",
			"proto/api.proto":       "syntax = \"proto3\";\n",
		},
	}
	parser := &stubParser{
		parsed: map[string]ports.ParsedFile{
			"src/service.rs": {
				Language: "Rust",
				Lines:    10,
				Markers: []ports.LegacyMarker{
					{Line: 5, Kind: "UNWRAP_IN_PROD", Severity: domain.SeverityMedium, Message: "unwrap in prod", IgnoreInTests: true},
				},
			},
			"tests/service_test.rs": {
				Language: "Rust",
				Lines:    10,
				Markers: []ports.LegacyMarker{
					{Line: 3, Kind: "UNWRAP_IN_PROD", Severity: domain.SeverityMedium, Message: "unwrap in prod", IgnoreInTests: true},
				},
			},
		},
	}

	svc := NewMapService(scanner, []ports.LanguageParser{parser}, &fakeStore{})
	svc.SetBlueprintRegistry(&stubBlueprintRegistry{bps: []domain.LanguageBlueprint{rustBP}})

	res, err := svc.MapRepo(domain.MapOptions{RootDir: "demo"})
	if err != nil {
		t.Fatalf("MapRepo failed: %v", err)
	}
	if !slices.Contains(res.Graph.DetectedStack, "Rust") {
		t.Errorf("expected Rust in DetectedStack, got %v", res.Graph.DetectedStack)
	}
	if !slices.Contains(res.Graph.Nodes["src/main.rs"].Tags, "entrypoint") {
		t.Errorf("expected src/main.rs tagged entrypoint, got %v", res.Graph.Nodes["src/main.rs"].Tags)
	}
	if res.Graph.Nodes["tests/service_test.rs"].Kind != domain.NodeKindTest {
		t.Errorf("expected tests/service_test.rs classified as test, got %s", res.Graph.Nodes["tests/service_test.rs"].Kind)
	}
	if !slices.Contains(res.Graph.Nodes["proto/api.proto"].Tags, "tier2-contract") {
		t.Errorf("expected proto/api.proto tagged tier2-contract, got %v", res.Graph.Nodes["proto/api.proto"].Tags)
	}

	var prodUnwrap, testUnwrap bool
	for _, h := range res.Graph.Hotspots {
		if h.Code == "UNWRAP_IN_PROD" && h.FilePath == "src/service.rs" {
			prodUnwrap = true
		}
		if h.Code == "UNWRAP_IN_PROD" && h.FilePath == "tests/service_test.rs" {
			testUnwrap = true
		}
	}
	if !prodUnwrap || testUnwrap {
		t.Errorf("expected UNWRAP_IN_PROD on prod=%v (want true), test=%v (want false)", prodUnwrap, testUnwrap)
	}
}
