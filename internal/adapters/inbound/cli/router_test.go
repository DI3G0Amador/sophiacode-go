package cli

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

type fakeMapper struct {
	called   bool
	lastOpts domain.MapOptions
	result   *domain.MapResult
	err      error
}

func (f *fakeMapper) MapRepo(opts domain.MapOptions) (*domain.MapResult, error) {
	f.called = true
	f.lastOpts = opts
	if f.err != nil {
		return nil, f.err
	}
	if f.result != nil {
		return f.result, nil
	}
	return &domain.MapResult{
		Graph: &domain.RepoGraph{
			RootName:      "demo",
			DetectedStack: []string{"Go"},
			TotalFiles:    3,
			Nodes:         map[string]*domain.FileNode{},
		},
		MarkdownMap:     "# MAP\n",
		EstimatedTokens: 12,
		IncludedFiles:   3,
	}, nil
}

type fakeInitializer struct {
	called   bool
	lastOpts domain.InitOptions
	result   *domain.InitResult
	err      error
}

func (f *fakeInitializer) RunInteractive(_ context.Context, opts domain.InitOptions, _ ports.Prompter) (*domain.InitResult, error) {
	f.called = true
	f.lastOpts = opts
	if f.err != nil {
		return nil, f.err
	}
	if f.result != nil {
		return f.result, nil
	}
	return &domain.InitResult{
		Config: &domain.ProjectConfig{
			ProjectName: "demo",
			AI:          domain.AIConfig{Provider: "none"},
		},
		MapResult: &domain.MapResult{
			Graph: &domain.RepoGraph{
				RootName:      "demo",
				DetectedStack: []string{"Go"},
				TotalFiles:    3,
				Nodes:         map[string]*domain.FileNode{},
			},
			EstimatedTokens: 20,
			IncludedFiles:   3,
		},
		ProtectedCount: 1,
		RulesWritten:   []string{".agents/rules/business-rules.md", ".agents/rules/protected-legacy.md"},
	}, nil
}

type fakeHarness struct {
	syncCalled   bool
	statusCalled bool
	lessonCalled bool
	addMCPCalled bool
	remMCPCalled bool

	lastSyncOpts domain.HarnessSyncOptions
	lastDir      string
	lastLesson   domain.LessonEntry
	lastMCPInput domain.MCPAddInput
	lastMCPName  string
	err          error
}

func (f *fakeHarness) Sync(opts domain.HarnessSyncOptions) (*domain.HarnessStatus, error) {
	f.syncCalled = true
	f.lastSyncOpts = opts
	if f.err != nil {
		return nil, f.err
	}
	return f.sampleStatus(), nil
}

func (f *fakeHarness) Status(rootDir string) (*domain.HarnessStatus, error) {
	f.statusCalled = true
	f.lastDir = rootDir
	if f.err != nil {
		return nil, f.err
	}
	return f.sampleStatus(), nil
}

func (f *fakeHarness) AddLesson(rootDir string, entry domain.LessonEntry) error {
	f.lessonCalled = true
	f.lastDir = rootDir
	f.lastLesson = entry
	return f.err
}

func (f *fakeHarness) AddProjectMCP(rootDir string, input domain.MCPAddInput) error {
	f.addMCPCalled = true
	f.lastDir = rootDir
	f.lastMCPInput = input
	return f.err
}

func (f *fakeHarness) RemoveProjectMCP(rootDir, name string) (bool, error) {
	f.remMCPCalled = true
	f.lastDir = rootDir
	f.lastMCPName = name
	if f.err != nil {
		return false, f.err
	}
	return true, nil
}

func (f *fakeHarness) sampleStatus() *domain.HarnessStatus {
	return &domain.HarnessStatus{
		ProjectName: "demo",
		HasMap:      true,
		MapTokens:   50,
		Bridges: []domain.BridgeStatus{
			{Target: domain.HarnessAgents, FilePath: "AGENTS.md", Exists: true, Managed: true, EstimatedTokens: 40},
		},
		MCPs: []domain.MCPServer{
			{Name: "sqlite", Command: "npx", Scope: domain.MCPScopeProject, Source: ".mcp.json", EnvKeys: []string{"DB_PATH"}},
		},
		Budget: domain.ContextBudget{
			MaxAlwaysOnTokens: 20000,
			AlwaysOnTokens:    90,
			WithinBudget:      true,
		},
	}
}

