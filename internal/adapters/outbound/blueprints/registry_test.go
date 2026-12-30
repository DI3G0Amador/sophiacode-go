package blueprints

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAllEmbeddedBlueprintsValid(t *testing.T) {
	reg := NewRegistry()
	bps, err := reg.List("")
	if err != nil {
		t.Fatalf("List embedded blueprints failed: %v", err)
	}
	if len(bps) < 5 {
		t.Fatalf("expected at least 5 embedded blueprints, got %d", len(bps))
	}

	seen := make(map[string]bool)
	for _, bp := range bps {
		if seen[bp.ID] {
			t.Fatalf("duplicate embedded blueprint id %q", bp.ID)
		}
		seen[bp.ID] = true
		if err := ValidateBlueprint(bp); err != nil {
			t.Errorf("embedded blueprint %q failed validation: %v", bp.ID, err)
		}
	}
}

func TestLocalBlueprintOverrideAndMatchForFiles(t *testing.T) {
	root := t.TempDir()
	localDir := filepath.Join(root, ".sophiacode", "blueprints")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}

	custom := `{
  "schemaVersion": "1.0",
  "id": "rust",
  "name": "Rust Custom",
  "language": "Rust",
  "extensions": [".rs"],
  "detectFiles": ["Cargo.toml"],
  "dangerPatterns": [
    {
      "code": "CUSTOM_EXPECT",
      "pattern": "\\.expect\\s*\\(",
      "severity": "medium",
      "message": "Avoid expect() in custom service",
      "exampleMatch": "x.expect(\"boom\")",
      "exampleNonMatch": "x?"
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(localDir, "rust.json"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := NewRegistry()

	// Unmatched Go-only repo returns 0 blueprints (zero overhead, zero extra tokens).
	goOnly, err := reg.MatchForFiles(root, []string{"go.mod", "main.go", "internal/app/service.go"})
	if err != nil {
		t.Fatalf("MatchForFiles go-only failed: %v", err)
	}
	if len(goOnly) != 0 {
		t.Fatalf("expected 0 matched blueprints for Go-only repo, got %+v", goOnly)
	}

	// Rust repo matches ONLY the overridden local Rust blueprint.
	rustMatched, err := reg.MatchForFiles(root, []string{"Cargo.toml", "src/main.rs"})
	if err != nil {
		t.Fatalf("MatchForFiles rust failed: %v", err)
	}
	if len(rustMatched) != 1 || rustMatched[0].Name != "Rust Custom" {
		t.Fatalf("expected local Rust Custom override, got %+v", rustMatched)
	}

	// Multi-stack repo matches Rust + PHP only.
	mixed, err := reg.MatchForFiles(root, []string{"src/lib.rs", "composer.json"})
	if err != nil {
		t.Fatalf("MatchForFiles mixed failed: %v", err)
	}
	ids := []string{mixed[0].ID, mixed[1].ID}
	if !slices.Equal(ids, []string{"php-laravel", "rust"}) {
		t.Fatalf("unexpected mixed matches: %v", ids)
	}
}

func TestValidateFileRejectsBrokenRegexAndBadExample(t *testing.T) {
	dir := t.TempDir()
	badPath := filepath.Join(dir, "bad.json")
	bad := `{
  "schemaVersion": "1.0",
  "id": "bad",
  "name": "Bad",
  "language": "Bad",
  "extensions": [".bad"],
  "dangerPatterns": [
    {
      "code": "BAD_MATCH",
      "pattern": "\\bfoo\\b",
      "severity": "high",
      "message": "bad",
      "exampleMatch": "bar",
      "exampleNonMatch": "baz"
    }
  ]
}`
	if err := os.WriteFile(badPath, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateFile(badPath); err == nil {
		t.Fatal("expected ValidateFile to fail when pattern does not match exampleMatch")
	}
}
