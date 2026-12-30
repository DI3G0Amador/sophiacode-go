package specs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var requestStopwords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "into": true, "from": true,
	"that": true, "this": true, "add": true, "new": true, "create": true, "build": true,
	"make": true, "update": true, "change": true, "implement": true, "feature": true,
	"para": true, "com": true, "uma": true, "que": true, "dos": true, "das": true,
	"por": true, "sem": true, "criar": true, "nova": true, "novo": true, "implementar": true,
	"adicionar": true, "alterar": true, "atualizar": true, "funcionalidade": true,
}

var tier2DomainKeywords = map[string]bool{
	"auth": true, "oauth": true, "jwt": true, "login": true, "session": true,
	"password": true, "token": true, "rbac": true, "permission": true, "permissions": true,
	"security": true, "billing": true, "payment": true, "payments": true, "pix": true,
	"stripe": true, "checkout": true, "invoice": true, "tax": true, "fiscal": true,
	"migration": true, "migrations": true, "schema": true, "database": true, "sql": true,
	"webhook": true, "webhooks": true, "secret": true, "secrets": true, "crypto": true,
	"pagamento": true, "pagamentos": true, "autenticacao": true, "permissao": true,
	"banco": true, "migracao": true, "seguranca": true,
}

var tier0Keywords = map[string]bool{
	"doc": true, "docs": true, "readme": true, "changelog": true, "comment": true,
	"comments": true, "typo": true, "copy": true, "css": true, "style": true,
	"styles": true, "color": true, "spacing": true, "text": true, "label": true,
	"documentacao": true, "texto": true, "cor": true, "estilo": true,
}

var frontendStackLabels = map[string]bool{
	"React": true, "Next.js": true, "Vue": true, "Svelte": true,
	"Tailwind CSS": true, "Vite": true, "TanStack Router": true,
}

// Generate turns a natural-language feature or change request into a structured SpecBoard
// with vertical slices, target files, RiskTier, PreservationNotes, and subtasks.
func (s *Service) Generate(ctx context.Context, opts domain.TaskGenerateOptions) (*domain.TaskGenerateResult, error) {
	if strings.TrimSpace(opts.RootDir) == "" {
		return nil, fmt.Errorf("root directory is required")
	}
	req := strings.TrimSpace(opts.Request)
	if req == "" {
		return nil, fmt.Errorf("task request description is required")
	}

	lang := s.resolveProjectLang(opts.RootDir, opts.Lang)
	graph, err := s.loadOrMapGraph(opts.RootDir, lang)
	if err != nil {
		return nil, err
	}

	keywords := extractKeywords(req, opts.FocusTerms)
	matchedFiles := matchCandidateFiles(graph, keywords, 8)
	protectedHits, protectedSet := findProtectedHits(graph, matchedFiles, keywords)
	contractHits, contractSet := findTier2ContractHits(graph, matchedFiles)
	uiReuseTip := hasFrontendStack(graph)
	baseTier := computeBaselineRiskTier(keywords, protectedHits, contractHits)

	var stackRules []string
	if s.blueprints != nil && graph != nil && len(graph.Nodes) > 0 {
		paths := make([]string, 0, len(graph.Nodes))
		for p := range graph.Nodes {
			paths = append(paths, p)
		}
		if matchedBPs, bpErr := s.blueprints.MatchForFiles(opts.RootDir, paths); bpErr == nil {
			for _, bp := range matchedBPs {
				for _, rule := range bp.PreservationRules {
					stackRules = appendUnique(stackRules, fmt.Sprintf("[%s] %s", bp.Name, strings.TrimSpace(rule)))
				}
			}
		}
	}

	board := buildHeuristicSpecBoard(req, opts.Slug, graph, matchedFiles, protectedHits, contractHits, baseTier, uiReuseTip, stackRules, lang)
	res := &domain.TaskGenerateResult{
		Board:              board,
		MatchedFiles:       matchedFiles,
		ProtectedHits:      protectedHits,
		Tier2ContractHits:  contractHits,
		FrontendUIReuseTip: uiReuseTip,
	}

	if !opts.NoAI && s.aiFactory != nil {
		provider, _, resolveErr := s.aiFactory.ResolveProvider(opts.Provider, opts.Model, opts.NoAI)
		if resolveErr != nil {
			if lang.IsPT() {
				res.AIWarning = fmt.Sprintf("IA indisponível (%v); usando geração heurística local", resolveErr)
			} else {
				res.AIWarning = fmt.Sprintf("AI unavailable (%v); using local heuristic breakdown", resolveErr)
			}
		} else if provider != nil {
			businessCtx := s.readRuleExcerpt(opts.RootDir, "business-rules.md", 1200)
			legacyCtx := s.readRuleExcerpt(opts.RootDir, "protected-legacy.md", 1200)
			aiBoard, warn := s.enrichWithAI(ctx, provider, req, graph, matchedFiles, protectedHits, contractHits, baseTier, uiReuseTip, businessCtx, legacyCtx, lang)
			if warn != "" {
				res.AIWarning = warn
			}
			if aiBoard != nil {
				res.Board = aiBoard
				res.UsedAI = true
			}
		}
	}

	slug := strings.TrimSpace(opts.Slug)
	if slug == "" {
		slug = slugify(res.Board.Title)
	}
	if slug == "" {
		slug = slugify(req)
	}
	if slug == "" {
		slug = "feature-spec"
	}
	res.Board.Slug = slug
	res.Board.Status = domain.SpecStatusActive
	if strings.TrimSpace(res.Board.Title) == "" {
		res.Board.Title = req
	}
	if strings.TrimSpace(res.Board.SpecContent) == "" {
		res.Board.SpecContent = board.SpecContent
	}

	if err := validateTasks(res.Board.Tasks); err != nil {
		return nil, err
	}
	enforcePreservationGuards(res.Board, protectedSet, contractSet, baseTier, uiReuseTip, stackRules, lang)
	res.Board.UpdatedAt = s.now().UTC()

	if !opts.DryRun {
		md := RenderTasksMarkdownWithLang(res.Board, lang)
		if err := s.store.SaveSpec(opts.RootDir, res.Board, md); err != nil {
			return nil, err
		}
		res.Saved = true
	}

	return res, nil
}

