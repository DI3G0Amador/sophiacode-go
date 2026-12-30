package ports

import "github.com/DI3G0Amador/sophiacode-go/internal/core/domain"

// BlueprintRegistry loads embedded and project-local declarative language blueprints.
type BlueprintRegistry interface {
	List(rootDir string) ([]domain.LanguageBlueprint, error)
	MatchForFiles(rootDir string, relPaths []string) ([]domain.LanguageBlueprint, error)
	ValidateFile(filePath string) (*domain.LanguageBlueprint, error)
}
