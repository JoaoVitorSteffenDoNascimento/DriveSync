import {
  app,
  BrowserWindow,
  Menu,
  Notification,
  Tray,
  dialog,
  ipcMain,
  nativeImage,
  session,
  shell,
} from 'electron';
import { ChildProcess, execFileSync, spawn } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { Readable, Transform } from 'node:stream';
import { pipeline } from 'node:stream/promises';
import type { AppUpdateCheckResult } from '@drivesync/shared';

let mainWindow: BrowserWindow | null = null;
let tray: Tray | null = null;
let daemonProc: ChildProcess | null = null;
let daemonPort = 0;
let isQuitting = false;
let minimizeToTrayPref = true;
let lastNotifiedVersion = '';
let updateCheckInterval: NodeJS.Timeout | null = null;
let lastUpdateAssetSha256: Record<string, string> = {};

// Modo equilibrado de RAM (janela ≤ 250 MiB, segundo plano ≤ 150 MiB, daemon ≤ 50 MiB):
// UI HTML/SVG leve não exige processo GPU dedicado.
if (process.env.DRIVESYNC_ENABLE_GPU !== '1') {
  app.disableHardwareAcceleration();
}
app.commandLine.appendSwitch('js-flags', '--max-old-space-size=160');
app.commandLine.appendSwitch('renderer-process-limit', '1');
app.commandLine.appendSwitch('disk-cache-size', '5242880');
app.commandLine.appendSwitch('media-cache-size', '1');
app.commandLine.appendSwitch(
  'disable-features',
  'AutofillServerCommunication,Translate,OptimizationHints,MediaRouter,SpareRendererForSitePerProcess,BackForwardCache',
);
if (process.platform === 'linux') {
  app.commandLine.appendSwitch('disable-dev-shm-usage');
}

// Edição IFCloud (aplicativo distinto focado em jogos 100% nuvem):
// ativada quando DRIVESYNC_EDITION=ifcloud ou quando o binário/app empacotado se chama IFCloud.
const EXEC_BASE = path.basename(process.execPath || '').toLowerCase();
const APP_SLUG = (app.getName() || '').toLowerCase();
const IS_IFCLOUD =
  (process.env.DRIVESYNC_EDITION || '').trim().toLowerCase() === 'ifcloud' ||
  EXEC_BASE.includes('ifcloud') ||
  APP_SLUG.includes('ifcloud');
const APP_DISPLAY_NAME =
  (process.env.DRIVESYNC_APP_NAME || '').trim() || (IS_IFCLOUD ? 'IFCloud' : 'DriveSync');

interface FirmwareCheck {
  label: string;
  ready: boolean;
}

function dirHasFiles(p: string): boolean {
  try {
    return fs.statSync(p).isDirectory() && fs.readdirSync(p).length > 0;
  } catch {
    return false;
  }
}

function fileExists(p: string): boolean {
  try {
    return fs.statSync(p).isFile();
  } catch {
    return false;
  }
}

function anyReady(candidates: Array<{ path: string; kind: 'dir' | 'file' }>): boolean {
  return candidates.some((c) => (c.kind === 'dir' ? dirHasFiles(c.path) : fileExists(c.path)));
}

function collectFirmwareStatus(): FirmwareCheck[] {
  const home = os.homedir();
  const installRoot = process.env.DRIVESYNC_DATA_DIR ? path.dirname(process.env.DRIVESYNC_DATA_DIR) : '';
  const portableEmus = installRoot ? path.join(installRoot, 'emulators') : '';
  const gamesRoot = process.env.IFCLOUD_GAMES_ROOT || '';
  const portableRoots = [portableEmus, gamesRoot ? path.join(gamesRoot, 'Emuladores-Portateis') : ''].filter(Boolean);
  const fromPortable = (...parts: string[]) =>
    portableRoots.map((root) => ({ path: path.join(root, ...parts), kind: 'dir' as const }));

  let ps2: Array<{ path: string; kind: 'dir' | 'file' }> = [];
  let ps1: Array<{ path: string; kind: 'dir' | 'file' }> = [];
  let ryu: Array<{ path: string; kind: 'dir' | 'file' }> = [];
  let rpcs3: Array<{ path: string; kind: 'dir' | 'file' }> = [];

  if (process.platform === 'win32') {
    const docs = path.join(home, 'Documents');
    const appData = process.env.APPDATA || path.join(home, 'AppData', 'Roaming');
    ps2 = [{ path: path.join(docs, 'PCSX2', 'bios'), kind: 'dir' }, ...fromPortable('PCSX2', 'bios')];
    ps1 = [{ path: path.join(docs, 'DuckStation', 'bios'), kind: 'dir' }, ...fromPortable('DuckStation', 'bios')];
    ryu = [
      { path: path.join(appData, 'Ryujinx', 'system', 'prod.keys'), kind: 'file' },
      ...portableRoots.map((r) => ({ path: path.join(r, 'Ryujinx', 'portable', 'system', 'prod.keys'), kind: 'file' as const })),
    ];
    rpcs3 = [...fromPortable('RPCS3', 'dev_flash'), ...fromPortable('rpcs3', 'dev_flash')];
  } else if (process.platform === 'darwin') {
    const sup = path.join(home, 'Library', 'Application Support');
    ps2 = [{ path: path.join(sup, 'PCSX2', 'bios'), kind: 'dir' }, ...fromPortable('PCSX2', 'bios')];
    ps1 = [{ path: path.join(sup, 'DuckStation', 'bios'), kind: 'dir' }, ...fromPortable('DuckStation', 'bios')];
    ryu = [{ path: path.join(sup, 'Ryujinx', 'system', 'prod.keys'), kind: 'file' }];
    rpcs3 = [{ path: path.join(sup, 'rpcs3', 'dev_flash'), kind: 'dir' }];
  } else {
    ps2 = [{ path: path.join(home, '.config', 'PCSX2', 'bios'), kind: 'dir' }];
    ps1 = [{ path: path.join(home, '.local', 'share', 'duckstation', 'bios'), kind: 'dir' }];
    ryu = [{ path: path.join(home, '.config', 'Ryujinx', 'system', 'prod.keys'), kind: 'file' }];
    rpcs3 = [{ path: path.join(home, '.config', 'rpcs3', 'dev_flash'), kind: 'dir' }];
  }

  return [
    { label: 'PS2 (PCSX2 BIOS)', ready: anyReady(ps2) },
    { label: 'PS1 (DuckStation BIOS)', ready: anyReady(ps1) },
    { label: 'Switch (Ryujinx Keys)', ready: anyReady(ryu) },
    { label: 'PS3 (RPCS3 Firmware)', ready: anyReady(rpcs3) },
  ];
}