type fakeServer struct {
	called   bool
	lastDir  string
	lastAddr string
	err      error
}

func (f *fakeServer) Serve(_ context.Context, rootDir, addr string) error {
	f.called = true
	f.lastDir = rootDir
	f.lastAddr = addr
	return f.err
}

func TestRouterExecute(t *testing.T) {
	cases := []struct {
		name           string
		args           []string
		mapperErr      error
		initErr        error
		harnessErr     error
		wantCode       int
		wantMapCalled  bool
		wantInitCalled bool
		wantDir        string
		wantBudget     int
		wantFocus      []string
		wantTests      bool
		wantWrite      bool
		wantProvider   string
		wantModel      string
		wantNoAI       bool
		wantNonInt     bool
		wantMaxHospots int
		wantForce      bool
		wantOutContain string
	}{
		{
			name:           "Valid init command",
			args:           []string{"init"},
			wantCode:       ExitOK,
			wantInitCalled: true,
			wantDir:        ".",
			wantBudget:     4000,
			wantProvider:   "auto",
			wantMaxHospots: 8,
			wantOutContain: "protected-legacy.md",
		},
		{
			name:           "Valid init command with flags",
			args:           []string{"init", "--dir", "./repo", "--provider", "ollama", "--model", "llama3.1", "--no-ai", "--non-interactive", "--max-hotspots", "5", "--force"},
			wantCode:       ExitOK,
			wantInitCalled: true,
			wantDir:        "./repo",
			wantBudget:     4000,
			wantProvider:   "ollama",
			wantModel:      "llama3.1",
			wantNoAI:       true,
			wantNonInt:     true,
			wantMaxHospots: 5,
			wantForce:      true,
		},
		{
			name:           "Valid map command with flags",
			args:           []string{"map", "--dir", "./repo", "--budget", "2000", "--focus", "auth, billing", "--include-tests", "--dry-run"},
			wantCode:       ExitOK,
			wantMapCalled:  true,
			wantDir:        "./repo",
			wantBudget:     2000,
			wantFocus:      []string{"auth", "billing"},
			wantTests:      true,
			wantWrite:      false,
			wantOutContain: "PREVIEW MAP.md",
		},
		{
			name:           "Help command",
			args:           []string{"help"},
			wantCode:       ExitOK,
			wantOutContain: "Available commands",
		},
		{
			name:           "Version command",
			args:           []string{"version"},
			wantCode:       ExitOK,
			wantOutContain: "SophiaCode v0.3.1",
		},
		{
			name:     "Empty argument list",
			args:     []string{},
			wantCode: ExitUsage,
		},
		{
			name:     "Empty argument",
			args:     []string{""},
			wantCode: ExitUsage,
		},
		{
			name:     "Unknown command",
			args:     []string{"potato"},
			wantCode: ExitUsage,
		},
		{
			name:     "Invalid map flag",
			args:     []string{"map", "--unknown-flag"},
			wantCode: ExitUsage,
		},
		{
			name:     "Invalid init flag",
			args:     []string{"init", "--unknown-flag"},
			wantCode: ExitUsage,
		},
		{
			name:          "Mapper runtime failure",
			args:          []string{"map"},
			mapperErr:     errors.New("disk read failed"),
			wantCode:      ExitErr,
			wantMapCalled: true,
			wantDir:       ".",
			wantBudget:    4000,
			wantWrite:     true,
		},
		{
			name:           "Initializer runtime failure",
			args:           []string{"init"},
			initErr:        errors.New("missing key"),
			wantCode:       ExitErr,
			wantInitCalled: true,
			wantDir:        ".",
			wantBudget:     4000,
			wantProvider:   "auto",
			wantMaxHospots: 8,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			fm := &fakeMapper{err: c.mapperErr}
			fi := &fakeInitializer{err: c.initErr}
			fh := &fakeHarness{err: c.harnessErr}
			fs := &fakeServer{}
			router := NewRouter(fm, fi, fh, fs, nil, &out, &errOut)

			got := router.Execute(c.args)
			if got != c.wantCode {
				t.Fatalf("Execute(%v) exit code = %d, want %d (stdout=%q stderr=%q)",
					c.args, got, c.wantCode, out.String(), errOut.String())
			}

			if fm.called != c.wantMapCalled {
				t.Fatalf("mapper called = %v, want %v", fm.called, c.wantMapCalled)
			}
			if fi.called != c.wantInitCalled {
				t.Fatalf("initializer called = %v, want %v", fi.called, c.wantInitCalled)
			}

			if c.wantMapCalled {
				if fm.lastOpts.RootDir != c.wantDir {
					t.Errorf("RootDir = %q, want %q", fm.lastOpts.RootDir, c.wantDir)
				}
				if fm.lastOpts.TokenBudget != c.wantBudget {
					t.Errorf("TokenBudget = %d, want %d", fm.lastOpts.TokenBudget, c.wantBudget)
				}
				if !slices.Equal(fm.lastOpts.FocusTerms, c.wantFocus) {
					t.Errorf("FocusTerms = %v, want %v", fm.lastOpts.FocusTerms, c.wantFocus)
				}
				if fm.lastOpts.IncludeTests != c.wantTests {
					t.Errorf("IncludeTests = %v, want %v", fm.lastOpts.IncludeTests, c.wantTests)
				}
				if fm.lastOpts.WriteOutputs != c.wantWrite {
					t.Errorf("WriteOutputs = %v, want %v", fm.lastOpts.WriteOutputs, c.wantWrite)
				}
			}

			if c.wantInitCalled {
				if fi.lastOpts.RootDir != c.wantDir {
					t.Errorf("Init RootDir = %q, want %q", fi.lastOpts.RootDir, c.wantDir)
				}
				if fi.lastOpts.Provider != c.wantProvider {
					t.Errorf("Init Provider = %q, want %q", fi.lastOpts.Provider, c.wantProvider)
				}
				if fi.lastOpts.Model != c.wantModel {
					t.Errorf("Init Model = %q, want %q", fi.lastOpts.Model, c.wantModel)
				}
				if fi.lastOpts.NoAI != c.wantNoAI {
					t.Errorf("Init NoAI = %v, want %v", fi.lastOpts.NoAI, c.wantNoAI)
				}
				if fi.lastOpts.NonInteractive != c.wantNonInt {
					t.Errorf("Init NonInteractive = %v, want %v", fi.lastOpts.NonInteractive, c.wantNonInt)
				}
				if fi.lastOpts.MaxHotspots != c.wantMaxHospots {
					t.Errorf("Init MaxHotspots = %d, want %d", fi.lastOpts.MaxHotspots, c.wantMaxHospots)
				}
				if fi.lastOpts.Force != c.wantForce {
					t.Errorf("Init Force = %v, want %v", fi.lastOpts.Force, c.wantForce)
				}
			}

			if c.wantOutContain != "" && !strings.Contains(out.String(), c.wantOutContain) {
				t.Errorf("stdout %q does not contain %q", out.String(), c.wantOutContain)
			}
		})
	}
}

