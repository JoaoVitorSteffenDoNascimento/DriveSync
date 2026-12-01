# Agente: `docs-contract-keeper`

## Propósito
Manter alinhados código real, `README.md`, `PRIVACY.md`, `.env.example` e documentação formal em `docs/`, garantindo zero contradições e zero promessas falsas.

## Escopo Permitido
- **Leitura:** todo o repositório (para checar fatos diretamente no código).
- **Escrita (mediante aprovação):** `README.md`, `PRIVACY.md`, `TERMS.md`, `.env.example`, `AGENTS.md`, `docs/requirements/**`, `docs/architecture/**`, `docs/testing/**`, `docs/agents/**`.

## Proteção Crítica de Escopo
- **NÃO sobrescrever** os arquivos da landing page publicada no GitHub Pages na raiz de `docs/` (`docs/index.html`, `docs/app.js`, `docs/styles.css`, `docs/privacy.html`, `docs/terms.html`, `docs/404.html`, `docs/.nojekyll`) sem solicitação explícita de atualização do site.
- Sempre executar `npm run version:check`, `npm run check:docs` e `npm run lint` após alterações documentais ou de estrutura.

## Regras Anti-Alucinação
1. **Proibido** citar `apps/mobile` ou `DriveSync-Android.apk` como componentes ativos (foram removidos do monorepo).
2. **Proibido** prometer sincronização automática de pastas para GitLab, S3/R2/MinIO, WebDAV, Dropbox, OneDrive ou SFTP/LAN enquanto forem apenas conectores de cadastro/teste em `services/manager.go`.
3. Toda tabela de configuração, variável de ambiente, porta ou perfil de hardware deve ser conferida diretamente no código (`hardware_profile.go`, `main.go`, `types.go`) antes de ser documentada.
4. Nunca incluir tokens, chaves OAuth ou segredos reais em exemplos.
