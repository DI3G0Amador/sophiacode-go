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

// Router dispatches CLI commands and maps results to POSIX exit codes.
type Router struct {
	mapper      Mapper
	initializer Initializer
	harness     HarnessManager
	server      ServerRunner
	prompter    ports.Prompter
	out         io.Writer
	errOut      io.Writer
	version     string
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
		version:     "0.2.1",
	}
}

// SetVersion overrides the version reported by `sophiacode version` and usage output.
func (r *Router) SetVersion(v string) {
	if trimmed := strings.TrimSpace(v); trimmed != "" {
		r.version = trimmed
	}
}

// Execute parses args and runs the selected command, returning 0, 1, or 2.
func (r *Router) Execute(args []string) int {
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		r.printUsage(r.errOut)
		return ExitUsage
	}

	cmd := strings.TrimSpace(args[0])
	rest := args[1:]

	switch cmd {
	case "help", "-h", "--help":
		r.printUsage(r.out)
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
	case "serve":
		return r.runServe(rest)
	default:
		fmt.Fprintf(r.errOut, "Comando desconhecido: %q\n\n", cmd)
		r.printUsage(r.errOut)
		return ExitUsage
	}
}

func (r *Router) runMap(args []string) int {
	fs := flag.NewFlagSet("map", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Diretório raiz do repositório")
	budget := fs.Int("budget", 4000, "Orçamento máximo de tokens para o MAP.md")
	focus := fs.String("focus", "", "Termos separados por vírgula para boost 10x")
	includeTests := fs.Bool("include-tests", false, "Não penalizar arquivos de teste no ranking")
	dryRun := fs.Bool("dry-run", false, "Simular sem gravar .sophiacode/graph.json e .agents/MAP.md")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if r.mapper == nil {
		fmt.Fprintln(r.errOut, "Erro interno: mapper não configurado")
		return ExitErr
	}

	opts := domain.MapOptions{
		RootDir:      *dir,
		TokenBudget:  *budget,
		FocusTerms:   splitCSV(*focus),
		IncludeTests: *includeTests,
		WriteOutputs: !*dryRun,
	}

	res, err := r.mapper.MapRepo(opts)
	if err != nil {
		fmt.Fprintf(r.errOut, "Erro ao mapear repositório: %v\n", err)
		return ExitErr
	}

	r.printMapSummary(res, *dryRun)
	if *dryRun {
		fmt.Fprintf(r.out, "\n--- PREVIEW MAP.md ---\n%s", res.MarkdownMap)
	}
	return ExitOK
}

func (r *Router) runInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Diretório raiz do repositório")
	budget := fs.Int("budget", 4000, "Orçamento máximo de tokens para o MAP.md")
	provider := fs.String("provider", "auto", "Provedor de IA (auto, none, gemini, openai, ollama)")
	model := fs.String("model", "", "Nome do modelo de IA")
	noAI := fs.Bool("no-ai", false, "Executar sem chamar LLM externa")
	nonInteractive := fs.Bool("non-interactive", false, "Aceitar padrões sem perguntas interativas")
	maxHotspots := fs.Int("max-hotspots", 8, "Número máximo de hotspots para revisar na entrevista")
	force := fs.Bool("force", false, "Sobrescrever propósito detectado anteriormente")

	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if r.initializer == nil {
		fmt.Fprintln(r.errOut, "Erro interno: initializer não configurado")
		return ExitErr
	}

	opts := domain.InitOptions{
		RootDir:        *dir,
		TokenBudget:    *budget,
		MaxHotspots:    *maxHotspots,
		Provider:       *provider,
		Model:          *model,
		NoAI:           *noAI,
		NonInteractive: *nonInteractive,
		Force:          *force,
	}

	res, err := r.initializer.RunInteractive(context.Background(), opts, r.prompter)
	if err != nil {
		fmt.Fprintf(r.errOut, "Erro ao inicializar repositório: %v\n", err)
		return ExitErr
	}

	r.printInitSummary(res)
	return ExitOK
}

func (r *Router) runHarness(args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return r.runHarnessStatus(args)
	}

	sub := strings.TrimSpace(args[0])
	rest := args[1:]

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
		r.printHarnessUsage(r.out)
		return ExitOK
	default:
		fmt.Fprintf(r.errOut, "Subcomando harness desconhecido: %q\n\n", sub)
		r.printHarnessUsage(r.errOut)
		return ExitUsage
	}
}

