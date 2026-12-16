# Changelog

All notable changes to **SophiaCode (Go Edition)** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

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
