package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/services/mapper"
)

const (
	defaultTokenBudget = 4000
	defaultMaxHotspots = 8
)

// Mapper defines the mapping dependency required by the discovery service.
type Mapper interface {
	MapRepo(opts domain.MapOptions) (*domain.MapResult, error)
}

// HarnessSyncer syncs root bridge files and .agents/ defaults after initialization.
type HarnessSyncer interface {
	Sync(opts domain.HarnessSyncOptions) (*domain.HarnessStatus, error)
}

// Service orchestrates gap discovery, legacy interrogation, and rule generation for sophiacode init.
type Service struct {
	mapper        Mapper
	graphStore    ports.GraphStore
	configStore   ports.ConfigStore
	rulesStore    ports.RulesStore
	aiFactory     ports.AIProviderFactory
	harnessSyncer HarnessSyncer
	now           func() time.Time
}

// SetHarnessSyncer wires an optional harness syncer for 1-step onboarding during RunInteractive.
func (s *Service) SetHarnessSyncer(syncer HarnessSyncer) {
	s.harnessSyncer = syncer
}

// NewService constructs a discovery Service with injected ports.
func NewService(
	mapperSvc Mapper,
	graphStore ports.GraphStore,
	configStore ports.ConfigStore,
	rulesStore ports.RulesStore,
	aiFactory ports.AIProviderFactory,
) *Service {
	return &Service{
		mapper:      mapperSvc,
		graphStore:  graphStore,
		configStore: configStore,
		rulesStore:  rulesStore,
		aiFactory:   aiFactory,
		now:         time.Now,
	}
}

// GenerateInterview builds the gap-discovery plan, enriching with AI when available and falling back cleanly on error.
func (s *Service) GenerateInterview(
	ctx context.Context,
	mapRes *domain.MapResult,
	prevCfg *domain.ProjectConfig,
	provider ports.AIProvider,
	maxHotspots int,
	force bool,
) *domain.InterviewPlan {
	lang := domain.LangEN
	if prevCfg != nil && strings.TrimSpace(prevCfg.Lang) != "" {
		lang = domain.NormalizeLang(prevCfg.Lang)
	}
	return s.generateInterviewWithLang(ctx, mapRes, prevCfg, provider, maxHotspots, force, lang)
}

func (s *Service) generateInterviewWithLang(
	ctx context.Context,
	mapRes *domain.MapResult,
	prevCfg *domain.ProjectConfig,
	provider ports.AIProvider,
	maxHotspots int,
	force bool,
	lang domain.Lang,
) *domain.InterviewPlan {
	plan := buildHeuristicPlan(mapRes.Graph, prevCfg, maxHotspots, lang)
	if provider == nil {
		return plan
	}

	resp, err := provider.Complete(ctx, ports.AIRequest{
		SystemPrompt: discoverySystemPrompt(lang),
		UserPrompt:   buildDiscoveryUserPrompt(mapRes),
		Temperature:  0.2,
		JSONMode:     true,
	})
	if err != nil {
		if lang.IsPT() {
			plan.AIWarning = fmt.Sprintf("IA indisponível (%v); usando perguntas heurísticas locais", err)
		} else {
			plan.AIWarning = fmt.Sprintf("AI unavailable (%v); using local heuristic questions", err)
		}
		return plan
	}

	var parsed struct {
		DetectedPurpose string `json:"detectedPurpose"`
		Questions       []struct {
			ID       string `json:"id"`
			Question string `json:"question"`
		} `json:"questions"`
	}
	cleaned := stripJSONFences(resp.Text)
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		if lang.IsPT() {
			plan.AIWarning = fmt.Sprintf("Resposta de IA fora do formato JSON (%v); usando perguntas heurísticas locais", err)
		} else {
			plan.AIWarning = fmt.Sprintf("AI response was not valid JSON (%v); using local heuristic questions", err)
		}
		return plan
	}

	hasPrevPurpose := prevCfg != nil && strings.TrimSpace(prevCfg.Purpose) != ""
	if strings.TrimSpace(parsed.DetectedPurpose) != "" && (!hasPrevPurpose || force) {
		plan.DetectedPurpose = strings.TrimSpace(parsed.DetectedPurpose)
	}

	var aiQuestions []domain.GapQuestion
	for i, q := range parsed.Questions {
		text := strings.TrimSpace(q.Question)
		if text == "" {
			continue
		}
		id := strings.TrimSpace(q.ID)
		if id == "" {
			id = fmt.Sprintf("q%d", i+1)
		}
		aiQuestions = append(aiQuestions, domain.GapQuestion{
			ID:       id,
			Question: text,
		})
	}
	if len(aiQuestions) > 0 {
		plan.GapQuestions = aiQuestions
		plan.UsedAI = true
	}

	return plan
}

