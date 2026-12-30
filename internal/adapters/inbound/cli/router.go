package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

const (
	ExitOK    = 0
	ExitErr   = 1
	ExitUsage = 2
)

// Mapper defines the repository mapping use case invoked by the CLI adapter.
type Mapper interface {
	MapRepo(opts domain.MapOptions) (*domain.MapResult, error)
}

// Initializer defines the discovery and legacy-shielding use case invoked by init.
type Initializer interface {
	RunInteractive(ctx context.Context, opts domain.InitOptions, prompter ports.Prompter) (*domain.InitResult, error)
}

// HarnessManager defines the harness, bridge, lessons, and MCP management use cases.
type HarnessManager interface {
	Sync(opts domain.HarnessSyncOptions) (*domain.HarnessStatus, error)
	Status(rootDir string) (*domain.HarnessStatus, error)
	AddLesson(rootDir string, entry domain.LessonEntry) error
	AddProjectMCP(rootDir string, input domain.MCPAddInput) error
	RemoveProjectMCP(rootDir, name string) (bool, error)
}

// ServerRunner starts the local HTTP REST + SSE server for a repository.
type ServerRunner interface {
	Serve(ctx context.Context, rootDir, addr string) error
}

// TaskManager defines Phase 5 spec/task/subtask generation and lifecycle operations.
type TaskManager interface {
	Generate(ctx context.Context, opts domain.TaskGenerateOptions) (*domain.TaskGenerateResult, error)
	List(rootDir, statusFilter string) ([]domain.SpecSummary, error)
	Get(rootDir, slug string) (*domain.SpecBoard, error)
	MoveTask(rootDir, slug, taskID string, column domain.TaskColumn) (*domain.SpecBoard, error)
	ToggleSubtask(rootDir, slug, subtaskID string, done bool) (*domain.SpecBoard, error)
	Archive(rootDir, slug string) error
}

// BlueprintManager defines read-only listing and validation of declarative LanguageBlueprints.
type BlueprintManager interface {
	List(rootDir string) ([]domain.LanguageBlueprint, error)
	ValidateFile(filePath string) (*domain.LanguageBlueprint, error)
}

// Router dispatches CLI commands and maps results to POSIX exit codes.
type Router struct {
	mapper      Mapper
	initializer Initializer
	harness     HarnessManager
	tasks       TaskManager
	blueprints  BlueprintManager
	server      ServerRunner
	prompter    ports.Prompter
	out         io.Writer
	errOut      io.Writer
	version     string
	defaultLang string
}

// SetBlueprintManager wires the optional BlueprintManager used by `sophiacode blueprint`.
func (r *Router) SetBlueprintManager(bm BlueprintManager) {
	r.blueprints = bm
}

// SetTaskManager wires the optional Phase 5 TaskManager used by `sophiacode task`.
func (r *Router) SetTaskManager(tm TaskManager) {
	r.tasks = tm
}

// NewRouter constructs a CLI Router.
func NewRouter(
	mapper Mapper,
	initializer Initializer,
	harness HarnessManager,
	server ServerRunner,
	prompter ports.Prompter,
	out, errOut io.Writer,
) *Router {
	return &Router{
		mapper:      mapper,
		initializer: initializer,
		harness:     harness,
		server:      server,
		prompter:    prompter,
		out:         out,
		errOut:      errOut,
		version:     "0.3.1",
	}
}

// SetVersion overrides the version reported by `sophiacode version` and usage output.
func (r *Router) SetVersion(v string) {
	if trimmed := strings.TrimSpace(v); trimmed != "" {
		r.version = trimmed
	}
}

// SetLang sets the default output language for CLI commands when --lang is not passed.
func (r *Router) SetLang(lang string) {
	r.defaultLang = strings.TrimSpace(lang)
}

func (r *Router) resolveLang(flagVal string) domain.Lang {
	if strings.TrimSpace(flagVal) != "" {
		return domain.NormalizeLang(flagVal)
	}
	if strings.TrimSpace(r.defaultLang) != "" {
		return domain.NormalizeLang(r.defaultLang)
	}
	if env := strings.TrimSpace(os.Getenv("SOPHIA_LANG")); env != "" {
		return domain.NormalizeLang(env)
	}
	return domain.LangEN
}

func stripLeadingLangFlag(args []string) (string, []string) {
	var lang string
	i := 0
	for i < len(args) {
		tok := strings.TrimSpace(args[i])
		if tok == "--lang" && i+1 < len(args) {
			lang = strings.TrimSpace(args[i+1])
			i += 2
			continue
		}
		if strings.HasPrefix(tok, "--lang=") {
			lang = strings.TrimSpace(strings.TrimPrefix(tok, "--lang="))
			i++
			continue
		}
		break
	}
	return lang, args[i:]
}

// Execute parses args and runs the selected command, returning 0, 1, or 2.
func (r *Router) Execute(args []string) int {
	leadingLang, remaining := stripLeadingLangFlag(args)
	prevDefault := r.defaultLang
	if leadingLang != "" {
		r.defaultLang = leadingLang
		defer func() { r.defaultLang = prevDefault }()
	}
	lang := r.resolveLang("")

	if len(remaining) == 0 || strings.TrimSpace(remaining[0]) == "" {
		r.printUsage(r.errOut, lang)
		return ExitUsage
	}

	cmd := strings.TrimSpace(remaining[0])
	rest := remaining[1:]

	switch cmd {
	case "help", "-h", "--help":
		r.printUsage(r.out, lang)
		return ExitOK
	case "version", "-v", "--version":
		fmt.Fprintf(r.out, "SophiaCode v%s\n", r.version)
		return ExitOK
	case "map":
		return r.runMap(rest)
	case "init":
		return r.runInit(rest)
	case "harness":
		return r.runHarness(rest)
	case "task":
		return r.runTask(rest)
	case "blueprint":
		return r.runBlueprint(rest)
	case "serve":
		return r.runServe(rest)
	default:
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Comando desconhecido: %q\n\n", cmd)
		} else {
			fmt.Fprintf(r.errOut, "Unknown command: %q\n\n", cmd)
		}
		r.printUsage(r.errOut, lang)
		return ExitUsage
	}
}

func (r *Router) runMap(args []string) int {
	fs := flag.NewFlagSet("map", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	budget := fs.Int("budget", 4000, "Maximum token budget for MAP.md")
	focus := fs.String("focus", "", "Comma-separated terms for 10x rank boost")
	includeTests := fs.Bool("include-tests", false, "Do not penalize test files in ranking")
	dryRun := fs.Bool("dry-run", false, "Preview without writing graph.json or MAP.md")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if r.mapper == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: mapper não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: mapper is not configured")
		}
		return ExitErr
	}

	opts := domain.MapOptions{
		RootDir:      *dir,
		TokenBudget:  *budget,
		FocusTerms:   splitCSV(*focus),
		IncludeTests: *includeTests,
		WriteOutputs: !*dryRun,
		Lang:         string(lang),
	}

	res, err := r.mapper.MapRepo(opts)
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao mapear repositório: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error mapping repository: %v\n", err)
		}
		return ExitErr
	}

	r.printMapSummary(res, *dryRun, lang)
	if *dryRun {
		fmt.Fprintf(r.out, "\n--- PREVIEW MAP.md ---\n%s", res.MarkdownMap)
	}
	return ExitOK
}

