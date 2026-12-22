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

	lang := domain.LangEN
	projectName := "Project"
	purpose := ""
	if cfg != nil {
		if strings.TrimSpace(cfg.Lang) != "" {
			lang = domain.NormalizeLang(cfg.Lang)
		}
		if lang.IsPT() {
			projectName = "Projeto"
		}
		if strings.TrimSpace(cfg.ProjectName) != "" {
			projectName = strings.TrimSpace(cfg.ProjectName)
		}
		purpose = strings.TrimSpace(cfg.Purpose)
	}

	if lang.IsPT() {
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

	fmt.Fprintf(&b, "# SophiaCode Harness — %s\n\n", projectName)
	if purpose != "" {
		fmt.Fprintf(&b, "> **Context:** %s\n\n", purpose)
	}
	fmt.Fprintf(&b, "This project uses **SophiaCode** (%s bridge) for token efficiency, persistent memory, and business-rule shielding.\n\n", target)
	b.WriteString("## Mandatory Reading Order\n")
	b.WriteString("1. `.agents/MAP.md` — ranked macro map of the repository (read before opening files to avoid blind scanning).\n")

	if len(ruleFiles) > 0 {
		b.WriteString("2. Active rules in `.agents/rules/`:\n")
		for _, rf := range ruleFiles {
			note := ""
			switch rf {
			case "protected-legacy.md":
				note = " *(protected legacy & business rules — DO NOT modify without authorization)*"
			case "business-rules.md":
				note = " *(purpose, out-of-scope, and decisions)*"
			case "workflow.md":
				note = " *(vertical slicing and gates)*"
			}
			fmt.Fprintf(&b, "   - `.agents/rules/%s`%s\n", rf, note)
		}
	} else {
		b.WriteString("2. `.agents/rules/` — business rules, protected legacy, and workflow.\n")
	}

	b.WriteString("3. `.agents/lessons.md` — lessons learned (`[TAG] Cause -> Mechanical Action`) to avoid repeating mistakes.\n")
	b.WriteString("4. `.agents/skills/` — on-demand skills (load only when the task requires them).\n")

	return b.String()
}

// DefaultLessonsTemplate creates the initial .agents/lessons.md file in English.
func DefaultLessonsTemplate(projectName string) string {
	return DefaultLessonsTemplateWithLang(projectName, domain.LangEN)
}

// DefaultLessonsTemplateWithLang creates the initial .agents/lessons.md file in the requested language.
func DefaultLessonsTemplateWithLang(projectName string, lang domain.Lang) string {
	if lang.IsPT() {
		return fmt.Sprintf(`# Lições Aprendidas — %s

> **Protocolo Enxuto (< 18 KB):** Consulte antes de planejar. Registre no formato `+"`- **[TAG]** Causa -> Ação Mecânica`"+`.

`, projectName)
	}
	return fmt.Sprintf(`# Lessons Learned — %s

> **Lean Protocol (< 18 KB):** Check before planning. Record entries as `+"`- **[TAG]** Cause -> Mechanical Action`"+`.

`, projectName)
}

// DefaultWorkflowRuleTemplate creates .agents/rules/workflow.md in English when missing.
func DefaultWorkflowRuleTemplate(projectName string) string {
	return DefaultWorkflowRuleTemplateWithLang(projectName, domain.LangEN)
}

