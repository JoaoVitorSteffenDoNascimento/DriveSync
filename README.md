<div align="center">

<img src="docs/assets/icon.svg" alt="DriveSync" width="76" height="76" />

# DriveSync

**Suas nuvens, seus jogos e seus arquivos num motor de ~15 MiB.**

Central local-first de código aberto para sincronização multi-nuvem, colaboração com controle por remetente, grafo visual de branches e **launcher + streaming 100% nuvem** de jogos (PC, PS2, PS3) e vídeos 4K — para **Windows, Linux e macOS**.

<p>
  <a href="https://joaovitorsteffendonascimento.github.io/DriveSync/">
    <img src="https://img.shields.io/badge/Site_Oficial-3D_Interativo-1D4ED8?style=for-the-badge" alt="Site Oficial" />
  </a>
  <a href="https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases">
    <img src="https://img.shields.io/badge/Vers%C3%A3o-v0.8.0-111317?style=for-the-badge" alt="Versão v0.8.0" />
  </a>
  <img src="https://img.shields.io/badge/Plataformas-Windows_%7C_Linux_%7C_macOS-0F766E?style=for-the-badge" alt="Plataformas" />
  <img src="https://img.shields.io/badge/Motor-Go_%2B_SQLite_WAL_(~15_MiB)-047857?style=for-the-badge" alt="Motor Go" />
</p>