func (r *Router) runInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	budget := fs.Int("budget", 4000, "Maximum token budget for MAP.md")
	provider := fs.String("provider", "auto", "AI provider (auto, none, gemini, openai, ollama)")
	model := fs.String("model", "", "AI model name")
	noAI := fs.Bool("no-ai", false, "Run without calling an external LLM")
	nonInteractive := fs.Bool("non-interactive", false, "Accept defaults without interactive prompts")
	maxHotspots := fs.Int("max-hotspots", 8, "Maximum number of hotspots to review during interview")
	force := fs.Bool("force", false, "Overwrite previously detected project purpose")
	noSync := fs.Bool("no-sync", false, "Skip automatic harness bridge sync after init")
	targetsRaw := fs.String("targets", "", "Comma-separated bridge targets to sync (agents,claude,cursor)")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if r.initializer == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: initializer não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: initializer is not configured")
		}
		return ExitErr
	}

	if tp, ok := r.prompter.(*TerminalPrompter); ok {
		tp.SetLang(lang)
	}

	var targets []domain.HarnessTarget
	for _, item := range splitCSV(*targetsRaw) {
		targets = append(targets, domain.HarnessTarget(strings.ToLower(item)))
	}

	opts := domain.InitOptions{
		RootDir:        *dir,
		TokenBudget:    *budget,
		MaxHotspots:    *maxHotspots,
		Provider:       *provider,
		Model:          *model,
		Lang:           string(lang),
		Targets:        targets,
		NoSync:         *noSync,
		NoAI:           *noAI,
		NonInteractive: *nonInteractive,
		Force:          *force,
	}

	res, err := r.initializer.RunInteractive(context.Background(), opts, r.prompter)
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao inicializar repositório: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error initializing repository: %v\n", err)
		}
		return ExitErr
	}

	r.printInitSummary(res, lang)
	return ExitOK
}

func (r *Router) runHarness(args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return r.runHarnessStatus(args)
	}

	sub := strings.TrimSpace(args[0])
	rest := args[1:]
	lang := r.resolveLang("")

	switch sub {
	case "status":
		return r.runHarnessStatus(rest)
	case "sync":
		return r.runHarnessSync(rest)
	case "lesson":
		return r.runHarnessLesson(rest)
	case "mcp":
		return r.runHarnessMCP(rest)
	case "help", "-h", "--help":
		r.printHarnessUsage(r.out, lang)
		return ExitOK
	default:
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Subcomando harness desconhecido: %q\n\n", sub)
		} else {
			fmt.Fprintf(r.errOut, "Unknown harness subcommand: %q\n\n", sub)
		}
		r.printHarnessUsage(r.errOut, lang)
		return ExitUsage
	}
}

func (r *Router) runHarnessStatus(args []string) int {
	fs := flag.NewFlagSet("harness status", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	dir := fs.String("dir", ".", "Repository root directory")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if r.harness == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: harness manager is not configured")
		}
		return ExitErr
	}

	status, err := r.harness.Status(*dir)
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao inspecionar harness: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error inspecting harness: %v\n", err)
		}
		return ExitErr
	}
	r.printHarnessStatus(status, lang)
	return ExitOK
}

func (r *Router) runHarnessSync(args []string) int {
	fs := flag.NewFlagSet("harness sync", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	dir := fs.String("dir", ".", "Repository root directory")
	targetsRaw := fs.String("targets", "", "Comma-separated bridge targets (agents,claude,cursor)")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if r.harness == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: harness manager is not configured")
		}
		return ExitErr
	}

	var targets []domain.HarnessTarget
	for _, item := range splitCSV(*targetsRaw) {
		targets = append(targets, domain.HarnessTarget(strings.ToLower(item)))
	}

	syncOpts := domain.HarnessSyncOptions{
		RootDir:       *dir,
		Targets:       targets,
		EnsureLessons: true,
	}
	if strings.TrimSpace(*langFlag) != "" || strings.TrimSpace(r.defaultLang) != "" || strings.TrimSpace(os.Getenv("SOPHIA_LANG")) != "" {
		syncOpts.Lang = string(lang)
	}

	status, err := r.harness.Sync(syncOpts)
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao sincronizar harness: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error syncing harness: %v\n", err)
		}
		return ExitErr
	}

	if lang.IsPT() {
		fmt.Fprintf(r.out, "Harness sincronizado com sucesso (%s).\n\n", status.ProjectName)
	} else {
		fmt.Fprintf(r.out, "Harness synced successfully (%s).\n\n", status.ProjectName)
	}
	r.printHarnessStatus(status, lang)
	return ExitOK
}

func (r *Router) runHarnessLesson(args []string) int {
	fs := flag.NewFlagSet("harness lesson", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	dir := fs.String("dir", ".", "Repository root directory")
	tag := fs.String("tag", "", "Lesson tag (e.g., GO, AUTH, UI)")
	cause := fs.String("cause", "", "Root cause found")
	action := fs.String("action", "", "Preventive mechanical action")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if strings.TrimSpace(*tag) == "" || strings.TrimSpace(*cause) == "" || strings.TrimSpace(*action) == "" {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro: --tag, --cause e --action são obrigatórios")
		} else {
			fmt.Fprintln(r.errOut, "Error: --tag, --cause, and --action are required")
		}
		return ExitUsage
	}
	if r.harness == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: harness manager is not configured")
		}
		return ExitErr
	}

	err := r.harness.AddLesson(*dir, domain.LessonEntry{
		Tag:    *tag,
		Cause:  *cause,
		Action: *action,
	})
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao registrar lição: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error recording lesson: %v\n", err)
		}
		return ExitErr
	}
	if lang.IsPT() {
		fmt.Fprintf(r.out, "Lição [%s] registrada em .agents/lessons.md\n", strings.ToUpper(strings.TrimSpace(*tag)))
	} else {
		fmt.Fprintf(r.out, "Lesson [%s] recorded in .agents/lessons.md\n", strings.ToUpper(strings.TrimSpace(*tag)))
	}
	return ExitOK
}

