# Registro de Dívida Técnica e Refatorações Futuras (Fora do Escopo de Padronização)

Este documento lista itens estruturais e funcionais identificados durante a auditoria e padronização do repositório, mas mantidos **intactos por critério de risco zero** (ausência de suíte automatizada suficiente ou alto risco de regressão sem mudança de comportamento).

---

## 1. Arquivos Monolíticos `[RISCO ALTO — SEM TESTE]`

Os arquivos abaixo excedem 1.000 linhas e concentram múltiplas responsabilidades, porém **não devem ser fatiados** antes da criação de testes de caracterização dedicados:

| Arquivo | Linhas | Risco Atual | Pré-requisito para Refatoração |
|---|---|---|---|
| `apps/native-linux/panels_extended.py` | ~4.386 | Sem cobertura unitária de eventos/callbacks GTK3 em CI (`Xvfb`) | Criar suíte com mocks GTK3 ou `xvfb-run` cobrindo abas críticas |
| `apps/native-linux/drivesync_ui.py` | ~2.731 | Ciclo de janela principal e bandeja sem testes automatizados | Extrair lógica pura testável e adicionar testes de caracterização |
| `apps/desktop/electron/main.ts` | ~1.281 | Ciclo de vida Electron, IPC, auto-update e spawn do daemon sem testes unitários | Criar testes para resolução de binário/portas/IPC antes de modularizar |
| `apps/engine/internal/daemon/run.go` | ~474 | Orquestra flags, perfil hardware, SQLite e stream LAN *(coberto parcialmente por `run_test.go` em estado/tokens; loop `Run()` completo sem teste E2E)* | Cobrir parsing de flags/perfis e inicialização em teste unitário antes de fatiar `Run()` |
| `apps/engine/internal/api/server.go` e `handlers_extended.go` | ~2.231 / ~1.349 | Múltiplos grupos de rotas REST no mesmo pacote sem subroteadores por domínio | Garantir matriz de contrato para 100% das rotas antes de dividir por domínio |
| `apps/engine/internal/netstream/server.go` | ~2.026 | Mistura servidor HTTP Range, WebDAV e estado de streaming | Ampliar cobertura WebDAV/concorrência antes de extrair handlers |

---

## 2. Melhorias de Ferramental e DX Pendentes

1. **Migração opcional de `log.Printf` para `log/slog` estruturado:**
   - O mascaramento automático de segredos (`config.RedactSecrets`) já foi ativado nos logs operacionais de `daemon/run.go` e `watcher/watcher.go` via `config.LogPrintf` / `config.LogFatalf` (preservando `DRIVESYNCD_READY port=%d` em `stdout`).
   - Como evolução futura, migrar para `log/slog` JSON mantendo o mesmo filtro `RedactSecrets`.
2. **Linters avançados opcionais (ESLint / golangci-lint / Ruff):**
   - Atualmente a trava universal sem dependências extras usa `tsc --noEmit --strict`, `gofmt`, `go vet`, `git ls-files --eol` e `check-standards.mjs --docs`.
   - Avaliar inclusão de `eslint`, `golangci-lint` e `ruff` em fase posterior garantindo execução reproduzível no CI de Linux, Windows e macOS.
3. **Execução de `apps/native-linux/test_native_client.py` no CI Linux:**
   - Hoje o workflow `.github/workflows/ci.yml` executa `python3 -m py_compile apps/native-linux/*.py`; a suíte `unittest` (`test_native_client.py`) exige `python3-gi` + `gir1.2-gtk-3.0` (e `xvfb-run` se abrir display) no runner Ubuntu.
4. **Script dedicado para build de `docs/assets/scene3d.js`:**
   - Formalizar em `package.json` um script de rebuild explícito a partir de `docs/src/scene3d.js` (atualmente documentado apenas em comentário).
5. **Empacotamento `pack:*` totalmente independente de `bash` no Windows:**
   - Hoje os scripts `pack:*` e `build:engine` em `package.json` invocam `bash packaging/scripts/build-engine.sh`. Portar `build-engine.sh` para Node (`packaging/scripts/build-engine.mjs`) permitirá gerar instaladores localmente no PowerShell/CMD sem Git Bash/WSL.
