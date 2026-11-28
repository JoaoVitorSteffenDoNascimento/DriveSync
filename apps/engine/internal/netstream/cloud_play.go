package netstream

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
)

// EnsureCloudMount garante um ponto de montagem FUSE somente leitura em segundo plano
// apontando para o WebDAV local do DriveSync (sem exigir configuração manual do usuário).
func (s *Server) EnsureCloudMount(ctx context.Context, expectedFolderID string) (string, error) {
	st := s.Status()
	if !st.Running {
		return "", errors.New("servidor de streaming não está ativo")
	}

	s.mountMu.Lock()
	defer s.mountMu.Unlock()

	mountDir := filepath.Join(s.dataDir, "cloud-drive")
	// Se já existe um mount ativo na mesma porta e respondendo, reaproveita imediatamente
	if s.mountCmd != nil && s.mountPort == st.Port && s.mountDir == mountDir {
		if s.mountCmd.ProcessState == nil && isCloudMountAlive(mountDir, expectedFolderID) {
			return mountDir, nil
		}
		s.unmountCloudDriveLocked()
	}

	rcloneBin, err := exec.LookPath("rclone")
	if err != nil {
		return "", fmt.Errorf("rclone não encontrado para montagem FUSE: %w", err)
	}
	if runtime.GOOS == "linux" {
		if _, fErr := os.Stat("/dev/fuse"); fErr != nil {
			return "", fmt.Errorf("/dev/fuse indisponível: %w", fErr)
		}
	}

	// Limpa eventual montagem anterior órfã no mesmo diretório
	forceUnmountPath(mountDir)
	if err := os.MkdirAll(mountDir, 0o700); err != nil {
		return "", fmt.Errorf("falha ao criar diretório de montagem virtual: %w", err)
	}

	vfsCacheDir := filepath.Join(s.dataDir, "rclone-vfs-cache")
	_ = os.MkdirAll(vfsCacheDir, 0o700)

	args := []string{
		"mount",
		":webdav:",
		mountDir,
		"--webdav-url", st.WebDAVURL,
		"--webdav-vendor", "other",
		"--read-only",
		"--vfs-cache-mode", "full",
		"--cache-dir", vfsCacheDir,
		"--vfs-cache-max-size", "512M",
		"--vfs-cache-max-age", "1h",
		"--vfs-read-chunk-size", "1M",
		"--vfs-read-chunk-size-limit", "16M",
		"--buffer-size", "16M",
		"--dir-cache-time", "30s",
		"--poll-interval", "0",
	}
	s.mu.RLock()
	pin := s.pin
	s.mu.RUnlock()
	if pin != "" {
		args = append(args, "--header", "X-DriveSync-Pin: "+pin)
	}

	cmd := exec.Command(rcloneBin, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("falha ao iniciar disco virtual em nuvem: %w", err)
	}

	s.mountCmd = cmd
	s.mountDir = mountDir
	s.mountPort = st.Port
	go func(c *exec.Cmd) {
		_ = c.Wait()
	}(cmd)

	// Aguarda até 6s pelo ponto de montagem FUSE ficar pronto (normalmente ~150-350 ms)
	waitDeadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(waitDeadline) {
		if ctx.Err() != nil {
			s.unmountCloudDriveLocked()
			return "", ctx.Err()
		}
		if isCloudMountAlive(mountDir, expectedFolderID) {
			return mountDir, nil
		}
		time.Sleep(120 * time.Millisecond)
	}

	s.unmountCloudDriveLocked()
	return "", errors.New("tempo esgotado ao montar disco virtual da nuvem")
}

func isCloudMountAlive(mountDir, expectedFolderID string) bool {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/mounts"); err == nil {
			if !strings.Contains(string(raw), mountDir) {
				return false
			}
		}
	}
	if expectedFolderID != "" {
		if st, err := os.Stat(filepath.Join(mountDir, expectedFolderID)); err == nil && st.IsDir() {
			return true
		}
		return false
	}
	entries, err := os.ReadDir(mountDir)
	return err == nil && len(entries) > 0
}

