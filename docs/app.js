import { createHeroCoreScene, createBlockVolumeScene } from './assets/scene3d.js';

const REPO_OWNER = 'JoaoVitorSteffenDoNascimento';
const REPO_NAME = 'DriveSync';
const LATEST_DOWNLOAD_BASE = `https://github.com/${REPO_OWNER}/${REPO_NAME}/releases/latest/download`;
const LATEST_RELEASE_API = `https://api.github.com/repos/${REPO_OWNER}/${REPO_NAME}/releases/latest`;
const CACHE_KEY = 'drivesync_release_cache_v6';

const PLATFORM_ASSETS = {
  'win-exe': {
    platform: 'windows',
    cardKey: 'windows',
    filename: 'DriveSync-Setup-Windows-x64.exe',
    heroLabel: 'Baixar para Windows (.exe)',
    bannerTitle: 'Recomendado para o seu dispositivo: Windows 10/11 (x64)',
    bannerDesc: 'Instalador oficial NSIS ou Edição Portátil sem instalador e sem admin.',
    hint: 'Detectado: Windows 10/11 x64 (Instalador .exe)',
    baseLabel: 'x64 | Instalador .exe e Portátil .exe',
    match: (name) => /setup.*\.exe$/i.test(name) || (/\.exe$/i.test(name) && !/portable/i.test(name)),
  },
  'win-portable': {
    platform: 'windows',
    cardKey: 'windows',
    filename: 'DriveSync-Portable-Windows-x64.exe',
    match: (name) => /portable.*\.exe$/i.test(name),
  },
  'win-msi': {
    platform: 'windows',
    cardKey: 'windows',
    filename: 'DriveSync-Windows-x64.msi',
    match: (name) => /\.msi$/i.test(name),
  },
  'mac-arm64-dmg': {
    platform: 'macos-arm64',
    cardKey: 'macos',
    filename: 'DriveSync-macOS-arm64.dmg',
    heroLabel: 'Baixar para macOS Apple Silicon (.dmg)',
    bannerTitle: 'Recomendado para o seu dispositivo: macOS Apple Silicon (M1–M4)',
    bannerDesc: 'Build nativo ARM64 em imagem .dmg com integração ao Finder e WebDAV.',
    hint: 'Detectado: macOS Apple Silicon (ARM64 .dmg)',
    baseLabel: 'ARM64 | Apple Silicon .dmg',
    match: (name) => /arm64.*\.dmg$/i.test(name) || /apple.*silicon.*\.dmg$/i.test(name),
  },
  'mac-x64-dmg': {
    platform: 'macos-x64',
    cardKey: 'macos',
    filename: 'DriveSync-macOS-x64.dmg',
    heroLabel: 'Baixar para macOS Intel (.dmg)',
    bannerTitle: 'Recomendado para o seu dispositivo: macOS Intel (x64)',
    bannerDesc: 'Build dedicado para Macs com processador Intel em imagem .dmg.',
    hint: 'Detectado: macOS Intel (x64 .dmg)',
    baseLabel: 'x64 | Mac Intel .dmg',
    match: (name) => /(x64|x86_64|intel).*\.dmg$/i.test(name),
  },
  'mac-arm64-zip': {
    platform: 'macos-arm64',
    cardKey: 'macos',
    filename: 'DriveSync-macOS-arm64.zip',
    match: (name) => /mac.*arm64.*\.zip$/i.test(name),
  },
  'mac-x64-zip': {
    platform: 'macos-x64',
    cardKey: 'macos',
    filename: 'DriveSync-macOS-x64.zip',
    match: (name) => /mac.*(x64|x86_64|intel).*\.zip$/i.test(name),
  },
  'linux-appimage': {
    platform: 'linux',
    cardKey: 'linux',
    filename: 'DriveSync-Linux-x64.AppImage',
    heroLabel: 'Baixar para Linux (.AppImage)',
    bannerTitle: 'Recomendado para o seu dispositivo: Linux (x86_64)',
    bannerDesc: 'AppImage universal, pacotes .deb/.rpm/.pacman e Modo Nativo GTK3 (~83 MiB).',
    hint: 'Detectado: Linux x86_64 (AppImage universal)',
    baseLabel: 'x86_64 | AppImage universal',
    match: (name) => /\.AppImage$/i.test(name),
  },
  'linux-deb': {
    platform: 'linux',
    cardKey: 'linux',
    filename: 'DriveSync-Linux-x64.deb',
    match: (name) => /\.deb$/i.test(name),
  },
  'linux-rpm': {
    platform: 'linux',
    cardKey: 'linux',
    filename: 'DriveSync-Linux-x64.rpm',
    match: (name) => /\.rpm$/i.test(name),
  },
  'linux-pacman': {
    platform: 'linux',
    cardKey: 'linux',
    filename: 'DriveSync-Linux-x64.pacman',
    match: (name) => /\.pacman$/i.test(name),
  },
  'ifcloud-usb-kit': {
    platform: 'usb',
    cardKey: 'usb',
    filename: 'IFCloud-USB-Kit.zip',
    baseLabel: 'Multiplataforma (Linux, Windows e macOS) | Kit Pendrive Plug & Play',
    // Fixado na release dedicada do IFCloud (não segue a "latest" do DriveSync)
    pinned: true,
    match: (name) => /ifcloud.*usb.*kit.*\.zip$/i.test(name),
  },
  'android-apk': {
    platform: 'android',
    cardKey: 'android',
    filename: 'DriveSync-Android.apk',
    heroLabel: 'Baixar APK para Android',
    bannerTitle: 'Recomendado para o seu dispositivo: Android 7 ou superior',
    bannerDesc: 'Aplicativo nativo em Kotlin com SAF, WorkManager em Wi-Fi e convite por código.',
    hint: 'Detectado: Android 7+ (APK oficial)',
    baseLabel: 'Android 7+ | Aplicativo .apk',
    match: (name) => /\.apk$/i.test(name),
  },
};

function guessMacArchSync() {
  try {
    const canvas = document.createElement('canvas');
    const gl = canvas.getContext('webgl') || canvas.getContext('experimental-webgl');
    if (gl) {
      const ext = gl.getExtension('WEBGL_debug_renderer_info');
      if (ext) {
        const renderer = String(gl.getParameter(ext.UNMASKED_RENDERER_WEBGL) || '');
        if (/apple/i.test(renderer) && !/intel/i.test(renderer)) return 'macos-arm64';
        if (/intel|amd|radeon|nvidia/i.test(renderer)) return 'macos-x64';
      }
    }
  } catch {
    // Fallback below when WebGL probing is unavailable
  }
  return 'macos-arm64';
}

function detectOS() {
  const ua = (navigator.userAgent || '').toLowerCase();
  const platform = (navigator.platform || '').toLowerCase();
  if (ua.includes('android')) return 'android';
  if (ua.includes('mac os') || platform.includes('mac')) return guessMacArchSync();
  if (ua.includes('win') || platform.includes('win')) return 'windows';
  if (ua.includes('linux') || ua.includes('x11') || platform.includes('linux')) return 'linux';
  return 'windows';
}

async function refineMacArchAsync(initialOS, onDetected) {
  if (!initialOS.startsWith('macos')) return;
  const uaData = navigator.userAgentData;
  if (!uaData || typeof uaData.getHighEntropyValues !== 'function') return;
  try {
    const info = await uaData.getHighEntropyValues(['architecture']);
    const arch = String(info?.architecture || '').toLowerCase();
    if (arch === 'arm' || arch === 'arm64') onDetected('macos-arm64');
    else if (arch === 'x86' || arch === 'x86_64') onDetected('macos-x64');
  } catch {
    // Keep synchronous heuristic
  }
}

function primaryKeyForOS(os) {
  if (os === 'android') return 'android-apk';
  if (os === 'linux') return 'linux-appimage';
  if (os === 'macos-arm64') return 'mac-arm64-dmg';
  if (os === 'macos-x64') return 'mac-x64-dmg';
  return 'win-exe';
}

