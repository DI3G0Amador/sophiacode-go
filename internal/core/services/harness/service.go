package harness

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/mapper"
)

const (
	WarnFileBytes     int64 = 18 * 1024
	MaxFileBytes      int64 = 24 * 1024
	MaxAlwaysOnTokens int   = 20000
)

var defaultTargets = []domain.HarnessTarget{
	domain.HarnessAgents,
	domain.HarnessClaude,
	domain.HarnessCursor,
}

// Service manages .agents/ structure, idempotent root bridges, lessons, MCP registry, and context budget.
type Service struct {
	harnessStore ports.HarnessStore
	rulesStore   ports.RulesStore
	configStore  ports.ConfigStore
	mcpRegistry  ports.MCPRegistry
	now          func() time.Time
}

// NewService constructs a Harness Service with injected outbound ports.
func NewService(
	harnessStore ports.HarnessStore,
	rulesStore ports.RulesStore,
	configStore ports.ConfigStore,
	mcpRegistry ports.MCPRegistry,
) *Service {
	return &Service{
		harnessStore: harnessStore,
		rulesStore:   rulesStore,
		configStore:  configStore,
		mcpRegistry:  mcpRegistry,
		now:          time.Now,
	}
}

// Sync initializes missing .agents/ defaults and upserts idempotent SophiaCode blocks into root bridge files.
func (s *Service) Sync(opts domain.HarnessSyncOptions) (*domain.HarnessStatus, error) {
	if strings.TrimSpace(opts.RootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}

	cfg, err := s.loadOrDefaultConfig(opts.RootDir)
	if err != nil {
		return nil, err
	}

	lang := domain.LangEN
	if strings.TrimSpace(opts.Lang) != "" {
		lang = domain.NormalizeLang(opts.Lang)
		cfg.Lang = string(lang)
	} else if strings.TrimSpace(cfg.Lang) != "" {
		lang = domain.NormalizeLang(cfg.Lang)
	}

	targets, err := resolveTargets(opts.Targets, cfg.ActiveHarnesses)
	if err != nil {
		return nil, err
	}

	if opts.EnsureLessons {
		if _, exists, err := s.harnessStore.ReadLessons(opts.RootDir); err != nil {
			return nil, fmt.Errorf("check lessons.md: %w", err)
		} else if !exists {
			if err := s.harnessStore.SaveLessons(opts.RootDir, DefaultLessonsTemplateWithLang(cfg.ProjectName, lang)); err != nil {
				return nil, fmt.Errorf("create lessons.md: %w", err)
			}
		}
	}

	if s.rulesStore != nil {
		existingRules, err := s.rulesStore.ListRules(opts.RootDir)
		if err != nil {
			return nil, fmt.Errorf("list rules: %w", err)
		}
		if !slices.Contains(existingRules, "workflow.md") {
			if err := s.rulesStore.SaveRule(opts.RootDir, "workflow.md", DefaultWorkflowRuleTemplateWithLang(cfg.ProjectName, lang)); err != nil {
				return nil, fmt.Errorf("create workflow.md: %w", err)
			}
		}
	}

	if _, exists, err := s.harnessStore.ReadSkill(opts.RootDir, "delivery-validation"); err != nil {
		return nil, fmt.Errorf("check delivery-validation skill: %w", err)
	} else if !exists {
		if err := s.harnessStore.SaveSkill(opts.RootDir, "delivery-validation", DefaultDeliveryValidationSkillTemplate()); err != nil {
			return nil, fmt.Errorf("create delivery-validation skill: %w", err)
		}
	}

	var ruleFiles []string
	if s.rulesStore != nil {
		ruleFiles, err = s.rulesStore.ListRules(opts.RootDir)
		if err != nil {
			return nil, fmt.Errorf("list rules for bridge: %w", err)
		}
	}

	for _, target := range targets {
		filename, _ := domain.BridgeFilename(target)
		existing, _, err := s.harnessStore.ReadRootFile(opts.RootDir, filename)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", filename, err)
		}
		block := RenderBridgeBlock(target, cfg, ruleFiles)
		updated := UpsertManagedBlock(existing, block)
		if err := s.harnessStore.WriteRootFile(opts.RootDir, filename, updated); err != nil {
			return nil, fmt.Errorf("write %s: %w", filename, err)
		}
	}

	if s.configStore != nil {
		harnesses := make([]string, 0, len(targets))
		for _, t := range targets {
			harnesses = append(harnesses, string(t))
		}
		cfg.ActiveHarnesses = harnesses
		cfg.UpdatedAt = s.now().UTC()
		if err := s.configStore.SaveConfig(opts.RootDir, cfg); err != nil {
			return nil, fmt.Errorf("save config: %w", err)
		}
	}

	return s.Status(opts.RootDir)
}