func (s *Service) loadOrMapGraph(rootDir string, lang domain.Lang) (*domain.RepoGraph, error) {
	if s.graphStore != nil {
		graph, err := s.graphStore.LoadGraph(rootDir)
		if err == nil && graph != nil {
			return graph, nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load repository graph: %w", err)
		}
	}
	if s.mapper != nil {
		mapRes, err := s.mapper.MapRepo(domain.MapOptions{
			RootDir:      rootDir,
			WriteOutputs: false,
			Lang:         string(lang),
		})
		if err != nil {
			return nil, fmt.Errorf("map repository for task generation: %w", err)
		}
		if mapRes != nil && mapRes.Graph != nil {
			return mapRes.Graph, nil
		}
	}
	return &domain.RepoGraph{
		SchemaVersion: "1.0",
		RootName:      "project",
		Nodes:         map[string]*domain.FileNode{},
	}, nil
}

func (s *Service) readRuleExcerpt(rootDir, filename string, maxChars int) string {
	if s.rulesStore == nil {
		return ""
	}
	raw, err := s.rulesStore.LoadRule(rootDir, filename)
	if err != nil {
		return ""
	}
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > maxChars {
		return trimmed[:maxChars] + "\n..."
	}
	return trimmed
}

func (s *Service) enrichWithAI(
	ctx context.Context,
	provider ports.AIProvider,
	request string,
	graph *domain.RepoGraph,
	matchedFiles []string,
	protectedHits []string,
	contractHits []string,
	baseTier domain.RiskTier,
	uiReuseTip bool,
	businessCtx string,
	legacyCtx string,
	lang domain.Lang,
) (*domain.SpecBoard, string) {
	resp, err := provider.Complete(ctx, ports.AIRequest{
		SystemPrompt: taskGeneratorSystemPrompt(lang),
		UserPrompt:   buildTaskGeneratorUserPrompt(request, graph, matchedFiles, protectedHits, contractHits, baseTier, uiReuseTip, businessCtx, legacyCtx),
		Temperature:  0.2,
		JSONMode:     true,
	})
	if err != nil {
		if lang.IsPT() {
			return nil, fmt.Sprintf("IA indisponível (%v); usando geração heurística local", err)
		}
		return nil, fmt.Sprintf("AI unavailable (%v); using local heuristic breakdown", err)
	}

	var payload struct {
		Title       string            `json:"title"`
		SpecContent string            `json:"specContent"`
		Tasks       []domain.SpecTask `json:"tasks"`
	}
	cleaned := stripJSONFences(resp.Text)
	if err := json.Unmarshal([]byte(cleaned), &payload); err != nil {
		if lang.IsPT() {
			return nil, fmt.Sprintf("Resposta de IA fora do formato JSON (%v); usando geração heurística local", err)
		}
		return nil, fmt.Sprintf("AI response was not valid JSON (%v); using local heuristic breakdown", err)
	}
	if len(payload.Tasks) == 0 {
		if lang.IsPT() {
			return nil, "Resposta de IA não retornou tarefas; usando geração heurística local"
		}
		return nil, "AI response returned no tasks; using local heuristic breakdown"
	}

	for i := range payload.Tasks {
		payload.Tasks[i].Column = domain.ColumnTodo
		if !domain.ValidRiskTier(payload.Tasks[i].RiskTier) {
			payload.Tasks[i].RiskTier = baseTier
		}
	}

	return &domain.SpecBoard{
		Title:       strings.TrimSpace(payload.Title),
		SpecContent: strings.TrimSpace(payload.SpecContent),
		Tasks:       payload.Tasks,
	}, ""
}

