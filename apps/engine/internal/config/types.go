package config

import "strings"

const (
	// MaxUploadBytes é o limite rígido padrão de 4 GiB (4.294.967.296 bytes) por arquivo enviado.
	MaxUploadBytes int64 = 4 * 1024 * 1024 * 1024

	// LargeLibraryMaxUploadBytes é o limite opcional de 32 GiB (34.359.738.368 bytes) para pastas no Modo Biblioteca Grande.
	LargeLibraryMaxUploadBytes int64 = 32 * 1024 * 1024 * 1024

	ControlDirName    = ".drivesync"
	QuarantineDirName = ".DriveSync-Quarentena"
	DefaultBranchName = "main"
	MinMainMergeVotes = 3
	AppVersion        = "0.8.0"
)

type FolderKind string

const (
	FolderKindPersonal FolderKind = "personal"
	FolderKindMaster   FolderKind = "master"
)

type FolderUsageMode string

const (
	UsageModeProject       FolderUsageMode = "project"
	UsageModePersonalFiles FolderUsageMode = "personal_files"
)

type SyncTargetMode string

const (
	SyncTargetDrive          SyncTargetMode = "drive"
	SyncTargetGitHub         SyncTargetMode = "github"
	SyncTargetDriveAndGitHub SyncTargetMode = "drive_and_github"
)

type GitHubRepoLink struct {
	Owner        string `json:"owner,omitempty"`
	Repo         string `json:"repo,omitempty"`
	FullName     string `json:"fullName,omitempty"`
	CloneURL     string `json:"cloneUrl,omitempty"`
	HTMLURL      string `json:"htmlUrl,omitempty"`
	Branch       string `json:"branch,omitempty"`
	Private      bool   `json:"private,omitempty"`
	AutoCommit   bool   `json:"autoCommit,omitempty"`
	LastPushedAt string `json:"lastPushedAt,omitempty"`
}

type GitHubAccountInfo struct {
	Connected  bool   `json:"connected"`
	Login      string `json:"login,omitempty"`
	Name       string `json:"name,omitempty"`
	Email      string `json:"email,omitempty"`
	AvatarURL  string `json:"avatarUrl,omitempty"`
	AuthSource string `json:"authSource,omitempty"` // pat | gh_cli | none
	HasGHCLI   bool   `json:"hasGhCli,omitempty"`
	HasGitCLI  bool   `json:"hasGitCli,omitempty"`
}

type GitHubRepoItem struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	FullName      string `json:"fullName"`
	Owner         string `json:"owner"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"defaultBranch"`
	CloneURL      string `json:"cloneUrl"`
	HTMLURL       string `json:"htmlUrl"`
	Description   string `json:"description,omitempty"`
	UpdatedAt     string `json:"updatedAt,omitempty"`
}

type UnifiedSyncResult struct {
	FolderID        string   `json:"folderId"`
	SyncTarget      string   `json:"syncTarget"`
	Branch          string   `json:"branch"`
	LocalStatus     string   `json:"localStatus"`
	DriveStatus     string   `json:"driveStatus"`
	GitHubStatus    string   `json:"githubStatus"`
	CommitHash      string   `json:"commitHash,omitempty"`
	PushedToGitHub  bool     `json:"pushedToGitHub"`
	ConflictCreated bool     `json:"conflictCreated"`
	Steps           []string `json:"steps"`
	Error           string   `json:"error,omitempty"`
}

type ConnectedServiceStatus struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category"` // cloud | git | backup
	Connected bool   `json:"connected"`
	Available bool   `json:"available"`
	Detail    string `json:"detail"`
}

type SyncDirection string

const (
	DirectionBidirectional SyncDirection = "bidirectional"
	DirectionReceiveOnly   SyncDirection = "receive_only"
)

type RemoteDeletePolicy string

const (
	RemoteDeleteKeepLocal   RemoteDeletePolicy = "keep_local"
	RemoteDeleteMirrorTrash RemoteDeletePolicy = "mirror_trash"
)

type LocalDeletePolicy string

const (
	LocalDeleteIgnore      LocalDeletePolicy = "ignore"
	LocalDeleteTrashRemote LocalDeletePolicy = "trash_remote"
)

type SenderPolicyMode string

const (
	SenderModeAll       SenderPolicyMode = "all"
	SenderModeBlocklist SenderPolicyMode = "blocklist"
	SenderModeAllowlist SenderPolicyMode = "allowlist"
)

type SenderRule struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName,omitempty"`
	Allowed     bool   `json:"allowed"`
}

type SenderPolicy struct {
	Mode                SenderPolicyMode `json:"mode"`
	UnknownSenderAction string           `json:"unknownSenderAction"` // "allow" | "block"
	Rules               []SenderRule     `json:"rules"`
}

