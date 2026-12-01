# Estratégia de QA e Portabilidade Multiplataforma (Linux, Windows e macOS)

Este documento registra a auditoria da suíte de testes existente e a estratégia em **3 camadas** para validar **DriveSync** e **IFCloud** em **Linux, Windows e macOS**.

> **Regra de Honestidade Multiplataforma:** Toda evidência referente a Windows e macOS nesta base separa explicitamente:
> - **(a) Validado por análise estática**;
> - **(b) Validado localmente via simulação/mock (em Linux)**;
> - **(c) Pendente de validação real em runner nativo (CI/CD)**.

---

## 1. Inventário e Lacunas da Suíte Atual (Snapshot Baseline)

| Camada | Escopo Atual | O que Cobre | Principais Lacunas |
|---|---|---|---|
| **Motor Go (`apps/engine`)** | 13 arquivos `*_test.go` (64 `func Test*`) | Filtros básicos, retry Drive mock, OAuth PKCE/INI, streaming 206/WebDAV, path traversal básico, conectores HTTP mock, cofre `.dsvault` | 0 testes em `cmd/drivesyncd`, `internal/db`, `internal/watcher`, `internal/presence`, `internal/legacy`; falta `go test -race`; faltam testes de `DT-01` (XSSI/CSRF/RCE), `DT-02` (erro em cópia de conflito) e `DT-06` (MD5 pós-download) |
| **Shared (`packages/shared`)** | `validators.test.ts` (10 `it()`) | Limites 4/32 GiB, formatação, remetentes, códigos DS1, SemVer e parser de releases | Contém teste legado de Android removido (`computeAndroidVersionCode`, URIs SAF); sem testes de nomes inválidos Windows/macOS |
| **Desktop (`apps/desktop`)** | `App.test.tsx` (6 `it()`) | Renderização React com `DaemonClient` mockado | 0 testes em `electron/main.ts`, `electron/preload.ts` e `src/api/daemonClient.ts` |
| **UI Nativa Linux (`apps/native-linux`)** | 0 testes | — | `daemon_client.py`, UI GTK3 e bandeja C sem suíte automatizada |
| **Legado Arch (`tests/validate-sync.sh`)** | 1 suíte Bash | `rclone bisync` + `restic` em sandbox `/tmp` | Exclusiva de Linux e acoplada ao `npm test` raiz (`package.json`), quebrando execução multiplataforma |

---

## 2. Auditoria Estática de Portabilidade por Sistema Operacional

| SO | Área / Arquivo | Risco Técnico Mapeado | Estado de Evidência |
|---|---|---|---|
| **Windows** | `internal/config/filters.go` | `IsSafeRemoteSegment` não bloqueia `< > : " \| ? *`, nomes reservados (`CON`, `PRN`, `NUL`, `COM1..9`, `LPT1..9`), ponto/espaço final nem `MAX_PATH` (`> 260`) | **(a)** Estática / **(c)** Pendente CI Windows |
| **Windows** | `internal/drive/client.go`, `internal/syncer/syncer.go` | `os.Rename` sobre arquivo aberto por outro programa falha com *sharing violation* no NTFS sem retry/fallback | **(a)** Estática / **(c)** Pendente CI Windows |
| **Windows** | `internal/config/paths.go`, `internal/db/store.go` | Permissões POSIX `0700`/`0600` não aplicam ACLs NTFS em `drivesync.db` e `.vault.key` | **(a)** Estática / **(c)** Pendente CI Windows |
| **Windows** | `internal/netstream/sysmem_windows.go`, `gpu_probe.go` | `GlobalMemoryStatusEx` usa `unsafe.Pointer`; `gpu_probe.go` invoca `powershell -NoProfile` com timeout de `3s` (risco de timeout em cold start) | **(a)** Estática / **(c)** Pendente CI Windows |
| **Windows** | `internal/netstream/cloud_play.go`, `emulators.go` | WinFsp exige ausência prévia do diretório de mount; `native_pc` executa `exec.Command(target)` sem confinamento (`DT-01`) | **(a)** Estática / **(c)** Pendente CI Windows |
| **Win + macOS** | `internal/syncer/syncer.go` | Colisão de nomes que diferem apenas por caixa (`Docs.txt` vs `docs.txt`) em NTFS e APFS case-insensitive | **(a)** Estática / **(c)** Pendente CI Win/macOS |
| **macOS** | `internal/syncer/syncer.go` | Normalização Unicode NFD no APFS/HFS+ vs. NFC no Drive/Linux pode causar reupload/duplicação em nomes acentuados | **(a)** Estática / **(c)** Pendente CI macOS |
| **macOS** | `internal/netstream/gpu_probe.go`, `emulators.go`, `cloud_play.go` | `machdep.cpu.features` ausente em Apple Silicon (`arm64`); busca `.app/Contents/MacOS/<bin>`; `mount_webdav` só ativa com `pin == ""` | **(a)** Estática / **(c)** Pendente CI macOS |
| **Linux** | `internal/watcher/watcher.go`, `cloud_play.go` | Erros em `fw.Add` e `fw.Errors` (`ENOSPC` de `inotify`) descartados silenciosamente; `rclone mount` exige `/dev/fuse` e AppImages exigem `libfuse2` | **(a)** Estática / **(b)** Simulável em Linux |