const RELEASE_API_URL =
  'https://api.github.com/repos/JoaoVitorSteffenDoNascimento/DriveSync/releases/latest';
const RELEASES_PAGE_URL =
  'https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/latest';

function normalizeSemVer(raw: string): string {
  const cleaned = String(raw || '').trim().replace(/^[vV]/, '');
  const match = /^(\d+)\.(\d+)\.(\d+)/.exec(cleaned);
  return match ? `${Number(match[1])}.${Number(match[2])}.${Number(match[3])}` : '';
}

function semVerCode(raw: string): number {
  const norm = normalizeSemVer(raw);
  if (!norm) return 0;
  const [maj, min, pat] = norm.split('.').map(Number);
  return maj * 10000 + min * 100 + pat;
}

function getInstalledAppVersion(): string {
  // Em instalações Linux executadas via `electron /caminho/para/app`, `app.getVersion()`
  // pode retornar a versão do runtime do Electron (ex.: 44.x) em vez do DriveSync.
  const pkgCandidates = [
    path.resolve(__dirname, '..', 'package.json'),
    path.join(app.getAppPath(), 'package.json'),
  ];
  for (const pkgPath of pkgCandidates) {
    try {
      if (fs.existsSync(pkgPath)) {
        const parsed = JSON.parse(fs.readFileSync(pkgPath, 'utf8')) as {
          name?: string;
          version?: string;
        };
        if (parsed.name === '@drivesync/desktop' && parsed.version) {
          const norm = normalizeSemVer(parsed.version);
          if (norm) return norm;
        }
      }
    } catch {
      // tenta próximo candidato
    }
  }
  return normalizeSemVer(app.getVersion()) || app.getVersion();
}

function getLocalRepoVersion(localRepo: string): string {
  try {
    const pkgPath = path.join(localRepo, 'package.json');
    if (!fs.existsSync(pkgPath)) return '';
    const parsed = JSON.parse(fs.readFileSync(pkgPath, 'utf8')) as { version?: string };
    return normalizeSemVer(parsed.version ?? '');
  } catch {
    return '';
  }
}

async function checkDesktopUpdate(notifyOs = true): Promise<AppUpdateCheckResult> {
  const currentVersion = getInstalledAppVersion();
  const localRepo = !app.isPackaged ? findLocalRepoForUpdate() : null;
  const localRepoVersion = localRepo ? getLocalRepoVersion(localRepo) : '';

  let payload: {
    tag_name?: string;
    html_url?: string;
    body?: string;
    published_at?: string;
    assets?: Array<{ name?: string; browser_download_url?: string; size?: number }>;
  } = {};

  let githubErr: Error | null = null;
  try {
    const res = await fetch(RELEASE_API_URL, {
      cache: 'no-store',
      signal: AbortSignal.timeout(15000),
      headers: {
        Accept: 'application/vnd.github+json',
        'User-Agent': `DriveSync-Desktop/${currentVersion}`,
        'Cache-Control': 'no-cache',
      },
    });
    if (!res.ok) {
      throw new Error(`GitHub Releases retornou HTTP ${res.status}`);
    }
    payload = (await res.json()) as typeof payload;
  } catch (err) {
    githubErr = err instanceof Error ? err : new Error(String(err));
  }

  const githubVersion = normalizeSemVer(payload.tag_name ?? '');
  if (!githubVersion && !localRepoVersion && githubErr) {
    throw githubErr;
  }

  let latestVersion = githubVersion || currentVersion;
  let releaseNotes = payload.body;
  if (localRepoVersion && semVerCode(localRepoVersion) > semVerCode(latestVersion)) {
    latestVersion = localRepoVersion;
    releaseNotes = `Atualização disponível no repositório local (v${localRepoVersion}).`;
  }

  const hasUpdate = semVerCode(latestVersion) > semVerCode(currentVersion);
  const assets = Array.isArray(payload.assets) ? payload.assets : [];
  const macArch = process.arch === 'arm64' ? 'arm64' : 'x64';
  const wantExt =
    process.platform === 'win32'
      ? /\.exe$/i
      : process.platform === 'darwin'
        ? /\.dmg$/i
        : /\.AppImage$/i;
  const fallbackName =
    process.platform === 'win32'
      ? 'DriveSync-Setup-Windows-x64.exe'
      : process.platform === 'darwin'
        ? `DriveSync-macOS-${macArch}.dmg`
        : 'DriveSync-Linux-x64.AppImage';
  const matched =
    (process.platform === 'darwin'
      ? assets.find(
          (a) =>
            typeof a.name === 'string' &&
            wantExt.test(a.name) &&
            a.name.toLowerCase().includes(macArch),
        )
      : undefined) ?? assets.find((a) => typeof a.name === 'string' && wantExt.test(a.name));
  const assetName = matched?.name || fallbackName;
  const downloadUrl =
    matched?.browser_download_url ||
    `https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/latest/download/${assetName}`;

  const result: AppUpdateCheckResult = {
    currentVersion,
    latestVersion,
    hasUpdate,
    releaseUrl: payload.html_url || RELEASES_PAGE_URL,
    downloadUrl,
    assetName,
    assetSizeBytes: matched?.size,
    releaseNotes,
    publishedAt: payload.published_at,
    checkedAt: new Date().toISOString(),
  };

  if (hasUpdate) {
    if (mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.webContents.send('app:update-available', result);
    }
    if (notifyOs && lastNotifiedVersion !== latestVersion && Notification.isSupported()) {
      lastNotifiedVersion = latestVersion;
      const n = new Notification({
        title: `DriveSync v${latestVersion} disponível`,
        body: 'Clique para abrir o DriveSync e atualizar com 1 clique.',
      });
      n.on('click', () => {
        openOrFocusMainWindow();
      });
      n.show();
    }
  }

  // Se a release publicar arquivo de checksums (SHA256SUMS ou <asset>.sha256), guarda para validar no download
  const checksumAsset = assets.find(
    (a) =>
      typeof a.name === 'string' &&
      (/sha256sums/i.test(a.name) || a.name.toLowerCase() === `${assetName.toLowerCase()}.sha256`),
  );
  if (checksumAsset?.browser_download_url && isTrustedUpdateDownloadUrl(checksumAsset.browser_download_url)) {
    void fetch(checksumAsset.browser_download_url, {
      signal: AbortSignal.timeout(10000),
      headers: { 'User-Agent': `DriveSync-Desktop/${currentVersion}` },
    })
      .then((r) => (r.ok ? r.text() : ''))
      .then((txt) => {
        const parsed: Record<string, string> = {};
        for (const line of txt.split(/\r?\n/)) {
          const m = /^([a-fA-F0-9]{64})\s+\*?(.+)$/.exec(line.trim());
          if (m) parsed[path.basename(m[2].trim())] = m[1].toLowerCase();
        }
        if (Object.keys(parsed).length > 0) {
          lastUpdateAssetSha256 = parsed;
        }
      })
      .catch(() => {});
  }

  return result;
}