type KnownSender struct {
	FolderID    string `json:"folderId"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	LastSeenAt  string `json:"lastSeenAt"`
}

type SyncFolderConfig struct {
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	LocalPath        string             `json:"localPath"`
	RemoteFolderID   string             `json:"remoteFolderId"`
	RemoteFolderName string             `json:"remoteFolderName"`
	Kind             FolderKind         `json:"kind"`
	UsageMode        FolderUsageMode    `json:"usageMode,omitempty"`
	SyncTarget       SyncTargetMode     `json:"syncTarget,omitempty"`
	GitHub           *GitHubRepoLink    `json:"github,omitempty"`
	Direction        SyncDirection      `json:"direction"`
	OnRemoteDelete   RemoteDeletePolicy `json:"onRemoteDelete"`
	OnLocalDelete    LocalDeletePolicy  `json:"onLocalDelete"`
	SenderPolicy     SenderPolicy       `json:"senderPolicy"`
	Paused           bool               `json:"paused"`
	ShareCode        string             `json:"shareCode,omitempty"`
	ActiveBranch     string             `json:"activeBranch,omitempty"`
	AllowLargeFiles  bool               `json:"allowLargeFiles,omitempty"`
	MaxFileBytes     int64              `json:"maxFileBytes,omitempty"`
	CreatedAt        string             `json:"createdAt"`
}

type BranchKind string

const (
	BranchKindMain          BranchKind = "main"
	BranchKindPersonal      BranchKind = "personal"
	BranchKindCollaborative BranchKind = "collaborative"
	BranchKindFeature       BranchKind = "feature"
	BranchKindConflict      BranchKind = "conflict"
)

type FolderBranch struct {
	FolderID         string     `json:"folderId"`
	Name             string     `json:"name"`
	Kind             BranchKind `json:"kind"`
	HeadCommitID     string     `json:"headCommitId,omitempty"`
	BaseBranch       string     `json:"baseBranch,omitempty"`
	OwnerEmail       string     `json:"ownerEmail,omitempty"`
	OwnerName        string     `json:"ownerName,omitempty"`
	Members          []string   `json:"members,omitempty"`
	MemberNames      []string   `json:"memberNames,omitempty"`
	PersonalPath     string     `json:"personalPath,omitempty"`
	SyncedWithMainAt string     `json:"syncedWithMainAt,omitempty"`
	FileCount        int        `json:"fileCount,omitempty"`
	Color            string     `json:"color,omitempty"`
	CreatedBy        string     `json:"createdBy,omitempty"`
	DeviceID         string     `json:"deviceId,omitempty"`
	DeviceName       string     `json:"deviceName,omitempty"`
	IsConflict       bool       `json:"isConflict,omitempty"`
	CreatedAt        string     `json:"createdAt"`
	UpdatedAt        string     `json:"updatedAt"`
}

type CommitFileChange struct {
	RelativePath string `json:"relativePath"`
	Action       string `json:"action"` // add | update | delete | conflict | merge
	RemoteFileID string `json:"remoteFileId,omitempty"`
	MD5          string `json:"md5,omitempty"`
	SizeBytes    int64  `json:"sizeBytes,omitempty"`
	ConflictCopy string `json:"conflictCopy,omitempty"`
}

type FolderCommit struct {
	ID            string             `json:"id"`
	FolderID      string             `json:"folderId"`
	Branch        string             `json:"branch"`
	ParentID      string             `json:"parentId,omitempty"`
	Message       string             `json:"message"`
	AuthorEmail   string             `json:"authorEmail,omitempty"`
	AuthorName    string             `json:"authorName,omitempty"`
	DeviceID      string             `json:"deviceId,omitempty"`
	DeviceName    string             `json:"deviceName,omitempty"`
	IsProjectEdit bool               `json:"isProjectEdit,omitempty"`
	ProjectTag    string             `json:"projectTag,omitempty"`
	Changes       []CommitFileChange `json:"changes"`
	CreatedAt     string             `json:"createdAt"`
}

type ProjectDetectionInfo struct {
	IsProject   bool     `json:"isProject"`
	ProjectKind string   `json:"projectKind,omitempty"`
	Markers     []string `json:"markers,omitempty"`
	Summary     string   `json:"summary"`
}

type MergeVote struct {
	MergeRequestID string `json:"mergeRequestId"`
	VoterEmail     string `json:"voterEmail"`
	VoterName      string `json:"voterName"`
	DeviceID       string `json:"deviceId,omitempty"`
	Decision       string `json:"decision"` // "approve" | "reject"
	Comment        string `json:"comment,omitempty"`
	VotedAt        string `json:"votedAt"`
}

type MergeRequest struct {
	ID               string      `json:"id"`
	FolderID         string      `json:"folderId"`
	SourceBranch     string      `json:"sourceBranch"`
	TargetBranch     string      `json:"targetBranch"`
	ResultBranchName string      `json:"resultBranchName"`
	Kind             string      `json:"kind"` // "pair_merge" | "to_main"
	Title            string      `json:"title"`
	Description      string      `json:"description,omitempty"`
	AuthorEmail      string      `json:"authorEmail"`
	AuthorName       string      `json:"authorName"`
	TargetOwnerEmail string      `json:"targetOwnerEmail,omitempty"`
	RequiredVotes    int         `json:"requiredVotes"`
	Status           string      `json:"status"` // "open" | "approved" | "merged" | "rejected"
	Votes            []MergeVote `json:"votes"`
	ApprovalCount    int         `json:"approvalCount"`
	RejectCount      int         `json:"rejectCount"`
	ConflictFiles    []string    `json:"conflictFiles"`
	MergeCommitID    string      `json:"mergeCommitId,omitempty"`
	CreatedAt        string      `json:"createdAt"`
	UpdatedAt        string      `json:"updatedAt"`
}

type FolderGraphResponse struct {
	Folder           SyncFolderConfig     `json:"folder"`
	Project          ProjectDetectionInfo `json:"project"`
	Branches         []FolderBranch       `json:"branches"`
	Commits          []FolderCommit       `json:"commits"`
	MergeRequests    []MergeRequest       `json:"mergeRequests"`
	Devices          []DeviceRegistration `json:"devices"`
	KnownMembers     []KnownSender        `json:"knownMembers"`
	MinMainVotes     int                  `json:"minMainVotes"`
	CurrentUserEmail string               `json:"currentUserEmail"`
	CurrentUserName  string               `json:"currentUserName"`
}

type MergeBranchResult struct {
	SourceBranch     string   `json:"sourceBranch"`
	TargetBranch     string   `json:"targetBranch"`
	ResultBranchName string   `json:"resultBranchName,omitempty"`
	CommitID         string   `json:"commitId"`
	MergedFiles      []string `json:"mergedFiles"`
	Message          string   `json:"message"`
}

// EffectiveBranch retorna a branch ativa da pasta (padrão "main").
func EffectiveBranch(raw string) string {
	if norm, ok := NormalizeBranchName(raw); ok {
		return norm
	}
	return DefaultBranchName
}

// NormalizeBranchName valida e normaliza um nome de branch no estilo Git/GitHub,
// permitindo também nomes colaborativos legíveis como "João + Luiz".
func NormalizeBranchName(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, "/")
	// Colapsa espaços duplicados internos
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	if s == "" || len(s) > 96 {
		return "", false
	}
	if strings.Contains(s, "..") || strings.Contains(s, "//") || strings.ContainsAny(s, `\:*?<>|"'`+"\x00\r\n\t") {
		return "", false
	}
	for _, seg := range strings.Split(s, "/") {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, ".") || strings.HasSuffix(seg, ".") {
			return "", false
		}
	}
	return s, true
}

