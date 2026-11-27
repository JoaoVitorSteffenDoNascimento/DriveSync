# Changelog

Todas as alterações relevantes do **DriveSync** são documentadas neste arquivo seguindo os padrões [Keep a Changelog](https://keepachangelog.com/pt-BR/1.0.0/) e [Semantic Versioning 2.0.0](https://semver.org/lang/pt-BR/).

## [0.8.0] - 2026-11-27

### Adicionado
- **App Nativo Linux em GTK3 + Bandeja C ultra-leve (`apps/native-linux/`)**:
  - Interface nativa leve (`drivesync_ui.py` + `panels_extended.py` + `graph_canvas.py`) e ícone de bandeja em C (`tray.c` / `drivesync-tray`), mantendo o uso de memória real bem abaixo das metas (~98 MiB PSS janela aberta, ~34 MiB bandeja, ~22 MiB daemon puro).
- **Hub Multi-Nuvem & Serviços Externos (`ServicesPage` + `internal/services/` + `internal/github/`)**:
  - Integração com GitHub (repositórios, push/pull, branches), GitLab, S3/R2/MinIO/B2 (Assinatura SigV4 nativa), WebDAV/Nextcloud, Dropbox, OneDrive, Rclone e Webhooks configuráveis com teste em tempo real e proteção de segredos.
- **Streaming de Rede, WebDAV em Nuvem & Modo Gamer Live (`StreamPage` + `internal/netstream/` + `internal/gamer/`)**:
  - Servidor HTTP Byte-Range + WebDAV somente leitura com fallback transparente para arquivos existentes apenas no Google Drive (`PROPFIND` + `GET Range`), cache híbrido L1 RAM (4–16 MiB) + L2 Disco LRU, coalescência Singleflight multi-jogador, Read-Ahead preditivo, Prefetch paralelo de cabeçalho, `sendfile(2)` zero-copy, `TCP_NODELAY`, links temporários com QR Code SVG e lançador seguro de emuladores (`mGBA`, `PCSX2`, `Dolphin`, `DuckStation`, `PPSSPP`, `RetroArch`, `MPV`).
  - Modo **Biblioteca Grande (até 32 GiB por pasta)** opcional (preservando a trava padrão de 4 GiB nas demais pastas), perfis de jogadores com saves isolados (`Saves/<jogador>/` + link `Saves/ATIVO`), snapshots datados com backup automático `pre-restore`, gerador de **Kit Pendrive Portátil (sem admin/root)**, catálogo de jogos gratuitos/open-source + emuladores oficiais e vinculação automática da pasta remota no Google Drive.
- **Baixa Latência na Sincronização com a Nuvem (`internal/drive/` + `internal/syncer/` + `internal/presence/`)**:
  - Delta Check via Google Drive Changes API (evita `ListTree` completo quando nada mudou), `ListTree` paralelo (HTTP/2 compartilhado), cache TTL de diretórios (`EnsurePath`), transferências paralelas, heartbeat de presença deduplicado, debounce do watcher reduzido (4s → 1,2s) e intervalo de polling configurável a partir de 5s.
- **Central de Ferramentas, Diagnóstico e Produtividade (`ToolsPage` + `CommandPalette` + `internal/tools/`)**:
  - Busca global, analisador de espaço, detector de duplicatas, editor de `.drivesyncignore`, verificador de integridade, tags, Cofre Criptografado AES-256-GCM (`.dsvault`), Modo Jogo, Perfis de Memória (`ultra_light` / `balanced`), compactação `VACUUM` do SQLite, backup/exportação de configuração e paleta de comandos (`Ctrl+K`).
- **Suporte macOS (Apple Silicon & Intel) e Sistema Visual (`DESIGN.md` / `PRODUCT.md` / `docs/`)**:
  - Scripts de cross-build e instalação local macOS (`packaging/macos/`, `install-local-macos.sh`, `build-engine.sh macos`) e site institucional atualizado com downloads para Windows, Linux, macOS e Android.
- **Painel gráfico interativo de Branches & Commits (estilo Luna Modeler / PostgreSQL ERD)**:
  - Nova aba **Grafo & Branches** (e atalho direto nos cards das pastas) com canvas arrastável, curvas Bezier / ortogonais / retas, zoom, auto-layout, barra de abas inferior por pasta e painel lateral direito (**Detalhes do Diagrama**) com paletas de cores para fundo, linhas e branches.
  - Detecção automática de projetos (`Node.js / TypeScript`, `Go`, `Python`, `Rust`, `Java / Kotlin`, `.NET / C#`, `PHP`, `C/C++`, `Web/Docker`) com selo `PROJ` nos commits de código.
  - Branch e pasta pessoal automática por usuário em pastas compartilhadas (`<Pasta> - Pessoal (<Usuário>)`), com proteção de autoria no backend Go (somente o dono altera sua branch pessoal).
  - Sistema de Merge Requests colaborativos com votação livre de conflitos na nuvem (`.drivesync/merge-votes/`): aceite entre 2 pessoas cria branch conjunta (ex.: `João + Luiz`), subir para `main` em pastas compartilhadas exige pelo menos **3 votos únicos** por conta Google, e a pasta pessoal nunca é desfeita (permanece sincronizada com `main`).

### Corrigido
- **Detecção de atualização local no Linux (`apps/desktop/electron/main.ts` e `install-local-linux.sh`)**:
  - `getInstalledAppVersion()` agora lê a versão real do `package.json` do DriveSync em vez de depender de `app.getVersion()` (que em execuções Linux via `electron /caminho/para/app` podia retornar a versão do runtime Electron, ex.: `44.x`, fazendo o app achar que já estava sempre na versão mais recente).
  - Adicionado `cache: 'no-store'` na consulta ao GitHub Releases, detecção de versão mais nova no repositório local Linux e encerramento limpo da instância anterior antes de sobrescrever binários em `install-local-linux.sh`.
- **Notificação repetitiva `--max-delete` e hardening de segurança**:
  - Cooldown/deduplicação de notificações em `scripts/_common.sh` e `scripts/run-bisync.sh`.
  - Bloqueio de Path Traversal em nomes remotos do Drive, validação estrita de URLs oficiais de update no GitHub, `sandbox: true` no Electron, passagem do token da API local via `DRIVESYNC_TOKEN` (sem expor em `ps aux`), comparação de token em tempo constante, restrição de `Origin` no WebSocket, PKCE sempre ativo e permissão `0600` no SQLite local.

## [0.6.0] - 2026-11-18

### Adicionado
- **Botão de desinstalar integrado no app e desinstalador nativo no Linux**:
  - Card **Desinstalar DriveSync** na aba **Configurações** (Desktop Windows/Linux e Mobile Android) com confirmação de segurança, opção para manter ou apagar os dados locais de login/configuração e garantia de preservação das pastas de arquivos sincronizados.
  - Ação `[Desktop Action Uninstall]` (**Desinstalar DriveSync**) adicionada aos arquivos `.desktop` no Linux (`install-local-linux.sh` e `packaging/arch/drivesync.desktop`), permitindo desinstalar clicando com o botão direito no ícone do menu ou rodando `drivesync --uninstall` / `drivesync-uninstall`.
  - Suporte completo no Electron Desktop (`main.ts`) para remoção da instalação local (`~/.local/share/drivesync`), `.AppImage` (`process.env.APPIMAGE`), atalhos e pacotes do sistema (`/opt/DriveSync` / `/usr/lib/drivesync` via `pkexec` com `pacman`/`apt-get`/`dnf`/`rpm`), além de acionamento do desinstalador do Windows e `Intent.ACTION_DELETE` no Android (`DriveSyncPlugin.uninstallApp`).
- **Detecção inteligente de pastas existentes e reconciliação de arquivos sem duplicação (Desktop e Android)**:
  - Seleção de pasta já existente com o mesmo nome (ex.: escolher diretamente `Teste` ao reconectar a pasta `Teste`), subpasta com variação de maiúsculas/minúsculas ou diretório já contendo `.drivesync`/arquivos correspondentes do Drive é reaproveitada diretamente sem criar subpastas aninhadas como `Teste/Teste`.
  - Na primeira sincronização, arquivos locais idênticos (mesmo MD5 ou mesmo tamanho quando o MD5 remoto estiver ausente, com busca case-insensitive) são pareados imediatamente no banco local sem baixar de novo e sem gerar cópias `.conflict-*`.
  - Subpastas auto-aninhadas redundantes (`<Pasta>/<arquivo>`) com conteúdo duplicado em relação à raiz ou ao Drive são limpas/movidas com segurança e nunca reenviadas em duplicidade (`findChildItem` no motor Go e `findFileInFolder` no cliente Android).

## [0.5.0] - 2026-11-18

### Adicionado
- **Detecção automática e botão "Atualizar agora" no próprio app (Desktop Windows/Linux e Mobile Android)**:
  - Checagem periódica e em primeiro plano da última release no GitHub Releases com comparação SemVer (`parseGitHubReleaseForPlatform`, `isNewerVersionAvailable`, `compareSemVer`).
  - Banner destacado no topo do app quando há nova versão disponível e card dedicado **Atualização do Aplicativo** em **Configurações** com botão **Verificar atualizações** e **Atualizar agora**.
  - Notificação nativa do sistema quando uma versão nova é detectada (Electron `Notification` no Windows/Linux e `NotificationCompat` via `DriveSyncWorker` / `DriveSyncPlugin` no Android).
  - Instalação integrada direto pelo botão: download e execução do `.exe` no Windows, troca/reinício automático de `.AppImage` ou atualização local no Linux, e download + abertura do instalador nativo `.apk` via `FileProvider` no Android.
- **Site institucional interativo com objeto 3D no scroll e diagramas SVG animados (`docs/`)**:
  - Núcleo 3D cristalino com anéis giroscópicos e satélites (`WIN`, `APK`, `LNX`) no `<canvas id="scroll-3d-canvas">` que acompanha o usuário ao rolar a página, muda de paleta por seção e responde ao botão **Pulso 3D** no dock flutuante.
  - Diagramas SVG originais restaurados com espaçamento ajustado (sem textos cortados e sem barras de rolagem), partículas animadas nos fluxos, barra de simulação no Hero (**Simular envio agora**, **Testar trava 4 GB**, **Novo arquivo da equipe**) e alternância ao vivo de participante bloqueado/aceito no diagrama **Modo Drive Master**.
  - Efeito de inclinação 3D em perspectiva nos cards ao mover o cursor.

### Corrigido
- **Cache-busting no site institucional (`docs/`)**: `?v=X.Y.Z` automático em `styles.css` e `app.js` gerenciado por `bump-version.mjs` em `index.html`, `privacy.html` e `terms.html`.

## [0.4.0] - 2026-11-18

### Adicionado
- **Status de envio e identificação do remetente por arquivo (Desktop e Android)**:
  - Barra de progresso nos cards de pasta mostra a ação atual (`Enviando:` / `Baixando:`) e o remetente responsável (`Enviado por:`).
  - Modal/sheet **Abrir pasta** exibe selos individuais por arquivo (`Enviando agora...`, `Na fila de envio`, `Sincronizado`, `Somente neste aparelho`, `Acima de 4 GB (não sobe)`) acompanhados de `Enviado por: <nome/e-mail>`.
  - Aba **Atividade** passa a exibir `• Enviado por:` nos eventos recentes com autoria registrada.
  - Banco local Android atualizado para versão `2` com colunas `author_email` e `author_name` em `synced_files`.

### Corrigido
- **Layout, diagramas e caixas de download no site institucional (`docs/`)**:
  - Diagramas SVG de largura fixa substituídos por diagramas responsivos em HTML/CSS Grid/Flexbox sem textos cortados e sem barras de rolagem horizontais.
  - Quatro caixas de destaque no hero ampliadas para largura total com tipografia mais legível.
  - Links secundários nos cartões de download (`.msi`, `.deb`, `.rpm`, `.pacman` e `Copiar link para abrir no celular`) reorganizados em barra discreta e simétrica com separadores limpos.

## [0.3.0] - 2026-11-17

### Melhorado
- **Caminhos legíveis no Android e Desktop (`formatStoragePath`)**: URIs SAF internas (`content://com.android.externalstorage.documents/...`) são exibidas de forma clara (ex.: `Memória interna/Teste DriveSync/Teste`) em pílulas limpas nos cards, configurações e opções de pasta.
- **Cabeçalho e grade de botões reorganizados**: eliminação dos 3 botões empilhados no topo (unificado em barra horizontal com `+ Conectar Pasta` e `Atualizar`) e grade 2x3 uniforme nos cards de pastas no Android, com texto resumido e sem poluição visual.
- **Autenticação direta somente com Google Drive**: removidos campos e importadores manuais de chaves (`credentials.json`, `rclone.conf`, `Client ID`/`Secret`) das telas de login Mobile e Desktop, mantendo fallback silencioso no motor Go para execuções locais.

## [0.2.0] - 2026-11-17

### Adicionado
- **Padronização internacional de versionamento (`VERSIONING.md` + `bump-version.mjs`)**: SemVer `MAJOR.MINOR.PATCH` sincronizado entre Desktop, Mobile, motor Go, pacote Shared, PKGBUILD, site oficial e fórmula determinística de `versionCode` para Google Play Store (`0.2.0` -> `versionCode 200`), com validação automática em `npm test`.
- **Exibição da versão oficial na interface**: cabeçalho Mobile e barra lateral Desktop exibem `v0.2.0`; presença do Android lê dinamicamente `BuildConfig.VERSION_NAME`.
- **Descoberta automática de pastas da conta Google** (`Pastas encontradas na sua conta Google` no Mobile e `Pastas da sua conta em outros dispositivos` no Desktop) entre PC ↔ Android ↔ outros PCs logados no mesmo e-mail.
- **Dispositivos conectados na mesma conta Google**: agregação de `.drivesync/devices/*.json` mesmo antes de todas as pastas serem vinculadas localmente.
- **Escolha de pasta local de armazenamento**: seleção da pasta base padrão (`syncRootPath` / SAF no celular), criação automática de subpastas ao conectar descobertas e alteração do caminho/diretório nas **Opções** da pasta.

### Corrigido
- Unificação das chaves de metadados do Google Drive (`ds_folder_kind`, `ds_join_code`, `ds_folder_name`, `ds_sender_email`, `ds_sender_name`) entre o motor Go Desktop e o motor Android Kotlin, mantendo compatibilidade retroativa com propriedades antigas.
- Retorno automático para o app Android no login OAuth Google via loopback (`127.0.0.1:53682`) com resolução DNS em foreground e fallback no token endpoint.

## [0.1.0] - 2026-11-17

### Adicionado
- Lançamento inicial multiplataforma do DriveSync:
  - Motor Desktop Go + interface Electron/React para Windows 10/11 (`.exe`, `.msi`) e Linux (`.AppImage`, `.deb`, `.rpm`, `.pacman`).
  - App Android Capacitor + Kotlin com Storage Access Framework (SAF), WorkManager, boot automático, importação de `credentials.json` / `rclone.conf`, trava rígida de upload `4 GiB` (`4,00 GB`), modo Drive Master e filtro de remetentes.
  - Site de downloads no GitHub Pages e workflows CI/Release.