function formatSizeMb(bytes) {
  if (!bytes || bytes <= 0) return '';
  return `${(bytes / (1024 * 1024)).toFixed(1).replace('.', ',')} MB`;
}

function showToast(message) {
  const toast = document.getElementById('dl-toast');
  if (!toast) return;
  toast.textContent = message;
  toast.classList.add('is-visible');
  window.clearTimeout(showToast._t);
  showToast._t = window.setTimeout(() => {
    toast.classList.remove('is-visible');
  }, 3200);
}

/* Mobile Navbar Toggle + Escape support */
function initMobileNav() {
  const toggle = document.getElementById('nav-menu-toggle');
  const nav = document.getElementById('primary-nav');
  if (!toggle || !nav) return;

  const setOpen = (open) => {
    nav.classList.toggle('is-open', open);
    toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
    toggle.setAttribute('aria-label', open ? 'Fechar menu de navegação' : 'Abrir menu de navegação');
  };

  toggle.addEventListener('click', () => {
    setOpen(!nav.classList.contains('is-open'));
  });

  nav.querySelectorAll('a').forEach((link) => {
    link.addEventListener('click', () => setOpen(false));
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && nav.classList.contains('is-open')) {
      setOpen(false);
      toggle.focus();
    }
  });
}

/* Hero 3D Artifact & Mode Telemetry Controller */
function initHeroArtifact() {
  const viewport = document.getElementById('hero-3d-viewport');
  const explodeBtn = document.getElementById('hero-3d-explode-btn');
  const resetBtn = document.getElementById('hero-3d-reset-btn');
  const readoutEl = document.getElementById('hero-3d-readout');
  const statusTitle = document.getElementById('wb-status-title');
  const statusMeta = document.getElementById('wb-status-meta');
  const telemetryBox = document.getElementById('wb-telemetry-lines');
  const tabs = Array.from(document.querySelectorAll('[data-wb-mode]'));

  let sceneApi = null;
  if (viewport) {
    sceneApi = createHeroCoreScene(viewport, {
      onReady: () => {
        viewport.classList.add('has-webgl');
      },
    });
  }

  let currentModeKey = 'sync';
  let isExploded = false;

  const MODES = {
    sync: {
      status: 'Motor drivesyncd ativo',
      meta: 'Daemon 15 MiB | 127.0.0.1:47831',
      readout: 'Multi-Nuvem / Motor Go + SQLite',
      readoutExploded: 'Vista explodida / Motor Go + SQLite',
      lines: [
        { tag: 'SYNC', cls: '', msg: 'Projeto-Web/schema.sql enviado direto via HTTP/2', val: '42 ms' },
        { tag: 'GUARD', cls: 'is-blue', msg: 'keep_local preservou cópia local de Contrato-v3.pdf', val: 'Seguro' },
        { tag: 'QOS', cls: 'is-amber', msg: 'Transporte dedicado de streaming isolado de uploads', val: 'Ativo' },
      ],
    },
    stream: {
      status: 'Streaming 100% Nuvem (Span HTTP/2)',
      meta: 'L1 RAM Zero-Alloc | 178 MiB/s HIT',
      readout: 'Streaming / Span HTTP/2 + Cache L1',
      readoutExploded: 'Vista explodida / Span HTTP/2',
      lines: [
        { tag: 'SPAN x4', cls: 'is-blue', msg: 'GET /dav/DarkSouls/data.bdt coalesceu 4 blocos em 1 chamada', val: '-75% API' },
        { tag: 'L1 RAM', cls: '', msg: 'Leitura quente servida direto da RAM sem duplicar no disco', val: '178 MiB/s' },
        { tag: 'TRACE', cls: 'is-amber', msg: 'Access-Pattern Learning pré-aqueceu a ordem real de boot', val: 'Prioridade #0' },
      ],
    },
    master: {
      status: 'Drive Master e Grafo de Branches',
      meta: 'Convite DS-4829-KP7M | 3/3 votos',
      readout: 'Drive Master / Filtro por remetente',
      readoutExploded: 'Vista explodida / Drive Master',
      lines: [
        { tag: 'MASTER', cls: '', msg: 'Envio de Ana recebido com etiqueta de autoria preservada', val: 'Aceito' },
        { tag: 'FILTER', cls: 'is-amber', msg: 'Módulo de Luiz isolado na nuvem sem baixar na sua máquina', val: 'Pausado' },
        { tag: 'MERGE', cls: 'is-blue', msg: 'MR #14 atingiu 3 votos únicos e promoveu para main', val: 'Aprovado' },
      ],
    },
  };

  const setExplodedState = (val) => {
    isExploded = Boolean(val);
    if (explodeBtn) {
      explodeBtn.classList.toggle('is-active', isExploded);
      explodeBtn.setAttribute('aria-pressed', isExploded ? 'true' : 'false');
    }
    const modeData = MODES[currentModeKey];
    if (readoutEl && modeData) {
      readoutEl.textContent = isExploded ? modeData.readoutExploded : modeData.readout;
    }
    if (sceneApi) {
      sceneApi.setExploded(isExploded);
    }
  };

  const renderTelemetry = (lines) => {
    if (!telemetryBox) return;
    telemetryBox.innerHTML = '';
    for (const item of lines) {
      const row = document.createElement('div');
      row.className = 'telemetry-line';

      const tag = document.createElement('span');
      tag.className = `telemetry-tag ${item.cls}`.trim();
      tag.textContent = item.tag;

      const msg = document.createElement('span');
      msg.className = 'telemetry-msg';
      msg.textContent = item.msg;

      const val = document.createElement('span');
      val.className = 'telemetry-val';
      val.textContent = item.val;

      row.append(tag, msg, val);
      telemetryBox.appendChild(row);
    }
  };

  const applyMode = (modeKey) => {
    const data = MODES[modeKey];
    if (!data) return;
    currentModeKey = modeKey;

    tabs.forEach((tab) => {
      const active = tab.getAttribute('data-wb-mode') === modeKey;
      tab.classList.toggle('is-active', active);
      tab.setAttribute('aria-selected', active ? 'true' : 'false');
    });

    if (statusTitle) statusTitle.textContent = data.status;
    if (statusMeta) statusMeta.textContent = data.meta;
    renderTelemetry(data.lines);

    if (sceneApi) {
      sceneApi.setMode(modeKey);
    }

    setExplodedState(modeKey === 'stream');
  };

  tabs.forEach((tab) => {
    tab.addEventListener('click', () => {
      const mode = tab.getAttribute('data-wb-mode');
      if (mode) applyMode(mode);
    });
  });

  if (explodeBtn) {
    explodeBtn.addEventListener('click', () => {
      setExplodedState(!isExploded);
    });
  }

  if (resetBtn) {
    resetBtn.addEventListener('click', () => {
      if (sceneApi) sceneApi.resetView();
    });
  }

  applyMode('sync');
}