// DefaultWorkflowRuleTemplateWithLang creates .agents/rules/workflow.md in the requested language.
func DefaultWorkflowRuleTemplateWithLang(projectName string, lang domain.Lang) string {
	if lang.IsPT() {
		return fmt.Sprintf(`# Fluxo Operacional — %s

1. **Mapa Macro Primeiro:** Consulte `+"`.agents/MAP.md`"+` antes de buscar ou abrir arquivos no repositório.
2. **Respeite o Legado Protegido:** Nunca altere ou refatore trechos listados em `+"`.agents/rules/protected-legacy.md`"+` sem autorização explícita.
3. **Fatiamento Vertical:** Entregue mudanças pequenas e testáveis atravessando domínio, porta, serviço, adaptador e teste.
4. **Review Tiering (Tier 0 / 1 / 2):** Classifique cada entrega pelo risco (Tier 0: docs/copy/CSS; Tier 1: features/UI/CRUD; Tier 2: auth/billing/migrations/contratos em `+"`ports/`"+`). Antes de fechar entregas Tier 1 ou Tier 2, carregue a skill sob demanda `+"`.agents/skills/delivery-validation/SKILL.md`"+`.
5. **Memória Contínua:** Após corrigir um bug sutil ou armadilha do ambiente, registre uma linha em `+"`.agents/lessons.md`"+` com `+"`sophiacode harness lesson`"+`.
`, projectName)
	}
	return fmt.Sprintf(`# Operational Workflow — %s

1. **Macro Map First:** Check `+"`.agents/MAP.md`"+` before searching or opening files in the repository.
2. **Respect Protected Legacy:** Never alter or refactor regions listed in `+"`.agents/rules/protected-legacy.md`"+` without explicit authorization.
3. **Vertical Slicing:** Deliver small, testable changes spanning domain, port, service, adapter, and tests.
4. **Review Tiering (Tier 0 / 1 / 2):** Classify each change by risk (Tier 0: docs/copy/CSS; Tier 1: features/UI/CRUD; Tier 2: auth/billing/migrations/`+"`ports/`"+` contracts). Before closing Tier 1 or Tier 2 changes, load the on-demand skill `+"`.agents/skills/delivery-validation/SKILL.md`"+`.
5. **Continuous Memory:** After fixing a subtle bug or environment pitfall, record a line in `+"`.agents/lessons.md`"+` with `+"`sophiacode harness lesson`"+`.
`, projectName)
}

// DefaultDeliveryValidationSkillTemplate creates the on-demand .agents/skills/delivery-validation/SKILL.md.
func DefaultDeliveryValidationSkillTemplate() string {
	return `---
name: delivery-validation
description: On-demand delivery validation checklist covering Review Tiering (0/1/2), Preservation Contract, Production Safety Gate, and Delivery Receipt. Load before closing Tier 1 or Tier 2 changes.
---

# Delivery Validation (On-Demand)

Use this checklist before declaring a **Tier 1** or **Tier 2** task complete. Keep the final response concise and backed by real terminal output.

## 1. Review Tiering

| Tier | Scope | Required Evidence |
| :--- | :--- | :--- |
| **Tier 0** | Docs, copy, minor CSS | Lint / formatting check |
| **Tier 1** | Features, UI, CRUD, bug fixes | New unit tests + full suite pass + build check |
| **Tier 2** | Auth, billing, DB migrations, public API / ` + "`ports/`" + ` contracts, infra | Integration tests + Preservation Contract + Production Safety Gate |

## 2. Preservation Contract (All Tier 1/2)

- **Backward compatibility:** Do not break existing public signatures, ` + "`ports/`" + ` interfaces, API payloads, or CLI contracts without explicit approval.
- **Database safety:** Keep SQL migrations append-only. Avoid destructive patterns (` + "`DROP TABLE`" + `, ` + "`fallbackToDestructiveMigration()`" + `) unless explicitly approved.
- **UI reuse:** Reuse existing primitives before creating duplicate components.
- **Zero test fraud:** Never add ` + "`t.Skip`" + `, ` + "`.skip`" + `, ` + "`.only`" + `, ` + "`@Ignore`" + `, or weaken assertions to force green checks.

## 3. Production Safety Gate (Tier 2 Only)

- **Observability:** Key failures and latency paths emit actionable logs/metrics (without leaking secrets or PII).
- **Progressive rollout:** Feature flag, canary, or staged activation when blast radius affects live users.
- **Fast rollback:** Document the exact rollback command or revert path.
- **Post-deploy bug attribution:** Tag the change with clear scope so regressions can be traced quickly.

## 4. Delivery Receipt Template

- **Tier:** ` + "`Tier 0 | Tier 1 | Tier 2`" + `
- **Blast Radius:** list touched files (` + "`path:line`" + `)
- **Checks Executed:** exact command + exit code (never claim pass without running)
- **Benchmarks / Bundle (if applicable):** ` + "`P50/P90/P99`" + `, allocs/memory, or bundle delta
- **Known Risks / Follow-ups:** concise bullet list
`
}
