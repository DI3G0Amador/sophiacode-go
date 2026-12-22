package parsers

import (
	"bytes"
	"go/ast"
	goparser "go/parser"
	"go/printer"
	"go/token"
	"path"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.LanguageParser = (*GoParser)(nil)

// GoParser parses Go source files using the standard library go/ast package.
type GoParser struct{}

// NewGoParser constructs a GoParser.
func NewGoParser() *GoParser {
	return &GoParser{}
}

// Supports returns true for .go files.
func (p *GoParser) Supports(relPath string) bool {
	return strings.EqualFold(path.Ext(relPath), ".go")
}

// Language returns "Go".
func (p *GoParser) Language() string {
	return "Go"
}

// Parse extracts imports, functions, methods, types, calls, nesting, and legacy markers.
func (p *GoParser) Parse(relPath string, content []byte) (ports.ParsedFile, error) {
	result := ports.ParsedFile{
		Language: p.Language(),
		Lines:    countLines(content),
	}

	fset := token.NewFileSet()
	file, err := goparser.ParseFile(fset, relPath, content, goparser.ParseComments)
	if err != nil {
		// Graceful fallback on syntax errors so a broken file does not abort mapping.
		result.Markers = scanLinesForMarkers(content)
		result.Markers = mergeMarkersByLine(result.Markers, scanCodeDangerPatterns(content))
		return result, nil
	}

	seenImports := make(map[string]bool)
	for _, imp := range file.Imports {
		val := strings.Trim(imp.Path.Value, `"`)
		if val != "" && !seenImports[val] {
			seenImports[val] = true
			result.Imports = append(result.Imports, val)
		}
	}

	for _, cg := range file.Comments {
		for _, c := range cg.List {
			line := fset.Position(c.Pos()).Line
			result.Markers = append(result.Markers, scanCommentForMarkers(line, c.Text)...)
		}
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			sym := parseGoFunc(fset, d)
			result.Symbols = append(result.Symbols, sym)
			if d.Body != nil {
				depth := maxGoNesting(d.Body, 0)
				if depth > result.MaxNesting {
					result.MaxNesting = depth
				}
			}
		case *ast.GenDecl:
			if d.Tok == token.TYPE {
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					kind := domain.SymbolKindType
					if _, isIface := ts.Type.(*ast.InterfaceType); isIface {
						kind = domain.SymbolKindInterface
					}
					result.Symbols = append(result.Symbols, domain.Symbol{
						Name:     ts.Name.Name,
						Kind:     kind,
						Line:     fset.Position(ts.Pos()).Line,
						EndLine:  fset.Position(ts.End()).Line,
						Exported: ast.IsExported(ts.Name.Name),
					})
				}
			}
		}
	}

	result.Markers = mergeMarkersByLine(result.Markers, scanCodeDangerPatterns(content))
	return result, nil
}

func parseGoFunc(fset *token.FileSet, fn *ast.FuncDecl) domain.Symbol {
	kind := domain.SymbolKindFunc
	name := fn.Name.Name
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		kind = domain.SymbolKindMethod
		recvType := formatNode(fset, fn.Recv.List[0].Type)
		if recvType != "" {
			name = strings.TrimPrefix(recvType, "*") + "." + fn.Name.Name
		}
	}

	// Render signature without body.
	sigDecl := &ast.FuncDecl{
		Recv: fn.Recv,
		Name: fn.Name,
		Type: fn.Type,
	}
	sig := formatNode(fset, sigDecl)

	return domain.Symbol{
		Name:      name,
		Kind:      kind,
		Signature: sig,
		Line:      fset.Position(fn.Pos()).Line,
		EndLine:   fset.Position(fn.End()).Line,
		Exported:  ast.IsExported(fn.Name.Name),
		Calls:     extractGoCalls(fn.Body),
	}
}

func formatNode(fset *token.FileSet, node any) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, node); err != nil {
		return ""
	}
	return strings.Join(strings.Fields(buf.String()), " ")
}

func extractGoCalls(body *ast.BlockStmt) []string {
	if body == nil {
		return nil
	}
	seen := make(map[string]bool)
	var calls []string
	ast.Inspect(body, func(n ast.Node) bool {
		ce, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		var callName string
		switch fun := ce.Fun.(type) {
		case *ast.Ident:
			callName = fun.Name
		case *ast.SelectorExpr:
			if ident, ok := fun.X.(*ast.Ident); ok {
				callName = ident.Name + "." + fun.Sel.Name
			} else {
				callName = fun.Sel.Name
			}
		}
		if callName != "" && !seen[callName] {
			seen[callName] = true
			calls = append(calls, callName)
		}
		return true
	})
	return calls
}

func maxGoNesting(node ast.Node, current int) int {
	if node == nil {
		return current
	}
	maxDepth := current
	ast.Inspect(node, func(n ast.Node) bool {
		if n == nil || n == node {
			return true
		}
		switch stmt := n.(type) {
		case *ast.IfStmt:
			d := maxGoNesting(stmt.Body, current+1)
			if d > maxDepth {
				maxDepth = d
			}
			if stmt.Else != nil {
				ed := maxGoNesting(stmt.Else, current+1)
				if ed > maxDepth {
					maxDepth = ed
				}
			}
			return false
		case *ast.ForStmt:
			d := maxGoNesting(stmt.Body, current+1)
			if d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.RangeStmt:
			d := maxGoNesting(stmt.Body, current+1)
			if d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.SwitchStmt:
			d := maxGoNesting(stmt.Body, current+1)
			if d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.TypeSwitchStmt:
			d := maxGoNesting(stmt.Body, current+1)
			if d > maxDepth {
				maxDepth = d
			}
			return false
		case *ast.SelectStmt:
			d := maxGoNesting(stmt.Body, current+1)
			if d > maxDepth {
				maxDepth = d
			}
			return false
		}
		return true
	})
	return maxDepth
}
