# Especificação de Requisitos de Software (DRS / SRS) — DriveSync

**Versão de referência do código:** `0.8.1`  
**Metodologia:** Engenharia de Requisitos baseada em Ian Sommerville & Gerald Kotonya (*VORD, RF/RN, Taxonomia RNF, Casos de Uso, BDD e Rastreabilidade*).

---

## 1. Escopo e Decisões de Produto Consolidadas

1. **Separação DriveSync vs. IFCloud (`ADR-006`):** O **DriveSync** consolida-se no seu padrão original focado em **Google Drive + GitHub**, VCS colaborativo (branches, commits e Merge Requests) e Cofre E2E (`.dsvault`). O modo **IFCloud** (jogos 100% na nuvem, streaming Byte-Range/WebDAV, emuladores, perfis de saves e `IFCloud-USB-Kit`) passa a ser tratado como um **aplicativo distinto** (separação física planejada para o Lote 3).
2. **Provedores Secundários (`apps/engine/internal/services/manager.go`):** GitLab, S3/R2/MinIO, WebDAV, Dropbox, OneDrive e SFTP/LAN possuem **exclusivamente cadastro cifrado e teste de conectividade**, sem motor de sincronização automática de pastas.
3. **Requisitos Pendentes de Conexão ao Motor (Lote 3):** `.drivesyncignore` (`RF-006`) e controle de banda (`MaxUploadKbps`/`MaxDownloadKbps`, `RNF-002`) permanecem requisitos oficiais a conectar no `syncer`/cliente HTTP.
4. **Política de Segredos por Provedor (`RN-008`):** O sync GitHub bloqueia automaticamente `.env`, `.env.*`, `*.pem`, `*.key` e `.vault.key` no `.gitignore`. No Google Drive mantém-se a política atual (sem filtro automático desses padrões, respeitando `defaultIgnoredGlobs` e `.drivesyncignore` quando conectado).
5. **Rede LAN no App Separado IFCloud:** No aplicativo distinto IFCloud, o servidor `netstream` mantém o bind padrão em `0.0.0.0:47832` sem PIN por conveniência em redes locais/escolares, com risco documentado explicitamente em `PRIVACY.md` e `product-split.md`.
6. **Camada Legada Arch Linux (`scripts/`, `systemd/`, `config/`):** Mantida como módulo legado opcional (`rclone bisync` + `restic` + `systemd`), fora do núcleo multiplataforma Go.

---

## 2. Glossário de Domínio (Linguagem Ubíqua)

