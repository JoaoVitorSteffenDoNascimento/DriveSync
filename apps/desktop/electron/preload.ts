import { contextBridge, ipcRenderer, webUtils } from 'electron';
import type { AppUpdateCheckResult } from '@drivesync/shared';

export interface DaemonConnectionInfo {
  baseUrl: string;
  wsUrl: string;
  token: string;
}

export interface DesktopBridge {
  getDaemonConnection: () => Promise<DaemonConnectionInfo>;
  selectLocalFolder: () => Promise<string | null>;
  selectFilesToAdd: () => Promise<string[]>;
  selectFoldersToAdd: () => Promise<string[]>;
  getDroppedFilePaths: (files: FileList) => string[];
  openExternalUrl: (url: string) => Promise<void>;
  openPathInExplorer: (targetPath: string) => Promise<void>;
  setAutoStart: (enabled: boolean) => Promise<void>;
  getPlatformInfo: () => { platform: string; arch: string };
  checkForUpdates: (notifyOs?: boolean) => Promise<AppUpdateCheckResult>;
  installUpdate: (downloadUrl?: string) => Promise<{ started: boolean; mode: string; detail: string }>;
  onUpdateAvailable: (listener: (info: AppUpdateCheckResult) => void) => () => void;
  uninstallApp: (options?: { purgeData?: boolean }) => Promise<{ started: boolean; detail: string }>;
  getEditionInfo?: () => Promise<EditionInfo>;
  getFirmwareStatus?: () => Promise<Array<{ label: string; ready: boolean }>>;
  launchProgram?: (programPath: string) => Promise<{ launched: boolean }>;
}

export interface EditionInfo {
  edition: 'ifcloud' | 'drivesync' | string;
  appName: string;
  gamesRoot: string;
  dataDir: string;
  playerName: string;
}

const bridge: DesktopBridge = {
  getDaemonConnection: () => ipcRenderer.invoke('daemon:connection'),
  selectLocalFolder: () => ipcRenderer.invoke('dialog:select-folder'),
  selectFilesToAdd: () => ipcRenderer.invoke('dialog:select-files'),
  selectFoldersToAdd: () => ipcRenderer.invoke('dialog:select-folders-to-add'),
  getDroppedFilePaths: (files: FileList) =>
    Array.from(files)
      .map((f) => webUtils.getPathForFile(f))
      .filter((p) => Boolean(p)),
  openExternalUrl: (url: string) => ipcRenderer.invoke('shell:open-external', url),
  openPathInExplorer: (targetPath: string) => ipcRenderer.invoke('shell:open-path', targetPath),
  setAutoStart: (enabled: boolean) => ipcRenderer.invoke('app:set-autostart', enabled),
  getPlatformInfo: () => ({
    platform: process.platform,
    arch: process.arch,
  }),
  checkForUpdates: (notifyOs = false) => ipcRenderer.invoke('app:check-update', notifyOs),
  installUpdate: (downloadUrl?: string) => ipcRenderer.invoke('app:install-update', downloadUrl),
  onUpdateAvailable: (listener) => {
    const handler = (_ev: Electron.IpcRendererEvent, info: AppUpdateCheckResult) => listener(info);
    ipcRenderer.on('app:update-available', handler);
    return () => ipcRenderer.removeListener('app:update-available', handler);
  },
  uninstallApp: (options) => ipcRenderer.invoke('app:uninstall', options),
  getEditionInfo: () => ipcRenderer.invoke('app:edition-info'),
  getFirmwareStatus: () => ipcRenderer.invoke('ifcloud:firmware-status'),
  launchProgram: (programPath: string) => ipcRenderer.invoke('app:launch-program', programPath),
};

contextBridge.exposeInMainWorld('driveSyncDesktop', bridge);
