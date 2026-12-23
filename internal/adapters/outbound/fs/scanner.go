package fs

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

var _ ports.FileScanner = (*LocalScanner)(nil)

var defaultIgnoredDirs = map[string]bool{
	".git":          true,
	".hg":           true,
	".svn":          true,
	"node_modules":  true,
	"vendor":        true,
	"dist":          true,
	"dist-ssr":      true,
	"build":         true,
	"out":           true,
	".next":         true,
	".nuxt":         true,
	".tanstack":     true,
	".turbo":        true,
	".cache":        true,
	".svelte-kit":   true,
	".parcel-cache": true,
	"coverage":      true,
	"__pycache__":   true,
	".venv":         true,
	".sophiacode":   true,
	".agents":       true,
	".idea":         true,
	".vscode":       true,
}

var defaultIgnoredFiles = map[string]bool{
	"package-lock.json": true,
	"pnpm-lock.yaml":    true,
	"yarn.lock":         true,
	"bun.lock":          true,
	"bun.lockb":         true,
	"cargo.lock":        true,
	"poetry.lock":       true,
	"agents.md":         true,
	"claude.md":         true,
	".cursorrules":      true,
}

var binaryExtensions = map[string]bool{
	".png":    true,
	".jpg":    true,
	".jpeg":   true,
	".gif":    true,
	".webp":   true,
	".svg":    true,
	".ico":    true,
	".pdf":    true,
	".zip":    true,
	".tar":    true,
	".gz":     true,
	".exe":    true,
	".dll":    true,
	".so":     true,
	".dylib":  true,
	".woff":   true,
	".woff2":  true,
	".ttf":    true,
	".eot":    true,
	".mp4":    true,
	".mp3":    true,
	".wasm":   true,
	".db":     true,
	".sqlite": true,
}

type ignoreRule struct {
	pattern          string
	negated          bool
	dirOnly          bool
	anchored         bool
	doubleStarPrefix bool
}

// LocalScanner walks a local repository respecting noise directories and .gitignore rules.
type LocalScanner struct{}

// NewLocalScanner constructs a LocalScanner.
func NewLocalScanner() *LocalScanner {
	return &LocalScanner{}
}

// Scan returns sorted forward-slash relative file paths under rootDir.
func (s *LocalScanner) Scan(rootDir string) ([]string, error) {
	info, err := os.Stat(rootDir)
	if err != nil {
		return nil, fmt.Errorf("stat root dir %q: %w", rootDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("root path %q is not a directory", rootDir)
	}

	rules := loadGitIgnore(rootDir)
	hasNegations := false
	for _, r := range rules {
		if r.negated {
			hasNegations = true
			break
		}
	}

	var files []string
	err = filepath.WalkDir(rootDir, func(fullPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		relOS, err := filepath.Rel(rootDir, fullPath)
		if err != nil {
			return err
		}
		if relOS == "." {
			return nil
		}

		rel := filepath.ToSlash(relOS)
		base := path.Base(rel)

		if d.IsDir() {
			if defaultIgnoredDirs[base] {
				return filepath.SkipDir
			}
			if !hasNegations && isIgnored(rules, rel, true) {
				return filepath.SkipDir
			}
			return nil
		}

		if isIgnored(rules, rel, false) {
			return nil
		}
		if defaultIgnoredFiles[strings.ToLower(base)] {
			return nil
		}
		if binaryExtensions[strings.ToLower(path.Ext(base))] {
			return nil
		}

		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk repository %q: %w", rootDir, err)
	}

	sort.Strings(files)
	return files, nil
}

// ReadFile safely reads a relative file inside rootDir, rejecting path traversal attempts.
func (s *LocalScanner) ReadFile(rootDir, relPath string) ([]byte, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve root %q: %w", rootDir, err)
	}

	cleanRel := filepath.FromSlash(strings.TrimSpace(relPath))
	if cleanRel == "" || filepath.IsAbs(cleanRel) {
		return nil, fmt.Errorf("invalid relative path %q", relPath)
	}

	absTarget, err := filepath.Abs(filepath.Join(absRoot, cleanRel))
	if err != nil {
		return nil, fmt.Errorf("resolve target %q: %w", relPath, err)
	}

	relCheck, err := filepath.Rel(absRoot, absTarget)
	if err != nil || relCheck == "." || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("path traversal rejected for %q", relPath)
	}

	data, err := os.ReadFile(absTarget)
	if err != nil {
		return nil, fmt.Errorf("read file %q: %w", relPath, err)
	}
	return data, nil
}

func loadGitIgnore(rootDir string) []ignoreRule {
	raw, err := os.ReadFile(filepath.Join(rootDir, ".gitignore"))
	if err != nil {
		return nil
	}

	lines := strings.Split(string(raw), "\n")
	var rules []ignoreRule
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		rule := ignoreRule{}
		if strings.HasPrefix(line, "!") {
			rule.negated = true
			line = strings.TrimPrefix(line, "!")
		}
		if strings.HasSuffix(line, "/") {
			rule.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		if strings.HasPrefix(line, "**/") {
			rule.doubleStarPrefix = true
			line = strings.TrimPrefix(line, "**/")
		} else if strings.HasPrefix(line, "/") {
			rule.anchored = true
			line = strings.TrimPrefix(line, "/")
		} else if strings.Contains(line, "/") {
			rule.anchored = true
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		rule.pattern = line
		rules = append(rules, rule)
	}
	return rules
}

func isIgnored(rules []ignoreRule, relPath string, isDir bool) bool {
	if len(rules) == 0 {
		return false
	}
	ignored := false
	for _, rule := range rules {
		if matchRule(rule, relPath, isDir) {
			ignored = !rule.negated
		}
	}
	return ignored
}

func matchRule(rule ignoreRule, relPath string, isDir bool) bool {
	if rule.dirOnly && !isDir {
		// Also match files inside an ignored directory.
		parts := strings.Split(relPath, "/")
		for i := 0; i < len(parts)-1; i++ {
			prefix := strings.Join(parts[:i+1], "/")
			if matchPattern(rule, prefix, parts[i]) {
				return true
			}
		}
		return false
	}

	if matchPattern(rule, relPath, path.Base(relPath)) {
		return true
	}

	// If a parent directory matches an un-anchored or anchored rule, children are ignored too.
	parts := strings.Split(relPath, "/")
	for i := 0; i < len(parts)-1; i++ {
		prefix := strings.Join(parts[:i+1], "/")
		if matchPattern(rule, prefix, parts[i]) {
			return true
		}
	}
	return false
}

func matchPattern(rule ignoreRule, relPath, base string) bool {
	pat := rule.pattern
	if rule.doubleStarPrefix || strings.Contains(pat, "**/") {
		pat = strings.TrimPrefix(pat, "**/")
		if matched, _ := path.Match(pat, base); matched {
			return true
		}
		parts := strings.Split(relPath, "/")
		for i := 0; i < len(parts); i++ {
			suffix := strings.Join(parts[i:], "/")
			if matched, _ := path.Match(pat, suffix); matched {
				return true
			}
		}
		return false
	}

	if rule.anchored {
		matched, _ := path.Match(pat, relPath)
		return matched
	}

	if matched, _ := path.Match(pat, base); matched {
		return true
	}
	matched, _ := path.Match(pat, relPath)
	return matched
}
