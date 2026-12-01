# Padrões de Código, Estrutura e DX — DriveSync

Este documento define a convenção oficial adotada no monorepo **DriveSync** (e no aplicativo distinto **IFCloud**), formalizada pela decisão arquitetural [**ADR-008**](../architecture/ADRs.md#adr-008--padronização-estrutural-trava-estática-multiplataforma-e-governança-dx).

---

## 1. Estrutura Oficial de Diretórios

```text
DriveSync/
├── .editorconfig                      # Charset UTF-8, LF obrigatório e indentação por linguagem
├── .gitattributes                     # Normalização LF no índice Git + marcação explícita de binários
├── .env.example                       # Catálogo oficial de variáveis de ambiente por módulo
├── AGENTS.md                          # Regras permanentes e comandos de verificação para agentes
├── apps/
│   ├── engine/                        # Motor Go 1.26 (drivesyncd, ifcloudd e internal/*)
│   ├── desktop/                       # Electron 36 + React 19 + Vite 6 (DriveSync & IFCloud builders)
│   └── native-linux/                  # Cliente nativo opcional GTK3/Python + tray.c (Linux)
├── packages/
│   └── shared/                        # Contratos, constantes SemVer e validadores TypeScript (@drivesync/shared)
├── config/, scripts/, systemd/        # Camada legada opcional Arch Linux (rclone + restic)
├── tests/                             # Validação de integração legada Linux (validate-sync.sh)
├── packaging/scripts/                 # Scripts de build, versão, checks estáticos (check-standards.mjs) e instalação
└── docs/
    ├── index.html, app.js, ...        # Landing page GitHub Pages (NÃO sobrescrever nem reorganizar sem pedido)
    ├── requirements/SRS.md            # DRS/SRS + Matriz de Rastreabilidade
    ├── architecture/{ADRs,C4,product-split}.md
    ├── standards/CODING_STANDARDS.md  # Este guia
    ├── testing/{MULTIPLATFORM_QA,TECHNICAL_DEBT}.md
    └── agents/{AGENT_ARCHITECTURE.md,specs/*.md}
```

---

## 2. Convenções de Nomenclatura e Idioma

| Contexto | Convenção Oficial |
|---|---|
| **Identificadores de código, tipos e arquivos Go/TS/Python** | **Inglês técnico** (ex.: `syncer.go`, `ValidateCrossPlatformSegment`, `DaemonClient`). |
| **Documentação (`/docs`, `README.md`, `AGENTS.md`) e mensagens de UI/usuário** | **Português (pt-BR)**, salvo nomes próprios ou termos técnicos consolidados. |
| **Componentes e páginas React (`apps/desktop/src/`)** | `PascalCase.tsx` (`App.tsx`, `BranchGraphPage.tsx`, `FolderSettingsModal.tsx`). |
| **Utilitários, clientes API e tipos TS (`src/api/`, `packages/shared/`)** | `camelCase.ts` (`daemonClient.ts`, `validators.ts`). |
| **Folhas de estilo CSS e scripts Shell/Node (`styles/`, `scripts/`, `packaging/scripts/`)** | `kebab-case` (`branch-graph.css`, `check-standards.mjs`, `build-engine.sh`). |
| **Pacotes e arquivos Go (`apps/engine/internal/`)** | Pacotes curtos em minúsculas (`syncer`, `watcher`, `netstream`); arquivos em `snake_case.go` ou nome único (`rclone_prio_windows.go`). |
| **Módulos Python (`apps/native-linux/`)** | `snake_case.py` (`daemon_client.py`, `drivesync_ui.py`). |

---

## 3. Ferramental Estático e Comandos Padrão

Todos os verificadores estáticos principais funcionam de forma idêntica em **Linux, Windows e macOS**:

```bash
# Verificação completa de padrões (versão + typecheck + gofmt + EOL LF + links docs + go vet)
npm run lint

# Somente checagem de formatação Go e fim de linha LF no índice Git
npm run format:check

# Aplicar formatação oficial Go (gofmt)
npm run format:go

# Verificar integridade dos links internos Markdown em README.md, AGENTS.md e docs/
npm run check:docs

# Suíte de testes multiplataforma (versão + Vitest shared/desktop + go test)
npm run test:cross-platform
```

Regras obrigatórias de edição definidas em [`.editorconfig`](../../.editorconfig) e [`.gitattributes`](../../.gitattributes):
- Codificação **UTF-8**, fim de linha **LF (`\n`)** e quebra final de arquivo em todos os arquivos de texto.
- Indentação com **tabulação real (`tab`)** em arquivos `*.go` (`gofmt`), **2 espaços** em `*.ts`/`*.tsx`/`*.json`/`*.yml`/`*.css` e **4 espaços** em `*.py`/`*.sh`.

---

## 4. Configuração, Logs e Tratamento de Erros

1. **Variáveis de ambiente:**
   - Toda chave nova usada pelo motor Go deve ser declarada como constante em `apps/engine/internal/config/env.go` (`config.Env*`) e documentada em [`.env.example`](../../.env.example).
   - Leituras triviais devem usar `config.GetEnvTrimmed(config.Env...)`.
2. **Logs e proteção de segredos:**
   - **Nunca** registrar tokens OAuth, `client_secret`, PAT GitHub ou chaves de cofre em logs.
   - Sempre que logs incluírem URLs, cabeçalhos ou saídas brutas de subprocessos externos, sanitizar com `config.RedactSecrets(...)`.
   - **Contrato crítico de inicialização:** `fmt.Printf("DRIVESYNCD_READY port=%d\n", actualPort)` em `apps/engine/internal/daemon/run.go` é lido via `stdout` pelo Electron e pela UI nativa Linux e **não** deve ser alterado.
3. **Integridade de dados:**
   - Respeitar sempre `go vet ./...` e `tsc --strict` (`"strict": true`, zero usos de `any`).

---

## 5. Padrão Git e Regras Multiplataforma

- **Conventional Commits:** `feat:`, `fix:`, `docs:`, `style:`, `refactor:`, `test:`, `chore:`, `ci:`.
- **Separação estanque de commits:** nunca misturar formatação automática (`style:`), movimentação de arquivos (`git mv`) e mudanças lógicas no mesmo commit.
- **Renomeação case-sensitive segura (Windows / macOS):** nunca renomear mudando apenas maiúsculas/minúsculas em 1 passo (`Arquivo.go` -> `arquivo.go`); executar em dois passos via `git mv`:
  ```bash
  git mv Arquivo.go arquivo.go.tmp && git mv arquivo.go.tmp arquivo.go
  ```
- **Proibição de deleção silenciosa:** só remover arquivos após busca global comprovando 0 referências (código, scripts, CI, docs).