func TestRouterHarnessSubcommands(t *testing.T) {
	t.Run("harness defaults to status", func(t *testing.T) {
		var out, errOut bytes.Buffer
		fh := &fakeHarness{}
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, fh, &fakeServer{}, nil, &out, &errOut)
		if code := r.Execute([]string{"harness"}); code != ExitOK || !fh.statusCalled {
			t.Fatalf("got code=%d statusCalled=%v", code, fh.statusCalled)
		}
		if !strings.Contains(out.String(), "WITHIN BUDGET") {
			t.Errorf("expected English budget status in output:\n%s", out.String())
		}
	})

	t.Run("harness sync", func(t *testing.T) {
		var out, errOut bytes.Buffer
		fh := &fakeHarness{}
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, fh, &fakeServer{}, nil, &out, &errOut)
		if code := r.Execute([]string{"harness", "sync", "--dir", "./repo", "--targets", "agents,claude"}); code != ExitOK {
			t.Fatalf("got code=%d stderr=%s", code, errOut.String())
		}
		if !fh.syncCalled || fh.lastSyncOpts.RootDir != "./repo" {
			t.Fatalf("unexpected sync opts: %+v", fh.lastSyncOpts)
		}
		if !slices.Equal(fh.lastSyncOpts.Targets, []domain.HarnessTarget{domain.HarnessAgents, domain.HarnessClaude}) {
			t.Fatalf("unexpected targets: %v", fh.lastSyncOpts.Targets)
		}
	})

	t.Run("harness lesson valid and missing flags", func(t *testing.T) {
		var out, errOut bytes.Buffer
		fh := &fakeHarness{}
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, fh, &fakeServer{}, nil, &out, &errOut)
		if code := r.Execute([]string{"harness", "lesson", "--tag", "GO", "--cause", "x", "--action", "y"}); code != ExitOK || !fh.lessonCalled {
			t.Fatalf("expected ExitOK, got %d (%s)", code, errOut.String())
		}
		if code := r.Execute([]string{"harness", "lesson", "--tag", "GO"}); code != ExitUsage {
			t.Fatalf("expected ExitUsage for missing flags, got %d", code)
		}
	})

	t.Run("harness mcp list, add, remove, and usage errors", func(t *testing.T) {
		var out, errOut bytes.Buffer
		fh := &fakeHarness{}
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, fh, &fakeServer{}, nil, &out, &errOut)

		if code := r.Execute([]string{"harness", "mcp", "list", "--dir", "./repo"}); code != ExitOK || !fh.statusCalled {
			t.Fatalf("mcp list failed: code=%d", code)
		}
		if code := r.Execute([]string{"harness", "mcp", "add", "--name", "sqlite", "--command", "npx", "--args", "-y,pkg"}); code != ExitOK || !fh.addMCPCalled {
			t.Fatalf("mcp add failed: code=%d (%s)", code, errOut.String())
		}
		if fh.lastMCPInput.Name != "sqlite" || fh.lastMCPInput.Command != "npx" || !slices.Equal(fh.lastMCPInput.Args, []string{"-y", "pkg"}) {
			t.Fatalf("unexpected MCPAddInput: %+v", fh.lastMCPInput)
		}
		if code := r.Execute([]string{"harness", "mcp", "remove", "--name", "sqlite"}); code != ExitOK || !fh.remMCPCalled || fh.lastMCPName != "sqlite" {
			t.Fatalf("mcp remove failed: code=%d", code)
		}
		if code := r.Execute([]string{"harness", "mcp", "add"}); code != ExitUsage {
			t.Fatalf("expected ExitUsage on missing --name, got %d", code)
		}
		if code := r.Execute([]string{"harness", "unknown"}); code != ExitUsage {
			t.Fatalf("expected ExitUsage on unknown subcommand, got %d", code)
		}
	})

	t.Run("harness runtime failure returns ExitErr", func(t *testing.T) {
		var out, errOut bytes.Buffer
		fh := &fakeHarness{err: errors.New("boom")}
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, fh, &fakeServer{}, nil, &out, &errOut)
		if code := r.Execute([]string{"harness", "status"}); code != ExitErr {
			t.Fatalf("expected ExitErr, got %d", code)
		}
	})
}