| Termo | Definição Precisa no Domínio | Origem no Código |
|---|---|---|
| **DriveSync** | Aplicativo principal de sincronização local-first focado em **Google Drive + GitHub**, com daemon Go (`drivesyncd`), VCS colaborativo, cofre `.dsvault` e interfaces Desktop (Electron) e Linux nativa (GTK3). | `apps/engine/cmd/drivesyncd/main.go` |
| **IFCloud** | Aplicativo distinto (a desacoplar fisicamente no Lote 3) voltado a streaming e execução de jogos/emuladores 100% na nuvem via `NetStream` + `PublicDriveClient`, UI de 3 abas (Jogos, Emuladores, Configurações) e sem login Google Drive. | `apps/desktop/src/App.tsx` |
| **Daemon (`drivesyncd`)** | Processo de fundo em Go (`127.0.0.1:<port>`) que concentra API HTTP JSON, WebSocket `/ws`, persistência SQLite, `FolderWatcher`, `Syncer`, `GitHub Manager` e Web UI embutida (`webui/dist`). | `apps/engine/cmd/drivesyncd/main.go`, `apps/engine/internal/api/webui.go` |
| **Pasta Sincronizada (`SyncFolderConfig`)** | Vínculo persistido em `sync_folders` entre um diretório local e uma pasta remota no Google Drive, com modo (`personal` ou `master`), direção e política de exclusão (`OnRemoteDelete`). | `apps/engine/internal/config/types.go`, `apps/engine/internal/db/schema.sql` |
| **Pasta Master (`FolderKindMaster`)** | Pasta compartilhada no Google Drive com filtro de remetentes (`blocked_sender`), presença de dispositivos e governança por branches e Merge Requests com quórum mínimo de 3 votos para `main`. | `apps/engine/internal/syncer/vcs.go` |
| **Pasta de Controle (`.drivesync/`)** | Subpasta/metadados na pasta sincronizada para coordenar presença de dispositivos, convites, definições de branches e votos de Merge Requests. | `PRIVACY.md`, `apps/engine/internal/syncer/vcs.go` |
| **Cópia de Conflito (`.conflict-*`)** | Arquivo preservado como `<stem>.conflict-<deviceTag>-<YYYYMMDD-HHMMSS>-<N><ext>` em modificações simultâneas local/remota; associado a branch `conflict/*`. | `apps/engine/internal/syncer/syncer.go` |
| **Trava Anti-Deleção em Massa** | Salvaguarda que aborta exclusões locais `mirror_trash` quando as remoções superam `15%` (`maxDeleteSafetyPercent`) em pastas com mais de 5 itens sincronizados e mais de 2 exclusões. | `apps/engine/internal/syncer/syncer.go` |
| **Cofre E2E (`.dsvault`)** | Formato local de criptografia autenticada por arquivo utilizando AES-256-GCM por chunk com AAD e derivação de chave PBKDF2-SHA256. | `apps/engine/internal/tools/vault.go` |
| **NetStream / Disco Virtual** | Servidor HTTP Byte-Range `206` + WebDAV RFC 4918 (porta `47832`) com cache L1 RAM / L2 disco e montagem somente leitura (`rclone mount` FUSE/WinFsp/macFUSE ou `mount_webdav`) pertencente ao domínio **IFCloud**. | `apps/engine/internal/netstream/server.go`, `cloud_play.go` |
| **Camada Legada Arch Linux** | Conjunto opcional de scripts Bash (`rclone bisync`, `restic`, `inotifywait`) e unidades `systemd` mantido para setups Arch/Waybar. | `scripts/run-bisync.sh`, `systemd/nuvem-bisync.timer` |

---

## 3. Mapeamento de Pontos de Vista (VORD)

### 3.1 Pontos de Vista Interativos (Humanos)
- **PV-01 — Usuário Final (DriveSync):** sincronizar pastas locais com Google Drive e GitHub, acompanhar progresso/histórico, gerenciar `.drivesyncignore`, usar cofre `.dsvault` e gerenciar dispositivos.
- **PV-02 — Colaborador de Pasta Master (VCS):** trabalhar em pastas compartilhadas com filtros de remetente, branches pessoais e votação de Merge Requests antes de integrar à `main`.
- **PV-03 — Jogador / Usuário IFCloud (App Distinto):** abrir jogos/mídia da nuvem sem login Google Drive ou via LAN/pendrive, alternar perfis de jogador e criar/restaurar snapshots de saves.
- **PV-04 — Operador / Mantenedor (Build, Release, Kit USB):** compilar motor Go + Electron para Linux/Windows/macOS, publicar releases no GitHub e gerar o `IFCloud-USB-Kit`.
- **PV-05 — Operador Linux Legado (Arch / systemd):** executar `rclone bisync` + `restic` via timers `systemd` e monitorar status no `waybar`.

### 3.2 Pontos de Vista Indiretos (Sistemas Externos e Restrições)
- **PV-06 — Google Drive API v3 & OAuth2** (`www.googleapis.com`, `oauth2.googleapis.com`) e páginas públicas (`embeddedfolderview` no contexto IFCloud).
- **PV-07 — GitHub REST API & `git` CLI** (`api.github.com` para sync GitHub e verificação de releases).
- **PV-08 — Provedores Secundários e Webhooks:** conectores de teste em `services/manager.go` e notificadores Discord/Slack/Telegram/Custom.
- **PV-09 — Ecossistema de SO, Filesystem e Emuladores:** `/dev/fuse` (Linux), `WinFsp` (Windows), `macFUSE`/`mount_webdav` (macOS), `rclone`, `gamemoderun`, `wine` e emuladores em whitelist (no contexto IFCloud).
- **PV-10 — Restrições de Hardware e Conformidade:** dispositivos de baixa RAM/eMMC até estações Gamer, modelo 100% local-first sem servidor intermediário (`PRIVACY.md`).

---

## 4. Requisitos Funcionais (RF)