func (r *Router) runHarnessMCP(args []string) int {
	lang := r.resolveLang("")
	if len(args) == 0 {
		r.printHarnessUsage(r.errOut, lang)
		return ExitUsage
	}
	sub := strings.TrimSpace(args[0])
	rest := args[1:]

	switch sub {
	case "list":
		fs := flag.NewFlagSet("harness mcp list", flag.ContinueOnError)
		fs.SetOutput(r.errOut)
		dir := fs.String("dir", ".", "Repository root directory")
		langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
		if err := fs.Parse(rest); err != nil {
			return ExitUsage
		}
		lang = r.resolveLang(*langFlag)
		if r.harness == nil {
			if lang.IsPT() {
				fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
			} else {
				fmt.Fprintln(r.errOut, "Internal error: harness manager is not configured")
			}
			return ExitErr
		}
		status, err := r.harness.Status(*dir)
		if err != nil {
			if lang.IsPT() {
				fmt.Fprintf(r.errOut, "Erro ao listar MCPs: %v\n", err)
			} else {
				fmt.Fprintf(r.errOut, "Error listing MCPs: %v\n", err)
			}
			return ExitErr
		}
		r.printMCPs(status.MCPs, lang)
		return ExitOK

	case "add":
		fs := flag.NewFlagSet("harness mcp add", flag.ContinueOnError)
		fs.SetOutput(r.errOut)
		dir := fs.String("dir", ".", "Repository root directory")
		name := fs.String("name", "", "MCP server name")
		command := fs.String("command", "", "Executable command (e.g., npx)")
		argsRaw := fs.String("args", "", "Comma-separated arguments")
		url := fs.String("url", "", "Remote MCP server URL")
		langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
		if err := fs.Parse(rest); err != nil {
			return ExitUsage
		}
		lang = r.resolveLang(*langFlag)
		if strings.TrimSpace(*name) == "" || (strings.TrimSpace(*command) == "" && strings.TrimSpace(*url) == "") {
			if lang.IsPT() {
				fmt.Fprintln(r.errOut, "Erro: --name e (--command ou --url) são obrigatórios")
			} else {
				fmt.Fprintln(r.errOut, "Error: --name and (--command or --url) are required")
			}
			return ExitUsage
		}
		if r.harness == nil {
			if lang.IsPT() {
				fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
			} else {
				fmt.Fprintln(r.errOut, "Internal error: harness manager is not configured")
			}
			return ExitErr
		}
		err := r.harness.AddProjectMCP(*dir, domain.MCPAddInput{
			Name:    *name,
			Command: *command,
			Args:    splitCSV(*argsRaw),
			URL:     *url,
		})
		if err != nil {
			if lang.IsPT() {
				fmt.Fprintf(r.errOut, "Erro ao adicionar MCP: %v\n", err)
			} else {
				fmt.Fprintf(r.errOut, "Error adding MCP: %v\n", err)
			}
			return ExitErr
		}
		if lang.IsPT() {
			fmt.Fprintf(r.out, "MCP %q salvo em .mcp.json\n", strings.TrimSpace(*name))
		} else {
			fmt.Fprintf(r.out, "MCP %q saved to .mcp.json\n", strings.TrimSpace(*name))
		}
		return ExitOK

	case "remove":
		fs := flag.NewFlagSet("harness mcp remove", flag.ContinueOnError)
		fs.SetOutput(r.errOut)
		dir := fs.String("dir", ".", "Repository root directory")
		name := fs.String("name", "", "MCP server name")
		langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
		if err := fs.Parse(rest); err != nil {
			return ExitUsage
		}
		lang = r.resolveLang(*langFlag)
		if strings.TrimSpace(*name) == "" {
			if lang.IsPT() {
				fmt.Fprintln(r.errOut, "Erro: --name é obrigatório")
			} else {
				fmt.Fprintln(r.errOut, "Error: --name is required")
			}
			return ExitUsage
		}
		if r.harness == nil {
			if lang.IsPT() {
				fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
			} else {
				fmt.Fprintln(r.errOut, "Internal error: harness manager is not configured")
			}
			return ExitErr
		}
		removed, err := r.harness.RemoveProjectMCP(*dir, *name)
		if err != nil {
			if lang.IsPT() {
				fmt.Fprintf(r.errOut, "Erro ao remover MCP: %v\n", err)
			} else {
				fmt.Fprintf(r.errOut, "Error removing MCP: %v\n", err)
			}
			return ExitErr
		}
		if !removed {
			if lang.IsPT() {
				fmt.Fprintf(r.out, "MCP %q não encontrado em .mcp.json\n", strings.TrimSpace(*name))
			} else {
				fmt.Fprintf(r.out, "MCP %q not found in .mcp.json\n", strings.TrimSpace(*name))
			}
			return ExitOK
		}
		if lang.IsPT() {
			fmt.Fprintf(r.out, "MCP %q removido de .mcp.json\n", strings.TrimSpace(*name))
		} else {
			fmt.Fprintf(r.out, "MCP %q removed from .mcp.json\n", strings.TrimSpace(*name))
		}
		return ExitOK

	default:
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Subcomando mcp desconhecido: %q\n\n", sub)
		} else {
			fmt.Fprintf(r.errOut, "Unknown mcp subcommand: %q\n\n", sub)
		}
		r.printHarnessUsage(r.errOut, lang)
		return ExitUsage
	}
}

