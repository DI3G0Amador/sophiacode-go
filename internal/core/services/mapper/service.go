package mapper

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

// MapService orchestrates local repository scanning, AST/regex parsing, dependency resolution,
// PageRank scoring, legacy hotspot detection, and token-budgeted MAP.md generation.
type MapService struct {
	scanner    ports.FileScanner
	parsers    []ports.LanguageParser
	store      ports.GraphStore
	blueprints ports.BlueprintRegistry
	now        func() time.Time
}

// SetBlueprintRegistry wires an optional BlueprintRegistry for stack/test/entrypoint/hotspot matching.
func (s *MapService) SetBlueprintRegistry(reg ports.BlueprintRegistry) {
	s.blueprints = reg
}

// NewMapService constructs a MapService with injected outbound ports.
func NewMapService(scanner ports.FileScanner, parsers []ports.LanguageParser, store ports.GraphStore) *MapService {
	return &MapService{
		scanner: scanner,
		parsers: parsers,
		store:   store,
		now:     time.Now,
	}
}

// MapRepo executes a full local repository mapping pass.
func (s *MapService) MapRepo(opts domain.MapOptions) (*domain.MapResult, error) {
	if opts.RootDir == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	if opts.TokenBudget <= 0 {
		opts.TokenBudget = defaultTokenBudget
	}

	files, err := s.scanner.Scan(opts.RootDir)
	if err != nil {
		return nil, fmt.Errorf("scan repository: %w", err)
	}

	var matchedBPs []domain.LanguageBlueprint
	if s.blueprints != nil {
		if bps, bpErr := s.blueprints.MatchForFiles(opts.RootDir, files); bpErr == nil {
			matchedBPs = bps
		}
	}

	nodes := make(map[string]*domain.FileNode, len(files))
	parsedFiles := make(map[string]ports.ParsedFile, len(files))
	var goModulePath string

	for _, relPath := range files {
		content, err := s.scanner.ReadFile(opts.RootDir, relPath)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", relPath, err)
		}

		// Skip binary content that slipped past extension filters.
		sampleLen := len(content)
		if sampleLen > 512 {
			sampleLen = 512
		}
		if bytes.IndexByte(content[:sampleLen], 0) >= 0 {
			continue
		}

		if relPath == "go.mod" {
			goModulePath = ExtractGoModulePath(content)
		}

		parser := s.selectParser(relPath)
		var pf ports.ParsedFile
		if parser != nil {
			pf, err = parser.Parse(relPath, content)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", relPath, err)
			}
		} else {
			pf = ports.ParsedFile{Language: "Text"}
		}

		parsedFiles[relPath] = pf
		nodes[relPath] = &domain.FileNode{
			Path:            relPath,
			Language:        pf.Language,
			Kind:            ClassifyNodeKindWithBlueprints(relPath, matchedBPs),
			SizeBytes:       int64(len(content)),
			Lines:           pf.Lines,
			Imports:         pf.Imports,
			Symbols:         pf.Symbols,
			EstimatedTokens: EstimateTokens(string(content)),
		}
	}

	stack := DetectStackWithBlueprints(files, func(rel string) ([]byte, error) {
		return s.scanner.ReadFile(opts.RootDir, rel)
	}, matchedBPs)
	lang := domain.NormalizeLang(opts.Lang)
	edges := ResolveInternalDeps(nodes, goModulePath)
	ComputePageRankWithBlueprints(nodes, edges, opts, matchedBPs)
	hotspots := DetectHotspotsWithBlueprints(nodes, edges, parsedFiles, lang, matchedBPs)

	absRoot, err := filepath.Abs(opts.RootDir)
	rootName := filepath.Base(opts.RootDir)
	if err == nil {
		rootName = filepath.Base(absRoot)
	}

	graph := &domain.RepoGraph{
		SchemaVersion: "1.0",
		RootName:      rootName,
		GeneratedAt:   s.now().UTC(),
		DetectedStack: stack,
		TotalFiles:    len(nodes),
		Nodes:         nodes,
		Edges:         edges,
		Hotspots:      hotspots,
	}

	if s.store != nil {
		prevGraph, err := s.store.LoadGraph(opts.RootDir)
		if err == nil {
			MergePreviousAnnotations(graph, prevGraph)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load previous graph: %w", err)
		}
	}

	md, estTokens, included, omitted := RenderMarkdownMapWithLang(graph, opts.TokenBudget, lang)

	if opts.WriteOutputs && s.store != nil {
		if err := s.store.SaveGraph(opts.RootDir, graph); err != nil {
			return nil, fmt.Errorf("save graph: %w", err)
		}
		if err := s.store.SaveMarkdownMap(opts.RootDir, md); err != nil {
			return nil, fmt.Errorf("save markdown map: %w", err)
		}
	}

	return &domain.MapResult{
		Graph:           graph,
		MarkdownMap:     md,
		EstimatedTokens: estTokens,
		IncludedFiles:   included,
		OmittedFiles:    omitted,
	}, nil
}

func (s *MapService) selectParser(relPath string) ports.LanguageParser {
	for _, p := range s.parsers {
		if p.Supports(relPath) {
			return p
		}
	}
	return nil
}