// Status computes the full state of bridges, rules, skills, lessons, MCPs, and always-on context budget.
func (s *Service) Status(rootDir string) (*domain.HarnessStatus, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}

	cfg, err := s.loadOrDefaultConfig(rootDir)
	if err != nil {
		return nil, err
	}

	status := &domain.HarnessStatus{
		ProjectName: cfg.ProjectName,
		Budget: domain.ContextBudget{
			MaxFileBytes:      MaxFileBytes,
			WarnFileBytes:     WarnFileBytes,
			MaxAlwaysOnTokens: MaxAlwaysOnTokens,
		},
	}

	mapContent, hasMap, err := s.harnessStore.ReadMap(rootDir)
	if err != nil {
		return nil, fmt.Errorf("read MAP.md: %w", err)
	}
	status.HasMap = hasMap
	status.MapSizeBytes = int64(len(mapContent))
	status.MapTokens = mapper.EstimateTokens(mapContent)

	lessonsContent, hasLessons, err := s.harnessStore.ReadLessons(rootDir)
	if err != nil {
		return nil, fmt.Errorf("read lessons.md: %w", err)
	}
	status.HasLessons = hasLessons
	status.LessonsSizeBytes = int64(len(lessonsContent))
	status.LessonsTokens = mapper.EstimateTokens(lessonsContent)

	alwaysOnTokens := status.MapTokens + status.LessonsTokens
	checkFileBudget(&status.Budget, ".agents/MAP.md", status.MapSizeBytes)
	checkFileBudget(&status.Budget, ".agents/lessons.md", status.LessonsSizeBytes)

	maxBridgeTokens := 0
	for _, target := range defaultTargets {
		filename, _ := domain.BridgeFilename(target)
		content, exists, err := s.harnessStore.ReadRootFile(rootDir, filename)
		if err != nil {
			return nil, fmt.Errorf("read bridge %s: %w", filename, err)
		}
		sizeBytes := int64(len(content))
		tokens := mapper.EstimateTokens(content)
		managed := exists && HasManagedBlock(content)
		status.Bridges = append(status.Bridges, domain.BridgeStatus{
			Target:          target,
			FilePath:        filename,
			Exists:          exists,
			Managed:         managed,
			SizeBytes:       sizeBytes,
			EstimatedTokens: tokens,
		})
		if exists {
			checkFileBudget(&status.Budget, filename, sizeBytes)
			if tokens > maxBridgeTokens {
				maxBridgeTokens = tokens
			}
		}
	}
	alwaysOnTokens += maxBridgeTokens

	if s.rulesStore != nil {
		ruleNames, err := s.rulesStore.ListRules(rootDir)
		if err != nil {
			return nil, fmt.Errorf("list rules: %w", err)
		}
		for _, name := range ruleNames {
			content, err := s.rulesStore.LoadRule(rootDir, name)
			if err != nil {
				return nil, fmt.Errorf("load rule %s: %w", name, err)
			}
			sizeBytes := int64(len(content))
			tokens := mapper.EstimateTokens(content)
			rel := ".agents/rules/" + name
			overWarn := sizeBytes > WarnFileBytes && sizeBytes <= MaxFileBytes
			overLimit := sizeBytes > MaxFileBytes
			status.Rules = append(status.Rules, domain.RuleFile{
				Name:            name,
				Path:            rel,
				SizeBytes:       sizeBytes,
				EstimatedTokens: tokens,
				OverWarn:        overWarn,
				OverLimit:       overLimit,
			})
			alwaysOnTokens += tokens
			checkFileBudget(&status.Budget, rel, sizeBytes)
		}
	}

	skills, err := s.harnessStore.ListSkills(rootDir)
	if err != nil {
		return nil, fmt.Errorf("list skills: %w", err)
	}
	status.Skills = skills

	if s.mcpRegistry != nil {
		projMCPs, err := s.mcpRegistry.ListProjectMCPs(rootDir)
		if err != nil {
			return nil, fmt.Errorf("list project MCPs: %w", err)
		}
		envMCPs, err := s.mcpRegistry.ListEnvironmentMCPs()
		if err != nil {
			return nil, fmt.Errorf("list environment MCPs: %w", err)
		}
		status.MCPs = append(status.MCPs, projMCPs...)
		status.MCPs = append(status.MCPs, envMCPs...)
	}

	status.Budget.AlwaysOnTokens = alwaysOnTokens
	if alwaysOnTokens > MaxAlwaysOnTokens {
		status.Budget.Violations = append(status.Budget.Violations,
			fmt.Sprintf("Always-on context reached %d tokens (limit: %d)", alwaysOnTokens, MaxAlwaysOnTokens))
	}
	status.Budget.WithinBudget = len(status.Budget.Violations) == 0

	return status, nil
}