const MAX_UPDATE_BINARY_BYTES = 512 * 1024 * 1024; // 512 MiB teto de segurança

async function downloadBinaryToFile(url: string, destPath: string, expectedSha256?: string): Promise<void> {
  const res = await fetch(url, {
    signal: AbortSignal.timeout(10 * 60 * 1000),
    headers: { 'User-Agent': `DriveSync-Desktop/${getInstalledAppVersion()}` },
  });
  if (!res.ok) {
    throw new Error(`Falha no download da atualização (HTTP ${res.status}).`);
  }
  if (!res.body) {
    throw new Error('Resposta de download sem corpo de dados.');
  }
  const contentLen = Number(res.headers.get('content-length') || 0);
  if (contentLen > MAX_UPDATE_BINARY_BYTES) {
    throw new Error('Arquivo de atualização excede o tamanho máximo permitido.');
  }

  fs.mkdirSync(path.dirname(destPath), { recursive: true });
  const tmpPath = `${destPath}.tmp`;
  const hash = crypto.createHash('sha256');
  let downloadedBytes = 0;

  const meter = new Transform({
    transform(chunk: Buffer, _enc, cb) {
      downloadedBytes += chunk.length;
      if (downloadedBytes > MAX_UPDATE_BINARY_BYTES) {
        cb(new Error('Arquivo de atualização excede o limite de tamanho.'));
        return;
      }
      hash.update(chunk);
      cb(null, chunk);
    },
  });

  try {
    const webStream = res.body as unknown as import('node:stream/web').ReadableStream<Uint8Array>;
    await pipeline(Readable.fromWeb(webStream), meter, fs.createWriteStream(tmpPath));
    const actualSha256 = hash.digest('hex').toLowerCase();
    if (expectedSha256 && actualSha256 !== expectedSha256.toLowerCase()) {
      throw new Error('Falha na verificação de integridade (SHA-256 inválido).');
    }
    fs.renameSync(tmpPath, destPath);
  } catch (err) {
    try {
      if (fs.existsSync(tmpPath)) fs.unlinkSync(tmpPath);
    } catch {
      // ignora erro de limpeza
    }
    throw err;
  }
}

function findLocalRepoForUpdate(): string | null {
  const candidates = [process.cwd(), path.join(os.homedir(), 'Projetos', 'DriveSync')];
  for (const dir of candidates) {
    if (
      fs.existsSync(path.join(dir, '.git')) &&
      fs.existsSync(path.join(dir, 'packaging', 'scripts', 'install-local-linux.sh'))
    ) {
      return dir;
    }
  }
  return null;
}

function isTrustedUpdateDownloadUrl(rawUrl: string): boolean {
  try {
    const parsed = new URL(rawUrl);
    if (parsed.protocol !== 'https:') return false;
    const host = parsed.hostname.toLowerCase();
    if (host === 'github.com') {
      return parsed.pathname.startsWith('/JoaoVitorSteffenDoNascimento/DriveSync/releases/');
    }
    return (
      host === 'objects.githubusercontent.com' ||
      host === 'release-assets.githubusercontent.com'
    );
  } catch {
    return false;
  }
}

