package discovery

import (
	"fmt"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

// RenderBusinessRules generates .agents/rules/business-rules.md from confirmed discovery context.
func RenderBusinessRules(cfg *domain.ProjectConfig, graph *domain.RepoGraph) string {
	var b strings.Builder

	stack := "Não detectada"
	if graph != nil && len(graph.DetectedStack) > 0 {
		stack = strings.Join(graph.DetectedStack, ", ")
	}

	fmt.Fprintf(&b, "# Regras de Negócio & Alinhamento — %s\n\n", cfg.ProjectName)
	b.WriteString("> Gerado pelo `sophiacode init`. Leia antes de planejar ou editar funcionalidades.\n\n")
	fmt.Fprintf(&b, "- **Stack detectada:** %s\n", stack)
	fmt.Fprintf(&b, "- **Propósito confirmado:** %s\n", valueOrFallback(cfg.Purpose, "Não informado"))

	if strings.TrimSpace(cfg.OutOfScope) != "" {
		b.WriteString("\n## Fora de Escopo (NÃO implementar)\n\n")
		fmt.Fprintf(&b, "- %s\n", strings.TrimSpace(cfg.OutOfScope))
	}

	if len(cfg.AlignmentQA) > 0 {
		b.WriteString("\n## Decisões e Lacunas Fechadas\n\n")
		for _, qa := range cfg.AlignmentQA {
			fmt.Fprintf(&b, "- **%s**\n  - %s\n", qa.Question, valueOrFallback(qa.Answer, "Não informado"))
		}
	}

	return b.String()
}

// RenderProtectedLegacy generates .agents/rules/protected-legacy.md to shield legacy business rules.
func RenderProtectedLegacy(graph *domain.RepoGraph) string {
	var b strings.Builder

	b.WriteString("# Código Legado Protegido & Hotspots\n\n")
	b.WriteString("> **Diretriz Inegociável:** Itens marcados como **Regra de Negócio Protegida** NÃO devem ser refatorados, simplificados ou alterados sem autorização explícita do usuário na tarefa atual.\n\n")

	var protected []domain.Hotspot
	var techDebt []domain.Hotspot
	pendingCount := 0

	if graph != nil {
		for _, h := range graph.Hotspots {
			switch h.Status {
			case domain.HotspotProtectedBusinessRule:
				protected = append(protected, h)
			case domain.HotspotTechDebt:
				techDebt = append(techDebt, h)
			case domain.HotspotPendingReview:
				pendingCount++
			}
		}
	}

	b.WriteString("## Regras de Negócio Protegidas (NÃO ALTERAR)\n\n")
	if len(protected) == 0 {
		b.WriteString("_Nenhum trecho marcado como legado protegido até o momento._\n")
	} else {
		for _, h := range protected {
			loc := formatHotspotLocation(h)
			note := h.Reason
			if strings.TrimSpace(h.UserNote) != "" {
				note = strings.TrimSpace(h.UserNote) + " (" + h.Reason + ")"
			}
			fmt.Fprintf(&b, "- `%s` [%s] — %s\n", loc, h.Code, note)
		}
	}

	if len(techDebt) > 0 {
		b.WriteString("\n## Dívida Técnica Confirmada (Refatoração Permitida Quando Solicitada)\n\n")
		for _, h := range techDebt {
			loc := formatHotspotLocation(h)
			note := h.Reason
			if strings.TrimSpace(h.UserNote) != "" {
				note = strings.TrimSpace(h.UserNote) + " (" + h.Reason + ")"
			}
			fmt.Fprintf(&b, "- `%s` [%s] — %s\n", loc, h.Code, note)
		}
	}

	if pendingCount > 0 {
		fmt.Fprintf(&b, "\n> _Existem ainda %d hotspot(s) pendente(s) de revisão em `.sophiacode/graph.json`._\n", pendingCount)
	}

	return b.String()
}

func formatHotspotLocation(h domain.Hotspot) string {
	loc := h.FilePath
	if h.Symbol != "" && h.Line > 0 {
		return fmt.Sprintf("%s:%d (%s)", h.FilePath, h.Line, h.Symbol)
	}
	if h.Line > 0 {
		return fmt.Sprintf("%s:%d", h.FilePath, h.Line)
	}
	if h.Symbol != "" {
		return fmt.Sprintf("%s (%s)", h.FilePath, h.Symbol)
	}
	return loc
}

func valueOrFallback(val, fallback string) string {
	if strings.TrimSpace(val) == "" {
		return fallback
	}
	return strings.TrimSpace(val)
}