/* Interactive Streaming Lab + Synced 3D 32-Sector Volume */
function initStreamingLab(initialOS) {
  const scenarioTabs = Array.from(document.querySelectorAll('[data-stream-scenario]'));
  const osBtns = Array.from(document.querySelectorAll('[data-cmd-os]'));
  const blockGrid = document.getElementById('stream-block-grid');
  const volume3dContainer = document.getElementById('stream-3d-volume');
  const spanReadoutEl = document.getElementById('stream-span-readout');
  const seekBtn = document.getElementById('stream-seek-btn');
  const seekLabel = document.getElementById('stream-seek-label');
  const resetBtn = document.getElementById('stream-reset-btn');
  const copyBtn = document.getElementById('stream-copy-cmd-btn');
  const copyLabel = document.getElementById('stream-copy-cmd-label');

  const titleEl = document.getElementById('stream-scenario-title');
  const descEl = document.getElementById('stream-scenario-desc');
  const fileEl = document.getElementById('stream-file-label');
  const diskEl = document.getElementById('stream-metric-disk');
  const savedEl = document.getElementById('stream-metric-saved');
  const ramEl = document.getElementById('stream-metric-ram');
  const latencyEl = document.getElementById('stream-metric-latency');
  const logEl = document.getElementById('stream-http-log');
  const lanPanel = document.getElementById('stream-lan-panel');
  const cmdShellEl = document.getElementById('stream-cmd-shell');
  const cmdCodeEl = document.getElementById('stream-cmd-code');
  const cmdNoteEl = document.getElementById('stream-cmd-note');

  if (!blockGrid) return;

  const TOTAL_BLOCKS = 32;
  const SCENARIOS = {
    pc: {
      title: 'Jogos de PC e PS3 rodando direto da nuvem sem duplicar no SSD',
      desc: 'O DriveSync agrupa 2 a 8 blocos contíguos numa única chamada HTTP/2 (Span Coalescing), mantém blocos quentes em RAM a 178+ MiB/s e pausa uploads de fundo enquanto o jogo está em loading.',
      fileLabel: 'DarkSoulsRemastered / data.bdt (6,86 GiB)',
      totalMiB: 7024,
      blockMiB: 220,
      spanSize: 3,
      spanText: 'Span x4 HTTP/2 (-75% API)',
      baseRam: 24,
      seekBtnText: 'Simular loading (Span 206)',
      initialCached: [0, 1, 2, 3, 10],
      showLan: false,
      endpoint: '/dav/jogos/DARK-SOULS/data.bdt',
      commands: {
        linux: {
          shell: 'bash (Linux — FUSE + Wine / RPCS3)',
          code: 'curl -s -X POST http://127.0.0.1:47831/api/stream/play -H "X-DriveSync-Token: $DRIVESYNC_TOKEN" -d \'{"folderId":"jogos","relativePath":"Biblioteca/PC/DARK SOULS REMASTERED/DarkSoulsRemastered.exe"}\'',
          note: 'No clique em Jogar, o DriveSync pré-aquece na ordem real de boot gravada na sessão anterior e monta um overlay gravável apenas para saves e arquivos .ini.',
        },
        windows: {
          shell: 'PowerShell (Windows — Nativo + WinFsp / WebDAV)',
          code: 'Invoke-RestMethod -Method Post -Uri http://127.0.0.1:47831/api/stream/play -Headers @{"X-DriveSync-Token"=$env:DRIVESYNC_TOKEN} -Body \'{"folderId":"jogos","relativePath":"Biblioteca/PC/DARK SOULS REMASTERED/DarkSoulsRemastered.exe"}\'',
          note: 'Executa o binário Windows nativamente a partir do disco virtual com rclone oculto em prioridade reduzida (BELOW_NORMAL) para zero engasgos.',
        },
        macos: {
          shell: 'zsh (macOS — Finder WebDAV / CrossOver)',
          code: 'open "http://127.0.0.1:47832/dav/" && curl -s http://127.0.0.1:47831/api/stream/status',
          note: 'Expõe a biblioteca inteira como volume WebDAV local com cache L1 em RAM ajustado automaticamente ao Apple Silicon ou Intel.',
        },
      },
    },
    ps2: {
      title: 'ISO de PS2 (4,0 GiB) rodando direto no PCSX2 / OPL',
      desc: 'Ao abrir a ISO, o DriveSync pré-aquece o cabeçalho ISO-9660 e o rodapé de índices (TOC Pre-Warm) e busca o restante em blocos sob demanda conforme o jogo muda de fase.',
      fileLabel: 'Shadow-of-the-Colossus.iso (4,00 GiB)',
      totalMiB: 4096,
      blockMiB: 128,
      spanSize: 2,
      spanText: 'TOC + Span x2 HTTP/2',
      baseRam: 22,
      seekBtnText: 'Simular leitura de fase (206)',
      initialCached: [0, 1, 7],
      showLan: false,
      endpoint: '/dav/Jogos-PS2/Shadow-of-the-Colossus.iso',
      commands: {
        linux: {
          shell: 'bash (Linux — FUSE + PCSX2)',
          code: 'gio mount dav://127.0.0.1:47832/dav/ && pcsx2-qt "/run/user/$UID/gvfs/dav:host=127.0.0.1,port=47832,ssl=false,prefix=%2Fdav/Shadow-of-the-Colossus.iso"',
          note: 'Monta a biblioteca em espaço de usuário (sem root) e abre a ISO diretamente no PCSX2 lendo apenas os setores requisitados.',
        },
        windows: {
          shell: 'PowerShell (Windows — Unidade Z: + PCSX2)',
          code: 'net use Z: http://127.0.0.1:47832/dav/ /persistent:no; Start-Process "pcsx2-qt.exe" "Z:\\Shadow-of-the-Colossus.iso"',
          note: 'Mapeia a pasta da nuvem na letra Z: pelo cliente WebDAV nativo do Windows e inicia a ISO no PCSX2 ou OPL na LAN.',
        },
        macos: {
          shell: 'zsh (macOS — Finder WebDAV + PCSX2)',
          code: 'osascript -e \'mount volume "http://127.0.0.1:47832/dav/"\' && open -a PCSX2 "/Volumes/dav/Shadow-of-the-Colossus.iso"',
          note: 'Monta o volume WebDAV no Finder sem extensões de kernel e carrega a imagem no PCSX2 com cache LRU local.',
        },
      },
    },
    webdav: {
      title: 'Pasta da nuvem montada como unidade WebDAV nativa',
      desc: 'Navegue por dezenas de gigabytes no explorador de arquivos do sistema. Nenhum arquivo ocupa espaço no SSD até o instante em que você abre ou edita.',
      fileLabel: 'Drive-Projetos/Arquivos-Brutos.tar (4,00 GiB)',
      totalMiB: 4096,
      blockMiB: 128,
      spanSize: 2,
      spanText: 'WebDAV O(1) / PutRAMOnly',
      baseRam: 19,
      seekBtnText: 'Ler arquivo (PROPFIND + 206)',
      initialCached: [0, 3],
      showLan: false,
      endpoint: '/dav/Drive-Projetos/Arquivos-Brutos.tar',
      commands: {
        linux: {
          shell: 'bash (Linux — gio mount)',
          code: 'gio mount dav://127.0.0.1:47832/dav/',
          note: 'A pasta aparece imediatamente no Nautilus, Dolphin ou Thunar como unidade de rede montada pelo usuário.',
        },
        windows: {
          shell: 'CMD / PowerShell (Windows — Unidade Z:)',
          code: 'net use Z: http://127.0.0.1:47832/dav/ /persistent:no',
          note: 'Cria a unidade Z: no Explorador de Arquivos do Windows usando apenas o cliente WebDAV nativo do sistema.',
        },
        macos: {
          shell: 'zsh (macOS — Finder)',
          code: 'osascript -e \'mount volume "http://127.0.0.1:47832/dav/"\'',
          note: 'Equivale a Finder > Ir > Conectar ao Servidor (Cmd+K) apontando para o servidor WebDAV local do DriveSync.',
        },
      },
    },
    media: {
      title: 'Streaming de vídeo 4K com seek instantâneo e Link LAN + QR Code',
      desc: 'Abra filmes em 4K direto da nuvem no MPV, VLC ou Smart TV na mesma rede Wi-Fi. Avançar na linha do tempo dispara apenas o trecho solicitado em HTTP 206.',
      fileLabel: 'Filmes/Duna-4K-HDR.mkv (8,00 GiB)',
      totalMiB: 8192,
      blockMiB: 256,
      spanSize: 3,
      spanText: 'Seek 4K / Link LAN + QR',
      baseRam: 24,
      seekBtnText: 'Avançar na timeline (Seek 4K)',
      initialCached: [0, 1, 14, 15],
      showLan: true,
      endpoint: '/stream/Filmes/Duna-4K-HDR.mkv',
      commands: {
        linux: {
          shell: 'bash (Linux — MPV / VLC)',
          code: 'mpv "http://192.168.1.42:47832/stream/Filmes/Duna-4K-HDR.mkv?token=ds_lan_9f2a"',
          note: 'O MPV lê o índice MKV nos primeiros 2 MiB e usa HTTP Byte-Range ao pular para qualquer minuto do filme.',
        },
        windows: {
          shell: 'PowerShell (Windows — VLC)',
          code: 'vlc.exe "http://192.168.1.42:47832/stream/Filmes/Duna-4K-HDR.mkv?token=ds_lan_9f2a"',
          note: 'Funciona no VLC, MPV ou navegador da Smart TV na mesma rede Wi-Fi usando o token temporário da sessão.',
        },
        macos: {
          shell: 'zsh (macOS — VLC / IINA)',
          code: 'open -a VLC "http://192.168.1.42:47832/stream/Filmes/Duna-4K-HDR.mkv?token=ds_lan_9f2a"',
          note: 'Escaneie o QR Code ao lado com a câmera do celular ou tablet para abrir o vídeo na mesma rede LAN.',
        },
      },
    },
  };

  let currentScenario = 'pc';
  let currentCmdOS = initialOS.startsWith('macos')
    ? 'macos'
    : initialOS === 'linux'
      ? 'linux'
      : 'windows';
  let cachedBlocks = new Set([0, 1, 2, 3, 10]);
  let activeBlock = 10;
  let activeSpan = [10];
  let logEntries = [];

  let volumeApi = null;
  if (volume3dContainer) {
    volumeApi = createBlockVolumeScene(volume3dContainer, (clickedIndex) => {
      triggerBlockRead(clickedIndex);
    });
  }

  const formatGiB = (mib) => `${(mib / 1024).toFixed(2).replace('.', ',')} GiB`;

  const renderLog = () => {
    if (!logEl) return;
    logEl.innerHTML = '';
    for (const entry of logEntries.slice(0, 4)) {
      const row = document.createElement('div');
      row.className = 'stream-log-entry';

      const left = document.createElement('span');
      left.className = 'stream-log-req';
      left.textContent = entry.req;

      const right = document.createElement('span');
      right.className = `stream-log-code ${entry.isMiss ? 'is-range' : ''}`.trim();
      right.textContent = entry.status;

      row.append(left, right);
      logEl.appendChild(row);
    }
  };

  const renderCommand = () => {
    const cfg = SCENARIOS[currentScenario];
    const cmd = cfg.commands[currentCmdOS];
    osBtns.forEach((btn) => {
      const active = btn.getAttribute('data-cmd-os') === currentCmdOS;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
    });
    if (cmdShellEl) cmdShellEl.textContent = cmd.shell;
    if (cmdCodeEl) cmdCodeEl.textContent = cmd.code;
    if (cmdNoteEl) cmdNoteEl.textContent = cmd.note;
  };

  const renderBlocksAndMetrics = (lastHit = true) => {
    const cfg = SCENARIOS[currentScenario];
    const spanSet = new Set(activeSpan);
    blockGrid.innerHTML = '';

    for (let i = 0; i < TOTAL_BLOCKS; i += 1) {
      const cell = document.createElement('button');
      cell.type = 'button';
      cell.className = 'block-cell';

      let stateDesc = 'Somente na nuvem (0 B locais)';
      if (i === 0) {
        cell.classList.add('is-prefetch');
        stateDesc = 'Header Prefetch 2 MiB';
      } else if (i === activeBlock || spanSet.has(i)) {
        cell.classList.add('is-reading');
        stateDesc = 'Rajada Span HTTP 206';
      } else if (cachedBlocks.has(i)) {
        cell.classList.add('is-cached');
        stateDesc = 'Cache L1 RAM / LRU';
      }

      cell.setAttribute('aria-label', `Setor ${i + 1} de ${TOTAL_BLOCKS}: ${stateDesc}`);
      cell.title = `Setor #${i + 1} (${i * cfg.blockMiB}–${(i + 1) * cfg.blockMiB} MiB): ${stateDesc}`;
      cell.addEventListener('click', () => triggerBlockRead(i));
      blockGrid.appendChild(cell);
    }

    if (volumeApi) {
      volumeApi.syncBlocks(cachedBlocks, activeBlock, activeSpan);
    }

    const extraCachedCount = Math.max(0, cachedBlocks.size - 1);
    const localMiB = 2 + extraCachedCount * 42;
    const savedPct = Math.max(0, 100 - (localMiB / cfg.totalMiB) * 100);
    const ramMiB = cfg.baseRam + Math.min(8, Math.floor(extraCachedCount / 2));

    if (diskEl) diskEl.textContent = `${localMiB} MiB / ${formatGiB(cfg.totalMiB)}`;
    if (savedEl) savedEl.textContent = `${savedPct.toFixed(1).replace('.', ',')}%`;
    if (ramEl) ramEl.textContent = `${ramMiB} MiB`;
    if (latencyEl) {
      latencyEl.textContent = lastHit ? '0,9 ms (L1 HIT)' : '34 ms (Span 206)';
    }
  };

  const triggerBlockRead = (targetIndex) => {
    const cfg = SCENARIOS[currentScenario];
    const wasCached = cachedBlocks.has(targetIndex);
    activeBlock = targetIndex;

    // Coalesce contiguous blocks into a single HTTP/2 span fetch on miss
    const span = [targetIndex];
    if (!wasCached && cfg.spanSize > 1) {
      for (let step = 1; step < cfg.spanSize; step += 1) {
        const next = targetIndex + step;
        if (next < TOTAL_BLOCKS && !cachedBlocks.has(next)) {
          span.push(next);
        }
      }
    }
    activeSpan = span;
    span.forEach((b) => cachedBlocks.add(b));

    while (cachedBlocks.size > 12) {
      let removed = false;
      for (const idx of cachedBlocks) {
        if (idx !== 0 && !span.includes(idx)) {
          cachedBlocks.delete(idx);
          removed = true;
          break;
        }
      }
      if (!removed) break;
    }

    const startByte = targetIndex * cfg.blockMiB * 1024 * 1024;
    const endByte = startByte + span.length * 1048576 - 1;
    logEntries.unshift({
      req: `GET ${cfg.endpoint} bytes=${startByte}-${endByte}`,
      status: wasCached
        ? '206 L1 RAM HIT (0,9 ms)'
        : `206 Span x${span.length} -> L1 (34 ms)`,
      isMiss: !wasCached,
    });

    renderBlocksAndMetrics(wasCached);
    renderLog();
  };

  const applyScenario = (key) => {
    const cfg = SCENARIOS[key];
    if (!cfg) return;
    currentScenario = key;
    cachedBlocks = new Set(cfg.initialCached);
    activeBlock = cfg.initialCached[cfg.initialCached.length - 1] || 1;
    activeSpan = [activeBlock];

    scenarioTabs.forEach((tab) => {
      const active = tab.getAttribute('data-stream-scenario') === key;
      tab.classList.toggle('is-active', active);
      tab.setAttribute('aria-selected', active ? 'true' : 'false');
    });

    if (titleEl) titleEl.textContent = cfg.title;
    if (descEl) descEl.textContent = cfg.desc;
    if (fileEl) fileEl.textContent = cfg.fileLabel;
    if (spanReadoutEl) spanReadoutEl.textContent = cfg.spanText;
    if (seekLabel) seekLabel.textContent = cfg.seekBtnText;
    if (lanPanel) lanPanel.classList.toggle('is-visible', Boolean(cfg.showLan));

    logEntries = [
      {
        req: `PREFETCH ${cfg.endpoint} bytes=0-2097151`,
        status: '206 Header 2 MiB',
        isMiss: false,
      },
      {
        req: `GET ${cfg.endpoint} bytes=${activeBlock * cfg.blockMiB * 1048576}-${activeBlock * cfg.blockMiB * 1048576 + 1048575}`,
        status: '206 L1 RAM HIT (0,9 ms)',
        isMiss: false,
      },
    ];

    renderBlocksAndMetrics(true);
    renderLog();
    renderCommand();
  };

  scenarioTabs.forEach((tab) => {
    tab.addEventListener('click', () => {
      const key = tab.getAttribute('data-stream-scenario');
      if (key) applyScenario(key);
    });
  });

  osBtns.forEach((btn) => {
    btn.addEventListener('click', () => {
      const os = btn.getAttribute('data-cmd-os');
      if (os) {
        currentCmdOS = os;
        renderCommand();
      }
    });
  });

  if (seekBtn) {
    seekBtn.addEventListener('click', () => {
      const candidates = [];
      for (let i = 1; i < TOTAL_BLOCKS; i += 1) {
        if (!cachedBlocks.has(i)) candidates.push(i);
      }
      const nextIdx =
        candidates.length > 0
          ? candidates[Math.floor(Math.random() * candidates.length)]
          : 1 + ((activeBlock + 5) % (TOTAL_BLOCKS - 1));
      triggerBlockRead(nextIdx);
    });
  }

  if (resetBtn) {
    resetBtn.addEventListener('click', () => {
      const cfg = SCENARIOS[currentScenario];
      cachedBlocks = new Set([0]);
      activeBlock = 0;
      activeSpan = [0];
      logEntries.unshift({
        req: `LRU FLUSH ${cfg.endpoint}`,
        status: 'Cache limpo (2 MiB)',
        isMiss: false,
      });
      renderBlocksAndMetrics(true);
      renderLog();
      showToast('Cache LRU zerado. Apenas o Header Prefetch de 2 MiB permaneceu em disco.');
    });
  }

  if (copyBtn) {
    copyBtn.addEventListener('click', async () => {
      const text = cmdCodeEl ? cmdCodeEl.textContent || '' : '';
      if (!text) return;
      try {
        await navigator.clipboard.writeText(text);
        if (copyLabel) copyLabel.textContent = 'Copiado';
        showToast('Comando copiado para a área de transferência.');
        window.setTimeout(() => {
          if (copyLabel) copyLabel.textContent = 'Copiar comando';
        }, 1800);
      } catch {
        showToast('Não foi possível copiar automaticamente. Selecione o texto no bloco acima.');
      }
    });
  }

  applyScenario('pc');
}

