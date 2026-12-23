package harness

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

type memHarnessStore struct {
	rootFiles map[string]string
	mapMD     string
	hasMap    bool
	lessons   string
	hasLesson bool
	skills    map[string]string
}

func (m *memHarnessStore) ReadRootFile(_, filename string) (string, bool, error) {
	val, ok := m.rootFiles[filename]
	return val, ok, nil
}
func (m *memHarnessStore) WriteRootFile(_, filename, content string) error {
	if m.rootFiles == nil {
		m.rootFiles = make(map[string]string)
	}
	m.rootFiles[filename] = content
	return nil
}
func (m *memHarnessStore) ReadMap(_ string) (string, bool, error) {
	return m.mapMD, m.hasMap, nil
}
func (m *memHarnessStore) ReadLessons(_ string) (string, bool, error) {
	return m.lessons, m.hasLesson, nil
}
func (m *memHarnessStore) SaveLessons(_ string, content string) error {
	m.lessons = content
	m.hasLesson = true
	return nil
}
func (m *memHarnessStore) ListSkills(_ string) ([]domain.SkillInfo, error) {
	var out []domain.SkillInfo
	for name, content := range m.skills {
		out = append(out, domain.SkillInfo{Name: name, HasSkillMD: true, SizeBytes: int64(len(content))})
	}
	return out, nil
}
func (m *memHarnessStore) ReadSkill(_ string, name string) (string, bool, error) {
	val, ok := m.skills[name]
	return val, ok, nil
}
func (m *memHarnessStore) SaveSkill(_ string, name, skillMD string) error {
	if m.skills == nil {
		m.skills = make(map[string]string)
	}
	m.skills[name] = skillMD
	return nil
}
func (m *memHarnessStore) DeleteSkill(_ string, name string) (bool, error) {
	if _, ok := m.skills[name]; !ok {
		return false, nil
	}
	delete(m.skills, name)
	return true, nil
}

type memRulesStore struct {
	files map[string]string
}

func (m *memRulesStore) SaveRule(_ string, filename, content string) error {
	if m.files == nil {
		m.files = make(map[string]string)
	}
	m.files[filename] = content
	return nil
}
func (m *memRulesStore) LoadRule(_ string, filename string) (string, error) {
	val, ok := m.files[filename]
	if !ok {
		return "", os.ErrNotExist
	}
	return val, nil
}
func (m *memRulesStore) ListRules(_ string) ([]string, error) {
	var names []string
	for k := range m.files {
		names = append(names, k)
	}
	slices.Sort(names)
	return names, nil
}
func (m *memRulesStore) DeleteRule(_ string, filename string) (bool, error) {
	if _, ok := m.files[filename]; !ok {
		return false, nil
	}
	delete(m.files, filename)
	return true, nil
}

type memConfigStore struct {
	cfg *domain.ProjectConfig
}

func (m *memConfigStore) SaveConfig(_ string, cfg *domain.ProjectConfig) error {
	m.cfg = cfg
	return nil
}
func (m *memConfigStore) LoadConfig(_ string) (*domain.ProjectConfig, error) {
	if m.cfg == nil {
		return nil, fmt.Errorf("missing: %w", os.ErrNotExist)
	}
	return m.cfg, nil
}

type memMCPRegistry struct {
	proj []domain.MCPServer
	env  []domain.MCPServer
}