func TestRouterServeCommand(t *testing.T) {
	t.Run("serve defaults and custom flags", func(t *testing.T) {
		var out, errOut bytes.Buffer
		fs := &fakeServer{}
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, &fakeHarness{}, fs, nil, &out, &errOut)
		if code := r.Execute([]string{"serve", "--dir", "./repo", "--addr", "127.0.0.1:8088"}); code != ExitOK {
			t.Fatalf("serve failed: code=%d stderr=%s", code, errOut.String())
		}
		if !fs.called || fs.lastDir != "./repo" || fs.lastAddr != "127.0.0.1:8088" {
			t.Fatalf("unexpected serve call: %+v", fs)
		}
	})

	t.Run("serve invalid flag returns ExitUsage", func(t *testing.T) {
		var out, errOut bytes.Buffer
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, &fakeHarness{}, &fakeServer{}, nil, &out, &errOut)
		if code := r.Execute([]string{"serve", "--bad-flag"}); code != ExitUsage {
			t.Fatalf("expected ExitUsage, got %d", code)
		}
	})

	t.Run("serve error returns ExitErr", func(t *testing.T) {
		var out, errOut bytes.Buffer
		fs := &fakeServer{err: errors.New("port in use")}
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, &fakeHarness{}, fs, nil, &out, &errOut)
		if code := r.Execute([]string{"serve"}); code != ExitErr {
			t.Fatalf("expected ExitErr, got %d", code)
		}
	})

	t.Run("SetVersion overrides reported version", func(t *testing.T) {
		var out, errOut bytes.Buffer
		r := NewRouter(&fakeMapper{}, &fakeInitializer{}, &fakeHarness{}, &fakeServer{}, nil, &out, &errOut)
		r.SetVersion("1.2.3")
		if code := r.Execute([]string{"version"}); code != ExitOK {
			t.Fatalf("expected ExitOK, got %d", code)
		}
		if !strings.Contains(out.String(), "SophiaCode v1.2.3") {
			t.Fatalf("expected version 1.2.3, got %q", out.String())
		}
	})

	t.Run("init --no-sync --targets --lang pt and leading --lang pt help", func(t *testing.T) {
		var out, errOut bytes.Buffer
		fi := &fakeInitializer{
			result: &domain.InitResult{
				Config: &domain.ProjectConfig{ProjectName: "demo", Lang: "pt", AI: domain.AIConfig{Provider: "none"}},
				MapResult: &domain.MapResult{
					Graph: &domain.RepoGraph{RootName: "demo", DetectedStack: []string{"Go"}, TotalFiles: 1, Nodes: map[string]*domain.FileNode{}},
				},
				HarnessStatus: &domain.HarnessStatus{
					ProjectName: "demo",
					HasLessons:  true,
					Bridges:     []domain.BridgeStatus{{Target: domain.HarnessAgents, FilePath: "AGENTS.md", Exists: true, Managed: true}},
					Budget:      domain.ContextBudget{AlwaysOnTokens: 50, MaxAlwaysOnTokens: 20000, WithinBudget: true},
				},
			},
		}
		r := NewRouter(&fakeMapper{}, fi, &fakeHarness{}, &fakeServer{}, nil, &out, &errOut)
		code := r.Execute([]string{"init", "--no-sync", "--targets", "agents,cursor", "--lang", "pt"})
		if code != ExitOK {
			t.Fatalf("init failed: code=%d stderr=%s", code, errOut.String())
		}
		if !fi.lastOpts.NoSync || fi.lastOpts.Lang != "pt" {
			t.Fatalf("unexpected init opts: %+v", fi.lastOpts)
		}
		if !slices.Equal(fi.lastOpts.Targets, []domain.HarnessTarget{domain.HarnessAgents, domain.HarnessCursor}) {
			t.Fatalf("unexpected targets: %v", fi.lastOpts.Targets)
		}
		if !strings.Contains(out.String(), "Próximos passos") || !strings.Contains(out.String(), "DENTRO DO ORCAMENTO") {
			t.Fatalf("expected Portuguese init summary with next steps:\n%s", out.String())
		}

		out.Reset()
		errOut.Reset()
		if code := r.Execute([]string{"--lang", "pt", "help"}); code != ExitOK {
			t.Fatalf("leading --lang pt help failed: code=%d", code)
		}
		if !strings.Contains(out.String(), "Comandos disponíveis") {
			t.Fatalf("expected Portuguese help output:\n%s", out.String())
		}
	})
}

