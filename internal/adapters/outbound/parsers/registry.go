package parsers

import "github.com/DI3G0Amador/sophiacode-go/internal/core/ports"

// DefaultParsers returns the ordered list of language parsers (specific first, generic fallback last).
func DefaultParsers() []ports.LanguageParser {
	return []ports.LanguageParser{
		NewGoParser(),
		NewTypeScriptParser(),
		NewPythonParser(),
		NewGenericParser(),
	}
}
