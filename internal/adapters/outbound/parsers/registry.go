package parsers

import (
	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

// DefaultParsers returns the ordered list of built-in language parsers (specific first, generic fallback last).
func DefaultParsers() []ports.LanguageParser {
	return DefaultParsersWithBlueprints(nil)
}

// DefaultParsersWithBlueprints returns built-in parsers plus a lazy BlueprintParser for community language JSONs.
func DefaultParsersWithBlueprints(bps []domain.LanguageBlueprint) []ports.LanguageParser {
	out := []ports.LanguageParser{
		NewGoParser(),
		NewTypeScriptParser(),
		NewPythonParser(),
	}
	if len(bps) > 0 {
		out = append(out, NewBlueprintParser(bps))
	}
	out = append(out, NewGenericParser())
	return out
}
