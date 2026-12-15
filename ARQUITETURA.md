# SophiaCode v2 (Go Edition) — Especificação & Arquitetura

> **Posicionamento do Produto:**
> O **SophiaCode** **NÃO** é um substituto para o Claude Code, Codex, Cursor, Antigravity ou OpenCode. Ele é o **Facilitador Universal de Harness, Contexto e Especificação** que trabalha *ao lado* desses agentes.
>
> Ele prepara o terreno, mapeia a arquitetura economizando tokens, blinda regras de negócio e de segurança que a IA não pode alterar por conta própria, audita mecanicamente se o agente cumpriu o combinado e mantém uma **memória universal agnóstica de harness** — permitindo que o desenvolvedor troque de ferramenta (ex: do Claude Code para o Codex ou Antigravity) no meio de uma feature sem perder contexto e sem gastar tokens reexplicando o projeto.

---

## 1. De Onde Vêm os Pilares do SophiaCode v2 (Referências Aplicadas)

Esta especificação evolui a versão original em TypeScript incorporando 6 pilares modernos de Engenharia de IA:

### Pilar 1: Mapeamento Inteligente com PageRank & Economia de Tokens
*(Ref: Artigo Vinicius Cândido + Vídeo "Os 5 hábitos dos devs 10x" do Pasquadev)*
- **Problema na v1:** Varrer até 150 arquivos e jogar uma lista estática para a IA consome muitos tokens e mistura arquivos irrelevantes com arquivos vitais.
- **Solução na v2 (`sophiacode map`):**
  - Construir um **Grafo de Dependências Local** (quem importa/chama quem no projeto).
  - Aplicar o algoritmo **PageRank** sobre o grafo do repositório:
    - Símbolos/arquivos muito referenciados sobem no ranking.
    - **Boost Contextual ($10\times$):** Arquivos ou termos citados na feature/task atual ganham peso multiplicado por 10.
    - **Penalidade de Internos ($0.1\times$):** Funções/arquivos privados ou internos (ex: iniciados com `_` ou arquivos de teste/mock quando não solicitados) têm peso reduzido.
  - **Orçamento de Tokens (Token Budgeter):** Calcula a estimativa de tokens antes de exportar o mapa (`MAP.md` ou prompt de task) para entregar à IA apenas a fatia cirúrgica do projeto.

### Pilar 2: Constituição do Projeto — Regras de Negócio e Segurança Inegociáveis
*(Ref: Repo `onp-spec-driven` + Vídeo "Como Deixar Qualquer Aplicação Segura" + Pedido de Regras de Negócio Blindadas)*
- **Problema na v1:** O arquivo `Agents.md` era apenas um prompt pedindo "por favor, não faça X". Agentes de IA ignoram prompts longos quando a janela de contexto cresce.
- **Solução na v2 (`sophiacode rules` / `constituicao.md`):**
  - Regras de negócio exclusivas do projeto e regras de segurança codificadas como **Princípios Verificáveis (`P-xxx`)** com níveis `[DEVE]`, `[RECOMENDADO]` e `[PODE]`.
  - **4 Formas de Bloqueio Mecânico (sem gastar tokens de IA):**
    1. `verificacao(proibido): <regex> em <glob>` — Ex: proibir `console.log` com CPF/senha, proibir alterar cálculo de imposto sem passar pelo módulo fiscal, proibir queries SQL sem filtro de `tenant_id`.
    2. `verificacao(obrigatorio): <regex> em <glob>` — Ex: toda rota privada deve chamar o middleware de autenticação/autorização.
    3. `verificacao(imutavel): <caminho/hash>` — **Novo (Blindagem de Regra de Negócio):** Arquivos ou blocos críticos de regra de negócio marcados como protegidos; se o agente alterar sem autorização explícita na task atual, o `audit` barra.
    4. `verificacao(teste): @principle:P-xxx` — Exige que exista um teste automatizado passando que comprove aquela regra de negócio.
  - **Presets de Segurança embutidos:** Inicialização rápida com regras base de AppSec (proteção de rotas, sanitização, segredos fora do código, LGPD).

