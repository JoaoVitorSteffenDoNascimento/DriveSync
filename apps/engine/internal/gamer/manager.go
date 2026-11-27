package gamer

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
)

const (
	gamerStateKVKey   = "gamer_live_state_v1"
	snapshotsDirName  = ".snapshots"
	snapshotMetaFile  = ".snapshot-meta.json"
	activePlayerTxt   = "JOGADOR-ATIVO.txt"
	activeSymlinkName = "ATIVO"
)

var defaultAvatarPalette = []string{
	"#6366f1",
	"#10b981",
	"#f59e0b",
	"#ec4899",
	"#06b6d4",
	"#ef4444",
	"#8b5cf6",
	"#14b8a6",
}

type gamerState struct {
	Initialized    bool                   `json:"initialized"`
	LibraryPath    string                 `json:"libraryPath"`
	FolderID       string                 `json:"folderId,omitempty"`
	MaxFileBytes   int64                  `json:"maxFileBytes"`
	ActivePlayerID string                 `json:"activePlayerId,omitempty"`
	Profiles       []config.PlayerProfile `json:"profiles"`
}

type snapshotMeta struct {
	ID         string `json:"id"`
	PlayerID   string `json:"playerId"`
	PlayerName string `json:"playerName"`
	Label      string `json:"label"`
	FileCount  int    `json:"fileCount"`
	TotalBytes int64  `json:"totalBytes"`
	CreatedAt  string `json:"createdAt"`
}

// Manager gerencia a biblioteca Gamer Live, perfis de saves isolados, snapshots e Kit Pendrive.
type Manager struct {
	mu      sync.Mutex
	store   *db.Store
	dataDir string
}

func NewManager(store *db.Store, dataDir string) *Manager {
	return &Manager{
		store:   store,
		dataDir: dataDir,
	}
}

func (m *Manager) loadState() (gamerState, error) {
	if m.store == nil {
		return gamerState{}, errors.New("banco local não inicializado")
	}
	raw, ok, err := m.store.GetKV(gamerStateKVKey)
	if err != nil {
		return gamerState{}, err
	}
	if !ok || len(raw) == 0 {
		return gamerState{
			MaxFileBytes: config.LargeLibraryMaxUploadBytes,
			Profiles:     []config.PlayerProfile{},
		}, nil
	}
	var st gamerState
	if err := json.Unmarshal(raw, &st); err != nil {
		return gamerState{
			MaxFileBytes: config.LargeLibraryMaxUploadBytes,
			Profiles:     []config.PlayerProfile{},
		}, nil
	}
	if st.MaxFileBytes <= 0 || st.MaxFileBytes > config.LargeLibraryMaxUploadBytes {
		st.MaxFileBytes = config.LargeLibraryMaxUploadBytes
	}
	if st.Profiles == nil {
		st.Profiles = []config.PlayerProfile{}
	}
	return st, nil
}