func (r *Router) printHarnessStatus(st *domain.HarnessStatus, lang domain.Lang) {
	if st == nil {
		return
	}
	pt := lang.IsPT()
	fmt.Fprintf(r.out, "SophiaCode Harness Status — %s\n", st.ProjectName)

	missingLabel := "missing"
	if pt {
		missingLabel = "ausente"
	}
	mapState := missingLabel
	if st.HasMap {
		mapState = fmt.Sprintf("~%d tokens (%d bytes)", st.MapTokens, st.MapSizeBytes)
	}
	lessonsState := missingLabel
	if st.HasLessons {
		lessonsState = fmt.Sprintf("~%d tokens (%d bytes)", st.LessonsTokens, st.LessonsSizeBytes)
	}
	fmt.Fprintf(r.out, "  MAP.md: %s | lessons.md: %s\n", mapState, lessonsState)

	fmt.Fprintln(r.out, "  Bridges:")
	for _, br := range st.Bridges {
		state := missingLabel
		if br.Exists && br.Managed {
			if pt {
				state = fmt.Sprintf("gerenciada (~%d tokens)", br.EstimatedTokens)
			} else {
				state = fmt.Sprintf("managed (~%d tokens)", br.EstimatedTokens)
			}
		} else if br.Exists {
			if pt {
				state = fmt.Sprintf("existente sem bloco SophiaCode (~%d tokens)", br.EstimatedTokens)
			} else {
				state = fmt.Sprintf("present without SophiaCode block (~%d tokens)", br.EstimatedTokens)
			}
		}
		fmt.Fprintf(r.out, "    - %-12s (%s): %s\n", br.FilePath, br.Target, state)
	}

	fmt.Fprintf(r.out, "  Rules (%d):\n", len(st.Rules))
	for _, rl := range st.Rules {
		flagStr := "ok"
		if rl.OverLimit {
			if pt {
				flagStr = "VIOLACAO >24KB"
			} else {
				flagStr = "VIOLATION >24KB"
			}
		} else if rl.OverWarn {
			if pt {
				flagStr = "AVISO >18KB"
			} else {
				flagStr = "WARN >18KB"
			}
		}
		fmt.Fprintf(r.out, "    - %-24s %6d bytes (~%d tokens) [%s]\n", rl.Name, rl.SizeBytes, rl.EstimatedTokens, flagStr)
	}

	fmt.Fprintf(r.out, "  Skills (%d):\n", len(st.Skills))
	for _, sk := range st.Skills {
		fmt.Fprintf(r.out, "    - %s (%s)\n", sk.Name, sk.Path)
	}

	r.printMCPs(st.MCPs, lang)

	if pt {
		budgetState := "DENTRO DO ORCAMENTO"
		if !st.Budget.WithinBudget {
			budgetState = "ACIMA DO LIMITE"
		}
		fmt.Fprintf(r.out, "  Orçamento Always-On: ~%d / %d tokens [%s]\n",
			st.Budget.AlwaysOnTokens, st.Budget.MaxAlwaysOnTokens, budgetState)
		for _, w := range st.Budget.Warnings {
			fmt.Fprintf(r.out, "    ! Aviso: %s\n", w)
		}
		for _, v := range st.Budget.Violations {
			fmt.Fprintf(r.out, "    X Violação: %s\n", v)
		}
		return
	}

	budgetState := "WITHIN BUDGET"
	if !st.Budget.WithinBudget {
		budgetState = "OVER LIMIT"
	}
	fmt.Fprintf(r.out, "  Always-On Budget: ~%d / %d tokens [%s]\n",
		st.Budget.AlwaysOnTokens, st.Budget.MaxAlwaysOnTokens, budgetState)
	for _, w := range st.Budget.Warnings {
		fmt.Fprintf(r.out, "    ! Warning: %s\n", w)
	}
	for _, v := range st.Budget.Violations {
		fmt.Fprintf(r.out, "    X Violation: %s\n", v)
	}
}

func (r *Router) printMCPs(mcps []domain.MCPServer, lang domain.Lang) {
	if lang.IsPT() {
		fmt.Fprintf(r.out, "  MCPs conectados (%d):\n", len(mcps))
	} else {
		fmt.Fprintf(r.out, "  Connected MCPs (%d):\n", len(mcps))
	}
	for _, m := range mcps {
		target := m.Command
		if m.URL != "" {
			target = m.URL
		}
		envInfo := ""
		if len(m.EnvKeys) > 0 {
			envInfo = fmt.Sprintf(" | envKeys=[%s]", strings.Join(m.EnvKeys, ","))
		}
		fmt.Fprintf(r.out, "    - %-18s [%s/%s] %s%s\n", m.Name, m.Scope, m.Source, target, envInfo)
	}
}

func (r *Router) printInitSummary(res *domain.InitResult, lang domain.Lang) {
	if res == nil {
		return
	}
	pt := lang.IsPT()
	r.printMapSummary(res.MapResult, false, lang)

	aiMode := "local heuristic (offline)"
	if pt {
		aiMode = "heurístico local (offline)"
	}
	if res.UsedAI && res.Config != nil {
		aiMode = fmt.Sprintf("%s (%s)", res.Config.AI.Provider, res.Config.AI.Model)
	}
	if pt {
		fmt.Fprintf(r.out, "  IA: %s\n", aiMode)
		if res.AIWarning != "" {
			fmt.Fprintf(r.out, "  Aviso IA: %s\n", res.AIWarning)
		}
		fmt.Fprintf(r.out, "  Hotspots classificados: %d protegidos | %d dívida técnica | %d pendentes\n",
			res.ProtectedCount, res.TechDebtCount, res.PendingCount)
		fmt.Fprintln(r.out, "  Arquivos gerados:")
	} else {
		fmt.Fprintf(r.out, "  AI: %s\n", aiMode)
		if res.AIWarning != "" {
			fmt.Fprintf(r.out, "  AI Warning: %s\n", res.AIWarning)
		}
		fmt.Fprintf(r.out, "  Hotspots classified: %d protected | %d tech debt | %d pending\n",
			res.ProtectedCount, res.TechDebtCount, res.PendingCount)
		fmt.Fprintln(r.out, "  Files generated:")
	}
	fmt.Fprintln(r.out, "    - .sophiacode/config.json")
	fmt.Fprintln(r.out, "    - .sophiacode/graph.json")
	fmt.Fprintln(r.out, "    - .agents/MAP.md")
	for _, rulePath := range res.RulesWritten {
		fmt.Fprintf(r.out, "    - %s\n", rulePath)
	}

	if res.HarnessStatus != nil {
		st := res.HarnessStatus
		if pt {
			fmt.Fprintln(r.out, "  Harness sincronizado:")
		} else {
			fmt.Fprintln(r.out, "  Harness synced:")
		}
		for _, br := range st.Bridges {
			if br.Exists && br.Managed {
				fmt.Fprintf(r.out, "    - %s\n", br.FilePath)
			}
		}
		if st.HasLessons {
			fmt.Fprintln(r.out, "    - .agents/lessons.md")
		}
		for _, rl := range st.Rules {
			if rl.Name == "workflow.md" {
				fmt.Fprintln(r.out, "    - .agents/rules/workflow.md")
			}
		}
		for _, sk := range st.Skills {
			if sk.Name == "delivery-validation" {
				fmt.Fprintln(r.out, "    - .agents/skills/delivery-validation/SKILL.md")
			}
		}
		budgetState := "WITHIN BUDGET"
		if pt {
			budgetState = "DENTRO DO ORCAMENTO"
		}
		if !st.Budget.WithinBudget {
			budgetState = "OVER LIMIT"
			if pt {
				budgetState = "ACIMA DO LIMITE"
			}
		}
		if pt {
			fmt.Fprintf(r.out, "  Orçamento Always-On: ~%d / %d tokens [%s]\n",
				st.Budget.AlwaysOnTokens, st.Budget.MaxAlwaysOnTokens, budgetState)
			fmt.Fprintln(r.out, "\nPróximos passos:")
			fmt.Fprintln(r.out, "  - sophiacode harness status   # Inspecionar pontes, regras, skills e MCPs")
			fmt.Fprintln(r.out, "  - sophiacode serve            # Iniciar API REST JSON + SSE local")
		} else {
			fmt.Fprintf(r.out, "  Always-On Budget: ~%d / %d tokens [%s]\n",
				st.Budget.AlwaysOnTokens, st.Budget.MaxAlwaysOnTokens, budgetState)
			fmt.Fprintln(r.out, "\nNext steps:")
			fmt.Fprintln(r.out, "  - sophiacode harness status   # Inspect bridges, rules, skills, and MCPs")
			fmt.Fprintln(r.out, "  - sophiacode serve            # Start the local REST JSON + SSE API")
		}
	}
}

