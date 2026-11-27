package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/drive"
)

func sanitizeDeviceTag(settings config.AppSettings) string {
	raw := strings.TrimSpace(settings.DeviceName)
	if raw == "" {
		raw = settings.DeviceID
	}
	if raw == "" {
		return "local"
	}
	var b strings.Builder
	for _, r := range strings.ToLower(raw) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' || r == '_' || r == '.' {
			b.WriteRune('-')
		}
		if b.Len() >= 20 {
			break
		}
	}
	tag := strings.Trim(b.String(), "-")
	if tag == "" {
		return "local"
	}
	return tag
}

func shortUserLabel(displayName, email string) string {
	name := strings.TrimSpace(displayName)
	if name != "" {
		parts := strings.Fields(name)
		if len(parts) > 0 {
			clean := strings.Trim(parts[0], `/\:*?<>|"'`)
			if clean != "" {
				return clean
			}
		}
	}
	norm := config.NormalizeEmail(email)
	if idx := strings.Index(norm, "@"); idx > 0 {
		prefix := strings.Trim(norm[:idx], `/\:*?<>|"'`)
		if prefix != "" {
			return strings.ToUpper(prefix[:1]) + prefix[1:]
		}
	}
	return "Usuario"
}

func safeSlug(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' || r == '_' || r == '+' || r == '/' || r == '.' {
			b.WriteRune('-')
		}
		if b.Len() >= 36 {
			break
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return "branch"
	}
	return s
}

func branchFileName(branch string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(branch))))
	return fmt.Sprintf("%s-%s.json", safeSlug(branch), hex.EncodeToString(sum[:])[:8])
}

func voteFileName(mrID, voterEmail string) string {
	sum := sha256.Sum256([]byte(config.NormalizeEmail(voterEmail)))
	return fmt.Sprintf("%s__%s.json", safeSlug(mrID), hex.EncodeToString(sum[:])[:12])
}

func personalFolderPathForUser(folder config.SyncFolderConfig, userLabel string) string {
	cleanLocal := filepath.Clean(folder.LocalPath)
	parent := filepath.Dir(cleanLocal)
	base := filepath.Base(cleanLocal)
	safeUser := strings.NewReplacer("/", "-", "\\", "-", "..", "", ":", "-").Replace(strings.TrimSpace(userLabel))
	if safeUser == "" {
		safeUser = "Pessoal"
	}
	return filepath.Join(parent, fmt.Sprintf("%s - Pessoal (%s)", base, safeUser))
}

func computeCommitID(folderID, branch, parentID, message string, changes []config.CommitFileChange, now time.Time) string {
	h := sha256.New()
	_, _ = h.Write([]byte(folderID))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(branch))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(parentID))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(message))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(now.Format(time.RFC3339Nano)))
	for _, ch := range changes {
		_, _ = h.Write([]byte("|" + ch.Action + ":" + ch.RelativePath + ":" + ch.MD5))
	}
	return hex.EncodeToString(h.Sum(nil))[:10]
}

// DetectProject analisa a pasta local para identificar automaticamente se trata de um projeto de software/web.
func DetectProject(rootDir string) config.ProjectDetectionInfo {
	markerKinds := map[string]string{
		"package.json":     "Node.js / TypeScript",
		"tsconfig.json":    "TypeScript",
		"vite.config.ts":   "Vite / React",
		"vite.config.js":   "Vite / JS",
		"go.mod":           "Go",
		"cargo.toml":       "Rust",
		"pyproject.toml":   "Python",
		"requirements.txt": "Python",
		"manage.py":        "Django / Python",
		"pom.xml":          "Java (Maven)",
		"build.gradle":     "Java / Kotlin",
		"build.gradle.kts": "Kotlin / Gradle",
		"composer.json":    "PHP",
		"cmakelists.txt":   "C / C++",
		"makefile":         "Makefile / Build",
		"dockerfile":       "Docker",
		"index.html":       "Web",
	}

	foundMarkers := make([]string, 0)
	foundKinds := make([]string, 0)
	seenKind := make(map[string]struct{})
	seenMarker := make(map[string]struct{})

	checkDir := func(dir string, prefix string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, ent := range entries {
			name := ent.Name()
			lower := strings.ToLower(name)
			if ent.IsDir() {
				continue
			}
			kind, ok := markerKinds[lower]
			if !ok && (strings.HasSuffix(lower, ".csproj") || strings.HasSuffix(lower, ".sln")) {
				kind = ".NET / C#"
				ok = true
			}
			if ok {
				rel := name
				if prefix != "" {
					rel = prefix + "/" + name
				}
				if _, dup := seenMarker[rel]; !dup {
					seenMarker[rel] = struct{}{}
					foundMarkers = append(foundMarkers, rel)
				}
				if _, dup := seenKind[kind]; !dup {
					seenKind[kind] = struct{}{}
					foundKinds = append(foundKinds, kind)
				}
			}
		}
	}

	checkDir(rootDir, "")
	if entries, err := os.ReadDir(rootDir); err == nil {
		for _, ent := range entries {
			if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") || config.ShouldIgnore(ent.Name()) {
				continue
			}
			checkDir(filepath.Join(rootDir, ent.Name()), ent.Name())
		}
	}

	sort.Strings(foundMarkers)
	sort.Strings(foundKinds)
	if len(foundKinds) == 0 {
		return config.ProjectDetectionInfo{
			IsProject: false,
			Summary:   "Pasta de arquivos gerais",
		}
	}
	primary := strings.Join(foundKinds, " + ")
	if len(foundKinds) > 3 {
		primary = strings.Join(foundKinds[:3], " + ")
	}
	return config.ProjectDetectionInfo{
		IsProject:   true,
		ProjectKind: primary,
		Markers:     foundMarkers,
		Summary:     fmt.Sprintf("Projeto detectado (%s)", primary),
	}
}

func isProjectCodeFile(relPath string) bool {
	ext := strings.ToLower(filepath.Ext(relPath))
	switch ext {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".java", ".kt", ".cs", ".c", ".cpp", ".h", ".hpp",
		".php", ".rb", ".html", ".css", ".scss", ".sql", ".json", ".yaml", ".yml", ".toml", ".sh", ".xml", ".md":
		return true
	default:
		return false
	}
}

func classifyCommitProject(folderLocalPath string, changes []config.CommitFileChange) (bool, string) {
	proj := DetectProject(folderLocalPath)
	if !proj.IsProject {
		return false, ""
	}
	for _, ch := range changes {
		if isProjectCodeFile(ch.RelativePath) {
			return true, proj.ProjectKind
		}
	}
	return len(changes) == 0 && proj.IsProject, proj.ProjectKind
}

func (s *Syncer) pushBranchRemote(ctx context.Context, driveAPI drive.API, remoteFolderID string, branch config.FolderBranch) {
	cs, ok := driveAPI.(drive.ControlSubStore)
	if !ok || driveAPI == nil {
		return
	}
	// Não expõe caminho local do SO de um PC específico na nuvem
	wire := branch
	wire.PersonalPath = ""
	raw, err := json.MarshalIndent(wire, "", "  ")
	if err != nil {
		return
	}
	_ = cs.WriteControlSubJSON(ctx, remoteFolderID, "branches", branchFileName(branch.Name), raw)
}