func forceUnmountPath(mountDir string) {
	if mountDir == "" {
		return
	}
	switch runtime.GOOS {
	case "linux":
		if p, err := exec.LookPath("fusermount3"); err == nil {
			_ = exec.Command(p, "-uz", mountDir).Run()
		} else if p, err := exec.LookPath("fusermount"); err == nil {
			_ = exec.Command(p, "-uz", mountDir).Run()
		}
	case "darwin":
		if p, err := exec.LookPath("umount"); err == nil {
			_ = exec.Command(p, "-f", mountDir).Run()
		}
	}
}

func (s *Server) unmountCloudDriveLocked() {
	dir := s.mountDir
	cmd := s.mountCmd
	s.mountCmd = nil
	s.mountPort = 0
	s.mountDir = ""

	if dir != "" {
		forceUnmountPath(dir)
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (s *Server) unmountCloudDrive() {
	s.mountMu.Lock()
	defer s.mountMu.Unlock()
	s.unmountCloudDriveLocked()
}

// prepareWritableCloudGameWorkdir cria um diretório de trabalho gravável leve para jogos de PC (.exe)
// rodando a partir do disco virtual FUSE somente-leitura:
// - Arquivos pesados (.exe, .dll, .pak, pastas de assets) viram symlinks apontando para o FUSE (0 bytes copiados).
// - Arquivos pequenos de configuração na raiz (.ini, .cfg, .json, .xml <= 256 KiB) são copiados na 1ª execução
//   para que o jogo possa salvar opções/resolução sem erro EROFS.
// - Saves criados pelo jogo (ex.: save0.sav) permanecem preservados localmente nesse diretório gravável.
func (s *Server) prepareWritableCloudGameWorkdir(folderID, relPath, cloudExePath string) (string, error) {
	if runtime.GOOS == "windows" {
		return cloudExePath, nil
	}
	cloudGameDir := filepath.Dir(cloudExePath)
	entries, err := os.ReadDir(cloudGameDir)
	if err != nil {
		return "", err
	}

	key := folderID + "|" + path.Dir(relPath)
	sum := sha256.Sum256([]byte(key))
	workDir := filepath.Join(s.dataDir, "cloud-work", hex.EncodeToString(sum[:8]))
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return "", err
	}

	for _, ent := range entries {
		name := ent.Name()
		src := filepath.Join(cloudGameDir, name)
		dst := filepath.Join(workDir, name)

		// Se já existe um arquivo regular ou diretório local (ex.: config editada ou save), preserva intacto.
		if linfo, lErr := os.Lstat(dst); lErr == nil {
			if linfo.Mode()&os.ModeSymlink == 0 {
				continue
			}
			// Atualiza symlink apenas se o destino mudou (ex.: mudança de porta/mountDir)
			if curTarget, rErr := os.Readlink(dst); rErr == nil && curTarget == src {
				continue
			}
			_ = os.Remove(dst)
		}

		if !ent.IsDir() && isSmallWritableGameConfig(name) {
			if info, iErr := ent.Info(); iErr == nil && info.Size() > 0 && info.Size() <= 256*1024 {
				if data, rErr := os.ReadFile(src); rErr == nil {
					if wErr := os.WriteFile(dst, data, 0o600); wErr == nil {
						continue
					}
				}
			}
		}

		if err := os.Symlink(src, dst); err != nil {
			return "", err
		}
	}

	workExe := filepath.Join(workDir, filepath.Base(cloudExePath))
	if _, err := os.Stat(workExe); err != nil {
		return "", err
	}
	return workExe, nil
}

func isSmallWritableGameConfig(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ini", ".cfg", ".conf", ".json", ".xml":
		return true
	default:
		return false
	}
}

