# SophiaCode v2.1 (Go Edition) — Especificação & Arquitetura

> **Posicionamento do Produto:**
> O **SophiaCode** **NÃO** é um substituto para o Claude Code, Codex, Cursor, Antigravity ou OpenCode. Ele é o **Facilitador Universal de Harness, Contexto, Memória e Especificação** que trabalha *ao lado* desses agentes.
>
> Em um único binário Go nativo, ele mapeia o repositório de forma inteligente (extraindo funções-chave, ligações e código legado), interroga o desenvolvedor para fechar lacunas e blindar regras de negócio, gerencia a pasta `.agents/` e pontes do harness com economia de tokens, e expõe tudo via **CLI + API REST/SSE** para a **Web UI ("OneDrive dos Agents" + Kanban editável)**.

---

## 1. Estrutura de Pastas no Repositório do Cliente (Single Source of Truth = Arquivos + Git)

Para manter o histórico auditável no Git e não poluir a janela de contexto dos agentes:

```text
<projeto-do-cliente>/
├── AGENTS.md / CLAUDE.md / .cursorrules   # Pontes idempotentes (bloco gerenciado pelo SophiaCode)
├── .agents/                               # 👁️ Visível aos agentes (editável via CLI, Web UI ou Git)
│   ├── MAP.md                             # Visão macro ranqueada via PageRank + Token Budget
│   ├── lessons.md                         # Memória contínua ([TAG] Causa -> Ação Mecânica)
│   ├── HANDOFF.md                         # Estado ultra-compacto para troca de harness/agente
│   ├── rules/                             # Regras modulares (business-rules.md, protected-legacy.md, etc.)
│   ├── skills/                            # Habilidades sob demanda + .skill-lock.json
│   └── specs/
│       ├── active/<feature>/              # Specs, Tasks e Subtasks em andamento (fonte do Kanban)
│       └── archive/<feature>/             # Histórico de features concluídas
└── .sophiacode/                           # 🔒 Motor interno (oculto dos agentes)
    ├── config.json                        # Provedor/modo de IA, harnesses ativos, preferências
    └── graph.json                         # Grafo de arquivos, símbolos, arestas, PageRank, hotspots e tags
```

---

## 2. Estratégia de IA em 3 Camadas (Open Source → MCP → Plano Pago)

O núcleo estrutural roda **100% local em Go (zero tokens)**. A inteligência generativa pluga atrás de contratos desacoplados (`ports.AIProvider` e adaptador inbound `mcp`):

| Camada | Como funciona | Onde entra na arquitetura | Fase |
| :--- | :--- | :--- | :--- |
| **0. Motor Local (Zero Tokens)** | Scanner `.gitignore`, parser de símbolos/ligações (Go, TS/JS + fallback genérico), PageRank, heurística de hotspots legados, gestão de `.agents/` e pontes | `internal/core/services` + `adapters/outbound/{fs,parsers}` | **MVP** |
| **1. Open Source (BYOK)** | Cliente informa própria API Key (Gemini, OpenAI, Anthropic ou Ollama) para interrogatório de lacunas e quebra de tasks | `adapters/outbound/ai/byok` (`ports.AIProvider`) | **MVP** |
| **2. MCP Local (Agente do Cliente)** | `sophiacode mcp` expõe tools para o próprio agente do usuário consultar o grafo, responder lacunas e manipular specs/tasks | `adapters/inbound/mcp` (consome o Core) | **Inc. 3** |
| **3. Plano Pago (Sophia Cloud AI / MCP)** | Binário local envia o grafo enxuto ou conecta via MCP autenticado à IA gerenciada da Sophia sem gastar a franquia de tokens do cliente | `adapters/outbound/ai/cloud` (`ports.AIProvider`) | **Inc. 4** |

---

## 3. Arquitetura Hexagonal (`sophiaCode-go`)

O `cmd/sophiacode/main.go` é apenas o *Composition Root* (injeta os adaptadores no núcleo e chama `os.Exit`). O núcleo `internal/core` é **puro**: desconhece terminal, disco, HTTP ou provedores externos.

```text
sophiaCode-go/
├── go.mod                                    # Módulo Go (stdlib pura no núcleo e adaptadores base)
├── cmd/sophiacode/main.go                    # Composition Root mínimo
├── ARQUITETURA.md                            # Especificação, arquitetura e mapa de desenvolvimento
└── internal/
    ├── core/                                 # ⬢ HEXÁGONO CENTRAL (Go puro)
    │   ├── domain/                           # Entidades (RepoGraph, FileNode, Symbol, Hotspot, Rule, Spec, Task)
    │   ├── ports/                            # Interfaces (FileScanner, LanguageParser, GraphStore, AIProvider, MCPRegistry)
    │   └── services/                         # Casos de Uso (mapper, discovery, harness, tasks, gates)
    └── adapters/                             # 🔌 ADAPTADORES
        ├── inbound/
        │   ├── cli/                          # Roteador terminal, flags e Exit Codes POSIX (0=OK, 1=Err, 2=Uso)
        │   ├── http/                         # API REST JSON + SSE para a Web UI (Fase 4)
        │   └── mcp/                          # Servidor MCP STDIO (Fase 7)
        └── outbound/
            ├── fs/                           # Scanner .gitignore, leitura segura e store .sophiacode/.agents
            ├── parsers/                      # LanguageParser plugáveis: Go (go/ast), TS/JS, fallback genérico
            ├── mcpregistry/                  # Leitura/escrita de MCPs do projeto + leitura read-only do ambiente
            ├── ai/                           # BYOK e futuro CloudProvider
            └── git/                          # Diffs, status e worktrees
```

