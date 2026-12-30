package mapper

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

// DetectHotspots scans parsed files and graph edges for legacy, complex, or high-coupling spots using English messages.
func DetectHotspots(
	nodes map[string]*domain.FileNode,
	edges []domain.Edge,
	parsed map[string]ports.ParsedFile,
) []domain.Hotspot {
	return DetectHotspotsWithLang(nodes, edges, parsed, domain.LangEN)
}

// DetectHotspotsWithLang scans parsed files and graph edges for legacy, complex, or high-coupling spots in the requested language.
func DetectHotspotsWithLang(
	nodes map[string]*domain.FileNode,
	edges []domain.Edge,
	parsed map[string]ports.ParsedFile,
	lang domain.Lang,
) []domain.Hotspot {
	return DetectHotspotsWithBlueprints(nodes, edges, parsed, lang, nil)
}

// DetectHotspotsWithBlueprints extends hotspot detection with matched community LanguageBlueprints.
func DetectHotspotsWithBlueprints(
	nodes map[string]*domain.FileNode,
	edges []domain.Edge,
	parsed map[string]ports.ParsedFile,
	lang domain.Lang,
	bps []domain.LanguageBlueprint,
) []domain.Hotspot {
	pt := lang.IsPT()
	fanIn := make(map[string]int, len(nodes))
	for _, e := range edges {
		fanIn[e.To]++
	}

	var hotspots []domain.Hotspot
	for filePath, node := range nodes {
		if isGeneratedFile(filePath) {
			continue
		}
		if node.Kind != domain.NodeKindTest {
			if reason, ok := isContractSurfaceWithBlueprints(filePath, lang, bps); ok {
				if !slices.Contains(node.Tags, "tier2-contract") {
					node.Tags = append(node.Tags, "tier2-contract")
				}
				hotspots = append(hotspots, domain.Hotspot{
					FilePath: filePath,
					Reason:   reason,
					Code:     "CONTRACT_SURFACE",
					Severity: domain.SeverityMedium,
					Status:   domain.HotspotPendingReview,
				})
			}
		}
		if node.Kind == domain.NodeKindCode {
			if !isStylesheetFile(filePath) {
				if node.Lines > 800 {
					reason := fmt.Sprintf("Very large file (%d lines)", node.Lines)
					if pt {
						reason = fmt.Sprintf("Arquivo muito grande (%d linhas)", node.Lines)
					}
					hotspots = append(hotspots, domain.Hotspot{
						FilePath: filePath,
						Reason:   reason,
						Code:     "LARGE_FILE",
						Severity: domain.SeverityHigh,
						Status:   domain.HotspotPendingReview,
					})
				} else if node.Lines > 400 {
					reason := fmt.Sprintf("Large file (%d lines)", node.Lines)
					if pt {
						reason = fmt.Sprintf("Arquivo grande (%d linhas)", node.Lines)
					}
					hotspots = append(hotspots, domain.Hotspot{
						FilePath: filePath,
						Reason:   reason,
						Code:     "LARGE_FILE",
						Severity: domain.SeverityMedium,
						Status:   domain.HotspotPendingReview,
					})
				}
			}

			fanOut := len(node.InternalDeps)
			inDeg := fanIn[filePath]
			if !isLeafUtility(filePath, fanOut) {
				if fanOut >= 15 || inDeg >= 15 {
					reason := fmt.Sprintf("Very high coupling (fan-in=%d, fan-out=%d)", inDeg, fanOut)
					if pt {
						reason = fmt.Sprintf("Acoplamento muito alto (fan-in=%d, fan-out=%d)", inDeg, fanOut)
					}
					hotspots = append(hotspots, domain.Hotspot{
						FilePath: filePath,
						Reason:   reason,
						Code:     "HIGH_COUPLING",
						Severity: domain.SeverityHigh,
						Status:   domain.HotspotPendingReview,
					})
				} else if fanOut >= 10 || inDeg >= 8 {
					reason := fmt.Sprintf("High coupling (fan-in=%d, fan-out=%d)", inDeg, fanOut)
					if pt {
						reason = fmt.Sprintf("Acoplamento elevado (fan-in=%d, fan-out=%d)", inDeg, fanOut)
					}
					hotspots = append(hotspots, domain.Hotspot{
						FilePath: filePath,
						Reason:   reason,
						Code:     "HIGH_COUPLING",
						Severity: domain.SeverityMedium,
						Status:   domain.HotspotPendingReview,
					})
				}
			}
		}

		longMed, longHigh := longFunctionThresholds(filePath)
		for _, sym := range node.Symbols {
			if sym.EndLine > sym.Line {
				span := sym.EndLine - sym.Line
				if span > longHigh {
					reason := fmt.Sprintf("Very long function/block (%d lines)", span)
					if pt {
						reason = fmt.Sprintf("Função/bloco muito longo (%d linhas)", span)
					}
					hotspots = append(hotspots, domain.Hotspot{
						FilePath: filePath,
						Symbol:   sym.Name,
						Line:     sym.Line,
						Reason:   reason,
						Code:     "LONG_FUNCTION",
						Severity: domain.SeverityHigh,
						Status:   domain.HotspotPendingReview,
					})
				} else if span > longMed {
					reason := fmt.Sprintf("Long function/block (%d lines)", span)
					if pt {
						reason = fmt.Sprintf("Função/bloco longo (%d linhas)", span)
					}
					hotspots = append(hotspots, domain.Hotspot{
						FilePath: filePath,
						Symbol:   sym.Name,
						Line:     sym.Line,
						Reason:   reason,
						Code:     "LONG_FUNCTION",
						Severity: domain.SeverityMedium,
						Status:   domain.HotspotPendingReview,
					})
				}
			}
		}

		pf, ok := parsed[filePath]
		if !ok {
			continue
		}

		// Blueprint danger markers may also fire on non-test config/yaml files (e.g., Spring ddl-auto=create-drop).
		for _, marker := range pf.Markers {
			if marker.Message == "" {
				continue
			}
			if marker.IgnoreInTests && node.Kind == domain.NodeKindTest {
				continue
			}
			sev := marker.Severity
			if sev == "" {
				sev = domain.SeverityMedium
			}
			msg := marker.Message
			if pt && marker.MessagePT != "" {
				msg = marker.MessagePT
			}
			hotspots = append(hotspots, domain.Hotspot{
				FilePath: filePath,
				Line:     marker.Line,
				Reason:   msg,
				Code:     marker.Kind,
				Severity: sev,
				Status:   domain.HotspotPendingReview,
			})
		}

		if node.Kind != domain.NodeKindCode {
			continue
		}

		if pf.MaxNesting >= 7 {
			reason := fmt.Sprintf("Very deep nesting (%d levels)", pf.MaxNesting)
			if pt {
				reason = fmt.Sprintf("Aninhamento muito profundo (%d níveis)", pf.MaxNesting)
			}
			hotspots = append(hotspots, domain.Hotspot{
				FilePath: filePath,
				Reason:   reason,
				Code:     "DEEP_NESTING",
				Severity: domain.SeverityHigh,
				Status:   domain.HotspotPendingReview,
			})
		} else if pf.MaxNesting >= 5 {
			reason := fmt.Sprintf("Deep nesting (%d levels)", pf.MaxNesting)
			if pt {
				reason = fmt.Sprintf("Aninhamento profundo (%d níveis)", pf.MaxNesting)
			}
			hotspots = append(hotspots, domain.Hotspot{
				FilePath: filePath,
				Reason:   reason,
				Code:     "DEEP_NESTING",
				Severity: domain.SeverityMedium,
				Status:   domain.HotspotPendingReview,
			})
		}

		for _, marker := range pf.Markers {
			if marker.Message != "" {
				continue
			}
			if marker.Kind == "DESTRUCTIVE_MIGRATION" {
				reason := fmt.Sprintf("Destructive database/schema pattern (Tier 2): %s", marker.Text)
				if pt {
					reason = fmt.Sprintf("Padrão destrutivo de banco/schema (Tier 2): %s", marker.Text)
				}
				hotspots = append(hotspots, domain.Hotspot{
					FilePath: filePath,
					Line:     marker.Line,
					Reason:   reason,
					Code:     "DESTRUCTIVE_MIGRATION",
					Severity: domain.SeverityHigh,
					Status:   domain.HotspotPendingReview,
				})
				continue
			}
			sev := domain.SeverityMedium
			switch marker.Kind {
			case "HACK", "LEGACY", "DO NOT TOUCH", "WORKAROUND", "NÃO MEXER", "NAO MEXER":
				sev = domain.SeverityHigh
			}
			reason := fmt.Sprintf("Marker %s: %s", marker.Kind, marker.Text)
			if pt {
				reason = fmt.Sprintf("Marcador %s: %s", marker.Kind, marker.Text)
			}
			hotspots = append(hotspots, domain.Hotspot{
				FilePath: filePath,
				Line:     marker.Line,
				Reason:   reason,
				Code:     "LEGACY_MARKER",
				Severity: sev,
				Status:   domain.HotspotPendingReview,
			})
		}
	}

	sort.Slice(hotspots, func(i, j int) bool {
		si, sj := severityWeight(hotspots[i].Severity), severityWeight(hotspots[j].Severity)
		if si != sj {
			return si > sj
		}
		if hotspots[i].FilePath != hotspots[j].FilePath {
			return hotspots[i].FilePath < hotspots[j].FilePath
		}
		if hotspots[i].Line != hotspots[j].Line {
			return hotspots[i].Line < hotspots[j].Line
		}
		return hotspots[i].Code < hotspots[j].Code
	})

	return hotspots
}

