package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

const maxJSONBodyBytes int64 = 1 << 20 // 1 MiB

// Mapper defines repository mapping operations consumed by the HTTP API.
type Mapper interface {
	MapRepo(opts domain.MapOptions) (*domain.MapResult, error)
}

// GraphLoader loads the persisted .sophiacode/graph.json.
type GraphLoader interface {
	LoadGraph(rootDir string) (*domain.RepoGraph, error)
}

// HotspotUpdater updates a hotspot status/note and reconciles rules and MAP.md.
type HotspotUpdater interface {
	UpdateHotspot(rootDir string, input domain.HotspotUpdateInput, tokenBudget int) (*domain.RepoGraph, error)
}

// HarnessService defines harness, rules, skills, lessons, MCP, and config operations.
type HarnessService interface {
	Status(rootDir string) (*domain.HarnessStatus, error)
	Sync(opts domain.HarnessSyncOptions) (*domain.HarnessStatus, error)
	GetRule(rootDir, name string) (*domain.RuleFile, error)
	SaveRule(rootDir, filename, content string) error
	DeleteRule(rootDir, filename string) (bool, error)
	GetSkill(rootDir, name string) (string, domain.SkillInfo, bool, error)
	SaveSkill(rootDir, name, skillMD string) error
	DeleteSkill(rootDir, name string) (bool, error)
	GetLessons(rootDir string) (string, bool, int, int64, error)
	SaveLessons(rootDir, content string) error
	AddLesson(rootDir string, entry domain.LessonEntry) error
	AddProjectMCP(rootDir string, input domain.MCPAddInput) error
	RemoveProjectMCP(rootDir, name string) (bool, error)
	GetConfig(rootDir string) (*domain.ProjectConfig, error)
	UpdateConfig(rootDir string, update domain.ProjectConfig) (*domain.ProjectConfig, error)
}

// SpecsService defines Spec & Kanban board operations.
type SpecsService interface {
	List(rootDir, statusFilter string) ([]domain.SpecSummary, error)
	Get(rootDir, slug string) (*domain.SpecBoard, error)
	Create(rootDir string, board domain.SpecBoard) (*domain.SpecBoard, error)
	Generate(ctx context.Context, opts domain.TaskGenerateOptions) (*domain.TaskGenerateResult, error)
	Update(rootDir, slug string, board domain.SpecBoard) (*domain.SpecBoard, error)
	Archive(rootDir, slug string) error
}

// MapReader reads the persisted .agents/MAP.md file.
type MapReader interface {
	ReadMap(rootDir string) (string, bool, error)
}

// Deps bundles the use-case interfaces injected into the HTTP server.
type Deps struct {
	RootDir        string
	Version        string
	Mapper         Mapper
	GraphLoader    GraphLoader
	HotspotUpdater HotspotUpdater
	Harness        HarnessService
	Specs          SpecsService
	MapReader      MapReader
}

// Server exposes SophiaCode's REST JSON API and SSE live event stream.
type Server struct {
	deps   Deps
	broker *EventBroker
	mux    *http.ServeMux
}

