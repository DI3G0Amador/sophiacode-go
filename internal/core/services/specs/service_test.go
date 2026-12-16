package specs

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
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
