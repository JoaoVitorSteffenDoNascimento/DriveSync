package syncer

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/drive"
	"github.com/brendha/drivesync/engine/internal/legacy"
	"github.com/brendha/drivesync/engine/internal/presence"
)

const maxDeleteSafetyPercent = 15

type EventListener func(eventType string, payload any)

type Syncer struct {
	store    *db.Store
	drive    drive.API
	presence *presence.Manager

	mu              sync.Mutex
	folderLocks     map[string]*sync.Mutex
	runtimeState    map[string]config.FolderRuntimeState
	listeners       []EventListener
	changePageToken string
	lastVCSSync     map[string]time.Time
	priorityYield   func() bool
}

func New(store *db.Store, driveAPI drive.API, listener EventListener) *Syncer {
	s := &Syncer{
		store:        store,
		drive:        driveAPI,
		presence:     presence.NewManager(store, driveAPI),
		folderLocks:  make(map[string]*sync.Mutex),
		runtimeState: make(map[string]config.FolderRuntimeState),
		lastVCSSync:  make(map[string]time.Time),
	}
	if listener != nil {
		s.listeners = append(s.listeners, listener)
	}
	return s
}

func (s *Syncer) SetDriveAPI(api drive.API) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drive = api
	s.presence = presence.NewManager(s.store, api)
	s.changePageToken = ""
	s.lastVCSSync = make(map[string]time.Time)
}

// SetPriorityYieldCheck registra um callback de QoS Game-First: quando um jogo na nuvem
// está em tela de loading ou baixando blocos ativamente, o syncer pausa novos uploads/downloads
// em segundo plano para eliminar bufferbloat e manter latência mínima no jogo.
func (s *Syncer) SetPriorityYieldCheck(fn func() bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.priorityYield = fn
}

func (s *Syncer) waitForPriorityYield(ctx context.Context) bool {
	s.mu.Lock()
	fn := s.priorityYield
	s.mu.Unlock()
	if fn == nil {
		return true
	}
	for fn() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(250 * time.Millisecond):
		}
	}
	return true
}

func (s *Syncer) getDriveAPI() drive.API {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.drive
}

func (s *Syncer) getFolderLock(folderID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	lk, ok := s.folderLocks[folderID]
	if !ok {
		lk = &sync.Mutex{}
		s.folderLocks[folderID] = lk
	}
	return lk
}

func (s *Syncer) emit(eventType string, payload any) {
	s.mu.Lock()
	listeners := append([]EventListener(nil), s.listeners...)
	s.mu.Unlock()
	for _, fn := range listeners {
		fn(eventType, payload)
	}
}

func (s *Syncer) setRuntime(st config.FolderRuntimeState) {
	s.mu.Lock()
	s.runtimeState[st.FolderID] = st
	s.mu.Unlock()
	s.emit("folder_runtime", st)
}

func (s *Syncer) GetAllRuntime() map[string]config.FolderRuntimeState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]config.FolderRuntimeState, len(s.runtimeState))
	for k, v := range s.runtimeState {
		out[k] = v
	}
	return out
}

type localFile struct {
	RelPath string
	AbsPath string
	Size    int64
	MtimeNs int64
}

func scanLocalFolder(root string) (map[string]localFile, error) {
	return scanLocalFolderFor(root, false)
}

func scanLocalFolderFor(root string, allowLargeMedia bool) (map[string]localFile, error) {
	out := make(map[string]localFile)
	customIgnore := config.LoadFolderIgnoreRules(root)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == root {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}
		slash := filepath.ToSlash(rel)
		if d.IsDir() {
			if config.ShouldIgnoreForFolder(slash, allowLargeMedia) {
				return filepath.SkipDir
			}
			if customIgnore != nil && !customIgnore.HasNegations() && customIgnore.Match(slash) {
				return filepath.SkipDir
			}
			return nil
		}
		if config.ShouldIgnoreWithMatcher(slash, allowLargeMedia, customIgnore) {
			return nil
		}
		// Ignora symlinks para evitar loops/vazamento fora da pasta
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		out[slash] = localFile{
			RelPath: slash,
			AbsPath: p,
			Size:    info.Size(),
			MtimeNs: info.ModTime().UnixNano(),
		}
		return nil
	})
	return out, err
}

var md5CopyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 32*1024)
		return &b
	},
}

func fileMD5(absPath string) (string, error) {
	fh, err := os.Open(absPath)
	if err != nil {
		return "", err
	}
	defer fh.Close()
	h := md5.New()
	bufPtr := md5CopyBufPool.Get().(*[]byte)
	defer md5CopyBufPool.Put(bufPtr)
	if _, err := io.CopyBuffer(h, fh, *bufPtr); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Syncer) SyncAll(ctx context.Context) {
	folders, err := s.store.ListFolders()
	if err != nil || len(folders) == 0 {
		return
	}
	// Atualiza changePageToken inicial para que ciclos subsequentes usem Delta Check leve
	if ct, ok := s.getDriveAPI().(drive.ChangeTracker); ok {
		s.mu.Lock()
		hasTok := s.changePageToken != ""
		s.mu.Unlock()
		if !hasTok {
			if tok, err := ct.GetStartPageToken(ctx); err == nil && tok != "" {
				s.mu.Lock()
				s.changePageToken = tok
				s.mu.Unlock()
			}
		}
	}

	// Sincroniza até 2 pastas independentes em paralelo para reduzir latência multi-pasta
	sem := make(chan struct{}, 2)
	var wg sync.WaitGroup
	for _, f := range folders {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(fid string) {
			defer wg.Done()
			defer func() { <-sem }()
			_ = s.SyncFolder(ctx, fid)
		}(f.ID)
	}
	wg.Wait()
	debug.FreeOSMemory()
}

// hasLocalChangesQuick verifica em disco (apenas stat/mtime/size, sem ler conteúdo nem MD5)
// se uma pasta possui alteração local pendente desde o último estado salvo no SQLite.
func (s *Syncer) hasLocalChangesQuick(folder config.SyncFolderConfig) bool {
	if folder.Paused || folder.SyncTarget == config.SyncTargetGitHub {
		return false
	}
	localMap, err := scanLocalFolderFor(folder.LocalPath, folder.AllowLargeFiles)
	if err != nil {
		return true
	}
	stateMap, err := s.store.GetSyncedFiles(folder.ID)
	if err != nil {
		return true
	}
	for rel, loc := range localMap {
		st, ok := stateMap[rel]
		if !ok {
			if folder.Direction == config.DirectionBidirectional {
				return true
			}
			continue
		}
		if st.DeletedOnRemote {
			if loc.Size != st.LocalSize || loc.MtimeNs != st.KeptLocalMtimeNs {
				if folder.Direction == config.DirectionBidirectional {
					return true
				}
			}
			continue
		}
		if loc.Size != st.LocalSize || loc.MtimeNs != st.LocalMtimeNs {
			if folder.Direction == config.DirectionBidirectional {
				return true
			}
		}
	}
	if folder.Direction == config.DirectionBidirectional && folder.OnLocalDelete == config.LocalDeleteTrashRemote {
		for rel, st := range stateMap {
			if !st.DeletedOnRemote && !st.IgnoredLocalDelete {
				if _, exists := localMap[rel]; !exists {
					return true
				}
			}
		}
	}
	return false
}

