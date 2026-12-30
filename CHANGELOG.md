# Changelog

All notable changes to **SophiaCode (Go Edition)** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.3.1] - 2026-12-30

### Added
- **Community Language Blueprints (`blueprints/*.json` via `go:embed`):**
  - Declarative JSON schema (`domain.LanguageBlueprint` & `ports.BlueprintRegistry`) for adding any language/framework without writing Go code.
  - Shipped 5 validated starter blueprints: `rust`, `java-spring`, `csharp-dotnet`, `php-laravel`, and `ruby-rails` (each ~1.5–2 KB, with `exampleMatch`/`exampleNonMatch` self-tests).
  - Added lazy per-extension `BlueprintParser` (`sync.Once` RE2 compilation only for extensions actually present in the repository — zero runtime or LLM token bloat on unmatched stacks).
  - Added project-local override support via `.sophiacode/blueprints/*.json`.
  - Integrated matched blueprints into `DetectStack`, `ClassifyNodeKind` (`testPatterns`), `ComputePageRank` (`entrypoints`), `DetectHotspots` (`contractSurfaces` & `dangerPatterns` with `ignoreInTests`), and `specs.Generate` (`preservationRules`).
  - Added CLI commands `sophiacode blueprint list` and `sophiacode blueprint validate <file.json>`.
  - Added CI validation test `TestAllEmbeddedBlueprintsValid`, documentation in `blueprints/README.md`, and GitHub Issue Form `.github/ISSUE_TEMPLATE/language-blueprint.yml`.

## [0.3.0] - 2026-12-30

### Added
- **Phase 5 — Spec, Vertical Task & Subtask Generator (`sophiacode task`):**
  - Added `RiskTier` (`tier0` / `tier1` / `tier2`), `PreservationNotes`, `TaskGenerateOptions`, and `TaskGenerateResult` to `internal/core/domain/spec.go`.
  - Implemented `specs.Service.Generate` (offline heuristic breakdown + optional BYOK AI enrichment with automatic fallback and mechanical preservation enforcement), `MoveTask`, and `ToggleSubtask` in `internal/core/services/specs/`.
  - Auto-maps the repository in memory when `.sophiacode/graph.json` does not exist yet, flags protected legacy hits, Tier 2 contract surfaces (`ports/`, `migrations/*.sql`, OpenAPI), and frontend UI component reuse tips.
  - Added `sophiacode task` CLI subcommands (`new`, `list`, `show`, `move`, `check`, `archive`) with English default and `--lang pt` support.
  - Exposed `POST /api/v1/specs/generate` on the local REST API (publishing SSE `spec_created` when saved).
  - Updated `RenderTasksMarkdownWithLang` to display `Risk Tier` and `Preservation` notes in `tasks.md`.

## [0.2.3] - 2026-12-23

### Fixed
- **Scanner ignores generated harness bridges:** Added `AGENTS.md`, `CLAUDE.md`, and `.cursorrules` to `defaultIgnoredFiles` so subsequent `sophiacode init` / `map` runs keep the mapped file count stable instead of indexing SophiaCode's own root bridges.
- **Reduced hotspot noise on React/CSS projects:** Skipped `LARGE_FILE` alerts on stylesheet files (`.css`, `.scss`, `.sass`, `.less`), raised `LONG_FUNCTION` thresholds for `.tsx`/`.jsx` (`200` medium / `350` high, keeping `80`/`150` for all other languages), and excluded zero-fan-out leaf utilities (`utils/`, `helpers/`, `lib/`, `icons.*`) from `HIGH_COUPLING` alerts while gently damping their PageRank (`0.5x`).
- **Hardened `scripts/install.ps1`:** Wrapped installation logic in a scoped `Install-SophiaCode` function to prevent variable leakage when run via `irm ... | iex`, and appended the install directory to the current session's `$env:Path` so `sophiacode version` works immediately in the same terminal.
- **Cleaned test fixtures:** Replaced placeholder MCP server name in unit tests with `remote-mcp`.

## [0.2.2] - 2026-12-21