type FolderInviteInfo struct {
	FolderID   string     `json:"folderId"`
	FolderName string     `json:"folderName"`
	ShortCode  string     `json:"shortCode"`
	FullCode   string     `json:"fullCode"`
	DriveURL   string     `json:"driveUrl"`
	Kind       FolderKind `json:"kind"`
}

type ResolvedFolderCode struct {
	RemoteFolderID   string     `json:"remoteFolderId"`
	RemoteFolderName string     `json:"remoteFolderName"`
	ShortCode        string     `json:"shortCode,omitempty"`
	Kind             FolderKind `json:"kind"`
	OwnerEmail       string     `json:"ownerEmail,omitempty"`
	OwnerName        string     `json:"ownerName,omitempty"`
	CanWrite         bool       `json:"canWrite"`
	MatchedBy        string     `json:"matchedBy"` // full_code | drive_link | short_code
}

type SharePermissionInput struct {
	AccessType string `json:"accessType"` // "user" | "anyone"
	Role       string `json:"role"`       // "reader" | "writer"
	Email      string `json:"email,omitempty"`
}

type FolderContentItem struct {
	Name         string `json:"name"`
	RelativePath string `json:"relativePath"`
	IsDir        bool   `json:"isDir"`
	SizeBytes    int64  `json:"sizeBytes"`
	ModifiedAt   string `json:"modifiedAt"`
	Exceeds4GB   bool   `json:"exceeds4gb"`
	SyncStatus   string `json:"syncStatus,omitempty"`
	SenderName   string `json:"senderName,omitempty"`
	SenderEmail  string `json:"senderEmail,omitempty"`
}

type FolderContentsResponse struct {
	FolderID   string              `json:"folderId"`
	FolderName string              `json:"folderName"`
	LocalPath  string              `json:"localPath"`
	Subpath    string              `json:"subpath"`
	Items      []FolderContentItem `json:"items"`
}

type ImportPathsResult struct {
	AddedCount     int      `json:"addedCount"`
	SkippedOver4GB []string `json:"skippedOver4GB"`
	Errors         []string `json:"errors"`
}

type CreateFolderInput struct {
	Name             string             `json:"name"`
	LocalPath        string             `json:"localPath"`
	RemoteFolderID   string             `json:"remoteFolderId"`
	RemoteFolderName string             `json:"remoteFolderName"`
	Kind             FolderKind         `json:"kind"`
	UsageMode        FolderUsageMode    `json:"usageMode,omitempty"`
	SyncTarget       SyncTargetMode     `json:"syncTarget,omitempty"`
	GitHub           *GitHubRepoLink    `json:"github,omitempty"`
	Direction        SyncDirection      `json:"direction"`
	OnRemoteDelete   RemoteDeletePolicy `json:"onRemoteDelete"`
	OnLocalDelete    LocalDeletePolicy  `json:"onLocalDelete"`
	SenderPolicy     SenderPolicy       `json:"senderPolicy"`
	AllowLargeFiles  bool               `json:"allowLargeFiles,omitempty"`
	MaxFileBytes     int64              `json:"maxFileBytes,omitempty"`
}

// EffectiveFolderMaxBytes calcula o limite efetivo de upload (em bytes) para uma pasta.
// Pastas com AllowLargeFiles=true ("Modo Biblioteca Grande") suportam até 32 GiB;
// pastas comuns respeitam settings.MaxUploadBytes travado no teto padrão de 4 GiB.
func EffectiveFolderMaxBytes(folder SyncFolderConfig, settings AppSettings) int64 {
	if folder.AllowLargeFiles {
		if folder.MaxFileBytes > 0 && folder.MaxFileBytes <= LargeLibraryMaxUploadBytes {
			return folder.MaxFileBytes
		}
		return LargeLibraryMaxUploadBytes
	}
	maxBytes := settings.MaxUploadBytes
	if maxBytes <= 0 || maxBytes > MaxUploadBytes {
		maxBytes = MaxUploadBytes
	}
	return maxBytes
}

type FolderRuntimeState struct {
	FolderID           string  `json:"folderId"`
	Status             string  `json:"status"` // idle | syncing | ok | warning | error | paused
	Message            string  `json:"message"`
	LastSyncAt         string  `json:"lastSyncAt,omitempty"`
	CurrentFile        string  `json:"currentFile,omitempty"`
	CurrentAction      string  `json:"currentAction,omitempty"`
	CurrentAuthor      string  `json:"currentAuthor,omitempty"`
	ProgressPercent    float64 `json:"progressPercent,omitempty"`
	BytesTransferred   int64   `json:"bytesTransferred,omitempty"`
	BytesTotal         int64   `json:"bytesTotal,omitempty"`
	Blocked4GBCount    int     `json:"blocked4gbCount"`
	IgnoredSenderCount int     `json:"ignoredSenderCount"`
	KeptLocalCount     int     `json:"keptLocalCount"`
	SyncedFilesCount   int     `json:"syncedFilesCount"`
}

