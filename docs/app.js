const REPO_OWNER = 'JoaoVitorSteffenDoNascimento';
const REPO_NAME = 'DriveSync';
const LATEST_DOWNLOAD_BASE = `https://github.com/${REPO_OWNER}/${REPO_NAME}/releases/latest/download`;
const LATEST_RELEASE_API = `https://api.github.com/repos/${REPO_OWNER}/${REPO_NAME}/releases/latest`;
const CACHE_KEY = 'drivesync_release_cache_v5';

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
    bannerDesc: 'AppImage universal, além de pacotes .deb, .rpm, .pacman e Modo Nativo GTK3.',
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
  'android-apk': {
    platform: 'android',
    cardKey: 'android',
    filename: 'DriveSync-Android.apk',
    heroLabel: 'Baixar APK para Android',
    bannerTitle: 'Recomendado para o seu dispositivo: Android 7 ou superior',
    bannerDesc: 'Aplicativo nativo com SAF, WorkManager em Wi-Fi e entrada rápida por código.',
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
        if (/apple/i.test(renderer) && !/intel/i.test(renderer)) {
          return 'macos-arm64';
        }
        if (/intel|amd|radeon|nvidia/i.test(renderer)) {
          return 'macos-x64';
        }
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
  if (ua.includes('mac os') || platform.includes('mac')) {
    return guessMacArchSync();
  }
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
    if (arch === 'arm' || arch === 'arm64') {
      onDetected('macos-arm64');
    } else if (arch === 'x86' || arch === 'x86_64') {
      onDetected('macos-x64');
    }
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

/* Mobile Navbar Toggle */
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
}