func isContractSurfaceWithBlueprints(relPath string, lang domain.Lang, bps []domain.LanguageBlueprint) (string, bool) {
	if reason, ok := isContractSurface(relPath, lang); ok {
		return reason, true
	}
	pt := lang.IsPT()
	lower := strings.ToLower(relPath)
	base := path.Base(lower)
	for _, bp := range bps {
		for _, pat := range bp.ContractSurfaces {
			lp := strings.ToLower(strings.TrimSpace(pat))
			if lp == "" {
				continue
			}
			if matchBlueprintGlob(lp, lower, base) {
				if pt {
					return fmt.Sprintf("Superfície de contrato Tier 2 (%s: %s) — preservar compatibilidade", bp.Name, pat), true
				}
				return fmt.Sprintf("Tier 2 contract surface (%s: %s) — preserve compatibility", bp.Name, pat), true
			}
		}
	}
	return "", false
}

func isContractSurface(relPath string, lang domain.Lang) (string, bool) {
	pt := lang.IsPT()
	lower := strings.ToLower(relPath)
	base := path.Base(lower)
	ext := path.Ext(lower)

	if (strings.HasPrefix(lower, "ports/") || strings.Contains(lower, "/ports/")) &&
		(ext == ".go" || ext == ".ts" || ext == ".tsx" || ext == ".py") {
		if pt {
			return "Superfície de contrato Tier 2 (ports/) — alterações exigem preservação de compatibilidade", true
		}
		return "Tier 2 contract surface (ports/) — changes require backward compatibility", true
	}
	if (strings.HasPrefix(lower, "migrations/") || strings.Contains(lower, "/migrations/")) &&
		ext == ".sql" {
		if pt {
			return "Migration SQL Tier 2 (append-only) — nunca alterar histórico aplicado", true
		}
		return "Tier 2 SQL migration (append-only) — never modify applied history", true
	}
	switch base {
	case "openapi.yaml", "openapi.yml", "openapi.json", "swagger.yaml", "swagger.json":
		if pt {
			return "Contrato público de API Tier 2 (OpenAPI/Swagger) — preservar compatibilidade", true
		}
		return "Tier 2 public API contract (OpenAPI/Swagger) — preserve compatibility", true
	}
	return "", false
}