async function installDesktopUpdate(rawDownloadUrl?: string): Promise<{
  started: boolean;
  mode: string;
  detail: string;
}> {
  const macFallbackAsset = `DriveSync-macOS-${process.arch === 'arm64' ? 'arm64' : 'x64'}.dmg`;
  const fallbackUrl =
    process.platform === 'win32'
      ? 'https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/latest/download/DriveSync-Setup-Windows-x64.exe'
      : process.platform === 'darwin'
        ? `https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/latest/download/${macFallbackAsset}`
        : 'https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/latest/download/DriveSync-Linux-x64.AppImage';
  const targetUrl =
    rawDownloadUrl && isTrustedUpdateDownloadUrl(rawDownloadUrl) ? rawDownloadUrl : fallbackUrl;
  const targetAssetName = path.basename(new URL(targetUrl).pathname);
  const expectedSha256 = lastUpdateAssetSha256[targetAssetName];

  if (process.platform === 'darwin') {
    const dmgPath = path.join(os.homedir(), 'Downloads', 'DriveSync-Update.dmg');
    await downloadBinaryToFile(targetUrl, dmgPath, expectedSha256);
    const openError = await shell.openPath(dmgPath);
    if (openError) {
      throw new Error(`Não foi possível abrir o instalador .dmg: ${openError}`);
    }
    return {
      started: true,
      mode: 'macos_dmg',
      detail: 'DriveSync-Update.dmg baixado em ~/Downloads e aberto. Arraste o DriveSync para Aplicativos.',
    };
  }

  if (process.platform === 'win32') {
    const installerPath = path.join(os.tmpdir(), 'DriveSync-Setup-Update.exe');
    await downloadBinaryToFile(targetUrl, installerPath, expectedSha256);
    const child = spawn(installerPath, [], { detached: true, stdio: 'ignore' });
    child.unref();
    isQuitting = true;
    setTimeout(() => app.quit(), 400);
    return {
      started: true,
      mode: 'windows_installer',
      detail: 'Instalador baixado e iniciado em segundo plano.',
    };
  }

  if (process.platform === 'linux') {
    const runningAppImage = process.env.APPIMAGE;
    if (runningAppImage) {
      await downloadBinaryToFile(targetUrl, runningAppImage, expectedSha256);
      fs.chmodSync(runningAppImage, 0o755);
      app.relaunch({ execPath: runningAppImage });
      isQuitting = true;
      setTimeout(() => app.quit(), 350);
      return {
        started: true,
        mode: 'appimage_relaunch',
        detail: 'Nova versão do AppImage baixada; reiniciando aplicativo.',
      };
    }

    const localRepo = findLocalRepoForUpdate();
    if (!app.isPackaged && localRepo) {
      const localBin = path.join(os.homedir(), '.local', 'bin', 'drivesync');
      const updaterScript = [
        'sleep 1',
        `if [ -z "$(git -C ${JSON.stringify(localRepo)} status --porcelain)" ]; then git -C ${JSON.stringify(localRepo)} pull --ff-only || true; fi`,
        `bash ${JSON.stringify(path.join(localRepo, 'packaging', 'scripts', 'install-local-linux.sh'))}`,
        `setsid -f ${JSON.stringify(localBin)} </dev/null >/dev/null 2>&1`,
      ].join(' && ');
      const child = spawn('bash', ['-lc', updaterScript], { detached: true, stdio: 'ignore' });
      child.unref();
      isQuitting = true;
      setTimeout(() => app.quit(), 350);
      return {
        started: true,
        mode: 'linux_local_rebuild',
        detail: 'Atualizando instalação local e reiniciando o DriveSync...',
      };
    }

    const appImageDest = path.join(os.homedir(), '.local', 'share', 'drivesync', 'DriveSync.AppImage');
    await downloadBinaryToFile(targetUrl, appImageDest, expectedSha256);
    fs.chmodSync(appImageDest, 0o755);
    const child = spawn(appImageDest, [], { detached: true, stdio: 'ignore' });
    child.unref();
    isQuitting = true;
    setTimeout(() => app.quit(), 400);
    return {
      started: true,
      mode: 'linux_appimage',
      detail: 'Nova versão baixada e iniciada.',
    };
  }

  await shell.openExternal(RELEASES_PAGE_URL);
  return { started: true, mode: 'browser_download', detail: 'Página de download aberta no navegador.' };
}

function buildLinuxSystemUninstallCmd(): string {
  const pkgInstalled =
    fs.existsSync('/opt/DriveSync') || fs.existsSync('/usr/lib/drivesync') || fs.existsSync('/usr/bin/drivesync');
  if (!pkgInstalled) return '';

  const candidates: Array<{ bin: string; cmd: string }> = [
    {
      bin: 'pacman',
      cmd: 'if pacman -Qi drivesync >/dev/null 2>&1; then pacman -Rns --noconfirm drivesync; elif pacman -Qi drivesync-desktop >/dev/null 2>&1; then pacman -Rns --noconfirm drivesync-desktop; fi',
    },
    { bin: 'apt-get', cmd: 'apt-get remove -y drivesync || true' },
    { bin: 'dnf', cmd: 'dnf remove -y drivesync || true' },
    { bin: 'rpm', cmd: 'rpm -e drivesync || true' },
  ];

  for (const item of candidates) {
    try {
      const resolved = execFileSync('which', [item.bin], { encoding: 'utf8' }).trim();
      if (resolved) return item.cmd;
    } catch {
      // tenta o próximo gerenciador
    }
  }
  return '';
}