/* Hero Live Workbench (Sync / Streaming PS2 / Drive Master) */
function initHeroWorkbench() {
  const tabs = Array.from(document.querySelectorAll('[data-wb-mode]'));
  const statusTitle = document.getElementById('wb-status-title');
  const statusMeta = document.getElementById('wb-status-meta');
  const telemetryBox = document.getElementById('wb-telemetry-lines');

  const els = {
    src1Title: document.getElementById('wb-src1-title'),
    src1Sub: document.getElementById('wb-src1-sub'),
    src1Meta: document.getElementById('wb-src1-meta'),
    src2Title: document.getElementById('wb-src2-title'),
    src2Sub: document.getElementById('wb-src2-sub'),
    src2Meta: document.getElementById('wb-src2-meta'),
    engMode: document.getElementById('wb-eng-mode'),
    engPill: document.getElementById('wb-eng-pill'),
    dst1Title: document.getElementById('wb-dst1-title'),
    dst1Sub: document.getElementById('wb-dst1-sub'),
    dst1Meta: document.getElementById('wb-dst1-meta'),
    dst2Title: document.getElementById('wb-dst2-title'),
    dst2Sub: document.getElementById('wb-dst2-sub'),
    dst2Meta: document.getElementById('wb-dst2-meta'),
  };

  const MODES = {
    sync: {
      status: 'Motor drivesyncd ativo',
      meta: 'Daemon 15 MiB | 127.0.0.1:47821',
      src1: ['Google Drive', 'OAuth PKCE direto', 'keep_local ativo'],
      src2: ['GitHub e S3 / R2', '10+ conectores', 'Trava 4 GiB ativa'],
      eng: ['Motor Go + SQLite', 'RAM ~15 MiB'],
      dst1: ['Desktop e Mac', 'Win, Linux, macOS', 'fsnotify em tempo real'],
      dst2: ['Android e LAN', 'SAF + WorkManager', 'Mesma conta Google'],
      lines: [
        { tag: 'SYNC', cls: '', msg: 'Projeto-Web/schema.sql enviado para Google Drive', val: '42 ms' },
        { tag: 'GUARD', cls: 'is-blue', msg: 'keep_local preservou cópia local de Contrato-v3.pdf', val: 'Seguro' },
        { tag: 'LIMIT', cls: 'is-amber', msg: 'Trava 4 GiB validando fila de envio (0 bloqueios)', val: 'OK' },
      ],
    },
    stream: {
      status: 'Servidor HTTP Range + WebDAV ativo',
      meta: 'Cache LRU 130 MiB | Prefetch 2 MiB',
      src1: ['Biblioteca na Nuvem', 'ISOs PS2 e Vídeos 4K', '4,00 GiB remoto'],
      src2: ['Cache LRU Local', 'Somente blocos lidos', '96,8% disco poupado'],
      eng: ['Range 206 + WebDAV', 'RAM ~22 MiB'],
      dst1: ['PCSX2 / OPL', 'Leitura por setor', 'Latência 1,2 ms'],
      dst2: ['Finder / Z: / MPV', 'Unidade de rede', 'Link LAN + QR Code'],
      lines: [
        { tag: 'PREFETCH', cls: 'is-blue', msg: 'Header ISO-9660 carregado (0–2097151 bytes)', val: '2,0 MiB' },
        { tag: 'HTTP 206', cls: '', msg: 'GET /stream/PS2/Shadow.iso bytes=419430400-419561471', val: '1,2 ms HIT' },
        { tag: 'LRU', cls: 'is-amber', msg: 'Disco local em 130 MiB de 4,00 GiB (sem baixar tudo)', val: '96,8% livre' },
      ],
    },
    master: {
      status: 'Drive Master e Grafo de Branches',
      meta: 'Convite DS-4829-KP7M | 3/3 votos',
      src1: ['João e Ana', 'Remetentes aceitos', 'Branches pessoais'],
      src2: ['Luiz (Pausado)', 'Isolado no PC local', 'Intacto no Drive'],
      eng: ['Filtro + Votação', 'RAM ~18 MiB'],
      dst1: ['Branch main', 'Merge Request #14', 'Quórum >= 3 votos'],
      dst2: ['Pasta Pessoal', 'Protegida por autoria', 'Sincronizada com main'],
      lines: [
        { tag: 'MASTER', cls: '', msg: 'Arquivo de Ana aceito e identificado na pasta local', val: 'Recebido' },
        { tag: 'FILTER', cls: 'is-amber', msg: 'Envio de Luiz mantido na nuvem (remetente pausado)', val: 'Filtrado' },
        { tag: 'MERGE', cls: 'is-blue', msg: 'MR #14 atingiu 3 votos únicos e atualizou main', val: 'Aprovado' },
      ],
    },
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

    tabs.forEach((tab) => {
      const active = tab.getAttribute('data-wb-mode') === modeKey;
      tab.classList.toggle('is-active', active);
      tab.setAttribute('aria-selected', active ? 'true' : 'false');
    });

    if (statusTitle) statusTitle.textContent = data.status;
    if (statusMeta) statusMeta.textContent = data.meta;

    if (els.src1Title) els.src1Title.textContent = data.src1[0];
    if (els.src1Sub) els.src1Sub.textContent = data.src1[1];
    if (els.src1Meta) els.src1Meta.textContent = data.src1[2];

    if (els.src2Title) els.src2Title.textContent = data.src2[0];
    if (els.src2Sub) els.src2Sub.textContent = data.src2[1];
    if (els.src2Meta) els.src2Meta.textContent = data.src2[2];

    if (els.engMode) els.engMode.textContent = data.eng[0];
    if (els.engPill) els.engPill.textContent = data.eng[1];

    if (els.dst1Title) els.dst1Title.textContent = data.dst1[0];
    if (els.dst1Sub) els.dst1Sub.textContent = data.dst1[1];
    if (els.dst1Meta) els.dst1Meta.textContent = data.dst1[2];

    if (els.dst2Title) els.dst2Title.textContent = data.dst2[0];
    if (els.dst2Sub) els.dst2Sub.textContent = data.dst2[1];
    if (els.dst2Meta) els.dst2Meta.textContent = data.dst2[2];

    renderTelemetry(data.lines);
  };

  tabs.forEach((tab) => {
    tab.addEventListener('click', () => {
      const mode = tab.getAttribute('data-wb-mode');
      if (mode) applyMode(mode);
    });
  });

  const NODE_HINTS = {
    source: 'Conexão direta via OAuth 2.0 PKCE sem passar por servidores intermediários.',
    secondary: 'Suporte unificado a GitHub, GitLab, S3/R2/MinIO/B2, WebDAV, Dropbox, OneDrive e Rclone.',
    engine: 'Daemon drivesyncd escrito em Go com SQLite WAL (0600) e teto rígido de memória.',
    target1: 'Desktop nativo no Windows, macOS (ARM64 e Intel) e Linux (AppImage, .deb, .rpm, .pacman e GTK3).',
    target2: 'Android com Storage Access Framework (SAF), WorkManager e acesso rápido na rede local.',
  };

  document.querySelectorAll('[data-wb-node]').forEach((node) => {
    node.addEventListener('click', () => {
      const key = node.getAttribute('data-wb-node') || '';
      if (NODE_HINTS[key]) showToast(NODE_HINTS[key]);
    });
  });

  applyMode('sync');
}

