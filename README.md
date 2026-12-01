<div align="center">
  <img src="docs/assets/logo.png" width="96" alt="DriveSync Logo" />
  <h1>DriveSync</h1>
  <p>Sincronizador <strong>local-first</strong> multiplataforma para <strong>Google Drive</strong> e <strong>GitHub</strong> com daemon em Go, versionamento colaborativo e cofre E2E.</p>

  <p>
    <a href="https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/actions/workflows/ci.yml">
      <img src="https://img.shields.io/github/actions/workflow/status/JoaoVitorSteffenDoNascimento/DriveSync/ci.yml?style=for-the-badge&label=CI%20Multiplataforma" alt="Status do CI Multiplataforma" />
    </a>
    <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.26+" />
    <img src="https://img.shields.io/badge/Node.js-22+-339933?style=for-the-badge&logo=nodedotjs&logoColor=white" alt="Node.js 22+" />
    <img src="https://img.shields.io/badge/Electron_36-React_19-47848F?style=for-the-badge&logo=electron&logoColor=white" alt="Electron 36 e React 19" />
    <img src="https://img.shields.io/badge/Plataformas-Linux_%7C_Windows_%7C_macOS-2F363D?style=for-the-badge" alt="Linux, Windows e macOS" />
  </p>

  <p>
    <a href="#recursos-principais">Recursos</a> •
    <a href="#arquitetura">Arquitetura</a> •
    <a href="#compatibilidade-multiplataforma">Multiplataforma</a> •
    <a href="#instalação-e-execução">Instalação</a> •
    <a href="#comandos-rápidos">Comandos</a> •
    <a href="#roadmap">Roadmap</a> •
    <a href="#central-de-documentação">Documentação</a>
  </p>
</div>

> [!NOTE]
> **Separação oficial de produtos (`ADR-006`):** O modo de jogos e streaming em nuvem **IFCloud** opera como um **aplicativo distinto** (`ifcloudd` + `electron-builder.ifcloud.yml`), mantendo o **DriveSync** (`drivesyncd`) focado no padrão original **Google Drive + GitHub + VCS + Cofre `.dsvault`**. Consulte [`docs/architecture/product-split.md`](docs/architecture/product-split.md).

---

## Recursos Principais

- **Sincronização bidirecional com Google Drive:** pastas pessoais e pastas **Master** compartilhadas com filtro de remetentes (`allowlist`/`blocklist`), respeito a `.drivesyncignore`, limitação configurável de banda (`BandwidthLimiter`), teto padrão de `4 GiB` por arquivo e trava anti-deleção em massa (`> 15%`).
- **Integração GitHub em memória:** operações via `git` CLI com PAT injetado apenas em variáveis temporárias de processo (`GIT_CONFIG_*`, nunca gravado em `.git/config`) e proteção de `.env`, `*.pem`, `*.key` e `.vault.key` no `.gitignore`.
- **VCS Colaborativo em pastas Master:** detecção de projetos, branches locais/remotas, preservação atômica de cópias `.conflict-*` em disputas simultâneas e *Merge Requests* com quórum mínimo de **3 votos** para `main`.
- **Cofre E2E local (`.dsvault`):** criptografia autenticada por arquivo usando **AES-256-GCM** + **PBKDF2-SHA256**, com confinamento estrito de caminhos na API local.
- **Conectores externos (cadastro e teste):** armazenamento cifrado e teste de conectividade para GitLab, S3/R2/MinIO, WebDAV, Dropbox, OneDrive e SFTP/LAN.
- **Camada legada Arch Linux (opcional):** automação via `rclone bisync` + `restic` + `systemd` e módulo Waybar preservados em `scripts/` e `systemd/`.

> [!WARNING]
> Os provedores secundários em [`apps/engine/internal/services/manager.go`](apps/engine/internal/services/manager.go) oferecem exclusivamente **cadastro cifrado e teste de conectividade**. Sincronização automática contínua de pastas está ativa apenas para **Google Drive** e **GitHub**.

---

## Arquitetura

O sistema combina um **daemon local em Go (`drivesyncd`)** — responsável por sincronização, SQLite WAL e API autenticada em `127.0.0.1` — com interfaces desacopladas em **Electron + React 19** (Linux/Windows/macOS), **Web UI embutida** e cliente **GTK3 nativo** no Linux.