type fakeTaskManager struct {
	genCalled     bool
	listCalled    bool
	getCalled     bool
	moveCalled    bool
	toggleCalled  bool
	archiveCalled bool

	lastGenOpts domain.TaskGenerateOptions
	lastSlug    string
	lastTaskID  string
	lastCol     domain.TaskColumn
	lastSubID   string
	lastDone    bool
	err         error
}

func (f *fakeTaskManager) Generate(_ context.Context, opts domain.TaskGenerateOptions) (*domain.TaskGenerateResult, error) {
	f.genCalled = true
	f.lastGenOpts = opts
	if f.err != nil {
		return nil, f.err
	}
	return &domain.TaskGenerateResult{
		Board: &domain.SpecBoard{
			Slug:   "oauth-login",
			Title:  "OAuth Login",
			Status: domain.SpecStatusActive,
			Tasks: []domain.SpecTask{
				{
					ID:          "T-1",
					Title:       "Align contracts",
					Column:      domain.ColumnTodo,
					RiskTier:    domain.RiskTier2,
					TargetFiles: []string{"auth/oauth.go"},
					Subtasks:    []domain.Subtask{{ID: "ST-1.1", Title: "Review rules", Done: false}},
				},
			},
		},
		MatchedFiles: []string{"auth/oauth.go"},
		Saved:        !opts.DryRun,
	}, nil
}

