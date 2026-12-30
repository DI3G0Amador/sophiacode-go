# Language Blueprints

Language Blueprints let **anyone** teach SophiaCode the pitfalls, contracts, and coding standards of any programming language or framework using **one declarative JSON file** — **no Go code required**.

## Why Blueprints Have Zero Runtime & Token Bloat

- Embedded directly inside the Go binary via `go:embed` (each JSON is only ~1.5–2 KB).
- **Never** copied into `.agents/` and **never** sent in bulk to any LLM.
- Regexes are compiled **lazily (`sync.Once`) only when a repository actually contains a file with that extension**.
- Only the matched stack's `preservationRules` are surfaced inside `sophiacode task new`.

## Built-in Blueprints

| File | Stack | Extensions |
| :--- | :--- | :--- |
| `rust.json` | Rust | `.rs` |
| `java-spring.json` | Java / Spring Boot | `.java` |
| `csharp-dotnet.json` | C# / .NET | `.cs` |
| `php-laravel.json` | PHP / Laravel | `.php` |
| `ruby-rails.json` | Ruby / Rails | `.rb` |

*(Go, TypeScript/TSX/JS, and Python already have dedicated first-class parsers in `internal/adapters/outbound/parsers/`.)*

## Contributing a New Blueprint

1. Copy any file above (e.g., `rust.json`) to `blueprints/<id>.json`.
2. Fill in `id`, `name`, `language`, `extensions` (starting with `.`), `detectFiles`, `entrypoints`, `testPatterns`, `importPatterns`, `symbolRules`, `contractSurfaces`, `dangerPatterns` (each with valid Go RE2 regex, `exampleMatch`, and `exampleNonMatch`), and `preservationRules`.
3. Validate locally (optional — CI also runs `TestAllEmbeddedBlueprintsValid` automatically on every PR):
   ```bash
   sophiacode blueprint validate blueprints/<id>.json
   ```
4. Open a PR with just that single `.json` file — or submit our **Language Blueprint** GitHub Issue form if you prefer not to open a PR.

## Project-Local Overrides

Teams can also drop custom or overriding blueprints into `.sophiacode/blueprints/*.json` inside their own repository (a local blueprint with the same `id` overrides the built-in one).