```mermaid
flowchart LR
    UI["Desktop (Electron/React)\nWeb UI | GTK3 Linux"] -->|HTTP + Bearer + WebSocket /ws| API["API Local (127.0.0.1)\ninternal/api"]
    API --> DB["SQLite WAL\ninternal/db"]
    API --> SYNC["Syncer & VCS + Throttle\ninternal/syncer + internal/drive"]
    API --> GH["GitHub Manager\ninternal/github"]
    API --> VAULT["Cofre E2E (.dsvault)\ninternal/tools"]
    WATCH["FolderWatcher (fsnotify)\ninternal/watcher"] --> SYNC
    SYNC --> GDRIVE["Google Drive API v3"]
    GH --> GIT["git CLI (PAT em memória)"]
```

<details>
<summary>Estrutura completa de diretórios do monorepo</summary>

```text
DriveSync/
├── .editorconfig                      # UTF-8, LF obrigatório e indentação por extensão
├── .gitattributes                     # Normalização LF no índice Git e tipos binários
├── .env.example                       # Modelo completo de variáveis de ambiente
├── AGENTS.md                          # Regras permanentes e comandos de verificação
├── apps/
│   ├── desktop/                       # Electron 36 + React 19 + Vite 6 (builders DriveSync & IFCloud)
│   ├── engine/                        # Motor Go 1.26 (cmd/drivesyncd, cmd/ifcloudd e 14 pacotes internal/*)
│   └── native-linux/                  # Cliente opcional GTK3/Python + bandeja C (Linux)
├── packages/
│   └── shared/                        # Contratos TypeScript, SemVer e validadores (@drivesync/shared)
├── config/, scripts/, systemd/        # Camada legada opcional Arch Linux (rclone + restic + Waybar)
├── packaging/scripts/                 # build-engine.sh, bump-version.mjs, check-standards.mjs e instaladores
├── tests/                             # Suíte de validação legada Bash (validate-sync.sh)
└── docs/                              # Central de documentação técnica (docs/README.md) + landing GitHub Pages
```

</details>

---

## Compatibilidade Multiplataforma

| Sistema Operacional | Artefatos e Suporte | Validação em CI (`ci.yml`) | Observações Técnicas |
|---|---|---|---|
| **Linux (x64 / arm64)** | Desktop Electron + `drivesyncd` / `ifcloudd` + UI GTK3 + camada legada Arch | `ubuntu-latest` (`lint`, Vitest, `go test -race`, `test:legacy`, `py_compile`, cross-compile) | Monitoramento local via `fsnotify`/`inotify`; montagem avançada usa FUSE (`/dev/fuse`) |
| **Windows 10/11 (x64)** | Desktop Electron (`.exe`) + `drivesyncd.exe` / `ifcloudd.exe` | `windows-latest` (`lint`, Vitest, `go vet`, `go test -count=1`, smoke check CLI) | Regras NTFS/nomes reservados validadas via CI; driver `WinFsp` (IFCloud) não vem no runner padrão |
| **macOS 12+ (arm64 / Intel)** | Desktop Electron (`.dmg` / `.zip`) + `drivesyncd` / `ifcloudd` | `macos-latest` (`lint`, Vitest, `go vet`, `go test -race`, smoke check CLI) | Normalização Unicode NFC/NFD validada via testes/CI; `macFUSE` (IFCloud) requer host próprio |

---

## Instalação e Execução

| Ferramenta | Versão Mínima Real | Onde é exigida |
|---|---|---|
| **Go** | `1.26` | Compilação e testes do motor [`apps/engine/go.mod`](apps/engine/go.mod) |
| **Node.js & npm** | `22+` | Workspaces `@drivesync/shared`, `@drivesync/desktop` e validadores CI |
| **Git** | CLI atual no `PATH` | Integração GitHub (`internal/github`) e checagem `--eol` |

> [!IMPORTANT]
> O binário Go embute os estáticos do frontend em `apps/engine/internal/api/webui/dist` via `//go:embed all:webui/dist`. Sempre execute `npm run build` (e sincronize `webui/dist` via `build-engine.sh` ou cópia manual) **antes** de compilar ou rodar `go vet` / `go test`.

<details>
<summary>Passo a passo por sistema operacional (Linux, Windows e macOS)</summary>

**Linux (bash)**

```bash
npm ci
npm run build
bash packaging/scripts/build-engine.sh current
npm run dev
```

**Windows 10/11 (PowerShell — para builds do zero sem Git Bash)**