[Site Oficial & Downloads](https://joaovitorsteffendonascimento.github.io/DriveSync/) ·
[Releases](https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases) ·
[Changelog](CHANGELOG.md) ·
[Sistema Visual](DESIGN.md) ·
[Privacidade](PRIVACY.md)

</div>

---

## O que há de novo

- **Launcher de Jogos nível Epic / GOG / Heroic (`game_metadata.go` + `gpu_probe.go`)** — Detecção automática de **GPU (NVIDIA / AMD / Intel / Apple), Vulkan, OpenGL, DirectX/Metal, PRIME híbrido, GameMode, Fsync e CPU AVX2**. Cada jogo adicionado à biblioteca baixa automaticamente capa vertical HD `600×900`, sinopse, gêneros e requisitos mínimos/recomendados via Steam Store / Wikipedia, exibindo o selo de compatibilidade com o PC atual e escolhendo o backend gráfico ideal (`Vulkan`, `OpenGL`, `PRIME NVIDIA` / `DRI_PRIME AMD`) sem configuração manual.
- **Streaming 100% Nuvem para Jogos (PC, PS2, PS3) e Vídeos 4K** — Servidor local HTTP Byte-Range (`206 Partial Content`) + WebDAV + montagem FUSE/WinFsp com **Span Coalescing HTTP/2** (agrupa 2 a 8 blocos contíguos por requisição, cortando 50% a 87,5% do overhead de API), **Access-Pattern Learning** (grava a ordem real de boot e pré-aquece na sessão seguinte), **Cache L1 RAM Zero-Allocation** (`178+ MiB/s`), **QoS Game-First** (pausa uploads de fundo durante telas de loading) e **Header + Footer Pre-Warm de 2 MiB**.
- **Perfis Auto-Adaptativos por Hardware (4 a 32 GB)** — Detecção automática de núcleos de CPU e RAM física em Windows, Linux e macOS (`hardware_profile.go` + `sysmem_*.go`), calibrando `GOMEMLIMIT`, `GOGC`, cache L1, Span Coalescing, paralelismo e prioridade do `rclone` sem configuração manual.
- **App Nativo Linux em GTK3 + Cairo + Bandeja C (`apps/native-linux/`)** — Interface nativa leve sem navegador embutido consumindo **~83 MiB** com a janela aberta, **~29 MiB** na bandeja e **~15 MiB** em daemon puro.
- **Modo Gamer Live & Kit Pendrive Plug & Play v2** — Leve sua biblioteca e emuladores oficiais para qualquer PC (**Windows sem UAC, Linux sem root, macOS sem sudo**) com perfis isolados de saves por jogador (`Saves/<Jogador>/`), snapshots automáticos e **Modo Biblioteca Grande (até 32 GiB por item)** opcional.
- **Hub Multi-Nuvem (10+ Serviços)** — Google Drive (OAuth 2.0 + PKCE), GitHub, GitLab (Cloud e Self-Hosted), AWS S3 / Cloudflare R2 / MinIO / Backblaze B2 (SigV4 nativo), WebDAV / Nextcloud / OwnCloud, Dropbox, Microsoft OneDrive, SFTP / NAS na LAN, ponte Rclone (70+ provedores) e Webhooks (Discord, Slack, Telegram).
- **Modo Drive Master & Grafo Visual de Branches estilo ERD** — Convite por código curto (`DS-XXXX-XXXX`), filtro por remetente (aceitar ou pausar localmente sem remover da nuvem), proteção `keep_local` + Quarentena segura, canvas arrastável estilo Luna Modeler com detecção automática de stacks (`PROJ`) e votação de Merge Requests (`≥ 3 votos` para `main`).
- **Site Institucional Interativo com 3D PBR (`docs/`)** — Reconstruído em estética industrial clara/escura com dois objetos 3D reais em WebGL (Three.js PBR + `RoomEnvironment` + `ACESFilmicToneMapping`), laboratório interativo de setores HTTP 206, simulador de perfis de hardware, diagrama Drive Master interativo e índice pesquisável das 45 funcionalidades.

---

## Arquitetura do Motor

```mermaid
flowchart LR
  subgraph Interfaces["Interfaces do Usuário"]
    E["Desktop (Windows / macOS / Linux)<br/>Electron + React + TS"]
    G["Nativo Linux<br/>GTK3 + Cairo + Bandeja C"]
    A["Android 7+<br/>Kotlin Nativo + SAF + WorkManager"]
  end

  subgraph Engine["Motor drivesyncd (Go + SQLite WAL 0600)"]
    API["API Local + WebSocket<br/>127.0.0.1:47831"]
    HW["Auto-Calibragem Hardware<br/>4 a 32 GB · GOMEMLIMIT · QoS"]
    SYNC["Syncer Bidirecional<br/>keep_local · Quarentena · Drive Master"]
    STREAM["NetStream 100% Nuvem<br/>HTTP 206 · Span HTTP/2 · L1 RAM · Boot Trace"]
    VAULT["Cofre E2E (AES-256-GCM)<br/>& Grafo ERD de Branches"]
  end

  subgraph Destinos["Nuvens, Jogos e Rede Local"]
    CLOUD["Google Drive · GitHub · GitLab<br/>S3/R2/MinIO · WebDAV · Dropbox · OneDrive"]
    GAMES["Wine / Proton · RPCS3 · PCSX2 / OPL<br/>FUSE / WinFsp · WebDAV Z: · LAN QR Code"]
  end

  E & G --> API
  A --> CLOUD
  API --> HW & SYNC & STREAM & VAULT
  SYNC --> CLOUD
  STREAM --> CLOUD
  STREAM --> GAMES
```

---

## Consumo Real de Memória & Perfis por Hardware

### Metas vs. Medição Real (Modo Nativo Linux GTK3 + Go)

| Estado | Medido | Teto Máximo | Uso do Teto |
| :--- | :---: | :---: | :---: |
| **Janela aberta (GTK3 + Cairo + Go)** | **~83 MiB** | `≤ 250 MiB` | `33%` |
| **Segundo plano na bandeja** | **~29 MiB** | `≤ 150 MiB` | `19%` |
| **App fechado (daemon `drivesyncd` puro)** | **~15 MiB** | `≤ 50 MiB` | `30%` |

### Perfis Auto-Adaptativos (`hardware_profile.go`)

Ao iniciar em Windows, Linux ou macOS, o motor lê núcleos de CPU e memória física instalada para calibrar automaticamente o pipeline de streaming e o coletor de lixo:

| Perfil | Hardware Detectado | Cache L1 RAM | `GOMEMLIMIT` | Span HTTP/2 | Leitura Paralela |
| :--- | :--- | :---: | :---: | :---: | :---: |
| **Ultra-Low** | `2 núcleos · 4 GB RAM` | `48 MiB` | `192 MiB` | `2 MiB / chamada (-50% API)` | `4 blocos` |
| **Mid Gamer** | `4 núcleos · 8 GB RAM` | `160 MiB` | `384 MiB` | `4 MiB / chamada (-75% API)` | `8 blocos` |
| **High Gamer** | `6 núcleos · 16 GB RAM` | `320 MiB` | `768 MiB` | `6 MiB / chamada (-83% API)` | `12 blocos` |
| **Workstation** | `8+ núcleos · 24 GB+ RAM` | `512 MiB` | `1536 MiB` | `8 MiB / chamada (-87,5% API)` | `16 blocos` |

---

## Downloads & Plataformas

Todos os binários oficiais são publicados nas [Releases do GitHub](https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases) e detectados automaticamente no [site oficial](https://joaovitorsteffendonascimento.github.io/DriveSync/):

| Plataforma | Formatos Disponíveis | Destaques |
| :--- | :--- | :--- |
| **Windows 10 / 11 (x64)** | Instalador `.exe` · **Portátil sem admin (`.exe`)** · Corporativo `.msi` | Roda sem UAC na edição portátil, unidade WebDAV `Z:`, prioridade reduzida de `rclone`. |
| **Linux (x86_64)** | `.AppImage` · `.deb` · `.rpm` · `.pacman` (`PKGBUILD`) | Inclui **Modo Nativo GTK3 + Cairo**, integração `systemd --user`, GameMode e ponte Waybar. |
| **macOS (Apple Silicon & Intel)** | `.dmg` (ARM64 / x64) · `.zip` portátil | Compilação nativa M1–M4 e Intel, barra de menus e montagem direta no Finder via WebDAV. |

### Kit Pendrive Plug & Play (Sem Administrador)

Leve o DriveSync, sua biblioteca offline e emuladores oficiais num pendrive para qualquer computador sem pedir UAC, `root` ou `sudo`:

```bash
bash packaging/scripts/build-usb-kit.sh /mnt/pendrive ~/DriveSync/Jogos
```

```text
DriveSync-USB-Kit/
├── instalar-neste-pc.bat        # Windows sem UAC
├── instalar-neste-pc.sh         # Linux sem root
├── instalar-neste-mac.sh        # macOS sem sudo
└── seed/Jogos/
    ├── Biblioteca/              # Até 32 GiB por item (upload resumível 4 MiB)
    ├── Saves/<Jogador>/         # Perfis isolados + snapshots automáticos
    └── Emuladores-Portateis/    # Emuladores oficiais portáteis
```

---

## Segurança e Privacidade Local-First

- **Conexão direta à API oficial:** nenhum arquivo passa por servidor de terceiros — tokens OAuth 2.0 + PKCE e banco SQLite WAL ficam restritos ao usuário local (`0600`).
- **Proteção contra perda acidental:** modo `keep_local` ativo por padrão (exclusões na nuvem preservam sua cópia local) e Quarentena recuperável opcional.
- **Trava de upload inteligente:** teto rígido de **4 GiB** por arquivo por padrão, expansível opcionalmente até **32 GiB** apenas em pastas marcadas como *Biblioteca Grande*.
- **Hardening completo:** bloqueio contra Path Traversal em nomes remotos, `sandbox: true` no Electron, passagem de token via `DRIVESYNC_TOKEN` (comparação em tempo constante), validação de `Origin` no WebSocket e **Cofre Criptografado E2E opcional** (`AES-256-GCM` / `.dsvault`).

---

## Estrutura do Monorepo

```text
DriveSync/
├── apps/
│   ├── engine/                 # Motor/Daemon Go (drivesyncd): sync, HTTP 206, Span HTTP/2, WebDAV, hardware profiles
│   ├── desktop/                # App Desktop Electron + React + TypeScript + Vite + electron-builder
│   ├── native-linux/           # Interface Nativa Linux ultra-leve em GTK3 + Cairo + bandeja em C
├── packages/
│   └── shared/                 # Tipos TS, regras de remetentes, SemVer e limites compartilhados
├── docs/                       # Site institucional interativo (3D PBR Three.js, Laboratório 206, Catálogo 45 recursos)
│   ├── src/scene3d.js          # Código-fonte das cenas 3D PBR (Hero Hardware + Volume de Setores)
│   └── assets/                 # Bundle 3D local tree-shaken + fontes self-hosted (Schibsted Grotesk & Chivo Mono)
├── packaging/
│   ├── arch/                   # PKGBUILD e .desktop para Arch Linux
│   ├── macos/                  # Empacotamento e atalhos macOS (ARM64/x64)
│   └── scripts/                # Cross-build Go, Kit Pendrive USB, bump SemVer e instaladores locais
├── config/ · scripts/ · systemd/ · tests/   # Automação legada Arch Linux (rclone bisync + restic + Waybar)
├── DESIGN.md · PRODUCT.md · CHANGELOG.md · VERSIONING.md
```

---

## Desenvolvimento, Testes e Empacotamento

```bash
# 1. Instalar dependências do monorepo
npm install

# 2. Compilar pacote compartilhado e motor Go (drivesyncd)
npm run build --workspace=@drivesync/shared
npm run build:engine

# 3. Rodar a suíte completa (version:check + shared + desktop + mobile + Go engine + legado)
npm test

# 4. Iniciar interface desktop em modo desenvolvimento
npm run dev
```

<details>
<summary><strong>Autenticação Google Drive (OAuth PKCE ou importação rclone)</strong></summary>

Na interface do DriveSync:
- **Linux / Arch com `rclone` já configurado:** clique em **Conectar Google Drive → Importar conta já configurada no rclone (`gdrive:`)**.
- **Login direto pelo navegador (Windows / Linux / macOS / Android):** informe seu OAuth Client ID (Desktop App no Google Cloud Console) ou utilize as variáveis de build `DRIVESYNC_GOOGLE_CLIENT_ID` / `DRIVESYNC_GOOGLE_CLIENT_SECRET` configuradas nos segredos do GitHub Actions para builds com login em 1 clique.

</details>

<details>
<summary><strong>Empacotamento Local (Windows, Linux, macOS e Android)</strong></summary>

```bash
# Cross-compile do motor drivesyncd para Linux, Windows e macOS
bash packaging/scripts/build-engine.sh all

# Pacotes Linux (.AppImage, .deb, .rpm, .pacman)
npm run pack:linux

# Instaladores Windows 10/11 (.exe NSIS, portátil e .msi)
npm run pack:win

# Pacotes macOS (.dmg ARM64 + x64)
npm run pack:mac

# Instalação local direta no Linux (com Modo Nativo GTK3 e atalho de menu)
npm run install:linux

# Arch Linux nativo (usando electron do sistema)
cd packaging/arch && makepkg -si

# App Mobile Android (.apk — requer Android SDK + JDK 21)
npm run build --workspace=@drivesync/shared
npm run build --workspace=@drivesync/mobile
cd apps/mobile && npx cap sync android && cd android && ./gradlew assembleDebug
```

</details>

<details>
<summary><strong>Automação Legada Arch Linux (rclone bisync + restic + Waybar)</strong></summary>

Os scripts originais permanecem preservados e testados:

```bash
# Validação sandbox offline
./tests/validate-sync.sh --local

# Validação completa contra Google Drive
./tests/validate-sync.sh --gdrive

# Unidades systemd --user
mkdir -p ~/.config/systemd/user ~/.local/state
cp systemd/* ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now nuvem-bisync.timer nuvem-watcher.service nuvem-restic.timer
```

Módulo **Waybar** (`~/.config/waybar/config.jsonc`):

```jsonc
"custom/drivesync": {
    "format": "{}",
    "return-type": "json",
    "exec": "python3 /caminho/para/DriveSync/scripts/status-waybar.py",
    "interval": 15,
    "on-click": "systemctl --user start nuvem-bisync.service",
    "tooltip": true
}
```

</details>

---

<div align="center">

<sub>Software livre executado localmente no seu dispositivo · <a href="PRIVACY.md">Política de Privacidade</a> · <a href="TERMS.md">Termos de Uso</a></sub>

</div>
