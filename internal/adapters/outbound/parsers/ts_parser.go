package parsers

import (
	"path"
	"regexp"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.LanguageParser = (*TypeScriptParser)(nil)

var (
	tsImportFromRe    = regexp.MustCompile(`(?m)(?:import|export)\s+(?:type\s+)?[\s\S]*?\bfrom\s+['"]([^'"]+)['"]`)
	tsSideEffectImpRe = regexp.MustCompile(`(?m)^\s*import\s+['"]([^'"]+)['"]`)
	tsRequireRe       = regexp.MustCompile(`\brequire\(\s*['"]([^'"]+)['"]\s*\)`)
	tsDynamicImpRe    = regexp.MustCompile(`\bimport\(\s*['"]([^'"]+)['"]\s*\)`)

	tsFuncDeclRe  = regexp.MustCompile(`^\s*(export\s+(?:default\s+)?)?(?:async\s+)?function\s+([A-Za-z_$][\w$]*)\s*(\([^)]*\))`)
	tsClassDeclRe = regexp.MustCompile(`^\s*(export\s+(?:default\s+)?)?(?:abstract\s+)?class\s+([A-Za-z_$][\w$]*)`)
	tsIfaceDeclRe = regexp.MustCompile(`^\s*(export\s+)?interface\s+([A-Za-z_$][\w$]*)`)
	tsTypeDeclRe  = regexp.MustCompile(`^\s*(export\s+)?type\s+([A-Za-z_$][\w$]*)\s*(?:<[^>]*>)?\s*=`)
	tsArrowDeclRe = regexp.MustCompile(`^\s*(export\s+)?const\s+([A-Za-z_$][\w$]*)\s*(?::[^=]+)?=\s*(?:async\s*)?(\([^)]*\)|[A-Za-z_$][\w$]*)\s*(?::[^=]+)?=>`)
	tsControlRe   = regexp.MustCompile(`\b(if|else\s+if|for|while|switch|try|catch)\b`)
)

// TypeScriptParser extracts imports, symbols, nesting, and legacy markers from TS/JS files.
type TypeScriptParser struct{}

// NewTypeScriptParser constructs a TypeScriptParser.
func NewTypeScriptParser() *TypeScriptParser {
	return &TypeScriptParser{}
}

// Supports returns true for TypeScript and JavaScript extensions.
func (p *TypeScriptParser) Supports(relPath string) bool {
	switch strings.ToLower(path.Ext(relPath)) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return true
	default:
		return false
	}
}

// Language returns "TypeScript" or "JavaScript" based on the default parser label.
func (p *TypeScriptParser) Language() string {
	return "TypeScript"
}

// Parse extracts imports, top-level/exported declarations, nesting depth, and legacy markers.
func (p *TypeScriptParser) Parse(relPath string, content []byte) (ports.ParsedFile, error) {
	lang := "TypeScript"
	switch strings.ToLower(path.Ext(relPath)) {
	case ".js", ".jsx", ".mjs", ".cjs":
		lang = "JavaScript"
	}

	text := string(content)
	result := ports.ParsedFile{
		Language: lang,
		Lines:    countLines(content),
		Imports:  extractTSImports(text),
	}

	lines := strings.Split(text, "\n")
	inBlockComment := false
	braceDepth := 0

	type pendingBlock struct {
		symIdx    int
		baseDepth int
	}
	var openBlocks []pendingBlock

	for i, rawLine := range lines {
		lineNum := i + 1
		line := strings.TrimSuffix(rawLine, "\r")

		codePart, commentPart, nextBlock := splitTSLineComment(line, inBlockComment)
		inBlockComment = nextBlock

		if commentPart != "" {
			result.Markers = append(result.Markers, scanCommentForMarkers(lineNum, commentPart)...)
		}

		trimmed := strings.TrimSpace(codePart)
		if trimmed != "" && braceDepth == 0 {
			if sym, hasBody, ok := matchTSSymbol(trimmed, lineNum); ok {
				result.Symbols = append(result.Symbols, sym)
				if hasBody {
					openBlocks = append(openBlocks, pendingBlock{
						symIdx:    len(result.Symbols) - 1,
						baseDepth: braceDepth,
					})
				}
			}
		}

		openBraces, closeBraces := countCodeBraces(codePart)
		if tsControlRe.MatchString(codePart) && openBraces > 0 {
			controlDepth := braceDepth + openBraces
			if controlDepth > result.MaxNesting {
				result.MaxNesting = controlDepth
			}
		}

		braceDepth += openBraces - closeBraces
		if braceDepth < 0 {
			braceDepth = 0
		}

		// Close any symbol blocks whose brace depth returned to their starting depth.
		remaining := openBlocks[:0]
		for _, blk := range openBlocks {
			if braceDepth <= blk.baseDepth {
				result.Symbols[blk.symIdx].EndLine = lineNum
			} else {
				remaining = append(remaining, blk)
			}
		}
		openBlocks = remaining
	}

	result.Markers = mergeMarkersByLine(result.Markers, scanCodeDangerPatterns(content))
	return result, nil
}