/* Interactive Streaming & Games Lab (PS2 / WebDAV / 4K LAN + QR Code) */
function initStreamingLab(initialOS) {
  const scenarioTabs = Array.from(document.querySelectorAll('[data-stream-scenario]'));
  const osBtns = Array.from(document.querySelectorAll('[data-cmd-os]'));
  const blockGrid = document.getElementById('stream-block-grid');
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
    ps2: {
      title: 'ISO de PS2 (4,0 GB) rodando direto no PCSX2 / OPL',
      desc: 'Ao abrir a ISO, o DriveSync baixa apenas os 2 MiB iniciais de tabela de setores (Header Prefetch) e busca o restante em blocos conforme o jogo muda de fase.',
      fileLabel: 'Shadow-of-the-Colossus.iso (4,00 GiB)',
      totalMiB: 4096,
      blockMiB: 128,
      baseRam: 22,
      seekBtnText: 'Simular leitura de fase (HTTP 206)',
      initialCached: [0, 1, 7],
      showLan: false,
      endpoint: '/stream/Jogos-PS2/Shadow-of-the-Colossus.iso',
      commands: {
        linux: {
          shell: 'bash (Linux — GVFS + PCSX2)',
          code: 'gio mount dav://127.0.0.1:47821/webdav/Jogos-PS2 && pcsx2-qt "/run/user/$UID/gvfs/dav:host=127.0.0.1,port=47821,ssl=false,prefix=%2Fwebdav%2FJogos-PS2/Shadow-of-the-Colossus.iso"',
          note: 'Monta a biblioteca do Drive em espaço de usuário (sem root) e abre a ISO diretamente no PCSX2 lendo só os setores necessários.',
        },
        windows: {
          shell: 'PowerShell (Windows — Unidade Z: + PCSX2)',
          code: 'net use Z: http://127.0.0.1:47821/webdav/Jogos-PS2 /persistent:no; Start-Process "pcsx2-qt.exe" "Z:\\Shadow-of-the-Colossus.iso"',
          note: 'Mapeia a pasta da nuvem na letra Z: pelo cliente WebDAV nativo do Windows e inicia a ISO no PCSX2 ou aponta a mesma porta no OPL.',
        },
        macos: {
          shell: 'zsh (macOS — Finder WebDAV + PCSX2)',
          code: 'osascript -e \'mount volume "http://127.0.0.1:47821/webdav/Jogos-PS2"\' && open -a PCSX2 "/Volumes/Jogos-PS2/Shadow-of-the-Colossus.iso"',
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
      baseRam: 19,
      seekBtnText: 'Simular abertura de arquivo (PROPFIND + 206)',
      initialCached: [0, 3],
      showLan: false,
      endpoint: '/webdav/Drive-Projetos/Arquivos-Brutos.tar',
      commands: {
        linux: {
          shell: 'bash (Linux — gio mount)',
          code: 'gio mount dav://127.0.0.1:47821/webdav/Drive-Projetos',
          note: 'A pasta aparece imediatamente no Nautilus, Dolphin ou Thunar como unidade de rede montada pelo usuário.',
        },
        windows: {
          shell: 'CMD / PowerShell (Windows — Unidade Z:)',
          code: 'net use Z: http://127.0.0.1:47821/webdav/Drive-Projetos /persistent:no',
          note: 'Cria a unidade Z: no Explorador de Arquivos do Windows usando apenas o cliente WebDAV nativo do sistema.',
        },
        macos: {
          shell: 'zsh (macOS — Finder)',
          code: 'osascript -e \'mount volume "http://127.0.0.1:47821/webdav/Drive-Projetos"\'',
          note: 'Equivale a Finder > Ir > Conectar ao Servidor (Cmd+K) apontando para o servidor WebDAV local do DriveSync.',
        },
      },
    },
    media: {
      title: 'Streaming de vídeo 4K com seek instantâneo e Link LAN + QR Code',
      desc: 'Abra filmes em 4K direto da nuvem no MPV, VLC ou Smart TV na mesma rede Wi-Fi. Avançar na linha do tempo dispara apenas o bloco solicitado em HTTP 206.',
      fileLabel: 'Filmes/Duna-4K-HDR.mkv (8,00 GiB)',
      totalMiB: 8192,
      blockMiB: 256,
      baseRam: 24,
      seekBtnText: 'Avançar na timeline (Seek 4K)',
      initialCached: [0, 1, 14],
      showLan: true,
      endpoint: '/stream/Filmes/Duna-4K-HDR.mkv',
      commands: {
        linux: {
          shell: 'bash (Linux — MPV / VLC)',
          code: 'mpv "http://192.168.1.42:47821/stream/Filmes/Duna-4K-HDR.mkv?token=ds_lan_9f2a"',
          note: 'O MPV lê o índice MKV nos primeiros 2 MiB e usa HTTP Byte-Range ao pular para qualquer minuto do filme.',
        },
        windows: {
          shell: 'PowerShell (Windows — VLC)',
          code: 'vlc.exe "http://192.168.1.42:47821/stream/Filmes/Duna-4K-HDR.mkv?token=ds_lan_9f2a"',
          note: 'Funciona no VLC, MPV ou navegador da Smart TV na mesma rede Wi-Fi usando o token temporário da sessão.',
        },
        macos: {
          shell: 'zsh (macOS — VLC / IINA)',
          code: 'open -a VLC "http://192.168.1.42:47821/stream/Filmes/Duna-4K-HDR.mkv?token=ds_lan_9f2a"',
          note: 'Você também pode escanear o QR Code ao lado com a câmera do celular ou tablet para abrir na mesma rede LAN.',
        },
      },
    },
  };

  let currentScenario = 'ps2';
  let currentCmdOS = initialOS.startsWith('macos')
    ? 'macos'
    : initialOS === 'linux'
      ? 'linux'
      : 'windows';
  let cachedBlocks = new Set([0, 1, 7]);
  let activeBlock = 7;
  let logEntries = [];

  const formatGiB = (mib) => `${(mib / 1024).toFixed(2).replace('.', ',')} GiB`;

  const renderLog = () => {
    if (!logEl) return;
    logEl.innerHTML = '';
    for (const entry of logEntries.slice(0, 4)) {
      const row = document.createElement('div');
      row.className = 'stream-log-entry';

      const left = document.createElement('span');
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
    blockGrid.innerHTML = '';

    for (let i = 0; i < TOTAL_BLOCKS; i += 1) {
      const cell = document.createElement('button');
      cell.type = 'button';
      cell.className = 'block-cell';

      let stateDesc = 'Somente na nuvem';
      if (i === 0) {
        cell.classList.add('is-prefetch');
        stateDesc = 'Header Prefetch 2 MiB';
      } else if (i === activeBlock) {
        cell.classList.add('is-reading');
        stateDesc = 'Leitura ativa HTTP 206';
      } else if (cachedBlocks.has(i)) {
        cell.classList.add('is-cached');
        stateDesc = 'Em cache LRU local';
      }

      cell.setAttribute('aria-label', `Bloco ${i + 1} de ${TOTAL_BLOCKS}: ${stateDesc}`);
      cell.title = `Bloco #${i + 1} (${i * cfg.blockMiB}–${(i + 1) * cfg.blockMiB} MiB): ${stateDesc}`;
      cell.addEventListener('click', () => triggerBlockRead(i));
      blockGrid.appendChild(cell);
    }

    // Block 0 counts as 2 MiB header prefetch; each additional cached block simulates realistic 48 MiB active working set
    const extraCachedCount = Math.max(0, cachedBlocks.size - 1);
    const localMiB = 2 + extraCachedCount * 48;
    const savedPct = Math.max(0, 100 - (localMiB / cfg.totalMiB) * 100);
    const ramMiB = cfg.baseRam + Math.min(8, Math.floor(extraCachedCount / 2));

    if (diskEl) diskEl.textContent = `${localMiB} MiB / ${formatGiB(cfg.totalMiB)}`;
    if (savedEl) savedEl.textContent = `${savedPct.toFixed(1).replace('.', ',')}%`;
    if (ramEl) ramEl.textContent = `${ramMiB} MiB`;
    if (latencyEl) {
      latencyEl.textContent = lastHit ? '0,9 ms (Cache HIT)' : '38 ms (Range 206)';
    }
  };

  const triggerBlockRead = (targetIndex) => {
    const cfg = SCENARIOS[currentScenario];
    const wasCached = cachedBlocks.has(targetIndex);
    activeBlock = targetIndex;
    cachedBlocks.add(targetIndex);

    // Keep LRU cache bounded visually at 10 blocks max
    if (cachedBlocks.size > 10) {
      for (const idx of cachedBlocks) {
        if (idx !== 0 && idx !== targetIndex) {
          cachedBlocks.delete(idx);
          break;
        }
      }
    }

    const startByte = targetIndex * cfg.blockMiB * 1024 * 1024;
    const endByte = startByte + 131071;
    logEntries.unshift({
      req: `GET ${cfg.endpoint} bytes=${startByte}-${endByte}`,
      status: wasCached ? '206 HIT (0,9 ms)' : '206 Nuvem -> LRU (38 ms)',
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

    scenarioTabs.forEach((tab) => {
      const active = tab.getAttribute('data-stream-scenario') === key;
      tab.classList.toggle('is-active', active);
      tab.setAttribute('aria-selected', active ? 'true' : 'false');
    });

    if (titleEl) titleEl.textContent = cfg.title;
    if (descEl) descEl.textContent = cfg.desc;
    if (fileEl) fileEl.textContent = cfg.fileLabel;
    if (seekLabel) seekLabel.textContent = cfg.seekBtnText;
    if (lanPanel) lanPanel.classList.toggle('is-visible', Boolean(cfg.showLan));

    logEntries = [
      {
        req: `PREFETCH ${cfg.endpoint} bytes=0-2097151`,
        status: '206 Header 2 MiB',
        isMiss: false,
      },
      {
        req: `GET ${cfg.endpoint} bytes=${activeBlock * cfg.blockMiB * 1048576}-${activeBlock * cfg.blockMiB * 1048576 + 131071}`,
        status: '206 HIT (0,9 ms)',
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

  applyScenario('ps2');
}

/* Interactive Memory Profiles Selector */
function initMemoryProfiles() {
  const buttons = Array.from(document.querySelectorAll('[data-ram-profile]'));
  const nameEl = document.getElementById('profile-name');
  const ramEl = document.getElementById('profile-ram-target');
  const summaryEl = document.getElementById('profile-summary');
  const barEl = document.getElementById('profile-ram-bar');
  const workersEl = document.getElementById('profile-workers');
  const cacheEl = document.getElementById('profile-cache');
  const prefetchEl = document.getElementById('profile-prefetch');
  const idealEl = document.getElementById('profile-ideal');

  const PROFILES = {
    ultralight: {
      name: 'Perfil Ultra-Leve',
      ram: 'Alvo ~60–95 MiB',
      summary:
        'Minimiza buffers em RAM e executa uma transferência por vez com liberação frequente de memória para o sistema operacional.',
      barPct: 36,
      workers: '1 worker dedicado',
      cache: '128 MiB em disco',
      prefetch: '1 MiB conservador',
      ideal: 'Notebooks 4 GB / PCs antigos',
    },
    balanced: {
      name: 'Perfil Equilibrado',
      ram: 'Alvo ~83–150 MiB',
      summary:
        'Configuração padrão para notebooks e desktops de uso diário, equilibrando sincronização paralela e streaming fluido de jogos e vídeos.',
      barPct: 56,
      workers: '3 paralelos',
      cache: '512 MiB em disco',
      prefetch: '2 MiB automático',
      ideal: 'Desktop 8 GB+ / PCSX2',
    },
    performance: {
      name: 'Perfil Performance',
      ram: 'Teto até 250 MiB',
      summary:
        'Maximiza paralelismo de rede e tamanho de janela de cache para equipes com milhares de arquivos e transferências em LAN Gigabit.',
      barPct: 94,
      workers: '6 paralelos',
      cache: '2 GiB em disco',
      prefetch: '4 MiB agressivo',
      ideal: 'Workstations / LAN Gigabit',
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
    if (workersEl) workersEl.textContent = p.workers;
    if (cacheEl) cacheEl.textContent = p.cache;
    if (prefetchEl) prefetchEl.textContent = p.prefetch;
    if (idealEl) idealEl.textContent = p.ideal;
  };

  buttons.forEach((btn) => {
    btn.addEventListener('click', () => {
      const key = btn.getAttribute('data-ram-profile');
      if (key) applyProfile(key);
    });
  });

  applyProfile('balanced');
}

/* Interactive Drive Master Luiz Toggle */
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
        rect.setAttribute('stroke', '#10b981');
        rect.removeAttribute('stroke-dasharray');
      }
      if (avatar) avatar.setAttribute('fill', '#059669');
      if (title) title.textContent = 'Luiz (Aceito, clique para pausar)';
      if (sub) {
        sub.textContent = 'Recebendo arquivos dele também';
        sub.setAttribute('fill', '#34d399');
      }
      if (arrow) {
        arrow.setAttribute('stroke', '#34d399');
        arrow.removeAttribute('stroke-dasharray');
        arrow.setAttribute('marker-end', 'url(#g-green)');
        arrow.classList.add('svg-flow-line');
      }
      if (sum2) sum2.textContent = 'de João, Ana e Luiz, mantendo';
      showToast('Luiz liberado no exemplo: os arquivos dele passam a descer na pasta local.');
    } else {
      if (rect) {
        rect.setAttribute('stroke', '#ef4444');
        rect.setAttribute('stroke-dasharray', '4 3');
      }
      if (avatar) avatar.setAttribute('fill', '#b91c1c');
      if (title) title.textContent = 'Luiz (Pausado, clique aqui)';
      if (sub) {
        sub.textContent = 'Arquivos dele não descem no PC';
        sub.setAttribute('fill', '#fca5a5');
      }
      if (arrow) {
        arrow.setAttribute('stroke', '#f87171');
        arrow.setAttribute('stroke-dasharray', '4 3');
        arrow.setAttribute('marker-end', 'url(#g-red)');
        arrow.classList.remove('svg-flow-line');
      }
      if (sum2) sum2.textContent = 'de João e Ana, mantendo';
      showToast('Luiz pausado no exemplo: os arquivos dele ficam isolados apenas no Drive.');
    }
  };

  luizNode.addEventListener('click', toggleLuiz);
  luizNode.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      toggleLuiz();
    }
  });
}

/* Interactive Catalog of 42 Real DriveSync Features */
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

  // Streaming & Jogos (9)
  {
    cat: 'streaming',
    title: 'Servidor HTTP Byte-Range (206 Partial Content)',
    desc: 'Entrega apenas os trechos requisitados pelo player ou emulador, sem baixar arquivos de vários gigabytes.',
    meta: 'Motor drivesyncd',
  },
  {
    cat: 'streaming',
    title: 'Header Prefetch de 2 MiB para ISOs e vídeos',
    desc: 'Pré-carrega instantaneamente o cabeçalho ISO-9660/UDF e índices MKV/MP4 para abertura sem travamentos.',
    meta: 'PCSX2, OPL, MPV e VLC',
  },
  {
    cat: 'streaming',
    title: 'Cache LRU em disco com limite configurável',
    desc: 'Mantém blocos quentes em leitura sub-milissegundo e descarta blocos antigos automaticamente.',
    meta: '128 MiB a 2 GiB',
  },
  {
    cat: 'streaming',
    title: 'Servidor WebDAV local para montar como unidade',
    desc: 'Monte pastas da nuvem como unidade Z: no Windows, GVFS/gio no Linux ou volume no Finder do macOS.',
    meta: 'Windows, Linux e macOS',
  },
  {
    cat: 'streaming',
    title: 'Streaming direto de jogos de PS2 e ROMs',
    desc: 'Rode ISOs de 4 GB direto no PCSX2 ou OPL mantendo mais de 95% do disco local livre.',
    meta: 'Byte-Range e WebDAV',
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
    desc: 'Perfis individuais em Jogos/Saves/<Jogador>/ com snapshots automáticos para vários amigos jogarem nos mesmos PCs sem sobrescrever progresso.',
    meta: 'Perfis isolados + snapshots',
  },
  {
    cat: 'streaming',
    title: 'Modo Biblioteca Grande (até 32 GiB por arquivo)',
    desc: 'Libera opcionalmente arquivos de até 32 GiB por pasta com upload resumível em chunks de 4 MiB, mantendo a trava padrão de 4 GiB nas demais pastas.',
    meta: 'Upload resumível em 4 MiB',
  },
  {
    cat: 'streaming',
    title: 'Catálogo de jogos gratuitos/open-source e emuladores oficiais',
    desc: 'Curadoria integrada de jogos 100% gratuitos/livres e emuladores portáteis oficiais prontos para uso local ou via streaming WebDAV.',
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
    title: 'Três perfis de memória e liberação ativa de heap',
    desc: 'Alterne entre Ultra-Leve, Equilibrado e Performance com FreeOSMemory após ciclos pesados.',
    meta: 'Tetos 250, 150 e 50 MiB',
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
    title: 'Ponte Waybar, systemd --user e Android SAF',
    desc: 'Atualiza status para barras Linux/Waybar, roda como serviço systemd e usa SAF nativo no Android.',
    meta: 'Integração nativa de SO',
  },
  {
    cat: 'performance',
    title: 'Edição Portátil Windows e Kit Pendrive Plug & Play',
    desc: 'Roda no Windows sem instalador nem permissão de administrador e gera kits USB com scripts para Windows, Linux e macOS copiando a biblioteca offline.',
    meta: 'Sem admin / sem root / sem sudo',
  },
];

