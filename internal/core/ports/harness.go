package ports

import "github.com/DI3G0Amador/sophiacode-go/internal/core/domain"

// HarnessStore manages root bridge files, .agents/MAP.md, lessons.md, and skills/.
type HarnessStore interface {
	ReadRootFile(rootDir, filename string) (content string, exists bool, err error)
	WriteRootFile(rootDir, filename, content string) error
	ReadMap(rootDir string) (content string, exists bool, err error)
	ReadLessons(rootDir string) (content string, exists bool, err error)
	SaveLessons(rootDir, content string) error
	ListSkills(rootDir string) ([]domain.SkillInfo, error)
	ReadSkill(rootDir, name string) (content string, exists bool, err error)
	SaveSkill(rootDir, name, skillMD string) error
	DeleteSkill(rootDir, name string) (bool, error)
}

// MCPRegistry discovers project and environment MCP servers and updates project .mcp.json.
type MCPRegistry interface {
	ListProjectMCPs(rootDir string) ([]domain.MCPServer, error)
	ListEnvironmentMCPs() ([]domain.MCPServer, error)
	UpsertProjectMCP(rootDir string, input domain.MCPAddInput) error
	RemoveProjectMCP(rootDir, name string) (bool, error)
}
