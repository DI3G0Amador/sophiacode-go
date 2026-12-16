package mapper

import (
	"fmt"
	"slices"
	"sort"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
	"github.com/DI3G0Amador/sophiacode-go/internal/core/ports"
)

// DetectHotspots scans parsed files and graph edges for legacy, complex, or high-coupling spots.
func DetectHotspots(
	nodes map[string]*domain.FileNode,
	edges []domain.Edge,
	parsed map[string]ports.ParsedFile,
) []domain.Hotspot {
	fanIn := make(map[string]int, len(nodes))
	for _, e := range edges {
		fanIn[e.To]++
	}

	var hotspots []domain.Hotspot
	for filePath, node := range nodes {
		if isGeneratedFile(filePath) {
			continue
		}
		if node.Kind == domain.NodeKindCode {
			if node.Lines > 800 {
				hotspots = append(hotspots, domain.Hotspot{
					FilePath: filePath,
					Reason:   fmt.Sprintf("Arquivo muito grande (%d linhas)", node.Lines),
					Code:     "LARGE_FILE",
					Severity: domain.SeverityHigh,
					Status:   domain.HotspotPendingReview,
				})
			} else if node.Lines > 400 {
				hotspots = append(hotspots, domain.Hotspot{
					FilePath: filePath,
					Reason:   fmt.Sprintf("Arquivo grande (%d linhas)", node.Lines),
					Code:     "LARGE_FILE",
					Severity: domain.SeverityMedium,
					Status:   domain.HotspotPendingReview,
				})
			}

			fanOut := len(node.InternalDeps)
			inDeg := fanIn[filePath]
			if fanOut >= 15 || inDeg >= 15 {
				hotspots = append(hotspots, domain.Hotspot{
					FilePath: filePath,
					Reason:   fmt.Sprintf("Acoplamento muito alto (fan-in=%d, fan-out=%d)", inDeg, fanOut),
					Code:     "HIGH_COUPLING",
					Severity: domain.SeverityHigh,
					Status:   domain.HotspotPendingReview,
				})
			} else if fanOut >= 10 || inDeg >= 8 {
				hotspots = append(hotspots, domain.Hotspot{
					FilePath: filePath,
					Reason:   fmt.Sprintf("Acoplamento elevado (fan-in=%d, fan-out=%d)", inDeg, fanOut),
					Code:     "HIGH_COUPLING",
					Severity: domain.SeverityMedium,
					Status:   domain.HotspotPendingReview,
				})
			}
		}

		for _, sym := range node.Symbols {
			if sym.EndLine > sym.Line {
				span := sym.EndLine - sym.Line
				if span > 150 {
					hotspots = append(hotspots, domain.Hotspot{
						FilePath: filePath,
						Symbol:   sym.Name,
						Line:     sym.Line,
						Reason:   fmt.Sprintf("Função/bloco muito longo (%d linhas)", span),
						Code:     "LONG_FUNCTION",
						Severity: domain.SeverityHigh,
						Status:   domain.HotspotPendingReview,
					})
				} else if span > 80 {
					hotspots = append(hotspots, domain.Hotspot{
						FilePath: filePath,
						Symbol:   sym.Name,
						Line:     sym.Line,
						Reason:   fmt.Sprintf("Função/bloco longo (%d linhas)", span),
						Code:     "LONG_FUNCTION",
						Severity: domain.SeverityMedium,
						Status:   domain.HotspotPendingReview,
					})
				}
			}
		}

		pf, ok := parsed[filePath]
		if !ok || node.Kind != domain.NodeKindCode {
			continue
		}

		if pf.MaxNesting >= 7 {
			hotspots = append(hotspots, domain.Hotspot{
				FilePath: filePath,
				Reason:   fmt.Sprintf("Aninhamento muito profundo (%d níveis)", pf.MaxNesting),
				Code:     "DEEP_NESTING",
				Severity: domain.SeverityHigh,
				Status:   domain.HotspotPendingReview,
			})
		} else if pf.MaxNesting >= 5 {
			hotspots = append(hotspots, domain.Hotspot{
				FilePath: filePath,
				Reason:   fmt.Sprintf("Aninhamento profundo (%d níveis)", pf.MaxNesting),
				Code:     "DEEP_NESTING",
				Severity: domain.SeverityMedium,
				Status:   domain.HotspotPendingReview,
			})
		}

		for _, marker := range pf.Markers {
			sev := domain.SeverityMedium
			switch marker.Kind {
			case "HACK", "LEGACY", "DO NOT TOUCH", "WORKAROUND", "NÃO MEXER", "NAO MEXER":
				sev = domain.SeverityHigh
			}
			hotspots = append(hotspots, domain.Hotspot{
				FilePath: filePath,
				Line:     marker.Line,
				Reason:   fmt.Sprintf("Marcador %s: %s", marker.Kind, marker.Text),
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
