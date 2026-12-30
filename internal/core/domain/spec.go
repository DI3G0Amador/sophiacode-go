package domain

import "time"

// SpecStatus indicates whether a spec is active or archived.
type SpecStatus string

const (
	SpecStatusActive   SpecStatus = "active"
	SpecStatusArchived SpecStatus = "archived"
)

// TaskColumn represents a Kanban board column for a SpecTask.
type TaskColumn string

const (
	ColumnBacklog    TaskColumn = "backlog"
	ColumnTodo       TaskColumn = "todo"
	ColumnInProgress TaskColumn = "in_progress"
	ColumnReview     TaskColumn = "review"
	ColumnDone       TaskColumn = "done"
)

// ValidTaskColumn reports whether col is a recognized Kanban column.
func ValidTaskColumn(col TaskColumn) bool {
	switch col {
	case ColumnBacklog, ColumnTodo, ColumnInProgress, ColumnReview, ColumnDone:
		return true
	default:
		return false
	}
}

// RiskTier classifies the review risk of a SpecTask (aligned with delivery-validation).
type RiskTier string

const (
	RiskTier0 RiskTier = "tier0"
	RiskTier1 RiskTier = "tier1"
	RiskTier2 RiskTier = "tier2"
)

// ValidRiskTier reports whether tier is empty or a recognized Review Tiering value.
func ValidRiskTier(tier RiskTier) bool {
	switch tier {
	case "", RiskTier0, RiskTier1, RiskTier2:
		return true
	default:
		return false
	}
}

// Subtask represents a granular checklist item inside a SpecTask.
type Subtask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// SpecTask represents a vertically sliced task card on the Kanban board.
type SpecTask struct {
	ID                string     `json:"id"`
	Title             string     `json:"title"`
	Description       string     `json:"description,omitempty"`
	Column            TaskColumn `json:"column"`
	Priority          string     `json:"priority,omitempty"`
	RiskTier          RiskTier   `json:"riskTier,omitempty"`
	TargetFiles       []string   `json:"targetFiles,omitempty"`
	PreservationNotes []string   `json:"preservationNotes,omitempty"`
	Subtasks          []Subtask  `json:"subtasks,omitempty"`
}

// SpecBoard represents a feature specification along with its editable Kanban tasks.
type SpecBoard struct {
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Status      SpecStatus `json:"status"`
	SpecContent string     `json:"specContent"`
	Tasks       []SpecTask `json:"tasks"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// SpecSummary provides lightweight metadata for listing specs.
type SpecSummary struct {
	Slug      string     `json:"slug"`
	Title     string     `json:"title"`
	Status    SpecStatus `json:"status"`
	TaskCount int        `json:"taskCount"`
	DoneCount int        `json:"doneCount"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// TaskGenerateOptions configures Phase 5 spec/task/subtask generation.
type TaskGenerateOptions struct {
	RootDir    string   `json:"rootDir,omitempty"`
	Request    string   `json:"request"`
	Slug       string   `json:"slug,omitempty"`
	FocusTerms []string `json:"focusTerms,omitempty"`
	Provider   string   `json:"provider,omitempty"`
	Model      string   `json:"model,omitempty"`
	NoAI       bool     `json:"noAi,omitempty"`
	DryRun     bool     `json:"dryRun,omitempty"`
	Lang       string   `json:"lang,omitempty"`
}

// TaskGenerateResult holds the generated SpecBoard along with matched context and risk metadata.
type TaskGenerateResult struct {
	Board              *SpecBoard `json:"board"`
	UsedAI             bool       `json:"usedAi"`
	AIWarning          string     `json:"aiWarning,omitempty"`
	MatchedFiles       []string   `json:"matchedFiles,omitempty"`
	ProtectedHits      []string   `json:"protectedHits,omitempty"`
	Tier2ContractHits  []string   `json:"tier2ContractHits,omitempty"`
	FrontendUIReuseTip bool       `json:"frontendUiReuseTip,omitempty"`
	Saved              bool       `json:"saved"`
}

// HotspotUpdateInput updates a detected hotspot's classification and note.
type HotspotUpdateInput struct {
	Index    int           `json:"index"`
	Status   HotspotStatus `json:"status"`
	UserNote string        `json:"userNote"`
}
