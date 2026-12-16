package discovery

import (
	"fmt"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

const discoverySystemPrompt = `Você é o arquiteto do SophiaCode analisando um repositório para configurar o harness de agentes de IA.
Com base no mapa estrutural e nos hotspots abaixo, responda EXCLUSIVAMENTE com um JSON válido no formato:
{
  "detectedPurpose": "Resumo claro em 1 ou 2 frases do propósito do projeto",
  "questions": [
    {"id": "q1", "question": "Pergunta objetiva para fechar uma lacuna arquitetural ou de regra de negócio"},
    {"id": "q2", "question": "Pergunta objetiva sobre invariantes/integrações ou comportamento que a IA não pode quebrar"},
    {"id": "q3", "question": "Pergunta objetiva sobre limites de escopo, padrões ou fluxo crítico"}
  ]
}
Regras:
- Seja conciso e direto (em português).
- Não repita o que já está óbvio no mapa; foque nas lacunas de negócio e decisões implícitas.`

func buildDiscoveryUserPrompt(mapRes *domain.MapResult) string {
	var b strings.Builder
	b.WriteString(mapRes.MarkdownMap)

	if mapRes.Graph != nil && len(mapRes.Graph.Hotspots) > 0 {
		b.WriteString("\n\n=== HOTSPOTS DETECTADOS ===\n")
		limit := len(mapRes.Graph.Hotspots)
		if limit > 12 {
			limit = 12
		}
		for i := 0; i < limit; i++ {
			h := mapRes.Graph.Hotspots[i]
			loc := h.FilePath
			if h.Line > 0 {
				loc = fmt.Sprintf("%s:%d", h.FilePath, h.Line)
			}
			fmt.Fprintf(&b, "- [%s] %s (%s): %s\n", h.Severity, loc, h.Code, h.Reason)
		}
	}
	return b.String()
}

func stripJSONFences(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "```") {
		if idx := strings.Index(trimmed, "\n"); idx >= 0 {
			trimmed = trimmed[idx+1:]
		} else {
			trimmed = strings.TrimPrefix(trimmed, "```json")
			trimmed = strings.TrimPrefix(trimmed, "```")
		}
		if endIdx := strings.LastIndex(trimmed, "```"); endIdx >= 0 {
			trimmed = trimmed[:endIdx]
		}
	}
	return strings.TrimSpace(trimmed)
}

func buildHeuristicPlan(
	graph *domain.RepoGraph,
	prevConfig *domain.ProjectConfig,
	maxHotspots int,
) *domain.InterviewPlan {
	purpose := fmt.Sprintf("Projeto %s", graph.RootName)
	if len(graph.DetectedStack) > 0 {
		purpose = fmt.Sprintf("Projeto %s (%s)", graph.RootName, strings.Join(graph.DetectedStack, ", "))
	}
	if prevConfig != nil && strings.TrimSpace(prevConfig.Purpose) != "" {
		purpose = strings.TrimSpace(prevConfig.Purpose)
	}

	questions := []domain.GapQuestion{
		{
			ID:       "q1",
			Question: "Qual é o objetivo principal de negócio deste projeto e quem são os usuários?",
		},
		{
			ID:       "q2",
			Question: "Quais regras de negócio ou fluxos críticos um agente de IA JAMAIS pode alterar sem autorização?",
		},
		{
			ID:       "q3",
			Question: "Quais integrações externas, bancos ou restrições de arquitetura são obrigatórios?",
		},
	}

	var reviewList []domain.HotspotPrompt
	if maxHotspots > 0 {
		for idx, h := range graph.Hotspots {
			if h.Status != domain.HotspotPendingReview {
				continue
			}
			reviewList = append(reviewList, domain.HotspotPrompt{
				Index:   idx,
				Hotspot: h,
			})
			if len(reviewList) >= maxHotspots {
				break
			}
		}
	}

	return &domain.InterviewPlan{
		DetectedPurpose:  purpose,
		UsedAI:           false,
		GapQuestions:     questions,
		HotspotsToReview: reviewList,
	}
}