| ID | Requisito de Usuário | Requisito de Sistema (Verificável) | Escopo |
|---|---|---|---|
| **RF-001** | Conectar e desconectar Conta Google localmente | O motor deve executar fluxo OAuth 2.0 loopback (`127.0.0.1:53682` ou efêmera), persistir tokens cifrados em AES-256-GCM no SQLite e suportar desconexão via `/api/auth/*`. | DriveSync |
| **RF-002** | Vincular pastas locais a pastas do Google Drive | O sistema deve criar, listar, pausar, retomar e remover vínculos em `sync_folders` (`personal` ou `master`), validando caminhos e recarregando o `FolderWatcher`. | DriveSync |
| **RF-003** | Sincronizar arquivos automaticamente e sob demanda | O motor deve detectar mudanças locais via `fsnotify` (debounce `1.2s`) + varredura rápida (`size`/`mtimeNs`) e remotas via Changes API v3 (`PollIntervalSeconds`, padrão `15s`, mín. `5s`), reconciliando com até 6 workers por pasta. | DriveSync |
| **RF-004** | Tratar conflitos de edição sem perder versões | Em alteração concorrente local e remota, o motor deve preservar o perdedor como `<stem>.conflict-<deviceTag>-<YYYYMMDD-HHMMSS>-<N><ext>` e registrar commit em branch `conflict/*`; **nunca** sobrescrever o remoto se o download da cópia de conflito falhar. | DriveSync |
| **RF-005** | Filtrar arquivos indesejados, grandes e remetentes | O motor deve ignorar padrões `defaultIgnoredGlobs`, bloquear arquivos `> 4 GiB` (`blocked_4gb`, respeitando limite específico de pasta quando configurado) e filtrar remetentes em pastas Master (`blocked_sender`). | DriveSync |
| **RF-006** | Aplicar regras de exclusão por pasta (`.drivesyncignore`) | O `syncer` e o `FolderWatcher` devem ler e aplicar padrões do arquivo `.drivesyncignore` da pasta vinculada. *(Status atual: editor existe em `tools.go`, integração no `syncer` planejada no Lote 3).* | DriveSync |
| **RF-007** | Versionamento colaborativo (VCS: Branches, Commits e MRs) | O motor deve detectar projetos de código, gerenciar branches pessoais, calcular conflitos MD5 entre branches e gerenciar Merge Requests com votação em SQLite + `.drivesync/`. | DriveSync |
| **RF-008** | Controlar presença de dispositivos e convites | O motor deve registrar heartbeats periódicos em `.drivesync/` e gerar/resolver códigos de convite para ingresso em pastas compartilhadas. | DriveSync |
| **RF-009** | Streaming HTTP Byte-Range `206` e WebDAV | O `netstream.Server` deve servir `/files/`, `/cloud/` e `/dav/` (RFC 4918) com suporte a `Range`, PIN opcional (`X-DriveSync-Pin`) e cache L1 RAM / L2 disco. | IFCloud |
| **RF-010** | Executar jogos 100% na nuvem via disco virtual e emuladores | O módulo `netstream` deve montar disco virtual read-only (`rclone mount` via FUSE/WinFsp/macFUSE ou `mount_webdav` no macOS), selecionar emuladores por extensão/pasta e iniciar o processo sem shell. | IFCloud |
| **RF-011** | Gerenciar biblioteca Gamer, perfis, saves e Kit USB | O sistema deve inicializar biblioteca Gamer, gerenciar perfis de jogador, criar/restaurar snapshots de saves (com backup prévio) e construir o `IFCloud-USB-Kit`. | IFCloud |
| **RF-012** | Operar modo simplificado IFCloud (3 abas, sem login) | No aplicativo distinto IFCloud, a interface deve apresentar Jogos, Emuladores e Configurações, indexar pasta pública via `PublicDriveClient` e não exigir OAuth Google. | IFCloud |
| **RF-013** | Sincronizar repositórios GitHub | O motor deve autenticar via PAT cifrado no SQLite, manter segredos protegidos no `.gitignore` e executar `git` CLI passando credencial somente via `GIT_CONFIG_*` em memória. | DriveSync |
| **RF-014** | Criptografar/descriptografar arquivos no Cofre `.dsvault` | O sistema deve cifrar e decifrar arquivos localmente com AES-256-GCM por chunk + AAD e chave PBKDF2-SHA256 via `/api/vault/{encrypt,decrypt}`, restrito a caminhos autorizados. | DriveSync |
| **RF-015** | Cadastrar e testar provedores externos e webhooks | O motor deve fornecer CRUD cifrado e teste de conectividade para GitLab, S3/R2/MinIO, WebDAV, Dropbox, OneDrive, SFTP/LAN e webhooks (Discord/Slack/Telegram/Custom). | DriveSync (Opcional) |
| **RF-016** | Notificar estado em tempo real e checar atualizações | O daemon deve emitir eventos `snapshot_dirty` via WS `/ws`, ajustar perfil de memória (`/api/memory/profile`), suportar modo Game-First e checar versões no GitHub Releases. | DriveSync / IFCloud |

