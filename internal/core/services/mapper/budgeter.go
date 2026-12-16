package mapper

import (
	"fmt"
	"sort"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

const defaultTokenBudget = 4000

// EstimateTokens provides a conservative character-based token estimate (~4 chars/token).
func EstimateTokens(text string) int {
	if len(text) == 0 {
		return 0
	}
	tokens := len(text) / 4
	if tokens < 1 {
		return 1
	}
	return tokens
}

// RenderMarkdownMap renders a token-budgeted .agents/MAP.md ranked by PageRank.
func RenderMarkdownMap(graph *domain.RepoGraph, budget int) (string, int, int, int) {
	if budget <= 0 {
		budget = defaultTokenBudget
	}

	var b strings.Builder
	stackStr := "Não detectada"
	if len(graph.DetectedStack) > 0 {
		stackStr = strings.Join(graph.DetectedStack, ", ")
	}

	fmt.Fprintf(&b, "# SophiaCode Macro Map — %s\n\n", graph.RootName)
	fmt.Fprintf(&b, "> **Diretriz para Agentes:** Leia este mapa antes de abrir arquivos. Use os caminhos, símbolos e dependências abaixo para atuar diretamente nos pontos relevantes sem varreduras cegas.\n\n")
	fmt.Fprintf(&b, "- **Stack:** %s\n", stackStr)
	fmt.Fprintf(&b, "- **Arquivos mapeados:** %d | **Arestas internas:** %d | **Hotspots:** %d\n", graph.TotalFiles, len(graph.Edges), len(graph.Hotspots))
	fmt.Fprintf(&b, "- **Orçamento alvo:** %d tokens\n\n", budget)

	// Always prioritize protected business rules before ranked files.
	var protected []domain.Hotspot
	var pending []domain.Hotspot
	for _, h := range graph.Hotspots {
		switch h.Status {
		case domain.HotspotProtectedBusinessRule:
			protected = append(protected, h)
		case domain.HotspotPendingReview:
			pending = append(pending, h)
		}
	}

	if len(protected) > 0 {
		b.WriteString("## Regras de Negócio Protegidas (NÃO ALTERAR SEM AUTORIZAÇÃO)\n\n")
		for _, h := range protected {
			lineInfo := ""
			if h.Line > 0 {
				lineInfo = fmt.Sprintf(":%d", h.Line)
			}
			note := h.Reason
			if h.UserNote != "" {
				note = h.UserNote
			}
			fmt.Fprintf(&b, "- `%s%s` — %s\n", h.FilePath, lineInfo, note)
		}
		b.WriteString("\n")
	}

	nodes := make([]*domain.FileNode, 0, len(graph.Nodes))
	for _, n := range graph.Nodes {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Rank != nodes[j].Rank {
			return nodes[i].Rank > nodes[j].Rank
		}
		return nodes[i].Path < nodes[j].Path
	})

	b.WriteString("## Mapa Ranqueado do Repositório (PageRank)\n\n")
	included := 0
	omitted := 0

	for _, node := range nodes {
		entry := formatFileEntry(node)
		if included > 0 && EstimateTokens(b.String()+entry) > budget {
			omitted++
			continue
		}
		b.WriteString(entry)
		included++
	}

	if omitted > 0 {
		fmt.Fprintf(&b, "\n> _%d arquivos de menor prioridade omitidos para respeitar o orçamento de %d tokens (consulte `.sophiacode/graph.json` para o grafo completo)._\n", omitted, budget)
	}

	if len(pending) > 0 {
		limit := len(pending)
		if limit > 10 {
			limit = 10
		}
		var hs strings.Builder
		hs.WriteString("\n## Hotspots Pendentes de Revisão\n\n")
		for i := 0; i < limit; i++ {
			h := pending[i]
			loc := h.FilePath
			if h.Line > 0 {
				loc = fmt.Sprintf("%s:%d", h.FilePath, h.Line)
			}
			fmt.Fprintf(&hs, "- [%s] `%s` (%s) — %s\n", strings.ToUpper(string(h.Severity)), loc, h.Code, h.Reason)
		}
		if EstimateTokens(b.String()+hs.String()) <= budget || included == 0 {
			b.WriteString(hs.String())
		}
	}

	out := b.String()
	return out, EstimateTokens(out), included, omitted
}

func formatFileEntry(node *domain.FileNode) string {
	var b strings.Builder
	tags := ""
	if len(node.Tags) > 0 {
		tags = " [" + strings.Join(node.Tags, ", ") + "]"
	}
	fmt.Fprintf(&b, "- `%s` (%s, %dL, rank %.4f)%s\n", node.Path, node.Language, node.Lines, node.Rank, tags)

	if len(node.Symbols) > 0 {
		var syms []string
		for _, s := range node.Symbols {
			if s.Exported {
				syms = append(syms, fmt.Sprintf("%s:%d", s.Name, s.Line))
			}
		}
		if len(syms) == 0 {
			for _, s := range node.Symbols {
				syms = append(syms, fmt.Sprintf("%s:%d", s.Name, s.Line))
			}
		}
		if len(syms) > 8 {
			syms = append(syms[:8], fmt.Sprintf("+%d", len(syms)-8))
		}
		fmt.Fprintf(&b, "  - Símbolos: %s\n", strings.Join(syms, ", "))
	}

	if len(node.InternalDeps) > 0 {
		deps := node.InternalDeps
		if len(deps) > 6 {
			deps = append(deps[:6], fmt.Sprintf("+%d", len(deps)-6))
		}
		fmt.Fprintf(&b, "  - Depende de: %s\n", strings.Join(deps, ", "))
	}

	return b.String()
}
