package mapper

import (
	"encoding/json"
	"path"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

// ExtractGoModulePath parses the module path from a go.mod file.
func ExtractGoModulePath(goModBytes []byte) string {
	for _, rawLine := range strings.Split(string(goModBytes), "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "module ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				return strings.TrimSpace(fields[1])
			}
		}
	}
	return ""
}

// DetectStack identifies languages, frameworks, and tools present in the repository.
func DetectStack(files []string, readFile func(string) ([]byte, error)) []string {
	return DetectStackWithBlueprints(files, readFile, nil)
}

// DetectStackWithBlueprints extends DetectStack with matched declarative LanguageBlueprints.
func DetectStackWithBlueprints(files []string, readFile func(string) ([]byte, error), bps []domain.LanguageBlueprint) []string {
	fileSet := make(map[string]bool, len(files))
	hasGo := false
	hasTS := false
	hasJS := false
	hasPy := false
	hasKotlin := false
	hasGradle := false
	hasAndroid := false

	for _, f := range files {
		fileSet[f] = true
		lower := strings.ToLower(f)
		base := path.Base(lower)
		switch {
		case strings.HasSuffix(lower, ".go"):
			hasGo = true
		case strings.HasSuffix(lower, ".ts") || strings.HasSuffix(lower, ".tsx"):
			hasTS = true
		case strings.HasSuffix(lower, ".js") || strings.HasSuffix(lower, ".jsx") || strings.HasSuffix(lower, ".mjs"):
			hasJS = true
		case strings.HasSuffix(lower, ".py"):
			hasPy = true
		case strings.HasSuffix(lower, ".kt"):
			hasKotlin = true
		}
		if base == "build.gradle" || base == "build.gradle.kts" || base == "settings.gradle" || base == "settings.gradle.kts" {
			hasGradle = true
		}
		if base == "androidmanifest.xml" {
			hasAndroid = true
		}
	}

	seen := make(map[string]bool)
	var stack []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			stack = append(stack, s)
		}
	}

	if fileSet["go.mod"] || hasGo {
		add("Go")
	}
	if fileSet["tsconfig.json"] || hasTS {
		add("TypeScript")
	}
	if fileSet["package.json"] || hasJS {
		add("Node.js/JavaScript")
	}
	if fileSet["pyproject.toml"] || fileSet["requirements.txt"] || hasPy {
		add("Python")
	}
	if hasKotlin {
		add("Kotlin")
	}
	if hasGradle {
		add("Gradle")
	}
	if hasAndroid {
		add("Android")
	}
	if fileSet["Dockerfile"] {
		add("Docker")
	}
	for _, bp := range bps {
		add(bp.Name)
	}

	if fileSet["package.json"] && readFile != nil {
		if raw, err := readFile("package.json"); err == nil {
			var pkg struct {
				Dependencies    map[string]string `json:"dependencies"`
				DevDependencies map[string]string `json:"devDependencies"`
			}
			if json.Unmarshal(raw, &pkg) == nil {
				known := map[string]string{
					"react":                  "React",
					"next":                   "Next.js",
					"vite":                   "Vite",
					"svelte":                 "Svelte",
					"vue":                    "Vue",
					"tailwindcss":            "Tailwind CSS",
					"@tailwindcss/vite":      "Tailwind CSS",
					"@tanstack/react-router": "TanStack Router",
					"@tanstack/react-query":  "TanStack Query",
					"oxlint":                 "Oxlint",
					"express":                "Express",
					"fastify":                "Fastify",
					"commander":              "Commander",
					"@clack/prompts":         "Clack CLI",
					"vitest":                 "Vitest",
					"jest":                   "Jest",
					"@google/genai":          "Gemini SDK",
					"openai":                 "OpenAI SDK",
					"prisma":                 "Prisma",
					"drizzle-orm":            "Drizzle ORM",
				}
				checkDeps := func(deps map[string]string) {
					keys := make([]string, 0, len(deps))
					for k := range deps {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					for _, k := range keys {
						if label, ok := known[k]; ok {
							add(label)
						}
					}
				}
				checkDeps(pkg.Dependencies)
				checkDeps(pkg.DevDependencies)
			}
		}
	}

	return stack
}

// ClassifyNodeKind categorizes a file into code, test, config, or doc.
func ClassifyNodeKind(relPath string) domain.NodeKind {
	return ClassifyNodeKindWithBlueprints(relPath, nil)
}

