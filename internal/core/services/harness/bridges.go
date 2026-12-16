package harness

import (
	"fmt"
	"strings"

	"github.com/DI3G0Amador/sophiacode-go/internal/core/domain"
)

const (
	ManagedStartMarker = "<!-- sophiacode:start -->"
	ManagedEndMarker   = "<!-- sophiacode:end -->"
)

// HasManagedBlock reports whether content already contains an ordered SophiaCode managed block.
func HasManagedBlock(content string) bool {
	start := strings.Index(content, ManagedStartMarker)
	end := strings.Index(content, ManagedEndMarker)
	return start >= 0 && end > start
}

// UpsertManagedBlock inserts or replaces the SophiaCode managed block idempotently while preserving user text.
func UpsertManagedBlock(existing, managedBlock string) string {
	wrapped := ManagedStartMarker + "\n" + strings.TrimSpace(managedBlock) + "\n" + ManagedEndMarker

	start := strings.Index(existing, ManagedStartMarker)
	end := strings.Index(existing, ManagedEndMarker)
	if start >= 0 && end > start {
		before := existing[:start]
		after := existing[end+len(ManagedEndMarker):]
		return before + wrapped + after
	}

	if strings.TrimSpace(existing) == "" {
		return wrapped + "\n"
	}

	return wrapped + "\n\n---\n\n" + existing
}

// RenderBridgeBlock generates the concise onboarding instructions placed inside root bridge files.
func RenderBridgeBlock(target domain.HarnessTarget, cfg *domain.ProjectConfig, ruleFiles []string) string {
	var b strings.Builder

	projectName := "Projeto"
	purpose := ""
	if cfg != nil {
		if strings.TrimSpace(cfg.ProjectName) != "" {
			projectName = strings.TrimSpace(cfg.ProjectName)
		}
		purpose = strings.TrimSpace(cfg.Purpose)
	}

	fmt.Fprintf(&b, "# SophiaCode Harness — %s\n\n", projectName)
	if purpose != "" {
		fmt.Fprintf(&b, "> **Contexto:** %s\n\n", purpose)
	}
	fmt.Fprintf(&b, "Este projeto usa **SophiaCode** (%s bridge) para economia de tokens, memória contínua e blindagem de regras.\n\n", target)
	b.WriteString("## Ordem Obrigatória de Leitura\n")
	b.WriteString("1. `.agents/MAP.md` — visão macro ranqueada do repositório (leia antes de abrir arquivos para evitar varreduras cegas).\n")

	if len(ruleFiles) > 0 {
		b.WriteString("2. Regras ativas em `.agents/rules/`:\n")
		for _, rf := range ruleFiles {
			note := ""
			switch rf {
			case "protected-legacy.md":
				note = " *(legado e regras de negócio protegidas — NÃO alterar sem autorização)*"
			case "business-rules.md":
				note = " *(propósito, fora de escopo e decisões)*"
			case "workflow.md":
				note = " *(fluxo vertical e gates)*"
			}
			fmt.Fprintf(&b, "   - `.agents/rules/%s`%s\n", rf, note)
		}
	} else {
		b.WriteString("2. `.agents/rules/` — regras de negócio, legado protegido e fluxo de trabalho.\n")
	}

	b.WriteString("3. `.agents/lessons.md` — lições aprendidas (`[TAG] Causa -> Ação Mecânica`) para não repetir erros.\n")
	b.WriteString("4. `.agents/skills/` — habilidades sob demanda (carregue apenas quando a tarefa exigir).\n")

	return b.String()
}

// DefaultLessonsTemplate creates the initial .agents/lessons.md file.
func DefaultLessonsTemplate(projectName string) string {
	return fmt.Sprintf(`# Lições Aprendidas — %s

> **Protocolo Enxuto (< 18 KB):** Consulte antes de planejar. Registre no formato `+"`- **[TAG]** Causa -> Ação Mecânica`"+`.

`, projectName)
}

// DefaultWorkflowRuleTemplate creates .agents/rules/workflow.md when missing.
func DefaultWorkflowRuleTemplate(projectName string) string {
	return fmt.Sprintf(`# Fluxo Operacional — %s

1. **Mapa Macro Primeiro:** Consulte `+"`.agents/MAP.md`"+` antes de buscar ou abrir arquivos no repositório.
2. **Respeite o Legado Protegido:** Nunca altere ou refatore trechos listados em `+"`.agents/rules/protected-legacy.md`"+` sem autorização explícita.
3. **Fatiamento Vertical:** Entregue mudanças pequenas e testáveis atravessando domínio, porta, serviço, adaptador e teste.
4. **Memória Contínua:** Após corrigir um bug sutil ou armadilha do ambiente, registre uma linha em `+"`.agents/lessons.md`"+` com `+"`sophiacode harness lesson`"+`.
`, projectName)
}
