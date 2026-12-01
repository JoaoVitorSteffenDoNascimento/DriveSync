# Architecture Decision Records (ADRs) — DriveSync

Registro formal das decisões arquiteturais identificadas no código-fonte e consolidadas após a validação de requisitos.

---

## ADR-001 — Daemon Sidecar em Go + Frontends Desacoplados
- **Status:** Aceito (em produção)
- **Contexto:** O sistema precisa executar sincronização contínua em background com baixo consumo de RAM em Linux, Windows e macOS, atendendo simultaneamente Electron, interface nativa GTK3 e acesso Web local.
- **Decisão:** Centralizar o motor no binário único `drivesyncd` (`apps/engine`), expondo API HTTP JSON, WebSocket `/ws` e Web UI embutida (`//go:embed all:webui/dist` em `internal/api/webui.go`).
- **Consequências Positivas:** UI intercambiável; único motor de sync multiplataforma; consumo controlado de memória (`GOMEMLIMIT`).
- **Consequências Negativas:** Exposição de servidor HTTP em localhost exige proteções rígidas contra XSSI, CSRF e acesso não autenticado (`DT-01`).
- **Alternativas Consideradas:** Implementar sync em Node.js dentro do processo Electron (maior consumo de RAM e inviabilização da UI GTK3 leve).

---

## ADR-002 — SQLite Puro-Go (`modernc.org/sqlite`) em Modo WAL
- **Status:** Aceito (em produção)
- **Contexto:** Necessidade de cross-compilation simples entre Linux (`amd64`), Windows (`amd64`) e macOS (`amd64`/`arm64`) sem toolchain C (CGO), suportando acesso concorrente entre pool de workers e API HTTP.
- **Decisão:** Utilizar `modernc.org/sqlite` em modo `WAL`, com `busy_timeout=15000`, `MaxOpenConns(4)` e arquivo `0600` (`apps/engine/internal/db/store.go`).
- **Consequências Positivas:** Compilação cruzada estática trivial; transações ACID locais.
- **Consequências Negativas:** Detector `-race` do Go no Windows exige `CGO_ENABLED=1` (MinGW); throughput de escrita serializado pelo WAL.
- **Alternativas Consideradas:** `mattn/go-sqlite3` (exige CGO por plataforma) ou arquivos JSON soltos (sem atomicidade transacional).

---

## ADR-003 — Detecção Híbrida (`fsnotify` + Changes API) e Conflitos LWW + VCS
- **Status:** Aceito (com correções de integridade no Lote 2)
- **Contexto:** Clientes desktop atrás de NAT não recebem webhooks push diretos do Google Drive sem servidor intermediário, e o projeto adota arquitetura 100% local-first (`PRIVACY.md`).
- **Decisão:** Combinar observação local via `fsnotify` (debounce `1.2s`) com polling via Google Drive Changes API v3 (`PollIntervalSeconds`), resolvendo conflitos simultâneos via *Last-Write-Wins* preservando cópia `.conflict-*` e registrando commits/branches no VCS interno (`internal/syncer/`).
- **Consequências Positivas:** Zero servidor intermediário; histórico auditável em pastas Master com quórum de ≥3 votos na `main`.
- **Consequências Negativas:** Polling gera verificações globais na conta; LWW é sensível a *clock skew*; falhas latentes encontradas (`TryLock` descartando eventos, erro ignorado em `syncer.go:834,940` e ausência de check MD5 pós-download) exigem correção no Lote 2.
- **Alternativas Consideradas:** Servidor relay na nuvem para Google Drive Push Notifications (violaria a premissa zero-servidor).

---

## ADR-004 — Criptografia Local de Segredos e Endurecimento da API Local
- **Status:** Aceito / Em remediação (Lote 2)
- **Contexto:** Tokens OAuth, PAT GitHub e credenciais de conectores são cifrados em AES-256-GCM no SQLite, porém a auditoria detectou cadeia XSSI/CSRF/RCE (`/drivesync-bridge.js` sem auth, `?token=` em POST sem check de `Content-Type`, `Origin: null` no WS, `native_pc` executando `exec.Command(target)` arbitrário, `/api/vault/*` sem confinamento) e 3 cópias concorrentes de `loadOrCreateMasterKey()`.
- **Decisão:** Unificar o gerenciamento da chave mestra `.vault.key` (preparando integração futura com Keychain/DPAPI/Secret Service) e corrigir toda a cadeia `DT-01` no Lote 2.
- **Consequências Positivas:** Elimina risco de execução remota/acesso arbitrário via navegador; remove corrida de criação da `.vault.key`.
- **Consequências Negativas:** Exige coordenação entre `webui.go`, `server.go`, Electron `preload.ts` e clientes Python GTK3.
- **Alternativas Consideradas:** Manter bridge JavaScript pública sem proteção de origem (inaceitável por severidade Crítica).

---

