export type FolderKind = 'personal' | 'master';

export type FolderUsageMode = 'project' | 'personal_files';

export type SyncTargetMode = 'drive' | 'github' | 'drive_and_github';

export interface GitHubRepoLink {
  owner?: string;
  repo?: string;
  fullName?: string;
  cloneUrl?: string;
  htmlUrl?: string;
  branch?: string;
  private?: boolean;
  autoCommit?: boolean;
  lastPushedAt?: string;
}

export interface GitHubAccountInfo {
  connected: boolean;
  login?: string;
  name?: string;
  email?: string;
  avatarUrl?: string;
  authSource?: 'pat' | 'gh_cli' | 'none';
  hasGhCli?: boolean;
  hasGitCli?: boolean;
}

export interface GitHubRepoItem {
  id: number;
  name: string;
  fullName: string;
  owner: string;
  private: boolean;
  defaultBranch: string;
  cloneUrl: string;
  htmlUrl: string;
  description?: string;
  updatedAt?: string;
}

export interface UnifiedSyncResult {
  folderId: string;
  syncTarget: string;
  branch: string;
  localStatus: string;
  driveStatus: string;
  githubStatus: string;
  commitHash?: string;
  pushedToGitHub: boolean;
  conflictCreated: boolean;
  steps: string[];
  error?: string;
}

export interface ConnectedServiceStatus {
  id: string;
  name: string;
  category: 'cloud' | 'git' | 'backup' | string;
  connected: boolean;
  available: boolean;
  detail: string;
}

export type SyncDirection = 'bidirectional' | 'receive_only';

export type RemoteDeletePolicy = 'keep_local' | 'mirror_trash';

export type LocalDeletePolicy = 'ignore' | 'trash_remote';

export type SenderPolicyMode = 'all' | 'blocklist' | 'allowlist';

export type UnknownSenderAction = 'allow' | 'block';

export interface SenderRule {
  email: string;
  displayName?: string;
  allowed: boolean;
}

export interface SenderPolicy {
  mode: SenderPolicyMode;
  unknownSenderAction: UnknownSenderAction;
  rules: SenderRule[];
}

export interface KnownSender {
  folderId: string;
  email: string;
  displayName: string;
  lastSeenAt: string;
}

export interface SyncFolderConfig {
  id: string;
  name: string;
  localPath: string;
  remoteFolderId: string;
  remoteFolderName: string;
  kind: FolderKind;
  usageMode?: FolderUsageMode;
  syncTarget?: SyncTargetMode;
  github?: GitHubRepoLink;
  direction: SyncDirection;
  onRemoteDelete: RemoteDeletePolicy;
  onLocalDelete: LocalDeletePolicy;
  senderPolicy: SenderPolicy;
  paused: boolean;
  allowLargeFiles?: boolean;
  maxFileBytes?: number;
  shareCode?: string;
  activeBranch?: string;
  createdAt: string;
}

export type BranchKind = 'main' | 'personal' | 'collaborative' | 'feature' | 'conflict';

