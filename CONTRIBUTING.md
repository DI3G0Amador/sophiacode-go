# Contributing to SophiaCode (Go Edition)

Thank you for your interest in contributing to **SophiaCode**!

## Architecture & Engineering Rules

1. **Zero External Dependencies in Core:** `go.mod` currently uses only the Go standard library. Any proposal to add an external module requires explicit discussion and justification.
2. **Strict Hexagonal Boundaries:**
   - `internal/core/domain`, `internal/core/ports`, and `internal/core/services` must **never** import `internal/adapters/...`, terminal I/O, disk/OS-specific helpers, or `net/http`.
   - Every outbound/inbound adapter implementation should declare a compile-time interface guard (`var _ ports.SomePort = (*ConcreteImpl)(nil)`).
3. **TDD & No Test Frauds:**
   - Write table-driven unit tests for new behavior and regression tests for every bug fix.
   - Never skip tests (`t.Skip`) or weaken assertions to make a suite pass.
4. **Security Invariants:**
   - Never persist API keys inside `.sophiacode/config.json`.
   - Never expose MCP environment secret values (`env`) — expose only key names (`EnvKeys`).
   - Validate filenames/slugs against path traversal and keep HTTP bindings loopback-only (`127.0.0.1`) with `http.MaxBytesReader`.

## Local Development Workflow

```bash
# Format all Go code
gofmt -w .

# Static analysis
go vet ./...

# Run full test suite (use -race on Linux/macOS or CGO-enabled Windows)
go test -race -count=1 -v ./...
```

> **Windows note:** If Windows Smart App Control blocks unsigned temporary test binaries, run:
> `go test -ldflags="-s -w" -count=1 -v ./...`

## Pull Request Checklist

- [ ] `gofmt -l .` returns no unformatted files
- [ ] `go vet ./...` passes with exit code `0`
- [ ] All unit/integration tests pass without `-skip`
- [ ] Conventional Commit message (`feat:`, `fix:`, `docs:`, `chore:`, `refactor:`, `test:`)
- [ ] `CHANGELOG.md` updated for user-facing changes
