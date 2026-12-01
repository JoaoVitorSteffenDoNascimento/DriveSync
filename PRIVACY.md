# Política de Privacidade — DriveSync

**Última atualização:** 1 de dezembro de 2026

O **DriveSync** é um aplicativo de código aberto executado localmente no dispositivo do usuário para sincronizar pastas escolhidas pelo próprio usuário com o **Google Drive** e o **GitHub**.

## 1. Dados acessados via Google Drive API
Ao autorizar o acesso com sua Conta Google, o DriveSync solicita acesso ao escopo da Google Drive API (`https://www.googleapis.com/auth/drive`) exclusivamente para:
- Listar e exibir suas pastas e pastas compartilhadas no seletor de pastas do aplicativo;
- Baixar e enviar arquivos das pastas que você conectar explicitamente;
- Ler metadados de autor/remetente dos arquivos (`owners`, `lastModifyingUser`, `sharingUser`) para aplicar os filtros de remetentes configurados por você no modo **Drive Master**;
- Gravar e ler registros simples de dispositivos conectados e códigos de convite na pasta sincronizada (`.drivesync/` e propriedades da pasta).

## 2. Integração com GitHub, Conectores Opcionais e Verificação de Atualizações
- **GitHub (opcional):** quando você configura um *Personal Access Token* (PAT), ele é cifrado localmente no SQLite e repassado apenas em memória ao binário `git` (`GIT_CONFIG_*`), sem ser gravado em `.git/config`. Regras para ignorar `.env`, `*.pem`, `*.key` e `.vault.key` são inseridas no `.gitignore` local dos repositórios sincronizados.
- **Conectores externos e Webhooks (opcionais):** credenciais de serviços cadastrados para teste (GitLab, S3/R2/MinIO, WebDAV, Dropbox, OneDrive, SFTP/LAN) e URLs de webhooks (Discord, Slack, Telegram ou customizados) são armazenadas localmente e só geram requisições quando você aciona um teste ou habilita notificações explícitas.
- **Verificação de atualizações:** o aplicativo consulta a API pública de GitHub Releases (`api.github.com`) para verificar se há nova versão disponível, sem envio de telemetria pessoal.

## 3. Armazenamento, Segurança e Aviso sobre o IFCloud
- **Sem servidores intermediários:** o DriveSync comunica-se diretamente do seu computador com as APIs oficiais configuradas por você. Nenhum arquivo, metadado, credencial ou telemetria é enviado para servidores de terceiros ou dos mantenedores.
- **Tokens locais:** as credenciais OAuth/PAT ficam armazenadas localmente no seu dispositivo (`drivesync.db` criptografado em AES-256-GCM com chave local `.vault.key` `0600`).
- **Exclusão e proteção:** as regras de exclusão, trava anti-deleção em massa (> 15%) e bloqueio de arquivos maiores que 4 GiB são processadas exclusivamente no seu dispositivo.
- **Aplicativo separado IFCloud (modo LAN):** quando você utiliza o aplicativo distinto **IFCloud** para streaming de jogos/mídia em rede local, o servidor NetStream/WebDAV escuta na porta padrão `47832` (`0.0.0.0`, sem PIN por padrão) para permitir acesso por dispositivos na mesma LAN/Wi-Fi. Evite habilitar esse compartilhamento em redes públicas não confiáveis ou configure um PIN de acesso.

## 4. Revogação de acesso e contato
Você pode desconectar sua conta a qualquer momento dentro do próprio aplicativo (*Configurações → Desconectar*) ou revogar a permissão em [Permissões da Conta Google](https://myaccount.google.com/permissions).

Dúvidas ou solicitações de suporte: `joaovitorsteffendonascimento@gmail.com`.

---

# Privacy Policy — DriveSync

**DriveSync** runs locally on the user's device and communicates directly with the official Google Drive API (`https://www.googleapis.com/auth/drive`), optional user-configured GitHub repositories (with encrypted local PAT passed in memory via `GIT_CONFIG_*`), optional user-triggered service connection tests/webhooks, and the public GitHub Releases API for update checks. No files, credentials, or personal telemetry are sent to third-party or maintainer-hosted servers. Credentials are stored encrypted locally (`drivesync.db` + `.vault.key`) and may be revoked at any time via the app or Google Account Permissions. When using the separate **IFCloud** streaming app, its local NetStream/WebDAV server listens on port `47832` (`0.0.0.0`) without a PIN by default on local networks; avoid untrusted public networks or configure a PIN. Contact: `joaovitorsteffendonascimento@gmail.com`.