func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

type DeviceRegistration struct {
	DeviceID        string        `json:"deviceId"`
	DeviceName      string        `json:"deviceName"`
	Platform        string        `json:"platform"`
	Arch            string        `json:"arch"`
	AppVersion      string        `json:"appVersion"`
	AccountEmail    string        `json:"accountEmail"`
	SyncMode        SyncDirection `json:"syncMode"`
	FolderID        string        `json:"folderId"`
	Status          string        `json:"status"` // online | syncing | paused | readonly
	LastSeenAt      string        `json:"lastSeenAt"`
	IsCurrentDevice bool          `json:"isCurrentDevice,omitempty"`
}

type AccountInfo struct {
	Connected            bool   `json:"connected"`
	Email                string `json:"email"`
	DisplayName          string `json:"displayName"`
	AuthSource           string `json:"authSource"` // oauth_pkce | rclone_import | none
	HasCustomOAuthClient bool   `json:"hasCustomOAuthClient"`
}

type AppSettings struct {
	DeviceID               string             `json:"deviceId"`
	DeviceName             string             `json:"deviceName"`
	MaxUploadBytes         int64              `json:"maxUploadBytes"`
	PollIntervalSeconds    int                `json:"pollIntervalSeconds"`
	StartOnBoot            bool               `json:"startOnBoot"`
	MinimizeToTray         bool               `json:"minimizeToTray"`
	EnableWaybarBridge     bool               `json:"enableWaybarBridge"`
	DefaultOnRemoteDelete  RemoteDeletePolicy `json:"defaultOnRemoteDelete"`
	SyncRootPath           string             `json:"syncRootPath,omitempty"`
	AutoSyncAccountFolders bool               `json:"autoSyncAccountFolders"`
	MemoryProfile          string             `json:"memoryProfile,omitempty"` // "ultra_light" | "balanced" | "performance"
	GameMode               bool               `json:"gameMode,omitempty"`
	MaxUploadKbps          int                `json:"maxUploadKbps,omitempty"`
	MaxDownloadKbps        int                `json:"maxDownloadKbps,omitempty"`
	QuietHoursStart        string             `json:"quietHoursStart,omitempty"` // "23:00"
	QuietHoursEnd          string             `json:"quietHoursEnd,omitempty"`   // "07:00"
	StreamPort             int                `json:"streamPort,omitempty"`
	StreamBindLAN          bool               `json:"streamBindLan,omitempty"`
	StreamCacheMaxMB       int                `json:"streamCacheMaxMb,omitempty"`
	StreamPin              string             `json:"streamPin,omitempty"`
}

// ExternalServiceConfig representa um conector externo completo (armazenado cifrado em repouso).
type ExternalServiceConfig struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"` // gitlab | s3 | webdav | dropbox | onedrive | sftp_lan
	Name         string `json:"name"`
	Endpoint     string `json:"endpoint,omitempty"`
	Region       string `json:"region,omitempty"`
	Bucket       string `json:"bucket,omitempty"`
	Username     string `json:"username,omitempty"`
	AccessKey    string `json:"accessKey,omitempty"`
	Secret       string `json:"secret,omitempty"` // token / password / secretKey (nunca retornado pela API)
	RemotePath   string `json:"remotePath,omitempty"`
	Port         int    `json:"port,omitempty"`
	Enabled      bool   `json:"enabled"`
	LastTestOK   bool   `json:"lastTestOk,omitempty"`
	LastTestMsg  string `json:"lastTestMsg,omitempty"`
	LastTestedAt string `json:"lastTestedAt,omitempty"`
	CreatedAt    string `json:"createdAt,omitempty"`
}

// ExternalServicePublic é a projeção segura de ExternalServiceConfig (sem segredos/tokens).
type ExternalServicePublic struct {
	ID            string `json:"id"`
	Provider      string `json:"provider"`
	Name          string `json:"name"`
	Endpoint      string `json:"endpoint,omitempty"`
	Region        string `json:"region,omitempty"`
	Bucket        string `json:"bucket,omitempty"`
	Username      string `json:"username,omitempty"`
	AccessKeyHint string `json:"accessKeyHint,omitempty"`
	HasSecret     bool   `json:"hasSecret"`
	RemotePath    string `json:"remotePath,omitempty"`
	Port          int    `json:"port,omitempty"`
	Enabled       bool   `json:"enabled"`
	LastTestOK    bool   `json:"lastTestOk,omitempty"`
	LastTestMsg   string `json:"lastTestMsg,omitempty"`
	LastTestedAt  string `json:"lastTestedAt,omitempty"`
	CreatedAt     string `json:"createdAt,omitempty"`
}

// ExternalServiceTestResult descreve o resultado de um teste real de conectividade de um serviço.
type ExternalServiceTestResult struct {
	OK        bool     `json:"ok"`
	Provider  string   `json:"provider"`
	Message   string   `json:"message"`
	LatencyMs int64    `json:"latencyMs"`
	Items     []string `json:"items,omitempty"`
}

// RcloneRemoteInfo representa um remote lido de rclone.conf sem expor tokens ou segredos.
type RcloneRemoteInfo struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Scope string `json:"scope,omitempty"`
}

// NetworkInterfaceInfo descreve um IP IPv4 local ou mesh VPN (Tailscale/ZeroTier).
type NetworkInterfaceInfo struct {
	Name   string `json:"name"`
	IP     string `json:"ip"`
	Kind   string `json:"kind"` // lan | tailscale | zerotier | vpn
	IsMesh bool   `json:"isMesh"`
}