func (m *memMCPRegistry) ListProjectMCPs(_ string) ([]domain.MCPServer, error) {
	return m.proj, nil
}
func (m *memMCPRegistry) ListEnvironmentMCPs() ([]domain.MCPServer, error) {
	return m.env, nil
}
func (m *memMCPRegistry) UpsertProjectMCP(_ string, input domain.MCPAddInput) error {
	m.proj = append(m.proj, domain.MCPServer{
		Name:    input.Name,
		Command: input.Command,
		Args:    input.Args,
		URL:     input.URL,
		Scope:   domain.MCPScopeProject,
		Source:  ".mcp.json",
	})
	return nil
}
func (m *memMCPRegistry) RemoveProjectMCP(_ string, name string) (bool, error) {
	for i, s := range m.proj {
		if s.Name == name {
			m.proj = append(m.proj[:i], m.proj[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func TestSyncIdempotentPreservesCustomContent(t *testing.T) {
	hs := &memHarnessStore{
		rootFiles: map[string]string{
			"CLAUDE.md": "# Minhas Regras Manuais\n\nNão apagar isto.\n",
		},
		mapMD:  "# MAP\n- main.go\n",
		hasMap: true,
	}
	rs := &memRulesStore{
		files: map[string]string{
			"protected-legacy.md": "# Legacy\n",
		},
	}
	cs := &memConfigStore{
		cfg: &domain.ProjectConfig{
			SchemaVersion: "1.0",
			ProjectName:   "erp-core",
			Purpose:       "ERP Core",
			AI:            domain.AIConfig{Provider: "none"},
		},
	}
	reg := &memMCPRegistry{
		env: []domain.MCPServer{{Name: "remote-mcp", URL: "https://mcp.example.com", Scope: domain.MCPScopeEnvironment, ReadOnly: true}},
	}

	svc := NewService(hs, rs, cs, reg)
	svc.now = func() time.Time { return time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC) }

	status, err := svc.Sync(domain.HarnessSyncOptions{
		RootDir:       "erp-core",
		Targets:       []domain.HarnessTarget{domain.HarnessAgents, domain.HarnessClaude},
		EnsureLessons: true,
	})
	if err != nil {
		t.Fatalf("Sync 1 failed: %v", err)
	}

	claudeMD := hs.rootFiles["CLAUDE.md"]
	if !strings.Contains(claudeMD, "# Minhas Regras Manuais") {
		t.Fatalf("custom content lost in CLAUDE.md:\n%s", claudeMD)
	}
	if strings.Count(claudeMD, ManagedStartMarker) != 1 {
		t.Fatalf("expected 1 managed block in CLAUDE.md, got:\n%s", claudeMD)
	}
	if _, ok := rs.files["workflow.md"]; !ok {
		t.Fatal("expected workflow.md rule to be created")
	}
	if _, ok := hs.skills["delivery-validation"]; !ok {
		t.Fatal("expected delivery-validation skill to be installed on sync")
	}
	if !status.HasLessons || len(status.MCPs) != 1 {
		t.Fatalf("unexpected status after sync: %+v", status)
	}
	tokensBeforeSkillEdit := status.Budget.AlwaysOnTokens

	// Edit workflow.md and delivery-validation skill manually and run Sync a second time — edits must be preserved and block not duplicated.
	rs.files["workflow.md"] = "# Custom Workflow\n"
	hs.skills["delivery-validation"] = "# Custom Delivery Validation\n" + strings.Repeat("x", 4000)
	status2, err := svc.Sync(domain.HarnessSyncOptions{
		RootDir:       "erp-core",
		EnsureLessons: true,
	})
	if err != nil {
		t.Fatalf("Sync 2 failed: %v", err)
	}
	if rs.files["workflow.md"] != "# Custom Workflow\n" {
		t.Errorf("Sync 2 overwrote user-edited workflow.md")
	}
	if !strings.HasPrefix(hs.skills["delivery-validation"], "# Custom Delivery Validation\n") {
		t.Errorf("Sync 2 overwrote user-edited delivery-validation skill")
	}
	// Skills are on-demand and must not inflate AlwaysOnTokens (only workflow.md shrunk slightly).
	if status2.Budget.AlwaysOnTokens > tokensBeforeSkillEdit {
		t.Errorf("expected on-demand skill edit not to increase AlwaysOnTokens (%d > %d)", status2.Budget.AlwaysOnTokens, tokensBeforeSkillEdit)
	}
	if strings.Count(hs.rootFiles["CLAUDE.md"], ManagedStartMarker) != 1 {
		t.Errorf("Sync 2 duplicated managed block in CLAUDE.md")
	}
	if !slices.Equal(cs.cfg.ActiveHarnesses, []string{"agents", "claude"}) {
		t.Errorf("expected ActiveHarnesses persisted, got %v", cs.cfg.ActiveHarnesses)
	}
}

func TestBudgetWarningsViolationsAndLessons(t *testing.T) {
	hs := &memHarnessStore{
		mapMD:  "# MAP\n",
		hasMap: true,
	}
	rs := &memRulesStore{
		files: map[string]string{
			"warn-rule.md":  strings.Repeat("a", int(WarnFileBytes)+100),
			"limit-rule.md": strings.Repeat("b", int(MaxFileBytes)+100),
		},
	}
	cs := &memConfigStore{}
	reg := &memMCPRegistry{}

	svc := NewService(hs, rs, cs, reg)

	if err := svc.AddLesson("demo", domain.LessonEntry{
		Tag:    "go",
		Cause:  "Race em mapa compartilhado",
		Action: "Proteger com sync.RWMutex",
	}); err != nil {
		t.Fatalf("AddLesson failed: %v", err)
	}
	if !strings.Contains(hs.lessons, "- **[GO]** Race em mapa compartilhado -> Proteger com sync.RWMutex") {
		t.Fatalf("unexpected lessons.md content:\n%s", hs.lessons)
	}

	status, err := svc.Status("demo")
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	if status.Budget.WithinBudget {
		t.Fatal("expected WithinBudget=false when >24KB rule exists")
	}
	if len(status.Budget.Warnings) != 1 || len(status.Budget.Violations) != 1 {
		t.Fatalf("expected 1 warning and 1 violation, got warnings=%v violations=%v",
			status.Budget.Warnings, status.Budget.Violations)
	}
}

func TestRuleSkillLessonsAndConfigCRUD(t *testing.T) {
	hs := &memHarnessStore{}
	rs := &memRulesStore{}
	cs := &memConfigStore{}
	svc := NewService(hs, rs, cs, &memMCPRegistry{})

	if err := svc.SaveRule("demo", "custom.md", "# Custom Rule\n"); err != nil {
		t.Fatalf("SaveRule failed: %v", err)
	}
	rule, err := svc.GetRule("demo", "custom.md")
	if err != nil || rule.Content != "# Custom Rule\n" {
		t.Fatalf("GetRule mismatch: %+v err=%v", rule, err)
	}
	if deleted, err := svc.DeleteRule("demo", "custom.md"); err != nil || !deleted {
		t.Fatalf("DeleteRule failed: (%v, %v)", deleted, err)
	}

	if err := svc.SaveSkill("demo", "go-tdd", "# Go TDD\n"); err != nil {
		t.Fatalf("SaveSkill failed: %v", err)
	}
	content, info, found, err := svc.GetSkill("demo", "go-tdd")
	if err != nil || !found || content != "# Go TDD\n" || info.Name != "go-tdd" {
		t.Fatalf("GetSkill mismatch: found=%v info=%+v err=%v", found, info, err)
	}
	if deleted, err := svc.DeleteSkill("demo", "go-tdd"); err != nil || !deleted {
		t.Fatalf("DeleteSkill failed: (%v, %v)", deleted, err)
	}

	if err := svc.SaveLessons("demo", "# Lessons\n- **[UI]** A -> B\n"); err != nil {
		t.Fatalf("SaveLessons failed: %v", err)
	}
	lessText, exists, _, _, err := svc.GetLessons("demo")
	if err != nil || !exists || !strings.Contains(lessText, "[UI]") {
		t.Fatalf("GetLessons failed: exists=%v err=%v", exists, err)
	}

	updatedCfg, err := svc.UpdateConfig("demo", domain.ProjectConfig{
		Purpose:    "API Gateway",
		OutOfScope: "Frontend",
	})
	if err != nil || updatedCfg.Purpose != "API Gateway" {
		t.Fatalf("UpdateConfig failed: %+v err=%v", updatedCfg, err)
	}
	gotCfg, err := svc.GetConfig("demo")
	if err != nil || gotCfg.OutOfScope != "Frontend" {
		t.Fatalf("GetConfig failed: %+v err=%v", gotCfg, err)
	}
}

func TestTemplatesEnglishDefaultAndPortugueseMode(t *testing.T) {
	enCfg := &domain.ProjectConfig{ProjectName: "demo-en", Lang: "en", Purpose: "CLI Tool"}
	enBridge := RenderBridgeBlock(domain.HarnessAgents, enCfg, []string{"workflow.md"})
	if !strings.Contains(enBridge, "Mandatory Reading Order") {
		t.Errorf("expected English bridge block, got:\n%s", enBridge)
	}
	if !strings.Contains(DefaultLessonsTemplate("demo-en"), "Lessons Learned") {
		t.Errorf("expected English lessons template")
	}
	if !strings.Contains(DefaultWorkflowRuleTemplate("demo-en"), "Operational Workflow") {
		t.Errorf("expected English workflow template")
	}

	ptCfg := &domain.ProjectConfig{ProjectName: "demo-pt", Lang: "pt", Purpose: "Ferramenta CLI"}
	ptBridge := RenderBridgeBlock(domain.HarnessAgents, ptCfg, []string{"workflow.md"})
	if !strings.Contains(ptBridge, "Ordem Obrigatória de Leitura") {
		t.Errorf("expected Portuguese bridge block, got:\n%s", ptBridge)
	}
	if !strings.Contains(DefaultLessonsTemplateWithLang("demo-pt", domain.LangPT), "Lições Aprendidas") {
		t.Errorf("expected Portuguese lessons template")
	}
	if !strings.Contains(DefaultWorkflowRuleTemplateWithLang("demo-pt", domain.LangPT), "Fluxo Operacional") {
		t.Errorf("expected Portuguese workflow template")
	}
}