func (f *fakeTaskManager) List(_, _ string) ([]domain.SpecSummary, error) {
	f.listCalled = true
	if f.err != nil {
		return nil, f.err
	}
	return []domain.SpecSummary{
		{Slug: "oauth-login", Title: "OAuth Login", Status: domain.SpecStatusActive, TaskCount: 1, DoneCount: 0},
	}, nil
}

func (f *fakeTaskManager) Get(_, slug string) (*domain.SpecBoard, error) {
	f.getCalled = true
	f.lastSlug = slug
	if f.err != nil {
		return nil, f.err
	}
	return &domain.SpecBoard{Slug: slug, Title: "OAuth Login", Status: domain.SpecStatusActive}, nil
}

func (f *fakeTaskManager) MoveTask(_, slug, taskID string, col domain.TaskColumn) (*domain.SpecBoard, error) {
	f.moveCalled = true
	f.lastSlug = slug
	f.lastTaskID = taskID
	f.lastCol = col
	if f.err != nil {
		return nil, f.err
	}
	return &domain.SpecBoard{Slug: slug}, nil
}

func (f *fakeTaskManager) ToggleSubtask(_, slug, subID string, done bool) (*domain.SpecBoard, error) {
	f.toggleCalled = true
	f.lastSlug = slug
	f.lastSubID = subID
	f.lastDone = done
	if f.err != nil {
		return nil, f.err
	}
	return &domain.SpecBoard{Slug: slug}, nil
}

func (f *fakeTaskManager) Archive(_, slug string) error {
	f.archiveCalled = true
	f.lastSlug = slug
	return f.err
}