### Pilar 3: Desenvolvimento Orientado a Especificação Ancorada (Spec-Anchored)
*(Ref: Vídeo "SPEC Driven: A MELHOR FORMA De Usar IA em 2026!" + Repo `onp-spec-driven`)*
- **Problema na v1:** O comando `mvp` gerava um JSON e um Markdown que ficavam esquecidos depois que o código começava a mudar (*spec-first* que vira mentira).
- **Solução na v2 (`sophiacode spec` & `sophiacode audit`):**
  - Fluxo completo: **Especificar $\rightarrow$ Projetar $\rightarrow$ Tarefas $\rightarrow$ Plano $\rightarrow$ Executar $\rightarrow$ Auditar**.
  - **Rastreabilidade Total:** História (`US-xxx`) $\rightarrow$ Critério de Aceite em Dado/Quando/Então (`AC-xxx`) $\rightarrow$ Tarefa (`T-xxx` com `Arquivos:` explícitos) $\rightarrow$ Teste no código (`@spec:AC-xxx`).
  - **Suposições (`ASM-xxx`) e Perguntas em Aberto (`Q-xxx`):** A IA não pode adivinhar regras de negócio em silêncio; lacunas viram `ASM-xxx` ou `Q-xxx` e travam o fechamento da feature enquanto não forem validadas pelo humano.
  - **Gate Mecânico (`sophiacode audit`):** Verifica em milissegundos (binário Go nativo!) se há AC sem teste, teste órfão, arquivo modificado fora da task ou regra de negócio violada.

### Pilar 4: Memória Universal Agnóstica de Harness & Lições com Lastro
*(Ref: Vídeo "Harness engineering não basta" + Artigo Vinicius Cândido GEPA/DSPy + `licoes.json`)*
- **Problema na v1:** Se o usuário começava no Claude Code e seus tokens acabavam, ao abrir o Codex, Cursor ou Antigravity o novo agente não sabia onde o anterior parou, quais erros já tinham acontecido e qual era o estado exato da tarefa.
- **Solução na v2 (`sophiacode memory` & `sophiacode bridge`):**
  - **Checkpoint / Handoff de Sessão (`STATE.json` + `HANDOFF.md`):** Guarda o estado exato da execução (qual `T-xxx` está ativa, quais `AC-xxx` já passaram, git diff resumido, decisões tomadas). Qualquer agente lê o `HANDOFF.md` e continua exatamente do ponto de parada com mínimo consumo de tokens.
  - **Histórico de Sinais (`sinais.json`) e Lições Aprendidas (`licoes.json` / `LICOES.md`):**
    - Guardar dados cedo (lição do artigo sobre GEPA/DSPy): toda falha de teste ou violação no `audit` é registrada automaticamente em `sinais.json`.
    - Uma lição só entra na memória do projeto se tiver **lastro em um sinal real**.
    - Ciclo de vida da lição: `candidata` (ocorreu 1 vez) $\rightarrow$ `confirmada` (repetiu em outra feature, passa a ser injetada nos prompts) $\rightarrow$ `quarentena` (se foi aplicada e o erro continuou acontecendo).
  - **Root Bridges & Skills Nativas:** Gera pontes limpas (`CLAUDE.md`, `AGENTS.md`, `.cursorrules`) e instala a Skill do SophiaCode nativamente em `.claude/skills/`, `.cursor/skills/` e `.agents/skills/` (Codex/Antigravity).

### Pilar 5: Plano de Execução Paralelo, Orçamento de Modelos e Previsão de Prazo (Baseline)
*(Ref: Artigo Vinicius Cândido "Uma IDE que me cobra prazo" + `plano.js` do `onp-spec-driven`)*
- **Solução na v2 (`sophiacode plan` & `sophiacode status`):**
  - **Grafo de Conflito de Arquivos:** Analisa o campo `Arquivos:` de cada tarefa (`T-xxx`). Tarefas com arquivos disjuntos são agrupadas em **Faixas Paralelas** (podem rodar em *git worktrees* ou subagentes simultâneos sem conflito de merge).
  - **Recomendação de Modelo/Custo por Tarefa:** Sugere modelos mais leves/rápidos para tarefas mecânicas e modelos de raciocínio profundo apenas para tarefas arquiteturais, protegendo a franquia de tokens do usuário.
  - **Previsão de Prazo com Linha de Base (Baseline Forecasting):**
    - Quando o usuário define uma data de entrega para uma Spec/MVP, ela é congelada como **Baseline**.
    - O SophiaCode mede a velocidade real diária (quantas tasks/ACs foram fechados com prova real de teste, contabilizando também o backlog não iniciado) e avisa no mesmo dia se a entrega começou a atrasar, mantendo o histórico diário de previsões.