```powershell
npm ci
npm run build
New-Item -ItemType Directory -Force apps/engine/internal/api/webui/dist | Out-Null
Copy-Item -Recurse -Force apps/desktop/dist/* apps/engine/internal/api/webui/dist/
cd apps/engine
go build -buildvcs=false -o bin/drivesyncd.exe ./cmd/drivesyncd
cd ../..
npm run dev
```

**macOS (bash / zsh)**

```bash
npm ci
npm run build
bash packaging/scripts/build-engine.sh macos
npm run dev
```

</details>

> [!CAUTION]
> Nunca versione credenciais OAuth, tokens GitHub PAT, arquivos `.env`, `.vault.key` ou `.dsvault`. Ao executar o daemon diretamente pelo terminal, use sempre `--auto-token` (ou defina `DRIVESYNC_TOKEN` forte) e nunca aponte `DRIVESYNC_DATA_DIR` para diretórios compartilhados sem ACL restrita.

<details>
<summary>Tabela completa de variáveis de ambiente (.env.example)</summary>

| Variável | Grupo | Finalidade |
|---|---|---|
| `DRIVESYNC_GOOGLE_CLIENT_ID`, `DRIVESYNC_GOOGLE_CLIENT_SECRET` | DriveSync Core | Credenciais OAuth Desktop do Google Cloud (opcional se configuradas pela UI) |
| `DRIVESYNC_DATA_DIR` | DriveSync Core | Diretório persistente local de banco SQLite, chaves e estado |
| `DRIVESYNC_TOKEN` | DriveSync Core | Token Bearer da API local quando não usar `--auto-token` |
| `DRIVESYNC_EDITION`, `DRIVESYNC_APP_NAME` | DriveSync Core | Identidade de execução (`drivesync` padrão ou `ifcloud`) |
| `DRIVESYNC_ENGINE_BIN`, `DRIVESYNC_MEMORY_PROFILE`, `DRIVESYNC_ENABLE_GPU` | Desktop / Engine | Binário explícito do daemon, perfil de RAM e flag de GPU no Electron |
| `DRIVESYNC_LAUNCHER`, `DRIVESYNC_ICON`, `RCLONE_CONFIG` | Linux / CLI | Atalhos da UI GTK3 e caminho customizado de `rclone.conf` |
| `GOMEMLIMIT`, `GOGC` | Runtime Go | Limite de memória e agressividade do GC (padrões `128MiB` e `50`) |
| `IFCLOUD_PUBLIC_FOLDER_ID`, `IFCLOUD_GAMES_ROOT`, `IFCLOUD_PLAYER_NAME`, `IFCLOUD_CATALOG_PATH` | IFCloud | Configurações do aplicativo separado IFCloud |
| `NUVEM_STATE_DIR`, `NUVEM_STATUS_FILE`, `NUVEM_BACKUP_STATUS_FILE`, `NUVEM_LOCAL_DIR`, `NUVEM_REMOTE`, `NUVEM_DRY_RUN` | Legado Arch Linux | Variáveis opcionais dos scripts `rclone`/`restic` e módulo Waybar |

</details>

---

## Comandos Rápidos

| Comando | O que executa | Quando usar |
|---|---|---|
| `npm run build` | Compila `@drivesync/shared` e `@drivesync/desktop` (`vite build` + Electron) | Antes de compilar/testar Go ou gerar pacotes |
| `npm run lint` | Roda `version:check`, `typecheck`, `gofmt`, EOL `LF`, `check:docs` e `go vet` | Antes de qualquer commit ou PR |
| `npm run format:go` | Aplica `gofmt -w apps/engine` em todos os arquivos Go | Ao ajustar formatação Go |
| `npm run check:docs` | Valida links relativos, âncoras `#...` e imagens `<img>` nos `.md` | Após editar `README.md` ou `/docs` |
| `npm run test:cross-platform` | Executa `version:check`, Vitest (`shared` + `desktop`) e `go test` | Validação portátil em Linux, Windows e macOS |
| `npm test` | Roda `test:cross-platform` + `test:legacy` (`rclone`/`restic` em `/tmp`) | Validação completa em ambiente Linux |
| `npm run test:engine` | Executa `go test -count=1 ./...` nos pacotes de `apps/engine` | Iteração rápida no motor Go |

> [!TIP]
> Para rodar o detector de corridas do Go no Linux ou macOS após `npm run build`, execute `cd apps/engine && go test -race -count=1 ./...`. Todos os 14 pacotes `internal/*` possuem testes automatizados ativos.

<details>
<summary>Solução de problemas comuns (Troubleshooting)</summary>