func (s *Syncer) pushCommitRemote(ctx context.Context, driveAPI drive.API, remoteFolderID string, commit config.FolderCommit) {
	cs, ok := driveAPI.(drive.ControlSubStore)
	if !ok || driveAPI == nil {
		return
	}
	raw, err := json.MarshalIndent(commit, "", "  ")
	if err != nil {
		return
	}
	_ = cs.WriteControlSubJSON(ctx, remoteFolderID, "commits", commit.ID+".json", raw)
}

func (s *Syncer) pushMergeRequestRemote(ctx context.Context, driveAPI drive.API, remoteFolderID string, mr config.MergeRequest) {
	cs, ok := driveAPI.(drive.ControlSubStore)
	if !ok || driveAPI == nil {
		return
	}
	wire := mr
	wire.Votes = nil // votos são armazenados individualmente em merge-votes/ para zero conflito!
	raw, err := json.MarshalIndent(wire, "", "  ")
	if err != nil {
		return
	}
	_ = cs.WriteControlSubJSON(ctx, remoteFolderID, "merge-requests", safeSlug(mr.ID)+".json", raw)
}

func (s *Syncer) pushMergeVoteRemote(ctx context.Context, driveAPI drive.API, remoteFolderID string, vote config.MergeVote) {
	cs, ok := driveAPI.(drive.ControlSubStore)
	if !ok || driveAPI == nil {
		return
	}
	raw, err := json.MarshalIndent(vote, "", "  ")
	if err != nil {
		return
	}
	_ = cs.WriteControlSubJSON(ctx, remoteFolderID, "merge-votes", voteFileName(vote.MergeRequestID, vote.VoterEmail), raw)
}

// SyncRemoteVCS importa branches, commits, merge requests e votos criados por outros usuários na nuvem.
func (s *Syncer) SyncRemoteVCS(ctx context.Context, driveAPI drive.API, folder config.SyncFolderConfig) {
	cs, ok := driveAPI.(drive.ControlSubStore)
	if !ok || driveAPI == nil {
		return
	}
	if rawBranches, err := cs.ListControlSubJSONs(ctx, folder.RemoteFolderID, "branches"); err == nil {
		for _, raw := range rawBranches {
			var b config.FolderBranch
			if json.Unmarshal(raw, &b) == nil && b.Name != "" {
				if norm, valid := config.NormalizeBranchName(b.Name); valid {
					b.Name = norm
					b.FolderID = folder.ID
					// Preserva personalPath local caso já exista neste PC
					if existing, exists, _ := s.store.GetBranch(folder.ID, norm); exists && existing.PersonalPath != "" {
						b.PersonalPath = existing.PersonalPath
					}
					_ = s.store.UpsertBranch(b)
				}
			}
		}
	}
	if rawCommits, err := cs.ListControlSubJSONs(ctx, folder.RemoteFolderID, "commits"); err == nil {
		for _, raw := range rawCommits {
			var c config.FolderCommit
			if json.Unmarshal(raw, &c) == nil && c.ID != "" && c.Branch != "" {
				c.FolderID = folder.ID
				_ = s.store.AddCommit(c)
			}
		}
	}
	if rawMRs, err := cs.ListControlSubJSONs(ctx, folder.RemoteFolderID, "merge-requests"); err == nil {
		for _, raw := range rawMRs {
			var mr config.MergeRequest
			if json.Unmarshal(raw, &mr) == nil && mr.ID != "" {
				mr.FolderID = folder.ID
				_ = s.store.UpsertMergeRequest(mr)
			}
		}
	}
	if rawVotes, err := cs.ListControlSubJSONs(ctx, folder.RemoteFolderID, "merge-votes"); err == nil {
		for _, raw := range rawVotes {
			var v config.MergeVote
			if json.Unmarshal(raw, &v) == nil && v.MergeRequestID != "" && v.VoterEmail != "" {
				_ = s.store.UpsertMergeVote(v)
			}
		}
	}
}

func defaultColorForKind(kind config.BranchKind) string {
	switch kind {
	case config.BranchKindMain:
		return "#6d4aff"
	case config.BranchKindPersonal:
		return "#1ca3ec"
	case config.BranchKindCollaborative:
		return "#10b981"
	case config.BranchKindConflict:
		return "#f59e0b"
	default:
		return "#3b82f6"
	}
}

