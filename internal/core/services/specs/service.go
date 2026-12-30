package specs

import (
	"fmt"
	"strings"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

// Mapper defines the minimal repository mapping port used when graph.json is missing.
type Mapper interface {
	MapRepo(opts domain.MapOptions) (*domain.MapResult, error)
}

// Service manages feature specs, Kanban boards, task generation, and markdown checklists under .agents/specs/.
type Service struct {
	store       ports.SpecStore
	graphStore  ports.GraphStore
	mapper      Mapper
	configStore ports.ConfigStore
	rulesStore  ports.RulesStore
	aiFactory   ports.AIProviderFactory
	blueprints  ports.BlueprintRegistry
	now         func() time.Time
}

// SetBlueprintRegistry wires an optional BlueprintRegistry so matched stack preservation rules flow into generated specs/tasks.
func (s *Service) SetBlueprintRegistry(reg ports.BlueprintRegistry) {
	s.blueprints = reg
}

// NewService constructs a specs Service.
func NewService(store ports.SpecStore) *Service {
	return &Service{
		store: store,
		now:   time.Now,
	}
}

// SetGeneratorDeps wires optional dependencies required by Generate (graph, mapper fallback, config, rules, BYOK AI).
func (s *Service) SetGeneratorDeps(
	graphStore ports.GraphStore,
	mapperSvc Mapper,
	configStore ports.ConfigStore,
	rulesStore ports.RulesStore,
	aiFactory ports.AIProviderFactory,
) {
	s.graphStore = graphStore
	s.mapper = mapperSvc
	s.configStore = configStore
	s.rulesStore = rulesStore
	s.aiFactory = aiFactory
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
		board.SpecContent = fmt.Sprintf("# %s\n\n## Objective\n\n## Acceptance Criteria\n- WHEN ... THEN ... SHALL ...\n", board.Title)
	}
	if err := validateTasks(board.Tasks); err != nil {
		return nil, err
	}
	if board.Tasks == nil {
		board.Tasks = []domain.SpecTask{}
	}
	board.UpdatedAt = s.now().UTC()

	md := RenderTasksMarkdownWithLang(&board, s.resolveProjectLang(rootDir, ""))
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

	md := RenderTasksMarkdownWithLang(&board, s.resolveProjectLang(rootDir, ""))
	if err := s.store.SaveSpec(rootDir, &board, md); err != nil {
		return nil, err
	}
	return &board, nil
}