func taskGeneratorSystemPrompt(lang domain.Lang) string {
	if lang.IsPT() {
		return `Você é o arquiteto do SophiaCode quebrando uma feature ou alteração em tarefas verticais.
Responda EXCLUSIVAMENTE com JSON válido no formato:
{
  "title": "Título curto da spec",
  "specContent": "# Título\n\n## Objetivo\n...\n\n## Critérios de Aceite\n- WHEN ... THEN ... SHALL ...\n",
  "tasks": [
    {
      "id": "T-1",
      "title": "Título curto da tarefa vertical",
      "description": "Objetivo objetivo e verificável",
      "priority": "high|medium|low",
      "riskTier": "tier0|tier1|tier2",
      "targetFiles": ["caminho/real/do/arquivo.go"],
      "preservationNotes": ["restrições de legado ou contrato"],
      "subtasks": [
        {"id": "ST-1.1", "title": "Passo técnico concreto", "done": false}
      ]
    }
  ]
}
Regras:
- Responda em português.
- Prefira fatiamento vertical (domínio, serviço, adaptador/UI, testes) usando APENAS arquivos reais fornecidos.
- Nunca quebre regras de legado protegido nem contratos Tier 2 (ports/, migrations/*.sql, OpenAPI).`
	}

	return `You are the SophiaCode architect decomposing a feature or change into vertical tasks.
Respond EXCLUSIVELY with valid JSON in this format:
{
  "title": "Short spec title",
  "specContent": "# Title\n\n## Objective\n...\n\n## Acceptance Criteria\n- WHEN ... THEN ... SHALL ...\n",
  "tasks": [
    {
      "id": "T-1",
      "title": "Short vertical task title",
      "description": "Clear, verifiable goal",
      "priority": "high|medium|low",
      "riskTier": "tier0|tier1|tier2",
      "targetFiles": ["real/repo/file.go"],
      "preservationNotes": ["legacy or contract preservation constraints"],
      "subtasks": [
        {"id": "ST-1.1", "title": "Concrete technical step", "done": false}
      ]
    }
  ]
}
Rules:
- Respond in English.
- Slice work vertically (domain/contract, service/adapter/UI, tests) using ONLY real paths from the context.
- Never break protected legacy rules or Tier 2 contracts (ports/, migrations/*.sql, OpenAPI).`
}

