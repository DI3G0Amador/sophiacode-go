package specs

import (
	"fmt"
	"strings"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

// Service manages feature specs, Kanban boards, and markdown checklists under .agents/specs/.
type Service struct {
	store ports.SpecStore
	now   func() time.Time
}

// NewService constructs a specs Service.
func NewService(store ports.SpecStore) *Service {
	return &Service{
		store: store,
		now:   time.Now,
	}
}

// List returns summaries of specs filtered optionally by "active" or "archived".
func (s *Service) List(rootDir, statusFilter string) ([]domain.SpecSummary, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	boards, err := s.store.ListSpecs(rootDir)
	if err != nil {
		return nil, err
	}

	filter := strings.ToLower(strings.TrimSpace(statusFilter))
	summaries := make([]domain.SpecSummary, 0, len(boards))
	for _, b := range boards {
		if filter == "active" && b.Status != domain.SpecStatusActive {
			continue
		}
		if filter == "archived" && b.Status != domain.SpecStatusArchived {
			continue
		}
		doneCount := 0
		for _, t := range b.Tasks {
			if t.Column == domain.ColumnDone {
				doneCount++
			}
		}
		summaries = append(summaries, domain.SpecSummary{
			Slug:      b.Slug,
			Title:     b.Title,
			Status:    b.Status,
			TaskCount: len(b.Tasks),
			DoneCount: doneCount,
			UpdatedAt: b.UpdatedAt,
		})
	}
	return summaries, nil
}

// Get loads a single SpecBoard by slug.
func (s *Service) Get(rootDir, slug string) (*domain.SpecBoard, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	return s.store.LoadSpec(rootDir, slug)
}

// Create creates a new active spec and generates its tasks.md checklist.
func (s *Service) Create(rootDir string, board domain.SpecBoard) (*domain.SpecBoard, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	slug := strings.TrimSpace(board.Slug)
	if slug == "" {
		slug = slugify(board.Title)
	}
	if slug == "" {
		return nil, fmt.Errorf("spec slug or title is required")
	}
	board.Slug = slug

	if strings.TrimSpace(board.Title) == "" {
		board.Title = slug
	}
	if board.Status == "" {
		board.Status = domain.SpecStatusActive
	}
	if strings.TrimSpace(board.SpecContent) == "" {
		board.SpecContent = fmt.Sprintf("# %s\n\n## Objetivo\n\n## Critérios de Aceite\n- WHEN ... THEN ... SHALL ...\n", board.Title)
	}
	if err := validateTasks(board.Tasks); err != nil {
		return nil, err
	}
	if board.Tasks == nil {
		board.Tasks = []domain.SpecTask{}
	}
	board.UpdatedAt = s.now().UTC()

	md := RenderTasksMarkdown(&board)
	if err := s.store.SaveSpec(rootDir, &board, md); err != nil {
		return nil, err
	}
	return &board, nil
}

// Update validates and persists updates to an existing spec and its Kanban tasks.
func (s *Service) Update(rootDir, slug string, board domain.SpecBoard) (*domain.SpecBoard, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	existing, err := s.store.LoadSpec(rootDir, slug)
	if err != nil {
		return nil, err
	}

	board.Slug = existing.Slug
	if strings.TrimSpace(board.Title) == "" {
		board.Title = existing.Title
	}
	if board.Status == "" {
		board.Status = existing.Status
	}
	if err := validateTasks(board.Tasks); err != nil {
		return nil, err
	}
	if board.Tasks == nil {
		board.Tasks = []domain.SpecTask{}
	}
	board.UpdatedAt = s.now().UTC()

	md := RenderTasksMarkdown(&board)
	if err := s.store.SaveSpec(rootDir, &board, md); err != nil {
		return nil, err
	}
	return &board, nil
}

// Archive moves an active spec to .agents/specs/archive/.
func (s *Service) Archive(rootDir, slug string) error {
	if strings.TrimSpace(rootDir) == "" {
		return fmt.Errorf("root directory is required")
	}
	return s.store.ArchiveSpec(rootDir, slug)
}

// RenderTasksMarkdown renders a clean human/agent-readable checklist from a SpecBoard.
func RenderTasksMarkdown(board *domain.SpecBoard) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Tarefas — %s\n\n", board.Title)
	fmt.Fprintf(&b, "- **Slug:** `%s`\n", board.Slug)
	fmt.Fprintf(&b, "- **Status:** `%s`\n\n", board.Status)

	if len(board.Tasks) == 0 {
		b.WriteString("_Nenhuma tarefa cadastrada._\n")
		return b.String()
	}

	for _, t := range board.Tasks {
		col := t.Column
		if col == "" {
			col = domain.ColumnTodo
		}
		fmt.Fprintf(&b, "## [%s] %s (%s)\n", t.ID, t.Title, col)
		if strings.TrimSpace(t.Priority) != "" {
			fmt.Fprintf(&b, "- **Prioridade:** %s\n", strings.TrimSpace(t.Priority))
		}
		if len(t.TargetFiles) > 0 {
			fmt.Fprintf(&b, "- **Arquivos:** %s\n", strings.Join(t.TargetFiles, ", "))
		}
		if strings.TrimSpace(t.Description) != "" {
			fmt.Fprintf(&b, "- **Descrição:** %s\n", strings.TrimSpace(t.Description))
		}
		for _, st := range t.Subtasks {
			mark := " "
			if st.Done {
				mark = "x"
			}
			fmt.Fprintf(&b, "- [%s] `%s` %s\n", mark, st.ID, st.Title)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func validateTasks(tasks []domain.SpecTask) error {
	for i := range tasks {
		if strings.TrimSpace(tasks[i].ID) == "" {
			tasks[i].ID = fmt.Sprintf("T-%d", i+1)
		}
		if strings.TrimSpace(tasks[i].Title) == "" {
			return fmt.Errorf("task %s requires a title", tasks[i].ID)
		}
		if tasks[i].Column == "" {
			tasks[i].Column = domain.ColumnTodo
		}
		if !domain.ValidTaskColumn(tasks[i].Column) {
			return fmt.Errorf("invalid column %q on task %s", tasks[i].Column, tasks[i].ID)
		}
	}
	return nil
}

func slugify(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevDash := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}
