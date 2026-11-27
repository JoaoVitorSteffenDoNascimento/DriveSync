import type {
  AccountInfo,
  AppSettings,
  CreateFolderInput,
  DaemonSnapshot,
  DiscoveredRemoteFolder,
  FolderBranch,
  FolderCommit,
  FolderContentsResponse,
  FolderGraphResponse,
  FolderInviteInfo,
  GamerInitInput,
  GamerOverview,
  GitHubAccountInfo,
  GitHubRepoItem,
  ImportPathsResult,
  MemoryProfile,
  MergeBranchResult,
  MergeRequest,
  PlayerProfile,
  RemoteFolderItem,
  ResolvedFolderCode,
  SaveSnapshot,
  SharePermissionInput,
  SyncFolderConfig,
  UnifiedSyncResult,
  UsbKitRequest,
  UsbKitResult,
} from '@drivesync/shared';
import type { DaemonConnectionInfo } from '../types/global';

export type ExternalProvider =
  | 'gitlab'
  | 's3'
  | 'webdav'
  | 'dropbox'
  | 'onedrive'
  | 'sftp_lan';

export interface ExternalServiceInput {
  id?: string;
  provider: ExternalProvider;
  name: string;
  endpoint?: string;
  region?: string;
  bucket?: string;
  username?: string;
  accessKey?: string;
  secret?: string;
  remotePath?: string;
  port?: number;
  enabled?: boolean;
}

export interface ExternalServicePublic {
  id: string;
  provider: ExternalProvider | string;
  name: string;
  endpoint?: string;
  region?: string;
  bucket?: string;
  username?: string;
  accessKeyHint?: string;
  hasSecret: boolean;
  remotePath?: string;
  port?: number;
  enabled: boolean;
  lastTestOk?: boolean;
  lastTestMsg?: string;
  lastTestedAt?: string;
  createdAt?: string;
}

export interface ExternalServiceTestResult {
  ok: boolean;
  provider: string;
  message: string;
  latencyMs: number;
  items?: string[];
}

export interface RcloneRemoteInfo {
  name: string;
  type: string;
  scope?: string;
}

export interface RcloneRemotesResponse {
  configPath: string;
  remotes: RcloneRemoteInfo[];
}

export interface NetworkInterfaceInfo {
  name: string;
  ip: string;
  kind: 'lan' | 'tailscale' | 'zerotier' | 'vpn' | string;
  isMesh: boolean;
}

export interface NetworkInterfacesResponse {
  interfaces: NetworkInterfaceInfo[];
}

export interface WebhookConfig {
  id?: string;
  name: string;
  provider: 'discord' | 'slack' | 'telegram' | 'custom' | string;
  url: string;
  chatId?: string;
  events: string[];
  enabled: boolean;
  createdAt?: string;
}

export interface StreamStatus {
  running: boolean;
  port: number;
  bindLan: boolean;
  hasPin: boolean;
  baseUrl: string;
  lanUrls: string[];
  webdavUrl: string;
  lanWebdavUrls?: string[];
  bytesServed: number;
  rangeRequests: number;
  cacheHits: number;
  cacheMisses: number;
  cacheBytes: number;
  cacheMaxBytes: number;
  ramCacheBytes?: number;
  ramCacheMaxBytes?: number;
  ramCacheHits?: number;
  coalescedWaits?: number;
  prefetchCount?: number;
  avgCloudLatencyMs?: number;
  lastCloudLatencyMs?: number;
  activeStreams: number;
  mountCommands?: Record<string, string>;
}

export interface StreamStartInput {
  port?: number;
  bindLan?: boolean;
  pin?: string;
  cacheMaxMb?: number;
}

export interface StreamFileItem {
  folderId: string;
  folderName: string;
  name: string;
  relativePath: string;
  extension: string;
  category: 'game_iso' | 'video' | 'audio' | 'archive' | 'other' | string;
  platformLabel?: string;
  recommendedEmulator?: string;
  sizeBytes: number;
  localAvailable: boolean;
  cloudAvailable: boolean;
  remoteFileId?: string;
  localPath?: string;
  streamUrl: string;
  lanStreamUrl?: string;
  webdavUrl: string;
  modifiedAt?: string;
}