// materializeCloudEphemeral é o fallback automático caso FUSE/rclone não esteja disponível:
// lê o arquivo sob demanda pela rota /cloud/ (com cache L1/L2) para um diretório temporário fora da pasta do usuário.
func (s *Server) materializeCloudEphemeral(ctx context.Context, folderID, fileID, fileName string) (string, error) {
	st := s.Status()
	if !st.Running {
		return "", errors.New("servidor de streaming não está ativo")
	}
	ephDir := filepath.Join(s.dataDir, "stream-cache", "ephemeral")
	if err := os.MkdirAll(ephDir, 0o700); err != nil {
		return "", err
	}
	safeName := strings.ReplaceAll(path.Base(fileName), string(os.PathSeparator), "_")
	if safeName == "" || safeName == "." || safeName == ".." {
		safeName = "game.bin"
	}
	safeID := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, fileID)
	destPath := filepath.Join(ephDir, safeID+"-"+safeName)

	// Reaproveita se já estiver materializado no cache efêmero com tamanho esperado
	if info, err := os.Stat(destPath); err == nil && info.Size() > 0 {
		return destPath, nil
	}

	cloudURL := fmt.Sprintf("%s/cloud/%s/%s/%s", st.BaseURL, url.PathEscape(folderID), url.PathEscape(fileID), url.PathEscape(safeName))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cloudURL, nil)
	if err != nil {
		return "", err
	}
	s.mu.RLock()
	pin := s.pin
	s.mu.RUnlock()
	if pin != "" {
		req.Header.Set("X-DriveSync-Pin", pin)
	}

	cli := &http.Client{Timeout: 5 * time.Minute}
	resp, err := cli.Do(req)
	if err != nil {
		return "", fmt.Errorf("falha ao baixar stream da nuvem: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return "", fmt.Errorf("nuvem retornou HTTP %d", resp.StatusCode)
	}

	tmpPath := destPath + ".part"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return destPath, nil
}

