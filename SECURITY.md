# Security Policy

## Supported Versions

| Version | Supported |
| :--- | :--- |
| `0.2.x` (`main`) | Yes |
| `< 0.2.0` | No |

## Built-in Security Guarantees

SophiaCode handles repository metadata, local MCP configuration files, and optional BYOK LLM calls. The codebase enforces the following invariants:

1. **Zero Secret Persistence:** LLM API keys (`GEMINI_API_KEY`, `OPENAI_API_KEY`) are read from environment variables in memory only and are never stored in `.sophiacode/config.json`.
2. **MCP Secret Redaction:** Environment MCP discovery (`~/.claude.json`, `~/.cursor/mcp.json`, `~/.gemini/...`) is strictly read-only, and API/CLI responses expose only sorted `envKeys` — never environment variable values.
3. **Loopback-Only Local API:** `sophiacode serve` binds to `127.0.0.1:4173` by default, restricts CORS to `localhost` / `127.0.0.1` origins, and caps JSON request bodies at `1 MiB` (`http.MaxBytesReader` → HTTP `413`).
4. **Path Traversal Protection:** File reads, modular rule operations, skills, and spec slugs reject `..` segments, path separators, and paths escaping the target repository root.

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for suspected security vulnerabilities.

Instead, report privately via [GitHub Security Advisories](https://github.com/DI3G0Amador/sophiacode-go/security/advisories/new) (or contact the maintainer directly via GitHub profile) with:
- A clear description of the issue and potential impact
- Steps or a minimal test case to reproduce it

We will acknowledge reports promptly and prepare a fix before public disclosure.
