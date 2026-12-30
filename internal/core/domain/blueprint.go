package domain

// BlueprintSymbolRule declares a RE2 pattern that extracts a top-level symbol name in group 1.
type BlueprintSymbolRule struct {
	Kind    SymbolKind `json:"kind"`
	Pattern string     `json:"pattern"`
}

// BlueprintDangerPattern declares a stack-specific pitfall or destructive pattern.
type BlueprintDangerPattern struct {
	Code            string          `json:"code"`
	Pattern         string          `json:"pattern"`
	Severity        HotspotSeverity `json:"severity"`
	Message         string          `json:"message"`
	MessagePT       string          `json:"messagePt,omitempty"`
	IgnoreInTests   bool            `json:"ignoreInTests,omitempty"`
	ExampleMatch    string          `json:"exampleMatch"`
	ExampleNonMatch string          `json:"exampleNonMatch"`
}

// LanguageBlueprint declaratively describes language/framework detection, pitfalls, and standards.
type LanguageBlueprint struct {
	SchemaVersion     string                   `json:"schemaVersion"`
	ID                string                   `json:"id"`
	Name              string                   `json:"name"`
	Language          string                   `json:"language"`
	Extensions        []string                 `json:"extensions"`
	DetectFiles       []string                 `json:"detectFiles,omitempty"`
	Entrypoints       []string                 `json:"entrypoints,omitempty"`
	TestPatterns      []string                 `json:"testPatterns,omitempty"`
	ImportPatterns    []string                 `json:"importPatterns,omitempty"`
	SymbolRules       []BlueprintSymbolRule    `json:"symbolRules,omitempty"`
	ContractSurfaces  []string                 `json:"contractSurfaces,omitempty"`
	DangerPatterns    []BlueprintDangerPattern `json:"dangerPatterns,omitempty"`
	PreservationRules []string                 `json:"preservationRules,omitempty"`
}
