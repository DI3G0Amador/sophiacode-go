package parsers

import (
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.LanguageParser = (*BlueprintParser)(nil)

type compiledSymbolRule struct {
	kind domain.SymbolKind
	re   *regexp.Regexp
}

type compiledDangerRule struct {
	spec domain.BlueprintDangerPattern
	re   *regexp.Regexp
}

type lazyBlueprint struct {
	bp      domain.LanguageBlueprint
	once    sync.Once
	imports []*regexp.Regexp
	symbols []compiledSymbolRule
	dangers []compiledDangerRule
}

func (lb *lazyBlueprint) compile() {
	lb.once.Do(func() {
		for _, pat := range lb.bp.ImportPatterns {
			if re, err := regexp.Compile(pat); err == nil {
				lb.imports = append(lb.imports, re)
			}
		}
		for _, sr := range lb.bp.SymbolRules {
			if re, err := regexp.Compile(sr.Pattern); err == nil && re.NumSubexp() >= 1 {
				lb.symbols = append(lb.symbols, compiledSymbolRule{kind: sr.Kind, re: re})
			}
		}
		for _, dp := range lb.bp.DangerPatterns {
			if re, err := regexp.Compile(dp.Pattern); err == nil {
				lb.dangers = append(lb.dangers, compiledDangerRule{spec: dp, re: re})
			}
		}
	})
}

// BlueprintParser parses files covered by declarative LanguageBlueprints with lazy RE2 compilation.
type BlueprintParser struct {
	byExt map[string]*lazyBlueprint
}

// NewBlueprintParser builds a lazy BlueprintParser indexed by lowercase file extension.
func NewBlueprintParser(bps []domain.LanguageBlueprint) *BlueprintParser {
	byExt := make(map[string]*lazyBlueprint, len(bps))
	for _, bp := range bps {
		lb := &lazyBlueprint{bp: bp}
		for _, ext := range bp.Extensions {
			norm := strings.ToLower(strings.TrimSpace(ext))
			if norm != "" {
				if _, exists := byExt[norm]; !exists {
					byExt[norm] = lb
				}
			}
		}
	}
	return &BlueprintParser{byExt: byExt}
}

// Supports reports whether a blueprint claims the file's extension.
func (p *BlueprintParser) Supports(relPath string) bool {
	if p == nil || len(p.byExt) == 0 {
		return false
	}
	_, ok := p.byExt[strings.ToLower(path.Ext(relPath))]
	return ok
}

// Language returns the generic parser label.
func (p *BlueprintParser) Language() string {
	return "Blueprint"
}

// Parse lazily compiles the matching blueprint's regexes and extracts imports, symbols, and danger markers.
func (p *BlueprintParser) Parse(relPath string, content []byte) (ports.ParsedFile, error) {
	lb, ok := p.byExt[strings.ToLower(path.Ext(relPath))]
	if !ok {
		return NewGenericParser().Parse(relPath, content)
	}
	lb.compile()

	lines := strings.Split(string(content), "\n")
	seenImports := make(map[string]bool)
	var imports []string
	var symbols []domain.Symbol
	markers := mergeMarkersByLine(scanLinesForMarkers(content), scanCodeDangerPatterns(content))

	for i, rawLine := range lines {
		lineNum := i + 1
		line := strings.TrimSuffix(rawLine, "\r")

		for _, re := range lb.imports {
			if m := re.FindStringSubmatch(line); len(m) > 1 {
				imp := strings.TrimSpace(m[1])
				if imp != "" && !seenImports[imp] {
					seenImports[imp] = true
					imports = append(imports, imp)
				}
			}
		}

		for _, sr := range lb.symbols {
			if m := sr.re.FindStringSubmatch(line); len(m) > 1 {
				name := strings.TrimSpace(m[1])
				if name != "" {
					symbols = append(symbols, domain.Symbol{
						Name:      name,
						Kind:      sr.kind,
						Line:      lineNum,
						Exported:  true,
						Signature: strings.TrimSpace(line),
					})
					break
				}
			}
		}

		for _, dr := range lb.dangers {
			if dr.re.MatchString(line) {
				cleaned := strings.TrimSpace(line)
				if len(cleaned) > 160 {
					cleaned = cleaned[:157] + "..."
				}
				markers = append(markers, ports.LegacyMarker{
					Line:          lineNum,
					Kind:          dr.spec.Code,
					Text:          cleaned,
					Severity:      dr.spec.Severity,
					Message:       dr.spec.Message,
					MessagePT:     dr.spec.MessagePT,
					IgnoreInTests: dr.spec.IgnoreInTests,
				})
			}
		}
	}

	return ports.ParsedFile{
		Language: lb.bp.Language,
		Lines:    countLines(content),
		Imports:  imports,
		Symbols:  symbols,
		Markers:  markers,
	}, nil
}
