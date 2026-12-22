package domain

import "time"

// NodeKind classifies a repository file into code, test, config, or doc.
type NodeKind string

const (
	NodeKindCode   NodeKind = "code"
	NodeKindTest   NodeKind = "test"
	NodeKindConfig NodeKind = "config"
	NodeKindDoc    NodeKind = "doc"
)

// SymbolKind classifies a parsed declaration inside a source file.
type SymbolKind string

const (
	SymbolKindFunc      SymbolKind = "func"
	SymbolKindMethod    SymbolKind = "method"
	SymbolKindType      SymbolKind = "type"
	SymbolKindInterface SymbolKind = "interface"
	SymbolKindClass     SymbolKind = "class"
	SymbolKindConst     SymbolKind = "const"
)

// HotspotSeverity indicates how urgent a detected code/legacy hotspot is.
type HotspotSeverity string

const (
	SeverityLow    HotspotSeverity = "low"
	SeverityMedium HotspotSeverity = "medium"
	SeverityHigh   HotspotSeverity = "high"
)

// HotspotStatus tracks how the user or discovery interview classified a hotspot.
type HotspotStatus string

const (
	HotspotPendingReview         HotspotStatus = "pending_review"
	HotspotProtectedBusinessRule HotspotStatus = "protected_business_rule"
	HotspotTechDebt              HotspotStatus = "tech_debt"
	HotspotIgnored               HotspotStatus = "ignored"
)

// Symbol represents a function, method, type, interface, class, or exported constant.
type Symbol struct {
	Name      string     `json:"name"`
	Kind      SymbolKind `json:"kind"`
	Signature string     `json:"signature,omitempty"`
	Line      int        `json:"line"`
	EndLine   int        `json:"endLine,omitempty"`
	Exported  bool       `json:"exported"`
	Calls     []string   `json:"calls,omitempty"`
}

// Hotspot represents a potential legacy, complex, or high-coupling spot requiring review.
type Hotspot struct {
	FilePath string          `json:"filePath"`
	Symbol   string          `json:"symbol,omitempty"`
	Line     int             `json:"line,omitempty"`
	Reason   string          `json:"reason"`
	Code     string          `json:"code"`
	Severity HotspotSeverity `json:"severity"`
	Status   HotspotStatus   `json:"status"`
	UserNote string          `json:"userNote,omitempty"`
}

// FileNode represents a mapped repository file with extracted symbols and PageRank score.
type FileNode struct {
	Path            string   `json:"path"`
	Language        string   `json:"language"`
	Kind            NodeKind `json:"kind"`
	SizeBytes       int64    `json:"sizeBytes"`
	Lines           int      `json:"lines"`
	Imports         []string `json:"imports,omitempty"`
	InternalDeps    []string `json:"internalDeps,omitempty"`
	Symbols         []Symbol `json:"symbols,omitempty"`
	Rank            float64  `json:"rank"`
	Tags            []string `json:"tags,omitempty"`
	EstimatedTokens int      `json:"estimatedTokens"`
}

// Edge represents a directed dependency between two repository files.
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

// RepoGraph is the complete structural model of a repository persisted in .sophiacode/graph.json.
type RepoGraph struct {
	SchemaVersion string               `json:"schemaVersion"`
	RootName      string               `json:"rootName"`
	GeneratedAt   time.Time            `json:"generatedAt"`
	DetectedStack []string             `json:"detectedStack,omitempty"`
	TotalFiles    int                  `json:"totalFiles"`
	Nodes         map[string]*FileNode `json:"nodes"`
	Edges         []Edge               `json:"edges,omitempty"`
	Hotspots      []Hotspot            `json:"hotspots,omitempty"`
}

// MapOptions configures a repository mapping execution.
type MapOptions struct {
	RootDir      string
	TokenBudget  int
	FocusTerms   []string
	IncludeTests bool
	WriteOutputs bool
	Lang         string
}

// MapResult holds the computed graph and token-budgeted markdown map.
type MapResult struct {
	Graph           *RepoGraph
	MarkdownMap     string
	EstimatedTokens int
	IncludedFiles   int
	OmittedFiles    int
}
