package fs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

func TestLocalStoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore()

	if _, err := store.LoadGraph(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist when graph.json missing, got %v", err)
	}

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	graph := &domain.RepoGraph{
		SchemaVersion: "1.0",
		RootName:      "demo",
		GeneratedAt:   now,
		DetectedStack: []string{"Go"},
		TotalFiles:    1,
		Nodes: map[string]*domain.FileNode{
			"main.go": {
				Path:     "main.go",
				Language: "Go",
				Kind:     domain.NodeKindCode,
				Lines:    15,
				Rank:     0.85,
				Tags:     []string{"entrypoint"},
			},
		},
		Hotspots: []domain.Hotspot{
			{
				FilePath: "main.go",
				Line:     10,
				Reason:   "LEGACY marker",
				Code:     "LEGACY_MARKER",
				Severity: domain.SeverityHigh,
				Status:   domain.HotspotProtectedBusinessRule,
				UserNote: "Do not modify fee calc",
			},
		},
	}

	if err := store.SaveGraph(root, graph); err != nil {
		t.Fatalf("SaveGraph failed: %v", err)
	}

	loaded, err := store.LoadGraph(root)
	if err != nil {
		t.Fatalf("LoadGraph failed: %v", err)
	}

	if loaded.RootName != "demo" || loaded.TotalFiles != 1 {
		t.Fatalf("unexpected loaded metadata: %+v", loaded)
	}
	if loaded.Nodes["main.go"] == nil || loaded.Nodes["main.go"].Rank != 0.85 {
		t.Fatalf("unexpected loaded node: %+v", loaded.Nodes["main.go"])
	}
	if len(loaded.Hotspots) != 1 || loaded.Hotspots[0].Status != domain.HotspotProtectedBusinessRule {
		t.Fatalf("unexpected loaded hotspots: %+v", loaded.Hotspots)
	}

	const mapContent = "# MAP\n\n- main.go\n"
	if err := store.SaveMarkdownMap(root, mapContent); err != nil {
		t.Fatalf("SaveMarkdownMap failed: %v", err)
	}

	gotMap, err := os.ReadFile(filepath.Join(root, ".agents", "MAP.md"))
	if err != nil {
		t.Fatalf("read MAP.md failed: %v", err)
	}
	if string(gotMap) != mapContent {
		t.Fatalf("MAP.md mismatch: got %q, want %q", string(gotMap), mapContent)
	}
}
