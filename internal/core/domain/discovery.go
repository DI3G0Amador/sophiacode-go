package domain

import "time"

// AIConfig stores non-secret provider metadata for the repository.
// API keys are intentionally omitted so secrets are never written to disk.
type AIConfig struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
	BaseURL  string `json:"baseUrl,omitempty"`
}

// QAEntry records an architectural alignment question and its confirmed answer.
type QAEntry struct {
	Question string    `json:"question"`
	Answer   string    `json:"answer"`
	AskedAt  time.Time `json:"askedAt"`
}

// ProjectConfig stores repository-level SophiaCode configuration in .sophiacode/config.json.
type ProjectConfig struct {
	SchemaVersion   string    `json:"schemaVersion"`
	ProjectName     string    `json:"projectName"`
	Lang            string    `json:"lang,omitempty"`
	Purpose         string    `json:"purpose"`
	OutOfScope      string    `json:"outOfScope,omitempty"`
	AI              AIConfig  `json:"ai"`
	ActiveHarnesses []string  `json:"activeHarnesses,omitempty"`
	AlignmentQA     []QAEntry `json:"alignmentQA,omitempty"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// GapQuestion represents an architectural or business-context gap question for the user.
type GapQuestion struct {
	ID            string `json:"id"`
	Question      string `json:"question"`
	DefaultAnswer string `json:"defaultAnswer,omitempty"`
}

// HotspotPrompt pairs a detected hotspot with its index in RepoGraph.Hotspots.
type HotspotPrompt struct {
	Index   int
	Hotspot Hotspot
}

// InterviewPlan contains the detected purpose, gap questions, and pending hotspots to review.
type InterviewPlan struct {
	DetectedPurpose  string
	UsedAI           bool
	AIWarning        string
	GapQuestions     []GapQuestion
	HotspotsToReview []HotspotPrompt
}

// HotspotDecision records how the user classified a specific hotspot during discovery.
type HotspotDecision struct {
	HotspotIndex int
	Status       HotspotStatus
	UserNote     string
}

// InterviewAnswers captures the user's responses from the discovery interview.
type InterviewAnswers struct {
	Purpose          string
	OutOfScope       string
	GapAnswers       []QAEntry
	HotspotDecisions []HotspotDecision
}

// InitOptions configures the sophiacode init discovery and legacy-shielding flow.
type InitOptions struct {
	RootDir        string
	TokenBudget    int
	MaxHotspots    int
	Provider       string
	Model          string
	Lang           string
	Targets        []HarnessTarget
	NoSync         bool
	NoAI           bool
	NonInteractive bool
	Force          bool
}

// InitResult summarizes the artifacts and classifications produced by sophiacode init.
type InitResult struct {
	Config         *ProjectConfig
	MapResult      *MapResult
	HarnessStatus  *HarnessStatus
	UsedAI         bool
	AIWarning      string
	ProtectedCount int
	TechDebtCount  int
	PendingCount   int
	RulesWritten   []string
}