| Sintoma | Causa provável | Correção recomendada |
|---|---|---|
| `pattern all:webui/dist: no matching files found` ao compilar/vetar Go | `webui/dist` ainda não foi copiado após checkout limpo | Rode `npm run build` e sincronize via `bash packaging/scripts/build-engine.sh` (ou `Copy-Item` no Windows) |
| Watch local para de detectar mudanças no Linux | Limite de `inotify` do kernel atingido | Aumente `fs.inotify.max_user_watches` via `sysctl` |
| Exclusões locais bloqueadas automaticamente | Trava anti-deleção (`> 15%`) disparada por segurança | Revise os eventos em *Atividades* antes de confirmar remoções em lote |
| Arquivos maiores que `4 GiB` ignorados no sync | Política padrão de integridade (`RN-002`) | Consulte a aba `Bloqueados (> 4 GiB)` ou configure exceção na pasta |

</details>

---

## Roadmap

- [x] **Separação oficial DriveSync vs. IFCloud (`ADR-006`)** — `drivesyncd` / `electron-builder.yml` restaurados para Google Drive + GitHub; `ifcloudd` / `electron-builder.ifcloud.yml` isolados.
- [x] **Hardening de API local, SQLite WAL e integridade do Sync** — proteção anti-CSRF/XSSI, confinamento de paths, cópias `.conflict-*` atômicas, MD5 pós-download, `.drivesyncignore` e controle de banda.
- [x] **Cobertura completa de pacotes `internal/*` e redação automática de segredos em logs** — 14/14 pacotes Go testados e `config.LogPrintf` / `LogFatalf` ativos no daemon e watcher.
- [x] **Padronização DX e CI multiplataforma (`ubuntu-latest`, `windows-latest`, `macos-latest`)** — `.editorconfig`, `.gitattributes`, `npm run lint` e validação automática de links/âncoras em `/docs`.
- [ ] **Testes de caracterização para UI nativa GTK3 em CI (`Xvfb`) e Electron `main.ts`** — pré-requisito para fatiar arquivos monolíticos ([`docs/testing/TECHNICAL_DEBT.md`](docs/testing/TECHNICAL_DEBT.md)).
- [ ] **Wrapper Node multiplataforma para `build-engine` (`pack:*` sem `bash` no Windows)** — eliminar dependência de Git Bash/WSL em empacotamento local Windows.
- [ ] **Migração opcional de logs para `log/slog` estruturado em JSON** — preservando `RedactSecrets` e o contrato `DRIVESYNCD_READY`.

---

## Central de Documentação

Consulte o índice completo em [`docs/README.md`](docs/README.md) ou acesse diretamente os artefatos principais:

| Documento | Descrição |
|---|---|
| [`docs/README.md`](docs/README.md) | Hub central de documentação por tema e perfil |
| [`docs/requirements/SRS.md`](docs/requirements/SRS.md) | Especificação DRS/SRS, casos de uso, BDD e Matriz de Rastreabilidade |
| [`docs/architecture/C4.md`](docs/architecture/C4.md) | Diagramas C4 (Níveis 1–3), sequência Google Drive e estados de arquivo |
| [`docs/architecture/ADRs.md`](docs/architecture/ADRs.md) | Registros de Decisão Arquitetural (`ADR-001`–`ADR-008`) |
| [`docs/architecture/product-split.md`](docs/architecture/product-split.md) | Escopo, superfície de rede e desacoplamento DriveSync vs. IFCloud |
| [`docs/standards/CODING_STANDARDS.md`](docs/standards/CODING_STANDARDS.md) | Guia oficial de código, nomenclatura, `.editorconfig` e regras Git |
| [`docs/testing/MULTIPLATFORM_QA.md`](docs/testing/MULTIPLATFORM_QA.md) | Estratégia de QA em 3 camadas e evidências Linux/Windows/macOS |
| [`docs/testing/TECHNICAL_DEBT.md`](docs/testing/TECHNICAL_DEBT.md) | Dívida técnica residual fora do escopo de padronização |
| [`docs/agents/AGENT_ARCHITECTURE.md`](docs/agents/AGENT_ARCHITECTURE.md) e [`AGENTS.md`](AGENTS.md) | Governança de repositório e arquitetura agêntica (`EVAL-01`–`EVAL-05`) |
| [`PRIVACY.md`](PRIVACY.md) \| [`TERMS.md`](TERMS.md) \| [`CHANGELOG.md`](CHANGELOG.md) | Privacidade, termos de uso e histórico de versões |
