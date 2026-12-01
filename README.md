# DriveSync

Sincronizador **local-first** multiplataforma (Linux, Windows e macOS) para **Google Drive** e **GitHub**, com motor leve em **Go**, versionamento colaborativo por branches/Merge Requests, cofre E2E (`.dsvault`) e zero servidor intermediário.

> **Separação de aplicativos:** O modo gamer/streaming **IFCloud** (jogos 100% na nuvem, emuladores, perfis de saves e `IFCloud-USB-Kit`) está sendo consolidado como um **aplicativo distinto** em relação ao **DriveSync** padrão. Consulte [docs/architecture/product-split.md](docs/architecture/product-split.md).

---

## O que o DriveSync faz hoje

- **Sincronização bidirecional com Google Drive** (pastas pessoais e pastas **Master** compartilhadas com filtro de remetentes, bloqueio de arquivos `> 4 GiB` e trava anti-deleção em massa `> 15%`).
- **Sincronização de projetos com GitHub** via `git` CLI com PAT injetado apenas em memória (nunca gravado em `.git/config`) e proteção automática de `.env`, `*.pem`, `*.key` e `.vault.key` no `.gitignore`.
- **VCS Colaborativo em pastas Master**: detecção automática de projetos, branches pessoais, detecção de conflitos por MD5 e *Merge Requests* com quórum mínimo de 3 votos para a `main`.
- **Cofre E2E local (`.dsvault`)**: criptografia autenticada por arquivo em AES-256-GCM + PBKDF2-SHA256.
- **Conectores externos (cadastro e teste)**: cadastro cifrado e teste de conectividade para GitLab, S3/R2/MinIO, WebDAV, Dropbox, OneDrive e SFTP/LAN *(sincronização automática de pastas ativa hoje apenas para Google Drive e GitHub)*.
- **Camada legada Arch Linux (opcional)**: scripts `rclone bisync` + `restic` + `systemd` preservados em `scripts/` e `systemd/`.

---

## Visão Rápida da Arquitetura

- **`apps/engine` (`drivesyncd`, Go 1.26):** daemon local (`127.0.0.1`), API HTTP JSON + WebSocket `/ws`, SQLite puro-Go (`modernc.org/sqlite`, WAL), `fsnotify`, cliente Google Drive API v3, gerenciador GitHub e Web UI embutida (`webui/dist`).
- **`apps/desktop` (Electron 36 + React 19 + Vite 6):** interface principal multiplataforma (Linux, Windows, macOS).
- **`apps/native-linux` (Python GTK3 + C Tray):** interface leve nativa para Linux.
- **`packages/shared` (`@drivesync/shared`):** contratos, tipos e validadores compartilhados em TypeScript.

---

## Requisitos de Sistema

| Componente | Linux | Windows | macOS |
|---|---|---|---|
| **Execução Desktop** | Linux x64/arm64 (GTK3 opcional para UI nativa) | Windows 10/11 (x64) | macOS 12+ (Apple Silicon / Intel) |
| **Build a partir do código** | Go `1.26+`, Node.js `22+`, npm, `git` | Go `1.26+`, Node.js `22+`, npm, `git` | Go `1.26+`, Node.js `22+`, npm, `git` |

---

## Instalação e Build Local

> **Importante:** O binário Go embute a interface web compilada (`internal/api/webui/dist`). Compile `@drivesync/desktop` antes do motor Go ao gerar builds completos.

```bash
# 1. Instalar dependências do monorepo
npm ci

# 2. Compilar pacote compartilhado e frontend web
npm run build --workspace=@drivesync/shared
npm run build --workspace=@drivesync/desktop

# 3. Compilar motor Go (sincroniza webui/dist automaticamente)
bash packaging/scripts/build-engine.sh

# 4. Rodar em desenvolvimento
npm run dev --workspace=@drivesync/desktop
```

---

## Configuração Segura (`.env.example`)

