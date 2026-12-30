package mapper

import (
	"math"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

const (
	pageRankDamping    = 0.85
	pageRankIterations = 20
)

// ComputePageRank computes file importance scores using PageRank plus contextual boosts and penalties.
func ComputePageRank(nodes map[string]*domain.FileNode, edges []domain.Edge, opts domain.MapOptions) {
	ComputePageRankWithBlueprints(nodes, edges, opts, nil)
}

// ComputePageRankWithBlueprints extends PageRank entrypoint boosting with matched LanguageBlueprints.
func ComputePageRankWithBlueprints(nodes map[string]*domain.FileNode, edges []domain.Edge, opts domain.MapOptions, bps []domain.LanguageBlueprint) {
	n := len(nodes)
	if n == 0 {
		return
	}

	keys := make([]string, 0, n)
	for k := range nodes {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	outbound := make(map[string][]string, n)
	inbound := make(map[string][]string, n)
	for _, e := range edges {
		if nodes[e.From] != nil && nodes[e.To] != nil {
			outbound[e.From] = append(outbound[e.From], e.To)
			inbound[e.To] = append(inbound[e.To], e.From)
		}
	}

	ranks := make(map[string]float64, n)
	initial := 1.0 / float64(n)
	for _, k := range keys {
		ranks[k] = initial
	}

	for iter := 0; iter < pageRankIterations; iter++ {
		danglingSum := 0.0
		for _, k := range keys {
			if len(outbound[k]) == 0 {
				danglingSum += ranks[k]
			}
		}

		next := make(map[string]float64, n)
		base := (1.0 - pageRankDamping) / float64(n)
		danglingShare := pageRankDamping * danglingSum / float64(n)

		for _, k := range keys {
			inSum := 0.0
			for _, src := range inbound[k] {
				outDeg := len(outbound[src])
				if outDeg > 0 {
					inSum += ranks[src] / float64(outDeg)
				}
			}
			next[k] = base + danglingShare + pageRankDamping*inSum
		}
		ranks = next
	}

	focusLower := make([]string, 0, len(opts.FocusTerms))
	for _, term := range opts.FocusTerms {
		t := strings.ToLower(strings.TrimSpace(term))
		if t != "" {
			focusLower = append(focusLower, t)
		}
	}

	totalWeighted := 0.0
	for _, k := range keys {
		node := nodes[k]
		score := ranks[k]

		if isEntrypointWithBlueprints(k, bps) {
			if !slices.Contains(node.Tags, "entrypoint") {
				node.Tags = append(node.Tags, "entrypoint")
			}
			score *= 1.5
		}

		if isGeneratedFile(k) {
			if !slices.Contains(node.Tags, "generated") {
				node.Tags = append(node.Tags, "generated")
			}
			score *= 0.1
		}

		if isLeafUtility(k, len(outbound[k])) {
			score *= 0.5
		}

		if matchesFocus(node, focusLower) {
			score *= 10.0
		}

		if isPenalized(node, opts.IncludeTests) {
			score *= 0.1
		}

		ranks[k] = score
		totalWeighted += score
	}

	if totalWeighted <= 0 {
		return
	}

	for _, k := range keys {
		normalized := ranks[k] / totalWeighted
		nodes[k].Rank = math.Round(normalized*10000) / 10000
	}
}

func isEntrypointWithBlueprints(relPath string, bps []domain.LanguageBlueprint) bool {
	if isEntrypoint(relPath) {
		return true
	}
	lower := strings.ToLower(relPath)
	base := path.Base(lower)
	for _, bp := range bps {
		for _, pat := range bp.Entrypoints {
			lp := strings.ToLower(strings.TrimSpace(pat))
			if lp != "" && matchBlueprintGlob(lp, lower, base) {
				return true
			}
		}
	}
	return false
}

func isEntrypoint(relPath string) bool {
	lower := strings.ToLower(relPath)
	switch lower {
	case "main.go",
		"main.py", "app.py", "manage.py", "wsgi.py", "asgi.py",
		"src/main.py", "src/app.py",
		"index.ts", "index.tsx", "index.js", "index.jsx",
		"src/index.ts", "src/index.tsx", "src/index.js", "src/index.jsx",
		"src/main.ts", "src/main.tsx", "src/main.js", "src/main.jsx":
		return true
	}
	return strings.HasPrefix(lower, "cmd/") && strings.HasSuffix(lower, "/main.go")
}

func isGeneratedFile(relPath string) bool {
	lower := strings.ToLower(relPath)
	return strings.HasSuffix(lower, ".gen.ts") ||
		strings.HasSuffix(lower, ".gen.tsx") ||
		strings.HasSuffix(lower, ".generated.ts") ||
		strings.HasSuffix(lower, ".generated.tsx") ||
		strings.HasSuffix(lower, ".generated.go") ||
		strings.HasSuffix(lower, ".pb.go")
}

func matchesFocus(node *domain.FileNode, focusTerms []string) bool {
	if len(focusTerms) == 0 {
		return false
	}
	lowerPath := strings.ToLower(node.Path)
	for _, term := range focusTerms {
		if strings.Contains(lowerPath, term) {
			return true
		}
		for _, sym := range node.Symbols {
			if strings.Contains(strings.ToLower(sym.Name), term) {
				return true
			}
		}
	}
	return false
}

func isPenalized(node *domain.FileNode, includeTests bool) bool {
	if node.Kind == domain.NodeKindTest && !includeTests {
		return true
	}
	base := path.Base(node.Path)
	// Preserve framework convention dunder files (__root.tsx, __layout.tsx, __init__.py).
	if strings.HasPrefix(base, "_") && !strings.HasPrefix(base, "__") {
		return true
	}
	lower := strings.ToLower(node.Path)
	return strings.Contains(lower, "/mocks/") ||
		strings.HasPrefix(lower, "mocks/") ||
		strings.Contains(lower, "/testdata/") ||
		strings.HasPrefix(lower, "testdata/")
}