---

## 5. Regras de Negócio (RN)

- **RN-001 (Trava anti-deleção em massa):** Com `OnRemoteDelete == mirror_trash`, se `activeSynced > 5`, `len(toTrash) > 2` e a proporção exceder `15%` (`maxDeleteSafetyPercent = 15`), o motor aborta exclusões em massa.
- **RN-002 (Limite padrão por arquivo):** Arquivos acima de `4 GiB` são bloqueados no sync padrão e registrados em `blocked_4gb` (salvo pastas explicitamente configuradas como biblioteca grande).
- **RN-003 (Quórum de Merge Request na `main`):** Em pastas `FolderKindMaster`, um MR com destino `main` exige no mínimo `MinMainMergeVotes` (`3`) votos de pessoas distintas; em pastas pessoais exige `1` voto; em `pair_merge` exige `>= 2` votos ou todos os membros combinados.
- **RN-004 (Autoria de MR):** Apenas o dono ou membro listado na branch de origem pode propor um MR a partir dela (`canUserEditBranch`).
- **RN-005 (Prioridade Game-First):** Durante sessões de streaming/jogo ativas, o `syncer` cede recursos via `waitForPriorityYield`.
- **RN-006 (Resolução de conflito LWW):** Vence o arquivo com timestamp de modificação mais recente (`rem.ModTime.UnixNano() >= loc.MtimeNs`), preservando o perdedor com sufixo `.conflict-*` e impedindo sobrescrita remota caso a preservação falhe.
- **RN-007 (Isolamento de saves por jogador):** Cada perfil possui diretório próprio de saves e gera backup automático (`backupSnapshotId`) antes de qualquer restauração.
- **RN-008 (Proteção de segredos Git vs. Drive):** O sync GitHub injeta `.env`, `.env.*`, `*.pem`, `*.key` e `.vault.key` no `.gitignore`; o sync Google Drive mantém o comportamento padrão sem bloqueio automático desses padrões.
- **RN-009 (Lista branca de emuladores sem shell):** Lançamentos aceitam apenas IDs em `knownEmulators`, rejeitam `target` iniciado por `-` ou contendo `\x00` e usam `exec.Command` sem shell, devendo confinar alvos locais a diretórios autorizados (`DT-01`).
- **RN-010 (Cache RAM-only para WebDAV/rclone):** Ao servir WebDAV para `rclone --vfs-cache-mode full`, o `BlockCache` usa `PutRAMOnly` para evitar dupla escrita em SSD/eMMC.

---

## 6. Requisitos Não Funcionais (RNF — Taxonomia de Sommerville)