export interface StreamPlayResult {
  launched: boolean;
  mode: 'cloud_fuse' | 'cloud_http' | 'cloud_stream_cache' | 'local' | string;
  cloudOnly: boolean;
  emulatorId: string;
  emulatorName: string;
  folderId: string;
  folderName: string;
  fileName: string;
  target: string;
  saveDir?: string;
  message: string;
}

export interface StreamCloudOnlyResult {
  folderId: string;
  relativePath: string;
  remoteFileId: string;
  freedBytes: number;
  cloudOnly: boolean;
}

export interface StreamPrefetchResult {
  fileId: string;
  blocksLoaded: number;
  bytesLoaded: number;
}

export interface StreamShareLink {
  token: string;
  folderId: string;
  relativePath: string;
  fileName: string;
  url: string;
  lanUrl?: string;
  expiresAt: string;
  qrSvg: string;
}

export interface EmulatorInfo {
  id: string;
  name: string;
  binary: string;
  path?: string;
  installed: boolean;
  category: 'emulator' | 'player' | 'mount' | string;
  extensions: string[];
  guide?: string;
  sampleCommand?: string;
}

export interface SearchResultItem {
  folderId: string;
  folderName: string;
  name: string;
  relativePath: string;
  localPath?: string;
  extension: string;
  sizeBytes: number;
  modifiedAt?: string;
  source: 'local' | 'synced' | 'both' | string;
  remoteFileId?: string;
  authorEmail?: string;
}

export interface DuplicateFileEntry {
  folderId: string;
  folderName: string;
  relativePath: string;
  localPath: string;
  modifiedAt?: string;
}

export interface DuplicateGroup {
  md5: string;
  sizeBytes: number;
  count: number;
  reclaimableBytes: number;
  files: DuplicateFileEntry[];
}

export interface DuplicatesResponse {
  groups: DuplicateGroup[];
  totalReclaimableBytes: number;
}

export interface StorageAnalysis {
  totalBytes: number;
  totalFiles: number;
  byFolder: Array<{
    folderId: string;
    folderName: string;
    localPath: string;
    fileCount: number;
    totalBytes: number;
  }>;
  byCategory: Array<{
    category: string;
    fileCount: number;
    totalBytes: number;
  }>;
  largestFiles: Array<{
    folderId: string;
    folderName: string;
    relativePath: string;
    localPath: string;
    category: string;
    sizeBytes: number;
    modifiedAt?: string;
  }>;
}

export interface QuarantineItem {
  id: string;
  folderId: string;
  folderName: string;
  originalRelPath: string;
  quarantineRelPath: string;
  fileName: string;
  sizeBytes: number;
  quarantinedAt: string;
}

export interface VaultFileResult {
  outputPath: string;
  sizeBytes: number;
}

export interface FolderIgnoreResponse {
  folderId: string;
  content: string;
}

export interface FolderVerifyFileIssue {
  relativePath: string;
  status: 'modified' | 'missing' | 'corrupted' | 'untracked' | string;
  expectedMd5?: string;
  actualMd5?: string;
  detail: string;
}

export interface FolderVerifyResult {
  folderId: string;
  folderName: string;
  checkedCount: number;
  okCount: number;
  modifiedCount: number;
  missingCount: number;
  corruptedCount: number;
  untrackedCount: number;
  issues: FolderVerifyFileIssue[];
  verifiedAt: string;
}

export interface TagPinItem {
  id?: string;
  folderId: string;
  relativePath: string;
  tag?: string;
  pinned: boolean;
  color?: string;
  note?: string;
  updatedAt?: string;
}

export interface ConfigBackupPayload {
  version: string;
  exportedAt: string;
  settings: AppSettings;
  folders: SyncFolderConfig[];
  webhooks: WebhookConfig[];
  tags?: TagPinItem[];
}

export interface BackupImportResult {
  imported: Record<string, number>;
}