// PlayItem executa qualquer jogo ou mídia da biblioteca em 1 clique:
// auto-inicia o streaming, escolhe o emulador certo, monta o disco virtual da nuvem se for 100% nuvem
// e configura os saves do jogador ativo automaticamente.
func (s *Server) PlayItem(ctx context.Context, in config.StreamPlayInput, defaultSaveDir string) (config.StreamPlayResult, error) {
	folderID := strings.TrimSpace(in.FolderID)
	relPath := strings.Trim(path.Clean("/"+filepath.ToSlash(strings.TrimSpace(in.RelativePath))), "/")
	if folderID == "" || relPath == "" {
		return config.StreamPlayResult{}, errors.New("informe folderId e relativePath do jogo")
	}

	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.StreamPlayResult{}, errors.New("pasta não encontrada")
	}

	// Garante que o servidor de streaming está rodando automaticamente (zero configuração)
	st := s.Status()
	if !st.Running {
		settings, _ := s.store.GetSettings()
		port := settings.StreamPort
		if port <= 0 {
			port = DefaultStreamPort
		}
		st, err = s.Start(port, settings.StreamBindLAN, settings.StreamPin, settings.StreamCacheMaxMB)
		if err != nil {
			// Fallback para porta efêmera se a porta padrão estiver ocupada
			st, err = s.Start(0, settings.StreamBindLAN, settings.StreamPin, settings.StreamCacheMaxMB)
			if err != nil {
				return config.StreamPlayResult{}, err
			}
		}
	}

	localPath, rErr := resolveSafeLocalFile(folder.LocalPath, relPath)
	if rErr != nil {
		return config.StreamPlayResult{}, rErr
	}
	localExists := false
	if info, stErr := os.Stat(localPath); stErr == nil && !info.IsDir() {
		localExists = true
	}

	synced, _ := s.store.GetSyncedFiles(folder.ID)
	rec, hasCloudRec := synced[relPath]
	cloudAvailable := hasCloudRec && rec.RemoteFileID != "" && !rec.DeletedOnRemote

	if !localExists && !cloudAvailable {
		return config.StreamPlayResult{}, errors.New("arquivo não encontrado nem no disco local nem no Google Drive")
	}

	fileName := path.Base(relPath)
	ext := strings.ToLower(filepath.Ext(fileName))
	emus := DetectEmulators(st.BaseURL, st.WebDAVURL)

	var chosen config.EmulatorInfo
	if reqID := strings.ToLower(strings.TrimSpace(in.EmulatorID)); reqID != "" {
		found := false
		for _, e := range emus {
			if strings.EqualFold(e.ID, reqID) {
				chosen = e
				found = true
				break
			}
		}
		if !found {
			return config.StreamPlayResult{}, fmt.Errorf("emulador/player %q não suportado", in.EmulatorID)
		}
	} else {
		chosen, err = SelectBestEmulatorForPath(relPath, ext, emus)
		if err != nil {
			return config.StreamPlayResult{}, err
		}
	}

	useCloud := !localExists || (in.PreferCloud && cloudAvailable)
	var target string
	var mode string

	if chosen.Category == "player" {
		if useCloud && cloudAvailable {
			target = fmt.Sprintf("%s/cloud/%s/%s/%s", st.BaseURL, url.PathEscape(folder.ID), url.PathEscape(rec.RemoteFileID), url.PathEscape(fileName))
			mode = "cloud_http"
		} else {
			target = fmt.Sprintf("%s/files/%s%s", st.BaseURL, url.PathEscape(folder.ID), escapeDAVPath(relPath))
			mode = "local"
		}
	} else {
		if useCloud {
			if !cloudAvailable {
				return config.StreamPlayResult{}, errors.New("este arquivo ainda não foi sincronizado com o Google Drive")
			}
			// Ryujinx abre homebrews .nro/.nso com FileAccess.ReadWrite (O_RDWR em ProcessLoader.LoadNxo),
			// o que falha com EROFS em montagens FUSE --read-only; para esses arquivos pequenos usamos o cache efêmero gravável.
			preferEphemeralRW := chosen.ID == "ryujinx" && (ext == ".nro" || ext == ".nso")

			// Tenta 1º o disco virtual FUSE somente-leitura via WebDAV (streaming real por blocos sem ocupar espaço na pasta!)
			if !preferEphemeralRW {
				if mountDir, mErr := s.EnsureCloudMount(ctx, folder.ID); mErr == nil {
					candidate := filepath.Join(mountDir, folder.ID, filepath.FromSlash(relPath))
					if info, stErr := os.Stat(candidate); stErr == nil && !info.IsDir() {
						target = candidate
						mode = "cloud_fuse"
						// Jogos de PC (.exe via Wine) costumam gravar saves e .ini na própria pasta do executável.
						// Cria um overlay leve via symlinks (0 bytes de assets copiados) para permitir gravação local
						// enquanto todos os arquivos pesados continuam sendo lidos 100% da nuvem pelo FUSE.
						if chosen.ID == "wine" {
							if workExe, wErr := s.prepareWritableCloudGameWorkdir(folder.ID, relPath, candidate); wErr == nil && workExe != "" {
								target = workExe
							}
						}
					}
				}
			}
			// Fallback automático se FUSE/rclone não estiver disponível no sistema
			if target == "" {
				ephPath, eErr := s.materializeCloudEphemeral(ctx, folder.ID, rec.RemoteFileID, fileName)
				if eErr != nil {
					return config.StreamPlayResult{}, fmt.Errorf("não foi possível preparar o streaming 100%% nuvem: %w", eErr)
				}
				target = ephPath
				mode = "cloud_stream_cache"
			}
		} else {
			target = localPath
			mode = "local"
		}
	}

	if !in.DryRun {
		if err := LaunchEmulatorWithSaveDir(chosen.ID, target, defaultSaveDir); err != nil {
			return config.StreamPlayResult{}, err
		}
	}

	msg := fmt.Sprintf("%s aberto com %s (pasta %s)", chosen.Name, fileName, folder.Name)
	switch mode {
	case "cloud_fuse":
		msg = fmt.Sprintf("%s aberto 100%% na nuvem (disco virtual WebDAV/FUSE) — %s da pasta %s", chosen.Name, fileName, folder.Name)
	case "cloud_http":
		msg = fmt.Sprintf("%s reproduzindo 100%% da nuvem (HTTP Range) — %s da pasta %s", chosen.Name, fileName, folder.Name)
	case "cloud_stream_cache":
		msg = fmt.Sprintf("%s aberto via cache efêmero da nuvem — %s da pasta %s", chosen.Name, fileName, folder.Name)
	}

	return config.StreamPlayResult{
		Launched:     true,
		Mode:         mode,
		CloudOnly:    !localExists,
		EmulatorID:   chosen.ID,
		EmulatorName: chosen.Name,
		FolderID:     folder.ID,
		FolderName:   folder.Name,
		FileName:     fileName,
		Target:       target,
		SaveDir:      defaultSaveDir,
		Message:      msg,
	}, nil
}