async function performDesktopUninstall(purgeData = false): Promise<{ started: boolean; detail: string }> {
  stopDaemon();
  applyAutoStart(false);

  if (process.platform === 'linux') {
    const dataHome = process.env.XDG_DATA_HOME || path.join(os.homedir(), '.local', 'share');
    const cfgHome = process.env.XDG_CONFIG_HOME || path.join(os.homedir(), '.config');
    const pathsToRemove = [
      path.join(dataHome, 'drivesync'),
      path.join(os.homedir(), '.local', 'bin', 'drivesync'),
      path.join(os.homedir(), '.local', 'bin', 'drivesync-uninstall'),
      path.join(dataHome, 'applications', 'drivesync.desktop'),
      path.join(dataHome, 'icons', 'hicolor', '512x512', 'apps', 'drivesync.png'),
      path.join(cfgHome, 'autostart', 'drivesync.desktop'),
    ];
    if (process.env.APPIMAGE) {
      pathsToRemove.push(process.env.APPIMAGE);
    }
    if (purgeData) {
      pathsToRemove.push(path.join(cfgHome, 'DriveSync'));
    }

    const sysCmd = buildLinuxSystemUninstallCmd();
    const lines = [
      'sleep 0.6',
      'for target in "$@"; do rm -rf "$target"; done',
      `update-desktop-database ${JSON.stringify(path.join(dataHome, 'applications'))} >/dev/null 2>&1 || true`,
    ];
    if (sysCmd) {
      lines.push(
        `if command -v pkexec >/dev/null 2>&1; then pkexec sh -c ${JSON.stringify(sysCmd)} || true; fi`,
      );
    }
    lines.push(
      'if command -v notify-send >/dev/null 2>&1; then notify-send "DriveSync desinstalado" "O aplicativo foi removido. Suas pastas sincronizadas permanecem intactas." >/dev/null 2>&1 || true; fi',
    );

    const child = spawn('bash', ['-c', lines.join('; '), '--', ...pathsToRemove], {
      detached: true,
      stdio: 'ignore',
    });
    child.unref();

    isQuitting = true;
    setTimeout(() => app.quit(), 250);
    return {
      started: true,
      detail: 'Desinstalação iniciada no Linux. Suas pastas sincronizadas permanecem intactas.',
    };
  }

  if (process.platform === 'win32') {
    const execDir = path.dirname(process.execPath);
    const uninstaller = [
      path.join(execDir, 'Uninstall DriveSync.exe'),
      path.join(execDir, '..', 'Uninstall DriveSync.exe'),
    ].find((candidate) => fs.existsSync(candidate));

    if (purgeData) {
      try {
        fs.rmSync(app.getPath('userData'), { recursive: true, force: true });
      } catch {
        // ignora erro se em uso antes de sair
      }
    }

    if (uninstaller) {
      const child = spawn(uninstaller, [], { detached: true, stdio: 'ignore' });
      child.unref();
    } else {
      await shell.openExternal('ms-settings:appsfeatures');
    }
    isQuitting = true;
    setTimeout(() => app.quit(), 300);
    return {
      started: true,
      detail: 'Desinstalador do Windows iniciado.',
    };
  }

  if (process.platform === 'darwin') {
    const home = os.homedir();
    const launchAgentPlist = path.join(home, 'Library', 'LaunchAgents', 'com.drivesync.daemon.plist');
    const userAppBundle = path.join(home, 'Applications', 'DriveSync.app');
    const userLocalDir = path.join(home, 'Applications', 'DriveSync');
    const systemAppBundle = '/Applications/DriveSync.app';
    const appSupportDir = path.join(home, 'Library', 'Application Support', 'DriveSync');
    const logsDir = path.join(home, 'Library', 'Logs', 'DriveSync');

    const pathsToRemove = [
      launchAgentPlist,
      userLocalDir,
      userAppBundle,
      path.join(home, '.local', 'bin', 'drivesync'),
      path.join(home, '.local', 'bin', 'drivesync-uninstall'),
    ];
    if (purgeData) {
      pathsToRemove.push(appSupportDir, logsDir, app.getPath('userData'));
    }

    const lines = [
      'sleep 0.6',
      `if [ -f ${JSON.stringify(launchAgentPlist)} ]; then launchctl unload ${JSON.stringify(launchAgentPlist)} >/dev/null 2>&1 || true; fi`,
      'for target in "$@"; do rm -rf "$target"; done',
    ];
    const child = spawn('bash', ['-c', lines.join('; '), '--', ...pathsToRemove], {
      detached: true,
      stdio: 'ignore',
    });
    child.unref();

    const hasSystemBundle = fs.existsSync(systemAppBundle);
    if (hasSystemBundle) {
      await shell.openPath('/Applications');
    }

    isQuitting = true;
    setTimeout(() => app.quit(), 300);
    return {
      started: true,
      detail: hasSystemBundle
        ? 'LaunchAgent e arquivos locais removidos. A pasta /Applications foi aberta para mover DriveSync.app para o Lixo.'
        : 'Desinstalação concluída no macOS (LaunchAgent e ~/Applications/DriveSync removidos). Suas pastas sincronizadas permanecem intactas.',
    };
  }

  return { started: false, detail: 'Desinstalação direta não suportada neste sistema.' };
}

function handleInteractiveUninstallDialog(): boolean {
  const options: Electron.MessageBoxSyncOptions = {
    type: 'warning',
    title: 'Desinstalar DriveSync',
    message: 'Deseja desinstalar o DriveSync deste computador?',
    detail:
      'Suas pastas sincronizadas no computador e no Google Drive continuarão intactas.',
    buttons: [
      'Cancelar',
      'Desinstalar (manter configurações)',
      'Desinstalar e apagar dados do app',
    ],
    defaultId: 0,
    cancelId: 0,
  };
  const choice = mainWindow
    ? dialog.showMessageBoxSync(mainWindow, options)
    : dialog.showMessageBoxSync(options);
  if (choice === 1 || choice === 2) {
    void performDesktopUninstall(choice === 2);
    return true;
  }
  return false;
}

const sessionToken = crypto.randomBytes(24).toString('hex');

const TRAY_ICON_SVG = `
<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64">
  <rect width="64" height="64" rx="16" fill="#2563EB"/>
  <path d="M21 42h23a9 9 0 0 0 1.4-17.9A13 13 0 0 0 20.3 21.5 10 10 0 0 0 21 42Z" fill="#FFFFFF"/>
  <path d="M27 31l5-5 5 5M32 26v11" stroke="#2563EB" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round" fill="none"/>
</svg>
`;

function createTrayIcon() {
  const dataUrl = 'data:image/svg+xml;base64,' + Buffer.from(TRAY_ICON_SVG).toString('base64');
  const size = process.platform === 'darwin' ? 18 : 20;
  return nativeImage.createFromDataURL(dataUrl).resize({ width: size, height: size });
}

function resolveEngineLaunch(): { command: string; args: string[]; cwd?: string } {
  const ext = process.platform === 'win32' ? '.exe' : '';
  const binNames = IS_IFCLOUD ? [`ifcloudd${ext}`, `drivesyncd${ext}`] : [`drivesyncd${ext}`];
  const commonArgs = ['--port', '0'];
  const dataDirEnv = (process.env.DRIVESYNC_DATA_DIR || '').trim();
  if (dataDirEnv) {
    commonArgs.push('--data-dir', dataDirEnv);
  }

  if (process.env.DRIVESYNC_ENGINE_BIN && fs.existsSync(process.env.DRIVESYNC_ENGINE_BIN)) {
    return { command: process.env.DRIVESYNC_ENGINE_BIN, args: commonArgs };
  }

  if (app.isPackaged) {
    for (const binName of binNames) {
      const packagedBin = path.join(process.resourcesPath, 'bin', binName);
      if (fs.existsSync(packagedBin)) {
        return { command: packagedBin, args: commonArgs };
      }
    }
    return { command: path.join(process.resourcesPath, 'bin', binNames[0]), args: commonArgs };
  }

  for (const binName of binNames) {
    const localBundledBin = path.resolve(__dirname, '..', 'bin', binName);
    if (fs.existsSync(localBundledBin)) {
      return { command: localBundledBin, args: commonArgs };
    }
  }

  if (process.platform === 'darwin') {
    const macArchDir = process.arch === 'arm64' ? 'mac-arm64' : 'mac-x64';
    for (const binName of binNames) {
      const macCandidates = [
        path.resolve(__dirname, '..', 'resources', 'bin', macArchDir, binName),
        path.resolve(__dirname, '..', 'resources', 'bin', 'mac', binName),
      ];
      for (const candidate of macCandidates) {
        if (fs.existsSync(candidate)) {
          return { command: candidate, args: commonArgs };
        }
      }
    }
  }

  for (const binName of binNames) {
    const devBin = path.resolve(__dirname, '..', '..', 'engine', 'bin', binName);
    if (fs.existsSync(devBin)) {
      return { command: devBin, args: commonArgs };
    }
  }

  const engineDir = path.resolve(__dirname, '..', '..', 'engine');
  const cmdTarget = IS_IFCLOUD ? './cmd/ifcloudd' : './cmd/drivesyncd';
  return {
    command: 'go',
    args: ['run', '-buildvcs=false', cmdTarget, ...commonArgs],
    cwd: engineDir,
  };
}