func (s *Syncer) ensureBranchExists(ctx context.Context, driveAPI drive.API, folder config.SyncFolderConfig, settings config.AppSettings, account config.AccountInfo, name, baseBranch string, isConflict bool) config.FolderBranch {
	norm := config.EffectiveBranch(name)
	if existing, ok, err := s.store.GetBranch(folder.ID, norm); err == nil && ok {
		return existing
	}
	kind := config.BranchKindFeature
	if norm == config.DefaultBranchName {
		kind = config.BranchKindMain
	} else if isConflict {
		kind = config.BranchKindConflict
	}
	now := time.Now().Format(time.RFC3339)
	head := ""
	if baseBranch != "" {
		if base, ok, err := s.store.GetBranch(folder.ID, baseBranch); err == nil && ok {
			head = base.HeadCommitID
		}
	}
	b := config.FolderBranch{
		FolderID:     folder.ID,
		Name:         norm,
		Kind:         kind,
		HeadCommitID: head,
		BaseBranch:   baseBranch,
		CreatedBy:    config.FirstNonEmpty(account.Email, account.DisplayName),
		DeviceID:     settings.DeviceID,
		DeviceName:   settings.DeviceName,
		IsConflict:   isConflict,
		Color:        defaultColorForKind(kind),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	_ = s.store.UpsertBranch(b)
	if folder.Direction == config.DirectionBidirectional {
		s.pushBranchRemote(ctx, driveAPI, folder.RemoteFolderID, b)
	}
	return b
}

// EnsureUserPersonalBranch cria automaticamente a branch + pasta pessoal exclusiva do usuário
// ao entrar numa pasta compartilhada, garantindo que somente o dono possa alterar sua branch.
func (s *Syncer) EnsureUserPersonalBranch(ctx context.Context, driveAPI drive.API, folder config.SyncFolderConfig, settings config.AppSettings, account config.AccountInfo) (config.FolderBranch, bool) {
	email := config.NormalizeEmail(account.Email)
	if email == "" {
		return config.FolderBranch{}, false
	}

	// Verifica se já existe uma branch pessoal vinculada a este e-mail
	branches, _ := s.store.ListBranches(folder.ID)
	for _, b := range branches {
		if b.Kind == config.BranchKindPersonal && config.NormalizeEmail(b.OwnerEmail) == email {
			if b.PersonalPath == "" {
				b.PersonalPath = personalFolderPathForUser(folder, config.FirstNonEmpty(b.OwnerName, b.Name))
				_ = os.MkdirAll(b.PersonalPath, 0o755)
				_ = s.store.UpsertBranch(b)
			} else {
				_ = os.MkdirAll(b.PersonalPath, 0o755)
			}
			return b, true
		}
	}

	label := shortUserLabel(account.DisplayName, email)
	branchName := label
	// Evita colisão se já existir outro usuário com o mesmo primeiro nome
	if existing, ok, _ := s.store.GetBranch(folder.ID, branchName); ok && config.NormalizeEmail(existing.OwnerEmail) != email {
		prefix := email
		if idx := strings.Index(prefix, "@"); idx > 0 {
			prefix = prefix[:idx]
		}
		branchName = fmt.Sprintf("%s (%s)", label, prefix)
	}
	norm, valid := config.NormalizeBranchName(branchName)
	if !valid {
		norm = "user-" + safeSlug(email)
	}

	personalDir := personalFolderPathForUser(folder, label)
	_ = os.MkdirAll(personalDir, 0o755)

	mainHead := ""
	if mainBr, ok, _ := s.store.GetBranch(folder.ID, config.DefaultBranchName); ok {
		mainHead = mainBr.HeadCommitID
	}

	now := time.Now().Format(time.RFC3339)
	personalBranch := config.FolderBranch{
		FolderID:         folder.ID,
		Name:             norm,
		Kind:             config.BranchKindPersonal,
		HeadCommitID:     mainHead,
		BaseBranch:       config.DefaultBranchName,
		OwnerEmail:       email,
		OwnerName:        config.FirstNonEmpty(account.DisplayName, label),
		Members:          []string{email},
		MemberNames:      []string{label},
		PersonalPath:     personalDir,
		SyncedWithMainAt: now,
		Color:            defaultColorForKind(config.BranchKindPersonal),
		CreatedBy:        email,
		DeviceID:         settings.DeviceID,
		DeviceName:       settings.DeviceName,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	_ = s.store.UpsertBranch(personalBranch)
	if folder.Direction == config.DirectionBidirectional && driveAPI != nil {
		s.pushBranchRemote(ctx, driveAPI, folder.RemoteFolderID, personalBranch)
	}
	return personalBranch, true
}

func canUserEditBranch(branch config.FolderBranch, userEmail string) bool {
	norm := config.NormalizeEmail(userEmail)
	switch branch.Kind {
	case config.BranchKindPersonal:
		if branch.OwnerEmail == "" {
			return true
		}
		return norm != "" && norm == config.NormalizeEmail(branch.OwnerEmail)
	case config.BranchKindCollaborative:
		if len(branch.Members) == 0 {
			return true
		}
		for _, m := range branch.Members {
			if config.NormalizeEmail(m) == norm {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func (s *Syncer) recordCommit(
	ctx context.Context,
	driveAPI drive.API,
	folder config.SyncFolderConfig,
	settings config.AppSettings,
	account config.AccountInfo,
	branchName string,
	message string,
	changes []config.CommitFileChange,
	isConflictBranch bool,
) (config.FolderCommit, error) {
	if len(changes) == 0 && strings.TrimSpace(message) == "" {
		return config.FolderCommit{}, errors.New("commit vazio")
	}
	activeBranch := config.EffectiveBranch(folder.ActiveBranch)
	normBranch := config.EffectiveBranch(branchName)
	baseBranch := ""
	if normBranch != activeBranch {
		baseBranch = activeBranch
	}
	br := s.ensureBranchExists(ctx, driveAPI, folder, settings, account, normBranch, baseBranch, isConflictBranch)

	isProj, projTag := classifyCommitProject(folder.LocalPath, changes)

	now := time.Now()
	commitID := computeCommitID(folder.ID, normBranch, br.HeadCommitID, message, changes, now)
	commit := config.FolderCommit{
		ID:            commitID,
		FolderID:      folder.ID,
		Branch:        normBranch,
		ParentID:      br.HeadCommitID,
		Message:       strings.TrimSpace(message),
		AuthorEmail:   account.Email,
		AuthorName:    config.FirstNonEmpty(account.DisplayName, account.Email, settings.DeviceName),
		DeviceID:      settings.DeviceID,
		DeviceName:    settings.DeviceName,
		IsProjectEdit: isProj,
		ProjectTag:    projTag,
		Changes:       changes,
		CreatedAt:     now.Format(time.RFC3339),
	}
	if err := s.store.AddCommit(commit); err != nil {
		return config.FolderCommit{}, err
	}
	br.HeadCommitID = commit.ID
	br.UpdatedAt = commit.CreatedAt
	br.IsConflict = br.IsConflict || isConflictBranch
	if br.PersonalPath != "" {
		if lm, err := scanLocalFolder(br.PersonalPath); err == nil {
			br.FileCount = len(lm)
		}
	} else if normBranch == config.DefaultBranchName {
		if lm, err := scanLocalFolder(folder.LocalPath); err == nil {
			br.FileCount = len(lm)
		}
	}
	_ = s.store.UpsertBranch(br)

	if folder.Direction == config.DirectionBidirectional && driveAPI != nil {
		s.pushCommitRemote(ctx, driveAPI, folder.RemoteFolderID, commit)
		s.pushBranchRemote(ctx, driveAPI, folder.RemoteFolderID, br)
	}
	return commit, nil
}

// CreateBranch cria uma nova branch na pasta (estilo git branch / GitHub).
func (s *Syncer) CreateBranch(ctx context.Context, folderID, rawName, baseBranch string) (config.FolderBranch, error) {
	name, ok := config.NormalizeBranchName(rawName)
	if !ok {
		return config.FolderBranch{}, errors.New("nome de branch inválido")
	}
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.FolderBranch{}, err
	}
	if existing, exists, _ := s.store.GetBranch(folder.ID, name); exists {
		return existing, errors.New("já existe uma branch com esse nome")
	}
	settings, _ := s.store.GetSettings()
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()

	if strings.TrimSpace(baseBranch) == "" {
		baseBranch = config.EffectiveBranch(folder.ActiveBranch)
	} else {
		baseBranch = config.EffectiveBranch(baseBranch)
	}
	s.ensureBranchExists(ctx, driveAPI, folder, settings, account, baseBranch, "", false)

	created := s.ensureBranchExists(ctx, driveAPI, folder, settings, account, name, baseBranch, strings.HasPrefix(name, "conflict/"))
	if account.Email != "" && created.Kind == config.BranchKindFeature {
		created.OwnerEmail = config.NormalizeEmail(account.Email)
		created.OwnerName = config.FirstNonEmpty(account.DisplayName, shortUserLabel(account.DisplayName, account.Email))
		created.Members = []string{created.OwnerEmail}
		created.MemberNames = []string{shortUserLabel(account.DisplayName, account.Email)}
		_ = s.store.UpsertBranch(created)
		if folder.Direction == config.DirectionBidirectional {
			s.pushBranchRemote(ctx, driveAPI, folder.RemoteFolderID, created)
		}
	}
	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:   folder.ID,
		FolderName: folder.Name,
		Kind:       "system",
		Level:      "info",
		Message:    fmt.Sprintf("Branch '%s' criada a partir de '%s'.", created.Name, baseBranch),
	})
	return created, nil
}

// UpdateBranchColor permite customizar a cor do card da branch no diagrama estilo Luna Modeler.
func (s *Syncer) UpdateBranchColor(ctx context.Context, folderID, branchName, color string) (config.FolderBranch, error) {
	name, ok := config.NormalizeBranchName(branchName)
	if !ok {
		return config.FolderBranch{}, errors.New("nome de branch inválido")
	}
	c := strings.TrimSpace(color)
	if len(c) != 7 || !strings.HasPrefix(c, "#") {
		return config.FolderBranch{}, errors.New("cor inválida (use formato #RRGGBB)")
	}
	br, exists, err := s.store.GetBranch(folderID, name)
	if err != nil || !exists {
		return config.FolderBranch{}, errors.New("branch não encontrada")
	}
	br.Color = c
	br.UpdatedAt = time.Now().Format(time.RFC3339)
	if err := s.store.UpsertBranch(br); err != nil {
		return config.FolderBranch{}, err
	}
	return br, nil
}

// CheckoutBranch alterna a branch ativa de uma pasta.
func (s *Syncer) CheckoutBranch(ctx context.Context, folderID, rawName string) (config.SyncFolderConfig, error) {
	name, ok := config.NormalizeBranchName(rawName)
	if !ok {
		return config.SyncFolderConfig{}, errors.New("nome de branch inválido")
	}
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.SyncFolderConfig{}, err
	}
	settings, _ := s.store.GetSettings()
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()

	br, exists, _ := s.store.GetBranch(folder.ID, name)
	if !exists {
		if name == config.DefaultBranchName {
			br = s.ensureBranchExists(ctx, driveAPI, folder, settings, account, config.DefaultBranchName, "", false)
		} else {
			return config.SyncFolderConfig{}, fmt.Errorf("branch '%s' não encontrada", name)
		}
	}
	if !canUserEditBranch(br, account.Email) {
		return config.SyncFolderConfig{}, fmt.Errorf("somente o dono (%s) pode alterar a branch '%s'", config.FirstNonEmpty(br.OwnerName, br.OwnerEmail), br.Name)
	}
	folder.ActiveBranch = name
	if err := s.store.UpsertFolder(folder); err != nil {
		return config.SyncFolderConfig{}, err
	}
	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:   folder.ID,
		FolderName: folder.Name,
		Kind:       "system",
		Level:      "info",
		Message:    fmt.Sprintf("Branch ativa alterada para '%s'.", name),
	})
	return folder, nil
}