### Pilar 6: Hub de MCPs e Descoberta de Skills
*(Ref: SophiaCode v1 + Visão de Produto v2)*
- **Solução na v2 (`sophiacode skill` & `sophiacode mcp`):**
  - Conecta e configura servidores MCP (SQLite, Filesystem, Git, Jira, etc.) nos arquivos de configuração dos agentes do usuário sem dor de cabeça manual.
  - Analisa a stack detectada no projeto (ex: Go, React, Postgres, Docker) e recomenda/instala **Skills** locais para os agentes.
  - *(Roadmap Futuro v2.5)*: **Skill Researcher Web** — pesquisador automatizado que busca na web/GitHub skills compatíveis com a stack e o perfil do desenvolvedor e sugere a instalação.

---

## 2. Estrutura da Pasta `.sophia/` (ou `sophiAgents/`) no Projeto do Usuário

Quando inicializado em qualquer projeto, o SophiaCode mantém tudo organizado e auditável:

```text
.sophia/                          # (Compatível com sophiAgents/)
├── config.json                   # Configurações do projeto, stack, provider opcional e baseline de prazo
├── constituicao.md               # Regras de negócio exclusivas e de segurança [DEVE]/[RECOMENDADO]/[PODE]
├── MAP.md                        # Mapa enxuto do repositório ranqueado via PageRank + Token Budget
├── HANDOFF.md                    # Resumo ultra-compacto de troca de agente (agnóstico de harness)
├── memory/
│   ├── state.json                # Estado mecânico atual (feature ativa, task ativa, último commit)
│   ├── sinais.json               # Histórico de falhas reais de audit/verify (lastro mecânico)
│   ├── licoes.json               # Banco canônico de lições (candidata -> confirmada -> quarentena)
│   ├── LICOES.md                 # Lições confirmadas renderizadas para leitura rápida dos agentes
│   └── forecast.json             # Linha de base de prazo (baseline) e histórico diário de velocidade
├── specs/
│   └── <feature-slug>/
│       ├── spec.md               # US-xxx, AC-xxx (Dado/Quando/Então), ASM-xxx, Q-xxx
│       ├── design.md             # Decisões técnicas e contratos da feature (opcional)
│       └── tasks.md              # T-xxx com Refs:, Arquivos:, Modelo sugerido e Estimativa
├── verification/
│   └── <feature-slug>.json       # Prova de execução dos testes cruzada com @spec:AC-xxx
└── skills/                       # Catálogo local de templates de Skills e configurações de MCP
```

---

## 3. Arquitetura Hexagonal em Go (`sophiaCode-go`) + TDD

Construiremos o `sophiaCode-go` seguindo **Arquitetura Hexagonal (Ports & Adapters)** combinada com **TDD (Test-Driven Development: Red $\rightarrow$ Green $\rightarrow$ Refactor)** desde a primeira linha de código.

Na Arquitetura Hexagonal, o **`main.go` nunca contém regra de negócio nem lógica de decisão**: ele é apenas o *Composition Root* (ponto de montagem que conecta os adaptadores ao núcleo e devolve o código de saída para o sistema operacional).