| ID | Categoria / Subcategoria | Especificação Verificável | Status Atual no Código | Evidência Principal |
|---|---|---|---|---|
| **RNF-001** | Produto / Desempenho (RAM) | Adaptar `GOMEMLIMIT`, cache L1 RAM (`< 0.1 ms`) e flags `rclone` ao perfil de hardware; usar lazy loading na UI React. | **Atendido** | `netstream/hardware_profile.go`, `cache.go`, `App.tsx` |
| **RNF-002** | Produto / Desempenho (Banda) | Respeitar limites configurados de `MaxUploadKbps` e `MaxDownloadKbps` nas transferências do `syncer`. | **Ausente** *(alvo Lote 3)* | `config/types.go:468-469` |
| **RNF-003** | Produto / Confiabilidade | Retries com backoff exponencial + jitter, fila `pendingResync` quando lock estiver ocupado, retomada consistente e resiliência em erros de `fsnotify`. | **Parcial** *(alvo Lote 2)* | `drive/client.go`, `syncer.go:366-371`, `watcher.go` |
| **RNF-004** | Produto / Integridade | Verificação de MD5 pós-download antes de atualizar `sync_entries`, eliminação de TOCTOU em `uploadEntry` e bloqueio de sobrescrita em falha de preservação de conflito. | **Parcial** *(alvo Lote 2)* | `syncer.go:834,940,1144-1292` |
| **RNF-005** | Produto / Segurança API Local | Token obrigatório por padrão, bloqueio de XSSI em `/drivesync-bridge.js`, exigência de header + `Content-Type: application/json` em mutações, rejeição de `Origin: null` no `/ws` e confinamento de paths em `/api/vault/*` e `/api/stream/launch`. | **Ausente** *(alvo Lote 2)* | `webui.go:23-53`, `server.go:153-195`, `emulators.go:649-663`, `handlers_extended.go:652-700` |
| **RNF-006** | Produto / Gestão de Segredos | Unificação sem corrida de `.vault.key` (caminho futuro para Keychain/DPAPI/Secret Service), PBKDF2 forte em `.dsvault` e documentação clara de risco no bind LAN `0.0.0.0:47832` sem PIN do IFCloud. | **Parcial** *(alvo Lotes 1-2)* | `oauth.go:60-74`, `tools/vault.go:25`, `main.go:289-290` |
| **RNF-007** | Produto / Usabilidade | Separação limpa entre DriveSync (Google Drive + GitHub) e IFCloud (3 abas sem login), atualização em tempo real via `/ws` e paleta de comandos. | **Parcial** *(split no Lote 3)* | `App.tsx`, `main.go` |
| **RNF-008** | Produto / Portabilidade | Operação consistente em Linux, Windows e macOS, incluindo sanitização de nomes reservados/caracteres inválidos Windows, colisão case-insensitive, normalização Unicode NFC/NFD e montagem virtual por SO. | **Parcial** *(análise estática; matriz CI no Lote 5)* | `config/filters.go`, `paths.go`, `cloud_play.go` |
| **RNF-009** | Organizacional / Modularidade | Remover duplicação de código criptográfico (`loadOrCreateMasterKey`) e isolar fronteira DriveSync vs. IFCloud. | **Parcial** *(Lotes 2-3)* | `oauth.go`, `services/manager.go`, `github/manager.go` |
| **RNF-010** | Organizacional / Observabilidade | Registrar erros de `fsnotify` (`ENOSPC`), falhas de conflito e eventos em `activity_logs` sem expor segredos. | **Parcial** *(Lote 2)* | `watcher.go:85,159-163`, `syncer.go` |
| **RNF-011** | Organizacional / Empacotamento | Pipeline de build reprodutível gerando instaladores Linux/Windows/macOS e `IFCloud-USB-Kit.zip` com `webui/dist` embutido. | **Atendido** | `.github/workflows/release.yml`, `packaging/scripts/` |
| **RNF-012** | Organizacional / Verificação CI | Matriz automatizada rodando testes unitários/integração e portabilidade em `ubuntu-latest`, `windows-latest` e `macos-latest`. | **Parcial** *(alvo Lote 5)* | `.github/workflows/ci.yml`, `package.json` |
| **RNF-013** | Externo / Cotas de API | Respeitar `Retry-After` em HTTP `429`, evitar cortes silenciosos em `HasChanges` e tratar falhas transitórias. | **Parcial** | `drive/client.go:233-319,1469`, `drive/public.go` |
| **RNF-014** | Externo / Interoperabilidade | Compatibilidade com HTTP Byte-Range `206`, WebDAV RFC 4918 (`rclone`, `gio`, `mount_webdav`) e SQLite WAL puro-Go sem CGO. | **Atendido** | `netstream/server.go`, `db/store.go`, `go.mod` |
| **RNF-015** | Externo / Privacidade e LGPD | `PRIVACY.md` fiel a todos os fluxos de dados (Google Drive, GitHub, webhooks, releases GitHub, rede LAN IFCloud), zero telemetria e proteção contra vazamento acidental. | **Atendido neste Lote 1** | `PRIVACY.md` |

---

## 7. Casos de Uso Principais (`UC-001` a `UC-006`)