// CreateManualCommit cria um commit manual (snapshot) dos arquivos na branch especificada (ou ativa).
func (s *Syncer) CreateManualCommit(ctx context.Context, folderID, message, targetBranchRaw string) (config.FolderCommit, error) {
	msg := strings.TrimSpace(message)
	if msg == "" {
		return config.FolderCommit{}, errors.New("informe uma mensagem para o commit")
	}
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.FolderCommit{}, err
	}
	settings, _ := s.store.GetSettings()
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()

	branchName := config.EffectiveBranch(folder.ActiveBranch)
	if strings.TrimSpace(targetBranchRaw) != "" {
		branchName = config.EffectiveBranch(targetBranchRaw)
	}

	br, exists, _ := s.store.GetBranch(folder.ID, branchName)
	if exists && !canUserEditBranch(br, account.Email) {
		return config.FolderCommit{}, fmt.Errorf("permissão negada: apenas o dono pode commitar na branch '%s'", br.Name)
	}

	scanDir := folder.LocalPath
	if exists && br.PersonalPath != "" {
		if st, statErr := os.Stat(br.PersonalPath); statErr == nil && st.IsDir() {
			scanDir = br.PersonalPath
		}
	}

	localMap, err := scanLocalFolder(scanDir)
	if err != nil {
		return config.FolderCommit{}, err
	}
	changes := make([]config.CommitFileChange, 0, len(localMap))
	for rel, loc := range localMap {
		h, _ := fileMD5(loc.AbsPath)
		changes = append(changes, config.CommitFileChange{
			RelativePath: rel,
			Action:       "update",
			MD5:          h,
			SizeBytes:    loc.Size,
		})
	}
	commit, err := s.recordCommit(ctx, driveAPI, folder, settings, account, branchName, msg, changes, false)
	if err != nil {
		return config.FolderCommit{}, err
	}
	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:   folder.ID,
		FolderName: folder.Name,
		Kind:       "system",
		Level:      "success",
		Message:    fmt.Sprintf("Commit %s em '%s': %s", commit.ID, commit.Branch, commit.Message),
	})
	return commit, nil
}

func combineBranchMemberNames(a, b config.FolderBranch) ([]string, []string, string) {
	seenEmail := make(map[string]struct{})
	seenName := make(map[string]struct{})
	members := make([]string, 0)
	names := make([]string, 0)

	addFrom := func(br config.FolderBranch) {
		for _, em := range br.Members {
			norm := config.NormalizeEmail(em)
			if norm != "" {
				if _, ok := seenEmail[norm]; !ok {
					seenEmail[norm] = struct{}{}
					members = append(members, norm)
				}
			}
		}
		if br.OwnerEmail != "" {
			norm := config.NormalizeEmail(br.OwnerEmail)
			if _, ok := seenEmail[norm]; !ok {
				seenEmail[norm] = struct{}{}
				members = append(members, norm)
			}
		}
		for _, nm := range br.MemberNames {
			clean := strings.TrimSpace(nm)
			if clean != "" {
				low := strings.ToLower(clean)
				if _, ok := seenName[low]; !ok {
					seenName[low] = struct{}{}
					names = append(names, clean)
				}
			}
		}
		if len(br.MemberNames) == 0 {
			fallback := strings.TrimSpace(br.OwnerName)
			if fallback == "" {
				fallback = br.Name
			}
			fallback = shortUserLabel(fallback, br.OwnerEmail)
			low := strings.ToLower(fallback)
			if _, ok := seenName[low]; !ok {
				seenName[low] = struct{}{}
				names = append(names, fallback)
			}
		}
	}

	addFrom(a)
	addFrom(b)
	combinedName := strings.Join(names, " + ")
	if norm, ok := config.NormalizeBranchName(combinedName); ok {
		combinedName = norm
	}
	return members, names, combinedName
}

func (s *Syncer) detectBranchConflicts(folder config.SyncFolderConfig, srcBr, dstBr config.FolderBranch) []string {
	srcDir := folder.LocalPath
	if srcBr.PersonalPath != "" {
		srcDir = srcBr.PersonalPath
	}
	dstDir := folder.LocalPath
	if dstBr.PersonalPath != "" {
		dstDir = dstBr.PersonalPath
	}
	if filepath.Clean(srcDir) == filepath.Clean(dstDir) {
		return []string{}
	}
	srcFiles, err1 := scanLocalFolder(srcDir)
	dstFiles, err2 := scanLocalFolder(dstDir)
	if err1 != nil || err2 != nil {
		return []string{}
	}
	conflicts := make([]string, 0)
	for rel, sf := range srcFiles {
		df, exists := dstFiles[rel]
		if !exists {
			continue
		}
		h1, e1 := fileMD5(sf.AbsPath)
		h2, e2 := fileMD5(df.AbsPath)
		if e1 == nil && e2 == nil && !strings.EqualFold(h1, h2) {
			conflicts = append(conflicts, rel)
		}
	}
	sort.Strings(conflicts)
	return conflicts
}

func (s *Syncer) countActiveFolderMembers(folderID string, extraEmails ...string) int {
	seen := make(map[string]struct{})
	if senders, err := s.store.ListKnownSenders(folderID); err == nil {
		for _, ks := range senders {
			if e := config.NormalizeEmail(ks.Email); e != "" {
				seen[e] = struct{}{}
			}
		}
	}
	if devs, err := s.store.ListDevices(); err == nil {
		for _, d := range devs {
			if d.FolderID == folderID {
				if e := config.NormalizeEmail(d.AccountEmail); e != "" {
					seen[e] = struct{}{}
				}
			}
		}
	}
	if branches, err := s.store.ListBranches(folderID); err == nil {
		for _, b := range branches {
			if e := config.NormalizeEmail(b.OwnerEmail); e != "" {
				seen[e] = struct{}{}
			}
			for _, m := range b.Members {
				if e := config.NormalizeEmail(m); e != "" {
					seen[e] = struct{}{}
				}
			}
		}
	}
	for _, em := range extraEmails {
		if e := config.NormalizeEmail(em); e != "" {
			seen[e] = struct{}{}
		}
	}
	return len(seen)
}