func (r *Router) printMapSummary(res *domain.MapResult, dryRun bool, lang domain.Lang) {
	if res == nil || res.Graph == nil {
		return
	}
	pt := lang.IsPT()
	symbolCount := 0
	for _, n := range res.Graph.Nodes {
		symbolCount += len(n.Symbols)
	}
	stack := "Not detected"
	if pt {
		stack = "Não detectada"
	}
	if len(res.Graph.DetectedStack) > 0 {
		stack = strings.Join(res.Graph.DetectedStack, ", ")
	}
	if pt {
		mode := "gravado em .sophiacode/graph.json e .agents/MAP.md"
		if dryRun {
			mode = "dry-run (nenhum arquivo gravado)"
		}
		fmt.Fprintf(r.out, "SophiaCode Map (%s) — %s\n", res.Graph.RootName, mode)
		fmt.Fprintf(r.out, "  Stack: %s\n", stack)
		fmt.Fprintf(r.out, "  Arquivos: %d | Símbolos: %d | Arestas: %d | Hotspots: %d\n",
			res.Graph.TotalFiles, symbolCount, len(res.Graph.Edges), len(res.Graph.Hotspots))
		fmt.Fprintf(r.out, "  MAP.md: ~%d tokens (%d arquivos incluídos, %d omitidos)\n",
			res.EstimatedTokens, res.IncludedFiles, res.OmittedFiles)
		return
	}

	mode := "saved to .sophiacode/graph.json and .agents/MAP.md"
	if dryRun {
		mode = "dry-run (no files written)"
	}
	fmt.Fprintf(r.out, "SophiaCode Map (%s) — %s\n", res.Graph.RootName, mode)
	fmt.Fprintf(r.out, "  Stack: %s\n", stack)
	fmt.Fprintf(r.out, "  Files: %d | Symbols: %d | Edges: %d | Hotspots: %d\n",
		res.Graph.TotalFiles, symbolCount, len(res.Graph.Edges), len(res.Graph.Hotspots))
	fmt.Fprintf(r.out, "  MAP.md: ~%d tokens (%d files included, %d omitted)\n",
		res.EstimatedTokens, res.IncludedFiles, res.OmittedFiles)
}

func (r *Router) runServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	addr := fs.String("addr", "127.0.0.1:4173", "Local HTTP address (host:port)")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if r.server == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: servidor HTTP não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: HTTP server is not configured")
		}
		return ExitErr
	}

	if lang.IsPT() {
		fmt.Fprintf(r.out, "SophiaCode API Server rodando em http://%s (repo: %s)\n", *addr, *dir)
	} else {
		fmt.Fprintf(r.out, "SophiaCode API Server listening on http://%s (repo: %s)\n", *addr, *dir)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := r.server.Serve(ctx, *dir, *addr); err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro no servidor HTTP: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "HTTP server error: %v\n", err)
		}
		return ExitErr
	}
	return ExitOK
}

func (r *Router) runTask(args []string) int {
	lang := r.resolveLang("")
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return r.runTaskList(args)
	}

	sub := strings.TrimSpace(args[0])
	rest := args[1:]

	switch sub {
	case "new", "generate":
		return r.runTaskNew(rest)
	case "list", "ls":
		return r.runTaskList(rest)
	case "show", "get":
		return r.runTaskShow(rest)
	case "move":
		return r.runTaskMove(rest)
	case "check", "toggle":
		return r.runTaskCheck(rest)
	case "archive":
		return r.runTaskArchive(rest)
	case "help", "-h", "--help":
		r.printTaskUsage(r.out, lang)
		return ExitOK
	default:
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Subcomando task desconhecido: %q\n\n", sub)
		} else {
			fmt.Fprintf(r.errOut, "Unknown task subcommand: %q\n\n", sub)
		}
		r.printTaskUsage(r.errOut, lang)
		return ExitUsage
	}
}

func (r *Router) runTaskNew(args []string) int {
	fs := flag.NewFlagSet("task new", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	slug := fs.String("slug", "", "Optional custom spec slug")
	focus := fs.String("focus", "", "Comma-separated terms to boost candidate files")
	provider := fs.String("provider", "auto", "AI provider (auto, none, gemini, openai, ollama)")
	model := fs.String("model", "", "AI model name")
	noAI := fs.Bool("no-ai", false, "Run local heuristic generator without calling an external LLM")
	dryRun := fs.Bool("dry-run", false, "Preview spec and tasks without saving files")
	requestFlag := fs.String("request", "", "Feature or change description")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)

	req := strings.TrimSpace(*requestFlag)
	if req == "" && fs.NArg() > 0 {
		req = strings.TrimSpace(strings.Join(fs.Args(), " "))
	}
	if req == "" {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro: descreva a feature ou alteração (ex.: sophiacode task new \"implementar login OAuth\")")
		} else {
			fmt.Fprintln(r.errOut, "Error: provide a feature or change description (e.g., sophiacode task new \"implement OAuth login\")")
		}
		return ExitUsage
	}
	if r.tasks == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: task manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: task manager is not configured")
		}
		return ExitErr
	}

	res, err := r.tasks.Generate(context.Background(), domain.TaskGenerateOptions{
		RootDir:    *dir,
		Request:    req,
		Slug:       *slug,
		FocusTerms: splitCSV(*focus),
		Provider:   *provider,
		Model:      *model,
		NoAI:       *noAI,
		DryRun:     *dryRun,
		Lang:       string(lang),
	})
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao gerar tasks: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error generating tasks: %v\n", err)
		}
		return ExitErr
	}

	r.printTaskGenerateResult(res, lang)
	return ExitOK
}

func (r *Router) runTaskList(args []string) int {
	fs := flag.NewFlagSet("task list", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	statusFilter := fs.String("status", "", "Filter by status (active or archived)")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if r.tasks == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: task manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: task manager is not configured")
		}
		return ExitErr
	}

	summaries, err := r.tasks.List(*dir, *statusFilter)
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao listar specs: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error listing specs: %v\n", err)
		}
		return ExitErr
	}
	if len(summaries) == 0 {
		if lang.IsPT() {
			fmt.Fprintln(r.out, "Nenhuma spec encontrada em .agents/specs/.")
		} else {
			fmt.Fprintln(r.out, "No specs found in .agents/specs/.")
		}
		return ExitOK
	}

	if lang.IsPT() {
		fmt.Fprintf(r.out, "Specs (%d):\n", len(summaries))
	} else {
		fmt.Fprintf(r.out, "Specs (%d):\n", len(summaries))
	}
	for _, s := range summaries {
		fmt.Fprintf(r.out, "  - %-28s [%-8s] %d/%d done — %s\n", s.Slug, s.Status, s.DoneCount, s.TaskCount, s.Title)
	}
	return ExitOK
}