func (r *Router) runHarnessStatus(args []string) int {
	fs := flag.NewFlagSet("harness status", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	dir := fs.String("dir", ".", "Diretório raiz do repositório")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if r.harness == nil {
		fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
		return ExitErr
	}

	status, err := r.harness.Status(*dir)
	if err != nil {
		fmt.Fprintf(r.errOut, "Erro ao inspecionar harness: %v\n", err)
		return ExitErr
	}
	r.printHarnessStatus(status)
	return ExitOK
}

func (r *Router) runHarnessSync(args []string) int {
	fs := flag.NewFlagSet("harness sync", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	dir := fs.String("dir", ".", "Diretório raiz do repositório")
	targetsRaw := fs.String("targets", "", "Alvos separados por vírgula (agents,claude,cursor)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if r.harness == nil {
		fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
		return ExitErr
	}

	var targets []domain.HarnessTarget
	for _, item := range splitCSV(*targetsRaw) {
		targets = append(targets, domain.HarnessTarget(strings.ToLower(item)))
	}

	status, err := r.harness.Sync(domain.HarnessSyncOptions{
		RootDir:       *dir,
		Targets:       targets,
		EnsureLessons: true,
	})
	if err != nil {
		fmt.Fprintf(r.errOut, "Erro ao sincronizar harness: %v\n", err)
		return ExitErr
	}

	fmt.Fprintf(r.out, "Harness sincronizado com sucesso (%s).\n\n", status.ProjectName)
	r.printHarnessStatus(status)
	return ExitOK
}

func (r *Router) runHarnessLesson(args []string) int {
	fs := flag.NewFlagSet("harness lesson", flag.ContinueOnError)
	fs.SetOutput(r.errOut)
	dir := fs.String("dir", ".", "Diretório raiz do repositório")
	tag := fs.String("tag", "", "Tag da lição (ex: GO, AUTH, UI)")
	cause := fs.String("cause", "", "Causa raiz encontrada")
	action := fs.String("action", "", "Ação mecânica preventiva")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if strings.TrimSpace(*tag) == "" || strings.TrimSpace(*cause) == "" || strings.TrimSpace(*action) == "" {
		fmt.Fprintln(r.errOut, "Erro: --tag, --cause e --action são obrigatórios")
		return ExitUsage
	}
	if r.harness == nil {
		fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
		return ExitErr
	}

	err := r.harness.AddLesson(*dir, domain.LessonEntry{
		Tag:    *tag,
		Cause:  *cause,
		Action: *action,
	})
	if err != nil {
		fmt.Fprintf(r.errOut, "Erro ao registrar lição: %v\n", err)
		return ExitErr
	}
	fmt.Fprintf(r.out, "Lição [%s] registrada em .agents/lessons.md\n", strings.ToUpper(strings.TrimSpace(*tag)))
	return ExitOK
}

func (r *Router) runHarnessMCP(args []string) int {
	if len(args) == 0 {
		r.printHarnessUsage(r.errOut)
		return ExitUsage
	}
	sub := strings.TrimSpace(args[0])
	rest := args[1:]

	switch sub {
	case "list":
		fs := flag.NewFlagSet("harness mcp list", flag.ContinueOnError)
		fs.SetOutput(r.errOut)
		dir := fs.String("dir", ".", "Diretório raiz do repositório")
		if err := fs.Parse(rest); err != nil {
			return ExitUsage
		}
		if r.harness == nil {
			fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
			return ExitErr
		}
		status, err := r.harness.Status(*dir)
		if err != nil {
			fmt.Fprintf(r.errOut, "Erro ao listar MCPs: %v\n", err)
			return ExitErr
		}
		r.printMCPs(status.MCPs)
		return ExitOK

	case "add":
		fs := flag.NewFlagSet("harness mcp add", flag.ContinueOnError)
		fs.SetOutput(r.errOut)
		dir := fs.String("dir", ".", "Diretório raiz do repositório")
		name := fs.String("name", "", "Nome do servidor MCP")
		command := fs.String("command", "", "Comando executável (ex: npx)")
		argsRaw := fs.String("args", "", "Argumentos separados por vírgula")
		url := fs.String("url", "", "URL do servidor MCP remoto")
		if err := fs.Parse(rest); err != nil {
			return ExitUsage
		}
		if strings.TrimSpace(*name) == "" || (strings.TrimSpace(*command) == "" && strings.TrimSpace(*url) == "") {
			fmt.Fprintln(r.errOut, "Erro: --name e (--command ou --url) são obrigatórios")
			return ExitUsage
		}
		if r.harness == nil {
			fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
			return ExitErr
		}
		err := r.harness.AddProjectMCP(*dir, domain.MCPAddInput{
			Name:    *name,
			Command: *command,
			Args:    splitCSV(*argsRaw),
			URL:     *url,
		})
		if err != nil {
			fmt.Fprintf(r.errOut, "Erro ao adicionar MCP: %v\n", err)
			return ExitErr
		}
		fmt.Fprintf(r.out, "MCP %q salvo em .mcp.json\n", strings.TrimSpace(*name))
		return ExitOK

	case "remove":
		fs := flag.NewFlagSet("harness mcp remove", flag.ContinueOnError)
		fs.SetOutput(r.errOut)
		dir := fs.String("dir", ".", "Diretório raiz do repositório")
		name := fs.String("name", "", "Nome do servidor MCP")
		if err := fs.Parse(rest); err != nil {
			return ExitUsage
		}
		if strings.TrimSpace(*name) == "" {
			fmt.Fprintln(r.errOut, "Erro: --name é obrigatório")
			return ExitUsage
		}
		if r.harness == nil {
			fmt.Fprintln(r.errOut, "Erro interno: harness manager não configurado")
			return ExitErr
		}
		removed, err := r.harness.RemoveProjectMCP(*dir, *name)
		if err != nil {
			fmt.Fprintf(r.errOut, "Erro ao remover MCP: %v\n", err)
			return ExitErr
		}
		if !removed {
			fmt.Fprintf(r.out, "MCP %q não encontrado em .mcp.json\n", strings.TrimSpace(*name))
			return ExitOK
		}
		fmt.Fprintf(r.out, "MCP %q removido de .mcp.json\n", strings.TrimSpace(*name))
		return ExitOK

	default:
		fmt.Fprintf(r.errOut, "Subcomando mcp desconhecido: %q\n\n", sub)
		r.printHarnessUsage(r.errOut)
		return ExitUsage
	}
}

func (r *Router) printHarnessStatus(st *domain.HarnessStatus) {
	if st == nil {
		return
	}
	fmt.Fprintf(r.out, "SophiaCode Harness Status — %s\n", st.ProjectName)

	mapState := "ausente"
	if st.HasMap {
		mapState = fmt.Sprintf("~%d tokens (%d bytes)", st.MapTokens, st.MapSizeBytes)
	}
	lessonsState := "ausente"
	if st.HasLessons {
		lessonsState = fmt.Sprintf("~%d tokens (%d bytes)", st.LessonsTokens, st.LessonsSizeBytes)
	}
	fmt.Fprintf(r.out, "  MAP.md: %s | lessons.md: %s\n", mapState, lessonsState)

	fmt.Fprintln(r.out, "  Bridges:")
	for _, br := range st.Bridges {
		state := "ausente"
		if br.Exists && br.Managed {
			state = fmt.Sprintf("gerenciada (~%d tokens)", br.EstimatedTokens)
		} else if br.Exists {
			state = fmt.Sprintf("existente sem bloco SophiaCode (~%d tokens)", br.EstimatedTokens)
		}
		fmt.Fprintf(r.out, "    - %-12s (%s): %s\n", br.FilePath, br.Target, state)
	}

	fmt.Fprintf(r.out, "  Rules (%d):\n", len(st.Rules))
	for _, rl := range st.Rules {
		flagStr := "ok"
		if rl.OverLimit {
			flagStr = "VIOLACAO >24KB"
		} else if rl.OverWarn {
			flagStr = "AVISO >18KB"
		}
		fmt.Fprintf(r.out, "    - %-24s %6d bytes (~%d tokens) [%s]\n", rl.Name, rl.SizeBytes, rl.EstimatedTokens, flagStr)
	}

	fmt.Fprintf(r.out, "  Skills (%d):\n", len(st.Skills))
	for _, sk := range st.Skills {
		fmt.Fprintf(r.out, "    - %s (%s)\n", sk.Name, sk.Path)
	}

	r.printMCPs(st.MCPs)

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
}

func (r *Router) printMCPs(mcps []domain.MCPServer) {
	fmt.Fprintf(r.out, "  MCPs conectados (%d):\n", len(mcps))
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

func (r *Router) printInitSummary(res *domain.InitResult) {
	if res == nil {
		return
	}
	r.printMapSummary(res.MapResult, false)

	aiMode := "heurístico local (offline)"
	if res.UsedAI && res.Config != nil {
		aiMode = fmt.Sprintf("%s (%s)", res.Config.AI.Provider, res.Config.AI.Model)
	}
	fmt.Fprintf(r.out, "  IA: %s\n", aiMode)
	if res.AIWarning != "" {
		fmt.Fprintf(r.out, "  Aviso IA: %s\n", res.AIWarning)
	}
	fmt.Fprintf(r.out, "  Hotspots classificados: %d protegidos | %d dívida técnica | %d pendentes\n",
		res.ProtectedCount, res.TechDebtCount, res.PendingCount)
	fmt.Fprintln(r.out, "  Arquivos gerados:")
	fmt.Fprintln(r.out, "    - .sophiacode/config.json")
	fmt.Fprintln(r.out, "    - .sophiacode/graph.json")
	fmt.Fprintln(r.out, "    - .agents/MAP.md")
	for _, rulePath := range res.RulesWritten {
		fmt.Fprintf(r.out, "    - %s\n", rulePath)
	}
}

func (r *Router) printMapSummary(res *domain.MapResult, dryRun bool) {
	if res == nil || res.Graph == nil {
		return
	}
	symbolCount := 0
	for _, n := range res.Graph.Nodes {
		symbolCount += len(n.Symbols)
	}
	stack := "Não detectada"
	if len(res.Graph.DetectedStack) > 0 {
		stack = strings.Join(res.Graph.DetectedStack, ", ")
	}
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
}

func (r *Router) runServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(r.errOut)

	dir := fs.String("dir", ".", "Diretório raiz do repositório")
	addr := fs.String("addr", "127.0.0.1:4173", "Endereço HTTP local (host:porta)")
	if err := fs.Parse(args); err != nil {
		return ExitUsage
	}
	if r.server == nil {
		fmt.Fprintln(r.errOut, "Erro interno: servidor HTTP não configurado")
		return ExitErr
	}

	fmt.Fprintf(r.out, "SophiaCode API Server rodando em http://%s (repo: %s)\n", *addr, *dir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := r.server.Serve(ctx, *dir, *addr); err != nil {
		fmt.Fprintf(r.errOut, "Erro no servidor HTTP: %v\n", err)
		return ExitErr
	}
	return ExitOK
}

func (r *Router) printHarnessUsage(w io.Writer) {
	fmt.Fprint(w, `Uso: sophiacode harness <subcomando> [flags]

Subcomandos:
  status [--dir .]                                Exibe bridges, rules, skills, MCPs e orçamento
  sync   [--dir .] [--targets agents,claude,cursor] Sincroniza pontes na raiz e defaults de .agents/
  lesson [--dir .] --tag TAG --cause X --action Y Registra uma lição em .agents/lessons.md
  mcp list   [--dir .]                            Lista MCPs do projeto e do ambiente
  mcp add    [--dir .] --name N [--command C --args a,b | --url U]
  mcp remove [--dir .] --name N                   Remove servidor MCP de .mcp.json
`)
}

func (r *Router) printUsage(w io.Writer) {
	fmt.Fprintf(w, `SophiaCode v%s — Facilitador Universal de Harness, Contexto e Memória

Uso:
  sophiacode <comando> [flags]

Comandos disponíveis:
  init      Mapeia o repo, interroga lacunas/legado e gera regras em .agents/rules/
            Flags: --dir, --budget, --provider (auto|none|gemini|openai|ollama),
                   --model, --no-ai, --non-interactive, --max-hotspots, --force
  map       Varre o repositório, extrai símbolos/dependências, calcula PageRank e gera .agents/MAP.md
            Flags: --dir, --budget, --focus, --include-tests, --dry-run
  harness   Gerencia .agents/ (rules, skills, lessons), pontes (AGENTS/CLAUDE/Cursor), MCPs e orçamento
            Subcomandos: status | sync | lesson | mcp (list|add|remove)
  serve     Inicia a API REST JSON + SSE local para consumo da Web UI
            Flags: --dir (.), --addr (127.0.0.1:4173)
  version   Exibe a versão do SophiaCode
  help      Exibe esta ajuda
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