// CreateMergeRequest cria uma proposta de merge entre branches (ex.: João + Luiz) ou para subir à main (exige >= 3 votos).
func (s *Syncer) CreateMergeRequest(ctx context.Context, folderID, sourceBranchRaw, targetBranchRaw, title, description string) (config.MergeRequest, error) {
	sourceBranch, ok1 := config.NormalizeBranchName(sourceBranchRaw)
	targetBranch, ok2 := config.NormalizeBranchName(targetBranchRaw)
	if !ok1 || !ok2 {
		return config.MergeRequest{}, errors.New("branch de origem ou destino inválida")
	}
	if sourceBranch == targetBranch {
		return config.MergeRequest{}, errors.New("escolha duas branches diferentes para mesclar")
	}
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.MergeRequest{}, err
	}
	srcBr, existsSrc, _ := s.store.GetBranch(folder.ID, sourceBranch)
	if !existsSrc {
		return config.MergeRequest{}, fmt.Errorf("branch de origem '%s' não encontrada", sourceBranch)
	}
	dstBr, existsDst, _ := s.store.GetBranch(folder.ID, targetBranch)
	if !existsDst {
		return config.MergeRequest{}, fmt.Errorf("branch de destino '%s' não encontrada", targetBranch)
	}

	settings, _ := s.store.GetSettings()
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()

	authorEmail := config.NormalizeEmail(account.Email)
	if authorEmail == "" {
		authorEmail = "local@drivesync"
	}
	authorName := config.FirstNonEmpty(account.DisplayName, shortUserLabel(account.DisplayName, authorEmail))

	if !canUserEditBranch(srcBr, authorEmail) {
		return config.MergeRequest{}, fmt.Errorf("apenas o dono/membro da branch '%s' pode propor merge a partir dela", srcBr.Name)
	}

	mrKind := "pair_merge"
	resultName := targetBranch
	requiredVotes := 2 // autor + aceite do outro membro
	if targetBranch == config.DefaultBranchName {
		mrKind = "to_main"
		resultName = config.DefaultBranchName
		if folder.Kind == config.FolderKindMaster {
			requiredVotes = config.MinMainMergeVotes // sempre pelo menos 3 pessoas diferentes!
		} else {
			requiredVotes = 1
		}
	} else {
		members, _, combined := combineBranchMemberNames(srcBr, dstBr)
		resultName = combined
		// Se todos os membros da pasta (com pelo menos 3 pessoas) estiverem incluídos, pode virar main!
		totalMembers := s.countActiveFolderMembers(folder.ID, authorEmail)
		if folder.Kind == config.FolderKindMaster && totalMembers >= config.MinMainMergeVotes && len(members) >= totalMembers {
			resultName = config.DefaultBranchName
			mrKind = "to_main"
			requiredVotes = totalMembers
			if requiredVotes < config.MinMainMergeVotes {
				requiredVotes = config.MinMainMergeVotes
			}
		} else {
			requiredVotes = len(members)
			if requiredVotes < 2 {
				requiredVotes = 2
			}
		}
	}

	if strings.TrimSpace(title) == "" {
		if mrKind == "to_main" {
			title = fmt.Sprintf("Subir '%s' para main", sourceBranch)
		} else {
			title = fmt.Sprintf("Mesclar '%s' + '%s' -> '%s'", sourceBranch, targetBranch, resultName)
		}
	}

	conflicts := s.detectBranchConflicts(folder, srcBr, dstBr)
	now := time.Now().Format(time.RFC3339)
	mrID := "mr-" + config.NewID()[:8]

	mr := config.MergeRequest{
		ID:               mrID,
		FolderID:         folder.ID,
		SourceBranch:     sourceBranch,
		TargetBranch:     targetBranch,
		ResultBranchName: resultName,
		Kind:             mrKind,
		Title:            strings.TrimSpace(title),
		Description:      strings.TrimSpace(description),
		AuthorEmail:      authorEmail,
		AuthorName:       authorName,
		TargetOwnerEmail: config.NormalizeEmail(dstBr.OwnerEmail),
		RequiredVotes:    requiredVotes,
		Status:           "open",
		ConflictFiles:    conflicts,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if err := s.store.UpsertMergeRequest(mr); err != nil {
		return config.MergeRequest{}, err
	}

	// Registra o voto inicial de aprovação do autor em arquivo separado (zero conflito na nuvem)
	initialVote := config.MergeVote{
		MergeRequestID: mr.ID,
		VoterEmail:     authorEmail,
		VoterName:      authorName,
		DeviceID:       settings.DeviceID,
		Decision:       "approve",
		Comment:        "Proposta aberta pelo autor",
		VotedAt:        now,
	}
	_ = s.store.UpsertMergeVote(initialVote)

	if folder.Direction == config.DirectionBidirectional && driveAPI != nil {
		s.pushMergeRequestRemote(ctx, driveAPI, folder.RemoteFolderID, mr)
		s.pushMergeVoteRemote(ctx, driveAPI, folder.RemoteFolderID, initialVote)
	}

	hydrated, _, _ := s.store.GetMergeRequest(mr.ID)
	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:   folder.ID,
		FolderName: folder.Name,
		Kind:       "system",
		Level:      "info",
		Message:    fmt.Sprintf("Proposta de merge '%s' aberta (%d/%d votos).", hydrated.Title, hydrated.ApprovalCount, hydrated.RequiredVotes),
	})
	return hydrated, nil
}

// VoteMergeRequest registra o voto único por e-mail de um usuário em um Merge Request.
// Se atingir o quórum exigido e autoExecute=true, executa o merge automaticamente.
func (s *Syncer) VoteMergeRequest(ctx context.Context, folderID, mrID, voterEmailOverride, voterNameOverride, decision, comment string, autoExecute bool) (config.MergeRequest, error) {
	if decision != "approve" && decision != "reject" {
		return config.MergeRequest{}, errors.New("decisão inválida (use 'approve' ou 'reject')")
	}
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.MergeRequest{}, err
	}
	mr, exists, err := s.store.GetMergeRequest(mrID)
	if err != nil || !exists || mr.FolderID != folder.ID {
		return config.MergeRequest{}, errors.New("proposta de merge não encontrada")
	}
	if mr.Status == "merged" {
		return mr, errors.New("esta proposta de merge já foi concluída")
	}

	settings, _ := s.store.GetSettings()
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()

	voterEmail := config.NormalizeEmail(account.Email)
	voterName := config.FirstNonEmpty(account.DisplayName, shortUserLabel(account.DisplayName, voterEmail))
	// Override só é usado quando não há conta conectada (ex.: ambiente de teste local)
	if voterEmail == "" && strings.TrimSpace(voterEmailOverride) != "" {
		voterEmail = config.NormalizeEmail(voterEmailOverride)
		voterName = config.FirstNonEmpty(voterNameOverride, shortUserLabel(voterNameOverride, voterEmail))
	}
	if voterEmail == "" {
		return config.MergeRequest{}, errors.New("conecte sua conta Google para votar")
	}

	vote := config.MergeVote{
		MergeRequestID: mr.ID,
		VoterEmail:     voterEmail,
		VoterName:      voterName,
		DeviceID:       settings.DeviceID,
		Decision:       decision,
		Comment:        strings.TrimSpace(comment),
		VotedAt:        time.Now().Format(time.RFC3339),
	}
	if err := s.store.UpsertMergeVote(vote); err != nil {
		return config.MergeRequest{}, err
	}
	if folder.Direction == config.DirectionBidirectional && driveAPI != nil {
		s.pushMergeVoteRemote(ctx, driveAPI, folder.RemoteFolderID, vote)
	}

	mr, _, _ = s.store.GetMergeRequest(mr.ID)

	// Atualiza status conforme votos únicos
	if decision == "reject" && mr.Kind == "pair_merge" && voterEmail == mr.TargetOwnerEmail {
		mr.Status = "rejected"
		mr.UpdatedAt = time.Now().Format(time.RFC3339)
		_ = s.store.UpsertMergeRequest(mr)
		if folder.Direction == config.DirectionBidirectional && driveAPI != nil {
			s.pushMergeRequestRemote(ctx, driveAPI, folder.RemoteFolderID, mr)
		}
		return mr, nil
	}

	quorumMet := s.isMergeRequestQuorumMet(folder, mr)
	if quorumMet {
		mr.Status = "approved"
		mr.UpdatedAt = time.Now().Format(time.RFC3339)
		_ = s.store.UpsertMergeRequest(mr)
		if autoExecute {
			if _, execErr := s.ExecuteMergeRequest(ctx, folder.ID, mr.ID, "keep_both"); execErr == nil {
				mr, _, _ = s.store.GetMergeRequest(mr.ID)
			}
		}
	}
	return mr, nil
}

