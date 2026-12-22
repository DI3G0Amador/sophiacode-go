package mapper_test

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/DI3G0Amador/sophiacode-go/internal/adapters/outbound/parsers"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/mapper"
)

type benchScanner struct {
	files map[string][]byte
	paths []string
}

func newBenchScanner(files map[string]string) *benchScanner {
	m := make(map[string][]byte, len(files))
	paths := make([]string, 0, len(files))
	for k, v := range files {
		m[k] = []byte(v)
		paths = append(paths, k)
	}
	slices.Sort(paths)
	return &benchScanner{files: m, paths: paths}
}

func (s *benchScanner) Scan(_ string) ([]string, error) {
	return s.paths, nil
}

func (s *benchScanner) ReadFile(_ string, relPath string) ([]byte, error) {
	data, ok := s.files[relPath]
	if !ok {
		return nil, os.ErrNotExist
	}
	return data, nil
}

func BenchmarkComputePageRank(b *testing.B) {
	const nodeCount = 200
	nodes := make(map[string]*domain.FileNode, nodeCount)
	edges := make([]domain.Edge, 0, nodeCount*3)

	for i := 0; i < nodeCount; i++ {
		p := fmt.Sprintf("pkg/mod%d/file.go", i)
		nodes[p] = &domain.FileNode{
			Path:     p,
			Language: "Go",
			Kind:     domain.NodeKindCode,
			Lines:    80,
		}
	}
	for i := 0; i < nodeCount; i++ {
		from := fmt.Sprintf("pkg/mod%d/file.go", i)
		for step := 1; step <= 3; step++ {
			to := fmt.Sprintf("pkg/mod%d/file.go", (i+step*7)%nodeCount)
			edges = append(edges, domain.Edge{From: from, To: to, Kind: "import"})
		}
	}

	opts := domain.MapOptions{FocusTerms: []string{"mod10"}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mapper.ComputePageRank(nodes, edges, opts)
	}
}

func BenchmarkMapRepoInMemory(b *testing.B) {
	files := map[string]string{
		"go.mod": "module example.com/bench\n\ngo 1.24.0\n",
	}
	for i := 0; i < 24; i++ {
		path := fmt.Sprintf("internal/svc%d/handler.go", i)
		next := (i + 1) % 24
		files[path] = fmt.Sprintf(`package svc%d

import "example.com/bench/internal/svc%d"

// Run handles benchmark work.
func Run(n int) int {
	if n > 0 {
		return svc%d.Run(n - 1)
	}
	return n
}
`, i, next, next)
	}
	for i := 0; i < 25; i++ {
		path := fmt.Sprintf("web/src/comp%d.tsx", i)
		next := (i + 1) % 25
		files[path] = fmt.Sprintf(`import { Comp%d } from './comp%d.js';

export const Comp%d = () => {
  return Comp%d();
};
`, next, next, i, next)
	}

	scanner := newBenchScanner(files)
	svc := mapper.NewMapService(scanner, parsers.DefaultParsers(), nil)
	opts := domain.MapOptions{
		RootDir:      "bench-repo",
		TokenBudget:  4000,
		WriteOutputs: false,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.MapRepo(opts); err != nil {
			b.Fatalf("MapRepo failed: %v", err)
		}
	}
}