func buildTaskGeneratorUserPrompt(
	request string,
	graph *domain.RepoGraph,
	matchedFiles []string,
	protectedHits []string,
	contractHits []string,
	baseTier domain.RiskTier,
	uiReuseTip bool,
	businessCtx string,
	legacyCtx string,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "REQUEST: %s\n", request)
	fmt.Fprintf(&b, "BASELINE RISK TIER: %s\n", baseTier)
	if len(graph.DetectedStack) > 0 {
		fmt.Fprintf(&b, "STACK: %s\n", strings.Join(graph.DetectedStack, ", "))
	}
	if uiReuseTip {
		b.WriteString("FRONTEND UI REUSE: Reuse existing components/ui primitives before creating new ones.\n")
	}

	if len(matchedFiles) > 0 {
		b.WriteString("\nMATCHED REPOSITORY FILES:\n")
		for _, f := range matchedFiles {
			node := graph.Nodes[f]
			if node == nil {
				fmt.Fprintf(&b, "- %s\n", f)
				continue
			}
			var syms []string
			for _, sym := range node.Symbols {
				syms = append(syms, sym.Name)
				if len(syms) >= 5 {
					break
				}
			}
			if len(syms) > 0 {
				fmt.Fprintf(&b, "- %s (rank %.4f, symbols: %s)\n", f, node.Rank, strings.Join(syms, ", "))
			} else {
				fmt.Fprintf(&b, "- %s (rank %.4f)\n", f, node.Rank)
			}
		}
	}

	if len(protectedHits) > 0 {
		b.WriteString("\nPROTECTED LEGACY HITS (DO NOT BREAK):\n")
		for _, p := range protectedHits {
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	if len(contractHits) > 0 {
		b.WriteString("\nTIER 2 CONTRACT SURFACES:\n")
		for _, c := range contractHits {
			fmt.Fprintf(&b, "- %s\n", c)
		}
	}
	if businessCtx != "" {
		fmt.Fprintf(&b, "\nBUSINESS RULES EXCERPT:\n%s\n", businessCtx)
	}
	if legacyCtx != "" {
		fmt.Fprintf(&b, "\nPROTECTED LEGACY EXCERPT:\n%s\n", legacyCtx)
	}
	return b.String()
}

func buildHeuristicSpecBoard(
	request string,
	customSlug string,
	graph *domain.RepoGraph,
	matchedFiles []string,
	protectedHits []string,
	contractHits []string,
	baseTier domain.RiskTier,
	uiReuseTip bool,
	stackRules []string,
	lang domain.Lang,
) *domain.SpecBoard {
	pt := lang.IsPT()
	title := strings.TrimSpace(request)
	if len(title) > 72 {
		title = strings.TrimSpace(title[:69]) + "..."
	}
	slug := strings.TrimSpace(customSlug)
	if slug == "" {
		slug = slugify(title)
	}

	codeTargets := firstN(matchedFiles, 4)
	testTargets := inferTestTargets(graph, codeTargets)
	stackStr := "Not detected"
	if pt {
		stackStr = "Não detectada"
	}
	if len(graph.DetectedStack) > 0 {
		stackStr = strings.Join(graph.DetectedStack, ", ")
	}

	var specBuf strings.Builder
	fmt.Fprintf(&specBuf, "# %s\n\n", title)
	if pt {
		specBuf.WriteString("## Objetivo\n\n")
		fmt.Fprintf(&specBuf, "%s\n\n", request)
		fmt.Fprintf(&specBuf, "- **Stack:** %s\n", stackStr)
		fmt.Fprintf(&specBuf, "- **Nível de risco base:** `%s`\n", baseTier)
		if len(matchedFiles) > 0 {
			fmt.Fprintf(&specBuf, "- **Arquivos candidatos:** %s\n", strings.Join(matchedFiles, ", "))
		}
		specBuf.WriteString("\n## Critérios de Aceite\n")
		specBuf.WriteString("- WHEN the requested behavior is invoked THEN the system SHALL fulfill the objective without breaking existing contracts.\n")
		specBuf.WriteString("- WHEN automated tests run THEN all new and existing unit tests SHALL pass without skipped tests.\n")
		if len(protectedHits) > 0 || len(contractHits) > 0 || uiReuseTip || len(stackRules) > 0 {
			specBuf.WriteString("\n## Preservação & Segurança\n")
			for _, p := range protectedHits {
				fmt.Fprintf(&specBuf, "- **Legado protegido:** `%s` — NÃO alterar sem autorização explícita.\n", p)
			}
			for _, c := range contractHits {
				fmt.Fprintf(&specBuf, "- **Contrato Tier 2:** `%s` — manter compatibilidade retroativa (migrations append-only).\n", c)
			}
			if uiReuseTip {
				specBuf.WriteString("- **Reuso de UI:** reutilize primitivos existentes (`components/ui/`) antes de criar novos componentes.\n")
			}
			for _, sr := range stackRules {
				fmt.Fprintf(&specBuf, "- **Blueprint:** %s\n", sr)
			}
		}
	} else {
		specBuf.WriteString("## Objective\n\n")
		fmt.Fprintf(&specBuf, "%s\n\n", request)
		fmt.Fprintf(&specBuf, "- **Stack:** %s\n", stackStr)
		fmt.Fprintf(&specBuf, "- **Baseline risk tier:** `%s`\n", baseTier)
		if len(matchedFiles) > 0 {
			fmt.Fprintf(&specBuf, "- **Candidate files:** %s\n", strings.Join(matchedFiles, ", "))
		}
		specBuf.WriteString("\n## Acceptance Criteria\n")
		specBuf.WriteString("- WHEN the requested behavior is invoked THEN the system SHALL fulfill the objective without breaking existing contracts.\n")
		specBuf.WriteString("- WHEN automated tests run THEN all new and existing unit tests SHALL pass without skipped tests.\n")
		if len(protectedHits) > 0 || len(contractHits) > 0 || uiReuseTip || len(stackRules) > 0 {
			specBuf.WriteString("\n## Preservation & Safety Guardrails\n")
			for _, p := range protectedHits {
				fmt.Fprintf(&specBuf, "- **Protected legacy:** `%s` — DO NOT modify without explicit authorization.\n", p)
			}
			for _, c := range contractHits {
				fmt.Fprintf(&specBuf, "- **Tier 2 contract:** `%s` — preserve backward compatibility (append-only migrations).\n", c)
			}
			if uiReuseTip {
				specBuf.WriteString("- **UI reuse:** reuse existing primitives (`components/ui/`) before creating duplicate components.\n")
			}
			for _, sr := range stackRules {
				fmt.Fprintf(&specBuf, "- **Blueprint:** %s\n", sr)
			}
		}
	}

	var baseNotes []string
	if len(protectedHits) > 0 {
		if pt {
			baseNotes = append(baseNotes, fmt.Sprintf("Legado protegido detectado (%s) — revisar antes de editar.", strings.Join(protectedHits, ", ")))
		} else {
			baseNotes = append(baseNotes, fmt.Sprintf("Protected legacy hit (%s) — review before editing.", strings.Join(protectedHits, ", ")))
		}
	}
	if len(contractHits) > 0 {
		if pt {
			baseNotes = append(baseNotes, fmt.Sprintf("Superfície de contrato Tier 2 (%s) — preservar compatibilidade retroativa.", strings.Join(contractHits, ", ")))
		} else {
			baseNotes = append(baseNotes, fmt.Sprintf("Tier 2 contract surface (%s) — preserve backward compatibility.", strings.Join(contractHits, ", ")))
		}
	}

	implNotes := slices.Clone(baseNotes)
	if uiReuseTip {
		if pt {
			implNotes = append(implNotes, "Reutilizar primitivos UI existentes (components/ui/) antes de criar novos componentes.")
		} else {
			implNotes = append(implNotes, "Reuse existing UI primitives (components/ui/) before creating new components.")
		}
	}

	contractTargets := firstN(contractHits, 3)
	if len(contractTargets) == 0 {
		contractTargets = firstN(codeTargets, 2)
	}

	var tasks []domain.SpecTask
	if pt {
		tasks = []domain.SpecTask{
			{
				ID:                "T-1",
				Title:             "Alinhar contratos, escopo e invariantes de preservação",
				Description:       "Confirmar tipos, interfaces afetadas e restrições em .agents/rules/ antes de implementar.",
				Column:            domain.ColumnTodo,
				Priority:          "high",
				RiskTier:          baseTier,
				TargetFiles:       contractTargets,
				PreservationNotes: slices.Clone(baseNotes),
				Subtasks: []domain.Subtask{
					{ID: "ST-1.1", Title: "Revisar arquivos-alvo no .agents/MAP.md e regras em .agents/rules/", Done: false},
					{ID: "ST-1.2", Title: "Definir contratos/entradas sem quebrar compatibilidade existente", Done: false},
				},
			},
			{
				ID:                "T-2",
				Title:             "Implementar fatia vertical principal",
				Description:       fmt.Sprintf("Aplicar a mudança solicitada: %s", title),
				Column:            domain.ColumnTodo,
				Priority:          "high",
				RiskTier:          baseTier,
				TargetFiles:       codeTargets,
				PreservationNotes: implNotes,
				Subtasks: []domain.Subtask{
					{ID: "ST-2.1", Title: "Implementar lógica de domínio/serviço e fiação do adaptador", Done: false},
					{ID: "ST-2.2", Title: "Validar erros de borda e manter mudanças mínimas", Done: false},
				},
			},
			{
				ID:          "T-3",
				Title:       "Adicionar testes automatizados e verificar regressões",
				Description: "Cobrir o novo fluxo com testes unitários/integração e rodar a suíte completa sem skips.",
				Column:      domain.ColumnTodo,
				Priority:    "high",
				RiskTier:    baseTier,
				TargetFiles: testTargets,
				Subtasks: []domain.Subtask{
					{ID: "ST-3.1", Title: "Escrever testes para caminho feliz e casos de erro", Done: false},
					{ID: "ST-3.2", Title: "Executar lint/vet, suíte de testes e build com saída real", Done: false},
				},
			},
		}
		if baseTier == domain.RiskTier2 {
			tasks = append(tasks, domain.SpecTask{
				ID:                "T-4",
				Title:             "Production Safety Gate & Recibo de Entrega (Tier 2)",
				Description:       "Carregar .agents/skills/delivery-validation/SKILL.md e validar observabilidade, rollout e rollback.",
				Column:            domain.ColumnTodo,
				Priority:          "high",
				RiskTier:          domain.RiskTier2,
				TargetFiles:       []string{".agents/skills/delivery-validation/SKILL.md"},
				PreservationNotes: slices.Clone(baseNotes),
				Subtasks: []domain.Subtask{
					{ID: "ST-4.1", Title: "Confirmar observabilidade sem vazar segredos/PII", Done: false},
					{ID: "ST-4.2", Title: "Documentar caminho de rollback rápido e recibo de entrega", Done: false},
				},
			})
		}
	} else {
		tasks = []domain.SpecTask{
			{
				ID:                "T-1",
				Title:             "Align contracts, scope, and preservation invariants",
				Description:       "Confirm affected types, interfaces, and constraints in .agents/rules/ before implementing.",
				Column:            domain.ColumnTodo,
				Priority:          "high",
				RiskTier:          baseTier,
				TargetFiles:       contractTargets,
				PreservationNotes: slices.Clone(baseNotes),
				Subtasks: []domain.Subtask{
					{ID: "ST-1.1", Title: "Review target files in .agents/MAP.md and active .agents/rules/", Done: false},
					{ID: "ST-1.2", Title: "Confirm public contracts stay backward-compatible", Done: false},
				},
			},
			{
				ID:                "T-2",
				Title:             "Implement core vertical slice",
				Description:       fmt.Sprintf("Deliver the requested change: %s", title),
				Column:            domain.ColumnTodo,
				Priority:          "high",
				RiskTier:          baseTier,
				TargetFiles:       codeTargets,
				PreservationNotes: implNotes,
				Subtasks: []domain.Subtask{
					{ID: "ST-2.1", Title: "Implement domain/service logic and adapter wiring", Done: false},
					{ID: "ST-2.2", Title: "Handle edge cases and keep diff minimal", Done: false},
				},
			},
			{
				ID:          "T-3",
				Title:       "Add automated tests and verify regressions",
				Description: "Cover the new behavior with unit/integration tests and run the full suite with zero skips.",
				Column:      domain.ColumnTodo,
				Priority:    "high",
				RiskTier:    baseTier,
				TargetFiles: testTargets,
				Subtasks: []domain.Subtask{
					{ID: "ST-3.1", Title: "Write tests for happy path and error cases", Done: false},
					{ID: "ST-3.2", Title: "Run lint/vet, test suite, and build with real exit codes", Done: false},
				},
			},
		}
		if baseTier == domain.RiskTier2 {
			tasks = append(tasks, domain.SpecTask{
				ID:                "T-4",
				Title:             "Production Safety Gate & Delivery Receipt (Tier 2)",
				Description:       "Load .agents/skills/delivery-validation/SKILL.md and verify observability, rollout, and rollback.",
				Column:            domain.ColumnTodo,
				Priority:          "high",
				RiskTier:          domain.RiskTier2,
				TargetFiles:       []string{".agents/skills/delivery-validation/SKILL.md"},
				PreservationNotes: slices.Clone(baseNotes),
				Subtasks: []domain.Subtask{
					{ID: "ST-4.1", Title: "Confirm observability emits actionable logs without secrets/PII", Done: false},
					{ID: "ST-4.2", Title: "Document fast rollback path and complete delivery receipt", Done: false},
				},
			})
		}
	}

	return &domain.SpecBoard{
		Slug:        slug,
		Title:       title,
		Status:      domain.SpecStatusActive,
		SpecContent: specBuf.String(),
		Tasks:       tasks,
	}
}

func enforcePreservationGuards(
	board *domain.SpecBoard,
	protectedSet map[string]string,
	contractSet map[string]bool,
	baseTier domain.RiskTier,
	uiReuseTip bool,
	stackRules []string,
	lang domain.Lang,
) {
	pt := lang.IsPT()
	for i := range board.Tasks {
		t := &board.Tasks[i]
		if t.RiskTier == "" {
			t.RiskTier = baseTier
		}
		if i == 1 && len(stackRules) > 0 {
			for _, sr := range stackRules {
				t.PreservationNotes = appendUnique(t.PreservationNotes, sr)
			}
		}

		for _, tf := range t.TargetFiles {
			clean := strings.TrimSpace(tf)
			if note, ok := protectedSet[clean]; ok {
				t.RiskTier = domain.RiskTier2
				msg := fmt.Sprintf("Protected legacy file `%s` — DO NOT modify without explicit authorization.", clean)
				if pt {
					msg = fmt.Sprintf("Arquivo de legado protegido `%s` — NÃO alterar sem autorização explícita.", clean)
				}
				if note != "" {
					msg += " (" + note + ")"
				}
				t.PreservationNotes = appendUnique(t.PreservationNotes, msg)
			}
			if contractSet[clean] {
				t.RiskTier = domain.RiskTier2
				msg := fmt.Sprintf("Tier 2 contract `%s` — preserve backward compatibility.", clean)
				if pt {
					msg = fmt.Sprintf("Contrato Tier 2 `%s` — preservar compatibilidade retroativa.", clean)
				}
				t.PreservationNotes = appendUnique(t.PreservationNotes, msg)
			}
			if uiReuseTip && isUIFile(clean) {
				msg := "Reuse existing UI primitives (components/ui/) before creating new components."
				if pt {
					msg = "Reutilizar primitivos UI existentes (components/ui/) antes de criar novos componentes."
				}
				t.PreservationNotes = appendUnique(t.PreservationNotes, msg)
			}
		}
	}
}

func extractKeywords(request string, focusTerms []string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(tok string) {
		t := strings.ToLower(strings.TrimSpace(tok))
		if len(t) < 2 || requestStopwords[t] || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
	}

	for _, f := range focusTerms {
		add(f)
	}

	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			add(cur.String())
			cur.Reset()
		}
	}
	for _, r := range strings.ToLower(request) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