function resolveDaemonMemoryEnv(): { GOMEMLIMIT: string; GOGC: string } {
  const profile = process.env.DRIVESYNC_MEMORY_PROFILE || 'balanced';
  let defaultMemLimit = '64MiB';
  let defaultGoGc = '40';
  if (profile === 'ultra_light') {
    defaultMemLimit = '40MiB';
    defaultGoGc = '25';
  } else if (profile === 'performance') {
    defaultMemLimit = '128MiB';
    defaultGoGc = '75';
  }
  return {
    GOMEMLIMIT: process.env.GOMEMLIMIT || defaultMemLimit,
    GOGC: process.env.GOGC || defaultGoGc,
  };
}

function startDaemon(): Promise<number> {
  return new Promise((resolve, reject) => {
    const launch = resolveEngineLaunch();
    const memEnv = resolveDaemonMemoryEnv();
    const child = spawn(launch.command, launch.args, {
      cwd: launch.cwd,
      env: {
        ...process.env,
        DRIVESYNC_EDITION: IS_IFCLOUD ? 'ifcloud' : 'drivesync',
        DRIVESYNC_APP_NAME: APP_DISPLAY_NAME,
        DRIVESYNC_TOKEN: sessionToken,
        GOMEMLIMIT: memEnv.GOMEMLIMIT,
        GOGC: memEnv.GOGC,
      },
      stdio: ['ignore', 'pipe', 'pipe'],
      windowsHide: true,
    });
    daemonProc = child;

    let settled = false;
    const timeout = setTimeout(() => {
      if (!settled) {
        settled = true;
        reject(new Error('Tempo limite ao iniciar o motor drivesyncd.'));
      }
    }, 20000);

    let buffer = '';
    child.stdout?.on('data', (chunk: Buffer) => {
      buffer += chunk.toString('utf8');
      const lines = buffer.split(/\r?\n/);
      buffer = lines.pop() ?? '';
      for (const line of lines) {
        const match = /^DRIVESYNCD_READY\s+port=(\d+)/.exec(line.trim());
        if (match && !settled) {
          settled = true;
          clearTimeout(timeout);
          daemonPort = Number(match[1]);
          resolve(daemonPort);
        }
      }
    });

    child.stderr?.on('data', (chunk: Buffer) => {
      const text = chunk.toString('utf8').trim();
      if (text) {
        console.error('[drivesyncd]', text);
      }
    });

    child.on('exit', (code) => {
      if (!settled) {
        settled = true;
        clearTimeout(timeout);
        reject(new Error(`Motor drivesyncd encerrou prematuramente (código ${code}).`));
      }
      daemonProc = null;
    });
  });
}

function stopDaemon() {
  if (daemonProc && !daemonProc.killed) {
    daemonProc.kill('SIGTERM');
    daemonProc = null;
  }
}

async function triggerSyncAllFromTray() {
  if (!daemonPort) return;
  try {
    const res = await fetch(`http://127.0.0.1:${daemonPort}/api/folders`, {
      headers: { 'X-DriveSync-Token': sessionToken },
    });
    if (!res.ok) return;
    const folders = (await res.json()) as Array<{ id: string }>;
    await Promise.all(
      folders.map((f) =>
        fetch(`http://127.0.0.1:${daemonPort}/api/folders/${encodeURIComponent(f.id)}/sync`, {
          method: 'POST',
          headers: { 'X-DriveSync-Token': sessionToken },
        }),
      ),
    );
  } catch {
    // Silencioso no tray
  }
}

function openOrFocusMainWindow() {
  if (process.platform === 'darwin' && app.dock) {
    void app.dock.show();
  }
  if (mainWindow && !mainWindow.isDestroyed()) {
    if (!mainWindow.isVisible()) mainWindow.show();
    if (mainWindow.isMinimized()) mainWindow.restore();
    mainWindow.focus();
    return;
  }
  createWindow();
}

function setupTray() {
  if (tray) return;
  tray = new Tray(createTrayIcon());
  tray.setToolTip(
    IS_IFCLOUD ? `${APP_DISPLAY_NAME} — Jogos Plug & Play` : `${APP_DISPLAY_NAME} — Sincronização ativa`,
  );
  const menu = Menu.buildFromTemplate([
    {
      label: `Abrir ${APP_DISPLAY_NAME}`,
      click: () => {
        openOrFocusMainWindow();
      },
    },
    ...(IS_IFCLOUD
      ? []
      : [
          {
            label: 'Sincronizar Pastas Agora',
            click: () => {
              void triggerSyncAllFromTray();
            },
          },
        ]),
    { type: 'separator' },
    {
      label: 'Sair',
      click: () => {
        isQuitting = true;
        app.quit();
      },
    },
  ]);
  tray.setContextMenu(menu);
  tray.on('double-click', () => {
    openOrFocusMainWindow();
  });
}