// ApplyAnswers applies user answers and hotspot classifications onto cfg and graph.
func (s *Service) ApplyAnswers(
	graph *domain.RepoGraph,
	cfg *domain.ProjectConfig,
	answers domain.InterviewAnswers,
) (protectedCount, techDebtCount, pendingCount int) {
	if strings.TrimSpace(answers.Purpose) != "" {
		cfg.Purpose = strings.TrimSpace(answers.Purpose)
	}
	if answers.OutOfScope != "" || cfg.OutOfScope == "" {
		cfg.OutOfScope = strings.TrimSpace(answers.OutOfScope)
	}
	if len(answers.GapAnswers) > 0 {
		cfg.AlignmentQA = answers.GapAnswers
	}
	cfg.UpdatedAt = s.now().UTC()

	for _, dec := range answers.HotspotDecisions {
		if dec.HotspotIndex < 0 || dec.HotspotIndex >= len(graph.Hotspots) {
			continue
		}
		h := &graph.Hotspots[dec.HotspotIndex]
		h.Status = dec.Status
		if strings.TrimSpace(dec.UserNote) != "" {
			h.UserNote = strings.TrimSpace(dec.UserNote)
		}
	}

	for _, h := range graph.Hotspots {
		switch h.Status {
		case domain.HotspotProtectedBusinessRule:
			protectedCount++
			if node := graph.Nodes[h.FilePath]; node != nil {
				if !slices.Contains(node.Tags, "protected-legacy") {
					node.Tags = append(node.Tags, "protected-legacy")
				}
			}
		case domain.HotspotTechDebt:
			techDebtCount++
		case domain.HotspotPendingReview:
			pendingCount++
		}
	}

	return protectedCount, techDebtCount, pendingCount
}