func matchCandidateFiles(graph *domain.RepoGraph, keywords []string, limit int) []string {
	if graph == nil || len(graph.Nodes) == 0 {
		return nil
	}

	type scoredFile struct {
		path  string
		score int
		rank  float64
	}

	var candidates []scoredFile
	for filePath, node := range graph.Nodes {
		if node == nil || node.Kind == domain.NodeKindTest || node.Kind == domain.NodeKindDoc {
			continue
		}
		if slices.Contains(node.Tags, "generated") {
			continue
		}

		lowerPath := strings.ToLower(filePath)
		score := 0
		for _, kw := range keywords {
			if strings.Contains(lowerPath, kw) {
				score += 5
			}
			for _, sym := range node.Symbols {
				if strings.Contains(strings.ToLower(sym.Name), kw) {
					score += 4
					break
				}
			}
			for _, tag := range node.Tags {
				if strings.Contains(strings.ToLower(tag), kw) {
					score += 2
					break
				}
			}
		}

		if score > 0 {
			candidates = append(candidates, scoredFile{
				path:  filePath,
				score: score,
				rank:  node.Rank,
			})
		}
	}

	// If no keyword matched, fall back to the highest-ranked core code files.
	if len(candidates) == 0 {
		for filePath, node := range graph.Nodes {
			if node == nil || node.Kind != domain.NodeKindCode || slices.Contains(node.Tags, "generated") {
				continue
			}
			candidates = append(candidates, scoredFile{
				path:  filePath,
				score: 0,
				rank:  node.Rank,
			})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		if candidates[i].rank != candidates[j].rank {
			return candidates[i].rank > candidates[j].rank
		}
		return candidates[i].path < candidates[j].path
	})

	if limit <= 0 || limit > len(candidates) {
		limit = len(candidates)
	}
	out := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, candidates[i].path)
	}
	return out
}