## ADR-005 — Sincronização GitHub via `git` CLI com PAT em Memória
- **Status:** Aceito (em produção)
- **Contexto:** Projetos de código sincronizados com o GitHub precisam de fidelidade total ao comportamento padrão do Git sem gravar credenciais em texto puro em `.git/config` nem enviar segredos locais.
- **Decisão:** Acionar o binário `git` injetando o PAT exclusivamente em memória via variáveis `GIT_CONFIG_COUNT`/`GIT_CONFIG_VALUE_0` e adicionar `.env`, `.env.*`, `*.pem`, `*.key` e `.vault.key` no `.gitignore` (`apps/engine/internal/github/manager.go`).
- **Consequências Positivas:** Compatibilidade total com repositórios padrão; proteção efetiva contra vazamento de segredos e tokens em disco.
- **Consequências Negativas:** Requer `git` instalado no sistema operacional do usuário.
- **Alternativas Consideradas:** `go-git` puro em Go (maior peso e menor compatibilidade com configs/filtros locais).

---

## ADR-006 — Separação Arquitetural: DriveSync vs. IFCloud como Aplicativos Distintos
- **Status:** Aceito e Implementado
- **Contexto:** O aplicativo unificado passou a iniciar por padrão no modo simplificado **IFCloud** (jogos na nuvem, 3 abas, sem login Google Drive, LAN `0.0.0.0:47832` sem PIN), ofuscando o propósito original do **DriveSync** (Google Drive + GitHub + VCS) e gerando conflitos de UX, segurança e documentação.
- **Decisão:** Separar **DriveSync** (retornando ao padrão original Google Drive + GitHub via `cmd/drivesyncd` e `electron-builder.yml`) e **IFCloud** (aplicativo distinto via `cmd/ifcloudd` e `electron-builder.ifcloud.yml` voltado a jogos 100% na nuvem, NetStream, emuladores, perfis de saves e `IFCloud-USB-Kit`) em identidades, entrypoints e empacotamentos independentes.
- **Consequências Positivas:** UX clara para cada público; redução da superfície de ataque de rede no DriveSync; documentação e releases transparentes para cada app.
- **Consequências Negativas:** Demanda manutenção dupla nos arquivos de configuração de release (`release.yml`).
- **Alternativas Consideradas:** Manter flag interna `edition=ifcloud` no mesmo app padrão (rejeitada pelo mantenedor).

---

## ADR-007 — Camada Legada Arch Linux (`rclone`/`restic`/`systemd`) como Módulo Opcional
- **Status:** Aceito
- **Contexto:** O repositório preserva scripts Bash (`scripts/`) e timers `systemd/` anteriores ao daemon Go.
- **Decisão:** Manter como módulo legado opcional exclusivamente para Linux/Arch, desacoplando `test:legacy` da suíte multiplataforma padrão `npm test` (Lote 5).
- **Consequências Positivas:** Preserva compatibilidade com fluxos existentes no Arch Linux e Waybar sem quebrar pipelines Windows e macOS.
- **Consequências Negativas:** Não recebe novas funcionalidades nem cobertura multiplataforma.
- **Alternativas Consideradas:** Remover os scripts legados imediatamente (risco de quebra para usuários atuais de `systemd`/`waybar`).

---

## ADR-008 — Padronização Estrutural, Trava Estática Multiplataforma e Governança DX
- **Status:** Aceito e Implementado
- **Contexto:** O repositório acumulava inconsistências de formatação (`gofmt`), ausência de `.editorconfig`/`.gitattributes`, 41 variáveis de ambiente espalhadas sem registro completo em `.env.example` e ausência de verificação automatizada de links internos em `/docs`.
- **Decisão:** Adotar política conservadora de risco zero documentada em [`docs/standards/CODING_STANDARDS.md`](../standards/CODING_STANDARDS.md):
  1. Travar UTF-8, LF e indentação via `.editorconfig` e `.gitattributes` (checado em CI via `git ls-files --eol` no índice Git).
  2. Centralizar as chaves `Env*` e o sanitizador `RedactSecrets` em `apps/engine/internal/config/env.go`, sem alterar lógica de negócio nem o contrato de stdout `DRIVESYNCD_READY`.
  3. Unificar validações portáteis em `packaging/scripts/check-standards.mjs` (`npm run lint`, `npm run format:check`, `npm run check:docs`) e aplicá-las nos 3 SOs do `.github/workflows/ci.yml`.
  4. Manter `docs/` raiz preservado para o GitHub Pages, camada legada Linux nos caminhos originais e arquivos monolíticos sem cobertura unitária registrados em [`docs/testing/TECHNICAL_DEBT.md`](../testing/TECHNICAL_DEBT.md) para fatiamento apenas após testes de caracterização.
- **Consequências Positivas:** Zero regressão comportamental, verificação padronizada idêntica em Linux/Windows/macOS e prevenção de links quebrados e CRLF acidental.
- **Consequências Negativas:** Exige execução de `npm run build` / sincronia de `webui/dist` antes de rodar `npm run lint` (`go vet`).
- **Alternativas Consideradas:** Reorganizar fisicamente todas as pastas (`docs/`, `scripts/`) e fatiar arquivos monolíticos de uma vez (rejeitada pelo alto risco de quebrar GitHub Pages, scripts systemd e UI sem testes).