function createWindow() {
  if (process.platform === 'darwin' && app.dock) {
    void app.dock.show();
  }
  const iconCandidate = path.resolve(__dirname, '..', 'build', 'icon.png');
  mainWindow = new BrowserWindow({
    width: 1020,
    height: 700,
    minWidth: 820,
    minHeight: 580,
    title: IS_IFCLOUD ? `${APP_DISPLAY_NAME} — Jogos` : APP_DISPLAY_NAME,
    icon: fs.existsSync(iconCandidate) ? iconCandidate : undefined,
    autoHideMenuBar: true,
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      spellcheck: false,
    },
  });

  // Segurança: bloqueia popups e navegações inesperadas dentro da janela do app
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    try {
      const parsed = new URL(url);
      if (parsed.protocol === 'https:') {
        void shell.openExternal(parsed.toString());
      }
    } catch {
      // ignora URL inválida
    }
    return { action: 'deny' };
  });

  const devServerUrl = process.env.VITE_DEV_SERVER_URL;
  mainWindow.webContents.on('will-navigate', (event, targetUrl) => {
    if (devServerUrl && targetUrl.startsWith(devServerUrl)) return;
    if (targetUrl.startsWith('file://')) return;
    event.preventDefault();
  });

  if (devServerUrl) {
    void mainWindow.loadURL(devServerUrl);
  } else {
    void mainWindow.loadFile(path.resolve(__dirname, '..', 'dist', 'index.html'));
  }

  // Ao fechar com minimizar para bandeja ativo, destruímos o BrowserWindow (liberando
  // o processo Chromium da RAM) e limpamos caches residuais da sessão até reabrir.
  mainWindow.on('closed', () => {
    mainWindow = null;
    if (!isQuitting) {
      if (process.platform === 'darwin' && app.dock && minimizeToTrayPref) {
        app.dock.hide();
      }
      void session.defaultSession.clearCache().catch(() => {});
      void session.defaultSession.clearCodeCaches({}).catch(() => {});
      void session.defaultSession.clearHostResolverCache().catch(() => {});
    }
  });
}

function applyAutoStart(enabled: boolean) {
  if (process.platform === 'darwin') {
    app.setLoginItemSettings({
      openAtLogin: enabled,
      openAsHidden: enabled,
      args: enabled ? ['--minimized'] : [],
    });
    return;
  }
  if (process.platform === 'win32') {
    app.setLoginItemSettings({
      openAtLogin: enabled,
      args: enabled ? ['--minimized'] : [],
    });
    return;
  }
  if (process.platform === 'linux') {
    const autostartDir = path.join(os.homedir(), '.config', 'autostart');
    const desktopFile = path.join(autostartDir, 'drivesync.desktop');
    if (!enabled) {
      if (fs.existsSync(desktopFile)) {
        fs.unlinkSync(desktopFile);
      }
      return;
    }
    fs.mkdirSync(autostartDir, { recursive: true });
    const localLauncher = path.join(os.homedir(), '.local', 'bin', 'drivesync');
    const systemLauncher = '/usr/bin/drivesync';
    let execCmd = `"${process.execPath}"`;
    if (!app.isPackaged) {
      if (fs.existsSync(localLauncher)) {
        execCmd = `"${localLauncher}"`;
      } else if (fs.existsSync(systemLauncher)) {
        execCmd = `"${systemLauncher}"`;
      } else {
        execCmd = `"${process.execPath}" "${app.getAppPath()}"`;
      }
    }
    const content = [
      '[Desktop Entry]',
      'Type=Application',
      'Name=DriveSync',
      'Comment=Sincronização simples com Google Drive',
      `Exec=${execCmd} --minimized`,
      'Icon=drivesync',
      'Terminal=false',
      'X-GNOME-Autostart-enabled=true',
      '',
    ].join('\n');
    fs.writeFileSync(desktopFile, content, 'utf8');
  }
}

function tryOpenLinuxGuiFileManager(dirPath: string): boolean {
  let defaultHandler = '';
  try {
    defaultHandler = execFileSync('xdg-mime', ['query', 'default', 'inode/directory'], {
      encoding: 'utf8',
    })
      .trim()
      .toLowerCase();
  } catch {
    defaultHandler = '';
  }

  const terminalHandlers = ['kitty', 'alacritty', 'foot', 'wezterm', 'konsole', 'gnome-terminal', 'xterm'];
  const pointsToTerminal =
    !defaultHandler || terminalHandlers.some((term) => defaultHandler.includes(term));

  if (!pointsToTerminal) {
    return false;
  }

  const guiManagers = ['dolphin', 'thunar', 'nautilus', 'nemo', 'pcmanfm', 'pcmanfm-qt', 'caja'];
  for (const fm of guiManagers) {
    try {
      const resolved = execFileSync('which', [fm], { encoding: 'utf8' }).trim();
      if (resolved) {
        const child = spawn(resolved, [dirPath], { detached: true, stdio: 'ignore' });
        child.unref();
        return true;
      }
    } catch {
      // tenta o próximo gerenciador gráfico
    }
  }
  return false;
}

