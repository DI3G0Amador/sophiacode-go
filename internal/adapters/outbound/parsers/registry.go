package parsers

import "sophiacode/internal/core/ports"

// DefaultParsers returns the ordered list of language parsers (specific first, generic fallback last).
func DefaultParsers() []ports.LanguageParser {
	return []ports.LanguageParser{
		NewGoParser(),
		NewTypeScriptParser(),
		NewGenericParser(),
	}
}