func extractTSImports(text string) []string {
	seen := make(map[string]bool)
	var imports []string
	add := func(imp string) {
		imp = strings.TrimSpace(imp)
		if imp != "" && !seen[imp] {
			seen[imp] = true
			imports = append(imports, imp)
		}
	}

	for _, re := range []*regexp.Regexp{tsImportFromRe, tsSideEffectImpRe, tsRequireRe, tsDynamicImpRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if len(m) > 1 {
				add(m[1])
			}
		}
	}
	return imports
}

func matchTSSymbol(line string, lineNum int) (domain.Symbol, bool, bool) {
	if m := tsFuncDeclRe.FindStringSubmatch(line); len(m) > 2 {
		return domain.Symbol{
			Name:      m[2],
			Kind:      domain.SymbolKindFunc,
			Signature: "function " + m[2] + m[3],
			Line:      lineNum,
			Exported:  strings.TrimSpace(m[1]) != "",
		}, strings.Contains(line, "{"), true
	}
	if m := tsClassDeclRe.FindStringSubmatch(line); len(m) > 2 {
		return domain.Symbol{
			Name:      m[2],
			Kind:      domain.SymbolKindClass,
			Signature: "class " + m[2],
			Line:      lineNum,
			Exported:  strings.TrimSpace(m[1]) != "",
		}, strings.Contains(line, "{"), true
	}
	if m := tsIfaceDeclRe.FindStringSubmatch(line); len(m) > 2 {
		return domain.Symbol{
			Name:      m[2],
			Kind:      domain.SymbolKindInterface,
			Signature: "interface " + m[2],
			Line:      lineNum,
			Exported:  strings.TrimSpace(m[1]) != "",
		}, strings.Contains(line, "{"), true
	}
	if m := tsTypeDeclRe.FindStringSubmatch(line); len(m) > 2 {
		return domain.Symbol{
			Name:      m[2],
			Kind:      domain.SymbolKindType,
			Signature: "type " + m[2],
			Line:      lineNum,
			Exported:  strings.TrimSpace(m[1]) != "",
		}, strings.Contains(line, "{"), true
	}
	if m := tsArrowDeclRe.FindStringSubmatch(line); len(m) > 3 {
		return domain.Symbol{
			Name:      m[2],
			Kind:      domain.SymbolKindFunc,
			Signature: "const " + m[2] + " = " + m[3] + " =>",
			Line:      lineNum,
			Exported:  strings.TrimSpace(m[1]) != "",
		}, strings.Contains(line, "{"), true
	}
	return domain.Symbol{}, false, false
}

func splitTSLineComment(line string, inBlock bool) (code string, comment string, nextInBlock bool) {
	var codeBuf, commentBuf strings.Builder
	inSingle := false
	inDouble := false
	inBacktick := false
	escaped := false

	for i := 0; i < len(line); i++ {
		ch := line[i]
		if inBlock {
			commentBuf.WriteByte(ch)
			if ch == '*' && i+1 < len(line) && line[i+1] == '/' {
				commentBuf.WriteByte('/')
				i++
				inBlock = false
			}
			continue
		}

		if escaped {
			codeBuf.WriteByte(ch)
			escaped = false
			continue
		}

		if inSingle || inDouble || inBacktick {
			codeBuf.WriteByte(ch)
			if ch == '\\' {
				escaped = true
				continue
			}
			if inSingle && ch == '\'' {
				inSingle = false
			} else if inDouble && ch == '"' {
				inDouble = false
			} else if inBacktick && ch == '`' {
				inBacktick = false
			}
			continue
		}

		if ch == '/' && i+1 < len(line) {
			next := line[i+1]
			if next == '/' {
				commentBuf.WriteString(line[i:])
				break
			}
			if next == '*' {
				commentBuf.WriteString("/*")
				i++
				inBlock = true
				continue
			}
		}

		if ch == '\'' {
			inSingle = true
		} else if ch == '"' {
			inDouble = true
		} else if ch == '`' {
			inBacktick = true
		}
		codeBuf.WriteByte(ch)
	}

	return codeBuf.String(), commentBuf.String(), inBlock
}

func countCodeBraces(code string) (open int, close int) {
	inSingle := false
	inDouble := false
	inBacktick := false
	escaped := false

	for i := 0; i < len(code); i++ {
		ch := code[i]
		if escaped {
			escaped = false
			continue
		}
		if inSingle || inDouble || inBacktick {
			if ch == '\\' {
				escaped = true
				continue
			}
			if inSingle && ch == '\'' {
				inSingle = false
			} else if inDouble && ch == '"' {
				inDouble = false
			} else if inBacktick && ch == '`' {
				inBacktick = false
			}
			continue
		}
		switch ch {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '`':
			inBacktick = true
		case '{':
			open++
		case '}':
			close++
		}
	}
	return open, close
}