func isStylesheetFile(relPath string) bool {
	switch strings.ToLower(path.Ext(relPath)) {
	case ".css", ".scss", ".sass", ".less":
		return true
	default:
		return false
	}
}

func longFunctionThresholds(relPath string) (medium, high int) {
	switch strings.ToLower(path.Ext(relPath)) {
	case ".tsx", ".jsx":
		return 200, 350
	default:
		return 80, 150
	}
}

func isLeafUtility(relPath string, fanOut int) bool {
	if fanOut != 0 {
		return false
	}
	lower := strings.ToLower(relPath)
	base := path.Base(lower)
	if strings.HasPrefix(base, "icons.") {
		return true
	}
	for _, seg := range []string{"utils/", "helpers/", "lib/"} {
		if strings.HasPrefix(lower, seg) || strings.Contains(lower, "/"+seg) {
			return true
		}
	}
	return false
}

func severityWeight(sev domain.HotspotSeverity) int {
	switch sev {
	case domain.SeverityHigh:
		return 3
	case domain.SeverityMedium:
		return 2
	case domain.SeverityLow:
		return 1
	default:
		return 0
	}
}

// MergePreviousAnnotations preserves user-defined file tags and hotspot classifications across re-maps.
func MergePreviousAnnotations(current, previous *domain.RepoGraph) {
	if current == nil || previous == nil {
		return
	}

	for pathKey, prevNode := range previous.Nodes {
		currNode, ok := current.Nodes[pathKey]
		if !ok || prevNode == nil {
			continue
		}
		for _, tag := range prevNode.Tags {
			if !slices.Contains(currNode.Tags, tag) {
				currNode.Tags = append(currNode.Tags, tag)
			}
		}
	}

	type hotspotKey struct {
		filePath string
		code     string
		symbol   string
		line     int
	}
	prevMap := make(map[hotspotKey]domain.Hotspot, len(previous.Hotspots))
	for _, h := range previous.Hotspots {
		prevMap[hotspotKey{
			filePath: h.FilePath,
			code:     h.Code,
			symbol:   h.Symbol,
			line:     h.Line,
		}] = h
	}

	for i := range current.Hotspots {
		h := &current.Hotspots[i]
		key := hotspotKey{
			filePath: h.FilePath,
			code:     h.Code,
			symbol:   h.Symbol,
			line:     h.Line,
		}
		if prev, ok := prevMap[key]; ok {
			if prev.Status != "" {
				h.Status = prev.Status
			}
			if prev.UserNote != "" {
				h.UserNote = prev.UserNote
			}
		}
	}
}