func (s *Syncer) isMergeRequestQuorumMet(folder config.SyncFolderConfig, mr config.MergeRequest) bool {
	if mr.Status == "rejected" {
		return false
	}
	approvers := make(map[string]struct{}, len(mr.Votes))
	for _, v := range mr.Votes {
		if v.Decision == "approve" {
			approvers[config.NormalizeEmail(v.VoterEmail)] = struct{}{}
		}
	}

	// Regra obrigatória de segurança: subir para main em pasta compartilhada SEMPRE exige >= 3 votos únicos!
	if mr.ResultBranchName == config.DefaultBranchName || mr.TargetBranch == config.DefaultBranchName {
		if folder.Kind == config.FolderKindMaster {
			minVotes := mr.RequiredVotes
			if minVotes < config.MinMainMergeVotes {
				minVotes = config.MinMainMergeVotes
			}
			return len(approvers) >= minVotes
		}
		return len(approvers) >= 1
	}

	// Para merge entre pessoas (ex.: João + Luiz), exige aceite do dono da branch destino e quórum
	if mr.TargetOwnerEmail != "" {
		if _, targetAccepted := approvers[config.NormalizeEmail(mr.TargetOwnerEmail)]; !targetAccepted {
			return false
		}
	}
	req := mr.RequiredVotes
	if req < 2 {
		req = 2
	}
	return len(approvers) >= req
}

func syncDirectoriesNonDestructive(srcDir, dstDir, deviceTag string) ([]string, error) {
	if srcDir == "" || dstDir == "" || filepath.Clean(srcDir) == filepath.Clean(dstDir) {
		return []string{}, nil
	}
	if _, err := os.Stat(srcDir); err != nil {
		return []string{}, nil
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return nil, err
	}
	srcFiles, err := scanLocalFolder(srcDir)
	if err != nil {
		return nil, err
	}
	dstFiles, err := scanLocalFolder(dstDir)
	if err != nil {
		return nil, err
	}

	copied := make([]string, 0)
	for rel, sf := range srcFiles {
		targetAbs, err := safeLocalPath(dstDir, rel)
		if err != nil {
			continue
		}
		if df, exists := dstFiles[rel]; exists {
			h1, e1 := fileMD5(sf.AbsPath)
			h2, e2 := fileMD5(df.AbsPath)
			if e1 == nil && e2 == nil && strings.EqualFold(h1, h2) {
				continue
			}
			// Preserva cópia divergente sem sobrescrever nada!
			_, _ = preserveConflictCopy(targetAbs, deviceTag)
		}
		if err := copyFileSimple(sf.AbsPath, targetAbs); err == nil {
			copied = append(copied, rel)
		}
	}
	sort.Strings(copied)
	return copied, nil
}

func copyFileSimple(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	part := dst + ".drivesync.part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(part)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(part)
		return err
	}
	return os.Rename(part, dst)
}