/* Interactive Auto-Adaptive Hardware Profiles (v3.1 Architecture) */
function initMemoryProfiles() {
  const buttons = Array.from(document.querySelectorAll('[data-ram-profile]'));
  const nameEl = document.getElementById('profile-name');
  const ramEl = document.getElementById('profile-ram-target');
  const summaryEl = document.getElementById('profile-summary');
  const barEl = document.getElementById('profile-ram-bar');
  const spanEl = document.getElementById('profile-span');
  const workersEl = document.getElementById('profile-workers');
  const cacheEl = document.getElementById('profile-cache');
  const prefetchEl = document.getElementById('profile-prefetch');

  const PROFILES = {
    ultra_low: {
      name: 'Perfil Ultra-Low (2 núcleos / até 4 GB)',
      ram: 'L1 RAM: 24 MiB',
      summary:
        'Protege notebooks de entrada e máquinas de 4 GB contra OOM mantendo GOMEMLIMIT enxuto, Span de 2 blocos e Zero dupla escrita em disco.',
      barPct: 22,
      span: '2 MiB / chamada (-50% API)',
      workers: '4 blocos em paralelo',
      cache: '24 MiB RAM + 6 GiB VFS',
      prefetch: '2 → 6 MiB conservador',
    },
    mid_gamer: {
      name: 'Perfil Mid Gamer (4 núcleos / 8 GB)',
      ram: 'L1 RAM: 160 MiB',
      summary:
        'Calibrado para a maioria dos PCs e notebooks gamers de 4 núcleos e 8 GB: agrupa 4 blocos contíguos por chamada HTTP/2, ativa mmap no rclone e mantém loadings curtos sem competir com o jogo.',
      barPct: 52,
      span: '4 MiB / chamada (-75% API)',
      workers: '8 blocos em paralelo',
      cache: '160 MiB RAM + 16 GiB VFS',
      prefetch: '3 → 10 MiB + mmap ativo',
    },
    high_gamer: {
      name: 'Perfil High Gamer (6 núcleos / 16 GB)',
      ram: 'L1 RAM: 384 MiB',
      summary:
        'Ideal para desktops e notebooks de 6 núcleos e 16 GB: mantém bibliotecas inteiras de assets quentes em RAM com 16 blocos paralelos por Range e pré-aquecimento agressivo de boot.',
      barPct: 78,
      span: '4 MiB / chamada (-75% API)',
      workers: '16 blocos em paralelo',
      cache: '384 MiB RAM + 32 GiB VFS',
      prefetch: '4 → 16 MiB + mmap ativo',
    },
    enthusiast: {
      name: 'Perfil Workstation (8+ núcleos / 24 GB+)',
      ram: 'L1 RAM: 640 MiB',
      summary:
        'Máxima taxa de transferência em fibra óptica e LAN Gigabit: coalescência de 8 MiB por requisição HTTP/2 (-87% chamadas) e 24 blocos paralelos com leitura quase instantânea.',
      barPct: 96,
      span: '8 MiB / chamada (-87% API)',
      workers: '24 blocos em paralelo',
      cache: '640 MiB RAM + 64 GiB VFS',
      prefetch: '6 → 24 MiB + mmap ativo',
    },
  };

  const applyProfile = (key) => {
    const p = PROFILES[key];
    if (!p) return;

    buttons.forEach((btn) => {
      const active = btn.getAttribute('data-ram-profile') === key;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
    });

    if (nameEl) nameEl.textContent = p.name;
    if (ramEl) ramEl.textContent = p.ram;
    if (summaryEl) summaryEl.textContent = p.summary;
    if (barEl) barEl.style.width = `${p.barPct}%`;
    if (spanEl) spanEl.textContent = p.span;
    if (workersEl) workersEl.textContent = p.workers;
    if (cacheEl) cacheEl.textContent = p.cache;
    if (prefetchEl) prefetchEl.textContent = p.prefetch;
  };

  buttons.forEach((btn) => {
    btn.addEventListener('click', () => {
      const key = btn.getAttribute('data-ram-profile');
      if (key) applyProfile(key);
    });
  });

  applyProfile('mid_gamer');
}