func (m *Manager) saveState(st gamerState) error {
	if m.store == nil {
		return errors.New("banco local não inicializado")
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return m.store.SetKV(gamerStateKVKey, raw)
}

func expandHomePath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			return "", errors.New("não foi possível determinar o diretório do usuário")
		}
		return filepath.Join(home, "Jogos-DriveSync"), nil
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			return "", errors.New("não foi possível expandir '~'")
		}
		rest := strings.TrimPrefix(strings.TrimPrefix(p, "~/"), `~\`)
		if p == "~" {
			return home, nil
		}
		return filepath.Join(home, rest), nil
	}
	return p, nil
}

func resolveLibraryPath(raw string) (string, error) {
	expanded, err := expandHomePath(raw)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(abs)
	if clean == "" || clean == string(filepath.Separator) || clean == "." {
		return "", errors.New("caminho da biblioteca inválido")
	}
	return clean, nil
}

// InitGamerLibrary inicializa a estrutura de pastas Gamer Live, perfil inicial e (opcionalmente)
// registra a pasta no DriveSync com suporte a arquivos grandes de até 32 GiB.
func (m *Manager) InitGamerLibrary(input config.GamerInitInput) (config.GamerOverview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return config.GamerOverview{}, err
	}

	rawBase := strings.TrimSpace(input.BasePath)
	if rawBase == "" && st.LibraryPath != "" {
		rawBase = st.LibraryPath
	}
	basePath, err := resolveLibraryPath(rawBase)
	if err != nil {
		return config.GamerOverview{}, err
	}

	// Cria estrutura limpa da biblioteca Gamer Live (com pastas por plataforma)
	subdirs := []string{
		"Biblioteca",
		filepath.Join("Biblioteca", "GBA"),
		filepath.Join("Biblioteca", "NDS"),
		filepath.Join("Biblioteca", "3DS"),
		filepath.Join("Biblioteca", "Switch"),
		filepath.Join("Biblioteca", "PS1"),
		filepath.Join("Biblioteca", "PS2"),
		filepath.Join("Biblioteca", "PS3"),
		filepath.Join("Biblioteca", "GameCube-Wii"),
		filepath.Join("Biblioteca", "PSP"),
		filepath.Join("Biblioteca", "Doom-WADs"),
		filepath.Join("Biblioteca", "Retro"),
		filepath.Join("Biblioteca", "PC"),
		"Saves",
		"Emuladores-Portateis",
		"Freeware-OpenSource",
	}
	for _, sub := range subdirs {
		if err := os.MkdirAll(filepath.Join(basePath, sub), 0o755); err != nil {
			return config.GamerOverview{}, fmt.Errorf("falha ao criar pasta %s: %w", sub, err)
		}
	}

	readmePath := filepath.Join(basePath, "LEIA-ME-JOGOS.txt")
	if err := os.WriteFile(readmePath, []byte(buildLibraryReadme(basePath)), 0o644); err != nil {
		return config.GamerOverview{}, fmt.Errorf("falha ao gravar LEIA-ME-JOGOS.txt: %w", err)
	}

	maxFileBytes := input.MaxFileBytes
	if maxFileBytes <= 0 || maxFileBytes > config.LargeLibraryMaxUploadBytes {
		maxFileBytes = config.LargeLibraryMaxUploadBytes
	}

	st.Initialized = true
	st.LibraryPath = basePath
	st.MaxFileBytes = maxFileBytes

	// Garante perfil inicial se ainda não houver nenhum
	if len(st.Profiles) == 0 {
		initialName := strings.TrimSpace(input.PlayerName)
		if initialName == "" {
			if acc, accErr := m.store.GetAccount(); accErr == nil && strings.TrimSpace(acc.DisplayName) != "" {
				initialName = strings.TrimSpace(acc.DisplayName)
			}
		}
		if initialName == "" {
			if settings, sErr := m.store.GetSettings(); sErr == nil && strings.TrimSpace(settings.DeviceName) != "" {
				initialName = strings.TrimSpace(settings.DeviceName)
			}
		}
		if initialName == "" {
			initialName = "Jogador 1"
		}
		prof, pErr := createProfileLocked(&st, initialName, input.AvatarColor)
		if pErr != nil {
			return config.GamerOverview{}, pErr
		}
		st.ActivePlayerID = prof.ID
	} else {
		// Atualiza SavePath dos perfis existentes para o basePath atual e garante pastas
		for i := range st.Profiles {
			saveDir, err := safeSaveDir(basePath, st.Profiles[i].Slug)
			if err != nil {
				continue
			}
			_ = os.MkdirAll(filepath.Join(saveDir, snapshotsDirName), 0o755)
			st.Profiles[i].SavePath = saveDir
		}
		if st.ActivePlayerID == "" && len(st.Profiles) > 0 {
			st.ActivePlayerID = st.Profiles[0].ID
		}
	}

	// Atualiza arquivo de referência do jogador ativo
	if activeProf, ok := findProfile(st.Profiles, st.ActivePlayerID); ok {
		_ = writeActivePlayerMarker(basePath, activeProf)
	}

	// Registro opcional da pasta no DriveSync com Modo Biblioteca Grande (32 GiB)
	if input.RegisterFolder {
		folderName := strings.TrimSpace(input.FolderName)
		if folderName == "" {
			folderName = "Jogos DriveSync"
		}
		kind := input.Kind
		if kind != config.FolderKindPersonal && kind != config.FolderKindMaster {
			kind = config.FolderKindMaster
		}
		direction := input.Direction
		if direction != config.DirectionBidirectional && direction != config.DirectionReceiveOnly {
			direction = config.DirectionBidirectional
		}
		remoteName := strings.TrimSpace(input.RemoteFolderName)
		if remoteName == "" {
			remoteName = folderName
		}

		folderID := st.FolderID
		existingRemoteID := ""
		existingRemoteName := ""
		if existing, lErr := m.store.ListFolders(); lErr == nil {
			for _, ef := range existing {
				if filepath.Clean(ef.LocalPath) == basePath || (folderID != "" && ef.ID == folderID) {
					folderID = ef.ID
					existingRemoteID = strings.TrimSpace(ef.RemoteFolderID)
					existingRemoteName = strings.TrimSpace(ef.RemoteFolderName)
					break
				}
			}
		}
		if folderID == "" {
			folderID = config.NewID()
		}
		resolvedRemoteID := strings.TrimSpace(input.RemoteFolderID)
		if resolvedRemoteID == "" {
			resolvedRemoteID = existingRemoteID
		}
		if strings.TrimSpace(input.RemoteFolderName) == "" && existingRemoteName != "" && resolvedRemoteID == existingRemoteID {
			remoteName = existingRemoteName
		}

		folderCfg := config.SyncFolderConfig{
			ID:               folderID,
			Name:             folderName,
			LocalPath:        basePath,
			RemoteFolderID:   resolvedRemoteID,
			RemoteFolderName: remoteName,
			Kind:             kind,
			UsageMode:        config.UsageModePersonalFiles,
			SyncTarget:       config.SyncTargetDrive,
			Direction:        direction,
			OnRemoteDelete:   config.RemoteDeleteKeepLocal,
			OnLocalDelete:    config.LocalDeleteIgnore,
			SenderPolicy: config.SenderPolicy{
				Mode:                config.SenderModeAll,
				UnknownSenderAction: "allow",
				Rules:               []config.SenderRule{},
			},
			Paused:          false,
			AllowLargeFiles: true,
			MaxFileBytes:    maxFileBytes,
		}
		if err := m.store.UpsertFolder(folderCfg); err != nil {
			return config.GamerOverview{}, fmt.Errorf("falha ao registrar pasta gamer: %w", err)
		}
		st.FolderID = folderCfg.ID
	}

	if err := m.saveState(st); err != nil {
		return config.GamerOverview{}, err
	}
	return m.buildOverviewLocked(st), nil
}

// ListProfiles retorna todos os perfis de jogadores com contagem real de arquivos e bytes de save.
func (m *Manager) ListProfiles() ([]config.PlayerProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return nil, err
	}
	return enrichProfiles(st), nil
}

// CreateProfile cria um novo perfil de jogador com pasta de saves totalmente isolada.
func (m *Manager) CreateProfile(name, avatarColor string) (config.PlayerProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return config.PlayerProfile{}, err
	}
	if !st.Initialized || st.LibraryPath == "" {
		return config.PlayerProfile{}, errors.New("inicialize a biblioteca Gamer Live antes de criar perfis de jogador")
	}

	prof, err := createProfileLocked(&st, name, avatarColor)
	if err != nil {
		return config.PlayerProfile{}, err
	}
	if st.ActivePlayerID == "" {
		st.ActivePlayerID = prof.ID
		prof.Active = true
		_ = writeActivePlayerMarker(st.LibraryPath, prof)
	}
	if err := m.saveState(st); err != nil {
		return config.PlayerProfile{}, err
	}
	return prof, nil
}

func createProfileLocked(st *gamerState, name, avatarColor string) (config.PlayerProfile, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return config.PlayerProfile{}, errors.New("informe o nome do jogador")
	}
	if len(cleanName) > 64 {
		cleanName = strings.TrimSpace(cleanName[:64])
	}
	if strings.ContainsAny(cleanName, "\x00\r\n") {
		return config.PlayerProfile{}, errors.New("nome do jogador contém caracteres inválidos")
	}

	baseSlug := sanitizeSlug(cleanName)
	if baseSlug == "" {
		return config.PlayerProfile{}, errors.New("não foi possível gerar um identificador seguro para este nome de jogador")
	}
	slug := uniqueSlug(baseSlug, st.Profiles)

	saveDir, err := safeSaveDir(st.LibraryPath, slug)
	if err != nil {
		return config.PlayerProfile{}, err
	}
	if err := os.MkdirAll(filepath.Join(saveDir, snapshotsDirName), 0o755); err != nil {
		return config.PlayerProfile{}, fmt.Errorf("falha ao criar pasta de saves do jogador: %w", err)
	}

	color := strings.TrimSpace(avatarColor)
	if color == "" {
		color = defaultAvatarPalette[len(st.Profiles)%len(defaultAvatarPalette)]
	}
	now := time.Now().UTC().Format(time.RFC3339)
	prof := config.PlayerProfile{
		ID:          config.NewID(),
		Name:        cleanName,
		Slug:        slug,
		AvatarColor: color,
		SavePath:    saveDir,
		CreatedAt:   now,
		LastUsedAt:  now,
	}
	st.Profiles = append(st.Profiles, prof)
	return prof, nil
}

// ActivateProfile define o perfil informado como jogador ativo e atualiza Saves/JOGADOR-ATIVO.txt.
func (m *Manager) ActivateProfile(profileID string) (config.PlayerProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return config.PlayerProfile{}, err
	}
	if !st.Initialized || st.LibraryPath == "" {
		return config.PlayerProfile{}, errors.New("biblioteca Gamer Live não inicializada")
	}
	id := strings.TrimSpace(profileID)
	if id == "" {
		return config.PlayerProfile{}, errors.New("informe o id do perfil")
	}

	idx := -1
	for i := range st.Profiles {
		if st.Profiles[i].ID == id || strings.EqualFold(st.Profiles[i].Slug, id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return config.PlayerProfile{}, errors.New("perfil de jogador não encontrado")
	}

	saveDir, err := safeSaveDir(st.LibraryPath, st.Profiles[idx].Slug)
	if err != nil {
		return config.PlayerProfile{}, err
	}
	if err := os.MkdirAll(filepath.Join(saveDir, snapshotsDirName), 0o755); err != nil {
		return config.PlayerProfile{}, err
	}

	st.Profiles[idx].SavePath = saveDir
	st.Profiles[idx].LastUsedAt = time.Now().UTC().Format(time.RFC3339)
	st.ActivePlayerID = st.Profiles[idx].ID

	if err := writeActivePlayerMarker(st.LibraryPath, st.Profiles[idx]); err != nil {
		return config.PlayerProfile{}, fmt.Errorf("falha ao atualizar marcador do jogador ativo: %w", err)
	}
	if err := m.saveState(st); err != nil {
		return config.PlayerProfile{}, err
	}

	enriched := enrichProfile(st.LibraryPath, st.Profiles[idx], true)
	return enriched, nil
}

// DeleteProfile remove um perfil de jogador. Por padrão (deleteFiles=false), preserva todos os arquivos de save.
func (m *Manager) DeleteProfile(profileID string, deleteFiles bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return err
	}
	id := strings.TrimSpace(profileID)
	if id == "" {
		return errors.New("informe o id do perfil")
	}

	idx := -1
	for i := range st.Profiles {
		if st.Profiles[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("perfil de jogador não encontrado")
	}

	removed := st.Profiles[idx]
	st.Profiles = append(st.Profiles[:idx], st.Profiles[idx+1:]...)

	if deleteFiles && st.LibraryPath != "" && removed.Slug != "" {
		if saveDir, sErr := safeSaveDir(st.LibraryPath, removed.Slug); sErr == nil {
			_ = os.RemoveAll(saveDir)
		}
	}

	if st.ActivePlayerID == removed.ID {
		if len(st.Profiles) > 0 {
			st.ActivePlayerID = st.Profiles[0].ID
			_ = writeActivePlayerMarker(st.LibraryPath, st.Profiles[0])
		} else {
			st.ActivePlayerID = ""
		}
	}
	return m.saveState(st)
}

// CreateSaveSnapshot cria uma cópia datada dos saves do jogador informado em Saves/<slug>/.snapshots/.
func (m *Manager) CreateSaveSnapshot(profileID, label string) (config.SaveSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return config.SaveSnapshot{}, err
	}
	if !st.Initialized || st.LibraryPath == "" {
		return config.SaveSnapshot{}, errors.New("biblioteca Gamer Live não inicializada")
	}
	prof, err := resolveProfile(st, profileID)
	if err != nil {
		return config.SaveSnapshot{}, err
	}
	return createSaveSnapshotLocked(st.LibraryPath, prof, label)
}

func createSaveSnapshotLocked(libraryPath string, prof config.PlayerProfile, label string) (config.SaveSnapshot, error) {
	saveDir, err := safeSaveDir(libraryPath, prof.Slug)
	if err != nil {
		return config.SaveSnapshot{}, err
	}
	snapsRoot := filepath.Join(saveDir, snapshotsDirName)
	if err := os.MkdirAll(snapsRoot, 0o755); err != nil {
		return config.SaveSnapshot{}, err
	}

	displayLabel := strings.TrimSpace(label)
	if displayLabel == "" {
		displayLabel = "manual"
	}
	slugLabel := sanitizeSlug(displayLabel)
	if slugLabel == "" {
		slugLabel = "manual"
	}
	if len(slugLabel) > 32 {
		slugLabel = slugLabel[:32]
	}

	now := time.Now().UTC()
	ts := now.Format("20060102-150405")
	snapID := fmt.Sprintf("%s_%s", ts, slugLabel)
	snapDir := filepath.Join(snapsRoot, snapID)
	if _, statErr := os.Stat(snapDir); statErr == nil {
		snapID = fmt.Sprintf("%s_%s-%s", ts, slugLabel, shortRandHex(3))
		snapDir = filepath.Join(snapsRoot, snapID)
	}
	if !isStrictSubpath(snapsRoot, snapDir) {
		return config.SaveSnapshot{}, errors.New("caminho de snapshot inválido")
	}
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		return config.SaveSnapshot{}, err
	}

	fileCount := 0
	var totalBytes int64
	walkErr := filepath.WalkDir(saveDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == saveDir {
			return nil
		}
		rel, relErr := filepath.Rel(saveDir, p)
		if relErr != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == snapshotsDirName || d.Name() == config.ControlDirName || d.Name() == config.QuarantineDirName {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(snapDir, rel), 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 || strings.HasSuffix(strings.ToLower(d.Name()), ".drivesync.part") {
			return nil
		}
		if strings.HasPrefix(slash, snapshotsDirName+"/") || slash == snapshotsDirName {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil || !info.Mode().IsRegular() {
			return nil
		}
		dst := filepath.Join(snapDir, rel)
		if err := copyRegularFile(p, dst, 0o644); err != nil {
			return err
		}
		fileCount++
		totalBytes += info.Size()
		return nil
	})
	if walkErr != nil {
		_ = os.RemoveAll(snapDir)
		return config.SaveSnapshot{}, walkErr
	}

	createdAt := now.Format(time.RFC3339Nano)
	meta := snapshotMeta{
		ID:         snapID,
		PlayerID:   prof.ID,
		PlayerName: prof.Name,
		Label:      displayLabel,
		FileCount:  fileCount,
		TotalBytes: totalBytes,
		CreatedAt:  createdAt,
	}
	if rawMeta, mErr := json.MarshalIndent(meta, "", "  "); mErr == nil {
		_ = os.WriteFile(filepath.Join(snapDir, snapshotMetaFile), rawMeta, 0o644)
	}

	return config.SaveSnapshot{
		ID:         snapID,
		PlayerID:   prof.ID,
		PlayerName: prof.Name,
		Label:      displayLabel,
		FileCount:  fileCount,
		TotalBytes: totalBytes,
		CreatedAt:  createdAt,
		Path:       snapDir,
	}, nil
}

// ListSaveSnapshots lista os snapshots disponíveis para um jogador (mais recentes primeiro).
func (m *Manager) ListSaveSnapshots(profileID string) ([]config.SaveSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return nil, err
	}
	if !st.Initialized || st.LibraryPath == "" {
		return []config.SaveSnapshot{}, nil
	}
	prof, err := resolveProfile(st, profileID)
	if err != nil {
		return nil, err
	}
	saveDir, err := safeSaveDir(st.LibraryPath, prof.Slug)
	if err != nil {
		return nil, err
	}
	snapsRoot := filepath.Join(saveDir, snapshotsDirName)
	entries, err := os.ReadDir(snapsRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []config.SaveSnapshot{}, nil
		}
		return nil, err
	}

	out := make([]config.SaveSnapshot, 0, len(entries))
	for _, ent := range entries {
		if !ent.IsDir() || !config.IsSafeRemoteSegment(ent.Name()) {
			continue
		}
		snapDir := filepath.Join(snapsRoot, ent.Name())
		snap := config.SaveSnapshot{
			ID:         ent.Name(),
			PlayerID:   prof.ID,
			PlayerName: prof.Name,
			Label:      ent.Name(),
			Path:       snapDir,
		}
		if rawMeta, mErr := os.ReadFile(filepath.Join(snapDir, snapshotMetaFile)); mErr == nil {
			var meta snapshotMeta
			if json.Unmarshal(rawMeta, &meta) == nil {
				if meta.Label != "" {
					snap.Label = meta.Label
				}
				if meta.CreatedAt != "" {
					snap.CreatedAt = meta.CreatedAt
				}
				snap.FileCount = meta.FileCount
				snap.TotalBytes = meta.TotalBytes
			}
		}
		if snap.CreatedAt == "" {
			if info, iErr := ent.Info(); iErr == nil {
				snap.CreatedAt = info.ModTime().UTC().Format(time.RFC3339)
			}
		}
		if snap.FileCount == 0 && snap.TotalBytes == 0 {
			cnt, sz := countDirFiles(snapDir, snapshotMetaFile)
			snap.FileCount = cnt
			snap.TotalBytes = sz
		}
		out = append(out, snap)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// RestoreSaveSnapshot cria um backup automático de segurança do estado atual ("pre-restore")
// e restaura os arquivos do snapshot selecionado para a pasta de saves do jogador.
func (m *Manager) RestoreSaveSnapshot(profileID, snapshotID string) (int, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return 0, "", err
	}
	if !st.Initialized || st.LibraryPath == "" {
		return 0, "", errors.New("biblioteca Gamer Live não inicializada")
	}
	prof, err := resolveProfile(st, profileID)
	if err != nil {
		return 0, "", err
	}

	snapID := strings.TrimSpace(snapshotID)
	if !config.IsSafeRemoteSegment(snapID) {
		return 0, "", errors.New("identificador de snapshot inválido")
	}
	saveDir, err := safeSaveDir(st.LibraryPath, prof.Slug)
	if err != nil {
		return 0, "", err
	}
	snapsRoot := filepath.Join(saveDir, snapshotsDirName)
	snapDir := filepath.Join(snapsRoot, snapID)
	if !isStrictSubpath(snapsRoot, snapDir) {
		return 0, "", errors.New("caminho de snapshot fora da pasta permitida")
	}
	if info, statErr := os.Stat(snapDir); statErr != nil || !info.IsDir() {
		return 0, "", errors.New("snapshot não encontrado")
	}

	// Backup automático de segurança antes de sobrescrever os saves atuais
	backupSnap, err := createSaveSnapshotLocked(st.LibraryPath, prof, "pre-restore")
	if err != nil {
		return 0, "", fmt.Errorf("falha ao criar backup de segurança antes da restauração: %w", err)
	}

	// Remove apenas o conteúdo atual de saves do jogador, preservando .snapshots/
	currEntries, err := os.ReadDir(saveDir)
	if err != nil {
		return 0, backupSnap.ID, err
	}
	for _, ent := range currEntries {
		if ent.Name() == snapshotsDirName {
			continue
		}
		target := filepath.Join(saveDir, ent.Name())
		if !isStrictSubpath(saveDir, target) {
			continue
		}
		_ = os.RemoveAll(target)
	}

	// Copia os arquivos do snapshot de volta para Saves/<slug>/
	restored := 0
	walkErr := filepath.WalkDir(snapDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == snapDir {
			return nil
		}
		rel, relErr := filepath.Rel(snapDir, p)
		if relErr != nil {
			return nil
		}
		if rel == snapshotMetaFile {
			return nil
		}
		dst := filepath.Join(saveDir, rel)
		if !isStrictSubpath(saveDir, dst) {
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil || !info.Mode().IsRegular() {
			return nil
		}
		if err := copyRegularFile(p, dst, 0o644); err != nil {
			return err
		}
		restored++
		return nil
	})
	if walkErr != nil {
		return restored, backupSnap.ID, walkErr
	}
	return restored, backupSnap.ID, nil
}

// GetOverview retorna o panorama completo da biblioteca Gamer Live, perfis, arquivos e catálogos oficiais.
func (m *Manager) GetOverview() (config.GamerOverview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.loadState()
	if err != nil {
		return config.GamerOverview{}, err
	}
	return m.buildOverviewLocked(st), nil
}

func (m *Manager) buildOverviewLocked(st gamerState) config.GamerOverview {
	profiles := enrichProfiles(st)
	activeName := ""
	for _, p := range profiles {
		if p.Active {
			activeName = p.Name
			break
		}
	}

	maxBytes := st.MaxFileBytes
	allowLarge := st.Initialized
	if maxBytes <= 0 {
		maxBytes = config.LargeLibraryMaxUploadBytes
	}
	if st.FolderID != "" && m.store != nil {
		if folder, err := m.store.GetFolder(st.FolderID); err == nil {
			settings, _ := m.store.GetSettings()
			allowLarge = folder.AllowLargeFiles
			maxBytes = config.EffectiveFolderMaxBytes(folder, settings)
		}
	}

	libFiles := []config.GamerLibraryFile{}
	if st.Initialized && st.LibraryPath != "" {
		libFiles = scanBibliotecaFiles(filepath.Join(st.LibraryPath, "Biblioteca"))
	}

	return config.GamerOverview{
		Initialized:       st.Initialized,
		LibraryPath:       st.LibraryPath,
		FolderID:          st.FolderID,
		MaxFileBytes:      maxBytes,
		AllowLargeFiles:   allowLarge,
		ActivePlayerID:    st.ActivePlayerID,
		ActivePlayerName:  activeName,
		Profiles:          profiles,
		LibraryFiles:      libFiles,
		FreeGames:         FreeOpenSourceGames(),
		OfficialEmulators: OfficialOpenSourceEmulators(),
	}
}

func enrichProfiles(st gamerState) []config.PlayerProfile {
	out := make([]config.PlayerProfile, 0, len(st.Profiles))
	for _, p := range st.Profiles {
		out = append(out, enrichProfile(st.LibraryPath, p, p.ID == st.ActivePlayerID))
	}
	return out
}

func enrichProfile(libraryPath string, p config.PlayerProfile, active bool) config.PlayerProfile {
	if libraryPath != "" && p.Slug != "" {
		if saveDir, err := safeSaveDir(libraryPath, p.Slug); err == nil {
			p.SavePath = saveDir
		}
	}
	p.Active = active
	if p.SavePath != "" {
		p.FileCount, p.TotalBytes = countDirFiles(p.SavePath, snapshotsDirName)
	}
	return p
}

func scanBibliotecaFiles(bibDir string) []config.GamerLibraryFile {
	out := []config.GamerLibraryFile{}
	info, err := os.Stat(bibDir)
	if err != nil || !info.IsDir() {
		return out
	}
	_ = filepath.WalkDir(bibDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || p == bibDir {
			return nil
		}
		rel, err := filepath.Rel(bibDir, p)
		if err != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if config.ShouldIgnoreForFolder(slash, true) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		out = append(out, config.GamerLibraryFile{
			Name:         d.Name(),
			RelativePath: slash,
			Extension:    strings.ToLower(filepath.Ext(d.Name())),
			SizeBytes:    fi.Size(),
			ModifiedAt:   fi.ModTime().UTC().Format(time.RFC3339),
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].RelativePath) < strings.ToLower(out[j].RelativePath)
	})
	return out
}

func countDirFiles(dir string, skipName string) (int, int64) {
	count := 0
	var total int64
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		if d.Name() == skipName || d.Name() == config.ControlDirName || d.Name() == config.QuarantineDirName {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".drivesync.part") {
			return nil
		}
		info, iErr := d.Info()
		if iErr != nil || !info.Mode().IsRegular() {
			return nil
		}
		count++
		total += info.Size()
		return nil
	})
	return count, total
}

func resolveProfile(st gamerState, profileID string) (config.PlayerProfile, error) {
	id := strings.TrimSpace(profileID)
	if id == "" {
		id = st.ActivePlayerID
	}
	if id == "" {
		return config.PlayerProfile{}, errors.New("nenhum perfil de jogador selecionado")
	}
	prof, ok := findProfile(st.Profiles, id)
	if !ok {
		return config.PlayerProfile{}, errors.New("perfil de jogador não encontrado")
	}
	return prof, nil
}

func findProfile(profiles []config.PlayerProfile, idOrSlug string) (config.PlayerProfile, bool) {
	for _, p := range profiles {
		if p.ID == idOrSlug || strings.EqualFold(p.Slug, idOrSlug) {
			return p, true
		}
	}
	return config.PlayerProfile{}, false
}

func safeSaveDir(libraryPath, slug string) (string, error) {
	if !config.IsSafeRemoteSegment(slug) || slug == snapshotsDirName || slug == activeSymlinkName || slug == activePlayerTxt {
		return "", fmt.Errorf("slug de jogador inválido: %q", slug)
	}
	savesRoot, err := filepath.Abs(filepath.Join(libraryPath, "Saves"))
	if err != nil {
		return "", err
	}
	candidate, err := filepath.Abs(filepath.Join(savesRoot, slug))
	if err != nil {
		return "", err
	}
	if !isStrictSubpath(savesRoot, candidate) {
		return "", errors.New("caminho de save fora da pasta Saves bloqueado")
	}
	return candidate, nil
}

func isStrictSubpath(baseAbs, candidateAbs string) bool {
	rel, err := filepath.Rel(baseAbs, candidateAbs)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func sanitizeSlug(raw string) string {
	replacer := strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
		"Á", "a", "À", "a", "Â", "a", "Ã", "a", "Ä", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"É", "e", "È", "e", "Ê", "e", "Ë", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i",
		"Í", "i", "Ì", "i", "Î", "i", "Ï", "i",
		"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
		"Ó", "o", "Ò", "o", "Ô", "o", "Õ", "o", "Ö", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u",
		"Ú", "u", "Ù", "u", "Û", "u", "Ü", "u",
		"ç", "c", "Ç", "c", "ñ", "n", "Ñ", "n",
	)
	lower := strings.ToLower(replacer.Replace(strings.TrimSpace(raw)))
	var b strings.Builder
	lastDash := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 48 {
		slug = strings.Trim(slug[:48], "-")
	}
	switch slug {
	case "", ".", "..", "ativo", "snapshots", "jogador-ativo":
		return ""
	}
	return slug
}

func uniqueSlug(base string, existing []config.PlayerProfile) string {
	used := make(map[string]struct{}, len(existing))
	for _, p := range existing {
		used[strings.ToLower(p.Slug)] = struct{}{}
	}
	if _, exists := used[base]; !exists {
		return base
	}
	for i := 2; i < 1000; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if _, exists := used[cand]; !exists {
			return cand
		}
	}
	return fmt.Sprintf("%s-%s", base, shortRandHex(3))
}

func shortRandHex(nBytes int) string {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano()%100000)
	}
	return hex.EncodeToString(buf)
}

func writeActivePlayerMarker(libraryPath string, prof config.PlayerProfile) error {
	savesDir := filepath.Join(libraryPath, "Saves")
	if err := os.MkdirAll(savesDir, 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(
		"DriveSync Gamer Live — Jogador Ativo\n"+
			"====================================\n"+
			"Jogador: %s\n"+
			"Perfil (slug): %s\n"+
			"ID: %s\n"+
			"Pasta isolada de saves: %s\n"+
			"Atualizado em: %s\n\n"+
			"Nota: Os saves de outros jogadores permanecem intactos em suas próprias pastas dentro de Saves/.\n",
		prof.Name,
		prof.Slug,
		prof.ID,
		filepath.Join(savesDir, prof.Slug),
		time.Now().UTC().Format(time.RFC3339),
	)
	if err := os.WriteFile(filepath.Join(savesDir, activePlayerTxt), []byte(content), 0o644); err != nil {
		return err
	}

	// Em Linux/macOS, mantém um link simbólico seguro Saves/ATIVO -> <slug> sem jamais tocar em pastas reais
	if runtime.GOOS != "windows" {
		linkPath := filepath.Join(savesDir, activeSymlinkName)
		if linfo, err := os.Lstat(linkPath); err == nil {
			if linfo.Mode()&os.ModeSymlink != 0 {
				_ = os.Remove(linkPath)
				_ = os.Symlink(prof.Slug, linkPath)
			}
		} else if errors.Is(err, os.ErrNotExist) {
			_ = os.Symlink(prof.Slug, linkPath)
		}
	}
	return nil
}

func copyRegularFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	part := dst + ".drivesync.part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		_ = out.Close()
		if cleanup {
			_ = os.Remove(part)
		}
	}()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Rename(part, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func buildLibraryReadme(basePath string) string {
	return fmt.Sprintf(`DriveSync — Biblioteca Gamer Live (Modo 32 GiB)
==============================================
Pasta local: %s

Estrutura de diretórios:
- Biblioteca/            -> Seus jogos livres/open-source, imagens de disco legais e backups pessoais (suporte até 32 GiB/arquivo).
- Saves/<jogador>/       -> Saves 100%% isolados por perfil de jogador. Cada jogador tem sua própria pasta e histórico de snapshots (.snapshots/).
- Emuladores-Portateis/  -> Versões portáteis oficiais de emuladores open-source (RetroArch, PCSX2, Dolphin, PPSSPP, DuckStation, RPCS3).
- Freeware-OpenSource/   -> Jogos 100%% gratuitos e open-source baixados dos sites oficiais.

Como funciona o isolamento de saves:
1. No painel Gamer Live do DriveSync, crie um perfil para cada pessoa (ex.: Joao, Maria).
2. Antes de jogar, clique em "Ativar perfil" — o DriveSync atualiza Saves/JOGADOR-ATIVO.txt sem sobrescrever os saves de ninguém.
3. Antes de testar mods ou fases difíceis, crie um Snapshot do seu save e restaure com 1 clique se precisar (um backup automático "pre-restore" é criado antes de restaurar).

Streaming na rede local (LAN / WebDAV):
- Ative o servidor Streaming/WebDAV no DriveSync para ler arquivos da Biblioteca diretamente na rede local com suporte a HTTP Byte-Range.

Kit Pendrive Portátil:
- Gere um Kit Pendrive no DriveSync para levar o instalador sem administrador (Windows, Linux e macOS) e opcionalmente a pasta seed/Jogos para outros PCs sem sobrescrever saves existentes.
`, basePath)
}
