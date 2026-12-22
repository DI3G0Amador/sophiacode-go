package domain

// HarnessTarget identifies a root bridge target file for an AI coding agent.
type HarnessTarget string

const (
	HarnessAgents HarnessTarget = "agents"
	HarnessClaude HarnessTarget = "claude"
	HarnessCursor HarnessTarget = "cursor"
)

// BridgeFilename maps a HarnessTarget to its repository root filename.
func BridgeFilename(target HarnessTarget) (string, bool) {
	switch target {
	case HarnessAgents:
		return "AGENTS.md", true
	case HarnessClaude:
		return "CLAUDE.md", true
	case HarnessCursor:
		return ".cursorrules", true
	default:
		return "", false
	}
}

// BridgeStatus reports whether a root bridge file exists and contains a SophiaCode managed block.
type BridgeStatus struct {
	Target          HarnessTarget `json:"target"`
	FilePath        string        `json:"filePath"`
	Exists          bool          `json:"exists"`
	Managed         bool          `json:"managed"`
	SizeBytes       int64         `json:"sizeBytes"`
	EstimatedTokens int           `json:"estimatedTokens"`
}

// RuleFile represents a modular rule document under .agents/rules/.
type RuleFile struct {
	Name            string `json:"name"`
	Path            string `json:"path"`
	SizeBytes       int64  `json:"sizeBytes"`
	EstimatedTokens int    `json:"estimatedTokens"`
	OverWarn        bool   `json:"overWarn"`
	OverLimit       bool   `json:"overLimit"`
	Content         string `json:"content,omitempty"`
}

// SkillInfo describes an installed agent skill directory under .agents/skills/.
type SkillInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
	HasSkillMD  bool   `json:"hasSkillMd"`
	SizeBytes   int64  `json:"sizeBytes"`
}

// LessonEntry captures a structured lesson for .agents/lessons.md.
type LessonEntry struct {
	Tag    string `json:"tag"`
	Cause  string `json:"cause"`
	Action string `json:"action"`
}

// MCPScope identifies whether an MCP server comes from the project or local dev environment.
type MCPScope string

const (
	MCPScopeProject     MCPScope = "project"
	MCPScopeEnvironment MCPScope = "environment"
)

// MCPServer describes a configured MCP server without exposing secret environment values.
type MCPServer struct {
	Name     string   `json:"name"`
	Command  string   `json:"command,omitempty"`
	Args     []string `json:"args,omitempty"`
	URL      string   `json:"url,omitempty"`
	EnvKeys  []string `json:"envKeys,omitempty"`
	Scope    MCPScope `json:"scope"`
	Source   string   `json:"source"`
	ReadOnly bool     `json:"readOnly"`
}

// MCPAddInput represents parameters to add or update a project-scoped MCP server in .mcp.json.
type MCPAddInput struct {
	Name    string            `json:"name"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	URL     string            `json:"url,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// ContextBudget reports always-on token/size consumption against Frontier Harness limits.
type ContextBudget struct {
	MaxFileBytes      int64    `json:"maxFileBytes"`
	WarnFileBytes     int64    `json:"warnFileBytes"`
	MaxAlwaysOnTokens int      `json:"maxAlwaysOnTokens"`
	AlwaysOnTokens    int      `json:"alwaysOnTokens"`
	Warnings          []string `json:"warnings,omitempty"`
	Violations        []string `json:"violations,omitempty"`
	WithinBudget      bool     `json:"withinBudget"`
}

// HarnessStatus aggregates the current state of bridges, rules, skills, lessons, MCPs, and context budget.
type HarnessStatus struct {
	ProjectName      string         `json:"projectName"`
	HasMap           bool           `json:"hasMap"`
	MapTokens        int            `json:"mapTokens"`
	MapSizeBytes     int64          `json:"mapSizeBytes"`
	HasLessons       bool           `json:"hasLessons"`
	LessonsTokens    int            `json:"lessonsTokens"`
	LessonsSizeBytes int64          `json:"lessonsSizeBytes"`
	Bridges          []BridgeStatus `json:"bridges"`
	Rules            []RuleFile     `json:"rules"`
	Skills           []SkillInfo    `json:"skills"`
	MCPs             []MCPServer    `json:"mcps"`
	Budget           ContextBudget  `json:"budget"`
}

// HarnessSyncOptions configures synchronization of .agents/ defaults and root bridge files.
type HarnessSyncOptions struct {
	RootDir       string
	Targets       []HarnessTarget
	EnsureLessons bool
	Lang          string
}