/* Interactive Drive Master Luiz Toggle (Light-Ground High Contrast Palette) */
function initMasterDiagram() {
  const luizNode = document.getElementById('svg-node-luiz');
  if (!luizNode) return;

  let luizAllowed = false;
  const toggleLuiz = () => {
    luizAllowed = !luizAllowed;
    luizNode.setAttribute('aria-pressed', luizAllowed ? 'true' : 'false');

    const rect = document.getElementById('svg-luiz-rect');
    const avatar = document.getElementById('svg-luiz-avatar');
    const title = document.getElementById('svg-luiz-title');
    const sub = document.getElementById('svg-luiz-sub');
    const arrow = document.getElementById('svg-path-luiz');
    const sum2 = document.getElementById('svg-master-summary-2');

    if (luizAllowed) {
      if (rect) {
        rect.setAttribute('fill', '#e6f6f0');
        rect.setAttribute('stroke', '#047857');
        rect.removeAttribute('stroke-dasharray');
      }
      if (avatar) avatar.setAttribute('fill', '#047857');
      if (title) title.textContent = 'Luiz (Aceito — clique)';
      if (sub) {
        sub.textContent = 'Recebendo arquivos dele também';
        sub.setAttribute('fill', '#047857');
      }
      if (arrow) {
        arrow.setAttribute('stroke', '#047857');
        arrow.removeAttribute('stroke-dasharray');
        arrow.setAttribute('marker-end', 'url(#g-green)');
      }
      if (sum2) sum2.textContent = 'de João, Ana e Luiz, mantendo';
      showToast('Luiz liberado no exemplo: os arquivos dele passam a sincronizar neste PC.');
    } else {
      if (rect) {
        rect.setAttribute('fill', '#fdecec');
        rect.setAttribute('stroke', '#b91c1c');
        rect.setAttribute('stroke-dasharray', '5 3');
      }
      if (avatar) avatar.setAttribute('fill', '#b91c1c');
      if (title) title.textContent = 'Luiz (Pausado — clique)';
      if (sub) {
        sub.textContent = 'Isolado apenas na nuvem';
        sub.setAttribute('fill', '#b91c1c');
      }
      if (arrow) {
        arrow.setAttribute('stroke', '#b91c1c');
        arrow.setAttribute('stroke-dasharray', '5 3');
        arrow.setAttribute('marker-end', 'url(#g-red)');
      }
      if (sum2) sum2.textContent = 'de João e Ana, mantendo';
      showToast('Luiz pausado no exemplo: os arquivos dele continuam intactos apenas no Drive.');
    }
  };

  luizNode.addEventListener('click', toggleLuiz);
  luizNode.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      toggleLuiz();
    }
  });
  const toggleBtn = document.getElementById('master-toggle-luiz-btn');
  if (toggleBtn) {
    toggleBtn.addEventListener('click', toggleLuiz);
  }
}