export interface DiagnosticsReport {
  version: string;
  os: string;
  arch: string;
  goVersion: string;
  uptimeSeconds: number;
  startedAt: string;
  memoryProfile: MemoryProfile | string;
  gameMode: boolean;
  quietHoursActive: boolean;
  heapAllocBytes: number;
  heapSysBytes: number;
  totalAllocBytes: number;
  rssBytes: number;
  numGoroutines: number;
  numCpu: number;
  sqlitePath: string;
  sqliteBytes: number;
  streamCacheBytes: number;
  streamRunning: boolean;
  foldersCount: number;
  lanInterfaces: NetworkInterfaceInfo[];
}

export interface CompactDBResult {
  beforeBytes: number;
  afterBytes: number;
  savedBytes: number;
}

export class DaemonClient {
  private baseUrl: string;
  private wsUrl: string;
  private token: string;

  constructor(conn: DaemonConnectionInfo) {
    this.baseUrl = conn.baseUrl;
    this.wsUrl = conn.wsUrl;
    this.token = conn.token;
  }

  private async request<T>(path: string, init?: RequestInit): Promise<T> {
    const res = await fetch(`${this.baseUrl}${path}`, {
      ...init,
      headers: {
        'Content-Type': 'application/json',
        'X-DriveSync-Token': this.token,
        ...(init?.headers ?? {}),
      },
    });
    const text = await res.text();
    const data = text ? JSON.parse(text) : {};
    if (!res.ok) {
      throw new Error(data.error || `Erro HTTP ${res.status}`);
    }
    return data as T;
  }

  getSnapshot(): Promise<DaemonSnapshot> {
    return this.request<DaemonSnapshot>('/api/snapshot');
  }

  saveOAuthClient(clientId: string, clientSecret: string): Promise<AccountInfo> {
    return this.request<AccountInfo>('/api/auth/oauth/client', {
      method: 'POST',
      body: JSON.stringify({ clientId, clientSecret }),
    });
  }

  uploadGoogleOAuthJson(rawJson: string): Promise<AccountInfo> {
    return this.request<AccountInfo>('/api/auth/oauth/google-json', {
      method: 'POST',
      body: rawJson,
    });
  }

  startOAuth(): Promise<{ authUrl: string; redirectUri: string }> {
    return this.request<{ authUrl: string; redirectUri: string }>('/api/auth/oauth/start', {
      method: 'POST',
    });
  }

  cancelOAuth(): Promise<{ ok: boolean }> {
    return this.request<{ ok: boolean }>('/api/auth/oauth/cancel', {
      method: 'POST',
    });
  }

  importFromRclone(remoteName = 'gdrive'): Promise<AccountInfo> {
    return this.request<AccountInfo>('/api/auth/import-rclone', {
      method: 'POST',
      body: JSON.stringify({ remoteName }),
    });
  }

  disconnectAccount(): Promise<{ ok: boolean }> {
    return this.request<{ ok: boolean }>('/api/auth/disconnect', {
      method: 'POST',
    });
  }

  resolveFolderCode(codeOrLink: string): Promise<ResolvedFolderCode> {
    return this.request<ResolvedFolderCode>('/api/drive/resolve-code', {
      method: 'POST',
      body: JSON.stringify({ codeOrLink }),
    });
  }

  generateFolderInvite(folderId: string): Promise<FolderInviteInfo> {
    return this.request<FolderInviteInfo>(`/api/folders/${encodeURIComponent(folderId)}/invite`, {
      method: 'POST',
    });
  }

