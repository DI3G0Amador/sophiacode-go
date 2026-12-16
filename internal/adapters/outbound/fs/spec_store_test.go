package fs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

func TestLocalStoreSpecLifecycle(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore()

	if _, err := store.LoadSpec(root, "missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist for missing spec, got %v", err)
	}

	board := &domain.SpecBoard{
		Slug:        "kanban-auth",
		Title:       "Kanban Auth Flow",
		Status:      domain.SpecStatusActive,
		SpecContent: "# Auth Spec\n\nWHEN user logs in THEN token SHALL be issued.\n",
		Tasks: []domain.SpecTask{
			{
				ID:          "T-1",
				Title:       "Create login handler",
				Column:      domain.ColumnTodo,
				TargetFiles: []string{"internal/auth/handler.go"},
				Subtasks:    []domain.Subtask{{ID: "ST-1", Title: "Add unit test", Done: false}},
			},
		},
		UpdatedAt: time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC),
	}

	if err := store.SaveSpec(root, board, "# Tasks\n- [ ] T-1\n"); err != nil {
		t.Fatalf("SaveSpec failed: %v", err)
	}

	loaded, err := store.LoadSpec(root, "kanban-auth")
	if err != nil {
		t.Fatalf("LoadSpec failed: %v", err)
	}
	if loaded.Title != "Kanban Auth Flow" || len(loaded.Tasks) != 1 || loaded.SpecContent == "" {
		t.Fatalf("unexpected loaded spec: %+v", loaded)
	}

	list, err := store.ListSpecs(root)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListSpecs mismatch: len=%d err=%v", len(list), err)
	}

	if err := store.ArchiveSpec(root, "kanban-auth"); err != nil {
		t.Fatalf("ArchiveSpec failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "specs", "archive", "kanban-auth", "tasks.md")); err != nil {
		t.Fatalf("expected archived tasks.md: %v", err)
	}

	archived, err := store.LoadSpec(root, "kanban-auth")
	if err != nil || archived.Status != domain.SpecStatusArchived {
		t.Fatalf("expected archived spec status, got (%+v, %v)", archived, err)
	}

	if err := store.SaveSpec(root, &domain.SpecBoard{Slug: "../bad"}, ""); err == nil {
		t.Fatal("expected error for traversal slug")
	}
}