### Exit Codes da CLI
- **`0` (`ExitOK`)**: Comando executado com sucesso.
- **`1` (`ExitErr`)**: Erro de execução interna ou falha de auditoria/validação.
- **`2` (`ExitUsage`)**: Comando ausente, desconhecido ou flags inválidas.

---

## 4. Visão da Web UI ("OneDrive dos Agents" + Kanban Editável)

Na Fase 4 a API REST/SSE (`sophiacode serve`) fica pronta no mesmo núcleo hexagonal. Na Fase 6 a Web UI (React + Vite embutido via `go:embed` em `sophiacode ui`) entrega:
1. **Explorador "OneDrive dos Agents":** navegação e edição direta de `.agents/rules/`, `skills/`, `lessons.md`, `MAP.md`, `specs/` e pontes de harness, além da visualização de MCPs conectados (do projeto e do ambiente local).
2. **Mapa Visual & Blindagem de Legado:** inspeção do grafo de arquivos/símbolos/ligações e marcação visual de funções ou arquivos legados como *Regra de Negócio Intocável* ou *Dívida Técnica*.
3. **Kanban Editável:** visualização e movimentação arrastável de Specs, Tasks e Subtasks direto sobre `.agents/specs/active/` e `archive/`.

---

## 5. Mapa de Desenvolvimento (Ordem de Ataque)

- [x] **Fase 0 — Fundação Hexagonal & CLI Router:** `domain`, `ports`, `cli/router.go` (exit codes `0/1/2`), `cmd/sophiacode/main.go` e testes table-driven.
- [x] **Fase 1 — Mapeamento Inteligente (`sophiacode map`):** scanner `.gitignore`, parsers Go (`go/ast`) + TS/JS + fallback genérico, grafo de dependências internas (incluindo resolução ESM `.js` → `.ts`), PageRank com boost contextual ($10\times$) e penalidade de testes/internos ($0.1\times$), detector de hotspots legados, preservação de anotações entre execuções e renderização de `.agents/MAP.md` com Token Budgeter.
- [x] **Fase 2 — Interrogatório de Lacunas & Blindagem de Legado (`sophiacode init`):** adaptador BYOK (`ports.AIProvider`), entrevista interativa sobre lacunas e hotspots legados, gravação de tags no grafo e geração de `.agents/rules/protected-legacy.md` e `business-rules.md`.
- [x] **Fase 3 — Gerenciador Universal de Harness & Registro de MCPs (`sophiacode harness`):** gestão completa de `.agents/` (`rules/`, `skills/`, `lessons.md`), pontes idempotentes (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`), medidor de orçamento *always-on*, detecção de MCPs e instalação automática sob demanda da skill `delivery-validation` (Review Tiering 0/1/2, Contrato de Preservação, Production Safety e Recibo de Entrega). *(Futuro: template condicional `ui-identity.md` para stacks frontend.)*
- [x] **Fase 4 — Servidor API Local (`sophiacode serve`):** API REST JSON + SSE expondo mapa, hotspots, harness, MCPs, specs e tasks para consumo do front.
- [ ] **Fase 5 — Gerador de Tasks & Subtasks (`sophiacode task`):** sugestão e quebra vertical de features/alterações em specs/tasks/subtasks com arquivos-alvo em `.agents/specs/active/`, incluindo `RiskTier` (`tier0` / `tier1` / `tier2`), `PreservationNotes` por task e orientação de reuso de componentes UI quando a stack for frontend.
- [ ] **Fase 6 — Web UI ("OneDrive dos Agents" + Kanban):** frontend embutido com `go:embed` em `sophiacode ui`.
- [ ] **Fase 7 — MCP Local (`sophiacode mcp`) + Memória Viva (`HANDOFF.md`):** exposição das ferramentas do Core via STDIO MCP e continuidade entre harnesses.
- [ ] **Fase 8 — Quality Gates (`sophiacode audit`) + Sophia Cloud AI:** 4 guardas mecânicos determinísticos por stack (`Anti-Skip Guard`, `Preservation Guard` com hashes SHA-256 em legado protegido + `migrations/` append-only + alerta Tier 2 em `ports/`, `UI Component Reuse Guard`, `Context Budget`), flag `--bench` com micro-benchmarks (`P50/P90/P99`, memória) e bundle budget, além do adaptador `CloudProvider`.
