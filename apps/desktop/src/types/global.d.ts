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

declare global {
  interface Window {
    driveSyncDesktop?: DesktopBridge;
  }
}
