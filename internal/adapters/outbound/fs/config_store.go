package fs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var (
	_ ports.ConfigStore = (*LocalStore)(nil)
	_ ports.RulesStore  = (*LocalStore)(nil)
)

// SaveConfig persists .sophiacode/config.json without storing API secrets.
func (s *LocalStore) SaveConfig(rootDir string, cfg *domain.ProjectConfig) error {
	if cfg == nil {
		return fmt.Errorf("cannot save nil config")
	}

	dir := filepath.Join(rootDir, ".sophiacode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .sophiacode directory: %w", err)
	}

	payload, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal project config: %w", err)
	}
	payload = append(payload, '\n')

	target := filepath.Join(dir, "config.json")
	if err := os.WriteFile(target, payload, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	return nil
}

// LoadConfig reads <rootDir>/.sophiacode/config.json, returning wrapped os.ErrNotExist if absent.
func (s *LocalStore) LoadConfig(rootDir string) (*domain.ProjectConfig, error) {
	target := filepath.Join(rootDir, ".sophiacode", "config.json")
	raw, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", target, err)
	}

	var cfg domain.ProjectConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("unmarshal %s: %w", target, err)
	}
	return &cfg, nil
}

// SaveRule writes a single modular markdown rule file under <rootDir>/.agents/rules/.
func (s *LocalStore) SaveRule(rootDir, filename, content string) error {
	cleanName, err := validateRuleFilename(filename)
	if err != nil {
		return err
	}

	dir := filepath.Join(rootDir, ".agents", "rules")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .agents/rules directory: %w", err)
	}

	target := filepath.Join(dir, cleanName)
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write rule %s: %w", target, err)
	}
	return nil
}

// LoadRule reads a rule file from <rootDir>/.agents/rules/.
func (s *LocalStore) LoadRule(rootDir, filename string) (string, error) {
	cleanName, err := validateRuleFilename(filename)
	if err != nil {
		return "", err
	}

	target := filepath.Join(rootDir, ".agents", "rules", cleanName)
	raw, err := os.ReadFile(target)
	if err != nil {
		return "", fmt.Errorf("read rule %s: %w", target, err)
	}
	return string(raw), nil
}

// ListRules returns sorted .md filenames under <rootDir>/.agents/rules/.
func (s *LocalStore) ListRules(rootDir string) ([]string, error) {
	dir := filepath.Join(rootDir, ".agents", "rules")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("read rules directory: %w", err)
	}

	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	return files, nil
}

// DeleteRule removes <rootDir>/.agents/rules/<filename>, returning false if it did not exist.
func (s *LocalStore) DeleteRule(rootDir, filename string) (bool, error) {
	cleanName, err := validateRuleFilename(filename)
	if err != nil {
		return false, err
	}
	target := filepath.Join(rootDir, ".agents", "rules", cleanName)
	if err := os.Remove(target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("delete rule %s: %w", cleanName, err)
	}
	return true, nil
}

func validateRuleFilename(filename string) (string, error) {
	trimmed := strings.TrimSpace(filename)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return "", fmt.Errorf("invalid rule filename %q", filename)
	}
	if strings.Contains(trimmed, "/") || strings.Contains(trimmed, `\`) || strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("rule filename must not contain path separators or traversal: %q", filename)
	}
	return trimmed, nil
}
