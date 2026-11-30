# PRODUCT.md — DriveSync

## O que é o DriveSync
O **DriveSync** é uma central pessoal e colaborativa de sincronização, nuvem híbrida, versionamento visual e launcher/streaming direto da rede para **Linux, Windows e macOS (Apple Silicon & Intel)**.

Ele existe para que qualquer pessoa ou equipe pequena possa:
1. **Sincronizar pastas locais com Google Drive, GitHub e 10+ serviços** (GitLab, S3/R2/MinIO/B2, WebDAV/Nextcloud, Dropbox, OneDrive, Rclone, Webhooks) sem perder arquivos (proteção `keep_local` e Quarentena segura).
2. **Colaborar em pastas Master** com controle por remetente, branches visuais estilo diagrama ERD e votação de Merge Requests (≥ 3 votos para `main`).
3. **Executar e transmitir arquivos pesados direto da rede** (ex.: ISOs de PS2 no PCSX2/OPL, ROMs, filmes 4K) via servidor HTTP Byte-Range + WebDAV + cache LRU de blocos sob demanda, sem precisar baixar o arquivo inteiro para o disco.
4. **Manter o consumo de memória rigorosamente controlado** em hardware modesto:
   - Janela principal aberta: **≤ 250 MiB** (nativo Linux alvo: ~85–120 MiB)
   - Segundo plano com bandeja: **≤ 150 MiB** (nativo Linux alvo: ~30–45 MiB)
   - App fechado (daemon puro): **≤ 50 MiB** (alvo: ~15–25 MiB)

## Público-alvo e tom de voz
- Usuários de desktop (Linux, Windows, macOS) e Android que querem controle real sobre seus arquivos sem complexidade de terminal.
- **Voz da interface:** Português (pt-BR) claro, direto, voz ativa, sem jargão desnecessário. Botões nomeiam exatamente a ação ("Conectar pasta", "Iniciar streaming", "Compactar banco"); erros explicam o problema e como resolver; estados vazios convidam à próxima ação.