// NewServer constructs the HTTP API Server and registers all routes.
func NewServer(deps Deps) *Server {
	if strings.TrimSpace(deps.Version) == "" {
		deps.Version = "0.3.1"
	}
	s := &Server{
		deps:   deps,
		broker: NewEventBroker(),
		mux:    http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

// Handler returns the root http.Handler wrapped with localhost CORS support.
func (s *Server) Handler() http.Handler {
	return localhostCORSMiddleware(s.mux)
}

// Broker returns the server's EventBroker for testing or external notifications.
func (s *Server) Broker() *EventBroker {
	return s.broker
}

// ListenAndServe starts the file watcher and HTTP server, shutting down gracefully when ctx cancels.
func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	if strings.TrimSpace(addr) == "" {
		addr = "127.0.0.1:4173"
	}

	watchCtx, cancelWatch := context.WithCancel(ctx)
	defer cancelWatch()
	go StartFileWatcher(watchCtx, s.deps.RootDir, 2*time.Second, s.broker)

	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return <-errCh
	}
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/config", s.handleGetConfig)
	s.mux.HandleFunc("PUT /api/v1/config", s.handlePutConfig)

	s.mux.HandleFunc("GET /api/v1/map", s.handleGetMap)
	s.mux.HandleFunc("POST /api/v1/map/refresh", s.handleRefreshMap)
	s.mux.HandleFunc("GET /api/v1/hotspots", s.handleGetHotspots)
	s.mux.HandleFunc("PATCH /api/v1/hotspots/{index}", s.handlePatchHotspot)

	s.mux.HandleFunc("GET /api/v1/harness/status", s.handleHarnessStatus)
	s.mux.HandleFunc("POST /api/v1/harness/sync", s.handleHarnessSync)

	s.mux.HandleFunc("GET /api/v1/harness/rules", s.handleListRules)
	s.mux.HandleFunc("GET /api/v1/harness/rules/{name}", s.handleGetRule)
	s.mux.HandleFunc("PUT /api/v1/harness/rules/{name}", s.handlePutRule)
	s.mux.HandleFunc("DELETE /api/v1/harness/rules/{name}", s.handleDeleteRule)

	s.mux.HandleFunc("GET /api/v1/harness/skills", s.handleListSkills)
	s.mux.HandleFunc("GET /api/v1/harness/skills/{name}", s.handleGetSkill)
	s.mux.HandleFunc("PUT /api/v1/harness/skills/{name}", s.handlePutSkill)
	s.mux.HandleFunc("DELETE /api/v1/harness/skills/{name}", s.handleDeleteSkill)

	s.mux.HandleFunc("GET /api/v1/harness/lessons", s.handleGetLessons)
	s.mux.HandleFunc("PUT /api/v1/harness/lessons", s.handlePutLessons)
	s.mux.HandleFunc("POST /api/v1/harness/lessons", s.handlePostLesson)

	s.mux.HandleFunc("GET /api/v1/harness/mcps", s.handleListMCPs)
	s.mux.HandleFunc("POST /api/v1/harness/mcps", s.handlePostMCP)
	s.mux.HandleFunc("DELETE /api/v1/harness/mcps/{name}", s.handleDeleteMCP)

	s.mux.HandleFunc("GET /api/v1/specs", s.handleListSpecs)
	s.mux.HandleFunc("POST /api/v1/specs", s.handleCreateSpec)
	s.mux.HandleFunc("POST /api/v1/specs/generate", s.handleGenerateSpec)
	s.mux.HandleFunc("GET /api/v1/specs/{slug}", s.handleGetSpec)
	s.mux.HandleFunc("PUT /api/v1/specs/{slug}", s.handlePutSpec)
	s.mux.HandleFunc("POST /api/v1/specs/{slug}/archive", s.handleArchiveSpec)

	s.mux.HandleFunc("GET /api/v1/events", s.handleEvents)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.deps.Version,
		"rootDir": s.deps.RootDir,
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := s.deps.Harness.GetConfig(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var body domain.ProjectConfig
	if !decodeJSON(w, r, &body) {
		return
	}
	updated, err := s.deps.Harness.UpdateConfig(s.deps.RootDir, body)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("config_updated", ".sophiacode/config.json")
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleGetMap(w http.ResponseWriter, _ *http.Request) {
	graph, err := s.deps.GraphLoader.LoadGraph(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	md, _, _ := s.deps.MapReader.ReadMap(s.deps.RootDir)
	writeJSON(w, http.StatusOK, map[string]any{
		"graph":       graph,
		"markdownMap": md,
	})
}

func (s *Server) handleRefreshMap(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TokenBudget  int      `json:"tokenBudget"`
		FocusTerms   []string `json:"focusTerms"`
		IncludeTests bool     `json:"includeTests"`
	}
	if r.Body != nil {
		if ok := decodeOptionalJSON(w, r, &body); !ok {
			return
		}
	}

	res, err := s.deps.Mapper.MapRepo(domain.MapOptions{
		RootDir:      s.deps.RootDir,
		TokenBudget:  body.TokenBudget,
		FocusTerms:   body.FocusTerms,
		IncludeTests: body.IncludeTests,
		WriteOutputs: true,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("map_refreshed", ".agents/MAP.md")
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetHotspots(w http.ResponseWriter, _ *http.Request) {
	graph, err := s.deps.GraphLoader.LoadGraph(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"hotspots": graph.Hotspots,
	})
}

func (s *Server) handlePatchHotspot(w http.ResponseWriter, r *http.Request) {
	idx, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || idx < 0 {
		writeError(w, http.StatusBadRequest, "invalid hotspot index")
		return
	}

	var body struct {
		Status   domain.HotspotStatus `json:"status"`
		UserNote string               `json:"userNote"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	graph, err := s.deps.HotspotUpdater.UpdateHotspot(s.deps.RootDir, domain.HotspotUpdateInput{
		Index:    idx,
		Status:   body.Status,
		UserNote: body.UserNote,
	}, 0)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("hotspot_updated", ".agents/rules/protected-legacy.md")
	writeJSON(w, http.StatusOK, map[string]any{
		"hotspot": graph.Hotspots[idx],
		"graph":   graph,
	})
}

func (s *Server) handleHarnessStatus(w http.ResponseWriter, _ *http.Request) {
	status, err := s.deps.Harness.Status(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleHarnessSync(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Targets       []domain.HarnessTarget `json:"targets"`
		EnsureLessons *bool                  `json:"ensureLessons"`
	}
	if ok := decodeOptionalJSON(w, r, &body); !ok {
		return
	}

	ensureLessons := true
	if body.EnsureLessons != nil {
		ensureLessons = *body.EnsureLessons
	}

	status, err := s.deps.Harness.Sync(domain.HarnessSyncOptions{
		RootDir:       s.deps.RootDir,
		Targets:       body.Targets,
		EnsureLessons: ensureLessons,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("harness_synced", "")
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleListRules(w http.ResponseWriter, _ *http.Request) {
	status, err := s.deps.Harness.Status(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": status.Rules})
}

func (s *Server) handleGetRule(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	rule, err := s.deps.Harness.GetRule(s.deps.RootDir, name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handlePutRule(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var body struct {
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.deps.Harness.SaveRule(s.deps.RootDir, name, body.Content); err != nil {
		writeServiceError(w, err)
		return
	}
	rule, err := s.deps.Harness.GetRule(s.deps.RootDir, name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("rule_updated", ".agents/rules/"+name)
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	deleted, err := s.deps.Harness.DeleteRule(s.deps.RootDir, name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "rule not found")
		return
	}
	s.broker.Publish("rule_deleted", ".agents/rules/"+name)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "name": name})
}

func (s *Server) handleListSkills(w http.ResponseWriter, _ *http.Request) {
	status, err := s.deps.Harness.Status(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": status.Skills})
}

func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	content, info, found, err := s.deps.Harness.GetSkill(s.deps.RootDir, name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "skill not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"skill":   info,
		"content": content,
	})
}

func (s *Server) handlePutSkill(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var body struct {
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.deps.Harness.SaveSkill(s.deps.RootDir, name, body.Content); err != nil {
		writeServiceError(w, err)
		return
	}
	content, info, _, err := s.deps.Harness.GetSkill(s.deps.RootDir, name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("skill_updated", ".agents/skills/"+name+"/SKILL.md")
	writeJSON(w, http.StatusOK, map[string]any{
		"skill":   info,
		"content": content,
	})
}

func (s *Server) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	deleted, err := s.deps.Harness.DeleteSkill(s.deps.RootDir, name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "skill not found")
		return
	}
	s.broker.Publish("skill_deleted", ".agents/skills/"+name)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "name": name})
}

func (s *Server) handleGetLessons(w http.ResponseWriter, _ *http.Request) {
	content, exists, tokens, sizeBytes, err := s.deps.Harness.GetLessons(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"exists":          exists,
		"content":         content,
		"estimatedTokens": tokens,
		"sizeBytes":       sizeBytes,
	})
}

func (s *Server) handlePutLessons(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.deps.Harness.SaveLessons(s.deps.RootDir, body.Content); err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("lessons_updated", ".agents/lessons.md")
	s.handleGetLessons(w, r)
}

func (s *Server) handlePostLesson(w http.ResponseWriter, r *http.Request) {
	var entry domain.LessonEntry
	if !decodeJSON(w, r, &entry) {
		return
	}
	if err := s.deps.Harness.AddLesson(s.deps.RootDir, entry); err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("lessons_updated", ".agents/lessons.md")
	content, exists, tokens, sizeBytes, err := s.deps.Harness.GetLessons(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"exists":          exists,
		"content":         content,
		"estimatedTokens": tokens,
		"sizeBytes":       sizeBytes,
	})
}

func (s *Server) handleListMCPs(w http.ResponseWriter, _ *http.Request) {
	status, err := s.deps.Harness.Status(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mcps": status.MCPs})
}

func (s *Server) handlePostMCP(w http.ResponseWriter, r *http.Request) {
	var input domain.MCPAddInput
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := s.deps.Harness.AddProjectMCP(s.deps.RootDir, input); err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("mcp_updated", ".mcp.json")
	status, err := s.deps.Harness.Status(s.deps.RootDir)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"mcps": status.MCPs})
}

func (s *Server) handleDeleteMCP(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	removed, err := s.deps.Harness.RemoveProjectMCP(s.deps.RootDir, name)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if !removed {
		writeError(w, http.StatusNotFound, "MCP server not found in .mcp.json")
		return
	}
	s.broker.Publish("mcp_deleted", ".mcp.json")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "name": name})
}

func (s *Server) handleListSpecs(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("status")
	items, err := s.deps.Specs.List(s.deps.RootDir, filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"specs": items})
}

func (s *Server) handleCreateSpec(w http.ResponseWriter, r *http.Request) {
	var board domain.SpecBoard
	if !decodeJSON(w, r, &board) {
		return
	}
	created, err := s.deps.Specs.Create(s.deps.RootDir, board)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("spec_created", ".agents/specs/active/"+created.Slug)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGenerateSpec(w http.ResponseWriter, r *http.Request) {
	var body domain.TaskGenerateOptions
	if !decodeJSON(w, r, &body) {
		return
	}
	body.RootDir = s.deps.RootDir

	res, err := s.deps.Specs.Generate(r.Context(), body)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if res.Saved && res.Board != nil {
		s.broker.Publish("spec_created", ".agents/specs/active/"+res.Board.Slug)
		writeJSON(w, http.StatusCreated, res)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetSpec(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	board, err := s.deps.Specs.Get(s.deps.RootDir, slug)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, board)
}

func (s *Server) handlePutSpec(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var board domain.SpecBoard
	if !decodeJSON(w, r, &board) {
		return
	}
	updated, err := s.deps.Specs.Update(s.deps.RootDir, slug, board)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("spec_updated", ".agents/specs/active/"+updated.Slug)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleArchiveSpec(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if err := s.deps.Specs.Archive(s.deps.RootDir, slug); err != nil {
		writeServiceError(w, err)
		return
	}
	s.broker.Publish("spec_archived", ".agents/specs/archive/"+slug)
	board, err := s.deps.Specs.Get(s.deps.RootDir, slug)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, board)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	ch, unsubscribe := s.broker.Subscribe()
	defer unsubscribe()

	initPayload, _ := json.Marshal(Event{Type: "connected", Timestamp: time.Now().UTC()})
	fmt.Fprintf(w, "event: connected\ndata: %s\n\n", initPayload)
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case evt, open := <-ch:
			if !open {
				return
			}
			payload, err := json.Marshal(evt)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evt.Type, payload)
			flusher.Flush()
		}
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, "empty request body")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body exceeds 1 MiB limit")
			return false
		}
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		return false
	}
	return true
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body exceeds 1 MiB limit")
			return false
		}
		writeError(w, http.StatusBadRequest, fmt.Sprintf("read body: %v", err))
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return true
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeServiceError(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "invalid") ||
		strings.Contains(lower, "required") ||
		strings.Contains(lower, "out of range") ||
		strings.Contains(lower, "traversal") {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	writeError(w, http.StatusInternalServerError, msg)
}

func localhostCORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if isLocalOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLocalOrigin(origin string) bool {
	lower := strings.ToLower(strings.TrimSpace(origin))
	return strings.HasPrefix(lower, "http://localhost:") ||
		lower == "http://localhost" ||
		strings.HasPrefix(lower, "http://127.0.0.1:") ||
		lower == "http://127.0.0.1"
}
