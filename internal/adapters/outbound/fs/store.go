package fs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.GraphStore = (*LocalStore)(nil)

// LocalStore persists .sophiacode/graph.json and .agents/MAP.md on the local filesystem.
type LocalStore struct{}

// NewLocalStore constructs a LocalStore.
func NewLocalStore() *LocalStore {
	return &LocalStore{}
}

// SaveGraph writes the repository graph as indented JSON into <rootDir>/.sophiacode/graph.json.
func (s *LocalStore) SaveGraph(rootDir string, graph *domain.RepoGraph) error {
	if graph == nil {
		return fmt.Errorf("cannot save nil graph")
	}

	dir := filepath.Join(rootDir, ".sophiacode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .sophiacode directory: %w", err)
	}

	payload, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal repo graph: %w", err)
	}
	payload = append(payload, '\n')

	target := filepath.Join(dir, "graph.json")
	if err := os.WriteFile(target, payload, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	return nil
}

// LoadGraph loads <rootDir>/.sophiacode/graph.json, returning wrapped os.ErrNotExist if missing.
func (s *LocalStore) LoadGraph(rootDir string) (*domain.RepoGraph, error) {
	target := filepath.Join(rootDir, ".sophiacode", "graph.json")
	raw, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", target, err)
	}

	var graph domain.RepoGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		return nil, fmt.Errorf("unmarshal %s: %w", target, err)
	}
	if graph.Nodes == nil {
		graph.Nodes = make(map[string]*domain.FileNode)
	}
	return &graph, nil
}

// SaveMarkdownMap writes the token-budgeted map into <rootDir>/.agents/MAP.md.
func (s *LocalStore) SaveMarkdownMap(rootDir string, markdown string) error {
	dir := filepath.Join(rootDir, ".agents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .agents directory: %w", err)
	}

	target := filepath.Join(dir, "MAP.md")
	if err := os.WriteFile(target, []byte(markdown), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	return nil
}
