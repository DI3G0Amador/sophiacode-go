package blueprints

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	bpembed "github.com/DI3G0Amador/sophiacode-go/blueprints"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.BlueprintRegistry = (*Registry)(nil)

var idSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Registry loads embedded and project-local declarative language blueprints lazily.
type Registry struct {
	once     sync.Once
	embedded []domain.LanguageBlueprint
	loadErr  error
}

// NewRegistry constructs a BlueprintRegistry backed by the embedded blueprints/ directory.
func NewRegistry() *Registry {
	return &Registry{}
}

func (r *Registry) loadEmbedded() ([]domain.LanguageBlueprint, error) {
	r.once.Do(func() {
		entries, err := fs.ReadDir(bpembed.FS, ".")
		if err != nil {
			r.loadErr = fmt.Errorf("read embedded blueprints: %w", err)
			return
		}
		var out []domain.LanguageBlueprint
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
				continue
			}
			raw, err := fs.ReadFile(bpembed.FS, e.Name())
			if err != nil {
				r.loadErr = fmt.Errorf("read embedded blueprint %s: %w", e.Name(), err)
				return
			}
			var bp domain.LanguageBlueprint
			if err := json.Unmarshal(raw, &bp); err != nil {
				r.loadErr = fmt.Errorf("parse embedded blueprint %s: %w", e.Name(), err)
				return
			}
			out = append(out, bp)
		}
		sort.Slice(out, func(i, j int) bool {
			return out[i].ID < out[j].ID
		})
		r.embedded = out
	})
	return r.embedded, r.loadErr
}