func (r *Router) runTaskShow(args []string) int {
	fs := flag.NewFlagSet("task show", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	slugFlag := fs.String("slug", "", "Spec slug")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	slug := strings.TrimSpace(*slugFlag)
	if slug == "" && fs.NArg() > 0 {
		slug = strings.TrimSpace(fs.Arg(0))
	}
	if slug == "" {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro: --slug (ou argumento posicional) é obrigatório")
		} else {
			fmt.Fprintln(r.errOut, "Error: --slug (or positional argument) is required")
		}
		return ExitUsage
	}
	if r.tasks == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: task manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: task manager is not configured")
		}
		return ExitErr
	}

	board, err := r.tasks.Get(*dir, slug)
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao carregar spec: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error loading spec: %v\n", err)
		}
		return ExitErr
	}

	r.printSpecBoard(board, lang)
	return ExitOK
}

func (r *Router) runTaskMove(args []string) int {
	fs := flag.NewFlagSet("task move", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	slug := fs.String("slug", "", "Spec slug")
	taskID := fs.String("id", "", "Task ID (e.g., T-1)")
	toCol := fs.String("to", "", "Target column (backlog|todo|in_progress|review|done)")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if strings.TrimSpace(*slug) == "" || strings.TrimSpace(*taskID) == "" || strings.TrimSpace(*toCol) == "" {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro: --slug, --id e --to são obrigatórios")
		} else {
			fmt.Fprintln(r.errOut, "Error: --slug, --id, and --to are required")
		}
		return ExitUsage
	}
	if r.tasks == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: task manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: task manager is not configured")
		}
		return ExitErr
	}

	col := domain.TaskColumn(strings.ToLower(strings.TrimSpace(*toCol)))
	if _, err := r.tasks.MoveTask(*dir, *slug, *taskID, col); err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao mover tarefa: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error moving task: %v\n", err)
		}
		return ExitErr
	}
	if lang.IsPT() {
		fmt.Fprintf(r.out, "Tarefa %s movida para %s (%s)\n", strings.ToUpper(strings.TrimSpace(*taskID)), col, strings.TrimSpace(*slug))
	} else {
		fmt.Fprintf(r.out, "Task %s moved to %s (%s)\n", strings.ToUpper(strings.TrimSpace(*taskID)), col, strings.TrimSpace(*slug))
	}
	return ExitOK
}

func (r *Router) runTaskCheck(args []string) int {
	fs := flag.NewFlagSet("task check", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	slug := fs.String("slug", "", "Spec slug")
	subtaskID := fs.String("subtask", "", "Subtask ID (e.g., ST-1.1)")
	undone := fs.Bool("undone", false, "Mark subtask as not done")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if strings.TrimSpace(*slug) == "" || strings.TrimSpace(*subtaskID) == "" {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro: --slug e --subtask são obrigatórios")
		} else {
			fmt.Fprintln(r.errOut, "Error: --slug and --subtask are required")
		}
		return ExitUsage
	}
	if r.tasks == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: task manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: task manager is not configured")
		}
		return ExitErr
	}

	done := !*undone
	if _, err := r.tasks.ToggleSubtask(*dir, *slug, *subtaskID, done); err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao atualizar subtask: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error updating subtask: %v\n", err)
		}
		return ExitErr
	}

	state := "done"
	if !done {
		state = "todo"
	}
	if lang.IsPT() {
		fmt.Fprintf(r.out, "Subtask %s marcada como %s (%s)\n", strings.ToUpper(strings.TrimSpace(*subtaskID)), state, strings.TrimSpace(*slug))
	} else {
		fmt.Fprintf(r.out, "Subtask %s marked %s (%s)\n", strings.ToUpper(strings.TrimSpace(*subtaskID)), state, strings.TrimSpace(*slug))
	}
	return ExitOK
}

func (r *Router) runTaskArchive(args []string) int {
	fs := flag.NewFlagSet("task archive", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Repository root directory")
	slugFlag := fs.String("slug", "", "Spec slug")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	slug := strings.TrimSpace(*slugFlag)
	if slug == "" && fs.NArg() > 0 {
		slug = strings.TrimSpace(fs.Arg(0))
	}
	if slug == "" {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro: --slug (ou argumento posicional) é obrigatório")
		} else {
			fmt.Fprintln(r.errOut, "Error: --slug (or positional argument) is required")
		}
		return ExitUsage
	}
	if r.tasks == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: task manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: task manager is not configured")
		}
		return ExitErr
	}

	if err := r.tasks.Archive(*dir, slug); err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao arquivar spec: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error archiving spec: %v\n", err)
		}
		return ExitErr
	}
	if lang.IsPT() {
		fmt.Fprintf(r.out, "Spec %q arquivada em .agents/specs/archive/%s\n", slug, slug)
	} else {
		fmt.Fprintf(r.out, "Spec %q archived to .agents/specs/archive/%s\n", slug, slug)
	}
	return ExitOK
}