// WebhookConfig define uma integração de notificação externa (Discord, Slack, Telegram ou Custom).
type WebhookConfig struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Provider  string   `json:"provider"` // discord | slack | telegram | custom
	URL       string   `json:"url"`
	ChatID    string   `json:"chatId,omitempty"`
	Events    []string `json:"events"`
	Enabled   bool     `json:"enabled"`
	CreatedAt string   `json:"createdAt,omitempty"`
}

// StreamStatus resume o estado em tempo real do servidor HTTP/WebDAV de streaming na rede.
type StreamStatus struct {
	Running            bool              `json:"running"`
	Port               int               `json:"port"`
	BindLAN            bool              `json:"bindLan"`
	HasPin             bool              `json:"hasPin"`
	BaseURL            string            `json:"baseUrl"`
	LANURLs            []string          `json:"lanUrls"`
	WebDAVURL          string            `json:"webdavUrl"`
	LANWebDAVURLs      []string          `json:"lanWebdavUrls,omitempty"`
	BytesServed        int64             `json:"bytesServed"`
	RangeRequests      int64             `json:"rangeRequests"`
	CacheHits          int64             `json:"cacheHits"`
	CacheMisses        int64             `json:"cacheMisses"`
	CacheBytes         int64             `json:"cacheBytes"`
	CacheMaxBytes      int64             `json:"cacheMaxBytes"`
	RAMCacheBytes      int64             `json:"ramCacheBytes,omitempty"`
	RAMCacheMaxBytes   int64             `json:"ramCacheMaxBytes,omitempty"`
	RAMCacheHits       int64             `json:"ramCacheHits,omitempty"`
	CoalescedWaits     int64             `json:"coalescedWaits,omitempty"`
	PrefetchCount      int64             `json:"prefetchCount,omitempty"`
	AvgCloudLatencyMs  int64             `json:"avgCloudLatencyMs,omitempty"`
	LastCloudLatencyMs int64             `json:"lastCloudLatencyMs,omitempty"`
	ActiveStreams      int               `json:"activeStreams"`
	HardwareTier       string            `json:"hardwareTier,omitempty"`
	CPUCores           int               `json:"cpuCores,omitempty"`
	TotalRAMMB         int64             `json:"totalRamMb,omitempty"`
	RangeBatchMax      int               `json:"rangeBatchMax,omitempty"`
	MountCommands      map[string]string `json:"mountCommands,omitempty"`
}

// StreamFileItem representa um arquivo disponível para streaming local ou sob demanda na nuvem.
type StreamFileItem struct {
	FolderID            string `json:"folderId"`
	FolderName          string `json:"folderName"`
	Name                string `json:"name"`
	RelativePath        string `json:"relativePath"`
	Extension           string `json:"extension"`
	Category            string `json:"category"` // game_iso | video | audio | archive | other
	PlatformLabel       string `json:"platformLabel,omitempty"`
	RecommendedEmulator string `json:"recommendedEmulator,omitempty"`
	SizeBytes           int64  `json:"sizeBytes"`
	LocalAvailable      bool   `json:"localAvailable"`
	CloudAvailable      bool   `json:"cloudAvailable"`
	RemoteFileID        string `json:"remoteFileId,omitempty"`
	LocalPath           string `json:"localPath,omitempty"`
	StreamURL           string `json:"streamUrl"`
	LANStreamURL        string `json:"lanStreamUrl,omitempty"`
	WebDAVURL           string `json:"webdavUrl"`
	ModifiedAt          string `json:"modifiedAt,omitempty"`
}

// StreamPlayInput solicita reprodução em 1 clique (local ou 100% na nuvem) sem configuração manual.
type StreamPlayInput struct {
	FolderID     string `json:"folderId"`
	RelativePath string `json:"relativePath"`
	EmulatorID   string `json:"emulatorId,omitempty"`
	PreferCloud  bool   `json:"preferCloud,omitempty"`
	DryRun       bool   `json:"dryRun,omitempty"`
}

// StreamPlayResult retorna o detalhamento do lançamento automático em 1 clique.
type StreamPlayResult struct {
	Launched     bool   `json:"launched"`
	Mode         string `json:"mode"` // cloud_fuse | cloud_http | cloud_stream_cache | local
	CloudOnly    bool   `json:"cloudOnly"`
	EmulatorID   string `json:"emulatorId"`
	EmulatorName string `json:"emulatorName"`
	FolderID     string `json:"folderId"`
	FolderName   string `json:"folderName"`
	FileName     string `json:"fileName"`
	Target       string `json:"target"`
	SaveDir      string `json:"saveDir,omitempty"`
	Message      string `json:"message"`
}

// StreamCloudOnlyInput solicita liberar o espaço local mantendo o arquivo 100% no Google Drive.
type StreamCloudOnlyInput struct {
	FolderID     string `json:"folderId"`
	RelativePath string `json:"relativePath"`
}

// StreamCloudOnlyResult confirma que o arquivo passou para modo 100% na nuvem.
type StreamCloudOnlyResult struct {
	FolderID     string `json:"folderId"`
	RelativePath string `json:"relativePath"`
	RemoteFileID string `json:"remoteFileId"`
	FreedBytes   int64  `json:"freedBytes"`
	CloudOnly    bool   `json:"cloudOnly"`
}

// StreamShareLink representa um link temporário de compartilhamento local/LAN com QR Code SVG.
type StreamShareLink struct {
	Token        string `json:"token"`
	FolderID     string `json:"folderId"`
	RelativePath string `json:"relativePath"`
	FileName     string `json:"fileName"`
	URL          string `json:"url"`
	LANURL       string `json:"lanUrl,omitempty"`
	ExpiresAt    string `json:"expiresAt"`
	QRSVG        string `json:"qrSvg"`
}