/* Interactive Catalog of 45 Real DriveSync Features */
const FEATURE_CATEGORIES = {
  sync: 'Sincronização & Master',
  streaming: 'Streaming & Jogos',
  services: 'Multi-Serviços',
  branches: 'Branches & Git',
  security: 'Segurança & Cofre E2E',
  performance: 'Desempenho & Ferramentas',
};

const FEATURES_CATALOG = [
  // Sincronização & Master (8)
  {
    cat: 'sync',
    title: 'Sincronização bidirecional em tempo real',
    desc: 'Monitora alterações locais via fsnotify e mantém pastas sincronizadas entre PC, Mac e celular.',
    meta: 'Windows, Linux, macOS e Android',
  },
  {
    cat: 'sync',
    title: 'Modo Drive Master com filtro por remetente',
    desc: 'Escolha receber de todos, apenas de participantes aprovados ou pausar um remetente específico no seu aparelho.',
    meta: 'Google Drive para equipes',
  },
  {
    cat: 'sync',
    title: 'Convite rápido por código DS-XXXX-XXXX',
    desc: 'Compartilhe pastas colaborativas com um código curto que configura a conexão em um clique.',
    meta: 'Desktop e Android',
  },
  {
    cat: 'sync',
    title: 'Proteção keep_local contra exclusões na nuvem',
    desc: 'Se alguém apagar um arquivo no Drive, sua cópia já baixada continua intacta por padrão.',
    meta: 'Padrão em todas as pastas',
  },
  {
    cat: 'sync',
    title: 'Quarentena segura de arquivos removidos',
    desc: 'Modo opcional de espelhamento que move exclusões para uma quarentena recuperável antes de apagar.',
    meta: 'Configurável por pasta',
  },
  {
    cat: 'sync',
    title: 'Descoberta automática de pastas da conta',
    desc: 'Ao entrar com o mesmo Google em outro aparelho, o app lista suas pastas e pergunta onde salvar cada uma.',
    meta: 'Multi-dispositivo',
  },
  {
    cat: 'sync',
    title: 'Reconciliação inteligente sem duplicar arquivos',
    desc: 'Reaproveita pastas existentes e pareia arquivos idênticos por hash MD5 sem gerar cópias redundantes.',
    meta: 'Motor Go e Kotlin Android',
  },
  {
    cat: 'sync',
    title: 'Autoria e progresso visível por arquivo',
    desc: 'Mostra exatamente quem enviou cada arquivo e o status individual na fila de envio ou download.',
    meta: 'Aba Pastas e Atividade',
  },

  // Streaming & Jogos (12)
  {
    cat: 'streaming',
    title: 'Span Coalescing HTTP/2 (2 a 8 MiB por chamada)',
    desc: 'Agrupa blocos contíguos em uma única requisição à nuvem, cortando 50% a 87% das chamadas durante telas de loading.',
    meta: 'Arquitetura v3.1',
  },
  {
    cat: 'streaming',
    title: 'Transporte HTTP/2 dedicado e QoS Game-First',
    desc: 'Isola as conexões TCP/HTTP/2 de leitura dos jogos e pausa uploads de fundo durante rajadas de loading.',
    meta: 'Zero Head-of-Line Blocking',
  },
  {
    cat: 'streaming',
    title: 'Access-Pattern Learning (ordem real de boot)',
    desc: 'Registra nos primeiros 120s quais arquivos cada jogo abre e pré-aquece essa sequência exata na próxima sessão.',
    meta: 'Merge automático de traces',
  },
  {
    cat: 'streaming',
    title: 'Servidor HTTP Byte-Range (206 Partial Content)',
    desc: 'Entrega apenas os trechos requisitados pelo player ou emulador, sem baixar arquivos de vários gigabytes.',
    meta: 'Motor drivesyncd',
  },
  {
    cat: 'streaming',
    title: 'Cache L1 RAM Zero-Allocation desacoplado do disco',
    desc: 'Atende blocos quentes direto da memória a 178+ MiB/s sem escrita duplicada em SSD (PutRAMOnly).',
    meta: '24 a 640 MiB auto-ajustados',
  },
  {
    cat: 'streaming',
    title: 'Header + Footer Pre-Warm para ISOs e vídeos',
    desc: 'Pré-carrega instantaneamente o cabeçalho ISO-9660/UDF e índices MKV/MP4 para abertura sem travamentos.',
    meta: 'PCSX2, RPCS3, MPV e VLC',
  },
  {
    cat: 'streaming',
    title: 'Suporte nativo a jogos de PC (Wine/nativo) e pastas JB de PS3',
    desc: 'Monta overlay gravável leve apenas para saves e .ini enquanto executa pastas completas de PC e PS3 (EBOOT.BIN) direto da nuvem.',
    meta: 'PC Windows, Wine, PS2 e PS3',
  },
  {
    cat: 'streaming',
    title: 'Servidor WebDAV local para montar como unidade',
    desc: 'Monte pastas da nuvem como unidade Z: no Windows, FUSE/GVFS no Linux ou volume no Finder do macOS.',
    meta: 'Windows, Linux e macOS',
  },
  {
    cat: 'streaming',
    title: 'Link LAN temporário com QR Code',
    desc: 'Compartilhe mídia 4K ou documentos na rede Wi-Fi local com token por sessão e expiração controlada.',
    meta: 'Smart TV, celular e LAN',
  },
  {
    cat: 'streaming',
    title: 'Modo Gamer Live com saves isolados por jogador',
    desc: 'Perfis individuais em Jogos/Saves/<Jogador>/ com snapshots automáticos para vários amigos jogarem nos mesmos PCs.',
    meta: 'Perfis isolados + snapshots',
  },
  {
    cat: 'streaming',
    title: 'Modo Biblioteca Grande (até 32 GiB por arquivo)',
    desc: 'Libera opcionalmente arquivos de até 32 GiB por pasta com upload resumível em chunks de 4 MiB.',
    meta: 'Upload resumível em 4 MiB',
  },
  {
    cat: 'streaming',
    title: 'Catálogo de jogos gratuitos/open-source e emuladores oficiais',
    desc: 'Curadoria integrada de jogos livres e emuladores portáteis oficiais prontos para uso local ou via streaming WebDAV.',
    meta: '100% livre e portátil',
  },

  // Multi-Serviços (7)
  {
    cat: 'services',
    title: 'Google Drive API v3 nativa com OAuth PKCE',
    desc: 'Login direto pelo navegador sem servidores intermediários e suporte a importação de perfil rclone.',
    meta: 'Desktop e Mobile',
  },
  {
    cat: 'services',
    title: 'Conector GitHub integrado',
    desc: 'Sincronize e acompanhe repositórios GitHub junto às suas pastas de trabalho.',
    meta: 'Código e equipes',
  },
  {
    cat: 'services',
    title: 'Conector GitLab (Cloud e Self-Hosted)',
    desc: 'Compatível com GitLab.com e instâncias privadas hospedadas na infraestrutura da equipe.',
    meta: 'Token e HTTPS',
  },
  {
    cat: 'services',
    title: 'Buckets AWS S3, Cloudflare R2, MinIO e Backblaze B2',
    desc: 'Armazenamento compatível com protocolo S3 para backups frios, ativos pesados e bibliotecas de mídia.',
    meta: 'Protocolo S3 compatível',
  },
  {
    cat: 'services',
    title: 'Cliente WebDAV, Nextcloud e OwnCloud',
    desc: 'Conecte sua própria nuvem privada ao lado das contas comerciais na mesma barra lateral.',
    meta: 'Nuvem própria',
  },
  {
    cat: 'services',
    title: 'Dropbox, Microsoft OneDrive e SFTP/NAS LAN',
    desc: 'Centralize contas pessoais, Microsoft 365 e servidores domésticos via SFTP na rede local.',
    meta: 'Multi-nuvem e NAS',
  },
  {
    cat: 'services',
    title: 'Ponte Rclone (70+ provedores) e Webhooks',
    desc: 'Reaproveita perfis do rclone.conf e dispara alertas em tempo real para Discord, Slack e Telegram.',
    meta: 'Extensibilidade',
  },

  // Branches & Git (6)
  {
    cat: 'branches',
    title: 'Grafo visual interativo de Branches estilo ERD',
    desc: 'Canvas arrastável com curvas Bézier, ortogonais ou retas, zoom, auto-layout e inspetor lateral.',
    meta: 'Aba Grafo & Branches',
  },
  {
    cat: 'branches',
    title: 'Branch e pasta pessoal automática por membro',
    desc: 'Cada participante recebe uma pasta pessoal sincronizada com main e protegida por autoria no backend.',
    meta: 'Sem sobrescrever colegas',
  },
  {
    cat: 'branches',
    title: 'Merge Requests colaborativos com votação',
    desc: 'Subir mudanças para main em pastas compartilhadas exige pelo menos 3 votos únicos registrados na nuvem.',
    meta: '.drivesync/merge-votes',
  },
  {
    cat: 'branches',
    title: 'Branches conjuntas automáticas entre dois colegas',
    desc: 'Quando duas pessoas aceitam trabalhar juntas, o DriveSync cria uma branch dedicada sem travar a main.',
    meta: 'Colaboração fluida',
  },
  {
    cat: 'branches',
    title: 'Detecção automática de stacks de código',
    desc: 'Identifica projetos Node/TS, Go, Python, Rust, Java/Kotlin, .NET, PHP, C/C++ e Docker com selo PROJ.',
    meta: 'Análise de pasta',
  },
  {
    cat: 'branches',
    title: 'Paleta personalizável e abas por pasta no diagrama',
    desc: 'Alterne entre projetos na barra inferior do grafo e personalize cores de linhas, fundo e branches.',
    meta: 'Detalhes do Diagrama',
  },

  // Segurança & Cofre E2E (6)
  {
    cat: 'security',
    title: 'Cofre criptografado ponta a ponta (E2E) opcional',
    desc: 'Cifra documentos sensíveis localmente antes do envio para que a nuvem veja apenas blocos cifrados.',
    meta: 'Cifragem local',
  },
  {
    cat: 'security',
    title: 'Cofre local de credenciais e SQLite 0600',
    desc: 'Tokens OAuth protegidos em arquivo local restrito e banco SQLite com permissão exclusiva do usuário.',
    meta: 'Hardening local',
  },
  {
    cat: 'security',
    title: 'Bloqueio contra Path Traversal em nomes remotos',
    desc: 'Valida estritamente caminhos vindos da nuvem impedindo escrita fora da pasta sincronizada.',
    meta: 'Motor Go validado',
  },
  {
    cat: 'security',
    title: 'Token de API local via variável de ambiente',
    desc: 'Passagem por DRIVESYNC_TOKEN sem expor segredos em ps aux e comparação em tempo constante.',
    meta: 'Isolamento IPC',
  },
  {
    cat: 'security',
    title: 'Sandbox de janela e origem restrita no WebSocket',
    desc: 'Interface isolada com sandbox ativo, validação de Origin local e verificação oficial de URLs de update.',
    meta: 'Desktop seguro',
  },
  {
    cat: 'security',
    title: 'Trava rígida de upload de 4 GiB por arquivo',
    desc: 'Bloqueia envios gigantes antes de consumir sua banda, exibindo alerta claro na aba de Atividade.',
    meta: 'Desktop e Android',
  },

  // Desempenho & Ferramentas (6)
  {
    cat: 'performance',
    title: 'Modo Nativo Linux em GTK3 + Cairo + Go',
    desc: 'Interface nativa sem navegador embutido consumindo ~83 MiB aberta, ~29 MiB na bandeja e ~15 MiB em daemon.',
    meta: 'Linux nativo',
  },
  {
    cat: 'performance',
    title: 'Perfis auto-adaptativos por CPU e RAM física',
    desc: 'Detecta 2 a 8+ núcleos e 4 a 32 GB de RAM em Windows, Linux e macOS, ajustando GC, cache L1 e paralelismo sozinho.',
    meta: 'Ultra-Low a Workstation',
  },
  {
    cat: 'performance',
    title: 'Atualizador integrado com verificação SemVer',
    desc: 'Consulta o GitHub Releases, notifica novas versões e aplica a atualização direto pelo botão no app.',
    meta: 'Windows, Linux, macOS e Android',
  },
  {
    cat: 'performance',
    title: 'Desinstalador seguro preservando seus arquivos',
    desc: 'Remove aplicativo e atalhos com opção de manter ou limpar configurações sem tocar nas suas pastas.',
    meta: 'Desktop, menu Linux e Android',
  },
  {
    cat: 'performance',
    title: 'Ponte Waybar, systemd --user, GameMode e Android SAF',
    desc: 'Atualiza barras Linux/Waybar, aciona gamemoderun e cache de shaders no Linux e usa SAF nativo no Android.',
    meta: 'Integração nativa de SO',
  },
  {
    cat: 'performance',
    title: 'Edição Portátil Windows e Kit Pendrive Plug & Play',
    desc: 'Roda no Windows sem instalador nem permissão de administrador e gera kits USB com scripts para Windows, Linux e macOS.',
    meta: 'Sem admin / sem root / sem sudo',
  },
];

