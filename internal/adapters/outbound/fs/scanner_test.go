package fs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLocalScannerScan(t *testing.T) {
	root := t.TempDir()

	writeTestFile(t, root, ".gitignore", `
# Ignored artifacts
*.log
secret/
ignored.txt
!important.log
**/generated/*.ts
`)
	writeTestFile(t, root, "main.go", "package main\n")
	writeTestFile(t, root, "internal/app/service.go", "package app\n")
	writeTestFile(t, root, "node_modules/pkg/index.js", "module.exports = {}\n")
	writeTestFile(t, root, ".git/config", "[core]\n")
	writeTestFile(t, root, ".agents/MAP.md", "# old\n")
	writeTestFile(t, root, ".sophiacode/graph.json", "{}\n")
	writeTestFile(t, root, "AGENTS.md", "<!-- sophiacode:start -->\n")
	writeTestFile(t, root, "CLAUDE.md", "<!-- sophiacode:start -->\n")
	writeTestFile(t, root, ".cursorrules", "<!-- sophiacode:start -->\n")
	writeTestFile(t, root, ".tanstack/tmp/cache.json", "{}\n")
	writeTestFile(t, root, "pnpm-lock.yaml", "lockfileVersion: '9.0'\n")
	writeTestFile(t, root, "package-lock.json", "{}\n")
	writeTestFile(t, root, "src/assets/logo.svg", "<svg></svg>\n")
	writeTestFile(t, root, "debug.log", "noise\n")
	writeTestFile(t, root, "important.log", "keep\n")
	writeTestFile(t, root, "secret/keys.txt", "secret\n")
	writeTestFile(t, root, "ignored.txt", "ignored\n")
	writeTestFile(t, root, "src/generated/types.ts", "export type X = string\n")
	writeTestFile(t, root, "assets/logo.png", "\x89PNG\r\n")

	scanner := NewLocalScanner()
	got, err := scanner.Scan(root)
	if err != nil {
		t.Fatalf("Scan returned unexpected error: %v", err)
	}

	want := []string{
		".gitignore",
		"important.log",
		"internal/app/service.go",
		"main.go",
	}

	if !slices.Equal(got, want) {
		t.Fatalf("Scan() mismatch:\ngot:  %v\nwant: %v", got, want)
	}
}

func TestLocalScannerReadFileSafety(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	writeTestFile(t, root, "src/app.ts", "export const ok = true;\n")
	writeTestFile(t, outside, "secret.txt", "outside")

	scanner := NewLocalScanner()

	data, err := scanner.ReadFile(root, "src/app.ts")
	if err != nil {
		t.Fatalf("ReadFile valid path failed: %v", err)
	}
	if string(data) != "export const ok = true;\n" {
		t.Fatalf("unexpected file contents: %q", string(data))
	}

	invalidPaths := []string{
		"../secret.txt",
		"src/../../secret.txt",
		"",
		filepath.Join(outside, "secret.txt"),
	}
	for _, p := range invalidPaths {
		if _, err := scanner.ReadFile(root, p); err == nil {
			t.Errorf("expected error for invalid/traversal path %q, got nil", p)
		}
	}
}

func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}