// EmulatorInfo descreve um emulador, player ou montador detectado no sistema.
type EmulatorInfo struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Binary        string   `json:"binary"`
	Path          string   `json:"path,omitempty"`
	Installed     bool     `json:"installed"`
	Category      string   `json:"category"` // emulator | player | mount
	Extensions    []string `json:"extensions"`
	Guide         string   `json:"guide,omitempty"`
	SampleCommand string   `json:"sampleCommand,omitempty"`
}

// SearchResultItem representa um item encontrado pela busca global nas pastas conectadas.
type SearchResultItem struct {
	FolderID     string `json:"folderId"`
	FolderName   string `json:"folderName"`
	Name         string `json:"name"`
	RelativePath string `json:"relativePath"`
	LocalPath    string `json:"localPath,omitempty"`
	Extension    string `json:"extension"`
	SizeBytes    int64  `json:"sizeBytes"`
	ModifiedAt   string `json:"modifiedAt,omitempty"`
	Source       string `json:"source"` // local | synced | both
	RemoteFileID string `json:"remoteFileId,omitempty"`
	AuthorEmail  string `json:"authorEmail,omitempty"`
}

// DuplicateFileEntry identifica uma ocorrência individual dentro de um grupo de duplicados.
type DuplicateFileEntry struct {
	FolderID     string `json:"folderId"`
	FolderName   string `json:"folderName"`
	RelativePath string `json:"relativePath"`
	LocalPath    string `json:"localPath"`
	ModifiedAt   string `json:"modifiedAt,omitempty"`
}

// DuplicateGroup agrupa arquivos idênticos (mesmo tamanho e MD5) entre pastas conectadas.
type DuplicateGroup struct {
	MD5              string               `json:"md5"`
	SizeBytes        int64                `json:"sizeBytes"`
	Count            int                  `json:"count"`
	ReclaimableBytes int64                `json:"reclaimableBytes"`
	Files            []DuplicateFileEntry `json:"files"`
}

// StorageFolderStat resume o consumo de disco de uma pasta conectada.
type StorageFolderStat struct {
	FolderID   string `json:"folderId"`
	FolderName string `json:"folderName"`
	LocalPath  string `json:"localPath"`
	FileCount  int    `json:"fileCount"`
	TotalBytes int64  `json:"totalBytes"`
}

// StorageCategoryStat resume o consumo por categoria de mídia/arquivo.
type StorageCategoryStat struct {
	Category   string `json:"category"`
	FileCount  int    `json:"fileCount"`
	TotalBytes int64  `json:"totalBytes"`
}

// StorageLargeFile representa um arquivo presente no ranking dos maiores arquivos.
type StorageLargeFile struct {
	FolderID     string `json:"folderId"`
	FolderName   string `json:"folderName"`
	RelativePath string `json:"relativePath"`
	LocalPath    string `json:"localPath"`
	Category     string `json:"category"`
	SizeBytes    int64  `json:"sizeBytes"`
	ModifiedAt   string `json:"modifiedAt,omitempty"`
}

// StorageAnalysis consolida a análise de armazenamento das pastas conectadas.
type StorageAnalysis struct {
	TotalBytes   int64                 `json:"totalBytes"`
	TotalFiles   int                   `json:"totalFiles"`
	ByFolder     []StorageFolderStat   `json:"byFolder"`
	ByCategory   []StorageCategoryStat `json:"byCategory"`
	LargestFiles []StorageLargeFile    `json:"largestFiles"`
}

// QuarantineItem representa um arquivo isolado na pasta .DriveSync-Quarentena.
type QuarantineItem struct {
	ID                string `json:"id"`
	FolderID          string `json:"folderId"`
	FolderName        string `json:"folderName"`
	OriginalRelPath   string `json:"originalRelPath"`
	QuarantineRelPath string `json:"quarantineRelPath"`
	FileName          string `json:"fileName"`
	SizeBytes         int64  `json:"sizeBytes"`
	QuarantinedAt     string `json:"quarantinedAt"`
}

// FolderVerifyFileIssue detalha uma divergência encontrada na verificação de integridade MD5.
type FolderVerifyFileIssue struct {
	RelativePath string `json:"relativePath"`
	Status       string `json:"status"` // modified | missing | corrupted | untracked
	ExpectedMD5  string `json:"expectedMd5,omitempty"`
	ActualMD5    string `json:"actualMd5,omitempty"`
	Detail       string `json:"detail"`
}

// FolderVerifyResult consolida a auditoria de integridade de uma pasta conectada.
type FolderVerifyResult struct {
	FolderID       string                  `json:"folderId"`
	FolderName     string                  `json:"folderName"`
	CheckedCount   int                     `json:"checkedCount"`
	OKCount        int                     `json:"okCount"`
	ModifiedCount  int                     `json:"modifiedCount"`
	MissingCount   int                     `json:"missingCount"`
	CorruptedCount int                     `json:"corruptedCount"`
	UntrackedCount int                     `json:"untrackedCount"`
	Issues         []FolderVerifyFileIssue `json:"issues"`
	VerifiedAt     string                  `json:"verifiedAt"`
}