// ClassifyNodeKindWithBlueprints extends file classification with blueprint testPatterns.
func ClassifyNodeKindWithBlueprints(relPath string, bps []domain.LanguageBlueprint) domain.NodeKind {
	lower := strings.ToLower(relPath)
	base := path.Base(lower)

	for _, bp := range bps {
		for _, pat := range bp.TestPatterns {
			lp := strings.ToLower(strings.TrimSpace(pat))
			if lp != "" && matchBlueprintGlob(lp, lower, base) {
				return domain.NodeKindTest
			}
		}
	}

	if strings.HasSuffix(lower, "_test.go") ||
		(strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py")) ||
		strings.HasSuffix(base, "_test.py") ||
		strings.Contains(lower, ".test.") ||
		strings.Contains(lower, ".spec.") ||
		strings.HasPrefix(lower, "tests/") ||
		strings.Contains(lower, "/tests/") ||
		strings.Contains(lower, "/__tests__/") {
		return domain.NodeKindTest
	}

	ext := path.Ext(lower)
	switch ext {
	case ".md", ".txt", ".rst":
		return domain.NodeKindDoc
	case ".json", ".yaml", ".yml", ".toml", ".mod", ".sum", ".lock", ".ini":
		return domain.NodeKindConfig
	}

	if strings.HasPrefix(base, ".env") || base == "dockerfile" || base == "makefile" || base == ".gitignore" || base == ".prettierrc" {
		return domain.NodeKindConfig
	}

	return domain.NodeKindCode
}

// ResolveInternalDeps resolves relative TS/JS imports and Go module imports into file-level edges.
func ResolveInternalDeps(nodes map[string]*domain.FileNode, goModulePath string) []domain.Edge {
	paths := make([]string, 0, len(nodes))
	for p := range nodes {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	// Index non-test Go files by package directory for fast Go internal import resolution.
	goPkgFiles := make(map[string][]string)
	for _, p := range paths {
		n := nodes[p]
		if n.Language == "Go" && n.Kind == domain.NodeKindCode {
			dir := path.Dir(p)
			goPkgFiles[dir] = append(goPkgFiles[dir], p)
		}
	}

	var edges []domain.Edge
	for _, fromPath := range paths {
		node := nodes[fromPath]
		depSet := make(map[string]bool)

		for _, imp := range node.Imports {
			switch node.Language {
			case "Go":
				if goModulePath != "" && (imp == goModulePath || strings.HasPrefix(imp, goModulePath+"/")) {
					pkgDir := strings.TrimPrefix(imp, goModulePath)
					pkgDir = strings.TrimPrefix(pkgDir, "/")
					if pkgDir == "" {
						pkgDir = "."
					}
					for _, target := range goPkgFiles[pkgDir] {
						if target != fromPath {
							depSet[target] = true
						}
					}
				}
			case "TypeScript", "JavaScript":
				if strings.HasPrefix(imp, "./") || strings.HasPrefix(imp, "../") {
					if target := resolveTSRelativeImport(fromPath, imp, nodes); target != "" && target != fromPath {
						depSet[target] = true
					}
				}
			case "Python":
				if target := resolvePythonImport(fromPath, imp, nodes); target != "" && target != fromPath {
					depSet[target] = true
				}
			}
		}

		if len(depSet) > 0 {
			deps := make([]string, 0, len(depSet))
			for dep := range depSet {
				deps = append(deps, dep)
				edges = append(edges, domain.Edge{
					From: fromPath,
					To:   dep,
					Kind: "import",
				})
			}
			sort.Strings(deps)
			node.InternalDeps = deps
		} else {
			node.InternalDeps = nil
		}
	}

	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})

	return edges
}

func resolveTSRelativeImport(fromPath, imp string, nodes map[string]*domain.FileNode) string {
	joined := path.Clean(path.Join(path.Dir(fromPath), imp))
	if joined == "." || strings.HasPrefix(joined, "../") {
		return ""
	}

	candidates := []string{joined}

	// TypeScript ESM imports often reference `.js` / `.jsx` / `.mjs` for `.ts` / `.tsx` files.
	ext := strings.ToLower(path.Ext(joined))
	if ext == ".js" || ext == ".jsx" || ext == ".mjs" || ext == ".cjs" {
		stem := strings.TrimSuffix(joined, path.Ext(joined))
		candidates = append(candidates,
			stem+".ts",
			stem+".tsx",
			stem+".mts",
			stem+".js",
			stem+".jsx",
			stem+".mjs",
			stem+".cjs",
		)
	}

	candidates = append(candidates,
		joined+".ts",
		joined+".tsx",
		joined+".mts",
		joined+".js",
		joined+".jsx",
		joined+".mjs",
		joined+".cjs",
		joined+"/index.ts",
		joined+"/index.tsx",
		joined+"/index.js",
		joined+"/index.jsx",
	)

	for _, c := range candidates {
		if _, ok := nodes[c]; ok {
			return c
		}
	}
	return ""
}

func resolvePythonImport(fromPath, imp string, nodes map[string]*domain.FileNode) string {
	imp = strings.TrimSpace(imp)
	if imp == "" {
		return ""
	}

	var candidates []string
	if strings.HasPrefix(imp, ".") {
		dots := 0
		for dots < len(imp) && imp[dots] == '.' {
			dots++
		}
		rest := strings.TrimPrefix(imp[dots:], ".")
		baseDir := path.Dir(fromPath)
		for i := 1; i < dots; i++ {
			baseDir = path.Dir(baseDir)
		}
		relMod := strings.ReplaceAll(rest, ".", "/")
		joined := baseDir
		if relMod != "" {
			joined = path.Clean(path.Join(baseDir, relMod))
		} else {
			joined = path.Clean(baseDir)
		}
		if joined != "" && joined != "." && !strings.HasPrefix(joined, "../") {
			candidates = append(candidates, joined+".py", joined+"/__init__.py")
		}
	} else {
		modPath := strings.ReplaceAll(imp, ".", "/")
		candidates = append(candidates,
			modPath+".py",
			modPath+"/__init__.py",
			"src/"+modPath+".py",
			"src/"+modPath+"/__init__.py",
		)
	}

	for _, c := range candidates {
		if _, ok := nodes[c]; ok {
			return c
		}
	}
	return ""
}

func matchBlueprintGlob(lowerPat, lowerPath, lowerBase string) bool {
	if strings.HasSuffix(lowerPat, "/*") {
		prefix := strings.TrimSuffix(lowerPat, "*")
		if strings.HasPrefix(lowerPath, prefix) || strings.Contains(lowerPath, "/"+prefix) {
			return true
		}
	}
	if ok, _ := path.Match(lowerPat, lowerPath); ok {
		return true
	}
	if ok, _ := path.Match(lowerPat, lowerBase); ok {
		return true
	}
	return false
}