### Added
- **1-step onboarding (`sophiacode init`):** Automatically syncs root bridges (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`), `.agents/lessons.md`, `.agents/rules/workflow.md`, and `.agents/skills/delivery-validation/SKILL.md` after discovery (opt out with `--no-sync`, filter with `--targets`), printing a concise next-steps summary.
- **English default & `--lang en|pt` (`SOPHIA_LANG`):** Aligned CLI output, hotspot reasons, interactive prompts, and generated `.agents/` templates to English by default with full Portuguese support via `--lang pt` or `SOPHIA_LANG=pt` (persisted in `.sophiacode/config.json`).
- **Python parser & internal import resolution:** Added pure-Go `PythonParser` (`Supports` `.py`, top-level `def`/`async def`/`class`, docstring skipping, indentation nesting, relative & package imports, legacy & destructive patterns) plus Python dependency resolution, `test_*.py` / `*_test.py` classification, and `main.py`/`app.py` entrypoint recognition.
- **1-line cross-platform installers:** Added SHA-256-verified `scripts/install.sh` (Linux/macOS) and `scripts/install.ps1` (Windows PowerShell) for zero-Go installation from GitHub Releases.
- **Visual README examples & benchmark table:** Added real `sophiacode map --dry-run` and `sophiacode harness status` output snippets plus native Go benchmark numbers (`BenchmarkComputePageRank`, `BenchmarkMapRepoInMemory`).
- Default on-demand `.agents/skills/delivery-validation/SKILL.md` installed during `sophiacode harness sync` (Review Tiering 0/1/2, Preservation Contract, Production Safety Gate, Delivery Receipt) without increasing the always-on token budget; updated `workflow.md` template with Review Tiering guidance.
- `Kotlin`, `Gradle`, and `Android` stack detection in `DetectStack`, plus `.kt`/`.kts`/`.gradle`/`.xml` language labels in `GenericParser`.
- Tier-2 hotspot detection: `CONTRACT_SURFACE` (with `tier2-contract` node tag) for `ports/`, `migrations/*.sql`, and OpenAPI/Swagger contracts, plus `DESTRUCTIVE_MIGRATION` (high severity) for destructive Room/SQL patterns (`fallbackToDestructiveMigration(`, `DROP TABLE`).
- Native Go benchmarks (`BenchmarkComputePageRank` and `BenchmarkMapRepoInMemory`) in `internal/core/services/mapper/benchmark_test.go`.
- Updated `docs/ARQUITETURA.md` roadmap for Phase 5 (`RiskTier`, `PreservationNotes`) and Phase 8 (`Anti-Skip`, `Preservation`, `UI Component Reuse`, `Context Budget` guards, `--bench` P50/P90/P99 & bundle budget).

### Changed
- Moved CLI entrypoint from root `main.go` to `cmd/sophiacode/main.go` so `go install github.com/DI3G0Amador/sophiacode-go/cmd/sophiacode@latest` installs a binary named `sophiacode` (updated `.github/workflows/release.yml`, `README.md`, and `docs/ARQUITETURA.md`).

## [0.2.1] - 2026-12-15

### Added
- 1-command Go installation support via `module github.com/DI3G0Amador/sophiacode-go` (`go install ...@latest`).
- Cross-platform tag-based GitHub Actions release workflow (`.github/workflows/release.yml`) building static binaries (`linux`, `darwin`, `windows` for `amd64`/`arm64`) with `checksums.txt`.
- Build-time version injection via `-ldflags="-X main.version=..."` (`sophiacode version`).
- `gofmt` verification step in `.github/workflows/ci.yml`.
- Open-source governance files: `CHANGELOG.md`, `CONTRIBUTING.md`, `SECURITY.md`, and `docs/ARQUITETURA.md`.

## [0.2.0] - 2026-12-15

### Added
- **Phase 0–1 (`sophiacode map`):** Pure Go Hexagonal core, `.gitignore`-aware scanner, `go/ast` & TypeScript/TSX/JS parsers, internal dependency resolver (including TS ESM `.js` -> `.ts`), PageRank scorer, legacy hotspot detector, annotation preservation across re-maps, and token-budgeted `.agents/MAP.md`.
- **Phase 2 (`sophiacode init`):** BYOK AI providers (`Gemini`, `OpenAI`, `Ollama`) using pure `net/http`, offline heuristic fallback, interactive gap & legacy-hotspot interview, and generation of `.agents/rules/business-rules.md` and `protected-legacy.md`.
- **Phase 3 (`sophiacode harness`):** Idempotent root bridges (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`), `.agents/lessons.md`, `.agents/skills/` listing, `.mcp.json` CRUD + read-only environment MCP discovery (redacting secret values to `envKeys` only), and always-on context budget checks (`18 KB` warning / `24 KB` / `20,000 tokens`).
- **Phase 4 (`sophiacode serve`):** Loopback REST JSON + SSE API server (`127.0.0.1:4173`), live file watcher, specs/Kanban persistence under `.agents/specs/{active,archive}/`, localhost CORS, and `1 MiB` request body limit.

### Fixed
- Filtered lockfiles (`pnpm-lock.yaml`, `package-lock.json`, etc.), framework caches (`.tanstack`, `.turbo`), and `.svg` assets from repository mapping.
- Made `DetectStack` deterministic and added Tailwind CSS, TanStack Router/Query, Oxlint, Svelte, and Vue detection.
- Preserved framework dunder files (`__root.tsx`, `__layout.tsx`), tagged `src/main.tsx` entrypoints, tagged/deprioritized generated files (`*.gen.ts`), and restricted TypeScript symbol extraction to top-level declarations (`braceDepth == 0`).