function initFeatureCatalog() {
  const listEl = document.getElementById('feature-catalog-list');
  const countEl = document.getElementById('feature-count');
  const emptyEl = document.getElementById('feature-empty');
  const searchInput = document.getElementById('feature-search');
  const clearBtn = document.getElementById('feature-clear-btn');
  const pills = Array.from(document.querySelectorAll('[data-feature-cat]'));

  if (!listEl) return;

  let activeCat = 'all';
  let query = '';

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

    listEl.innerHTML = '';

    for (const item of filtered) {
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
      countEl.textContent = `Mostrando ${filtered.length} de ${total} funcionalidades`;
    }

    const isEmpty = filtered.length === 0;
    listEl.style.display = isEmpty ? 'none' : '';
    if (emptyEl) emptyEl.classList.toggle('is-visible', isEmpty);
  };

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
  if (heroLabel) {
    heroLabel.textContent = cfg.heroLabel;
  }
  if (navBtn) {
    navBtn.setAttribute('href', url);
    navBtn.setAttribute('download', filename);
  }
  if (hint) {
    hint.textContent = `${cfg.hint} — ${tag}`;
  }

  if (bannerTitle && cfg.bannerTitle) bannerTitle.textContent = cfg.bannerTitle;
  if (bannerDesc && cfg.bannerDesc) bannerDesc.textContent = cfg.bannerDesc;
  if (bannerBtn) {
    bannerBtn.setAttribute('href', url);
    bannerBtn.setAttribute('download', filename);
  }
  if (bannerLabel) {
    bannerLabel.textContent = cfg.heroLabel;
  }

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
        showToast('Link copiado para a área de transferência.');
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
initHeroWorkbench();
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
