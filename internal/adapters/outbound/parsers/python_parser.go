package parsers

import (
	"path"
	"regexp"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.LanguageParser = (*PythonParser)(nil)

var (
	pyImportRe  = regexp.MustCompile(`^import\s+(.+)$`)
	pyFromImpRe = regexp.MustCompile(`^from\s+(\.*[\w.]*)\s+import\s+(.+)$`)
	pyDefRe     = regexp.MustCompile(`^(?:async\s+)?def\s+([A-Za-z_]\w*)\s*(\([^)]*\))`)
	pyClassRe   = regexp.MustCompile(`^class\s+([A-Za-z_]\w*)`)
	pyControlRe = regexp.MustCompile(`^(?:async\s+)?(?:if|elif|else|for|while|try|except|finally|with|match|case)\b.*:\s*$`)
)

// PythonParser extracts imports, top-level symbols, indentation nesting, and legacy markers from Python files.
type PythonParser struct{}

// NewPythonParser constructs a PythonParser.
func NewPythonParser() *PythonParser {
	return &PythonParser{}
}

// Supports returns true for .py files.
func (p *PythonParser) Supports(relPath string) bool {
	return strings.ToLower(path.Ext(relPath)) == ".py"
}

// Language returns "Python".
func (p *PythonParser) Language() string {
	return "Python"
}

// Parse extracts imports, top-level declarations, nesting depth, and legacy markers from Python source.
func (p *PythonParser) Parse(_ string, content []byte) (ports.ParsedFile, error) {
	result := ports.ParsedFile{
		Language: "Python",
		Lines:    countLines(content),
	}

	lines := strings.Split(string(content), "\n")
	seenImports := make(map[string]bool)
	addImport := func(imp string) {
		imp = strings.TrimSpace(imp)
		if imp != "" && !seenImports[imp] {
			seenImports[imp] = true
			result.Imports = append(result.Imports, imp)
		}
	}

	inTriple := ""
	activeSymIdx := -1
	var controlIndents []int

	for i, rawLine := range lines {
		lineNum := i + 1
		line := strings.TrimSuffix(rawLine, "\r")

		codePart, commentPart, nextTriple := splitPythonLine(line, inTriple)
		inTriple = nextTriple

		if commentPart != "" {
			result.Markers = append(result.Markers, scanCommentForMarkers(lineNum, commentPart)...)
		}

		trimmed := strings.TrimSpace(codePart)
		if trimmed == "" {
			continue
		}

		indent := measurePythonIndent(codePart)

		// Close top-level symbol when another non-empty line returns to indent 0.
		if activeSymIdx >= 0 && indent == 0 {
			result.Symbols[activeSymIdx].EndLine = lineNum - 1
			activeSymIdx = -1
		}

		// Pop control blocks whose indentation is >= current line.
		for len(controlIndents) > 0 && indent <= controlIndents[len(controlIndents)-1] {
			controlIndents = controlIndents[:len(controlIndents)-1]
		}

		if indent == 0 {
			if sym, ok := matchPythonSymbol(trimmed, lineNum); ok {
				result.Symbols = append(result.Symbols, sym)
				activeSymIdx = len(result.Symbols) - 1
			}
		}

		if m := pyFromImpRe.FindStringSubmatch(trimmed); len(m) == 3 {
			module := strings.TrimSpace(m[1])
			namesRaw := strings.TrimSpace(m[2])
			// Relative bare import: `from . import foo, bar` -> `.foo`, `.bar`.
			if isAllDots(module) {
				for _, item := range splitPythonImportList(namesRaw) {
					if item != "*" {
						addImport(module + item)
					}
				}
			} else {
				addImport(module)
			}
		} else if m := pyImportRe.FindStringSubmatch(trimmed); len(m) == 2 {
			for _, item := range splitPythonImportList(m[1]) {
				addImport(item)
			}
		}

		if pyControlRe.MatchString(trimmed) {
			controlIndents = append(controlIndents, indent)
			if len(controlIndents) > result.MaxNesting {
				result.MaxNesting = len(controlIndents)
			}
		}
	}

	if activeSymIdx >= 0 {
		result.Symbols[activeSymIdx].EndLine = result.Lines
	}

	result.Markers = mergeMarkersByLine(result.Markers, scanCodeDangerPatterns(content))
	return result, nil
}

func matchPythonSymbol(trimmed string, lineNum int) (domain.Symbol, bool) {
	if m := pyDefRe.FindStringSubmatch(trimmed); len(m) == 3 {
		name := m[1]
		kind := domain.SymbolKindFunc
		return domain.Symbol{
			Name:      name,
			Kind:      kind,
			Signature: "def " + name + m[2],
			Line:      lineNum,
			Exported:  !strings.HasPrefix(name, "_"),
		}, true
	}
	if m := pyClassRe.FindStringSubmatch(trimmed); len(m) == 2 {
		name := m[1]
		return domain.Symbol{
			Name:      name,
			Kind:      domain.SymbolKindClass,
			Signature: "class " + name,
			Line:      lineNum,
			Exported:  !strings.HasPrefix(name, "_"),
		}, true
	}
	return domain.Symbol{}, false
}

func splitPythonImportList(raw string) []string {
	cleaned := strings.Trim(strings.TrimSpace(raw), "()")
	parts := strings.Split(cleaned, ",")
	var out []string
	for _, p := range parts {
		item := strings.TrimSpace(p)
		if item == "" {
			continue
		}
		if idx := strings.Index(item, " as "); idx >= 0 {
			item = strings.TrimSpace(item[:idx])
		}
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func isAllDots(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '.' {
			return false
		}
	}
	return true
}

func measurePythonIndent(line string) int {
	width := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case ' ':
			width++
		case '\t':
			width += 4
		default:
			return width
		}
	}
	return width
}

func splitPythonLine(line, inTriple string) (code, comment, nextTriple string) {
	var codeBuf strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	for i := 0; i < len(line); i++ {
		if inTriple != "" {
			if strings.HasPrefix(line[i:], inTriple) {
				i += len(inTriple) - 1
				inTriple = ""
			}
			continue
		}

		ch := line[i]
		if escaped {
			codeBuf.WriteByte(ch)
			escaped = false
			continue
		}

		if inSingle || inDouble {
			codeBuf.WriteByte(ch)
			if ch == '\\' {
				escaped = true
				continue
			}
			if inSingle && ch == '\'' {
				inSingle = false
			} else if inDouble && ch == '"' {
				inDouble = false
			}
			continue
		}

		if strings.HasPrefix(line[i:], `"""`) {
			inTriple = `"""`
			i += 2
			continue
		}
		if strings.HasPrefix(line[i:], `'''`) {
			inTriple = `'''`
			i += 2
			continue
		}
		if ch == '#' {
			return codeBuf.String(), line[i:], inTriple
		}
		if ch == '\'' {
			inSingle = true
		} else if ch == '"' {
			inDouble = true
		}
		codeBuf.WriteByte(ch)
	}

	return codeBuf.String(), "", inTriple
}