func TestRouterTaskSubcommands(t *testing.T) {
	var out, errOut bytes.Buffer
	ft := &fakeTaskManager{}
	r := NewRouter(&fakeMapper{}, &fakeInitializer{}, &fakeHarness{}, &fakeServer{}, nil, &out, &errOut)
	r.SetTaskManager(ft)

	if code := r.Execute([]string{"task", "new", "--dir", "./repo", "--no-ai", "--dry-run", "Implement", "OAuth", "login"}); code != ExitOK || !ft.genCalled {
		t.Fatalf("task new failed: code=%d stderr=%s", code, errOut.String())
	}
	if !ft.lastGenOpts.NoAI || !ft.lastGenOpts.DryRun || ft.lastGenOpts.Request != "Implement OAuth login" {
		t.Fatalf("unexpected generate opts: %+v", ft.lastGenOpts)
	}
	if !strings.Contains(out.String(), "TIER2") || !strings.Contains(out.String(), "dry-run") {
		t.Errorf("unexpected task new output:\n%s", out.String())
	}

	out.Reset()
	if code := r.Execute([]string{"task", "list"}); code != ExitOK || !ft.listCalled {
		t.Fatalf("task list failed: code=%d", code)
	}
	if !strings.Contains(out.String(), "oauth-login") {
		t.Errorf("expected oauth-login in list output:\n%s", out.String())
	}

	if code := r.Execute([]string{"task", "show", "oauth-login"}); code != ExitOK || !ft.getCalled || ft.lastSlug != "oauth-login" {
		t.Fatalf("task show failed: code=%d slug=%s", code, ft.lastSlug)
	}

	if code := r.Execute([]string{"task", "move", "--slug", "oauth-login", "--id", "T-1", "--to", "in_progress"}); code != ExitOK || !ft.moveCalled || ft.lastCol != domain.ColumnInProgress {
		t.Fatalf("task move failed: code=%d col=%s", code, ft.lastCol)
	}

	if code := r.Execute([]string{"task", "check", "--slug", "oauth-login", "--subtask", "ST-1.1"}); code != ExitOK || !ft.toggleCalled || !ft.lastDone {
		t.Fatalf("task check failed: code=%d done=%v", code, ft.lastDone)
	}

	if code := r.Execute([]string{"task", "archive", "oauth-login"}); code != ExitOK || !ft.archiveCalled {
		t.Fatalf("task archive failed: code=%d", code)
	}

	if code := r.Execute([]string{"task", "new"}); code != ExitUsage {
		t.Fatalf("expected ExitUsage for empty task new, got %d", code)
	}
	if code := r.Execute([]string{"task", "move", "--slug", "x"}); code != ExitUsage {
		t.Fatalf("expected ExitUsage for missing move flags, got %d", code)
	}
	if code := r.Execute([]string{"task", "bogus"}); code != ExitUsage {
		t.Fatalf("expected ExitUsage for unknown task subcommand, got %d", code)
	}
}

type fakeBlueprintManager struct {
	listCalled bool
	valCalled  bool
	lastPath   string
	err        error
}

func (f *fakeBlueprintManager) List(_ string) ([]domain.LanguageBlueprint, error) {
	f.listCalled = true
	if f.err != nil {
		return nil, f.err
	}
	return []domain.LanguageBlueprint{
		{ID: "rust", Name: "Rust", Extensions: []string{".rs"}},
	}, nil
}

func (f *fakeBlueprintManager) ValidateFile(filePath string) (*domain.LanguageBlueprint, error) {
	f.valCalled = true
	f.lastPath = filePath
	if f.err != nil {
		return nil, f.err
	}
	return &domain.LanguageBlueprint{ID: "rust", Name: "Rust"}, nil
}

func TestRouterBlueprintSubcommands(t *testing.T) {
	var out, errOut bytes.Buffer
	fb := &fakeBlueprintManager{}
	r := NewRouter(&fakeMapper{}, &fakeInitializer{}, &fakeHarness{}, &fakeServer{}, nil, &out, &errOut)
	r.SetBlueprintManager(fb)

	if code := r.Execute([]string{"blueprint", "list"}); code != ExitOK || !fb.listCalled {
		t.Fatalf("blueprint list failed: code=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "rust") {
		t.Errorf("expected rust in output:\n%s", out.String())
	}

	out.Reset()
	if code := r.Execute([]string{"blueprint", "validate", "blueprints/rust.json"}); code != ExitOK || !fb.valCalled || fb.lastPath != "blueprints/rust.json" {
		t.Fatalf("blueprint validate failed: code=%d path=%q", code, fb.lastPath)
	}

	if code := r.Execute([]string{"blueprint", "validate"}); code != ExitUsage {
		t.Fatalf("expected ExitUsage on missing path, got %d", code)
	}
	if code := r.Execute([]string{"blueprint", "unknown"}); code != ExitUsage {
		t.Fatalf("expected ExitUsage on unknown subcommand, got %d", code)
	}
}