// MoveTask updates the Kanban column of a task by ID (case-insensitive) and regenerates tasks.md.
func (s *Service) MoveTask(rootDir, slug, taskID string, column domain.TaskColumn) (*domain.SpecBoard, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	if strings.TrimSpace(slug) == "" {
		return nil, fmt.Errorf("spec slug is required")
	}
	if strings.TrimSpace(taskID) == "" {
		return nil, fmt.Errorf("task id is required")
	}
	if !domain.ValidTaskColumn(column) {
		return nil, fmt.Errorf("invalid column %q", column)
	}

	board, err := s.store.LoadSpec(rootDir, slug)
	if err != nil {
		return nil, err
	}

	found := false
	target := strings.TrimSpace(taskID)
	for i := range board.Tasks {
		if strings.EqualFold(board.Tasks[i].ID, target) {
			board.Tasks[i].Column = column
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("task %q not found in spec %q", taskID, slug)
	}

	board.UpdatedAt = s.now().UTC()
	md := RenderTasksMarkdownWithLang(board, s.resolveProjectLang(rootDir, ""))
	if err := s.store.SaveSpec(rootDir, board, md); err != nil {
		return nil, err
	}
	return board, nil
}

// ToggleSubtask marks a subtask done or undone by ID (case-insensitive) and regenerates tasks.md.
func (s *Service) ToggleSubtask(rootDir, slug, subtaskID string, done bool) (*domain.SpecBoard, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	if strings.TrimSpace(slug) == "" {
		return nil, fmt.Errorf("spec slug is required")
	}
	if strings.TrimSpace(subtaskID) == "" {
		return nil, fmt.Errorf("subtask id is required")
	}

	board, err := s.store.LoadSpec(rootDir, slug)
	if err != nil {
		return nil, err
	}

	found := false
	target := strings.TrimSpace(subtaskID)
	for i := range board.Tasks {
		for j := range board.Tasks[i].Subtasks {
			if strings.EqualFold(board.Tasks[i].Subtasks[j].ID, target) {
				board.Tasks[i].Subtasks[j].Done = done
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("subtask %q not found in spec %q", subtaskID, slug)
	}

	board.UpdatedAt = s.now().UTC()
	md := RenderTasksMarkdownWithLang(board, s.resolveProjectLang(rootDir, ""))
	if err := s.store.SaveSpec(rootDir, board, md); err != nil {
		return nil, err
	}
	return board, nil
}

// Archive moves an active spec to .agents/specs/archive/.
func (s *Service) Archive(rootDir, slug string) error {
	if strings.TrimSpace(rootDir) == "" {
		return fmt.Errorf("root directory is required")
	}
	return s.store.ArchiveSpec(rootDir, slug)
}

// RenderTasksMarkdown renders a clean human/agent-readable checklist from a SpecBoard in English.
func RenderTasksMarkdown(board *domain.SpecBoard) string {
	return RenderTasksMarkdownWithLang(board, domain.LangEN)
}

// RenderTasksMarkdownWithLang renders a human/agent-readable checklist in the requested language.
func RenderTasksMarkdownWithLang(board *domain.SpecBoard, lang domain.Lang) string {
	pt := lang.IsPT()
	var b strings.Builder

	if pt {
		fmt.Fprintf(&b, "# Tarefas — %s\n\n", board.Title)
	} else {
		fmt.Fprintf(&b, "# Tasks — %s\n\n", board.Title)
	}
	fmt.Fprintf(&b, "- **Slug:** `%s`\n", board.Slug)
	fmt.Fprintf(&b, "- **Status:** `%s`\n\n", board.Status)

	if len(board.Tasks) == 0 {
		if pt {
			b.WriteString("_Nenhuma tarefa cadastrada._\n")
		} else {
			b.WriteString("_No tasks registered._\n")
		}
		return b.String()
	}

	for _, t := range board.Tasks {
		col := t.Column
		if col == "" {
			col = domain.ColumnTodo
		}
		fmt.Fprintf(&b, "## [%s] %s (%s)\n", t.ID, t.Title, col)
		if t.RiskTier != "" {
			if pt {
				fmt.Fprintf(&b, "- **Risco:** `%s`\n", t.RiskTier)
			} else {
				fmt.Fprintf(&b, "- **Risk Tier:** `%s`\n", t.RiskTier)
			}
		}
		if strings.TrimSpace(t.Priority) != "" {
			if pt {
				fmt.Fprintf(&b, "- **Prioridade:** %s\n", strings.TrimSpace(t.Priority))
			} else {
				fmt.Fprintf(&b, "- **Priority:** %s\n", strings.TrimSpace(t.Priority))
			}
		}
		if len(t.TargetFiles) > 0 {
			if pt {
				fmt.Fprintf(&b, "- **Arquivos:** %s\n", strings.Join(t.TargetFiles, ", "))
			} else {
				fmt.Fprintf(&b, "- **Target files:** %s\n", strings.Join(t.TargetFiles, ", "))
			}
		}
		if strings.TrimSpace(t.Description) != "" {
			if pt {
				fmt.Fprintf(&b, "- **Descrição:** %s\n", strings.TrimSpace(t.Description))
			} else {
				fmt.Fprintf(&b, "- **Description:** %s\n", strings.TrimSpace(t.Description))
			}
		}
		if len(t.PreservationNotes) > 0 {
			label := "Preservation"
			if pt {
				label = "Preservação"
			}
			for _, note := range t.PreservationNotes {
				trimmed := strings.TrimSpace(note)
				if trimmed != "" {
					fmt.Fprintf(&b, "- **%s:** %s\n", label, trimmed)
				}
			}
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

func (s *Service) resolveProjectLang(rootDir, override string) domain.Lang {
	if strings.TrimSpace(override) != "" {
		return domain.NormalizeLang(override)
	}
	if s.configStore != nil && strings.TrimSpace(rootDir) != "" {
		if cfg, err := s.configStore.LoadConfig(rootDir); err == nil && cfg != nil && strings.TrimSpace(cfg.Lang) != "" {
			return domain.NormalizeLang(cfg.Lang)
		}
	}
	return domain.LangEN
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
		if !domain.ValidRiskTier(tasks[i].RiskTier) {
			return fmt.Errorf("invalid risk tier %q on task %s", tasks[i].RiskTier, tasks[i].ID)
		}
		for j := range tasks[i].Subtasks {
			if strings.TrimSpace(tasks[i].Subtasks[j].ID) == "" {
				tasks[i].Subtasks[j].ID = fmt.Sprintf("ST-%d.%d", i+1, j+1)
			}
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
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 48 {
		slug = strings.Trim(slug[:48], "-")
	}
	return slug
}