// SyncAllSmart usa Google Drive Changes API (1 chamada leve ~80ms) para verificar se algo mudou na nuvem.
// Se nada mudou na nuvem, sincroniza apenas pastas com alterações locais pendentes; se nada mudou em nenhum lado,
// retorna false imediatamente sem executar ListTree completo — permitindo polling de 5-15s com latência mínima.
func (s *Syncer) SyncAllSmart(ctx context.Context) bool {
	folders, err := s.store.ListFolders()
	if err != nil || len(folders) == 0 {
		return false
	}

	driveAPI := s.getDriveAPI()
	ct, supportsDelta := driveAPI.(drive.ChangeTracker)
	if !supportsDelta {
		s.SyncAll(ctx)
		return true
	}

	s.mu.Lock()
	tok := s.changePageToken
	s.mu.Unlock()

	if tok == "" {
		if freshTok, tErr := ct.GetStartPageToken(ctx); tErr == nil && freshTok != "" {
			s.mu.Lock()
			s.changePageToken = freshTok
			s.mu.Unlock()
		}
		s.SyncAll(ctx)
		return true
	}

	remoteChanged, nextTok, err := ct.HasChanges(ctx, tok)
	if err != nil {
		// Fallback seguro em erro transitório de Changes API
		s.SyncAll(ctx)
		return true
	}
	if nextTok != "" {
		s.mu.Lock()
		s.changePageToken = nextTok
		s.mu.Unlock()
	}

	if remoteChanged {
		s.SyncAll(ctx)
		return true
	}

	// Nuvem sem mudanças: checa apenas alterações locais pendentes em cada pasta
	syncedAny := false
	for _, f := range folders {
		if ctx.Err() != nil {
			break
		}
		if s.hasLocalChangesQuick(f) {
			_ = s.SyncFolder(ctx, f.ID)
			syncedAny = true
		}
	}
	if syncedAny {
		debug.FreeOSMemory()
	}
	return syncedAny
}