function registerIPC() {
  ipcMain.handle('daemon:connection', () => ({
    baseUrl: `http://127.0.0.1:${daemonPort}`,
    wsUrl: `ws://127.0.0.1:${daemonPort}/ws?token=${encodeURIComponent(sessionToken)}`,
    token: sessionToken,
  }));

  ipcMain.handle('dialog:select-folder', async () => {
    if (!mainWindow) return null;
    const result = await dialog.showOpenDialog(mainWindow, {
      title: 'Escolher pasta no computador',
      properties: ['openDirectory', 'createDirectory'],
    });
    if (result.canceled || result.filePaths.length === 0) {
      return null;
    }
    return result.filePaths[0];
  });

  ipcMain.handle('dialog:select-files', async () => {
    if (!mainWindow) return [];
    const result = await dialog.showOpenDialog(mainWindow, {
      title: 'Escolher arquivos para adicionar na pasta',
      properties: ['openFile', 'multiSelections'],
    });
    if (result.canceled) return [];
    return result.filePaths;
  });

  ipcMain.handle('dialog:select-folders-to-add', async () => {
    if (!mainWindow) return [];
    const result = await dialog.showOpenDialog(mainWindow, {
      title: 'Escolher pastas para adicionar',
      properties: ['openDirectory', 'multiSelections'],
    });
    if (result.canceled) return [];
    return result.filePaths;
  });

  ipcMain.handle('shell:open-external', async (_ev, rawUrl: string) => {
    const parsed = new URL(rawUrl);
    const isLocalHttp =
      parsed.protocol === 'http:' &&
      (parsed.hostname === '127.0.0.1' || parsed.hostname === 'localhost');
    if (parsed.protocol !== 'https:' && !isLocalHttp) {
      throw new Error('Protocolo de URL não permitido');
    }
    await shell.openExternal(parsed.toString());
  });

  ipcMain.handle('shell:open-path', async (_ev, targetPath: string) => {
    if (!targetPath) return;
    const isFile = fs.existsSync(targetPath) && fs.statSync(targetPath).isFile();
    if (process.platform === 'linux') {
      const dirToOpen = isFile ? path.dirname(targetPath) : targetPath;
      if (tryOpenLinuxGuiFileManager(dirToOpen)) {
        return;
      }
    }
    if (isFile) {
      shell.showItemInFolder(targetPath);
      return;
    }
    await shell.openPath(targetPath);
  });

  ipcMain.handle('app:set-autostart', (_ev, enabled: boolean) => {
    applyAutoStart(Boolean(enabled));
  });

  ipcMain.handle('app:check-update', (_ev, notifyOs?: boolean) =>
    checkDesktopUpdate(notifyOs !== false),
  );

  ipcMain.handle('app:install-update', (_ev, downloadUrl?: string) =>
    installDesktopUpdate(downloadUrl),
  );

  ipcMain.handle('app:uninstall', (_ev, options?: { purgeData?: boolean }) =>
    performDesktopUninstall(Boolean(options?.purgeData)),
  );

  ipcMain.handle('app:edition-info', () => ({
    edition: IS_IFCLOUD ? 'ifcloud' : 'drivesync',
    appName: APP_DISPLAY_NAME,
    gamesRoot: process.env.IFCLOUD_GAMES_ROOT || '',
    dataDir: process.env.DRIVESYNC_DATA_DIR || '',
    playerName: process.env.IFCLOUD_PLAYER_NAME || '',
  }));

  ipcMain.handle('ifcloud:firmware-status', () => collectFirmwareStatus());

  // Abre um emulador detectado pelo motor (executável .exe, bundle .app ou binário local)
  ipcMain.handle('app:launch-program', async (_ev, programPath: string) => {
    const target = String(programPath || '').trim();
    if (!target || !path.isAbsolute(target) || !fs.existsSync(target)) {
      throw new Error('Programa não encontrado neste computador.');
    }
    if (process.platform === 'linux') {
      const child = spawn(target, [], { detached: true, stdio: 'ignore', cwd: path.dirname(target) });
      child.unref();
      return { launched: true };
    }
    if (process.platform === 'win32' && /\.exe$/i.test(target)) {
      const child = spawn(target, [], {
        detached: true,
        stdio: 'ignore',
        cwd: path.dirname(target),
        windowsHide: false,
      });
      child.unref();
      return { launched: true };
    }
    const err = await shell.openPath(target);
    if (err) throw new Error(err);
    return { launched: true };
  });
}

app.setName(APP_DISPLAY_NAME);
if (IS_IFCLOUD) {
  // Isola o perfil Electron do IFCloud (não colide com um DriveSync instalado no mesmo PC)
  const dataDirEnv = (process.env.DRIVESYNC_DATA_DIR || '').trim();
  try {
    app.setPath('userData', dataDirEnv ? path.join(dataDirEnv, 'ui') : path.join(app.getPath('appData'), 'IFCloud'));
  } catch {
    // mantém padrão
  }
}

for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP'] as const) {
  process.on(sig, () => {
    isQuitting = true;
    app.quit();
  });
}

const gotLock = app.requestSingleInstanceLock();
if (!gotLock) {
  app.quit();
} else {
  app.on('second-instance', (_ev, commandLine) => {
    openOrFocusMainWindow();
    if (commandLine.includes('--uninstall') || commandLine.includes('uninstall')) {
      handleInteractiveUninstallDialog();
    }
  });

  app.whenReady().then(async () => {
    if (process.argv.includes('--uninstall') || process.argv.includes('uninstall')) {
      const started = handleInteractiveUninstallDialog();
      if (!started) {
        isQuitting = true;
        app.quit();
      }
      return;
    }
    registerIPC();
    try {
      await startDaemon();
      // Sincroniza preferência de tray com o daemon
      try {
        const res = await fetch(`http://127.0.0.1:${daemonPort}/api/settings`, {
          headers: { 'X-DriveSync-Token': sessionToken },
        });
        if (res.ok) {
          const st = (await res.json()) as { minimizeToTray?: boolean };
          if (typeof st.minimizeToTray === 'boolean') {
            minimizeToTrayPref = st.minimizeToTray;
          }
        }
      } catch {
        // mantém padrão true
      }
      setupTray();
      const startMinimized =
        process.argv.includes('--minimized') || process.argv.includes('--tray');
      if (!startMinimized || !minimizeToTrayPref) {
        createWindow();
      } else if (process.platform === 'darwin' && app.dock) {
        app.dock.hide();
      }
      if (!IS_IFCLOUD) {
        setTimeout(() => {
          void checkDesktopUpdate(true).catch(() => {});
        }, 5000);
        updateCheckInterval = setInterval(() => {
          void checkDesktopUpdate(true).catch(() => {});
        }, 30 * 60 * 1000);
      }
    } catch (err) {
      dialog.showErrorBox(
        `Erro ao iniciar o ${APP_DISPLAY_NAME}`,
        err instanceof Error ? err.message : String(err),
      );
      app.quit();
    }
  });

  app.on('activate', () => {
    openOrFocusMainWindow();
  });

  app.on('before-quit', () => {
    isQuitting = true;
    if (updateCheckInterval) {
      clearInterval(updateCheckInterval);
      updateCheckInterval = null;
    }
    stopDaemon();
  });

  app.on('window-all-closed', () => {
    if (!minimizeToTrayPref) {
      isQuitting = true;
      app.quit();
    }
  });
}