func (r *Router) printTaskGenerateResult(res *domain.TaskGenerateResult, lang domain.Lang) {
	if res == nil || res.Board == nil {
		return
	}
	pt := lang.IsPT()
	b := res.Board

	mode := "local heuristic (offline)"
	if pt {
		mode = "heurístico local (offline)"
	}
	if res.UsedAI {
		mode = "BYOK AI"
		if pt {
			mode = "IA BYOK"
		}
	}

	if pt {
		state := "dry-run (nenhum arquivo gravado)"
		if res.Saved {
			state = fmt.Sprintf("salvo em .agents/specs/active/%s/", b.Slug)
		}
		fmt.Fprintf(r.out, "SophiaCode Spec (%s) — %s\n", b.Slug, state)
		fmt.Fprintf(r.out, "  Título: %s | Modo: %s | Tarefas: %d\n", b.Title, mode, len(b.Tasks))
		if res.AIWarning != "" {
			fmt.Fprintf(r.out, "  Aviso IA: %s\n", res.AIWarning)
		}
		if len(res.MatchedFiles) > 0 {
			fmt.Fprintf(r.out, "  Arquivos-alvo detectados: %s\n", strings.Join(res.MatchedFiles, ", "))
		}
		if len(res.ProtectedHits) > 0 {
			fmt.Fprintf(r.out, "  ! Legado protegido: %s\n", strings.Join(res.ProtectedHits, ", "))
		}
		if len(res.Tier2ContractHits) > 0 {
			fmt.Fprintf(r.out, "  ! Contratos Tier 2: %s\n", strings.Join(res.Tier2ContractHits, ", "))
		}
		if res.FrontendUIReuseTip {
			fmt.Fprintln(r.out, "  Dica UI: reutilize primitivos existentes em components/ui/ antes de criar novos.")
		}
	} else {
		state := "dry-run (no files written)"
		if res.Saved {
			state = fmt.Sprintf("saved to .agents/specs/active/%s/", b.Slug)
		}
		fmt.Fprintf(r.out, "SophiaCode Spec (%s) — %s\n", b.Slug, state)
		fmt.Fprintf(r.out, "  Title: %s | Mode: %s | Tasks: %d\n", b.Title, mode, len(b.Tasks))
		if res.AIWarning != "" {
			fmt.Fprintf(r.out, "  AI Warning: %s\n", res.AIWarning)
		}
		if len(res.MatchedFiles) > 0 {
			fmt.Fprintf(r.out, "  Matched files: %s\n", strings.Join(res.MatchedFiles, ", "))
		}
		if len(res.ProtectedHits) > 0 {
			fmt.Fprintf(r.out, "  ! Protected legacy: %s\n", strings.Join(res.ProtectedHits, ", "))
		}
		if len(res.Tier2ContractHits) > 0 {
			fmt.Fprintf(r.out, "  ! Tier 2 contracts: %s\n", strings.Join(res.Tier2ContractHits, ", "))
		}
		if res.FrontendUIReuseTip {
			fmt.Fprintln(r.out, "  UI tip: reuse existing primitives in components/ui/ before creating new ones.")
		}
	}

	fmt.Fprintln(r.out)
	r.printSpecBoard(b, lang)
}

func (r *Router) printSpecBoard(b *domain.SpecBoard, lang domain.Lang) {
	if b == nil {
		return
	}
	fmt.Fprintf(r.out, "Spec: %s (%s) [%s]\n", b.Title, b.Slug, b.Status)
	for _, t := range b.Tasks {
		tier := ""
		if t.RiskTier != "" {
			tier = fmt.Sprintf(" [%s]", strings.ToUpper(string(t.RiskTier)))
		}
		fmt.Fprintf(r.out, "  - [%s] %s (%s)%s\n", t.ID, t.Title, t.Column, tier)
		if len(t.TargetFiles) > 0 {
			label := "Files"
			if lang.IsPT() {
				label = "Arquivos"
			}
			fmt.Fprintf(r.out, "      %s: %s\n", label, strings.Join(t.TargetFiles, ", "))
		}
		for _, note := range t.PreservationNotes {
			fmt.Fprintf(r.out, "      ! %s\n", note)
		}
		for _, st := range t.Subtasks {
			mark := " "
			if st.Done {
				mark = "x"
			}
			fmt.Fprintf(r.out, "      [%s] %s %s\n", mark, st.ID, st.Title)
		}
	}
}

func (r *Router) printTaskUsage(w io.Writer, lang domain.Lang) {
	if lang.IsPT() {
		fmt.Fprint(w, `Uso: sophiacode task <subcomando> [flags]

Subcomandos:
  new     [--dir .] [--slug S] [--focus a,b] [--no-ai] [--dry-run] "<feature>"
          Quebra uma feature/alteração em Spec + Tasks verticais + Subtasks
  list    [--dir .] [--status active|archived]     Lista specs e progresso
  show    [--dir .] <slug>                         Exibe tasks, risco, preservação e subtasks
  move    [--dir .] --slug S --id T-1 --to COL     Move task (backlog|todo|in_progress|review|done)
  check   [--dir .] --slug S --subtask ST-1.1 [--undone]
          Marca ou desmarca uma subtask em tasks.json e tasks.md
  archive [--dir .] <slug>                         Move spec para .agents/specs/archive/
`)
		return
	}
	fmt.Fprint(w, `Usage: sophiacode task <subcommand> [flags]

Subcommands:
  new     [--dir .] [--slug S] [--focus a,b] [--no-ai] [--dry-run] "<feature>"
          Decompose a feature or change into a Spec + vertical Tasks + Subtasks
  list    [--dir .] [--status active|archived]     List specs and task progress
  show    [--dir .] <slug>                         Show tasks, risk tier, preservation notes & subtasks
  move    [--dir .] --slug S --id T-1 --to COL     Move task (backlog|todo|in_progress|review|done)
  check   [--dir .] --slug S --subtask ST-1.1 [--undone]
          Mark or unmark a subtask in tasks.json and tasks.md
  archive [--dir .] <slug>                         Move spec to .agents/specs/archive/
`)
}

func (r *Router) runBlueprint(args []string) int {
	lang := r.resolveLang("")
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return r.runBlueprintList(args)
	}

	sub := strings.TrimSpace(args[0])
	rest := args[1:]

	switch sub {
	case "list", "ls":
		return r.runBlueprintList(rest)
	case "validate", "check":
		return r.runBlueprintValidate(rest)
	case "help", "-h", "--help":
		r.printBlueprintUsage(r.out, lang)
		return ExitOK
	default:
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Subcomando blueprint desconhecido: %q\n\n", sub)
		} else {
			fmt.Fprintf(r.errOut, "Unknown blueprint subcommand: %q\n\n", sub)
		}
		r.printBlueprintUsage(r.errOut, lang)
		return ExitUsage
	}
}

func (r *Router) runBlueprintList(args []string) int {
	fs := flag.NewFlagSet("blueprint list", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	dir := fs.String("dir", ".", "Repository root directory (also checks .sophiacode/blueprints/)")
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if r.blueprints == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: blueprint manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: blueprint manager is not configured")
		}
		return ExitErr
	}

	bps, err := r.blueprints.List(*dir)
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Erro ao listar blueprints: %v\n", err)
		} else {
			fmt.Fprintf(r.errOut, "Error listing blueprints: %v\n", err)
		}
		return ExitErr
	}

	if lang.IsPT() {
		fmt.Fprintf(r.out, "Blueprints de Linguagem (%d):\n", len(bps))
	} else {
		fmt.Fprintf(r.out, "Language Blueprints (%d):\n", len(bps))
	}
	for _, bp := range bps {
		fmt.Fprintf(r.out, "  - %-16s %-20s ext=[%s] dangers=%d rules=%d\n",
			bp.ID, bp.Name, strings.Join(bp.Extensions, ","), len(bp.DangerPatterns), len(bp.PreservationRules))
	}
	return ExitOK
}