// AddLesson appends a structured lesson entry to .agents/lessons.md.
func (s *Service) AddLesson(rootDir string, entry domain.LessonEntry) error {
	if strings.TrimSpace(rootDir) == "" {
		return fmt.Errorf("root directory is required")
	}
	tag := strings.ToUpper(strings.TrimSpace(entry.Tag))
	cause := strings.TrimSpace(entry.Cause)
	action := strings.TrimSpace(entry.Action)
	if tag == "" || cause == "" || action == "" {
		return fmt.Errorf("tag, cause, and action are required for a lesson entry")
	}

	cfg, err := s.loadOrDefaultConfig(rootDir)
	if err != nil {
		return err
	}

	existing, exists, err := s.harnessStore.ReadLessons(rootDir)
	if err != nil {
		return fmt.Errorf("read lessons.md: %w", err)
	}
	if !exists || strings.TrimSpace(existing) == "" {
		existing = DefaultLessonsTemplateWithLang(cfg.ProjectName, domain.NormalizeLang(cfg.Lang))
	}
	if !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}

	line := fmt.Sprintf("- **[%s]** %s -> %s\n", tag, cause, action)
	return s.harnessStore.SaveLessons(rootDir, existing+line)
}

// AddProjectMCP validates and upserts a project-scoped MCP server into .mcp.json.
func (s *Service) AddProjectMCP(rootDir string, input domain.MCPAddInput) error {
	if strings.TrimSpace(rootDir) == "" {
		return fmt.Errorf("root directory is required")
	}
	if s.mcpRegistry == nil {
		return fmt.Errorf("MCP registry is not configured")
	}
	return s.mcpRegistry.UpsertProjectMCP(rootDir, input)
}

// RemoveProjectMCP removes a project-scoped MCP server from .mcp.json.
func (s *Service) RemoveProjectMCP(rootDir, name string) (bool, error) {
	if strings.TrimSpace(rootDir) == "" {
		return false, fmt.Errorf("root directory is required")
	}
	if s.mcpRegistry == nil {
		return false, fmt.Errorf("MCP registry is not configured")
	}
	return s.mcpRegistry.RemoveProjectMCP(rootDir, name)
}

// GetRule reads a single rule file with size and budget flags.
func (s *Service) GetRule(rootDir, name string) (*domain.RuleFile, error) {
	if s.rulesStore == nil {
		return nil, fmt.Errorf("rules store is not configured")
	}
	content, err := s.rulesStore.LoadRule(rootDir, name)
	if err != nil {
		return nil, err
	}
	sizeBytes := int64(len(content))
	return &domain.RuleFile{
		Name:            name,
		Path:            ".agents/rules/" + name,
		SizeBytes:       sizeBytes,
		EstimatedTokens: mapper.EstimateTokens(content),
		OverWarn:        sizeBytes > WarnFileBytes && sizeBytes <= MaxFileBytes,
		OverLimit:       sizeBytes > MaxFileBytes,
		Content:         content,
	}, nil
}

// SaveRule writes or updates a rule file under .agents/rules/.
func (s *Service) SaveRule(rootDir, filename, content string) error {
	if s.rulesStore == nil {
		return fmt.Errorf("rules store is not configured")
	}
	return s.rulesStore.SaveRule(rootDir, filename, content)
}

// DeleteRule removes a rule file under .agents/rules/.
func (s *Service) DeleteRule(rootDir, filename string) (bool, error) {
	if s.rulesStore == nil {
		return false, fmt.Errorf("rules store is not configured")
	}
	return s.rulesStore.DeleteRule(rootDir, filename)
}

// GetSkill reads a skill's SKILL.md and metadata.
func (s *Service) GetSkill(rootDir, name string) (string, domain.SkillInfo, bool, error) {
	content, found, err := s.harnessStore.ReadSkill(rootDir, name)
	if err != nil || !found {
		return "", domain.SkillInfo{}, found, err
	}
	skills, err := s.harnessStore.ListSkills(rootDir)
	if err != nil {
		return content, domain.SkillInfo{Name: name, Path: ".agents/skills/" + name, HasSkillMD: true, SizeBytes: int64(len(content))}, true, nil
	}
	for _, sk := range skills {
		if sk.Name == name {
			return content, sk, true, nil
		}
	}
	return content, domain.SkillInfo{Name: name, Path: ".agents/skills/" + name, HasSkillMD: true, SizeBytes: int64(len(content))}, true, nil
}

// SaveSkill writes or updates a skill SKILL.md under .agents/skills/<name>/.
func (s *Service) SaveSkill(rootDir, name, skillMD string) error {
	return s.harnessStore.SaveSkill(rootDir, name, skillMD)
}