Nunca versione credenciais OAuth, tokens PAT ou arquivos `.env`. Copie `.env.example` para `.env` localmente quando necessário:

```env
# Credenciais OAuth Desktop do Google Cloud (opcional se configuradas via UI)
DRIVESYNC_GOOGLE_CLIENT_ID=
DRIVESYNC_GOOGLE_CLIENT_SECRET=

# Diretório de dados local (padrão: XDG_CONFIG_HOME/DriveSync, %APPDATA%\DriveSync ou ~/Library/Application Support/DriveSync)
DRIVESYNC_DATA_DIR=

# Token da API local (sempre use --auto-token ou defina um token forte ao rodar drivesyncd via CLI)
DRIVESYNC_TOKEN=

# Limites opcionais de memória do runtime Go
GOMEMLIMIT=128MiB
GOGC=50

# Diretório de estado opcional para a camada legada Arch Linux
NUVEM_STATE_DIR=
```

---

## Uso Rápido

### Via Aplicativo Desktop
Abra o **DriveSync**, conecte sua conta **Google Drive** (OAuth 2.0 loopback local) ou informe seu **GitHub PAT** em *Serviços*, vincule uma pasta local e acompanhe o status em tempo real.

### Via Daemon CLI (com autenticação obrigatória)
```bash
./apps/engine/bin/drivesyncd --port 47831 --auto-token
```

---

## Testes

```bash
# Verificação completa de padrões (versão + typecheck + gofmt + EOL LF + links docs + go vet)
# Requer `npm run build` e webui/dist sincronizado
npm run lint

# Suíte multiplataforma (Linux, Windows e macOS — versão + shared + desktop + motor Go)
npm run test:cross-platform

# Testes do motor Go com detector de corridas (Linux / macOS)
cd apps/engine && go test -race -count=1 ./...

# Suíte completa no Linux (inclui validação legada rclone + restic)
npm test
```

*(Consulte [docs/testing/MULTIPLATFORM_QA.md](docs/testing/MULTIPLATFORM_QA.md) para detalhes da matriz `ubuntu-latest` / `windows-latest` / `macos-latest` em `.github/workflows/ci.yml`.)*

---

## Solução de Problemas Comuns

- **Erro `pattern all:webui/dist: no matching files found` ao compilar Go:** compile `@drivesync/desktop` primeiro ou execute `bash packaging/scripts/build-engine.sh`.
- **Sincronização local para de detectar mudanças no Linux:** verifique o limite do kernel `fs.inotify.max_user_watches` (`sysctl fs.inotify.max_user_watches`).
- **Exclusões bloqueadas automaticamente:** a trava anti-deleção (`> 15%`) protege seus arquivos contra remoção acidental em massa; revise *Atividades* antes de confirmar ações manuais.
- **Arquivos maiores que 4 GiB ignorados:** comportamento intencional de segurança (`RN-002`); consulte a aba `Bloqueados (> 4 GiB)`.

---

## Documentação Detalhada (`/docs` e Governança)

- [Especificação de Requisitos (DRS/SRS)](docs/requirements/SRS.md)
- [Arquitetura C4 e Fluxos](docs/architecture/C4.md)
- [Decisões Arquiteturais (ADRs)](docs/architecture/ADRs.md)
- [Separação DriveSync vs. IFCloud](docs/architecture/product-split.md)
- [Padrões de Código e DX](docs/standards/CODING_STANDARDS.md)
- [Estratégia de Testes Multiplataforma](docs/testing/MULTIPLATFORM_QA.md)
- [Registro de Dívida Técnica](docs/testing/TECHNICAL_DEBT.md)
- [Arquitetura de Agentes](docs/agents/AGENT_ARCHITECTURE.md)
- [Governança de Agentes do Repositório](AGENTS.md)
- [Política de Privacidade](PRIVACY.md) | [Termos](TERMS.md) | [Changelog](CHANGELOG.md)