---

## 3. Estratégia de Validação em 3 Camadas

### Camada 1 — Simulação e Verificação Estática Local (Linux)
- **Cross-compile e `go vet` para os 4 targets** (`linux/amd64`, `windows/amd64`, `darwin/amd64`, `darwin/arm64`) após preparar `webui/dist`.
- **Testes *table-driven* de portabilidade** independentes do SO hospedeiro: nomes proibidos/reservados Windows, colisões case-insensitive e normalização Unicode NFC/NFD — valida regras de código (**camada b**), sem substituir testes em NTFS/APFS reais (**camada c**).
- **Detector de corridas e segurança HTTP:** `go test -race -count=1 ./...` e suíte `httptest` cobrindo XSSI, CSRF, `Origin: null` e confinamento de paths.

### Camada 2 — Mocks Determinísticos com Injeção de Falhas (Zero Rede / Zero Segredos)
- **Fake Google Drive API v3 (`httptest`):** simular HTTP `429` (`Retry-After`), `500/503`, `io.ErrUnexpectedEOF` no meio de downloads (limpeza de `.drivesync.part`), divergência MD5 pós-download, falha no download da cópia `.conflict-*` e gatilho da trava `>15%`.
- **Git bare local (`t.TempDir()`):** validar clone/push/pull e proteção de `.env`/`*.key` sem tocar no GitHub real.
- **SQLite WAL & `fsnotify`:** testar migrações concorrentes, fila `pendingResync` e propagação de erros do watcher.

### Camada 3 — Runners Nativos de CI/CD (GitHub Actions Matriz — Implementada no Lote 5)
- `npm run test:cross-platform` foi separado de `npm run test:legacy` (`package.json`) para rodar de forma portátil em Linux, Windows e macOS.
- `.github/workflows/ci.yml` agora executa:
  - **`test-matrix`** em `ubuntu-latest`, `windows-latest` e `macos-latest` (`fail-fast: false`), incluindo build `webui/dist`, `typecheck`, `test:shared`, `test:desktop`, `go vet`, `go test -race` (`ubuntu`/`macos`), `go test -count=1` (`windows`) e smoke check `--version` de `drivesyncd` e `ifcloudd`.
  - **`linux-legacy-and-cross-compile`** em `ubuntu-latest`, cobrindo `test:legacy`, `py_compile apps/native-linux/*.py` e cross-compile dos 4 targets em `packaging/scripts/build-engine.sh all`.
- **Estado atual:** validado localmente em Linux e por análise estática; execução real nos runners `windows-latest` e `macos-latest` aguarda o próximo push/PR para o GitHub Actions.
- **Limitação explícita do CI padrão:** drivers `WinFsp`/`macFUSE` e GPUs dedicadas não acompanham runners padrão do GitHub Actions; montagem virtual completa no app IFCloud permanece dependente de VM/máquina física ou instalação dedicada de driver.

---

## 4. Plano Priorizado de Testes (Execução no Lote 4 e Lote 5)

- **P0 (Crítico):** `internal/api/security_test.go` (`DT-01`, `RNF-005`), testes de conflito LWW sem sobrescrita + MD5 + `-race` em `syncer_test.go` (`DT-02`, `DT-06`), matriz `.github/workflows/ci.yml` + `test:cross-platform`.
- **P1 (Alto):** `internal/config/portability_test.go` (regras Windows/NFC-NFD/case), `internal/db/store_test.go`, `internal/watcher/watcher_test.go`, testes de `.drivesyncignore` e controle de banda.
- **P2 (Médio):** testes integrados com repo git bare em `github/manager_test.go`, testes nativos `os_native_test.go` em `netstream`, ajuste dos testes React para separação DriveSync vs. IFCloud e testes unitários de `apps/native-linux/daemon_client.py`.