// List returns embedded blueprints merged with any project-local overrides in .sophiacode/blueprints/.
func (r *Registry) List(rootDir string) ([]domain.LanguageBlueprint, error) {
	embedded, err := r.loadEmbedded()
	if err != nil {
		return nil, err
	}

	byID := make(map[string]domain.LanguageBlueprint, len(embedded))
	for _, bp := range embedded {
		byID[bp.ID] = bp
	}

	if strings.TrimSpace(rootDir) != "" {
		localDir := filepath.Join(rootDir, ".sophiacode", "blueprints")
		entries, err := os.ReadDir(localDir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("read local blueprints dir: %w", err)
			}
		} else {
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
					continue
				}
				full := filepath.Join(localDir, e.Name())
				bp, err := ValidateFile(full)
				if err != nil {
					return nil, fmt.Errorf("local blueprint %s: %w", e.Name(), err)
				}
				byID[bp.ID] = *bp
			}
		}
	}

	out := make([]domain.LanguageBlueprint, 0, len(byID))
	for _, bp := range byID {
		out = append(out, bp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// MatchForFiles returns ONLY blueprints whose extensions or detectFiles match at least one repository file.
func (r *Registry) MatchForFiles(rootDir string, relPaths []string) ([]domain.LanguageBlueprint, error) {
	if len(relPaths) == 0 {
		return nil, nil
	}
	all, err := r.List(rootDir)
	if err != nil {
		return nil, err
	}

	extSet := make(map[string]bool)
	baseSet := make(map[string]bool)
	for _, p := range relPaths {
		lower := strings.ToLower(p)
		if ext := path.Ext(lower); ext != "" {
			extSet[ext] = true
		}
		baseSet[path.Base(lower)] = true
	}

	var matched []domain.LanguageBlueprint
	for _, bp := range all {
		if blueprintMatches(bp, extSet, baseSet) {
			matched = append(matched, bp)
		}
	}
	return matched, nil
}

// ValidateFile loads and strictly validates a blueprint JSON file (schema, RE2 regexes, and examples).
func (r *Registry) ValidateFile(filePath string) (*domain.LanguageBlueprint, error) {
	return ValidateFile(filePath)
}

// ValidateFile loads and strictly validates a blueprint JSON file from disk.
func ValidateFile(filePath string) (*domain.LanguageBlueprint, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read blueprint %q: %w", filePath, err)
	}
	var bp domain.LanguageBlueprint
	if err := json.Unmarshal(raw, &bp); err != nil {
		return nil, fmt.Errorf("parse JSON in %q: %w", filePath, err)
	}
	if err := ValidateBlueprint(bp); err != nil {
		return nil, err
	}
	return &bp, nil
}

// ValidateBlueprint verifies schema completeness, RE2 regex compilation, and match/non-match examples.
func ValidateBlueprint(bp domain.LanguageBlueprint) error {
	if !idSlugRe.MatchString(strings.TrimSpace(bp.ID)) {
		return fmt.Errorf("invalid blueprint id %q (expected lowercase slug: [a-z0-9][a-z0-9_-]*)", bp.ID)
	}
	if strings.TrimSpace(bp.Name) == "" {
		return fmt.Errorf("blueprint %q: name is required", bp.ID)
	}
	if strings.TrimSpace(bp.Language) == "" {
		return fmt.Errorf("blueprint %q: language is required", bp.ID)
	}
	if len(bp.Extensions) == 0 {
		return fmt.Errorf("blueprint %q: at least one extension is required", bp.ID)
	}
	for _, ext := range bp.Extensions {
		if !strings.HasPrefix(ext, ".") || len(ext) < 2 {
			return fmt.Errorf("blueprint %q: extension %q must start with '.'", bp.ID, ext)
		}
	}

	for i, pat := range bp.ImportPatterns {
		if _, err := regexp.Compile(pat); err != nil {
			return fmt.Errorf("blueprint %q: importPatterns[%d] invalid RE2 regex: %w", bp.ID, i, err)
		}
	}

	for i, sr := range bp.SymbolRules {
		switch sr.Kind {
		case domain.SymbolKindFunc, domain.SymbolKindMethod, domain.SymbolKindType,
			domain.SymbolKindInterface, domain.SymbolKindClass, domain.SymbolKindConst:
		default:
			return fmt.Errorf("blueprint %q: symbolRules[%d] invalid kind %q", bp.ID, i, sr.Kind)
		}
		re, err := regexp.Compile(sr.Pattern)
		if err != nil {
			return fmt.Errorf("blueprint %q: symbolRules[%d] invalid RE2 regex: %w", bp.ID, i, err)
		}
		if re.NumSubexp() < 1 {
			return fmt.Errorf("blueprint %q: symbolRules[%d] must contain a capture group for the symbol name", bp.ID, i)
		}
	}

	seenCodes := make(map[string]bool)
	for i, dp := range bp.DangerPatterns {
		code := strings.TrimSpace(dp.Code)
		if code == "" {
			return fmt.Errorf("blueprint %q: dangerPatterns[%d] code is required", bp.ID, i)
		}
		if seenCodes[code] {
			return fmt.Errorf("blueprint %q: duplicate dangerPatterns code %q", bp.ID, code)
		}
		seenCodes[code] = true

		switch dp.Severity {
		case domain.SeverityLow, domain.SeverityMedium, domain.SeverityHigh:
		default:
			return fmt.Errorf("blueprint %q: dangerPatterns[%d] (%s) invalid severity %q", bp.ID, i, code, dp.Severity)
		}
		if strings.TrimSpace(dp.Message) == "" {
			return fmt.Errorf("blueprint %q: dangerPatterns[%d] (%s) message is required", bp.ID, i, code)
		}
		re, err := regexp.Compile(dp.Pattern)
		if err != nil {
			return fmt.Errorf("blueprint %q: dangerPatterns[%d] (%s) invalid RE2 regex: %w", bp.ID, i, code, err)
		}
		if strings.TrimSpace(dp.ExampleMatch) == "" || strings.TrimSpace(dp.ExampleNonMatch) == "" {
			return fmt.Errorf("blueprint %q: dangerPatterns[%d] (%s) must include exampleMatch and exampleNonMatch", bp.ID, i, code)
		}
		if !re.MatchString(dp.ExampleMatch) {
			return fmt.Errorf("blueprint %q: dangerPatterns[%d] (%s) pattern did not match exampleMatch %q", bp.ID, i, code, dp.ExampleMatch)
		}
		if re.MatchString(dp.ExampleNonMatch) {
			return fmt.Errorf("blueprint %q: dangerPatterns[%d] (%s) pattern unexpectedly matched exampleNonMatch %q", bp.ID, i, code, dp.ExampleNonMatch)
		}
	}

	return nil
}

func blueprintMatches(bp domain.LanguageBlueprint, extSet, baseSet map[string]bool) bool {
	for _, ext := range bp.Extensions {
		if extSet[strings.ToLower(ext)] {
			return true
		}
	}
	for _, df := range bp.DetectFiles {
		lowerDF := strings.ToLower(df)
		if baseSet[lowerDF] {
			return true
		}
		if strings.ContainsAny(lowerDF, "*?[") {
			for b := range baseSet {
				if ok, _ := path.Match(lowerDF, b); ok {
					return true
				}
			}
		}
	}
	return false
}
