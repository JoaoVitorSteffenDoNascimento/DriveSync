# AGENTS.md — Governança de Engenharia do Monorepo DriveSync

Este arquivo define as regras permanentes para agentes de código e mantenedores que atuam neste repositório.

---

## 1. Fronteira de Produtos (Obrigatório)
- **DriveSync** é o produto principal focado em **Google Drive + GitHub**, VCS colaborativo (branches, commits, Merge Requests com quórum ≥3 votos em pastas Master) e Cofre E2E (`.dsvault`).
- **IFCloud** é um **aplicativo distinto** (jogos/streaming 100% na nuvem, NetStream, emuladores, perfis de saves e `IFCloud-USB-Kit`), conforme [docs/architecture/ADRs.md](docs/architecture/ADRs.md) (`ADR-006`) e [docs/architecture/product-split.md](docs/architecture/product-split.md).
- **Provedores externos** em `apps/engine/internal/services/manager.go` (GitLab, S3/R2/MinIO, WebDAV, Dropbox, OneDrive, SFTP/LAN) são **apenas cadastro cifrado e teste de conectividade** — nunca os documente como sincronização automática ativa enquanto não houver motor implementado.
- **Camada legada Arch Linux** (`scripts/`, `systemd/`, `config/`) é módulo opcional somente para Linux.
- **`apps/mobile` foi removido** do monorepo e não deve ser referenciado como ativo.

---

## 2. Ordem Obrigatória de Build e Comandos de Verificação

> **Atenção:** `apps/engine/internal/api/webui.go` usa `//go:embed all:webui/dist`. Sempre compile `@drivesync/shared` e `@drivesync/desktop` (ou sincronize `webui/dist` via `packaging/scripts/build-engine.sh`) **antes** de compilar ou testar o motor Go.

```bash
# Verificar consistência de versão em todo o monorepo
npm run version:check

# Compilar pacote compartilhado e frontend web (necessário antes do build/teste Go)
npm run build

# Typecheck TypeScript
npm run typecheck

# Verificação completa de padrões (versão + typecheck + gofmt + EOL LF + links docs + go vet)
npm run lint

# Testes TypeScript (shared + desktop)
npm run test:shared && npm run test:desktop

# Análise estática e testes Go com detector de corridas (Linux/macOS)
cd apps/engine && go vet ./... && go test -race -count=1 ./...

# Suíte completa raiz (inclui test:legacy rclone/restic no Linux)
npm test
```

---

## 3. Regras Invioláveis de Segurança e Integridade
1. **Nunca** exponha segredos, tokens OAuth, PAT GitHub, `.env`, `.vault.key` ou arquivos `.dsvault` em logs, código, testes ou documentação.
2. **Proteção da API local (`apps/engine/internal/api/`):**
   - Não vazar o token da sessão em scripts não autenticados (`/drivesync-bridge.js` sem validação de origem).
   - Mutações devem exigir autenticação por header e `Content-Type: application/json` (anti-CSRF).
   - WebSocket `/ws` deve rejeitar `Origin: "null"` e origens não locais.
   - Endpoints que manipulam filesystem ou lançam binários (`/api/vault/*`, `/api/stream/launch`) devem validar confinamento de caminhos.
3. **Integridade do Sync (`apps/engine/internal/syncer/`):**
   - Nunca sobrescrever arquivo remoto/local em conflito se a preservação da cópia `.conflict-*` falhar.
   - Validar `md5Checksum` após download completo antes de atualizar `sync_entries`.
   - Preservar a trava anti-deleção em massa (`maxDeleteSafetyPercent = 15`) e o teto padrão `4 GiB`.
4. **Proteção de GitHub Pages:** **não** sobrescrever os arquivos da landing page na raiz de `docs/` (`docs/index.html`, `docs/app.js`, `docs/styles.css`, `docs/privacy.html`, `docs/terms.html`, `docs/404.html`, `docs/.nojekyll`) sem solicitação explícita.

---

## 4. Regra de Honestidade Multiplataforma e Padronização
Ao relatar resultados de portabilidade para **Linux, Windows e macOS**, separe sempre em:
- **(a)** Validado por análise estática;
- **(b)** Validado localmente via simulação/mock;
- **(c)** Validado/Pendente em runner nativo de CI/CD.

Padrões obrigatórios de estrutura e estilo (ver [docs/standards/CODING_STANDARDS.md](docs/standards/CODING_STANDARDS.md)):
1. Executar `npm run lint` e `npm run format:check` antes de finalizar alterações; manter UTF-8 e `LF` conforme `.editorconfig` e `.gitattributes`.
2. Centralizar novas variáveis de ambiente Go em `apps/engine/internal/config/env.go` (`config.Env*`) e documentá-las em `.env.example`; sanitizar segredos em logs com `config.RedactSecrets` sem alterar `DRIVESYNCD_READY port=%d` em `stdout`.
3. Nunca renomear arquivos mudando apenas maiúsculas/minúsculas em 1 passo (`git mv A a.tmp && git mv a.tmp a`) para não corromper índices Git em Windows e macOS.
4. Nunca fatiar arquivos monolíticos sem testes de caracterização nem remover arquivos sem comprovar zero referências globais; consultar a lista residual em [docs/testing/TECHNICAL_DEBT.md](docs/testing/TECHNICAL_DEBT.md).

---

## 5. Subagentes Especializados do Repositório
- Auditoria de Segurança (somente leitura): [docs/agents/specs/sync-security-auditor.md](docs/agents/specs/sync-security-auditor.md)
- QA & Portabilidade Multiplataforma: [docs/agents/specs/multiplatform-qa-agent.md](docs/agents/specs/multiplatform-qa-agent.md)
- Manutenção do Motor Go & Contratos: [docs/agents/specs/sync-core-maintainer.md](docs/agents/specs/sync-core-maintainer.md)
- Governança Documental: [docs/agents/specs/docs-contract-keeper.md](docs/agents/specs/docs-contract-keeper.md)
- Arquitetura Agêntica e Evals: [docs/agents/AGENT_ARCHITECTURE.md](docs/agents/AGENT_ARCHITECTURE.md)