func findProtectedHits(graph *domain.RepoGraph, matchedFiles, keywords []string) ([]string, map[string]string) {
	noteByFile := make(map[string]string)
	var hits []string
	if graph == nil {
		return nil, noteByFile
	}

	matchedSet := make(map[string]bool, len(matchedFiles))
	for _, f := range matchedFiles {
		matchedSet[f] = true
	}

	for _, h := range graph.Hotspots {
		if h.Status != domain.HotspotProtectedBusinessRule {
			continue
		}
		hit := matchedSet[h.FilePath]
		if !hit {
			lowerFile := strings.ToLower(h.FilePath)
			lowerNote := strings.ToLower(h.UserNote + " " + h.Reason)
			for _, kw := range keywords {
				if strings.Contains(lowerFile, kw) || strings.Contains(lowerNote, kw) {
					hit = true
					break
				}
			}
		}
		if hit {
			if _, exists := noteByFile[h.FilePath]; !exists {
				note := strings.TrimSpace(h.UserNote)
				if note == "" {
					note = h.Reason
				}
				noteByFile[h.FilePath] = note
				hits = append(hits, h.FilePath)
			}
		}
	}
	sort.Strings(hits)
	return hits, noteByFile
}

func findTier2ContractHits(graph *domain.RepoGraph, matchedFiles []string) ([]string, map[string]bool) {
	contractSet := make(map[string]bool)
	var hits []string
	if graph == nil {
		return nil, contractSet
	}

	for _, f := range matchedFiles {
		lower := strings.ToLower(f)
		base := path.Base(lower)
		isContract := false
		if node := graph.Nodes[f]; node != nil && slices.Contains(node.Tags, "tier2-contract") {
			isContract = true
		}
		if strings.HasPrefix(lower, "ports/") || strings.Contains(lower, "/ports/") ||
			(strings.Contains(lower, "migrations/") && strings.HasSuffix(lower, ".sql")) ||
			base == "openapi.yaml" || base == "openapi.yml" || base == "openapi.json" ||
			base == "swagger.yaml" || base == "swagger.json" {
			isContract = true
		}
		if isContract && !contractSet[f] {
			contractSet[f] = true
			hits = append(hits, f)
		}
	}
	sort.Strings(hits)
	return hits, contractSet
}