function initFeatureCatalog() {
  const listEl = document.getElementById('feature-catalog-list');
  const countEl = document.getElementById('feature-count');
  const emptyEl = document.getElementById('feature-empty');
  const expandWrap = document.getElementById('feature-expand-wrap');
  const expandBtn = document.getElementById('feature-expand-btn');
  const searchInput = document.getElementById('feature-search');
  const clearBtn = document.getElementById('feature-clear-btn');
  const pills = Array.from(document.querySelectorAll('[data-feature-cat]'));

  if (!listEl) return;

  const INITIAL_VISIBLE = 12;
  let activeCat = 'all';
  let query = '';
  let expandedAll = false;

  const normalize = (str) =>
    String(str || '')
      .toLowerCase()
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '');

  const render = () => {
    const q = normalize(query.trim());
    const filtered = FEATURES_CATALOG.filter((item) => {
      const catOk = activeCat === 'all' || item.cat === activeCat;
      if (!catOk) return false;
      if (!q) return true;
      const haystack = normalize(
        `${item.title} ${item.desc} ${item.meta} ${FEATURE_CATEGORIES[item.cat] || ''}`,
      );
      return haystack.includes(q);
    });

    const shouldClamp = activeCat === 'all' && !q && !expandedAll && filtered.length > INITIAL_VISIBLE;
    const visibleItems = shouldClamp ? filtered.slice(0, INITIAL_VISIBLE) : filtered;

    listEl.innerHTML = '';

    for (const item of visibleItems) {
      const card = document.createElement('article');
      card.className = 'catalog-item';

      const top = document.createElement('div');
      top.className = 'catalog-item-top';

      const title = document.createElement('h3');
      title.className = 'catalog-item-title';
      title.textContent = item.title;

      const cat = document.createElement('span');
      cat.className = 'catalog-item-cat';
      cat.textContent = FEATURE_CATEGORIES[item.cat] || '';

      top.append(title, cat);

      const desc = document.createElement('p');
      desc.className = 'catalog-item-desc';
      desc.textContent = item.desc;

      const meta = document.createElement('div');
      meta.className = 'catalog-item-meta';
      meta.textContent = item.meta;

      card.append(top, desc, meta);
      listEl.appendChild(card);
    }

    const total = FEATURES_CATALOG.length;
    if (countEl) {
      countEl.textContent = shouldClamp
        ? `Mostrando ${visibleItems.length} destaques de ${total} funcionalidades`
        : `Mostrando ${filtered.length} de ${total} funcionalidades`;
    }

    if (expandWrap && expandBtn) {
      const showExpandControl = activeCat === 'all' && !q && filtered.length > INITIAL_VISIBLE;
      expandWrap.style.display = showExpandControl ? 'flex' : 'none';
      if (showExpandControl) {
        expandBtn.textContent = expandedAll
          ? 'Recolher para os 12 destaques'
          : `Mostrar todas as ${total} funcionalidades (+${total - INITIAL_VISIBLE})`;
      }
    }

    const isEmpty = filtered.length === 0;
    listEl.style.display = isEmpty ? 'none' : '';
    if (emptyEl) emptyEl.classList.toggle('is-visible', isEmpty);
  };

  if (expandBtn) {
    expandBtn.addEventListener('click', () => {
      expandedAll = !expandedAll;
      render();
    });
  }

  pills.forEach((pill) => {
    pill.addEventListener('click', () => {
      activeCat = pill.getAttribute('data-feature-cat') || 'all';
      pills.forEach((p) => {
        const active = p === pill;
        p.classList.toggle('is-active', active);
        p.setAttribute('aria-selected', active ? 'true' : 'false');
      });
      render();
    });
  });

  if (searchInput) {
    searchInput.addEventListener('input', (e) => {
      query = e.target.value || '';
      render();
    });
  }

  if (clearBtn) {
    clearBtn.addEventListener('click', () => {
      query = '';
      activeCat = 'all';
      if (searchInput) searchInput.value = '';
      pills.forEach((p) => {
        const active = p.getAttribute('data-feature-cat') === 'all';
        p.classList.toggle('is-active', active);
        p.setAttribute('aria-selected', active ? 'true' : 'false');
      });
      render();
      if (searchInput) searchInput.focus();
    });
  }

  render();
}

