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

### Camada 3 — Runners Nativos de CI/CD (GitHub Actions Matriz — Implementada)
- `npm run test:cross-platform` foi separado de `npm run test:legacy` (`package.json`) para rodar de forma portátil em Linux, Windows e macOS.
- `.github/workflows/ci.yml` executa:
  - **`test-matrix`** em `ubuntu-latest`, `windows-latest` e `macos-latest` (`fail-fast: false`), incluindo `npm run version:check`, build `webui/dist`, `npm run lint` (`check-standards.mjs` cobrindo `gofmt`, EOL LF no índice Git, links `/docs` e `go vet`), `typecheck`, `test:shared`, `test:desktop`, `go test -race` (`ubuntu`/`macos`), `go test -count=1` (`windows`) e smoke check `--version` de `drivesyncd` e `ifcloudd`.
  - **`linux-legacy-and-cross-compile`** em `ubuntu-latest`, cobrindo `test:legacy`, `py_compile apps/native-linux/*.py` e cross-compile dos 4 targets em `packaging/scripts/build-engine.sh all`.
- **Estado atual:** validado nos 3 sistemas operacionais da matriz no GitHub Actions (`ubuntu-latest`, `windows-latest` e `macos-latest` aprovados) após as correções de portabilidade em `internal/gamer/usbkit.go` e `internal/netstream/emulators.go`.
- **Limitação explícita do CI padrão:** drivers `WinFsp`/`macFUSE` e GPUs dedicadas não acompanham runners padrão do GitHub Actions; montagem virtual completa no app IFCloud permanece dependente de VM/máquina física ou instalação dedicada de driver.

---

## 4. Suítes Implementadas e Dívida Técnica Residual

- **P0 (Crítico — Entregue):** `internal/api/security_test.go`, testes de conflito LWW sem sobrescrita + MD5 + `-race` em `integrity_ignore_test.go`, matriz `.github/workflows/ci.yml` + `test:cross-platform` + `npm run lint`, redação automática em `config.LogPrintf`/`LogFatalf`.
- **P1 (Alto — Entregue):** `internal/config/portability_test.go` (regras Windows/NFC-NFD/case), `internal/config/env_test.go` (`GetEnvTrimmed`/`RedactSecrets`), `internal/db/store_test.go`, `internal/watcher/watcher_test.go`, `internal/drive/throttle_test.go`.
- **P2 (Médio — Entregue no Motor Go):** cobertura fechada em **100% dos 14 pacotes `internal/*`** com adição de `daemon/run_test.go`, `legacy/waybar_test.go` e `presence/presence_test.go` rodando sob `-race`.
- **Dívida Técnica Residual:** arquivos monolíticos sem testes de caracterização completos, execução de `test_native_client.py` em Xvfb no CI e adoção futura de `log/slog`/linters opcionais estão documentados em [`TECHNICAL_DEBT.md`](TECHNICAL_DEBT.md).