// DiagnosticsReport reúne métricas de memória, runtime, SQLite, streaming e rede do daemon.
type DiagnosticsReport struct {
	Version          string                 `json:"version"`
	OS               string                 `json:"os"`
	Arch             string                 `json:"arch"`
	GoVersion        string                 `json:"goVersion"`
	UptimeSeconds    int64                  `json:"uptimeSeconds"`
	StartedAt        string                 `json:"startedAt"`
	MemoryProfile    string                 `json:"memoryProfile"`
	GameMode         bool                   `json:"gameMode"`
	QuietHoursActive bool                   `json:"quietHoursActive"`
	HeapAllocBytes   uint64                 `json:"heapAllocBytes"`
	HeapSysBytes     uint64                 `json:"heapSysBytes"`
	TotalAllocBytes  uint64                 `json:"totalAllocBytes"`
	RSSBytes         uint64                 `json:"rssBytes"`
	NumGoroutines    int                    `json:"numGoroutines"`
	NumCPU           int                    `json:"numCpu"`
	SQLitePath       string                 `json:"sqlitePath"`
	SQLiteBytes      int64                  `json:"sqliteBytes"`
	StreamCacheBytes int64                  `json:"streamCacheBytes"`
	StreamRunning    bool                   `json:"streamRunning"`
	FoldersCount     int                    `json:"foldersCount"`
	LANInterfaces    []NetworkInterfaceInfo `json:"lanInterfaces"`
}