/* OS Detection Application & GitHub Releases Resolver */
let activeResolvedAssets = {};
let activeOS = detectOS();

function applyDetectedOS(os, resolvedAssets = {}) {
  activeOS = os;
  const primaryKey = primaryKeyForOS(os);
  const cfg = PLATFORM_ASSETS[primaryKey];
  const resolved = resolvedAssets[primaryKey];
  const url = resolved?.url || `${LATEST_DOWNLOAD_BASE}/${cfg.filename}`;
  const filename = resolved?.filename || cfg.filename;
  const tag = resolvedAssets._tag || 'v0.8.0';

  const heroBtn = document.getElementById('hero-download-btn');
  const heroLabel = document.getElementById('hero-download-label');
  const navBtn = document.getElementById('nav-download-btn');
  const hint = document.getElementById('hero-detected-hint');

  const bannerTitle = document.getElementById('detected-os-banner-title');
  const bannerDesc = document.getElementById('detected-os-banner-desc');
  const bannerBtn = document.getElementById('detected-os-banner-btn');
  const bannerLabel = document.getElementById('detected-os-banner-label');

  if (heroBtn) {
    heroBtn.setAttribute('href', url);
    heroBtn.setAttribute('download', filename);
  }
  if (heroLabel) heroLabel.textContent = cfg.heroLabel;
  if (navBtn) {
    navBtn.setAttribute('href', url);
    navBtn.setAttribute('download', filename);
  }
  if (hint) hint.textContent = `${cfg.hint} (${tag})`;

  if (bannerTitle && cfg.bannerTitle) bannerTitle.textContent = cfg.bannerTitle;
  if (bannerDesc && cfg.bannerDesc) bannerDesc.textContent = cfg.bannerDesc;
  if (bannerBtn) {
    bannerBtn.setAttribute('href', url);
    bannerBtn.setAttribute('download', filename);
  }
  if (bannerLabel) bannerLabel.textContent = cfg.heroLabel;

  document.querySelectorAll('[data-platform-card]').forEach((card) => {
    card.classList.toggle('is-recommended', card.getAttribute('data-platform-card') === cfg.cardKey);
  });
}

function bindDownloadAndCopyInteractions() {
  document
    .querySelectorAll(
      'a[data-asset-key], #hero-download-btn, #nav-download-btn, #detected-os-banner-btn',
    )
    .forEach((link) => {
      link.addEventListener('click', () => {
        const file = link.getAttribute('download') || 'instalador';
        showToast(`Iniciando download direto: ${file}`);
      });
    });

  document.querySelectorAll('[data-copy]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const text = btn.getAttribute('data-copy');
      if (!text) return;
      try {
        await navigator.clipboard.writeText(text);
        showToast('Copiado para a área de transferência.');
      } catch {
        showToast('Não foi possível acessar a área de transferência.');
      }
    });
  });
}

async function resolveLatestRelease() {
  let release = null;
  try {
    const cachedRaw = sessionStorage.getItem(CACHE_KEY);
    if (cachedRaw) {
      const parsed = JSON.parse(cachedRaw);
      if (Date.now() - parsed.savedAt < 5 * 60 * 1000) {
        release = parsed.data;
      }
    }
  } catch {
    // Ignore storage read restrictions
  }

  if (!release) {
    try {
      const res = await fetch(LATEST_RELEASE_API, {
        headers: { Accept: 'application/vnd.github+json' },
      });
      if (res.ok) {
        release = await res.json();
        try {
          sessionStorage.setItem(CACHE_KEY, JSON.stringify({ savedAt: Date.now(), data: release }));
        } catch {
          // Ignore storage write restrictions
        }
      }
    } catch {
      // Fallback stays on releases/latest/download links
    }
  }

  if (!release || !Array.isArray(release.assets)) return;

  const tag = release.tag_name || 'v0.8.0';
  document.querySelectorAll('[data-release-tag]').forEach((el) => {
    el.textContent = tag;
  });

  const resolvedMap = { _tag: tag };
  Object.entries(PLATFORM_ASSETS).forEach(([key, cfg]) => {
    if (cfg.pinned) return;
    const asset = release.assets.find((item) => cfg.match(item.name || ''));
    if (!asset) return;

    resolvedMap[key] = {
      url: asset.browser_download_url,
      filename: asset.name,
      size: asset.size,
    };

    document.querySelectorAll(`a[data-asset-key="${key}"]`).forEach((link) => {
      link.setAttribute('href', asset.browser_download_url);
      link.setAttribute('download', asset.name);
    });

    const sizeEl = document.querySelector(`[data-size-label="${key}"]`);
    if (sizeEl && cfg.baseLabel && asset.size) {
      sizeEl.textContent = `${cfg.baseLabel} | ${formatSizeMb(asset.size)}`;
    }
  });

  activeResolvedAssets = resolvedMap;
  applyDetectedOS(activeOS, activeResolvedAssets);
}

/* Bootstrap */
initMobileNav();
initHeroArtifact();
initStreamingLab(activeOS);
initMemoryProfiles();
initMasterDiagram();
initFeatureCatalog();
bindDownloadAndCopyInteractions();
applyDetectedOS(activeOS, activeResolvedAssets);
void refineMacArchAsync(activeOS, (refined) => {
  if (refined !== activeOS) {
    applyDetectedOS(refined, activeResolvedAssets);
  }
});
void resolveLatestRelease();