// ExecuteMergeRequest executa um MergeRequest aprovado, criando a branch conjunta (ex.: "João + Luiz")
// ou promovendo para "main" (com >= 3 votos). A pasta pessoal NUNCA é desfeita — apenas sincronizada com a main!
func (s *Syncer) ExecuteMergeRequest(ctx context.Context, folderID, mrID, strategy string) (config.MergeBranchResult, error) {
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.MergeBranchResult{}, err
	}
	mr, exists, err := s.store.GetMergeRequest(mrID)
	if err != nil || !exists || mr.FolderID != folder.ID {
		return config.MergeBranchResult{}, errors.New("proposta de merge não encontrada")
	}
	if mr.Status == "merged" {
		return config.MergeBranchResult{}, errors.New("esta proposta já foi mesclada")
	}
	if !s.isMergeRequestQuorumMet(folder, mr) {
		if mr.ResultBranchName == config.DefaultBranchName || mr.TargetBranch == config.DefaultBranchName {
			return config.MergeBranchResult{}, fmt.Errorf(
				"bloqueado pela regra de segurança: subir para 'main' exige pelo menos %d votos únicos (atual: %d)",
				config.MinMainMergeVotes, mr.ApprovalCount,
			)
		}
		return config.MergeBranchResult{}, fmt.Errorf(
			"aguardando aceite do outro participante (%d/%d aprovações)",
			mr.ApprovalCount, mr.RequiredVotes,
		)
	}

	settings, _ := s.store.GetSettings()
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()
	deviceTag := sanitizeDeviceTag(settings)

	srcBr, _, _ := s.store.GetBranch(folder.ID, mr.SourceBranch)
	dstBr, _, _ := s.store.GetBranch(folder.ID, mr.TargetBranch)

	now := time.Now().Format(time.RFC3339)
	targetResultBranch := mr.ResultBranchName
	if targetResultBranch == "" {
		targetResultBranch = mr.TargetBranch
	}

	var mergedFiles []string

	if targetResultBranch == config.DefaultBranchName {
		// Promove alterações da pasta pessoal/branch de origem para a main (folder.LocalPath)
		if srcBr.PersonalPath != "" {
			copied, _ := syncDirectoriesNonDestructive(srcBr.PersonalPath, folder.LocalPath, deviceTag)
			mergedFiles = append(mergedFiles, copied...)
			// Sincroniza de volta a main para a pasta pessoal SEM desfazer a pasta pessoal!
			_, _ = syncDirectoriesNonDestructive(folder.LocalPath, srcBr.PersonalPath, deviceTag)
		}
	} else {
		// Cria ou atualiza a branch colaborativa (ex.: "João + Luiz")
		members, memberNames, _ := combineBranchMemberNames(srcBr, dstBr)
		// Verifica se todos os membros da pasta aceitaram mergear juntos (e >= 3 votos em pasta master) -> vira main!
		totalMembers := s.countActiveFolderMembers(folder.ID)
		if folder.Kind == config.FolderKindMaster && totalMembers >= config.MinMainMergeVotes && len(members) >= totalMembers && mr.ApprovalCount >= config.MinMainMergeVotes {
			targetResultBranch = config.DefaultBranchName
			if srcBr.PersonalPath != "" {
				copied, _ := syncDirectoriesNonDestructive(srcBr.PersonalPath, folder.LocalPath, deviceTag)
				mergedFiles = append(mergedFiles, copied...)
				_, _ = syncDirectoriesNonDestructive(folder.LocalPath, srcBr.PersonalPath, deviceTag)
			}
		} else {
			collabDir := filepath.Join(filepath.Dir(filepath.Clean(folder.LocalPath)), fmt.Sprintf("%s - Branch (%s)", filepath.Base(filepath.Clean(folder.LocalPath)), targetResultBranch))
			_ = os.MkdirAll(collabDir, 0o755)
			if srcBr.PersonalPath != "" {
				copied, _ := syncDirectoriesNonDestructive(srcBr.PersonalPath, collabDir, deviceTag)
				mergedFiles = append(mergedFiles, copied...)
			}
			if dstBr.PersonalPath != "" {
				copied, _ := syncDirectoriesNonDestructive(dstBr.PersonalPath, collabDir, deviceTag)
				mergedFiles = append(mergedFiles, copied...)
			}
			collabBr := config.FolderBranch{
				FolderID:     folder.ID,
				Name:         targetResultBranch,
				Kind:         config.BranchKindCollaborative,
				BaseBranch:   srcBr.Name,
				OwnerEmail:   mr.AuthorEmail,
				OwnerName:    mr.AuthorName,
				Members:      members,
				MemberNames:  memberNames,
				PersonalPath: collabDir,
				Color:        defaultColorForKind(config.BranchKindCollaborative),
				CreatedBy:    mr.AuthorEmail,
				DeviceID:     settings.DeviceID,
				DeviceName:   settings.DeviceName,
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			_ = s.store.UpsertBranch(collabBr)
			if folder.Direction == config.DirectionBidirectional && driveAPI != nil {
				s.pushBranchRemote(ctx, driveAPI, folder.RemoteFolderID, collabBr)
			}
		}
	}

	mergeChanges := make([]config.CommitFileChange, 0, len(mergedFiles))
	for _, rel := range mergedFiles {
		mergeChanges = append(mergeChanges, config.CommitFileChange{
			RelativePath: rel,
			Action:       "merge",
		})
	}
	if len(mergeChanges) == 0 {
		mergeChanges = append(mergeChanges, config.CommitFileChange{
			RelativePath: mr.SourceBranch + " -> " + targetResultBranch,
			Action:       "merge",
		})
	}

	commitMsg := fmt.Sprintf("Merge aprovado (%d votos): '%s' -> '%s'", mr.ApprovalCount, mr.SourceBranch, targetResultBranch)
	commit, err := s.recordCommit(ctx, driveAPI, folder, settings, account, targetResultBranch, commitMsg, mergeChanges, false)
	if err != nil {
		return config.MergeBranchResult{}, err
	}

	// Mantém a branch pessoal intacta e registra sincronização com a main/colaborativa!
	if srcBr.Kind == config.BranchKindPersonal {
		srcBr.SyncedWithMainAt = now
		srcBr.UpdatedAt = now
		_ = s.store.UpsertBranch(srcBr)
		_, _ = s.recordCommit(ctx, driveAPI, folder, settings, account, srcBr.Name,
			fmt.Sprintf("Pasta pessoal mantida e sincronizada com '%s'", targetResultBranch),
			[]config.CommitFileChange{{RelativePath: targetResultBranch, Action: "merge"}},
			false,
		)
	}
	if dstBr.Kind == config.BranchKindPersonal && targetResultBranch != dstBr.Name {
		dstBr.SyncedWithMainAt = now
		dstBr.UpdatedAt = now
		_ = s.store.UpsertBranch(dstBr)
	}

	mr.Status = "merged"
	mr.ResultBranchName = targetResultBranch
	mr.MergeCommitID = commit.ID
	mr.UpdatedAt = now
	_ = s.store.UpsertMergeRequest(mr)
	if folder.Direction == config.DirectionBidirectional && driveAPI != nil {
		s.pushMergeRequestRemote(ctx, driveAPI, folder.RemoteFolderID, mr)
	}

	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:   folder.ID,
		FolderName: folder.Name,
		Kind:       "system",
		Level:      "success",
		Message:    fmt.Sprintf("Merge concluído: '%s' -> '%s' (commit %s). Pastas pessoais preservadas.", mr.SourceBranch, targetResultBranch, commit.ID),
	})

	return config.MergeBranchResult{
		SourceBranch:     mr.SourceBranch,
		TargetBranch:     mr.TargetBranch,
		ResultBranchName: targetResultBranch,
		CommitID:         commit.ID,
		MergedFiles:      mergedFiles,
		Message:          commitMsg,
	}, nil
}