func (s *Syncer) SyncFolder(ctx context.Context, folderID string) error {
	lk := s.getFolderLock(folderID)
	if !lk.TryLock() {
		return nil
	}
	defer lk.Unlock()

	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		settings = config.DefaultSettings()
	}
	account, _ := s.store.GetAccount()
	driveAPI := s.getDriveAPI()

	if folder.Paused {
		syncedCnt, keptCnt, _ := s.store.CountSyncedStats(folder.ID)
		s.setRuntime(config.FolderRuntimeState{
			FolderID:         folder.ID,
			Status:           "paused",
			Message:          "Sincronização pausada pelo usuário.",
			SyncedFilesCount: syncedCnt,
			KeptLocalCount:   keptCnt,
		})
		return nil
	}

	if folder.SyncTarget == config.SyncTargetGitHub {
		if st, statErr := os.Stat(folder.LocalPath); statErr != nil || !st.IsDir() {
			msg := fmt.Sprintf("Pasta local não encontrada: %s", folder.LocalPath)
			s.setRuntime(config.FolderRuntimeState{
				FolderID: folder.ID,
				Status:   "error",
				Message:  msg,
			})
			return errors.New(msg)
		}
		activeBranch := config.EffectiveBranch(folder.ActiveBranch)
		s.ensureBranchExists(ctx, nil, folder, settings, account, activeBranch, "", false)
		localMap, _ := scanLocalFolderFor(folder.LocalPath, folder.AllowLargeFiles)
		s.setRuntime(config.FolderRuntimeState{
			FolderID:         folder.ID,
			Status:           "ok",
			Message:          "Pronto para sincronização GitHub + Local",
			LastSyncAt:       time.Now().Format(time.RFC3339),
			SyncedFilesCount: len(localMap),
		})
		return nil
	}

	if !account.Connected || driveAPI == nil {
		s.setRuntime(config.FolderRuntimeState{
			FolderID: folder.ID,
			Status:   "error",
			Message:  "Conecte uma conta Google Drive para sincronizar.",
		})
		return drive.ErrNotAuthenticated
	}
	if bc, ok := driveAPI.(interface {
		SetBandwidthLimits(uploadKbps, downloadKbps int)
	}); ok {
		bc.SetBandwidthLimits(settings.MaxUploadKbps, settings.MaxDownloadKbps)
	}

	if st, statErr := os.Stat(folder.LocalPath); statErr != nil || !st.IsDir() {
		msg := fmt.Sprintf("Pasta local não encontrada: %s", folder.LocalPath)
		s.setRuntime(config.FolderRuntimeState{
			FolderID: folder.ID,
			Status:   "error",
			Message:  msg,
		})
		return errors.New(msg)
	}

	s.setRuntime(config.FolderRuntimeState{
		FolderID: folder.ID,
		Status:   "syncing",
		Message:  "Verificando alterações...",
	})

	_ = s.presence.SyncFolderDevices(ctx, folder, settings, account, "syncing")

	// Throttle inteligente do SyncRemoteVCS (30s por pasta após a 1ª execução) para evitar 4+ RTTs
	// desnecessários antes de cada sincronização rápida de saves.
	s.mu.Lock()
	lastVCS := s.lastVCSSync[folder.ID]
	s.mu.Unlock()
	if lastVCS.IsZero() || time.Since(lastVCS) >= 30*time.Second {
		s.SyncRemoteVCS(ctx, driveAPI, folder)
		s.mu.Lock()
		s.lastVCSSync[folder.ID] = time.Now()
		s.mu.Unlock()
	}

	activeBranch := config.EffectiveBranch(folder.ActiveBranch)
	s.ensureBranchExists(ctx, driveAPI, folder, settings, account, activeBranch, "", false)
	if folder.Kind == config.FolderKindMaster && account.Email != "" {
		s.EnsureUserPersonalBranch(ctx, driveAPI, folder, settings, account)
	}
	deviceTag := sanitizeDeviceTag(settings)

	// Executa ListTree na nuvem e scanLocalFolderFor no disco EM PARALELO para reduzir latência de cada ciclo
	var (
		remoteEntries []drive.RemoteEntry
		rootCanWrite  bool
		listErr       error
		localMap      map[string]localFile
		scanErr       error
		ioWG          sync.WaitGroup
	)
	ioWG.Add(2)
	go func() {
		defer ioWG.Done()
		remoteEntries, rootCanWrite, listErr = driveAPI.ListTree(ctx, folder.RemoteFolderID)
	}()
	go func() {
		defer ioWG.Done()
		localMap, scanErr = scanLocalFolderFor(folder.LocalPath, folder.AllowLargeFiles)
	}()
	ioWG.Wait()

	if listErr != nil {
		msg := fmt.Sprintf("Erro ao listar pasta no Drive: %v", listErr)
		if errors.Is(listErr, drive.ErrNotFound) {
			msg = fmt.Sprintf("Pasta '%s' não encontrada ou ainda não compartilhada com '%s'. Peça ao dono da pasta para compartilhar diretamente com este e-mail no Google Drive.", folder.RemoteFolderName, account.Email)
		}
		s.recordError(folder, msg, settings)
		return listErr
	}
	if scanErr != nil {
		msg := fmt.Sprintf("Erro ao escanear pasta local: %v", scanErr)
		s.recordError(folder, msg, settings)
		return scanErr
	}

	customIgnore := config.LoadFolderIgnoreRules(folder.LocalPath)
	remoteMap := make(map[string]drive.RemoteEntry, len(remoteEntries))
	for _, re := range remoteEntries {
		if !config.IsSafeRelativePath(re.RelativePath) || config.ShouldIgnoreWithMatcher(re.RelativePath, folder.AllowLargeFiles, customIgnore) {
			continue
		}
		if re.AuthorEmail != "" {
			_ = s.store.UpsertKnownSender(folder.ID, re.AuthorEmail, re.AuthorName)
		}
		if prev, exists := remoteMap[re.RelativePath]; !exists || re.ModTime.After(prev.ModTime) {
			remoteMap[re.RelativePath] = re
		}
	}

	cleanSelfNestedDuplicates(folder, localMap, remoteMap)
	reconcileLocalCaseKeys(localMap, remoteMap)

	stateMap, err := s.store.GetSyncedFiles(folder.ID)
	if err != nil {
		msg := fmt.Sprintf("Erro ao ler banco local: %v", err)
		s.recordError(folder, msg, settings)
		return err
	}

	_ = s.store.ClearBlockedFilesForFolder(folder.ID)

	maxBytes := config.EffectiveFolderMaxBytes(folder, settings)

	// Trava de segurança para exclusões em massa quando mirror_trash está ativo
	if folder.OnRemoteDelete == config.RemoteDeleteMirrorTrash {
		var toTrash []string
		activeSynced := 0
		for rel, st := range stateMap {
			if !st.DeletedOnRemote && !st.IgnoredLocalDelete {
				activeSynced++
				if _, existsRemote := remoteMap[rel]; !existsRemote {
					if _, existsLocal := localMap[rel]; existsLocal {
						toTrash = append(toTrash, rel)
					}
				}
			}
		}
		if activeSynced > 5 && len(toTrash) > 2 {
			pct := (len(toTrash) * 100) / activeSynced
			if pct > maxDeleteSafetyPercent {
				msg := fmt.Sprintf("Trava de segurança: %d%% dos arquivos (%d) sumiram do Drive. Exclusão local abortada.", pct, len(toTrash))
				_ = s.store.AddActivity(config.ActivityEvent{
					FolderID:   folder.ID,
					FolderName: folder.Name,
					Kind:       "sync_error",
					Level:      "warning",
					Message:    msg,
				})
				s.recordWarning(folder, msg, settings, 0, 0)
				return nil
			}
		}
	}

	// Uniao de caminhos
	allPaths := make(map[string]struct{})
	for p := range remoteMap {
		allPaths[p] = struct{}{}
	}
	for p := range localMap {
		allPaths[p] = struct{}{}
	}
	for p := range stateMap {
		allPaths[p] = struct{}{}
	}

	blocked4gb := 0
	ignoredSenders := 0
	hadErrors := 0
	reconciledCount := 0
	var lastErr string
	var cycleChanges []config.CommitFileChange
	var conflictChanges []config.CommitFileChange

	type downloadTask struct {
		relPath string
		rem     drive.RemoteEntry
		action  string
	}
	type uploadTask struct {
		relPath            string
		loc                localFile
		existingID         string
		action             string
		handleRemoteExists bool
	}
	var pendingDownloads []downloadTask
	var pendingUploads []uploadTask

	for relPath := range allPaths {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rem, hasRemote := remoteMap[relPath]
		loc, hasLocal := localMap[relPath]
		st, hasState := stateMap[relPath]

		switch {
		// 1) Somente no Drive
		case hasRemote && !hasLocal:
			// Se já tinha sido sincronizado antes e o usuário apagou localmente (ou ativou modo 100% Nuvem)
			if hasState && !st.DeletedOnRemote {
				remoteChanged := (rem.MD5 != "" && rem.MD5 != st.RemoteMD5) || (rem.MD5 == "" && rem.ModTime.After(parseTime(st.RemoteModTime)))
				if st.IgnoredLocalDelete {
					// Mantém o arquivo 100% na nuvem (nunca apaga no Drive nem rebaixa automaticamente);
					// se mudou na nuvem, apenas atualiza metadados para o streaming servir a versão nova.
					if remoteChanged || rem.ID != st.RemoteFileID || (rem.Size > 0 && rem.Size != st.LocalSize) {
						st.RemoteFileID = rem.ID
						st.RemoteMD5 = rem.MD5
						st.RemoteModTime = rem.ModTime.Format(time.RFC3339Nano)
						if rem.Size > 0 {
							st.LocalSize = rem.Size
						}
						_ = s.store.UpsertSyncedFile(st)
					}
					continue
				}
				if folder.Direction == config.DirectionBidirectional && folder.OnLocalDelete == config.LocalDeleteTrashRemote && !remoteChanged {
					if !rem.CanTrash {
						st.IgnoredLocalDelete = true
						_ = s.store.UpsertSyncedFile(st)
						_ = s.store.AddActivity(config.ActivityEvent{
							FolderID:     folder.ID,
							FolderName:   folder.Name,
							Kind:         "system",
							Level:        "info",
							RelativePath: relPath,
							Message:      fmt.Sprintf("'%s' pertence a outro usuário e não pôde ser movido para a lixeira do Drive; exclusão local mantida apenas neste PC.", relPath),
						})
						continue
					}
					if err := driveAPI.TrashFile(ctx, rem.ID); err != nil {
						hadErrors++
						lastErr = err.Error()
						continue
					}
					_ = s.store.DeleteSyncedFile(folder.ID, relPath)
					cycleChanges = append(cycleChanges, config.CommitFileChange{
						RelativePath: relPath,
						Action:       "delete",
						RemoteFileID: rem.ID,
					})
					_ = s.store.AddActivity(config.ActivityEvent{
						FolderID:     folder.ID,
						FolderName:   folder.Name,
						Kind:         "system",
						Level:        "info",
						RelativePath: relPath,
						Message:      fmt.Sprintf("'%s' foi movido para a lixeira do Drive após exclusão local.", relPath),
					})
					continue
				}
				// Se o usuário apagou no PC mas quer ignorar ou manter no Drive e não houve mudança remota
				if !remoteChanged && st.IgnoredLocalDelete {
					continue
				}
				if !remoteChanged && (folder.Direction == config.DirectionReceiveOnly || folder.OnLocalDelete == config.LocalDeleteIgnore) {
					st.IgnoredLocalDelete = true
					_ = s.store.UpsertSyncedFile(st)
					continue
				}
			}

			if !config.IsSenderAllowed(rem.AuthorEmail, folder.SenderPolicy) {
				ignoredSenders++
				s.recordBlockedSender(folder, relPath, rem)
				continue
			}

			pendingDownloads = append(pendingDownloads, downloadTask{
				relPath: relPath,
				rem:     rem,
				action:  "add",
			})

		// 2) Somente no PC
		case !hasRemote && hasLocal:
			if hasState {
				// Arquivo existia no Drive e foi apagado lá
				if folder.OnRemoteDelete == config.RemoteDeleteKeepLocal {
					if !st.DeletedOnRemote {
						locHash, hashErr := fileMD5(loc.AbsPath)
						if hashErr != nil || locHash == "" {
							locHash = st.LocalMD5
						}
						st.DeletedOnRemote = true
						st.KeptLocalHash = locHash
						st.KeptLocalMtimeNs = loc.MtimeNs
						st.LocalSize = loc.Size
						st.LocalMtimeNs = loc.MtimeNs
						if locHash != "" {
							st.LocalMD5 = locHash
						}
						_ = s.store.UpsertSyncedFile(st)
						_ = s.store.AddActivity(config.ActivityEvent{
							FolderID:      folder.ID,
							FolderName:    folder.Name,
							Kind:          "kept_local",
							Level:         "info",
							RelativePath:  relPath,
							FileSizeBytes: loc.Size,
							Message:       fmt.Sprintf("'%s' foi apagado no Drive, mas sua cópia já baixada foi mantida no PC.", relPath),
						})
						continue
					}
					// Já marcado como mantido no PC: só reenviar se usuário modificou o arquivo localmente depois
					if loc.MtimeNs == st.KeptLocalMtimeNs && loc.Size == st.LocalSize {
						continue
					}
					locHash, hashErr := fileMD5(loc.AbsPath)
					if hashErr != nil || locHash == "" {
						continue
					}
					if st.KeptLocalHash == "" && loc.Size == st.LocalSize {
						st.KeptLocalHash = locHash
						st.KeptLocalMtimeNs = loc.MtimeNs
						_ = s.store.UpsertSyncedFile(st)
						continue
					}
					if strings.EqualFold(locHash, st.KeptLocalHash) {
						st.KeptLocalMtimeNs = loc.MtimeNs
						_ = s.store.UpsertSyncedFile(st)
						continue
					}
					if folder.Direction != config.DirectionBidirectional {
						continue
					}
					// Usuário editou localmente após preservação -> segue para upload abaixo
				} else {
					// Política mirror_trash: move cópia local para quarentena
					if err := moveToQuarantine(folder.LocalPath, relPath, loc.AbsPath); err != nil {
						hadErrors++
						lastErr = err.Error()
						continue
					}
					_ = s.store.DeleteSyncedFile(folder.ID, relPath)
					_ = s.store.AddActivity(config.ActivityEvent{
						FolderID:      folder.ID,
						FolderName:    folder.Name,
						Kind:          "trashed_local",
						Level:         "info",
						RelativePath:  relPath,
						FileSizeBytes: loc.Size,
						Message:       fmt.Sprintf("'%s' foi apagado no Drive e movido para Quarentena local.", relPath),
					})
					continue
				}
			}

			if folder.Direction != config.DirectionBidirectional {
				continue
			}
			if !rootCanWrite {
				continue
			}
			if loc.Size > maxBytes {
				blocked4gb++
				s.recordBlocked4GB(folder, loc)
				continue
			}
			pendingUploads = append(pendingUploads, uploadTask{
				relPath:            relPath,
				loc:                loc,
				existingID:         "",
				action:             "add",
				handleRemoteExists: true,
			})

		// 3) Em ambos os lados
		case hasRemote && hasLocal:
			if !hasState {
				locHash, err := fileMD5(loc.AbsPath)
				if err != nil {
					hadErrors++
					lastErr = err.Error()
					continue
				}
				if (rem.MD5 != "" && strings.EqualFold(locHash, rem.MD5)) || (rem.MD5 == "" && loc.Size == rem.Size) {
					_ = s.store.UpsertSyncedFile(db.SyncedFileRecord{
						FolderID:      folder.ID,
						RelativePath:  relPath,
						RemoteFileID:  rem.ID,
						RemoteMD5:     rem.MD5,
						RemoteModTime: rem.ModTime.Format(time.RFC3339Nano),
						LocalSize:     loc.Size,
						LocalMtimeNs:  loc.MtimeNs,
						LocalMD5:      locHash,
						AuthorEmail:   rem.AuthorEmail,
						AuthorName:    rem.AuthorName,
						Origin:        "remote",
					})
					reconciledCount++
					continue
				}
				// Conteúdo diferente no pareamento inicial -> preserva cópia perdedora
				if folder.Direction == config.DirectionReceiveOnly || rem.ModTime.UnixNano() >= loc.MtimeNs {
					if !config.IsSenderAllowed(rem.AuthorEmail, folder.SenderPolicy) {
						ignoredSenders++
						s.recordBlockedSender(folder, relPath, rem)
						continue
					}
					conflictPath, cErr := preserveConflictCopy(loc.AbsPath, deviceTag)
					if cErr == nil {
						conflictRel, _ := filepath.Rel(folder.LocalPath, conflictPath)
						conflictChanges = append(conflictChanges, config.CommitFileChange{
							RelativePath: relPath,
							Action:       "conflict",
							MD5:          locHash,
							SizeBytes:    loc.Size,
							ConflictCopy: filepath.ToSlash(conflictRel),
						})
						_ = s.store.AddActivity(config.ActivityEvent{
							FolderID:     folder.ID,
							FolderName:   folder.Name,
							Kind:         "conflict",
							Level:        "warning",
							RelativePath: relPath,
							Message:      fmt.Sprintf("Conflito em '%s': versão local preservada como '%s'.", relPath, filepath.Base(conflictPath)),
						})
					}
					if err := s.downloadEntry(ctx, driveAPI, folder, rem); err != nil {
						restoreConflictCopyOnFailure(conflictPath, loc.AbsPath)
						hadErrors++
						lastErr = err.Error()
					}
				} else if rootCanWrite {
					if loc.Size > maxBytes {
						blocked4gb++
						s.recordBlocked4GB(folder, loc)
						continue
					}
					// Baixa versão antiga do remoto como conflito antes de subir local; nunca sobrescreve se falhar.
					ch, cErr := s.preserveRemoteConflictCopy(ctx, driveAPI, folder, rem, relPath, loc.AbsPath, deviceTag)
					if cErr != nil {
						hadErrors++
						lastErr = cErr.Error()
						continue
					}
					conflictChanges = append(conflictChanges, ch)
					if err := s.uploadEntry(ctx, driveAPI, folder, settings, account, loc, rem.ID, maxBytes); err != nil {
						hadErrors++
						lastErr = err.Error()
					} else {
						cycleChanges = append(cycleChanges, config.CommitFileChange{
							RelativePath: relPath,
							Action:       "update",
							RemoteFileID: rem.ID,
							SizeBytes:    loc.Size,
						})
					}
				}
				continue
			}

			// Já sincronizado anteriormente: verifica o que mudou
			remoteChanged := (rem.MD5 != "" && !strings.EqualFold(rem.MD5, st.RemoteMD5)) ||
				(rem.MD5 == "" && rem.ModTime.After(parseTime(st.RemoteModTime))) ||
				(st.DeletedOnRemote && rem.ID != st.RemoteFileID)
			localChanged := loc.Size != st.LocalSize || loc.MtimeNs != st.LocalMtimeNs
			if localChanged && loc.Size == st.LocalSize && st.LocalMD5 != "" {
				if h, err := fileMD5(loc.AbsPath); err == nil && strings.EqualFold(h, st.LocalMD5) {
					localChanged = false
					st.LocalMtimeNs = loc.MtimeNs
					_ = s.store.UpsertSyncedFile(st)
				}
			}

			switch {
			case !remoteChanged && !localChanged:
				continue

			case remoteChanged && !localChanged:
				if !config.IsSenderAllowed(rem.AuthorEmail, folder.SenderPolicy) {
					ignoredSenders++
					s.recordBlockedSender(folder, relPath, rem)
					continue
				}
				pendingDownloads = append(pendingDownloads, downloadTask{
					relPath: relPath,
					rem:     rem,
					action:  "update",
				})

			case !remoteChanged && localChanged:
				if folder.Direction != config.DirectionBidirectional || !rootCanWrite {
					continue
				}
				if loc.Size > maxBytes {
					blocked4gb++
					s.recordBlocked4GB(folder, loc)
					continue
				}
				pendingUploads = append(pendingUploads, uploadTask{
					relPath:    relPath,
					loc:        loc,
					existingID: rem.ID,
					action:     "update",
				})

			case remoteChanged && localChanged:
				if folder.Direction == config.DirectionReceiveOnly || rem.ModTime.UnixNano() >= loc.MtimeNs {
					if !config.IsSenderAllowed(rem.AuthorEmail, folder.SenderPolicy) {
						ignoredSenders++
						s.recordBlockedSender(folder, relPath, rem)
						continue
					}
					conflictPath, cErr := preserveConflictCopy(loc.AbsPath, deviceTag)
					if cErr == nil {
						conflictRel, _ := filepath.Rel(folder.LocalPath, conflictPath)
						conflictChanges = append(conflictChanges, config.CommitFileChange{
							RelativePath: relPath,
							Action:       "conflict",
							SizeBytes:    loc.Size,
							ConflictCopy: filepath.ToSlash(conflictRel),
						})
						_ = s.store.AddActivity(config.ActivityEvent{
							FolderID:     folder.ID,
							FolderName:   folder.Name,
							Kind:         "conflict",
							Level:        "warning",
							RelativePath: relPath,
							Message:      fmt.Sprintf("Conflito em '%s': versão local salva como '%s'.", relPath, filepath.Base(conflictPath)),
						})
					}
					if err := s.downloadEntry(ctx, driveAPI, folder, rem); err != nil {
						restoreConflictCopyOnFailure(conflictPath, loc.AbsPath)
						hadErrors++
						lastErr = err.Error()
					}
				} else if rootCanWrite {
					if loc.Size > maxBytes {
						blocked4gb++
						s.recordBlocked4GB(folder, loc)
						continue
					}
					ch, cErr := s.preserveRemoteConflictCopy(ctx, driveAPI, folder, rem, relPath, loc.AbsPath, deviceTag)
					if cErr != nil {
						hadErrors++
						lastErr = cErr.Error()
						continue
					}
					conflictChanges = append(conflictChanges, ch)
					if err := s.uploadEntry(ctx, driveAPI, folder, settings, account, loc, rem.ID, maxBytes); err != nil {
						hadErrors++
						lastErr = err.Error()
					} else {
						cycleChanges = append(cycleChanges, config.CommitFileChange{
							RelativePath: relPath,
							Action:       "update",
							RemoteFileID: rem.ID,
							SizeBytes:    loc.Size,
						})
					}
				}
			}

		// 4) Não existe nem no remoto nem no local -> limpa registro órfão
		case !hasRemote && !hasLocal && hasState:
			_ = s.store.DeleteSyncedFile(folder.ID, relPath)
		}
	}

	// Ordena uploads por pasta e tamanho crescente: termina um jogo inteiro antes do próximo
	// (liberando espaço e deixando jogável mais rápido) e maximiza localidade de dirCache/freshFolders.
	if len(pendingUploads) > 1 {
		sort.Slice(pendingUploads, func(i, j int) bool {
			di := path.Dir(pendingUploads[i].relPath)
			dj := path.Dir(pendingUploads[j].relPath)
			if di != dj {
				return di < dj
			}
			if pendingUploads[i].loc.Size != pendingUploads[j].loc.Size {
				return pendingUploads[i].loc.Size < pendingUploads[j].loc.Size
			}
			return pendingUploads[i].relPath < pendingUploads[j].relPath
		})
	}

	// Executa downloads e uploads independentes em paralelo (até 6 workers HTTP/2 concorrentes
	// com chunks de 4 MiB: satura links residenciais sem causar bufferbloat extremo em Wi-Fi
	// e cede passagem automaticamente quando um jogo na nuvem entra em loading via QoS Game-First).
	if len(pendingDownloads) > 0 || len(pendingUploads) > 0 {
		var xferMu sync.Mutex
		var xferWG sync.WaitGroup
		xferSem := make(chan struct{}, 6)

		for _, dt := range pendingDownloads {
			if ctx.Err() != nil || !s.waitForPriorityYield(ctx) {
				break
			}
			xferWG.Add(1)
			xferSem <- struct{}{}
			go func(task downloadTask) {
				defer xferWG.Done()
				defer func() { <-xferSem }()
				if !s.waitForPriorityYield(ctx) {
					return
				}
				if err := s.downloadEntry(ctx, driveAPI, folder, task.rem); err != nil {
					xferMu.Lock()
					hadErrors++
					lastErr = err.Error()
					xferMu.Unlock()
					return
				}
				xferMu.Lock()
				cycleChanges = append(cycleChanges, config.CommitFileChange{
					RelativePath: task.relPath,
					Action:       task.action,
					RemoteFileID: task.rem.ID,
					MD5:          task.rem.MD5,
					SizeBytes:    task.rem.Size,
				})
				xferMu.Unlock()
			}(dt)
		}

		for _, ut := range pendingUploads {
			if ctx.Err() != nil || !s.waitForPriorityYield(ctx) {
				break
			}
			xferWG.Add(1)
			xferSem <- struct{}{}
			go func(task uploadTask) {
				defer xferWG.Done()
				defer func() { <-xferSem }()
				if !s.waitForPriorityYield(ctx) {
					return
				}
				if err := s.uploadEntry(ctx, driveAPI, folder, settings, account, task.loc, task.existingID, maxBytes); err != nil {
					if errors.Is(err, drive.ErrExceedsMaxUpload) {
						s.recordBlocked4GB(folder, task.loc)
						xferMu.Lock()
						blocked4gb++
						xferMu.Unlock()
					} else if task.handleRemoteExists && errors.Is(err, drive.ErrRemoteAlreadyExists) {
						if conflictPath, cErr := preserveConflictCopy(task.loc.AbsPath, deviceTag); cErr == nil {
							conflictRel, _ := filepath.Rel(folder.LocalPath, conflictPath)
							xferMu.Lock()
							conflictChanges = append(conflictChanges, config.CommitFileChange{
								RelativePath: task.relPath,
								Action:       "conflict",
								SizeBytes:    task.loc.Size,
								ConflictCopy: filepath.ToSlash(conflictRel),
							})
							xferMu.Unlock()
							_ = s.store.AddActivity(config.ActivityEvent{
								FolderID:     folder.ID,
								FolderName:   folder.Name,
								Kind:         "conflict",
								Level:        "warning",
								RelativePath: task.relPath,
								Message:      fmt.Sprintf("Outro usuário enviou '%s' ao mesmo tempo. Sua versão foi preservada como '%s' em uma branch de conflito.", task.relPath, filepath.Base(conflictPath)),
							})
						}
					} else {
						xferMu.Lock()
						hadErrors++
						lastErr = err.Error()
						xferMu.Unlock()
					}
					return
				}
				xferMu.Lock()
				cycleChanges = append(cycleChanges, config.CommitFileChange{
					RelativePath: task.relPath,
					Action:       task.action,
					RemoteFileID: task.existingID,
					SizeBytes:    task.loc.Size,
				})
				xferMu.Unlock()
			}(ut)
		}

		xferWG.Wait()
	}

	// Registra commits automáticos (estilo Git/GitHub) na branch ativa e em branch de conflito se houve divergência
	if len(conflictChanges) > 0 {
		conflictBranch := fmt.Sprintf("conflict/%s-%s", deviceTag, time.Now().Format("20060102"))
		cMsg := fmt.Sprintf("Conflito preservado (%d arquivo(s)) em %s", len(conflictChanges), deviceTag)
		_, _ = s.recordCommit(ctx, driveAPI, folder, settings, account, conflictBranch, cMsg, conflictChanges, true)
	}
	if len(cycleChanges) > 0 {
		msg := fmt.Sprintf("Sync automático (%d alteração(ões))", len(cycleChanges))
		if len(cycleChanges) == 1 {
			msg = fmt.Sprintf("Sync %s: %s", cycleChanges[0].Action, cycleChanges[0].RelativePath)
		}
		_, _ = s.recordCommit(ctx, driveAPI, folder, settings, account, activeBranch, msg, cycleChanges, false)
	}

	syncedCnt, keptCnt, _ := s.store.CountSyncedStats(folder.ID)
	finalStatus := "ok"
	finalMsg := "Tudo sincronizado"
	if hadErrors > 0 {
		finalStatus = "error"
		finalMsg = fmt.Sprintf("Concluído com %d erro(s): %s", hadErrors, lastErr)
	} else if blocked4gb > 0 {
		finalStatus = "warning"
		finalMsg = fmt.Sprintf("Sincronizado (%d arquivo(s) acima de 4 GB bloqueado(s))", blocked4gb)
	} else if reconciledCount > 0 {
		finalMsg = fmt.Sprintf("Tudo sincronizado (%d arquivo(s) já existente(s) aproveitado(s))", reconciledCount)
	}

	s.setRuntime(config.FolderRuntimeState{
		FolderID:           folder.ID,
		Status:             finalStatus,
		Message:            finalMsg,
		LastSyncAt:         time.Now().Format(time.RFC3339),
		Blocked4GBCount:    blocked4gb,
		IgnoredSenderCount: ignoredSenders,
		KeptLocalCount:     keptCnt,
		SyncedFilesCount:   syncedCnt,
	})
	_ = s.presence.SyncFolderDevices(ctx, folder, settings, account, finalStatus)
	legacy.WriteWaybarStatus(settings.EnableWaybarBridge, mapLegacyStatus(finalStatus), hadErrors, finalMsg, folder.LocalPath, folder.RemoteFolderName)
	return nil
}

