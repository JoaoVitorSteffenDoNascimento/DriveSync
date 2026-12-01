<div align="center">
  <img src="assets/logo.png" width="76" alt="DriveSync Logo" />
  <h1>Central de Documentação — DriveSync</h1>
  <p>Índice técnico de requisitos, arquitetura C4, decisões (ADRs), padrões DX, QA multiplataforma e governança de agentes.</p>
  <p>
    <a href="#requisitos-e-produto">Requisitos</a> •
    <a href="#arquitetura-e-decisões">Arquitetura</a> •
    <a href="#padrões-dx-e-qualidade">Padrões DX &amp; QA</a> •
    <a href="#governança-de-agentes">Agentes</a> •
    <a href="#árvore-de-documentação">Estrutura</a>
  </p>
</div>

> [!NOTE]
> A raiz de `docs/` também hospeda os arquivos estáticos do site público via GitHub Pages (`.github/workflows/pages.yml`). Os artefatos da landing page (`index.html`, `app.js`, `styles.css`, `privacy.html`, `terms.html`, `404.html`, `assets/`, `src/`) permanecem preservados em produção e separados deste catálogo técnico.

---

## Requisitos e Produto

| Documento | O que cobre | Público principal |
|---|---|---|
| [`SRS.md`](requirements/SRS.md) | Glossário ubíquo, VORD, requisitos `RF-001`–`RF-015`, `RN`, `RNF`, Casos de Uso (`UC-001`–`UC-006`), cenários BDD e Matriz de Rastreabilidade | Engenharia, Produto, QA |
| [`product-split.md`](architecture/product-split.md) | Fronteira física e de segurança entre **DriveSync** (`drivesyncd`) e **IFCloud** (`ifcloudd` + LAN `0.0.0.0:47832`) | Arquitetura, Segurança, Releases |
| [`README.md`](../README.md) | Visão geral do projeto, instalação por SO, comandos rápidos, arquitetura resumida e roadmap | Todos |

---

## Arquitetura e Decisões

| Documento | O que cobre | Status |
|---|---|---|
| [`C4.md`](architecture/C4.md) | Diagramas Mermaid C4 Níveis 1–3, sequência de sync bidirecional no Google Drive e máquina de estados | Atualizado |
| [`ADRs.md`](architecture/ADRs.md) | Decisões registradas (`ADR-001` a `ADR-008`), incluindo daemon Go, SQLite WAL, split DriveSync/IFCloud e trava DX | Atualizado |

> [!TIP]
> Para entender rapidamente por onde começar no código, leia primeiro [`C4.md`](architecture/C4.md) e depois o guia de estilo em [`CODING_STANDARDS.md`](standards/CODING_STANDARDS.md).

---

## Padrões DX e Qualidade

| Documento | O que cobre | Verificação automatizada |
|---|---|---|
| [`CODING_STANDARDS.md`](standards/CODING_STANDARDS.md) | Estrutura oficial, idioma, nomenclatura por camada, `.editorconfig`, `.gitattributes`, `config.Env*` e regras Git multiplataforma | `npm run lint` |
| [`MULTIPLATFORM_QA.md`](testing/MULTIPLATFORM_QA.md) | Matriz de portabilidade Linux/Windows/macOS em 3 camadas, honestidade multiplataforma e cobertura do CI | `npm run test:cross-platform` |
| [`TECHNICAL_DEBT.md`](testing/TECHNICAL_DEBT.md) | Lista residual de arquivos monolíticos, migração futura para `log/slog` e evolução de scripts/CI | Revisão periódica |

---

## Governança de Agentes

| Artefato | Papel | Escopo |
|---|---|---|
| [`AGENTS.md`](../AGENTS.md) | Guardrails permanentes, fronteira de produtos, ordem de build (`webui/dist`) e segurança | Raiz do monorepo |
| [`AGENT_ARCHITECTURE.md`](agents/AGENT_ARCHITECTURE.md) | Fronteira determinístico vs. agêntico, DLP, HITL e catálogo `EVAL-01`–`EVAL-05` | Arquitetura de agentes |
| [`sync-security-auditor.md`](agents/specs/sync-security-auditor.md) | Revisão somente leitura de segurança HTTP/FS/crypto | API, Auth, Vault, Syncer |
| [`multiplatform-qa-agent.md`](agents/specs/multiplatform-qa-agent.md) | Qualidade de testes, `-race` e portabilidade Linux/Win/macOS | Testes e CI |
| [`sync-core-maintainer.md`](agents/specs/sync-core-maintainer.md) | Manutenção de contratos do motor Go e SQLite | `apps/engine` |
| [`docs-contract-keeper.md`](agents/specs/docs-contract-keeper.md) | Consistência código vs. docs e proteção do GitHub Pages | `README.md`, `/docs`, `.env.example` |

---

## Árvore de Documentação

<details>
<summary>Expandir estrutura completa da pasta docs/</summary>

```text
docs/
├── README.md                          # Este índice central de documentação
├── requirements/
│   └── SRS.md                         # Especificação de Requisitos e Matriz de Rastreabilidade
├── architecture/
│   ├── C4.md                          # Diagramas C4, Sequência e Estados
│   ├── ADRs.md                        # Architecture Decision Records (ADR-001..ADR-008)
│   └── product-split.md               # Separação DriveSync vs. IFCloud
├── standards/
│   └── CODING_STANDARDS.md            # Padrões de código, ferramental DX e regras Git
├── testing/
│   ├── MULTIPLATFORM_QA.md            # Estratégia QA e matriz Linux / Windows / macOS
│   └── TECHNICAL_DEBT.md              # Dívida técnica residual fora do escopo de padronização
├── agents/
│   ├── AGENT_ARCHITECTURE.md          # Arquitetura agêntica e Evals
│   └── specs/                         # Especificações por subagente especializado
└── index.html, app.js, styles.css...  # Landing page pública GitHub Pages (preservada)
```

</details>
