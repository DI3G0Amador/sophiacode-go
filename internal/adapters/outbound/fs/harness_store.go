package fs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.HarnessStore = (*LocalStore)(nil)

var skillSlugRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

// ReadRootFile reads a root-level file such as AGENTS.md, CLAUDE.md, or .cursorrules.
func (s *LocalStore) ReadRootFile(rootDir, filename string) (string, bool, error) {
	cleanName, err := validateRuleFilename(filename)
	if err != nil {
		return "", false, err
	}

	target := filepath.Join(rootDir, cleanName)
	raw, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read root file %s: %w", cleanName, err)
	}
	return string(raw), true, nil
}

// WriteRootFile writes a root-level file safely inside rootDir.
func (s *LocalStore) WriteRootFile(rootDir, filename, content string) error {
	cleanName, err := validateRuleFilename(filename)
	if err != nil {
		return err
	}

	target := filepath.Join(rootDir, cleanName)
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write root file %s: %w", cleanName, err)
	}
	return nil
}

// ReadMap reads <rootDir>/.agents/MAP.md.
func (s *LocalStore) ReadMap(rootDir string) (string, bool, error) {
	target := filepath.Join(rootDir, ".agents", "MAP.md")
	raw, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read MAP.md: %w", err)
	}
	return string(raw), true, nil
}

// ReadLessons reads <rootDir>/.agents/lessons.md.
func (s *LocalStore) ReadLessons(rootDir string) (string, bool, error) {
	target := filepath.Join(rootDir, ".agents", "lessons.md")
	raw, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read lessons.md: %w", err)
	}
	return string(raw), true, nil
}

// SaveLessons persists <rootDir>/.agents/lessons.md.
func (s *LocalStore) SaveLessons(rootDir, content string) error {
	dir := filepath.Join(rootDir, ".agents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .agents directory: %w", err)
	}
	target := filepath.Join(dir, "lessons.md")
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write lessons.md: %w", err)
	}
	return nil
}

// ListSkills enumerates skill directories under <rootDir>/.agents/skills/.
func (s *LocalStore) ListSkills(rootDir string) ([]domain.SkillInfo, error) {
	skillsDir := filepath.Join(rootDir, ".agents", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []domain.SkillInfo{}, nil
		}
		return nil, fmt.Errorf("read .agents/skills directory: %w", err)
	}

	var skills []domain.SkillInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		skillMDPath := filepath.Join(skillsDir, e.Name(), "SKILL.md")
		info := domain.SkillInfo{
			Name: e.Name(),
			Path: ".agents/skills/" + e.Name(),
		}
		if raw, err := os.ReadFile(skillMDPath); err == nil {
			info.HasSkillMD = true
			info.SizeBytes = int64(len(raw))
			info.Description = extractFrontmatterDescription(string(raw))
		}
		skills = append(skills, info)
	}

	sort.Slice(skills, func(i, j int) bool {
		return skills[i].Name < skills[j].Name
	})
	return skills, nil
}

// ReadSkill reads <rootDir>/.agents/skills/<name>/SKILL.md.
func (s *LocalStore) ReadSkill(rootDir, name string) (string, bool, error) {
	slug := strings.TrimSpace(name)
	if !skillSlugRe.MatchString(slug) {
		return "", false, fmt.Errorf("invalid skill name %q (allowed: letters, digits, '-' and '_')", name)
	}
	target := filepath.Join(rootDir, ".agents", "skills", slug, "SKILL.md")
	raw, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read skill %s: %w", slug, err)
	}
	return string(raw), true, nil
}

// SaveSkill writes <rootDir>/.agents/skills/<name>/SKILL.md after validating the skill slug.
func (s *LocalStore) SaveSkill(rootDir, name, skillMD string) error {
	slug := strings.TrimSpace(name)
	if !skillSlugRe.MatchString(slug) {
		return fmt.Errorf("invalid skill name %q (allowed: letters, digits, '-' and '_')", name)
	}

	dir := filepath.Join(rootDir, ".agents", "skills", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create skill directory %s: %w", slug, err)
	}

	target := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(target, []byte(skillMD), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", target, err)
	}
	return nil
}

// DeleteSkill removes <rootDir>/.agents/skills/<name> completely.
func (s *LocalStore) DeleteSkill(rootDir, name string) (bool, error) {
	slug := strings.TrimSpace(name)
	if !skillSlugRe.MatchString(slug) {
		return false, fmt.Errorf("invalid skill name %q (allowed: letters, digits, '-' and '_')", name)
	}
	dir := filepath.Join(rootDir, ".agents", "skills", slug)
	if _, err := os.Stat(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("stat skill %s: %w", slug, err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return false, fmt.Errorf("delete skill %s: %w", slug, err)
	}
	return true, nil
}

func extractFrontmatterDescription(content string) string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return ""
	}
	rest := strings.TrimPrefix(normalized, "---\n")
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return ""
	}
	frontmatter := rest[:endIdx]
	lines := strings.Split(frontmatter, "\n")

	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, "description:") {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(trimmed, "description:"))
		if val == ">" || val == ">-" || val == "|" || val == "|-" {
			var parts []string
			for j := i + 1; j < len(lines); j++ {
				next := lines[j]
				if len(next) > 0 && (next[0] == ' ' || next[0] == '\t') {
					parts = append(parts, strings.TrimSpace(next))
				} else {
					break
				}
			}
			return strings.Join(parts, " ")
		}
		val = strings.Trim(val, `"'`)
		return val
	}
	return ""
}