func (s *Syncer) downloadEntry(ctx context.Context, driveAPI drive.API, folder config.SyncFolderConfig, rem drive.RemoteEntry) error {
	dest, err := safeLocalPath(folder.LocalPath, rem.RelativePath)
	if err != nil {
		return err
	}
	authorLabel := config.FirstNonEmpty(rem.AuthorName, rem.AuthorEmail, "Google Drive")
	s.setRuntime(config.FolderRuntimeState{
		FolderID:      folder.ID,
		Status:        "syncing",
		Message:       fmt.Sprintf("Baixando %s", rem.Name),
		CurrentFile:   rem.RelativePath,
		CurrentAction: "download",
		CurrentAuthor: authorLabel,
		BytesTotal:    rem.Size,
	})

	md5Hex, err := driveAPI.DownloadFile(ctx, rem.ID, dest, rem.Size, func(done, total int64) {
		pct := 0.0
		if total > 0 {
			pct = float64(done) * 100.0 / float64(total)
		}
		s.setRuntime(config.FolderRuntimeState{
			FolderID:         folder.ID,
			Status:           "syncing",
			Message:          fmt.Sprintf("Baixando %s", rem.Name),
			CurrentFile:      rem.RelativePath,
			CurrentAction:    "download",
			CurrentAuthor:    authorLabel,
			ProgressPercent:  pct,
			BytesTransferred: done,
			BytesTotal:       total,
		})
	})
	if err != nil {
		return err
	}
	if rem.MD5 != "" && md5Hex != "" && !strings.EqualFold(rem.MD5, md5Hex) {
		_ = os.Remove(dest)
		_ = s.store.AddActivity(config.ActivityEvent{
			FolderID:     folder.ID,
			FolderName:   folder.Name,
			Kind:         "error",
			Level:        "error",
			RelativePath: rem.RelativePath,
			Message:      fmt.Sprintf("Integridade MD5 falhou ao baixar '%s' (esperado %s, obtido %s).", rem.RelativePath, rem.MD5, md5Hex),
		})
		return fmt.Errorf("integridade MD5 falhou para %s (esperado %s, obtido %s)", rem.RelativePath, rem.MD5, md5Hex)
	}

	info, err := os.Stat(dest)
	if err != nil {
		return err
	}
	rMD5 := rem.MD5
	if rMD5 == "" {
		rMD5 = md5Hex
	}
	err = s.store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:      folder.ID,
		RelativePath:  rem.RelativePath,
		RemoteFileID:  rem.ID,
		RemoteMD5:     rMD5,
		RemoteModTime: rem.ModTime.Format(time.RFC3339Nano),
		LocalSize:     info.Size(),
		LocalMtimeNs:  info.ModTime().UnixNano(),
		LocalMD5:      md5Hex,
		AuthorEmail:   rem.AuthorEmail,
		AuthorName:    rem.AuthorName,
		Origin:        "remote",
	})
	if err != nil {
		return err
	}

	fromLabel := rem.AuthorName
	if fromLabel == "" {
		fromLabel = rem.AuthorEmail
	}
	msg := fmt.Sprintf("Baixado '%s'", rem.RelativePath)
	if fromLabel != "" {
		msg = fmt.Sprintf("Baixado '%s' (enviado por %s)", rem.RelativePath, fromLabel)
	}
	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:      folder.ID,
		FolderName:    folder.Name,
		Kind:          "download",
		Level:         "success",
		Message:       msg,
		RelativePath:  rem.RelativePath,
		AuthorEmail:   rem.AuthorEmail,
		FileSizeBytes: info.Size(),
	})
	return nil
}