  shareFolder(folderId: string, input: SharePermissionInput): Promise<{ shared: boolean }> {
    return this.request<{ shared: boolean }>(`/api/folders/${encodeURIComponent(folderId)}/share`, {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  listFolderContents(folderId: string, subpath = ''): Promise<FolderContentsResponse> {
    const q = new URLSearchParams({ subpath });
    return this.request<FolderContentsResponse>(
      `/api/folders/${encodeURIComponent(folderId)}/files?${q.toString()}`,
    );
  }

  createSubfolder(folderId: string, subpath: string, name: string): Promise<{ created: boolean }> {
    return this.request<{ created: boolean }>(
      `/api/folders/${encodeURIComponent(folderId)}/mkdir`,
      {
        method: 'POST',
        body: JSON.stringify({ subpath, name }),
      },
    );
  }

  importLocalPaths(
    folderId: string,
    subpath: string,
    paths: string[],
  ): Promise<ImportPathsResult> {
    return this.request<ImportPathsResult>(
      `/api/folders/${encodeURIComponent(folderId)}/import-paths`,
      {
        method: 'POST',
        body: JSON.stringify({ subpath, paths }),
      },
    );
  }

  listDriveFolders(parentId = 'root', shared = false): Promise<RemoteFolderItem[]> {
    const q = new URLSearchParams({ parentId, shared: String(shared) });
    return this.request<RemoteFolderItem[]>(`/api/drive/folders?${q.toString()}`);
  }

  createDriveFolder(name: string, parentId = 'root'): Promise<RemoteFolderItem> {
    return this.request<RemoteFolderItem>('/api/drive/folders', {
      method: 'POST',
      body: JSON.stringify({ name, parentId }),
    });
  }

  createSyncFolder(input: CreateFolderInput): Promise<SyncFolderConfig> {
    return this.request<SyncFolderConfig>('/api/folders', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  updateSyncFolder(folder: SyncFolderConfig): Promise<SyncFolderConfig> {
    return this.request<SyncFolderConfig>(`/api/folders/${encodeURIComponent(folder.id)}`, {
      method: 'PUT',
      body: JSON.stringify(folder),
    });
  }

  deleteSyncFolder(folderId: string): Promise<{ deleted: boolean }> {
    return this.request<{ deleted: boolean }>(`/api/folders/${encodeURIComponent(folderId)}`, {
      method: 'DELETE',
    });
  }

  syncNow(folderId: string): Promise<{ started: boolean }> {
    return this.request<{ started: boolean }>(`/api/folders/${encodeURIComponent(folderId)}/sync`, {
      method: 'POST',
    });
  }

  resendKeptFile(folderId: string, relativePath: string): Promise<{ started: boolean }> {
    return this.request<{ started: boolean }>(`/api/folders/${encodeURIComponent(folderId)}/resend`, {
      method: 'POST',
      body: JSON.stringify({ relativePath }),
    });
  }

  updateSettings(settings: AppSettings): Promise<AppSettings> {
    return this.request<AppSettings>('/api/settings', {
      method: 'PUT',
      body: JSON.stringify(settings),
    });
  }

  setGameMode(enabled: boolean): Promise<AppSettings> {
    return this.request<AppSettings>('/api/settings/game-mode', {
      method: 'POST',
      body: JSON.stringify({ enabled }),
    });
  }

  setMemoryProfile(profile: MemoryProfile): Promise<AppSettings> {
    return this.request<AppSettings>('/api/settings/memory-profile', {
      method: 'POST',
      body: JSON.stringify({ profile }),
    });
  }

  discoverAccountFolders(): Promise<DiscoveredRemoteFolder[]> {
    return this.request<DiscoveredRemoteFolder[]>('/api/account/folders');
  }

  syncDiscoveredFolders(
    basePath: string,
    folders: DiscoveredRemoteFolder[],
  ): Promise<SyncFolderConfig[]> {
    return this.request<SyncFolderConfig[]>('/api/account/sync-discovered', {
      method: 'POST',
      body: JSON.stringify({ basePath, folders }),
    });
  }

  forgetDevice(folderId: string, deviceId: string): Promise<{ deleted: boolean }> {
    return this.request<{ deleted: boolean }>(
      `/api/devices/${encodeURIComponent(folderId)}/${encodeURIComponent(deviceId)}`,
      { method: 'DELETE' },
    );
  }

  getFolderGraph(folderId: string): Promise<FolderGraphResponse> {
    return this.request<FolderGraphResponse>(`/api/folders/${encodeURIComponent(folderId)}/graph`);
  }

  createBranch(folderId: string, name: string, baseBranch?: string): Promise<FolderBranch> {
    return this.request<FolderBranch>(`/api/folders/${encodeURIComponent(folderId)}/branches`, {
      method: 'POST',
      body: JSON.stringify({ name, baseBranch }),
    });
  }

  updateBranchColor(folderId: string, branch: string, color: string): Promise<FolderBranch> {
    return this.request<FolderBranch>(
      `/api/folders/${encodeURIComponent(folderId)}/branches/color`,
      {
        method: 'POST',
        body: JSON.stringify({ branch, color }),
      },
    );
  }

  checkoutBranch(folderId: string, branch: string): Promise<SyncFolderConfig> {
    return this.request<SyncFolderConfig>(
      `/api/folders/${encodeURIComponent(folderId)}/checkout`,
      {
        method: 'POST',
        body: JSON.stringify({ branch }),
      },
    );
  }

  createCommit(folderId: string, message: string, branch?: string): Promise<FolderCommit> {
    return this.request<FolderCommit>(`/api/folders/${encodeURIComponent(folderId)}/commits`, {
      method: 'POST',
      body: JSON.stringify({ message, branch }),
    });
  }

  createMergeRequest(
    folderId: string,
    input: { sourceBranch: string; targetBranch: string; title?: string; description?: string },
  ): Promise<MergeRequest> {
    return this.request<MergeRequest>(
      `/api/folders/${encodeURIComponent(folderId)}/merge-requests`,
      {
        method: 'POST',
        body: JSON.stringify(input),
      },
    );
  }

  voteMergeRequest(
    folderId: string,
    mrId: string,
    input: { decision: 'approve' | 'reject'; comment?: string; autoExecute?: boolean },
  ): Promise<MergeRequest> {
    return this.request<MergeRequest>(
      `/api/folders/${encodeURIComponent(folderId)}/merge-requests/${encodeURIComponent(mrId)}/vote`,
      {
        method: 'POST',
        body: JSON.stringify(input),
      },
    );
  }

  executeMergeRequest(
    folderId: string,
    mrId: string,
    strategy: 'keep_both' | 'theirs' | 'ours' = 'keep_both',
  ): Promise<MergeBranchResult> {
    return this.request<MergeBranchResult>(
      `/api/folders/${encodeURIComponent(folderId)}/merge-requests/${encodeURIComponent(mrId)}/execute`,
      {
        method: 'POST',
        body: JSON.stringify({ strategy }),
      },
    );
  }

  mergeBranchDirect(
    folderId: string,
    sourceBranch: string,
    strategy: 'keep_both' | 'theirs' | 'ours' = 'keep_both',
  ): Promise<MergeBranchResult> {
    return this.request<MergeBranchResult>(`/api/folders/${encodeURIComponent(folderId)}/merge`, {
      method: 'POST',
      body: JSON.stringify({ sourceBranch, strategy }),
    });
  }

  getGitHubStatus(): Promise<GitHubAccountInfo> {
    return this.request<GitHubAccountInfo>('/api/github/status');
  }

  connectGitHub(input: { token?: string; useGhCli?: boolean }): Promise<GitHubAccountInfo> {
    return this.request<GitHubAccountInfo>('/api/github/connect', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  disconnectGitHub(): Promise<{ ok: boolean }> {
    return this.request<{ ok: boolean }>('/api/github/disconnect', {
      method: 'POST',
    });
  }

  listGitHubRepos(): Promise<GitHubRepoItem[]> {
    return this.request<GitHubRepoItem[]>('/api/github/repos');
  }

  createGitHubRepo(input: {
    name: string;
    description?: string;
    private: boolean;
  }): Promise<GitHubRepoItem> {
    return this.request<GitHubRepoItem>('/api/github/repos', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  syncUnified(
    folderId: string,
    input?: { commitMessage?: string; pushGitHub?: boolean },
  ): Promise<UnifiedSyncResult> {
    return this.request<UnifiedSyncResult>(
      `/api/folders/${encodeURIComponent(folderId)}/sync-unified`,
      {
        method: 'POST',
        body: JSON.stringify(input ?? { pushGitHub: true }),
      },
    );
  }

  // --- Serviços Externos, Rclone, Rede & Webhooks ---

  listExternalServices(): Promise<ExternalServicePublic[]> {
    return this.request<ExternalServicePublic[]>('/api/services/external');
  }

  saveExternalService(input: ExternalServiceInput): Promise<ExternalServicePublic> {
    return this.request<ExternalServicePublic>('/api/services/external', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  deleteExternalService(id: string): Promise<{ deleted: boolean }> {
    const q = new URLSearchParams({ id });
    return this.request<{ deleted: boolean }>(`/api/services/external?${q.toString()}`, {
      method: 'DELETE',
    });
  }

  testExternalService(
    input: Partial<ExternalServiceInput> & { id?: string },
  ): Promise<ExternalServiceTestResult> {
    return this.request<ExternalServiceTestResult>('/api/services/external/test', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  listRcloneRemotes(): Promise<RcloneRemotesResponse> {
    return this.request<RcloneRemotesResponse>('/api/services/rclone');
  }

  listNetworkInterfaces(): Promise<NetworkInterfacesResponse> {
    return this.request<NetworkInterfacesResponse>('/api/services/network');
  }

  listWebhooks(): Promise<WebhookConfig[]> {
    return this.request<WebhookConfig[]>('/api/webhooks');
  }

  saveWebhook(input: WebhookConfig): Promise<WebhookConfig> {
    return this.request<WebhookConfig>('/api/webhooks', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  deleteWebhook(id: string): Promise<{ deleted: boolean }> {
    const q = new URLSearchParams({ id });
    return this.request<{ deleted: boolean }>(`/api/webhooks?${q.toString()}`, {
      method: 'DELETE',
    });
  }

  testWebhook(input: WebhookConfig): Promise<{ ok: boolean }> {
    return this.request<{ ok: boolean }>('/api/webhooks/test', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  // --- Streaming de Rede & Emuladores ---

  getStreamStatus(): Promise<StreamStatus> {
    return this.request<StreamStatus>('/api/stream/status');
  }

  startStream(input?: StreamStartInput): Promise<StreamStatus> {
    return this.request<StreamStatus>('/api/stream/start', {
      method: 'POST',
      body: JSON.stringify(input ?? {}),
    });
  }

  stopStream(): Promise<StreamStatus> {
    return this.request<StreamStatus>('/api/stream/stop', {
      method: 'POST',
    });
  }

  listStreamFiles(opts?: { folderId?: string; category?: string }): Promise<StreamFileItem[]> {
    const q = new URLSearchParams();
    if (opts?.folderId) q.set('folderId', opts.folderId);
    if (opts?.category) q.set('category', opts.category);
    const qs = q.toString();
    return this.request<StreamFileItem[]>(`/api/stream/files${qs ? `?${qs}` : ''}`);
  }

  prefetchStreamFile(fileId: string, sizeBytes = 0): Promise<StreamPrefetchResult> {
    return this.request<StreamPrefetchResult>('/api/stream/prefetch', {
      method: 'POST',
      body: JSON.stringify({ fileId, sizeBytes }),
    });
  }

  createStreamShareLink(input: {
    folderId: string;
    relativePath: string;
    ttlMinutes?: number;
  }): Promise<StreamShareLink> {
    return this.request<StreamShareLink>('/api/stream/share-link', {
      method: 'POST',
      body: JSON.stringify({
        folderId: input.folderId,
        relativePath: input.relativePath,
        ttlMinutes: input.ttlMinutes ?? 60,
      }),
    });
  }

  listStreamEmulators(): Promise<EmulatorInfo[]> {
    return this.request<EmulatorInfo[]>('/api/stream/emulators');
  }

  launchStreamEmulator(emulatorId: string, target: string): Promise<{ launched: boolean }> {
    return this.request<{ launched: boolean }>('/api/stream/launch', {
      method: 'POST',
      body: JSON.stringify({ emulatorId, target }),
    });
  }

  playStreamItem(input: {
    folderId: string;
    relativePath: string;
    emulatorId?: string;
    preferCloud?: boolean;
  }): Promise<StreamPlayResult> {
    return this.request<StreamPlayResult>('/api/stream/play', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  setStreamFileCloudOnly(folderId: string, relativePath: string): Promise<StreamCloudOnlyResult> {
    return this.request<StreamCloudOnlyResult>('/api/stream/cloud-only', {
      method: 'POST',
      body: JSON.stringify({ folderId, relativePath }),
    });
  }

  clearStreamCache(): Promise<StreamStatus> {
    return this.request<StreamStatus>('/api/stream/cache/clear', {
      method: 'POST',
    });
  }

  // --- Modo Gamer Live, Perfis de Jogadores, Snapshots de Save & Kit Pendrive ---

  getGamerOverview(): Promise<GamerOverview> {
    return this.request<GamerOverview>('/api/gamer/overview');
  }

  initGamerLibrary(input?: GamerInitInput): Promise<GamerOverview> {
    return this.request<GamerOverview>('/api/gamer/init', {
      method: 'POST',
      body: JSON.stringify(input ?? {}),
    });
  }

  listGamerProfiles(): Promise<PlayerProfile[]> {
    return this.request<PlayerProfile[]>('/api/gamer/profiles');
  }

  createGamerProfile(name: string, avatarColor?: string): Promise<PlayerProfile> {
    return this.request<PlayerProfile>('/api/gamer/profiles', {
      method: 'POST',
      body: JSON.stringify({ name, avatarColor }),
    });
  }

  deleteGamerProfile(id: string, deleteFiles = false): Promise<{ deleted: boolean }> {
    const q = new URLSearchParams({ id, deleteFiles: String(deleteFiles) });
    return this.request<{ deleted: boolean }>(`/api/gamer/profiles?${q.toString()}`, {
      method: 'DELETE',
    });
  }

  activateGamerProfile(
    playerId: string,
  ): Promise<{ activePlayerId: string; profile: PlayerProfile }> {
    return this.request<{ activePlayerId: string; profile: PlayerProfile }>(
      '/api/gamer/profiles/activate',
      {
        method: 'POST',
        body: JSON.stringify({ playerId }),
      },
    );
  }

  listGamerSaveSnapshots(playerId?: string): Promise<SaveSnapshot[]> {
    const qs = playerId ? `?${new URLSearchParams({ playerId }).toString()}` : '';
    return this.request<SaveSnapshot[]>(`/api/gamer/saves/snapshots${qs}`);
  }

  createGamerSaveSnapshot(playerId: string, label?: string): Promise<SaveSnapshot> {
    return this.request<SaveSnapshot>('/api/gamer/saves/snapshot', {
      method: 'POST',
      body: JSON.stringify({ playerId, label }),
    });
  }

  restoreGamerSaveSnapshot(
    playerId: string,
    snapshotId: string,
  ): Promise<{ restoredFiles: number; backupSnapshotId: string }> {
    return this.request<{ restoredFiles: number; backupSnapshotId: string }>(
      '/api/gamer/saves/restore',
      {
        method: 'POST',
        body: JSON.stringify({ playerId, snapshotId }),
      },
    );
  }

  buildGamerUsbKit(req: UsbKitRequest): Promise<UsbKitResult> {
    return this.request<UsbKitResult>('/api/gamer/usb-kit/build', {
      method: 'POST',
      body: JSON.stringify(req),
    });
  }

  // --- Ferramentas, Cofre E2E, Quarentena, Busca, Ignore, Integridade, Tags, Backup & Diagnóstico ---

  searchFiles(opts: {
    q?: string;
    ext?: string;
    minSize?: number;
  }): Promise<SearchResultItem[]> {
    const q = new URLSearchParams();
    if (opts.q) q.set('q', opts.q);
    if (opts.ext) q.set('ext', opts.ext);
    if (opts.minSize && opts.minSize > 0) q.set('minSize', String(opts.minSize));
    const qs = q.toString();
    return this.request<SearchResultItem[]>(`/api/search${qs ? `?${qs}` : ''}`);
  }

  findDuplicates(): Promise<DuplicatesResponse> {
    return this.request<DuplicatesResponse>('/api/tools/duplicates');
  }

  analyzeStorage(): Promise<StorageAnalysis> {
    return this.request<StorageAnalysis>('/api/tools/storage');
  }

  listQuarantine(): Promise<QuarantineItem[]> {
    return this.request<QuarantineItem[]>('/api/quarantine');
  }

  restoreQuarantine(
    folderId: string,
    quarantineRelPath: string,
  ): Promise<{ restoredPath: string }> {
    return this.request<{ restoredPath: string }>('/api/quarantine/restore', {
      method: 'POST',
      body: JSON.stringify({ folderId, quarantineRelPath }),
    });
  }

  purgeQuarantine(opts?: {
    folderId?: string;
    quarantineRelPath?: string;
  }): Promise<{ removedCount: number; freedBytes: number }> {
    const q = new URLSearchParams();
    if (opts?.folderId) q.set('folderId', opts.folderId);
    if (opts?.quarantineRelPath) q.set('quarantineRelPath', opts.quarantineRelPath);
    const qs = q.toString();
    return this.request<{ removedCount: number; freedBytes: number }>(
      `/api/quarantine${qs ? `?${qs}` : ''}`,
      { method: 'DELETE' },
    );
  }

  vaultEncrypt(input: {
    sourcePath: string;
    destPath?: string;
    passphrase: string;
  }): Promise<VaultFileResult> {
    return this.request<VaultFileResult>('/api/vault/encrypt', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  vaultDecrypt(input: {
    sourcePath: string;
    destPath?: string;
    passphrase: string;
  }): Promise<VaultFileResult> {
    return this.request<VaultFileResult>('/api/vault/decrypt', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  getFolderIgnore(folderId: string): Promise<FolderIgnoreResponse> {
    return this.request<FolderIgnoreResponse>(
      `/api/folders/${encodeURIComponent(folderId)}/ignore`,
    );
  }

  saveFolderIgnore(folderId: string, content: string): Promise<{ saved: boolean }> {
    return this.request<{ saved: boolean }>(
      `/api/folders/${encodeURIComponent(folderId)}/ignore`,
      {
        method: 'PUT',
        body: JSON.stringify({ content }),
      },
    );
  }

  verifyFolderIntegrity(folderId: string): Promise<FolderVerifyResult> {
    return this.request<FolderVerifyResult>(
      `/api/folders/${encodeURIComponent(folderId)}/verify`,
      { method: 'POST' },
    );
  }

  listTags(folderId?: string): Promise<TagPinItem[]> {
    const qs = folderId ? `?${new URLSearchParams({ folderId }).toString()}` : '';
    return this.request<TagPinItem[]>(`/api/tags${qs}`);
  }

  saveTag(input: TagPinItem): Promise<TagPinItem> {
    return this.request<TagPinItem>('/api/tags', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }

  deleteTag(id: string): Promise<{ deleted: boolean }> {
    const q = new URLSearchParams({ id });
    return this.request<{ deleted: boolean }>(`/api/tags?${q.toString()}`, {
      method: 'DELETE',
    });
  }

  exportBackup(): Promise<ConfigBackupPayload> {
    return this.request<ConfigBackupPayload>('/api/backup/export');
  }

  importBackup(payload: ConfigBackupPayload): Promise<BackupImportResult> {
    return this.request<BackupImportResult>('/api/backup/import', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  getDiagnostics(): Promise<DiagnosticsReport> {
    return this.request<DiagnosticsReport>('/api/diagnostics');
  }

  compactDatabase(): Promise<CompactDBResult> {
    return this.request<CompactDBResult>('/api/diagnostics/compact-db', {
      method: 'POST',
    });
  }

  connectWebSocket(onMessage: (ev: { type: string; payload: unknown }) => void): () => void {
    let closed = false;
    let ws: WebSocket | null = null;
    let retryTimer: ReturnType<typeof setTimeout> | null = null;
    let retryDelayMs = 2500;

    const open = () => {
      if (closed) return;
      ws = new WebSocket(this.wsUrl);
      ws.onopen = () => {
        retryDelayMs = 2500;
      };
      ws.onmessage = (event) => {
        try {
          const parsed = JSON.parse(String(event.data));
          onMessage(parsed);
        } catch {
          // ignora mensagem malformada
        }
      };
      ws.onclose = () => {
        if (!closed) {
          retryTimer = setTimeout(open, retryDelayMs);
          retryDelayMs = Math.min(retryDelayMs * 2, 15000);
        }
      };
    };

    open();

    return () => {
      closed = true;
      if (retryTimer) clearTimeout(retryTimer);
      ws?.close();
    };
  }
}
