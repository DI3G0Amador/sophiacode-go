package ports

import "github.com/DI3G0Amador/sophiacode-go/internal/core/domain"

// SpecStore persists feature specs and Kanban tasks under .agents/specs/{active,archive}/<slug>/.
type SpecStore interface {
	ListSpecs(rootDir string) ([]domain.SpecBoard, error)
	LoadSpec(rootDir, slug string) (*domain.SpecBoard, error)
	SaveSpec(rootDir string, board *domain.SpecBoard, tasksMarkdown string) error
	ArchiveSpec(rootDir, slug string) error
}