func (s *Syncer) uploadEntry(
	ctx context.Context,
	driveAPI drive.API,
	folder config.SyncFolderConfig,
	settings config.AppSettings,
	account config.AccountInfo,
	loc localFile,
	existingID string,
	maxBytes int64,
) error {
	parentDir := path.Dir(loc.RelPath)
	parentID := folder.RemoteFolderID
	if parentDir != "." && parentDir != "" {
		ensuredID, err := driveAPI.EnsurePath(ctx, folder.RemoteFolderID, parentDir)
		if err != nil {
			return err
		}
		parentID = ensuredID
	}

	baseName := path.Base(loc.RelPath)
	authorLabel := config.FirstNonEmpty(account.DisplayName, account.Email, settings.DeviceName)
	s.setRuntime(config.FolderRuntimeState{
		FolderID:      folder.ID,
		Status:        "syncing",
		Message:       fmt.Sprintf("Enviando %s", baseName),
		CurrentFile:   loc.RelPath,
		CurrentAction: "upload",
		CurrentAuthor: authorLabel,
		BytesTotal:    loc.Size,
	})

	preInfo, statErr := os.Stat(loc.AbsPath)
	if statErr != nil {
		return statErr
	}
	locHash, hashErr := fileMD5(loc.AbsPath)
	if hashErr != nil {
		return hashErr
	}
	upEntry, err := driveAPI.UploadFile(
		ctx,
		loc.AbsPath,
		baseName,
		parentID,
		existingID,
		account.Email,
		account.DisplayName,
		settings.DeviceID,
		maxBytes,
		func(done, total int64) {
			pct := 0.0
			if total > 0 {
				pct = float64(done) * 100.0 / float64(total)
			}
			s.setRuntime(config.FolderRuntimeState{
				FolderID:         folder.ID,
				Status:           "syncing",
				Message:          fmt.Sprintf("Enviando %s", baseName),
				CurrentFile:      loc.RelPath,
				CurrentAction:    "upload",
				CurrentAuthor:    authorLabel,
				ProgressPercent:  pct,
				BytesTransferred: done,
				BytesTotal:       total,
			})
		},
	)
	if err != nil {
		return err
	}

	rMD5 := upEntry.MD5
	if rMD5 == "" {
		rMD5 = locHash
	}
	_ = s.store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:      folder.ID,
		RelativePath:  loc.RelPath,
		RemoteFileID:  upEntry.ID,
		RemoteMD5:     rMD5,
		RemoteModTime: upEntry.ModTime.Format(time.RFC3339Nano),
		LocalSize:     preInfo.Size(),
		LocalMtimeNs:  preInfo.ModTime().UnixNano(),
		LocalMD5:      locHash,
		AuthorEmail:   account.Email,
		AuthorName:    account.DisplayName,
		Origin:        "local",
	})
	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:      folder.ID,
		FolderName:    folder.Name,
		Kind:          "upload",
		Level:         "success",
		Message:       fmt.Sprintf("Enviado '%s'", loc.RelPath),
		RelativePath:  loc.RelPath,
		AuthorEmail:   account.Email,
		FileSizeBytes: loc.Size,
	})
	return nil
}