// SetFileCloudOnly remove apenas a cópia local de um arquivo já salvo no Google Drive,
// marcando-o como "100% na nuvem" para rodar sob demanda sem ocupar espaço na pasta sincronizada.
func (s *Server) SetFileCloudOnly(folderID, relativePath string) (config.StreamCloudOnlyResult, error) {
	folderID = strings.TrimSpace(folderID)
	relPath := strings.Trim(path.Clean("/"+filepath.ToSlash(strings.TrimSpace(relativePath))), "/")
	if folderID == "" || relPath == "" {
		return config.StreamCloudOnlyResult{}, errors.New("informe folderId e relativePath")
	}

	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.StreamCloudOnlyResult{}, errors.New("pasta não encontrada")
	}

	synced, err := s.store.GetSyncedFiles(folder.ID)
	if err != nil {
		return config.StreamCloudOnlyResult{}, err
	}
	rec, ok := synced[relPath]
	if !ok || strings.TrimSpace(rec.RemoteFileID) == "" || rec.DeletedOnRemote {
		return config.StreamCloudOnlyResult{}, errors.New("aguarde a sincronização terminar antes de liberar o espaço local — o arquivo ainda não foi confirmado no Google Drive")
	}

	absPath, err := resolveSafeLocalFile(folder.LocalPath, relPath)
	if err != nil {
		return config.StreamCloudOnlyResult{}, err
	}

	var freed int64
	if info, stErr := os.Stat(absPath); stErr == nil && !info.IsDir() {
		freed = info.Size()
		if rec.LocalSize <= 0 {
			rec.LocalSize = freed
		}
	}

	// Marca antes de remover localmente para evitar qualquer corrida com o watcher/syncer
	rec.IgnoredLocalDelete = true
	if err := s.store.UpsertSyncedFile(rec); err != nil {
		return config.StreamCloudOnlyResult{}, err
	}

	if freed > 0 {
		if err := os.Remove(absPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return config.StreamCloudOnlyResult{}, fmt.Errorf("falha ao remover cópia local: %w", err)
		}
	}

	// Para jogos de PC (.exe) em subpasta própria (ex.: Biblioteca/PC/MeuJogo/game.exe),
	// libera também os arquivos irmãos já sincronizados na mesma pasta do jogo (DLLs, texturas, áudio)
	// para que o jogo inteiro ocupe 0 bytes locais e rode 100% do disco virtual FUSE da nuvem.
	if strings.EqualFold(filepath.Ext(relPath), ".exe") {
		gameDir := strings.Trim(path.Dir(relPath), "/")
		lowDir := strings.ToLower(gameDir)
		isDedicatedSubdir := gameDir != "" && gameDir != "." &&
			lowDir != "biblioteca" && lowDir != "biblioteca/pc" && lowDir != "pc" &&
			strings.Contains(gameDir, "/")
		if isDedicatedSubdir {
			prefix := gameDir + "/"
			for sibRel, sibRec := range synced {
				if sibRel == relPath || !strings.HasPrefix(sibRel, prefix) {
					continue
				}
				if strings.TrimSpace(sibRec.RemoteFileID) == "" || sibRec.DeletedOnRemote {
					continue
				}
				sibAbs, sErr := resolveSafeLocalFile(folder.LocalPath, sibRel)
				if sErr != nil {
					continue
				}
				var sibSize int64
				if stInfo, stErr := os.Stat(sibAbs); stErr == nil && !stInfo.IsDir() {
					sibSize = stInfo.Size()
					if sibRec.LocalSize <= 0 {
						sibRec.LocalSize = sibSize
					}
				}
				sibRec.IgnoredLocalDelete = true
				if err := s.store.UpsertSyncedFile(sibRec); err != nil {
					continue
				}
				if sibSize > 0 {
					if err := os.Remove(sibAbs); err == nil {
						freed += sibSize
					}
				}
			}
		}
	}

	_ = s.store.AddActivity(config.ActivityEvent{
		FolderID:      folder.ID,
		FolderName:    folder.Name,
		Kind:          "system",
		Level:         "info",
		RelativePath:  relPath,
		FileSizeBytes: freed,
		Message:       fmt.Sprintf("'%s' agora está 100%% na nuvem (cópia local removida; jogue sob demanda em 1 clique).", path.Base(relPath)),
	})

	return config.StreamCloudOnlyResult{
		FolderID:     folder.ID,
		RelativePath: relPath,
		RemoteFileID: rec.RemoteFileID,
		FreedBytes:   freed,
		CloudOnly:    true,
	}, nil
}
