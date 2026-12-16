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

// Subtask represents a granular checklist item inside a SpecTask.
type Subtask struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// SpecTask represents a vertically sliced task card on the Kanban board.
type SpecTask struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	Column      TaskColumn `json:"column"`
	Priority    string     `json:"priority,omitempty"`
	TargetFiles []string   `json:"targetFiles,omitempty"`
	Subtasks    []Subtask  `json:"subtasks,omitempty"`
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

// HotspotUpdateInput updates a detected hotspot's classification and note.
type HotspotUpdateInput struct {
	Index    int           `json:"index"`
	Status   HotspotStatus `json:"status"`
	UserNote string        `json:"userNote"`
}