// RunInteractive executes mapping, gap discovery, legacy interrogation, and rule persistence.
func (s *Service) RunInteractive(
	ctx context.Context,
	opts domain.InitOptions,
	prompter ports.Prompter,
) (*domain.InitResult, error) {
	if strings.TrimSpace(opts.RootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	if opts.TokenBudget <= 0 {
		opts.TokenBudget = defaultTokenBudget
	}
	if opts.MaxHotspots <= 0 {
		opts.MaxHotspots = defaultMaxHotspots
	}

	var prevCfg *domain.ProjectConfig
	if s.configStore != nil {
		loaded, err := s.configStore.LoadConfig(opts.RootDir)
		if err == nil {
			prevCfg = loaded
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load existing config: %w", err)
		}
	}

	lang := domain.LangEN
	if strings.TrimSpace(opts.Lang) != "" {
		lang = domain.NormalizeLang(opts.Lang)
	} else if prevCfg != nil && strings.TrimSpace(prevCfg.Lang) != "" {
		lang = domain.NormalizeLang(prevCfg.Lang)
	}

	mapRes, err := s.mapper.MapRepo(domain.MapOptions{
		RootDir:      opts.RootDir,
		TokenBudget:  opts.TokenBudget,
		WriteOutputs: false,
		Lang:         string(lang),
	})
	if err != nil {
		return nil, fmt.Errorf("map repository: %w", err)
	}

	var provider ports.AIProvider
	aiCfg := domain.AIConfig{Provider: "none"}
	if s.aiFactory != nil {
		provider, aiCfg, err = s.aiFactory.ResolveProvider(opts.Provider, opts.Model, opts.NoAI)
		if err != nil {
			return nil, err
		}
	}

	plan := s.generateInterviewWithLang(ctx, mapRes, prevCfg, provider, opts.MaxHotspots, opts.Force, lang)

	cfg := &domain.ProjectConfig{
		SchemaVersion: "1.0",
		ProjectName:   mapRes.Graph.RootName,
		Lang:          string(lang),
		Purpose:       plan.DetectedPurpose,
		AI:            aiCfg,
	}
	if prevCfg != nil {
		cfg.OutOfScope = prevCfg.OutOfScope
		cfg.ActiveHarnesses = prevCfg.ActiveHarnesses
		cfg.AlignmentQA = prevCfg.AlignmentQA
	}

	answers, err := s.collectAnswers(opts, plan, cfg, prompter, lang)
	if err != nil {
		return nil, err
	}

	protectedCount, techDebtCount, pendingCount := s.ApplyAnswers(mapRes.Graph, cfg, answers)

	// Re-render MAP.md so newly protected business rules immediately appear at the top.
	md, estTokens, included, omitted := mapper.RenderMarkdownMapWithLang(mapRes.Graph, opts.TokenBudget, lang)
	mapRes.MarkdownMap = md
	mapRes.EstimatedTokens = estTokens
	mapRes.IncludedFiles = included
	mapRes.OmittedFiles = omitted

	if s.graphStore != nil {
		if err := s.graphStore.SaveGraph(opts.RootDir, mapRes.Graph); err != nil {
			return nil, fmt.Errorf("save graph: %w", err)
		}
		if err := s.graphStore.SaveMarkdownMap(opts.RootDir, md); err != nil {
			return nil, fmt.Errorf("save markdown map: %w", err)
		}
	}

	if s.configStore != nil {
		if err := s.configStore.SaveConfig(opts.RootDir, cfg); err != nil {
			return nil, fmt.Errorf("save project config: %w", err)
		}
	}

	var rulesWritten []string
	if s.rulesStore != nil {
		businessMD := RenderBusinessRules(cfg, mapRes.Graph)
		if err := s.rulesStore.SaveRule(opts.RootDir, "business-rules.md", businessMD); err != nil {
			return nil, fmt.Errorf("save business-rules.md: %w", err)
		}
		rulesWritten = append(rulesWritten, ".agents/rules/business-rules.md")

		legacyMD := RenderProtectedLegacyWithLang(mapRes.Graph, lang)
		if err := s.rulesStore.SaveRule(opts.RootDir, "protected-legacy.md", legacyMD); err != nil {
			return nil, fmt.Errorf("save protected-legacy.md: %w", err)
		}
		rulesWritten = append(rulesWritten, ".agents/rules/protected-legacy.md")
	}

	var harnessStatus *domain.HarnessStatus
	if !opts.NoSync && s.harnessSyncer != nil {
		synced, err := s.harnessSyncer.Sync(domain.HarnessSyncOptions{
			RootDir:       opts.RootDir,
			Targets:       opts.Targets,
			EnsureLessons: true,
			Lang:          string(lang),
		})
		if err != nil {
			return nil, fmt.Errorf("sync harness: %w", err)
		}
		harnessStatus = synced
	}

	return &domain.InitResult{
		Config:         cfg,
		MapResult:      mapRes,
		HarnessStatus:  harnessStatus,
		UsedAI:         plan.UsedAI,
		AIWarning:      plan.AIWarning,
		ProtectedCount: protectedCount,
		TechDebtCount:  techDebtCount,
		PendingCount:   pendingCount,
		RulesWritten:   rulesWritten,
	}, nil
}

// UpdateHotspot updates a hotspot's classification and note, reconciling MAP.md and protected-legacy.md.
func (s *Service) UpdateHotspot(rootDir string, input domain.HotspotUpdateInput, tokenBudget int) (*domain.RepoGraph, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	if s.graphStore == nil {
		return nil, fmt.Errorf("graph store is not configured")
	}
	switch input.Status {
	case domain.HotspotPendingReview, domain.HotspotProtectedBusinessRule, domain.HotspotTechDebt, domain.HotspotIgnored:
	default:
		return nil, fmt.Errorf("invalid hotspot status %q", input.Status)
	}

	graph, err := s.graphStore.LoadGraph(rootDir)
	if err != nil {
		return nil, err
	}
	if input.Index < 0 || input.Index >= len(graph.Hotspots) {
		return nil, fmt.Errorf("hotspot index %d out of range", input.Index)
	}

	target := &graph.Hotspots[input.Index]
	target.Status = input.Status
	target.UserNote = strings.TrimSpace(input.UserNote)

	// Reconcile protected-legacy tag on the affected file node.
	fileProtected := false
	for _, h := range graph.Hotspots {
		if h.FilePath == target.FilePath && h.Status == domain.HotspotProtectedBusinessRule {
			fileProtected = true
			break
		}
	}
	if node := graph.Nodes[target.FilePath]; node != nil {
		if fileProtected {
			if !slices.Contains(node.Tags, "protected-legacy") {
				node.Tags = append(node.Tags, "protected-legacy")
			}
		} else {
			filtered := node.Tags[:0]
			for _, tag := range node.Tags {
				if tag != "protected-legacy" {
					filtered = append(filtered, tag)
				}
			}
			node.Tags = filtered
		}
	}

	lang := domain.LangEN
	if s.configStore != nil {
		if cfg, err := s.configStore.LoadConfig(rootDir); err == nil && cfg != nil && strings.TrimSpace(cfg.Lang) != "" {
			lang = domain.NormalizeLang(cfg.Lang)
		}
	}

	if tokenBudget <= 0 {
		tokenBudget = defaultTokenBudget
	}
	md, _, _, _ := mapper.RenderMarkdownMapWithLang(graph, tokenBudget, lang)

	if err := s.graphStore.SaveGraph(rootDir, graph); err != nil {
		return nil, fmt.Errorf("save graph: %w", err)
	}
	if err := s.graphStore.SaveMarkdownMap(rootDir, md); err != nil {
		return nil, fmt.Errorf("save markdown map: %w", err)
	}
	if s.rulesStore != nil {
		if err := s.rulesStore.SaveRule(rootDir, "protected-legacy.md", RenderProtectedLegacyWithLang(graph, lang)); err != nil {
			return nil, fmt.Errorf("save protected-legacy.md: %w", err)
		}
	}

	return graph, nil
}

func (s *Service) collectAnswers(
	opts domain.InitOptions,
	plan *domain.InterviewPlan,
	cfg *domain.ProjectConfig,
	prompter ports.Prompter,
	lang domain.Lang,
) (domain.InterviewAnswers, error) {
	if opts.NonInteractive || prompter == nil {
		return domain.InterviewAnswers{
			Purpose:    plan.DetectedPurpose,
			OutOfScope: cfg.OutOfScope,
			GapAnswers: cfg.AlignmentQA,
		}, nil
	}

	pt := lang.IsPT()
	purposePrompt := "Primary project purpose"
	scopePrompt := "What is explicitly OUT OF SCOPE for AI agents"
	notePrompt := "Short note explaining this decision (optional)"
	hotspotOptions := []string{
		"Protected business rule (DO NOT modify / shield legacy)",
		"Technical debt (safe to refactor when requested)",
		"Ignore this alert",
		"Leave pending for later review",
	}
	if pt {
		purposePrompt = "Propósito principal do projeto"
		scopePrompt = "O que está explicitamente FORA de escopo para agentes"
		notePrompt = "Nota curta explicando essa decisão (opcional)"
		hotspotOptions = []string{
			"Regra de negócio protegida (NÃO alterar / blindar legado)",
			"Dívida técnica (pode refatorar quando solicitado)",
			"Ignorar este alerta",
			"Deixar pendente para revisar depois",
		}
	}

	purpose, err := prompter.AskText(purposePrompt, plan.DetectedPurpose)
	if err != nil {
		return domain.InterviewAnswers{}, fmt.Errorf("prompt purpose: %w", err)
	}

	outOfScope, err := prompter.AskText(scopePrompt, cfg.OutOfScope)
	if err != nil {
		return domain.InterviewAnswers{}, fmt.Errorf("prompt out-of-scope: %w", err)
	}

	prevByQuestion := make(map[string]string, len(cfg.AlignmentQA))
	for _, qa := range cfg.AlignmentQA {
		prevByQuestion[qa.Question] = qa.Answer
	}

	var qaList []domain.QAEntry
	for _, q := range plan.GapQuestions {
		def := q.DefaultAnswer
		if def == "" {
			def = prevByQuestion[q.Question]
		}
		ans, err := prompter.AskText(q.Question, def)
		if err != nil {
			return domain.InterviewAnswers{}, fmt.Errorf("prompt gap question %s: %w", q.ID, err)
		}
		if strings.TrimSpace(ans) != "" {
			qaList = append(qaList, domain.QAEntry{
				Question: q.Question,
				Answer:   strings.TrimSpace(ans),
				AskedAt:  s.now().UTC(),
			})
		}
	}

	var decisions []domain.HotspotDecision
	for _, hp := range plan.HotspotsToReview {
		loc := formatHotspotLocation(hp.Hotspot)
		prompt := fmt.Sprintf("Hotspot [%s] at %s — %s", strings.ToUpper(string(hp.Hotspot.Severity)), loc, hp.Hotspot.Reason)
		if pt {
			prompt = fmt.Sprintf("Hotspot [%s] em %s — %s", strings.ToUpper(string(hp.Hotspot.Severity)), loc, hp.Hotspot.Reason)
		}
		choice, err := prompter.AskChoice(prompt, hotspotOptions, 3)
		if err != nil {
			return domain.InterviewAnswers{}, fmt.Errorf("prompt hotspot %s: %w", loc, err)
		}

		status := domain.HotspotPendingReview
		switch choice {
		case 0:
			status = domain.HotspotProtectedBusinessRule
		case 1:
			status = domain.HotspotTechDebt
		case 2:
			status = domain.HotspotIgnored
		default:
			status = domain.HotspotPendingReview
		}

		var note string
		if status == domain.HotspotProtectedBusinessRule || status == domain.HotspotTechDebt {
			note, err = prompter.AskText(notePrompt, "")
			if err != nil {
				return domain.InterviewAnswers{}, fmt.Errorf("prompt hotspot note: %w", err)
			}
		}

		decisions = append(decisions, domain.HotspotDecision{
			HotspotIndex: hp.Index,
			Status:       status,
			UserNote:     strings.TrimSpace(note),
		})
	}

	return domain.InterviewAnswers{
		Purpose:          purpose,
		OutOfScope:       outOfScope,
		GapAnswers:       qaList,
		HotspotDecisions: decisions,
	}, nil
}