export interface FolderBranch {
  folderId: string;
  name: string;
  kind: BranchKind;
  headCommitId?: string;
  baseBranch?: string;
  ownerEmail?: string;
  ownerName?: string;
  members?: string[];
  memberNames?: string[];
  personalPath?: string;
  syncedWithMainAt?: string;
  fileCount?: number;
  color?: string;
  createdBy?: string;
  deviceId?: string;
  deviceName?: string;
  isConflict?: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface CommitFileChange {
  relativePath: string;
  action: 'add' | 'update' | 'delete' | 'conflict' | 'merge' | string;
  remoteFileId?: string;
  md5?: string;
  sizeBytes?: number;
  conflictCopy?: string;
}

export interface FolderCommit {
  id: string;
  folderId: string;
  branch: string;
  parentId?: string;
  message: string;
  authorEmail?: string;
  authorName?: string;
  deviceId?: string;
  deviceName?: string;
  isProjectEdit?: boolean;
  projectTag?: string;
  changes: CommitFileChange[];
  createdAt: string;
}

export interface ProjectDetectionInfo {
  isProject: boolean;
  projectKind?: string;
  markers?: string[];
  summary: string;
}

export interface MergeVote {
  mergeRequestId: string;
  voterEmail: string;
  voterName: string;
  deviceId?: string;
  decision: 'approve' | 'reject';
  comment?: string;
  votedAt: string;
}

export interface MergeRequest {
  id: string;
  folderId: string;
  sourceBranch: string;
  targetBranch: string;
  resultBranchName: string;
  kind: 'pair_merge' | 'to_main';
  title: string;
  description?: string;
  authorEmail: string;
  authorName: string;
  targetOwnerEmail?: string;
  requiredVotes: number;
  status: 'open' | 'approved' | 'merged' | 'rejected';
  votes: MergeVote[];
  approvalCount: number;
  rejectCount: number;
  conflictFiles: string[];
  mergeCommitId?: string;
  createdAt: string;
  updatedAt: string;
}

export interface FolderGraphResponse {
  folder: SyncFolderConfig;
  project: ProjectDetectionInfo;
  branches: FolderBranch[];
  commits: FolderCommit[];
  mergeRequests: MergeRequest[];
  devices: DeviceRegistration[];
  knownMembers: KnownSender[];
  minMainVotes: number;
  currentUserEmail: string;
  currentUserName: string;
}

export interface MergeBranchResult {
  sourceBranch: string;
  targetBranch: string;
  resultBranchName?: string;
  commitId: string;
  mergedFiles: string[];
  message: string;
}

export interface FolderInviteInfo {
  folderId: string;
  folderName: string;
  shortCode: string;
  fullCode: string;
  driveUrl: string;
  kind: FolderKind;
}

export interface ResolvedFolderCode {
  remoteFolderId: string;
  remoteFolderName: string;
  shortCode?: string;
  kind: FolderKind;
  ownerEmail?: string;
  ownerName?: string;
  canWrite: boolean;
  matchedBy: 'full_code' | 'drive_link' | 'short_code';
}

export interface SharePermissionInput {
  accessType: 'user' | 'anyone';
  role: 'reader' | 'writer';
  email?: string;
}

export interface FolderContentItem {
  name: string;
  relativePath: string;
  isDir: boolean;
  sizeBytes: number;
  modifiedAt: string;
  exceeds4gb: boolean;
  syncStatus?: 'synced' | 'sending' | 'pending' | 'blocked_4gb' | 'local_only';
  senderName?: string;
  senderEmail?: string;
}

export interface FolderContentsResponse {
  folderId: string;
  folderName: string;
  localPath: string;
  subpath: string;
  items: FolderContentItem[];
}

export interface ImportPathsResult {
  addedCount: number;
  skippedOver4GB: string[];
  errors: string[];
}

export type FolderSyncStatus = 'idle' | 'syncing' | 'ok' | 'warning' | 'error' | 'paused';

export interface FolderRuntimeState {
  folderId: string;
  status: FolderSyncStatus;
  message: string;
  lastSyncAt?: string;
  currentFile?: string;
  currentAction?: 'upload' | 'download';
  currentAuthor?: string;
  progressPercent?: number;
  bytesTransferred?: number;
  bytesTotal?: number;
  blocked4gbCount: number;
  ignoredSenderCount: number;
  keptLocalCount: number;
  syncedFilesCount: number;
}

export interface DeviceRegistration {
  deviceId: string;
  deviceName: string;
  platform: 'linux' | 'windows' | 'android' | 'ios' | 'macos' | string;
  arch: string;
  appVersion: string;
  accountEmail: string;
  syncMode: SyncDirection;
  folderId: string;
  status: 'online' | 'syncing' | 'paused' | 'readonly';
  lastSeenAt: string;
  isCurrentDevice?: boolean;
}

export interface AccountInfo {
  connected: boolean;
  email: string;
  displayName: string;
  authSource: 'oauth_pkce' | 'rclone_import' | 'none';
  hasCustomOAuthClient: boolean;
}

export type MemoryProfile = 'ultra_light' | 'balanced' | 'performance';

export interface AppSettings {
  deviceId: string;
  deviceName: string;
  maxUploadBytes: number;
  pollIntervalSeconds: number;
  startOnBoot: boolean;
  minimizeToTray: boolean;
  enableWaybarBridge: boolean;
  defaultOnRemoteDelete: RemoteDeletePolicy;
  syncRootPath?: string;
  autoSyncAccountFolders?: boolean;
  memoryProfile?: MemoryProfile;
  gameMode?: boolean;
  maxUploadKbps?: number;
  maxDownloadKbps?: number;
  quietHoursStart?: string;
  quietHoursEnd?: string;
  streamPort?: number;
  streamBindLan?: boolean;
  streamCacheMaxMb?: number;
  streamPin?: string;
}

export type BlockReason = 'exceeds_4gb' | 'sender_blocked' | 'ignore_pattern';

export interface BlockedFileEntry {
  id: number;
  folderId: string;
  folderName: string;
  relativePath: string;
  localPath?: string;
  fileSizeBytes: number;
  authorEmail?: string;
  authorName?: string;
  reason: BlockReason;
  detail: string;
  detectedAt: string;
}

export type ActivityLevel = 'info' | 'success' | 'warning' | 'error';

export interface ActivityEvent {
  id: number;
  folderId: string;
  folderName: string;
  kind:
    | 'upload'
    | 'download'
    | 'kept_local'
    | 'trashed_local'
    | 'blocked_4gb'
    | 'blocked_sender'
    | 'conflict'
    | 'sync_error'
    | 'system';
  level: ActivityLevel;
  message: string;
  relativePath?: string;
  authorEmail?: string;
  fileSizeBytes?: number;
  createdAt: string;
}

export interface RemoteFolderItem {
  id: string;
  name: string;
  shared: boolean;
  ownerEmail?: string;
  ownerName?: string;
  canWrite: boolean;
}

export interface DiscoveredRemoteFolder {
  remoteFolderId: string;
  remoteFolderName: string;
  kind: FolderKind;
  shortCode?: string;
  ownerEmail?: string;
  ownerName?: string;
  canWrite: boolean;
  deviceNames: string[];
  devices?: DeviceRegistration[];
  onRemoteDelete: RemoteDeletePolicy;
  onLocalDelete: LocalDeletePolicy;
  direction: SyncDirection;
  senderPolicy?: SenderPolicy;
}

export interface DaemonSnapshot {
  account: AccountInfo;
  github?: GitHubAccountInfo;
  services?: ConnectedServiceStatus[];
  settings: AppSettings;
  folders: SyncFolderConfig[];
  runtime: Record<string, FolderRuntimeState>;
  devices: DeviceRegistration[];
  knownSenders: KnownSender[];
  blockedFiles: BlockedFileEntry[];
  recentActivity: ActivityEvent[];
  discoveredFolders?: DiscoveredRemoteFolder[];
}

export interface CreateFolderInput {
  name: string;
  localPath: string;
  remoteFolderId: string;
  remoteFolderName: string;
  kind: FolderKind;
  usageMode?: FolderUsageMode;
  syncTarget?: SyncTargetMode;
  github?: GitHubRepoLink;
  direction: SyncDirection;
  onRemoteDelete: RemoteDeletePolicy;
  onLocalDelete: LocalDeletePolicy;
  senderPolicy: SenderPolicy;
  allowLargeFiles?: boolean;
  maxFileBytes?: number;
}

export type AppUpdatePlatform = 'windows' | 'linux' | 'macos' | 'android';

export interface AppUpdateCheckResult {
  currentVersion: string;
  latestVersion: string;
  hasUpdate: boolean;
  releaseUrl: string;
  downloadUrl: string;
  assetName: string;
  assetSizeBytes?: number;
  releaseNotes?: string;
  publishedAt?: string;
  checkedAt: string;
}

// --- Serviços Multi-Nuvem, Webhooks, Rclone e Rede ---

export type ExternalServiceProvider =
  | 'gitlab'
  | 's3'
  | 'webdav'
  | 'dropbox'
  | 'onedrive'
  | 'sftp_lan';

export interface ExternalServicePublic {
  id: string;
  provider: ExternalServiceProvider;
  name: string;
  endpoint?: string;
  bucket?: string;
  region?: string;
  basePath?: string;
  username?: string;
  port?: number;
  hasSecret: boolean;
  enabled: boolean;
  status?: 'connected' | 'disconnected' | 'error' | 'testing' | string;
  lastTestedAt?: string;
  lastError?: string;
  createdAt: string;
  updatedAt?: string;
}

export interface ExternalServiceInput {
  id?: string;
  provider: ExternalServiceProvider;
  name: string;
  endpoint?: string;
  bucket?: string;
  region?: string;
  basePath?: string;
  username?: string;
  secret?: string;
  accessKey?: string;
  port?: number;
  enabled?: boolean;
}

export interface WebhookConfig {
  id: string;
  name: string;
  url: string;
  provider?: 'discord' | 'telegram' | 'slack' | 'generic' | string;
  events: string[];
  secret?: string;
  enabled: boolean;
  lastTriggeredAt?: string;
  lastStatusCode?: number;
  lastError?: string;
  createdAt?: string;
}

export interface RcloneRemoteInfo {
  name: string;
  type: string;
  configured: boolean;
  description?: string;
}

export interface NetworkInfo {
  hostname: string;
  localIp: string;
  ips: string[];
  platform: string;
  arch: string;
  streamPort?: number;
  webdavUrl?: string;
  httpStreamUrl?: string;
}

// --- Streaming de Rede / WebDAV / PS2 & Emuladores ---

export interface StreamStatus {
  running: boolean;
  port: number;
  bindLan: boolean;
  localUrl: string;
  lanUrl?: string;
  webdavUrl: string;
  lanWebdavUrl?: string;
  pinRequired: boolean;
  activeClients: number;
  bytesServed: number;
  cacheUsedBytes?: number;
  cacheMaxBytes?: number;
  cacheMaxMb?: number;
  foldersExposed?: number;
  startedAt?: string;
  error?: string;
}

export interface StreamFileItem {
  id?: string;
  folderId: string;
  folderName?: string;
  name: string;
  relativePath: string;
  sizeBytes: number;
  mimeType?: string;
  category?: 'video' | 'audio' | 'image' | 'game_iso' | 'document' | 'archive' | 'other' | string;
  streamUrl: string;
  webdavUrl?: string;
  modifiedAt?: string;
  isRemoteOnly?: boolean;
  cached?: boolean;
}

export interface StreamShareLink {
  id: string;
  token: string;
  folderId: string;
  relativePath: string;
  fileName?: string;
  url: string;
  lanUrl?: string;
  expiresAt?: string;
  maxDownloads?: number;
  downloadsCount: number;
  hasPin?: boolean;
  createdAt: string;
}

export interface EmulatorInfo {
  id: string;
  name: string;
  platform: 'ps2' | 'ps1' | 'psp' | 'gamecube_wii' | 'switch' | 'retroarch' | 'other' | string;
  installed: boolean;
  executablePath?: string;
  supportedExtensions: string[];
  supportsWebDavMount?: boolean;
  supportsHttpStream?: boolean;
  recommendedMountHint?: string;
}

// --- Busca, Ferramentas, Quarentena, Integridade, Diagnóstico e Tags ---

export interface SearchResultItem {
  folderId: string;
  folderName: string;
  name: string;
  relativePath: string;
  localPath?: string;
  sizeBytes: number;
  modifiedAt: string;
  isDir?: boolean;
  extension?: string;
  mimeType?: string;
  tags?: string[];
  pinned?: boolean;
  matchScore?: number;
}

export interface DuplicateGroup {
  hash: string;
  sizeBytes: number;
  wastedBytes: number;
  count: number;
  files: Array<{
    folderId: string;
    folderName: string;
    relativePath: string;
    localPath: string;
    modifiedAt: string;
  }>;
}

export interface StorageAnalysis {
  totalFiles: number;
  totalBytes: number;
  duplicateGroupsCount?: number;
  duplicateWastedBytes?: number;
  quarantineBytes?: number;
  byFolder: Array<{
    folderId: string;
    folderName: string;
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
    sizeBytes: number;
    modifiedAt?: string;
  }>;
  analyzedAt: string;
}

export interface QuarantineItem {
  id: string;
  folderId: string;
  folderName: string;
  originalPath: string;
  quarantinePath: string;
  fileName: string;
  sizeBytes: number;
  reason?: string;
  deletedAt: string;
  expiresAt?: string;
}

export interface FolderVerifyResult {
  folderId: string;
  folderName?: string;
  checkedFiles: number;
  okCount: number;
  missingLocal: string[];
  missingRemote: string[];
  hashMismatch: string[];
  errors?: string[];
  durationMs?: number;
  verifiedAt: string;
}

export interface DiagnosticsReport {
  appVersion: string;
  platform: string;
  arch: string;
  goVersion?: string;
  uptimeSeconds?: number;
  memoryAllocMb?: number;
  memoryRssMb?: number;
  memoryProfile?: MemoryProfile;
  googleDriveConnected: boolean;
  githubConnected?: boolean;
  internetReachable?: boolean;
  streamRunning?: boolean;
  foldersCount: number;
  activeSyncsCount?: number;
  blockedFilesCount?: number;
  quarantineCount?: number;
  checks: Array<{
    name: string;
    status: 'ok' | 'warning' | 'error';
    detail: string;
  }>;
  generatedAt: string;
}

export interface TagPinItem {
  folderId: string;
  relativePath: string;
  tags: string[];
  pinned: boolean;
  color?: string;
  note?: string;
  updatedAt: string;
}

// --- Modo Gamer Live, Biblioteca Grande (até 32 GiB), Perfis de Save e Kit Pendrive ---

export interface PlayerProfile {
  id: string;
  name: string;
  slug: string;
  avatarColor: string;
  savePath: string;
  fileCount: number;
  totalBytes: number;
  active: boolean;
  createdAt: string;
  lastUsedAt?: string;
}

export interface SaveSnapshot {
  id: string;
  playerId: string;
  playerName: string;
  label: string;
  fileCount: number;
  totalBytes: number;
  createdAt: string;
  path: string;
}

export interface FreeGameItem {
  id: string;
  name: string;
  genre: string;
  license: string;
  approxSize: string;
  platforms: Array<'windows' | 'linux' | 'macos' | 'android' | string>;
  description: string;
  officialUrl: string;
  downloadUrl?: string;
}

export interface OfficialEmulatorItem {
  id: string;
  name: string;
  systems: string;
  license: string;
  platforms: Array<'windows' | 'linux' | 'macos' | 'android' | string>;
  description: string;
  officialUrl: string;
  portableTip?: string;
}

export interface GamerLibraryFile {
  name: string;
  relativePath: string;
  extension: string;
  sizeBytes: number;
  modifiedAt: string;
}

export interface GamerOverview {
  initialized: boolean;
  libraryPath: string;
  folderId?: string;
  maxFileBytes: number;
  allowLargeFiles: boolean;
  activePlayerId?: string;
  activePlayerName?: string;
  profiles: PlayerProfile[];
  libraryFiles: GamerLibraryFile[];
  freeGames: FreeGameItem[];
  officialEmulators: OfficialEmulatorItem[];
}

export interface GamerInitInput {
  basePath?: string;
  folderName?: string;
  playerName?: string;
  avatarColor?: string;
  registerFolder?: boolean;
  remoteFolderId?: string;
  remoteFolderName?: string;
  kind?: FolderKind;
  direction?: SyncDirection;
  maxFileBytes?: number;
}

export interface UsbKitRequest {
  targetDir: string;
  libraryName?: string;
  shareCode?: string;
  driveLink?: string;
  includeSeed?: boolean;
  includeSaves?: boolean;
  maxSeedBytes?: number;
  binariesDir?: string;
}

export interface UsbKitResult {
  kitPath: string;
  manifestPath: string;
  scriptsCreated: string[];
  binariesCopied: string[];
  seedFilesCopied: number;
  seedBytesCopied: number;
  seedSkippedCount?: number;
  warnings?: string[];
  createdAt: string;
}
