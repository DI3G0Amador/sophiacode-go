package ports

import "github.com/DI3G0Amador/sophiacode-go/internal/core/domain"

// LegacyMarker captures explicit warning, legacy, or stack-specific danger markers.
type LegacyMarker struct {
	Line          int
	Kind          string
	Text          string
	Severity      domain.HotspotSeverity
	Message       string
	MessagePT     string
	IgnoreInTests bool
}

// ParsedFile is the language-agnostic extraction result returned by a LanguageParser.
type ParsedFile struct {
	Language   string
	Lines      int
	Imports    []string
	Symbols    []domain.Symbol
	Markers    []LegacyMarker
	MaxNesting int
}

// FileScanner walks a repository respecting ignore rules and safely reads file contents.
type FileScanner interface {
	Scan(rootDir string) ([]string, error)
	ReadFile(rootDir, relPath string) ([]byte, error)
}

// LanguageParser extracts imports, symbols, legacy markers, and nesting metrics from a source file.
type LanguageParser interface {
	Supports(relPath string) bool
	Language() string
	Parse(relPath string, content []byte) (ParsedFile, error)
}

// GraphStore persists and loads the repository graph and generated MAP.md.
type GraphStore interface {
	SaveGraph(rootDir string, graph *domain.RepoGraph) error
	LoadGraph(rootDir string) (*domain.RepoGraph, error)
	SaveMarkdownMap(rootDir string, markdown string) error
}