- **`UC-001` — Autenticar Conta Google e Conectar Pasta (DriveSync):** `PV-01` -> `/api/auth/google/start` -> loopback OAuth `127.0.0.1:53682` -> tokens cifrados em SQLite -> vínculo `sync_folders` -> reload `FolderWatcher` -> sync inicial.
- **`UC-002` — Sincronização Bidirecional com Resolução de Conflitos (DriveSync):** gatilho (`fsnotify` 1.2s / polling / manual) -> lock da pasta -> `ListTree` + `scanLocalFolderFor` -> reconciliação com filtros e trava `15%` -> resolução LWW com cópia `.conflict-*` (sem sobrescrever se download falhar) -> validação MD5 -> `sync_entries` + `activity_logs` + WS `snapshot_dirty`.
- **`UC-003` — Propor e Votar Merge Request em Pasta Master (DriveSync VCS):** `PV-02` -> `CreateMergeRequest` -> valida `canUserEditBranch`, `detectBranchConflicts` (MD5) e quórum `RN-003` (`>=3` votos na `main`) -> persiste em SQLite e `.drivesync/` -> votação via `voteFileName`.
- **`UC-004` — Reproduzir Jogo/Mídia 100% na Nuvem (IFCloud separado):** `PV-03` -> índice `PublicDriveClient` -> `EnsureCloudMount` (`rclone mount` ou `mount_webdav`) -> `SelectBestEmulatorForPath` + diretório de saves do perfil ativo (`RN-007`) -> `LaunchEmulatorWithSaveDir` -> leitura sob demanda via `BlockCache` (`PutRAMOnly`).
- **`UC-005` — Criptografar/Descriptografar no Cofre E2E `.dsvault` (DriveSync):** `PV-01` -> `POST /api/vault/{encrypt,decrypt}` -> validação de confinamento de caminho -> PBKDF2-SHA256 + AES-256-GCM por chunk com AAD.
- **`UC-006` — Sincronizar Repositório GitHub (DriveSync):** `PV-01` -> configura PAT cifrado -> `.gitignore` protegido (`RN-008`) -> `git` CLI com credencial apenas em memória (`GIT_CONFIG_*`).

---

## 8. Critérios de Aceitação em BDD

```gherkin
Funcionalidade: Confiabilidade, Segurança e Portabilidade do DriveSync

  Cenário: BDD-01 — Conflito com falha de rede ao preservar cópia remota
    Dado que "relatorio.docx" foi modificado localmente (t=10:05) e remotamente (t=10:02)
    Quando o motor resolve o conflito com vitória local
      E o download da versão remota para "relatorio.conflict-*.docx" falha por timeout
    Então o motor NÃO deve sobrescrever o arquivo remoto
      E deve registrar erro explícito no activity_logs
      E deve tentar novamente no próximo ciclo sem perda de dados.

  Cenário: BDD-02 — Queda de conexão durante download e validação MD5
    Dado um arquivo remoto "video.mp4" de 50 MiB com md5Checksum conhecido
    Quando ocorre queda de conexão no meio da gravação de "video.mp4.drivesync.part"
    Então o arquivo parcial ".drivesync.part" deve ser descartado sem substituir "video.mp4"
      E ao concluir o download completo, sync_entries só é atualizado se o MD5 local bater com o remoto.

  Cenário: BDD-03 — Trava anti-deleção em massa (> 15%)
    Dado uma pasta com OnRemoteDelete="mirror_trash" e 20 arquivos ativos em sync_entries
    Quando 5 arquivos (25%) desaparecem no remoto em um único ciclo
    Então o motor deve abortar a exclusão em massa, preservar os 5 arquivos locais e notificar a UI.

  Cenário: BDD-04 — Aplicação de .drivesyncignore e proteção GitHub
    Dado uma pasta vinculada ao Drive contendo ".drivesyncignore" com "temp/**"
    Quando o FolderWatcher e o SyncFolder varrem a pasta local
    Então nenhum arquivo correspondente a "temp/**" deve ser enviado ao Google Drive.

  Cenário: BDD-05 — Bloqueio de XSSI, CSRF, Origin null e execução arbitrária
    Dado que drivesyncd está ativo em 127.0.0.1
    Quando uma página externa requisita "/drivesync-bridge.js" ou envia POST cross-origin com "Content-Type: text/plain"
    Então o token não deve ser exposto a origens externas
      E mutações sem header de autenticação + "Content-Type: application/json" devem retornar 401/403/415
      E "/ws" deve rejeitar Origin "null"
      E "/api/vault/*" e "/api/stream/launch" devem rejeitar caminhos fora de diretórios autorizados.

  Cenário: BDD-06 — Portabilidade Multiplataforma (Windows, macOS, Linux)
    Dado nomes com caracteres proibidos no Windows ("a:b?.txt", "CON.txt") ou composição Unicode NFD ("cafe\u0301.txt")
    Quando a validação multiplataforma processa esses caminhos
    Então nomes inválidos/reservados Windows devem ser rejeitados/sanitizados antes da escrita em disco
      E variantes NFC/NFD equivalentes devem ser normalizadas de forma consistente.
```

