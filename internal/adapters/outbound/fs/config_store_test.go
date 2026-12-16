package fs

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

func TestLocalStoreConfigRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore()

	if _, err := store.LoadConfig(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist when config.json missing, got %v", err)
	}

	cfg := &domain.ProjectConfig{
		SchemaVersion: "1.0",
		ProjectName:   "demo",
		Purpose:       "Motor fiscal",
		OutOfScope:    "UI web externa",
		AI: domain.AIConfig{
			Provider: "gemini",
			Model:    "gemini-2.5-flash",
		},
		AlignmentQA: []domain.QAEntry{
			{
				Question: "Qual o objetivo?",
				Answer:   "Calcular impostos",
				AskedAt:  time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
			},
		},
		UpdatedAt: time.Date(2026, 12, 15, 10, 5, 0, 0, time.UTC),
	}

	if err := store.SaveConfig(root, cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	loaded, err := store.LoadConfig(root)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if loaded.ProjectName != "demo" || loaded.Purpose != "Motor fiscal" || loaded.AI.Provider != "gemini" {
		t.Fatalf("unexpected loaded config: %+v", loaded)
	}
	if len(loaded.AlignmentQA) != 1 || loaded.AlignmentQA[0].Answer != "Calcular impostos" {
		t.Fatalf("unexpected alignment QA: %+v", loaded.AlignmentQA)
	}
}

func TestLocalStoreRulesLifecycleAndSafety(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore()

	emptyList, err := store.ListRules(root)
	if err != nil {
		t.Fatalf("ListRules on missing dir failed: %v", err)
	}
	if len(emptyList) != 0 {
		t.Fatalf("expected empty rules list, got %v", emptyList)
	}

	if err := store.SaveRule(root, "protected-legacy.md", "# Protected\n"); err != nil {
		t.Fatalf("SaveRule protected-legacy.md failed: %v", err)
	}
	if err := store.SaveRule(root, "business-rules.md", "# Business\n"); err != nil {
		t.Fatalf("SaveRule business-rules.md failed: %v", err)
	}

	list, err := store.ListRules(root)
	if err != nil {
		t.Fatalf("ListRules failed: %v", err)
	}
	if !slices.Equal(list, []string{"business-rules.md", "protected-legacy.md"}) {
		t.Fatalf("ListRules mismatch: got %v", list)
	}

	content, err := store.LoadRule(root, "business-rules.md")
	if err != nil {
		t.Fatalf("LoadRule failed: %v", err)
	}
	if !strings.Contains(content, "# Business") {
		t.Fatalf("unexpected rule content: %q", content)
	}

	for _, bad := range []string{"", ".", "..", "../secret.md", "sub/rule.md", `sub\rule.md`} {
		if err := store.SaveRule(root, bad, "x"); err == nil {
			t.Errorf("SaveRule(%q) expected error, got nil", bad)
		}
		if _, err := store.LoadRule(root, bad); err == nil {
			t.Errorf("LoadRule(%q) expected error, got nil", bad)
		}
	}

	deleted, err := store.DeleteRule(root, "business-rules.md")
	if err != nil || !deleted {
		t.Fatalf("DeleteRule failed: deleted=%v err=%v", deleted, err)
	}
	deletedAgain, err := store.DeleteRule(root, "business-rules.md")
	if err != nil || deletedAgain {
		t.Fatalf("expected deleted=false on second call, got (%v, %v)", deletedAgain, err)
	}
}