```text
sophiaCode-go/
├── go.mod                                # Definição do módulo Go
├── main.go                               # Composition Root mínimo (injeta dependências e chama os.Exit)
├── ARQUITETURA.md                        # Especificação e trilha de estudos
└── internal/
    ├── core/                             # ⬢ HEXÁGONO CENTRAL (Puro: desconhece terminal, disco ou rede)
    │   ├── domain/                       # Entidades e Regras Puras (Spec, Task, Principle, Signal, Lesson, Forecast)
    │   ├── ports/                        # Contratos (Interfaces Inbound/Driving e Outbound/Driven)
    │   └── services/                     # Casos de Uso (PageRankService, AuditService, RuleEngine, MemoryService)
    │
    └── adapters/                         # 🔌 ADAPTADORES (Mundo Externo)
        ├── inbound/                      # Adaptadores Primários (Quem chama o Core)
        │   └── cli/                      # Roteador de comandos do terminal, flags e códigos de saída (0, 1, 2)
        └── outbound/                     # Adaptadores Secundários (Quem é chamado pelo Core)
            ├── fs/                       # Leitura/escrita no disco e scanner de arquivos (filepath.WalkDir)
            ├── git/                      # Execução de comandos git (worktrees, diffs, commits)
            └── ai/                       # Clientes HTTP para LLMs (Gemini, OpenAI, Ollama)
```

### Equivalência Web vs. CLI (Como testamos a CLI no TDD?)
Em uma API Web testamos códigos HTTP (`200 OK`, `400 Bad Request`, `500 Internal Error`). No terminal (padrão POSIX e convenção oficial do Go), o Adaptador Inbound de CLI trabalha com **Exit Codes (Códigos de Saída)**:
- **`0` (Sucesso — equivale ao 200 OK):** Comando executado com sucesso.
- **`2` (Erro de Uso/Sintaxe — equivale ao 400 Bad Request):** Comando desconhecido ou argumentos faltando.
- **`1` (Erro de Execução/Regra — equivale ao 500 ou 422):** Falha interna ou auditoria (`audit`) reprovada.

---

## 4. Trilha de Aprendizado em Go com TDD (Red $\rightarrow$ Green $\rightarrow$ Refactor)

Em **todos os módulos**, nosso ritual será sempre:
1. 🔴 **RED:** Escrever o teste primeiro (`*_test.go`) e vê-lo falhar (ou nem compilar).
2. 🟢 **GREEN:** Escrever o código mínimo para o teste passar (`go test ./...`).
3. 🔵 **REFACTOR:** Melhorar o design mantendo os testes verdes.

| Módulo | Camada Hexagonal & Funcionalidade | O que você vai aprender em Go (via TDD) |
| :--- | :--- | :--- |
| **Módulo 1** | **Inbound Adapter: CLI Router (`internal/adapters/inbound/cli`)** | Pacote `testing` (`t.Errorf`), *Table-Driven Tests*, pacotes (`package`), `slices` (`[]string`), `switch/case` e Exit Codes (`0`, `1`, `2`). |
| **Módulo 2** | **Core Domain & Outbound FS (`internal/core/domain`, `ports`, `adapters/outbound/fs`)** | `structs`, interfaces (Ports), injeção de dependência com Fakes/Mocks em testes, `encoding/json` e tratamento de erros (`error`). |
| **Módulo 3** | **Outbound Scanner & Grafo (`internal/adapters/outbound/fs`)** | `filepath.WalkDir`, `map[string]bool`, `t.TempDir()` (criar pastas temporárias automáticas nos testes) e `regexp`. |
| **Módulo 4** | **Core Service: PageRank & Token Budget (`internal/core/services`)** | Algoritmos em grafos puros no domínio, `slices.SortFunc`, cálculo de tokens e `strings.Builder`. |
| **Módulo 5** | **Core Service: Constituição & Regras Blindadas (`internal/core/services/rules`)** | `bufio.Scanner`, validação de regras `[DEVE]` e `crypto/sha256` para detectar alteração não autorizada em regras de negócio. |
| **Módulo 6** | **Core Service: Motor Spec-Anchored & Concorrência (`internal/core/services/audit`)** | **Concorrência em Go:** `goroutines`, `channels` e `sync.WaitGroup` testados com `go test -race`. |
| **Módulo 7** | **Core Service: Memória Agnóstica, Lições & Prazo (`internal/core/services/memory`)** | `time.Time` (injeção de relógio para testar prazos/baselines), máquina de estados de Lições com Lastro e `HANDOFF.md`. |
| **Módulo 8** | **Outbound Bridges, MCPs, Skills & IA (`internal/adapters/outbound/ai`)** | `net/http/httptest` (testar chamadas de API sem gastar tokens reais!), `context.Context` e geração de Skills. |