// TagPinItem representa uma etiqueta ou fixação (pin) vinculada a um arquivo ou pasta.
type TagPinItem struct {
	ID           string `json:"id"`
	FolderID     string `json:"folderId"`
	RelativePath string `json:"relativePath"`
	Tag          string `json:"tag,omitempty"`
	Pinned       bool   `json:"pinned"`
	Color        string `json:"color,omitempty"`
	Note         string `json:"note,omitempty"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
}

// ConfigBackupPayload representa o snapshot exportável/importável de configuração sem segredos.
type ConfigBackupPayload struct {
	Version    string             `json:"version"`
	ExportedAt string             `json:"exportedAt"`
	Settings   AppSettings        `json:"settings"`
	Folders    []SyncFolderConfig `json:"folders"`
	Webhooks   []WebhookConfig    `json:"webhooks"`
	Tags       []TagPinItem       `json:"tags,omitempty"`
}

type BlockedFileEntry struct {
	ID            int64  `json:"id"`
	FolderID      string `json:"folderId"`
	FolderName    string `json:"folderName"`
	RelativePath  string `json:"relativePath"`
	LocalPath     string `json:"localPath,omitempty"`
	FileSizeBytes int64  `json:"fileSizeBytes"`
	AuthorEmail   string `json:"authorEmail,omitempty"`
	AuthorName    string `json:"authorName,omitempty"`
	Reason        string `json:"reason"` // exceeds_4gb | sender_blocked | ignore_pattern
	Detail        string `json:"detail"`
	DetectedAt    string `json:"detectedAt"`
}

type ActivityEvent struct {
	ID            int64  `json:"id"`
	FolderID      string `json:"folderId"`
	FolderName    string `json:"folderName"`
	Kind          string `json:"kind"`
	Level         string `json:"level"`
	Message       string `json:"message"`
	RelativePath  string `json:"relativePath,omitempty"`
	AuthorEmail   string `json:"authorEmail,omitempty"`
	FileSizeBytes int64  `json:"fileSizeBytes,omitempty"`
	CreatedAt     string `json:"createdAt"`
}

type RemoteFolderItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Shared     bool   `json:"shared"`
	OwnerEmail string `json:"ownerEmail,omitempty"`
	OwnerName  string `json:"ownerName,omitempty"`
	CanWrite   bool   `json:"canWrite"`
}

type DiscoveredRemoteFolder struct {
	RemoteFolderID   string               `json:"remoteFolderId"`
	RemoteFolderName string               `json:"remoteFolderName"`
	Kind             FolderKind           `json:"kind"`
	ShortCode        string               `json:"shortCode,omitempty"`
	OwnerEmail       string               `json:"ownerEmail,omitempty"`
	OwnerName        string               `json:"ownerName,omitempty"`
	CanWrite         bool                 `json:"canWrite"`
	DeviceNames      []string             `json:"deviceNames"`
	Devices          []DeviceRegistration `json:"devices,omitempty"`
	OnRemoteDelete   RemoteDeletePolicy   `json:"onRemoteDelete"`
	OnLocalDelete    LocalDeletePolicy    `json:"onLocalDelete"`
	Direction        SyncDirection        `json:"direction"`
	SenderPolicy     *SenderPolicy        `json:"senderPolicy,omitempty"`
}

type DaemonSnapshot struct {
	Account           AccountInfo                   `json:"account"`
	GitHub            GitHubAccountInfo             `json:"github"`
	Services          []ConnectedServiceStatus      `json:"services,omitempty"`
	Settings          AppSettings                   `json:"settings"`
	Folders           []SyncFolderConfig            `json:"folders"`
	Runtime           map[string]FolderRuntimeState `json:"runtime"`
	Devices           []DeviceRegistration          `json:"devices"`
	KnownSenders      []KnownSender                 `json:"knownSenders"`
	BlockedFiles      []BlockedFileEntry            `json:"blockedFiles"`
	RecentActivity    []ActivityEvent               `json:"recentActivity"`
	DiscoveredFolders []DiscoveredRemoteFolder      `json:"discoveredFolders,omitempty"`
}

func NormalizeEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

// IsSenderAllowed avalia se um arquivo enviado por senderEmail deve ser baixado neste dispositivo.
func IsSenderAllowed(senderEmail string, policy SenderPolicy) bool {
	norm := NormalizeEmail(senderEmail)
	if norm == "" {
		return policy.UnknownSenderAction == "allow"
	}

	switch policy.Mode {
	case SenderModeAll, "":
		return true
	case SenderModeBlocklist:
		for _, r := range policy.Rules {
			if NormalizeEmail(r.Email) == norm {
				return r.Allowed
			}
		}
		return true
	case SenderModeAllowlist:
		for _, r := range policy.Rules {
			if NormalizeEmail(r.Email) == norm {
				return r.Allowed
			}
		}
		return false
	default:
		return true
	}
}

// --- Tipos compartilhados do modo Gamer Live, Saves Isolados e Kit Pendrive ---

// PlayerProfile representa um perfil de jogador com diretório isolado de saves.
type PlayerProfile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	AvatarColor string `json:"avatarColor"`
	SavePath    string `json:"savePath"`
	FileCount   int    `json:"fileCount"`
	TotalBytes  int64  `json:"totalBytes"`
	Active      bool   `json:"active"`
	CreatedAt   string `json:"createdAt"`
	LastUsedAt  string `json:"lastUsedAt,omitempty"`
}

// SaveSnapshot representa um backup datado dos saves de um jogador.
type SaveSnapshot struct {
	ID         string `json:"id"`
	PlayerID   string `json:"playerId"`
	PlayerName string `json:"playerName"`
	Label      string `json:"label"`
	FileCount  int    `json:"fileCount"`
	TotalBytes int64  `json:"totalBytes"`
	CreatedAt  string `json:"createdAt"`
	Path       string `json:"path"`
}

// FreeGameItem representa um jogo 100% gratuito e open-source/livre com link oficial.
type FreeGameItem struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Genre       string   `json:"genre"`
	License     string   `json:"license"`
	ApproxSize  string   `json:"approxSize"`
	Platforms   []string `json:"platforms"`
	Description string   `json:"description"`
	OfficialURL string   `json:"officialUrl"`
	DownloadURL string   `json:"downloadUrl,omitempty"`
}

// OfficialEmulatorItem representa um emulador portátil open-source com URL oficial.
type OfficialEmulatorItem struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Systems     string   `json:"systems"`
	License     string   `json:"license"`
	Platforms   []string `json:"platforms"`
	Description string   `json:"description"`
	OfficialURL string   `json:"officialUrl"`
	PortableTip string   `json:"portableTip,omitempty"`
}

// GamerLibraryFile representa um arquivo presente na pasta Biblioteca/ da biblioteca Gamer Live.
type GamerLibraryFile struct {
	Name         string `json:"name"`
	RelativePath string `json:"relativePath"`
	Extension    string `json:"extension"`
	SizeBytes    int64  `json:"sizeBytes"`
	ModifiedAt   string `json:"modifiedAt"`
}

// GamerOverview consolida o estado completo do Gamer Live, perfis de jogadores e catálogos oficiais.
type GamerOverview struct {
	Initialized       bool                   `json:"initialized"`
	LibraryPath       string                 `json:"libraryPath"`
	FolderID          string                 `json:"folderId,omitempty"`
	MaxFileBytes      int64                  `json:"maxFileBytes"`
	AllowLargeFiles   bool                   `json:"allowLargeFiles"`
	ActivePlayerID    string                 `json:"activePlayerId,omitempty"`
	ActivePlayerName  string                 `json:"activePlayerName,omitempty"`
	Profiles          []PlayerProfile        `json:"profiles"`
	LibraryFiles      []GamerLibraryFile     `json:"libraryFiles"`
	FreeGames         []FreeGameItem         `json:"freeGames"`
	OfficialEmulators []OfficialEmulatorItem `json:"officialEmulators"`
}

// GamerInitInput define os parâmetros de inicialização da estrutura Gamer Live.
type GamerInitInput struct {
	BasePath         string        `json:"basePath,omitempty"`
	FolderName       string        `json:"folderName,omitempty"`
	PlayerName       string        `json:"playerName,omitempty"`
	AvatarColor      string        `json:"avatarColor,omitempty"`
	RegisterFolder   bool          `json:"registerFolder"`
	RemoteFolderID   string        `json:"remoteFolderId,omitempty"`
	RemoteFolderName string        `json:"remoteFolderName,omitempty"`
	Kind             FolderKind    `json:"kind,omitempty"`      // "master" | "personal"
	Direction        SyncDirection `json:"direction,omitempty"` // "bidirectional" | "receive_only"
	MaxFileBytes     int64         `json:"maxFileBytes,omitempty"`
}

// UsbKitRequest configura a geração do Kit Pendrive Portátil.
type UsbKitRequest struct {
	TargetDir           string `json:"targetDir"`
	LibraryName         string `json:"libraryName,omitempty"`
	ShareCode           string `json:"shareCode,omitempty"`
	DriveLink           string `json:"driveLink,omitempty"`
	IncludeSeed         bool   `json:"includeSeed"`
	IncludeSaves        bool   `json:"includeSaves"`
	IncludeEmulators    bool   `json:"includeEmulators,omitempty"`
	IncludeFirmwareBios bool   `json:"includeFirmwareBios,omitempty"`
	IncludeCovers       bool   `json:"includeCovers,omitempty"`
	IncludeNativeUI     bool   `json:"includeNativeUI,omitempty"`
	MaxSeedBytes        int64  `json:"maxSeedBytes,omitempty"`
	BinariesDir         string `json:"binariesDir,omitempty"`
}

// UsbKitResult descreve os artefatos gerados para o Kit Pendrive Portátil.
type UsbKitResult struct {
	KitPath          string   `json:"kitPath"`
	ManifestPath     string   `json:"manifestPath"`
	ScriptsCreated   []string `json:"scriptsCreated"`
	BinariesCopied   []string `json:"binariesCopied"`
	EmulatorsCopied  []string `json:"emulatorsCopied,omitempty"`
	RuntimePacks     []string `json:"runtimePacks,omitempty"`
	CoversCopied     int      `json:"coversCopied,omitempty"`
	SeedFilesCopied  int      `json:"seedFilesCopied"`
	SeedBytesCopied  int64    `json:"seedBytesCopied"`
	SeedSkippedCount int      `json:"seedSkippedCount,omitempty"`
	Warnings         []string `json:"warnings,omitempty"`
	CreatedAt        string   `json:"createdAt"`
}