---

## 9. Matriz de Rastreabilidade

| ID | Módulo / Arquivo | Cenário BDD | Status Atual | Verificação |
|---|---|---|---|---|
| `RF-001` | `apps/engine/internal/drive/oauth.go`, `internal/config/env.go` | — | Atendido | `oauth_test.go` + Mock HTTP |
| `RF-002` | `apps/engine/internal/api/server.go`, `apps/engine/internal/db/store.go` | `BDD-04` | Atendido | Integração SQLite WAL (`store_test.go`) + API |
| `RF-003` | `apps/engine/internal/syncer/syncer.go`, `apps/engine/internal/watcher/watcher.go` | `BDD-02` | Atendido | Fake Drive + `-race` + `watcher_test.go` |
| `RF-004` / `RN-006` | `apps/engine/internal/syncer/syncer.go` | `BDD-01` | Atendido | `integrity_ignore_test.go` (fault injection conflito) |
| `RF-005` / `RN-001` / `RN-002` | `apps/engine/internal/config/filters.go`, `apps/engine/internal/syncer/syncer.go` | `BDD-03` | Atendido | Unitário + Syncer + `validators.test.ts` |
| `RF-006` | `apps/engine/internal/config/filters.go`, `internal/syncer/syncer.go`, `internal/watcher/watcher.go` | `BDD-04` | Atendido | `integrity_ignore_test.go` (`.drivesyncignore`) |
| `RF-007` / `RN-003` / `RN-004` | `apps/engine/internal/syncer/vcs.go` | — | Atendido | `syncer_test.go` + `vcs_security_test.go` + SQLite |
| `RF-008` | `apps/engine/internal/presence/presence.go` | — | Atendido | Mock `ControlSubStore` em `syncer_test.go` |
| `RF-009`..`RF-012` | `apps/engine/cmd/ifcloudd/main.go`, `internal/netstream/*`, `internal/gamer/*` | `BDD-06` | Atendido *(app separado IFCloud)* | Estática + Mock + CI 3 SOs (`gamer_test.go`, `netstream_test.go`) |
| `RF-013` / `RN-008` | `apps/engine/internal/github/manager.go` | — | Atendido | Git bare temp + `manager_test.go` |
| `RF-014` | `apps/engine/internal/tools/vault.go`, `apps/engine/internal/api/handlers_extended.go` | `BDD-05` | Atendido | `tools_test.go` + `security_test.go` |
| `RF-015` | `apps/engine/internal/services/manager.go` | — | Atendido (cadastro/teste) | `services_test.go` (`httptest` mock) |
| `RNF-002` | `apps/engine/internal/drive/throttle.go`, `drive/client.go`, `syncer/syncer.go` | — | Atendido | `throttle_test.go` (vazão) |
| `RNF-003` / `RNF-004` | `apps/engine/internal/drive/client.go`, `apps/engine/internal/syncer/syncer.go` | `BDD-01`, `BDD-02` | Atendido | Fault injection + MD5 pós-download |
| `RNF-005` / `RNF-006` | `apps/engine/internal/api/{webui,server}.go`, `config/masterkey.go`, `netstream/emulators.go` | `BDD-05` | Atendido | `security_test.go` + `netstream_test.go` |
| `RNF-008` / `RNF-012` | `config/{paths,filters,env}.go`, `packaging/scripts/check-standards.mjs`, `.github/workflows/ci.yml` | `BDD-06` | Atendido *(CI 3 SOs)* | `portability_test.go` + Matriz CI (`ubuntu`, `windows`, `macos`) |
| `RNF-015` | `PRIVACY.md`, `apps/engine/internal/config/env.go` | — | Atendido | Revisão documental + `env_test.go` (`RedactSecrets`) |