func (s *Syncer) recordBlocked4GB(folder config.SyncFolderConfig, loc localFile) {
	limitLabel := "4 GB"
	if folder.AllowLargeFiles {
		limitLabel = "32 GB"
	}
	detail := fmt.Sprintf("Arquivo excede o limite de %s por upload.", limitLabel)
	_ = s.store.AddBlockedFile(config.BlockedFileEntry{
		FolderID:      folder.ID,
		FolderName:    folder.Name,
		RelativePath:  loc.RelPath,
		LocalPath:     loc.AbsPath,
		FileSizeBytes: loc.Size,
		Reason:        "exceeds_4gb",
		Detail:        detail,
	})
	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:      folder.ID,
		FolderName:    folder.Name,
		Kind:          "blocked_4gb",
		Level:         "warning",
		Message:       fmt.Sprintf("Upload bloqueado (> %s): '%s'", limitLabel, loc.RelPath),
		RelativePath:  loc.RelPath,
		FileSizeBytes: loc.Size,
	})
}

func (s *Syncer) recordBlockedSender(folder config.SyncFolderConfig, relPath string, rem drive.RemoteEntry) {
	who := rem.AuthorEmail
	if who == "" {
		who = "remetente desconhecido"
	}
	_ = s.store.AddBlockedFile(config.BlockedFileEntry{
		FolderID:      folder.ID,
		FolderName:    folder.Name,
		RelativePath:  relPath,
		FileSizeBytes: rem.Size,
		AuthorEmail:   rem.AuthorEmail,
		AuthorName:    rem.AuthorName,
		Reason:        "sender_blocked",
		Detail:        fmt.Sprintf("Ignorado porque '%s' não está autorizado a enviar para este dispositivo.", who),
	})
}

