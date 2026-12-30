# SophiaCode v2 (Go Edition)

[![CI](https://github.com/DI3G0Amador/sophiacode-go/actions/workflows/ci.yml/badge.svg)](https://github.com/DI3G0Amador/sophiacode-go/actions/workflows/ci.yml)
![Go Version](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go)
![Dependencies](https://img.shields.io/badge/Dependencies-0%20external%20(stdlib%20only)-success)
![License](https://img.shields.io/badge/License-MIT-blue)

**Universal AI Agent Harness Configurator, PageRank Repository Mapper, Legacy-Shielding Engine & Local REST/SSE API.**

SophiaCode **does not replace** Claude Code, Codex, Cursor, Antigravity, or OpenCode — it works **alongside** them as a Git-backed context, rules, memory, and MCP control plane so autonomous coding agents stay fast, token-efficient, and faithful to your business invariants.

---

## Install in 1 Command

### Option 1: 1-line installer (no Go required)

**Linux / macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/DI3G0Amador/sophiacode-go/main/scripts/install.sh | sh
```

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/DI3G0Amador/sophiacode-go/main/scripts/install.ps1 | iex
```

Both scripts verify SHA-256 against `checksums.txt` before installing.

### Option 2: Go toolchain (`go install`)

```bash
go install github.com/DI3G0Amador/sophiacode-go/cmd/sophiacode@latest
```

### Option 3: Pre-built archives

Download the static archive for **Linux**, **macOS**, or **Windows** (`amd64` / `arm64`) plus `checksums.txt` from [GitHub Releases](https://github.com/DI3G0Amador/sophiacode-go/releases).

### Option 4: Build from source

```bash
git clone https://github.com/DI3G0Amador/sophiacode-go.git
cd sophiacode-go
go build -o sophiacode ./cmd/sophiacode
```

---

## Why SophiaCode Exists

When AI coding agents work on real repositories, three failure modes happen repeatedly:

1. **Context bloat & blind file scanning** — agents burn tokens grepping lockfiles, generated code, and irrelevant folders before finding the core modules.
2. **Silent refactoring of critical legacy rules** — without mechanical guardrails, agents "clean up" subtle domain edge cases they mistake for dead or messy code.
3. **Harness lock-in & lost memory** — switching between Claude Code, Cursor, Codex, or Antigravity resets institutional context and lessons learned.

SophiaCode solves this with a **zero-token local structural core** stored as plain Git-tracked Markdown/JSON under `.agents/` and `.sophiacode/`, plus idempotent root bridges (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`).

---

## Architecture & Trade-offs: Why Pure Go (vs. Node.js/TS v1)

SophiaCode v1 started in Node.js/TypeScript. Version 2 was re-architected in **Go using only the standard library** (`0` third-party packages in `go.mod`):

| Dimension | v1 (Node.js / TypeScript) | v2 (Pure Go — `sophiaCode-go`) | Trade-off & Rationale |
| :--- | :--- | :--- | :--- |
| **Distribution & Startup** | Requires Node runtime + `node_modules` | Single native binary, millisecond startup | Instant CLI & local server execution with zero runtime setup for end users |
| **Supply-Chain Footprint** | External CLI, glob, and LLM SDK trees | **0 external dependencies** (`go/ast`, `net/http`, `encoding/json`) | Tiny audit surface, deterministic builds, and trivial CI |
| **Codebase Mapping** | Static dump capped at 150 files + LLM summary | Local dependency graph + **PageRank** + **Token Budgeter** | Ranks core modules deterministically with zero LLM tokens before any prompt runs |
| **Legacy Protection** | Passive markdown guidelines | Heuristic hotspot detector + interactive **legacy shielding** | Flags large/coupled/nested/`LEGACY`/`HACK` code and shields confirmed invariants |
| **Extensibility** | Coupled CLI flows | **Hexagonal Architecture (Ports & Adapters)** | CLI, REST/SSE API, and upcoming MCP/Web UI adapters share one pure core |

---

## Hexagonal Architecture

`internal/core` is completely pure — it never imports terminal I/O, filesystem, or HTTP packages. Inbound and outbound adapters plug into explicit `ports` interfaces.

```mermaid
flowchart TB
    subgraph Inbound["Inbound Adapters (Driving)"]
        CLI["CLI Router & Prompter (internal/adapters/inbound/cli)"]
        HTTP["Local REST + SSE API (internal/adapters/inbound/http)"]
        MCP["Local MCP Server - Planned (internal/adapters/inbound/mcp)"]
    end

    subgraph Core["Hexagon Core (internal/core - Pure Go)"]
        MAP["MapService (Graph, PageRank, Hotspots, Token Budgeter)"]
        DISC["DiscoveryService (Gap Interview & Legacy Shielding)"]
        HARN["HarnessService (Bridges, Rules, Skills, Lessons, Budget)"]
        SPEC["SpecsService (Specs & Kanban Tasks Lifecycle)"]
        PORTS["Ports & Domain Models (domain / ports)"]
    end

    subgraph Outbound["Outbound Adapters (Driven)"]
        FS["LocalScanner & LocalStore (.gitignore, .agents/, .sophiacode/)"]
        PARSE["Language Parsers (go/ast, TS/TSX/JS, Python, Generic Fallback)"]
        MCPREG["LocalMCPRegistry (.mcp.json CRUD + Read-Only Env Discovery)"]
        AI["BYOK AI Providers (Gemini, OpenAI, Ollama via net/http)"]
    end

    CLI --> Core
    HTTP --> Core
    MCP -.-> Core
    Core --> PORTS
    PORTS --> FS
    PORTS --> PARSE
    PORTS --> MCPREG
    PORTS --> AI
```

---

## Quick Usage

### 1. One-step onboarding (`sophiacode init`)

Scans the repository, builds the PageRank map, interviews architectural gaps & legacy hotspots, writes `.agents/rules/{business-rules,protected-legacy,workflow}.md`, installs the on-demand `delivery-validation` skill, and idempotently syncs `AGENTS.md`, `CLAUDE.md`, and `.cursorrules` — all in **one command**:

```bash
# Offline heuristic mode (zero API keys required):
sophiacode init --dir /path/to/repo --no-ai

# Or BYOK AI-assisted discovery (reads GEMINI_API_KEY / OPENAI_API_KEY / OLLAMA_BASE_URL from env):
sophiacode init --dir /path/to/repo --provider auto

# Optional flags: skip bridge sync (--no-sync), choose targets (--targets agents,claude), or switch language (--lang pt):
sophiacode init --dir /path/to/repo --no-ai --lang pt
```

> **Language:** English is the default across CLI output, hotspot reasons, and generated `.agents/` templates. Pass `--lang pt` or set `SOPHIA_LANG=pt` for Portuguese.
> **Secret hygiene:** API keys are read strictly from environment variables and are never written to `.sophiacode/config.json`.

### 2. Map any repository (Zero LLM tokens)

Builds `.sophiacode/graph.json` and a token-budgeted `.agents/MAP.md` using **Go** (`go/ast`), **TypeScript/TSX/JS**, and **Python** dependency graphs + PageRank:

```bash
sophiacode map --dir /path/to/repo --budget 4000
# Focus boost (10x rank weight) on specific domain terms or simulate without writing:
sophiacode map --dir /path/to/repo --focus auth,billing --dry-run
```

### 3. Manage bridges, rules, lessons, MCPs & context budget

```bash
# Inspect bridges, rules, skills, connected MCPs, and always-on token budget (<24KB/file, <20k tokens):
sophiacode harness status --dir /path/to/repo

# Idempotently update managed blocks in AGENTS.md, CLAUDE.md, and .cursorrules:
sophiacode harness sync --dir /path/to/repo --targets agents,claude,cursor

# Record a mechanical lesson in .agents/lessons.md:
sophiacode harness lesson --dir /path/to/repo --tag GO --cause "Unbounded body" --action "Wrap with http.MaxBytesReader"

# Register a project-scoped MCP server in .mcp.json:
sophiacode harness mcp add --dir /path/to/repo --name sqlite --command npx --args "-y,@modelcontextprotocol/server-sqlite"
```

### 4. Generate specs, vertical tasks & subtasks (`sophiacode task`)

Decomposes a feature or change request into a Spec + vertically sliced Tasks + Subtasks under `.agents/specs/active/<slug>/`, using `graph.json` (or mapping in-memory if absent), flagging `RiskTier` (`tier0`/`tier1`/`tier2`), `PreservationNotes` for protected legacy/contracts, and frontend UI reuse tips:

```bash
# Offline heuristic breakdown (or omit --no-ai to enrich with BYOK AI):
sophiacode task new --dir /path/to/repo --no-ai "Implement OAuth login with JWT"

# Track progress from the CLI (synced with the REST API / Kanban):
sophiacode task list --dir /path/to/repo
sophiacode task show --dir /path/to/repo implement-oauth-login-with-jwt
sophiacode task move --dir /path/to/repo --slug implement-oauth-login-with-jwt --id T-1 --to in_progress
sophiacode task check --dir /path/to/repo --slug implement-oauth-login-with-jwt --subtask ST-1.1
sophiacode task archive --dir /path/to/repo implement-oauth-login-with-jwt
```

### 5. Language Blueprints (Contribute Any Language — No Go Required)

Built-in first-class parsers cover **Go**, **TypeScript/TSX/JS**, and **Python**. For every other ecosystem, SophiaCode ships declarative JSON **Language Blueprints** (`blueprints/*.json`) embedded via `go:embed`:

- **Built-in blueprints:** `rust`, `java-spring`, `csharp-dotnet`, `php-laravel`, `ruby-rails`
- **Zero bloat & zero token waste:** regexes compile lazily (`sync.Once`) only for extensions actually present in your repo, blueprints are never copied into `.agents/`, and only the matched stack's preservation rules flow into `sophiacode task new`.
- **Project-local overrides:** drop custom JSONs into `.sophiacode/blueprints/*.json`.

```bash
# List built-in + local blueprints:
sophiacode blueprint list --dir /path/to/repo

# Validate a blueprint JSON (schema, RE2 regexes, and match/non-match examples):
sophiacode blueprint validate blueprints/rust.json
```

Want to add your stack? Open a PR with a single JSON file in [`blueprints/`](blueprints/README.md) (CI validates it automatically) or submit our **Language Blueprint** GitHub Issue form!

### 6. Start the local REST JSON + SSE API server

Exposes the full control plane (ready for the upcoming Web UI) bound to `127.0.0.1`:

```bash
sophiacode serve --dir /path/to/repo --addr 127.0.0.1:4173
```

---

## What It Looks Like

Real output captured from running `sophiacode` on this repository:

```text
$ sophiacode map --dir . --dry-run
SophiaCode Map (sophiaCode-go) — dry-run (no files written)
  Stack: Go
  Files: 68 | Symbols: 458 | Edges: 381 | Hotspots: 46
  MAP.md: ~4001 tokens (55 files included, 13 omitted)

--- PREVIEW MAP.md ---
# SophiaCode Macro Map — sophiaCode-go

> **Agent Directive:** Read this map before opening files. Use the paths, symbols, and dependencies below to jump straight to relevant code without blind scanning.

- **Stack:** Go
- **Mapped files:** 68 | **Internal edges:** 381 | **Hotspots:** 46
- **Target budget:** 4000 tokens

## Ranked Repository Map (PageRank)

- `internal/core/domain/discovery.go` (Go, 96L, rank 0.0795)
  - Symbols: AIConfig:7, QAEntry:14, ProjectConfig:21, GapQuestion:34, HotspotPrompt:41, ...
- `internal/core/ports/ports.go` (Go, 40L, rank 0.0408) [tier2-contract]
  - Symbols: LegacyMarker:6, ParsedFile:13, FileScanner:23, LanguageParser:29, GraphStore:36
- `cmd/sophiacode/main.go` (Go, 69L, rank 0.0138) [entrypoint]
  - Symbols: apiServerRunner.Serve:31
  ...
> _13 lower-priority files omitted to fit the 4000-token budget (see `.sophiacode/graph.json` for the full graph)._
```

```text
$ sophiacode harness status --dir .
SophiaCode Harness Status — sophiaCode-go
  MAP.md: missing | lessons.md: missing
  Bridges:
    - AGENTS.md    (agents): missing
    - CLAUDE.md    (claude): missing
    - .cursorrules (cursor): missing
  Rules (0):
  Skills (0):
  Connected MCPs (0):
  Always-On Budget: ~0 / 20000 tokens [WITHIN BUDGET]
```

### Performance (Native Go Benchmarks)

Measured on `13th Gen Intel(R) Core(TM) i5-13450HX` (`windows/amd64`):

```bash
go test -ldflags="-s -w" -run=^$ -bench=. -benchmem ./internal/core/services/mapper
```

| Benchmark | Time / Op | Memory / Op | Allocs / Op |
| :--- | :---: | :---: | :---: |
| `BenchmarkComputePageRank` | **0.48 ms** (`477398 ns/op`) | `208,989 B/op` | `1,290 allocs/op` |
| `BenchmarkMapRepoInMemory` | **0.94 ms** (`940974 ns/op`) | `494,110 B/op` | `5,192 allocs/op` |

---

## Local HTTP REST + SSE API (`/api/v1`)

| Area | Endpoints | Notes |
| :--- | :--- | :--- |
| **Health & Config** | `GET /api/v1/health`, `GET/PUT /api/v1/config` | Non-secret project metadata only |
| **Map & Hotspots** | `GET /api/v1/map`, `POST /api/v1/map/refresh`, `GET /api/v1/hotspots`, `PATCH /api/v1/hotspots/{index}` | Reconciles `protected-legacy` tags, `MAP.md`, and `protected-legacy.md` |
| **Harness & Rules** | `GET /api/v1/harness/status`, `POST /api/v1/harness/sync`, `GET/PUT/DELETE /api/v1/harness/rules/{name}` | Tracks 18 KB warnings & 24 KB / 20k-token budget |
| **Skills & Lessons** | `GET/PUT/DELETE /api/v1/harness/skills/{name}`, `GET/PUT/POST /api/v1/harness/lessons` | Slug-validated `.agents/skills/` & `lessons.md` |
| **MCP Registry** | `GET/POST /api/v1/harness/mcps`, `DELETE /api/v1/harness/mcps/{name}` | Project `.mcp.json` CRUD + read-only env discovery (exposes `envKeys` only) |
| **Specs & Kanban** | `GET/POST /api/v1/specs`, `POST /api/v1/specs/generate`, `GET/PUT /api/v1/specs/{slug}`, `POST /api/v1/specs/{slug}/archive` | Backed directly by `.agents/specs/{active,archive}/` with vertical task generation |
| **Live Events** | `GET /api/v1/events` | Server-Sent Events stream for API mutations & file watcher |

**Built-in safety defaults:** `127.0.0.1` loopback bind, localhost-only CORS, `1 MiB` request cap (`http.MaxBytesReader` → HTTP `413`), and path-traversal protection across file/rule/skill/spec stores.

---

## Running Tests

```bash
gofmt -l .
go vet ./...
go test -race -count=1 -v ./...
```

> **Windows note:** If Windows Smart App Control blocks unsigned temporary test binaries or `CGO_ENABLED` is disabled for `-race`, run:
> ```powershell
> go test -ldflags="-s -w" -count=1 -v ./...
> ```

---

## Open Core & Licensing

- **Open Source Local Engine ([MIT License](LICENSE)):** The entire local CLI, PageRank mapper, legacy-shielding discovery, harness/MCP manager, REST/SSE API, and upcoming embedded Web UI & local STDIO MCP server are permanently MIT-licensed.
- **Optional Future Cloud/Team Services:** Any future hosted team features (such as managed Sophia Cloud AI via `ports.AIProvider` or multi-repo team memory sync) will live cleanly behind outbound adapter boundaries without restricting the local open-source tool.

---

## Repository Structure

```text
sophiaCode-go/
├── .github/workflows/
│   ├── ci.yml                            # gofmt, go vet, go test -race, go build
│   └── release.yml                       # Tag-triggered v* cross-platform binaries + checksums
├── blueprints/
│   ├── README.md                         # How to contribute a language blueprint (1 JSON, no Go)
│   ├── embed.go                          # go:embed *.json
│   └── *.json                            # rust, java-spring, csharp-dotnet, php-laravel, ruby-rails
├── cmd/sophiacode/
│   └── main.go                           # Composition root (supports -ldflags -X main.version)
├── docs/
│   └── ARQUITETURA.md                    # Full product specification & 9-phase roadmap (PT-BR)
├── scripts/
│   ├── install.sh                        # 1-line POSIX installer (Linux/macOS, SHA-256 verified)
│   └── install.ps1                       # 1-line PowerShell installer (Windows, SHA-256 verified)
├── CHANGELOG.md                          # Version history
├── CONTRIBUTING.md                       # Hexagonal boundaries & PR guidelines
├── LICENSE                               # MIT License
├── README.md
├── SECURITY.md                           # Vulnerability reporting & security invariants
├── go.mod                                # github.com/DI3G0Amador/sophiacode-go (go 1.24.0, 0 external deps)
└── internal/
    ├── core/
    │   ├── domain/                       # Pure entities (RepoGraph, Discovery, Harness, Spec, Lang)
    │   ├── ports/                        # Driving/driven interfaces
    │   └── services/                     # mapper, discovery, harness, specs
    └── adapters/
        ├── inbound/
        │   ├── cli/                      # Router, terminal prompter & POSIX exit codes (0/1/2)
        │   └── http/                     # REST JSON + SSE server & file watcher
        └── outbound/
            ├── ai/                       # Pure net/http BYOK clients (Gemini, OpenAI, Ollama)
            ├── fs/                       # .gitignore scanner, config/rules/harness/spec stores
            ├── mcpregistry/              # .mcp.json CRUD + read-only env MCP discovery
            └── parsers/                  # Go (go/ast), TypeScript/TSX/JS, Python & generic fallback
```

---

## Roadmap

- [x] **Phase 0–1:** Hexagonal foundation, CLI router, `.gitignore` scanner, Go/TS parsers, PageRank & `MAP.md` budgeter
- [x] **Phase 2:** Gap discovery interview & legacy business-rule shielding (`sophiacode init`)
- [x] **Phase 3:** Universal harness manager, idempotent root bridges, lessons, budget & MCP registry (`sophiacode harness`)
- [x] **Phase 4:** Local REST JSON + SSE API server (`sophiacode serve`)
- [x] **Phase 5:** Spec & vertically sliced task/subtask generator (`sophiacode task` & `POST /api/v1/specs/generate`)
- [ ] **Phase 6:** Embedded Web UI ("Agents OneDrive" + drag-and-drop Kanban via `go:embed`)
- [ ] **Phase 7:** Local STDIO MCP server (`sophiacode mcp`) & cross-harness `HANDOFF.md`
- [ ] **Phase 8:** Mechanical Quality Gates (`sophiacode audit` with SHA-256 immutable shields) & Sophia Cloud AI adapter

See [docs/ARQUITETURA.md](docs/ARQUITETURA.md) for the detailed Portuguese architecture specification, [CONTRIBUTING.md](CONTRIBUTING.md) to contribute, and [CHANGELOG.md](CHANGELOG.md) for release notes.