func (r *Router) runBlueprintValidate(args []string) int {
	fs := flag.NewFlagSet("blueprint validate", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	langFlag := fs.String("lang", "", "Output language (en or pt; defaults to SOPHIA_LANG or en)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	lang := r.resolveLang(*langFlag)
	if fs.NArg() == 0 || strings.TrimSpace(fs.Arg(0)) == "" {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro: informe o caminho do arquivo JSON (ex.: sophiacode blueprint validate blueprints/rust.json)")
		} else {
			fmt.Fprintln(r.errOut, "Error: provide a blueprint JSON path (e.g., sophiacode blueprint validate blueprints/rust.json)")
		}
		return ExitUsage
	}
	if r.blueprints == nil {
		if lang.IsPT() {
			fmt.Fprintln(r.errOut, "Erro interno: blueprint manager não configurado")
		} else {
			fmt.Fprintln(r.errOut, "Internal error: blueprint manager is not configured")
		}
		return ExitErr
	}

	filePath := strings.TrimSpace(fs.Arg(0))
	bp, err := r.blueprints.ValidateFile(filePath)
	if err != nil {
		if lang.IsPT() {
			fmt.Fprintf(r.errOut, "Blueprint inválido (%s): %v\n", filePath, err)
		} else {
			fmt.Fprintf(r.errOut, "Invalid blueprint (%s): %v\n", filePath, err)
		}
		return ExitErr
	}
	if lang.IsPT() {
		fmt.Fprintf(r.out, "Blueprint válido: %s (%s) — %d padrões de risco, %d regras de preservação\n",
			bp.ID, bp.Name, len(bp.DangerPatterns), len(bp.PreservationRules))
	} else {
		fmt.Fprintf(r.out, "Valid blueprint: %s (%s) — %d danger patterns, %d preservation rules\n",
			bp.ID, bp.Name, len(bp.DangerPatterns), len(bp.PreservationRules))
	}
	return ExitOK
}

func (r *Router) printBlueprintUsage(w io.Writer, lang domain.Lang) {
	if lang.IsPT() {
		fmt.Fprint(w, `Uso: sophiacode blueprint <subcomando> [flags]

Subcomandos:
  list     [--dir .]              Lista blueprints embutidos e locais (.sophiacode/blueprints/)
  validate <arquivo.json>         Valida schema, regex RE2 e exemplos match/non-match
`)
		return
	}
	fmt.Fprint(w, `Usage: sophiacode blueprint <subcommand> [flags]

Subcommands:
  list     [--dir .]              List built-in and local (.sophiacode/blueprints/) blueprints
  validate <file.json>            Validate schema, RE2 regexes, and match/non-match examples
`)
}

func (r *Router) printHarnessUsage(w io.Writer, lang domain.Lang) {
	if lang.IsPT() {
		fmt.Fprint(w, `Uso: sophiacode harness <subcomando> [flags]

Subcomandos:
  status [--dir .]                                Exibe bridges, rules, skills, MCPs e orçamento
  sync   [--dir .] [--targets agents,claude,cursor] Sincroniza pontes na raiz e defaults de .agents/
  lesson [--dir .] --tag TAG --cause X --action Y Registra uma lição em .agents/lessons.md
  mcp list   [--dir .]                            Lista MCPs do projeto e do ambiente
  mcp add    [--dir .] --name N [--command C --args a,b | --url U]
  mcp remove [--dir .] --name N                   Remove servidor MCP de .mcp.json
`)
		return
	}
	fmt.Fprint(w, `Usage: sophiacode harness <subcommand> [flags]

Subcommands:
  status [--dir .]                                Show bridges, rules, skills, MCPs, and token budget
  sync   [--dir .] [--targets agents,claude,cursor] Sync root bridges and .agents/ defaults
  lesson [--dir .] --tag TAG --cause X --action Y Record a lesson in .agents/lessons.md
  mcp list   [--dir .]                            List project and environment MCP servers
  mcp add    [--dir .] --name N [--command C --args a,b | --url U]
  mcp remove [--dir .] --name N                   Remove an MCP server from .mcp.json
`)
}

func (r *Router) printUsage(w io.Writer, lang domain.Lang) {
	if lang.IsPT() {
		fmt.Fprintf(w, `SophiaCode v%s — Facilitador Universal de Harness, Contexto e Memória

Uso:
  sophiacode [--lang en|pt] <comando> [flags]

Comandos disponíveis:
  init      Mapeia o repo, interroga lacunas/legado, gera regras e sincroniza pontes em 1 passo
            Flags: --dir, --budget, --provider (auto|none|gemini|openai|ollama),
                   --model, --no-ai, --non-interactive, --max-hotspots, --force,
                   --no-sync, --targets, --lang
  map       Varre o repositório, extrai símbolos/dependências, calcula PageRank e gera .agents/MAP.md
            Flags: --dir, --budget, --focus, --include-tests, --dry-run, --lang
  harness   Gerencia .agents/ (rules, skills, lessons), pontes (AGENTS/CLAUDE/Cursor), MCPs e orçamento
            Subcomandos: status | sync | lesson | mcp (list|add|remove)
  task      Gera e gerencia specs, tasks verticais e subtasks em .agents/specs/
            Subcomandos: new | list | show | move | check | archive
  blueprint Lista e valida blueprints declarativos de linguagens (JSON, zero tokens)
            Subcomandos: list | validate
  serve     Inicia a API REST JSON + SSE local para consumo da Web UI
            Flags: --dir (.), --addr (127.0.0.1:4173), --lang
  version   Exibe a versão do SophiaCode
  help      Exibe esta ajuda
`, r.version)
		return
	}
	fmt.Fprintf(w, `SophiaCode v%s — Universal AI Agent Harness, Context & Memory Configurator

Usage:
  sophiacode [--lang en|pt] <command> [flags]

Available commands:
  init      Map repo, interview gaps/legacy, generate rules, and sync agent bridges in 1 step
            Flags: --dir, --budget, --provider (auto|none|gemini|openai|ollama),
                   --model, --no-ai, --non-interactive, --max-hotspots, --force,
                   --no-sync, --targets, --lang
  map       Scan repository, extract symbols/deps, compute PageRank, and generate .agents/MAP.md
            Flags: --dir, --budget, --focus, --include-tests, --dry-run, --lang
  harness   Manage .agents/ (rules, skills, lessons), bridges (AGENTS/CLAUDE/Cursor), MCPs & budget
            Subcommands: status | sync | lesson | mcp (list|add|remove)
  task      Generate and manage specs, vertical tasks & subtasks under .agents/specs/
            Subcommands: new | list | show | move | check | archive
  blueprint List and validate declarative language blueprints (JSON, zero token bloat)
            Subcommands: list | validate
  serve     Start the local REST JSON + SSE API server for Web UI consumption
            Flags: --dir (.), --addr (127.0.0.1:4173), --lang
  version   Print the SophiaCode version
  help      Show this help message
`, r.version)
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