func (s *Syncer) recordError(folder config.SyncFolderConfig, msg string, settings config.AppSettings) {
	s.setRuntime(config.FolderRuntimeState{
		FolderID: folder.ID,
		Status:   "error",
		Message:  msg,
	})
	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:   folder.ID,
		FolderName: folder.Name,
		Kind:       "sync_error",
		Level:      "error",
		Message:    msg,
	})
	legacy.WriteWaybarStatus(settings.EnableWaybarBridge, "error", 1, msg, folder.LocalPath, folder.RemoteFolderName)
}

func (s *Syncer) recordWarning(folder config.SyncFolderConfig, msg string, settings config.AppSettings, blocked4gb, ignoredSenders int) {
	syncedCnt, keptCnt, _ := s.store.CountSyncedStats(folder.ID)
	s.setRuntime(config.FolderRuntimeState{
		FolderID:           folder.ID,
		Status:             "warning",
		Message:            msg,
		LastSyncAt:         time.Now().Format(time.RFC3339),
		Blocked4GBCount:    blocked4gb,
		IgnoredSenderCount: ignoredSenders,
		KeptLocalCount:     keptCnt,
		SyncedFilesCount:   syncedCnt,
	})
	legacy.WriteWaybarStatus(settings.EnableWaybarBridge, "aborted", 1, msg, folder.LocalPath, folder.RemoteFolderName)
}

func (s *Syncer) ResendKeptFile(ctx context.Context, folderID, relPath string) error {
	if err := s.store.DeleteSyncedFile(folderID, relPath); err != nil {
		return err
	}
	return s.SyncFolder(ctx, folderID)
}

func safeLocalPath(rootLocal, relPath string) (string, error) {
	if !config.IsSafeRelativePath(relPath) {
		return "", fmt.Errorf("caminho remoto inseguro bloqueado: %q", relPath)
	}
	rootAbs, err := filepath.Abs(rootLocal)
	if err != nil {
		return "", err
	}
	destAbs, err := filepath.Abs(filepath.Join(rootAbs, filepath.FromSlash(relPath)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, destAbs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("tentativa de gravação fora da pasta sincronizada bloqueada: %q", relPath)
	}
	return destAbs, nil
}

func moveToQuarantine(rootLocal, relPath, absPath string) error {
	if !config.IsSafeRelativePath(relPath) {
		return fmt.Errorf("caminho inseguro para quarentena: %q", relPath)
	}
	dateDir := time.Now().Format("2006-01-02")
	qTarget := filepath.Join(rootLocal, config.QuarantineDirName, dateDir, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(qTarget), 0o755); err != nil {
		return err
	}
	return os.Rename(absPath, qTarget)
}

func nextConflictPath(absPath string, deviceTag string) (string, error) {
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	ts := time.Now().Format("20060102-150405")
	tagPart := ""
	if deviceTag != "" {
		tagPart = deviceTag + "-"
	}
	for i := 1; i < 100; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s.conflict-%s%s-%d%s", stem, tagPart, ts, i, ext))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
	}
	return "", errors.New("não foi possível gerar nome de conflito")
}