// MergeBranch faz merge direto de uma branch na branch ativa (bloqueado para 'main' em pastas compartilhadas,
// onde é obrigatório passar por votação de pelo menos 3 pessoas!).
func (s *Syncer) MergeBranch(ctx context.Context, folderID, sourceBranchRaw, strategy string) (config.MergeBranchResult, error) {
	sourceBranch, ok := config.NormalizeBranchName(sourceBranchRaw)
	if !ok {
		return config.MergeBranchResult{}, errors.New("branch de origem inválida")
	}
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.MergeBranchResult{}, err
	}
	targetBranch := config.EffectiveBranch(folder.ActiveBranch)
	if sourceBranch == targetBranch {
		return config.MergeBranchResult{}, errors.New("a branch de origem é igual à branch ativa")
	}
	srcBr, exists, err := s.store.GetBranch(folder.ID, sourceBranch)
	if err != nil || !exists {
		return config.MergeBranchResult{}, fmt.Errorf("branch '%s' não encontrada", sourceBranch)
	}

	// Regra de segurança obrigatória: em pastas compartilhadas (master), subir para 'main' exige >= 3 votos!
	if folder.Kind == config.FolderKindMaster && targetBranch == config.DefaultBranchName && !srcBr.IsConflict {
		return config.MergeBranchResult{}, fmt.Errorf(
			"subir '%s' para 'main' requer uma proposta de merge aprovada por pelo menos %d pessoas",
			sourceBranch, config.MinMainMergeVotes,
		)
	}

	if strategy == "" {
		strategy = "keep_both"
	}
	if strategy != "keep_both" && strategy != "theirs" && strategy != "ours" {
		return config.MergeBranchResult{}, errors.New("estratégia inválida (use keep_both, theirs ou ours)")
	}

	settings, _ := s.store.GetSettings()
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()

	srcCommits, _ := s.store.ListCommits(folder.ID, sourceBranch, 20)
	mergedFiles := make([]string, 0)
	mergeChanges := make([]config.CommitFileChange, 0)

	for _, c := range srcCommits {
		for _, ch := range c.Changes {
			if ch.ConflictCopy == "" {
				mergedFiles = append(mergedFiles, ch.RelativePath)
				mergeChanges = append(mergeChanges, config.CommitFileChange{
					RelativePath: ch.RelativePath,
					Action:       "merge",
					MD5:          ch.MD5,
					SizeBytes:    ch.SizeBytes,
				})
				continue
			}

			conflictAbs, err1 := safeLocalPath(folder.LocalPath, ch.ConflictCopy)
			targetAbs, err2 := safeLocalPath(folder.LocalPath, ch.RelativePath)
			if err1 != nil || err2 != nil {
				continue
			}

			switch strategy {
			case "theirs":
				if _, statErr := os.Stat(conflictAbs); statErr == nil {
					if err := os.MkdirAll(filepath.Dir(targetAbs), 0o755); err == nil {
						if err := os.Rename(conflictAbs, targetAbs); err == nil {
							mergedFiles = append(mergedFiles, ch.RelativePath)
							mergeChanges = append(mergeChanges, config.CommitFileChange{
								RelativePath: ch.RelativePath,
								Action:       "merge",
								MD5:          ch.MD5,
								SizeBytes:    ch.SizeBytes,
							})
						}
					}
				}
			case "ours":
				if _, statErr := os.Stat(conflictAbs); statErr == nil {
					_ = moveToQuarantine(folder.LocalPath, ch.ConflictCopy, conflictAbs)
				}
				mergedFiles = append(mergedFiles, ch.RelativePath)
				mergeChanges = append(mergeChanges, config.CommitFileChange{
					RelativePath: ch.RelativePath,
					Action:       "merge",
				})
			default: // keep_both
				mergedFiles = append(mergedFiles, ch.RelativePath)
				mergeChanges = append(mergeChanges, config.CommitFileChange{
					RelativePath: ch.RelativePath,
					Action:       "merge",
					ConflictCopy: ch.ConflictCopy,
				})
			}
		}
	}

	msg := fmt.Sprintf("Merge da branch '%s' em '%s' (%s)", sourceBranch, targetBranch, strategy)
	commit, err := s.recordCommit(ctx, driveAPI, folder, settings, account, targetBranch, msg, mergeChanges, false)
	if err != nil {
		return config.MergeBranchResult{}, err
	}

	if srcBr.IsConflict {
		_ = s.store.DeleteBranch(folder.ID, sourceBranch)
	}

	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:   folder.ID,
		FolderName: folder.Name,
		Kind:       "system",
		Level:      "success",
		Message:    fmt.Sprintf("%s (commit %s).", msg, commit.ID),
	})

	return config.MergeBranchResult{
		SourceBranch:     sourceBranch,
		TargetBranch:     targetBranch,
		ResultBranchName: targetBranch,
		CommitID:         commit.ID,
		MergedFiles:      mergedFiles,
		Message:          msg,
	}, nil
}

// GetFolderGraph monta todos os dados necessários para o painel gráfico estilo ERD/Luna Modeler.
func (s *Syncer) GetFolderGraph(ctx context.Context, folderID string) (config.FolderGraphResponse, error) {
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.FolderGraphResponse{}, err
	}
	settings, _ := s.store.GetSettings()
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()

	// Garante branch main + branch pessoal do usuário atual ao abrir a pasta
	mainBr := s.ensureBranchExists(ctx, driveAPI, folder, settings, account, config.DefaultBranchName, "", false)
	if lm, scanErr := scanLocalFolder(folder.LocalPath); scanErr == nil {
		mainBr.FileCount = len(lm)
		_ = s.store.UpsertBranch(mainBr)
	}
	if account.Email != "" {
		if personalBr, created := s.EnsureUserPersonalBranch(ctx, driveAPI, folder, settings, account); created && personalBr.PersonalPath != "" {
			if lm, scanErr := scanLocalFolder(personalBr.PersonalPath); scanErr == nil {
				personalBr.FileCount = len(lm)
				_ = s.store.UpsertBranch(personalBr)
			}
		}
	}

	// Garante visualização de branches pessoais de outros membros já conhecidos na pasta compartilhada
	if folder.Kind == config.FolderKindMaster {
		senders, _ := s.store.ListKnownSenders(folder.ID)
		allDevs, _ := s.store.ListDevices()
		existingBranches, _ := s.store.ListBranches(folder.ID)
		ownerHasPersonal := make(map[string]bool)
		for _, b := range existingBranches {
			if b.Kind == config.BranchKindPersonal && b.OwnerEmail != "" {
				ownerHasPersonal[config.NormalizeEmail(b.OwnerEmail)] = true
			}
		}
		addMemberPersonal := func(email, displayName, deviceID, deviceName string) {
			norm := config.NormalizeEmail(email)
			if norm == "" || ownerHasPersonal[norm] {
				return
			}
			label := shortUserLabel(displayName, norm)
			name := label
			if _, dup, _ := s.store.GetBranch(folder.ID, name); dup {
				prefix := norm
				if idx := strings.Index(prefix, "@"); idx > 0 {
					prefix = prefix[:idx]
				}
				name = fmt.Sprintf("%s (%s)", label, prefix)
			}
			if n, ok := config.NormalizeBranchName(name); ok {
				now := time.Now().Format(time.RFC3339)
				_ = s.store.UpsertBranch(config.FolderBranch{
					FolderID:    folder.ID,
					Name:        n,
					Kind:        config.BranchKindPersonal,
					BaseBranch:  config.DefaultBranchName,
					OwnerEmail:  norm,
					OwnerName:   config.FirstNonEmpty(displayName, label),
					Members:     []string{norm},
					MemberNames: []string{label},
					Color:       defaultColorForKind(config.BranchKindPersonal),
					CreatedBy:   norm,
					DeviceID:    deviceID,
					DeviceName:  deviceName,
					CreatedAt:   now,
					UpdatedAt:   now,
				})
				ownerHasPersonal[norm] = true
			}
		}
		for _, d := range allDevs {
			if d.FolderID == folder.ID {
				addMemberPersonal(d.AccountEmail, "", d.DeviceID, d.DeviceName)
			}
		}
		for _, ks := range senders {
			addMemberPersonal(ks.Email, ks.DisplayName, "", "")
		}
	}

	branches, _ := s.store.ListBranches(folder.ID)
	if branches == nil {
		branches = []config.FolderBranch{}
	}
	commits, _ := s.store.ListCommits(folder.ID, "", 120)
	if commits == nil {
		commits = []config.FolderCommit{}
	}
	mrs, _ := s.store.ListMergeRequests(folder.ID)
	if mrs == nil {
		mrs = []config.MergeRequest{}
	}
	allDevs, _ := s.store.ListDevices()
	folderDevs := make([]config.DeviceRegistration, 0)
	for _, d := range allDevs {
		if d.FolderID == folder.ID {
			d.IsCurrentDevice = d.DeviceID == settings.DeviceID
			folderDevs = append(folderDevs, d)
		}
	}
	knownMembers, _ := s.store.ListKnownSenders(folder.ID)
	if knownMembers == nil {
		knownMembers = []config.KnownSender{}
	}

	return config.FolderGraphResponse{
		Folder:           folder,
		Project:          DetectProject(folder.LocalPath),
		Branches:         branches,
		Commits:          commits,
		MergeRequests:    mrs,
		Devices:          folderDevs,
		KnownMembers:     knownMembers,
		MinMainVotes:     config.MinMainMergeVotes,
		CurrentUserEmail: config.NormalizeEmail(account.Email),
		CurrentUserName:  config.FirstNonEmpty(account.DisplayName, shortUserLabel(account.DisplayName, account.Email)),
	}, nil
}