// DeleteSkill removes a skill directory under .agents/skills/.
func (s *Service) DeleteSkill(rootDir, name string) (bool, error) {
	return s.harnessStore.DeleteSkill(rootDir, name)
}

// GetLessons returns the contents and token metrics of .agents/lessons.md.
func (s *Service) GetLessons(rootDir string) (string, bool, int, int64, error) {
	content, exists, err := s.harnessStore.ReadLessons(rootDir)
	if err != nil {
		return "", false, 0, 0, err
	}
	return content, exists, mapper.EstimateTokens(content), int64(len(content)), nil
}

// SaveLessons replaces .agents/lessons.md content.
func (s *Service) SaveLessons(rootDir, content string) error {
	if strings.TrimSpace(rootDir) == "" {
		return fmt.Errorf("root directory is required")
	}
	return s.harnessStore.SaveLessons(rootDir, content)
}

// GetConfig returns the current .sophiacode/config.json or defaults if absent.
func (s *Service) GetConfig(rootDir string) (*domain.ProjectConfig, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	return s.loadOrDefaultConfig(rootDir)
}

// UpdateConfig updates non-secret project settings in .sophiacode/config.json.
func (s *Service) UpdateConfig(rootDir string, update domain.ProjectConfig) (*domain.ProjectConfig, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	cfg, err := s.loadOrDefaultConfig(rootDir)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(update.ProjectName) != "" {
		cfg.ProjectName = strings.TrimSpace(update.ProjectName)
	}
	if strings.TrimSpace(update.Lang) != "" {
		cfg.Lang = string(domain.NormalizeLang(update.Lang))
	}
	if update.Purpose != "" {
		cfg.Purpose = strings.TrimSpace(update.Purpose)
	}
	if update.OutOfScope != "" {
		cfg.OutOfScope = strings.TrimSpace(update.OutOfScope)
	}
	if update.ActiveHarnesses != nil {
		cfg.ActiveHarnesses = update.ActiveHarnesses
	}
	if strings.TrimSpace(update.AI.Provider) != "" {
		cfg.AI.Provider = strings.TrimSpace(update.AI.Provider)
		cfg.AI.Model = strings.TrimSpace(update.AI.Model)
		cfg.AI.BaseURL = strings.TrimSpace(update.AI.BaseURL)
	}
	cfg.UpdatedAt = s.now().UTC()
	if s.configStore != nil {
		if err := s.configStore.SaveConfig(rootDir, cfg); err != nil {
			return nil, fmt.Errorf("save config: %w", err)
		}
	}
	return cfg, nil
}

func (s *Service) loadOrDefaultConfig(rootDir string) (*domain.ProjectConfig, error) {
	if s.configStore != nil {
		cfg, err := s.configStore.LoadConfig(rootDir)
		if err == nil {
			if strings.TrimSpace(cfg.ProjectName) == "" {
				cfg.ProjectName = inferProjectName(rootDir)
			}
			return cfg, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load config: %w", err)
		}
	}
	return &domain.ProjectConfig{
		SchemaVersion: "1.0",
		ProjectName:   inferProjectName(rootDir),
		AI:            domain.AIConfig{Provider: "none"},
	}, nil
}

func inferProjectName(rootDir string) string {
	if abs, err := filepath.Abs(rootDir); err == nil {
		return filepath.Base(abs)
	}
	return filepath.Base(rootDir)
}

func resolveTargets(explicit []domain.HarnessTarget, saved []string) ([]domain.HarnessTarget, error) {
	var candidates []domain.HarnessTarget
	if len(explicit) > 0 {
		candidates = explicit
	} else if len(saved) > 0 {
		for _, s := range saved {
			candidates = append(candidates, domain.HarnessTarget(strings.ToLower(strings.TrimSpace(s))))
		}
	} else {
		candidates = defaultTargets
	}

	seen := make(map[domain.HarnessTarget]bool)
	var out []domain.HarnessTarget
	for _, t := range candidates {
		norm := domain.HarnessTarget(strings.ToLower(strings.TrimSpace(string(t))))
		if _, ok := domain.BridgeFilename(norm); !ok {
			return nil, fmt.Errorf("invalid harness target %q (supported: agents, claude, cursor)", t)
		}
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out, nil
}

func checkFileBudget(budget *domain.ContextBudget, relPath string, sizeBytes int64) {
	if sizeBytes <= 0 {
		return
	}
	if sizeBytes > MaxFileBytes {
		budget.Violations = append(budget.Violations,
			fmt.Sprintf("%s exceeded 24 KB (%d bytes)", relPath, sizeBytes))
	} else if sizeBytes > WarnFileBytes {
		budget.Warnings = append(budget.Warnings,
			fmt.Sprintf("%s above 18 KB warning threshold (%d bytes)", relPath, sizeBytes))
	}
}