func hasFrontendStack(graph *domain.RepoGraph) bool {
	if graph == nil {
		return false
	}
	for _, s := range graph.DetectedStack {
		if frontendStackLabels[s] {
			return true
		}
	}
	return false
}

func computeBaselineRiskTier(keywords, protectedHits, contractHits []string) domain.RiskTier {
	if len(protectedHits) > 0 || len(contractHits) > 0 {
		return domain.RiskTier2
	}
	for _, kw := range keywords {
		if tier2DomainKeywords[kw] {
			return domain.RiskTier2
		}
	}
	if len(keywords) > 0 {
		allTier0 := true
		for _, kw := range keywords {
			if !tier0Keywords[kw] {
				allTier0 = false
				break
			}
		}
		if allTier0 {
			return domain.RiskTier0
		}
	}
	return domain.RiskTier1
}

func inferTestTargets(graph *domain.RepoGraph, codeTargets []string) []string {
	if graph == nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, ct := range codeTargets {
		dir := path.Dir(ct)
		for p, node := range graph.Nodes {
			if node != nil && node.Kind == domain.NodeKindTest && path.Dir(p) == dir && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return firstN(out, 3)
}

func isUIFile(relPath string) bool {
	lower := strings.ToLower(relPath)
	ext := path.Ext(lower)
	return ext == ".tsx" || ext == ".jsx" || ext == ".vue" || ext == ".svelte"
}

func firstN(items []string, n int) []string {
	if len(items) == 0 || n <= 0 {
		return nil
	}
	if len(items) <= n {
		return slices.Clone(items)
	}
	return slices.Clone(items[:n])
}

func appendUnique(items []string, val string) []string {
	if slices.Contains(items, val) {
		return items
	}
	return append(items, val)
}

func stripJSONFences(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "```") {
		if idx := strings.Index(trimmed, "\n"); idx >= 0 {
			trimmed = trimmed[idx+1:]
		} else {
			trimmed = strings.TrimPrefix(trimmed, "```json")
			trimmed = strings.TrimPrefix(trimmed, "```")
		}
		if endIdx := strings.LastIndex(trimmed, "```"); endIdx >= 0 {
			trimmed = trimmed[:endIdx]
		}
	}
	return strings.TrimSpace(trimmed)
}