func preserveConflictCopy(absPath string, deviceTag string) (string, error) {
	dst, err := nextConflictPath(absPath, deviceTag)
	if err != nil {
		return "", err
	}
	if err := os.Rename(absPath, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func parseTime(raw string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, raw)
	return t
}

func mapLegacyStatus(st string) string {
	switch st {
	case "ok", "warning":
		return "ok"
	case "syncing":
		return "syncing"
	default:
		return "error"
	}
}

// cleanSelfNestedDuplicates remove cópias duplicadas do tipo "<NomeDaPasta>/arquivo"
// quando o arquivo já existe na raiz local ou remota, evitando duplicação 2x/3x em cascata.
func cleanSelfNestedDuplicates(folder config.SyncFolderConfig, localMap map[string]localFile, remoteMap map[string]drive.RemoteEntry) {
	candSet := make(map[string]struct{}, 3)
	for _, raw := range []string{folder.Name, folder.RemoteFolderName, filepath.Base(filepath.Clean(folder.LocalPath))} {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if clean != "" && clean != "." && clean != string(filepath.Separator) {
			candSet[clean] = struct{}{}
		}
	}
	if len(candSet) == 0 {
		return
	}

	remoteByLower := make(map[string]drive.RemoteEntry, len(remoteMap))
	for k, v := range remoteMap {
		remoteByLower[strings.ToLower(k)] = v
	}
	localByLower := make(map[string]localFile, len(localMap))
	for k, v := range localMap {
		localByLower[strings.ToLower(k)] = v
	}

	keys := make([]string, 0, len(localMap))
	for k := range localMap {
		keys = append(keys, k)
	}

	for _, nestedRel := range keys {
		nestedLoc, exists := localMap[nestedRel]
		if !exists {
			continue
		}
		if _, existsRemote := remoteMap[nestedRel]; existsRemote {
			continue
		}
		if _, existsRemoteFold := remoteByLower[strings.ToLower(nestedRel)]; existsRemoteFold {
			continue
		}

		trimmed := nestedRel
		stripped := false
		for {
			parts := strings.SplitN(trimmed, "/", 2)
			if len(parts) < 2 {
				break
			}
			if _, match := candSet[strings.ToLower(parts[0])]; !match {
				break
			}
			trimmed = parts[1]
			stripped = true
		}
		if !stripped || trimmed == "" {
			continue
		}

		rootLoc, hasRootLocal := localMap[trimmed]
		if !hasRootLocal {
			rootLoc, hasRootLocal = localByLower[strings.ToLower(trimmed)]
		}
		if hasRootLocal && rootLoc.AbsPath != nestedLoc.AbsPath && rootLoc.Size == nestedLoc.Size {
			hRoot, err1 := fileMD5(rootLoc.AbsPath)
			hNested, err2 := fileMD5(nestedLoc.AbsPath)
			if err1 == nil && err2 == nil && strings.EqualFold(hRoot, hNested) {
				oldDir := filepath.Dir(nestedLoc.AbsPath)
				if os.Remove(nestedLoc.AbsPath) == nil {
					pruneEmptyParentDirs(oldDir, folder.LocalPath)
					delete(localMap, nestedRel)
				}
			}
			continue
		}

		if !hasRootLocal {
			rootRem, hasRootRemote := remoteMap[trimmed]
			if !hasRootRemote {
				rootRem, hasRootRemote = remoteByLower[strings.ToLower(trimmed)]
			}
			if hasRootRemote && rootRem.Size == nestedLoc.Size {
				matches := rootRem.MD5 == ""
				if !matches {
					if hNested, err := fileMD5(nestedLoc.AbsPath); err == nil {
						matches = strings.EqualFold(hNested, rootRem.MD5)
					}
				}
				if matches {
					destAbs := filepath.Join(folder.LocalPath, filepath.FromSlash(rootRem.RelativePath))
					if os.MkdirAll(filepath.Dir(destAbs), 0o755) == nil && os.Rename(nestedLoc.AbsPath, destAbs) == nil {
						oldDir := filepath.Dir(nestedLoc.AbsPath)
						pruneEmptyParentDirs(oldDir, folder.LocalPath)
						delete(localMap, nestedRel)
						nestedLoc.AbsPath = destAbs
						nestedLoc.RelPath = rootRem.RelativePath
						localMap[rootRem.RelativePath] = nestedLoc
						localByLower[strings.ToLower(rootRem.RelativePath)] = nestedLoc
					}
				}
			}
		}
	}
}

func pruneEmptyParentDirs(dir string, stopRoot string) {
	cleanRoot := filepath.Clean(stopRoot)
	curr := filepath.Clean(dir)
	for curr != cleanRoot && strings.HasPrefix(curr, cleanRoot+string(filepath.Separator)) {
		entries, err := os.ReadDir(curr)
		if err != nil || len(entries) > 0 {
			break
		}
		if os.Remove(curr) != nil {
			break
		}
		curr = filepath.Dir(curr)
	}
}

// reconcileLocalCaseKeys alinha chaves locais que diferem apenas por maiúsculas/minúsculas das chaves no Drive.
func reconcileLocalCaseKeys(localMap map[string]localFile, remoteMap map[string]drive.RemoteEntry) {
	localByLower := make(map[string]string, len(localMap))
	for k := range localMap {
		lower := strings.ToLower(k)
		if _, exists := localByLower[lower]; !exists {
			localByLower[lower] = k
		}
	}
	for remRel := range remoteMap {
		if _, exact := localMap[remRel]; exact {
			continue
		}
		locKey, ok := localByLower[strings.ToLower(remRel)]
		if !ok || locKey == remRel {
			continue
		}
		if _, remoteOwnsLoc := remoteMap[locKey]; remoteOwnsLoc {
			continue
		}
		locVal, stillThere := localMap[locKey]
		if !stillThere {
			continue
		}
		locVal.RelPath = remRel
		localMap[remRel] = locVal
		delete(localMap, locKey)
		delete(localByLower, strings.ToLower(remRel))
	}
}

func (s *Syncer) preserveRemoteConflictCopy(
	ctx context.Context,
	driveAPI drive.API,
	folder config.SyncFolderConfig,
	rem drive.RemoteEntry,
	relPath string,
	absPath string,
	deviceTag string,
) (config.CommitFileChange, error) {
	conflictPath, cErr := nextConflictPath(absPath, deviceTag)
	if cErr != nil {
		_ = s.store.AddActivity(config.ActivityEvent{
			FolderID:     folder.ID,
			FolderName:   folder.Name,
			Kind:         "conflict",
			Level:        "error",
			RelativePath: relPath,
			Message:      fmt.Sprintf("Conflito em '%s': falha ao preparar cópia remota (%v). Sobrescrita abortada.", relPath, cErr),
		})
		return config.CommitFileChange{}, cErr
	}
	md5Hex, dErr := driveAPI.DownloadFile(ctx, rem.ID, conflictPath, rem.Size, nil)
	if dErr != nil {
		_ = os.Remove(conflictPath)
		_ = s.store.AddActivity(config.ActivityEvent{
			FolderID:     folder.ID,
			FolderName:   folder.Name,
			Kind:         "conflict",
			Level:        "error",
			RelativePath: relPath,
			Message:      fmt.Sprintf("Conflito em '%s': falha ao baixar cópia remota (%v). Sobrescrita remota abortada para preservar dados.", relPath, dErr),
		})
		return config.CommitFileChange{}, dErr
	}
	if rem.MD5 != "" && md5Hex != "" && !strings.EqualFold(rem.MD5, md5Hex) {
		_ = os.Remove(conflictPath)
		err := fmt.Errorf("integridade MD5 falhou na cópia de conflito %s (esperado %s, obtido %s)", relPath, rem.MD5, md5Hex)
		_ = s.store.AddActivity(config.ActivityEvent{
			FolderID:     folder.ID,
			FolderName:   folder.Name,
			Kind:         "conflict",
			Level:        "error",
			RelativePath: relPath,
			Message:      err.Error(),
		})
		return config.CommitFileChange{}, err
	}
	conflictRel, _ := filepath.Rel(folder.LocalPath, conflictPath)
	return config.CommitFileChange{
		RelativePath: relPath,
		Action:       "conflict",
		RemoteFileID: rem.ID,
		MD5:          rem.MD5,
		SizeBytes:    rem.Size,
		ConflictCopy: filepath.ToSlash(conflictRel),
	}, nil
}

func restoreConflictCopyOnFailure(conflictPath, origAbsPath string) {
	if conflictPath == "" || origAbsPath == "" {
		return
	}
	if _, err := os.Stat(origAbsPath); !os.IsNotExist(err) {
		return
	}
	if _, err := os.Stat(conflictPath); err == nil {
		_ = os.Rename(conflictPath, origAbsPath)
	}
}
