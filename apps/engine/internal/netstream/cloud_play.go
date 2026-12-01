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
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
)

// EnsureCloudMount garante um ponto de montagem virtual somente leitura em segundo plano
// apontando para o WebDAV local do DriveSync em Linux (FUSE), Windows (WinFsp) e macOS (macFUSE ou mount_webdav nativo).
func (s *Server) EnsureCloudMount(ctx context.Context, expectedFolderID string) (string, error) {
	st := s.Status()
	if !st.Running {
		return "", errors.New("servidor de streaming não está ativo")
	}

	s.mountMu.Lock()
	defer s.mountMu.Unlock()

	mountDir := filepath.Join(s.dataDir, "cloud-drive")
	// Se já existe um mount ativo na mesma porta e respondendo, reaproveita imediatamente
	if s.mountPort == st.Port && s.mountDir == mountDir {
		cmdAlive := s.mountCmd == nil || s.mountCmd.ProcessState == nil
		if cmdAlive && isCloudMountAlive(mountDir, expectedFolderID) {
			return mountDir, nil
		}
		s.unmountCloudDriveLocked()
	}

	s.mu.RLock()
	pin := s.pin
	s.mu.RUnlock()

	_, rcloneBin := findEmulatorBinary([]string{"rclone"})
	if rcloneBin == "" {
		// No macOS sem rclone/macFUSE, usa mount_webdav nativo da Apple automaticamente quando não há PIN por header
		if runtime.GOOS == "darwin" && pin == "" {
			if err := s.mountDarwinNativeWebDAVLocked(ctx, st.WebDAVURL, mountDir, expectedFolderID, st.Port); err == nil {
				return mountDir, nil
			}
		}
		return "", errors.New("rclone não encontrado para montagem do disco virtual da nuvem")
	}
	if runtime.GOOS == "linux" {
		if _, fErr := os.Stat("/dev/fuse"); fErr != nil {
			return "", fmt.Errorf("/dev/fuse indisponível: %w", fErr)
		}
	}

	// Limpa eventual montagem anterior órfã no mesmo diretório
	forceUnmountPath(mountDir)
	if runtime.GOOS == "windows" {
		// No Windows (WinFsp), o diretório de montagem NÃO deve existir antes de executar `rclone mount`
		if err := os.MkdirAll(filepath.Dir(mountDir), 0o700); err != nil {
			return "", fmt.Errorf("falha ao preparar pasta base do disco virtual: %w", err)
		}
		_ = os.Remove(mountDir)
	} else {
		if err := os.MkdirAll(mountDir, 0o700); err != nil {
			return "", fmt.Errorf("falha ao criar diretório de montagem virtual: %w", err)
		}
	}

	vfsCacheDir := filepath.Join(s.dataDir, "rclone-vfs-cache")
	_ = os.MkdirAll(vfsCacheDir, 0o700)

	hp := s.hardwareProfile()
	args := []string{
		"mount",
		":webdav:",
		mountDir,
		"--webdav-url", st.WebDAVURL,
		"--webdav-vendor", "other",
		"--read-only",
		"--no-modtime",
		"--no-checksum",
		"--vfs-cache-mode", "full",
		"--cache-dir", vfsCacheDir,
		"--vfs-cache-max-size", hp.RcloneCacheMaxSize,
		"--vfs-cache-min-free-space", hp.RcloneMinFreeSpace,
		"--vfs-cache-max-age", "72h",
		"--vfs-cache-poll-interval", "10m",
		"--vfs-fast-fingerprint",
		"--vfs-read-chunk-size", hp.RcloneChunkSize,
		"--vfs-read-chunk-size-limit", hp.RcloneChunkLimit,
		"--vfs-read-wait", "5ms",
		"--buffer-size", hp.RcloneBufferSize,
		"--transfers", strconv.Itoa(hp.RcloneTransfers),
		"--dir-cache-time", "1h",
		"--attr-timeout", "1h",
		"--contimeout", "10s",
		"--timeout", "30s",
		"--retries", "3",
		"--low-level-retries", "5",
		"--poll-interval", "0",
	}
	if hp.RcloneUseMmap {
		args = append(args, "--use-mmap")
	}
	if pin != "" {
		args = append(args, "--header", "X-DriveSync-Pin: "+pin)
	}

	cmd := buildLowPriorityRcloneCmd(rcloneBin, args)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		if runtime.GOOS == "darwin" && pin == "" {
			if mErr := s.mountDarwinNativeWebDAVLocked(ctx, st.WebDAVURL, mountDir, expectedFolderID, st.Port); mErr == nil {
				return mountDir, nil
			}
		}
		return "", fmt.Errorf("falha ao iniciar disco virtual em nuvem: %w", err)
	}

	s.mountCmd = cmd
	s.mountDir = mountDir
	s.mountPort = st.Port
	go func(c *exec.Cmd) {
		_ = c.Wait()
	}(cmd)

	// Aguarda até 20s pelo ponto de montagem ficar pronto (cache VFS de 8-32 GB pode levar alguns segundos no 1º scan)
	waitDeadline := time.Now().Add(20 * time.Second)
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
	if runtime.GOOS == "darwin" && pin == "" {
		if mErr := s.mountDarwinNativeWebDAVLocked(ctx, st.WebDAVURL, mountDir, expectedFolderID, st.Port); mErr == nil {
			return mountDir, nil
		}
	}
	if runtime.GOOS == "windows" {
		return "", errors.New("tempo esgotado ao montar disco virtual no Windows (verifique se o WinFsp está instalado)")
	}
	return "", errors.New("tempo esgotado ao montar disco virtual da nuvem")
}

// mountDarwinNativeWebDAVLocked monta o WebDAV local no macOS usando o mount_webdav nativo da Apple (sem exigir macFUSE).
func (s *Server) mountDarwinNativeWebDAVLocked(ctx context.Context, webdavURL, mountDir, expectedFolderID string, port int) error {
	mountBin, err := exec.LookPath("mount_webdav")
	if err != nil {
		if _, stErr := os.Stat("/sbin/mount_webdav"); stErr == nil {
			mountBin = "/sbin/mount_webdav"
		} else {
			return err
		}
	}
	forceUnmountPath(mountDir)
	if err := os.MkdirAll(mountDir, 0o700); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, mountBin, "-r", webdavURL, mountDir)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return err
	}
	if !isCloudMountAlive(mountDir, expectedFolderID) {
		forceUnmountPath(mountDir)
		return errors.New("mount_webdav não respondeu")
	}
	s.mountCmd = nil
	s.mountDir = mountDir
	s.mountPort = port
	return nil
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
		if p, err := exec.LookPath("diskutil"); err == nil {
			_ = exec.Command(p, "unmount", "force", mountDir).Run()
		}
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
	if runtime.GOOS == "windows" && dir != "" {
		// Aguarda brevemente o WinFsp liberar o ponto de montagem
		time.Sleep(150 * time.Millisecond)
		_ = os.Remove(dir)
	}
}

func (s *Server) unmountCloudDrive() {
	s.mountMu.Lock()
	defer s.mountMu.Unlock()
	s.unmountCloudDriveLocked()
}

// prepareWritableCloudGameWorkdir cria um overlay gravável inteligente multi-nível para jogos de PC (.exe)
// rodando a partir do disco virtual FUSE somente-leitura:
//   - Pastas pesadas de assets (StreamingAssets, Content, Atlases, FMOD, Movies, zone, main, _OST) viram 1 symlink (0 bytes).
//   - Pastas estruturais críticas (raiz, *_Data, Plugins, x86_64, bin, Binaries, gamedata, scripts, config, steam_settings)
//     viram diretórios reais graváveis (até profundidade 4) com arquivos grandes como symlinks e configs pequenos copiados.
//   - Pastas de save/log/players (save, saves, logs, players, players2, userdata, profiles) ficam totalmente graváveis.
//   - Saves e configs editados pelo jogo permanecem preservados localmente nesse diretório gravável.
func (s *Server) prepareWritableCloudGameWorkdir(folderID, relPath, cloudExePath string) (string, error) {
	cloudGameDir := filepath.Dir(cloudExePath)

	key := folderID + "|" + path.Dir(relPath)
	sum := sha256.Sum256([]byte(key))
	workDir := filepath.Join(s.dataDir, "cloud-work", hex.EncodeToString(sum[:8]))
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return "", err
	}

	if err := populateCloudOverlayDir(cloudGameDir, workDir, 0); err != nil {
		if runtime.GOOS == "windows" {
			// Fallback seguro no Windows caso symlinks/junctions estejam bloqueados por política do sistema
			return cloudExePath, nil
		}
		return "", err
	}

	workExe := filepath.Join(workDir, filepath.Base(cloudExePath))
	if _, err := os.Stat(workExe); err != nil {
		if runtime.GOOS == "windows" {
			return cloudExePath, nil
		}
		return "", err
	}
	return workExe, nil
}

// createCloudOverlayLink cria link simbólico cross-platform (Linux, macOS e Windows).
// No Windows sem Modo Desenvolvedor/Admin, usa Directory Junction (`mklink /J`) para pastas pesadas
// e cópia leve (<= 32 MiB) para executáveis/DLLs da raiz.
func createCloudOverlayLink(src, dst string, isDir bool) error {
	if err := os.Symlink(src, dst); err == nil {
		return nil
	} else if runtime.GOOS != "windows" {
		return err
	}

	if isDir {
		if jErr := exec.Command("cmd", "/C", "mklink", "/J", dst, src).Run(); jErr == nil {
			return nil
		}
		return fmt.Errorf("falha ao criar junction para %s", src)
	}

	info, sErr := os.Stat(src)
	if sErr != nil || info.Size() > 32*1024*1024 {
		return fmt.Errorf("symlink indisponível no Windows para arquivo grande %s", filepath.Base(src))
	}
	in, oErr := os.Open(src)
	if oErr != nil {
		return oErr
	}
	defer in.Close()
	out, cErr := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if cErr != nil {
		return cErr
	}
	if _, cpErr := io.Copy(out, in); cpErr != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return cpErr
	}
	return out.Close()
}

func populateCloudOverlayDir(cloudDir, workDir string, depth int) error {
	const maxOverlayDepth = 4
	entries, err := os.ReadDir(cloudDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return err
	}

	for _, ent := range entries {
		name := ent.Name()
		src := filepath.Join(cloudDir, name)
		dst := filepath.Join(workDir, name)

		wantWritableDir := ent.IsDir() && isSmallWritableGameDir(name)
		wantStructuralDir := ent.IsDir() && !wantWritableDir && depth < maxOverlayDepth &&
			(isStructuralOverlayDir(name) || (depth == 0 && dirContainsWritableSubdirOrFallout(src)))

		if linfo, lErr := os.Lstat(dst); lErr == nil {
			isLink := linfo.Mode()&os.ModeSymlink != 0
			if !isLink {
				// Se já é diretório estrutural local real, sincroniza eventuais novos filhos sem sobrescrever saves/configs
				if linfo.IsDir() && wantStructuralDir {
					_ = populateCloudOverlayDir(src, dst, depth+1)
				}
				continue
			}
			// Se antes era symlink mas agora precisa ser pasta gravável ou estrutural (upgrade de overlay), remove o symlink
			if wantWritableDir || wantStructuralDir {
				_ = os.Remove(dst)
			} else {
				// Atualiza symlink apenas se o destino mudou (ex.: mudança de porta/mountDir)
				if curTarget, rErr := os.Readlink(dst); rErr == nil && curTarget == src {
					continue
				}
				_ = os.Remove(dst)
			}
		}

		if wantWritableDir {
			if err := copySmallWritableDir(src, dst, 0); err == nil {
				continue
			}
		}

		if wantStructuralDir {
			if err := populateCloudOverlayDir(src, dst, depth+1); err == nil {
				continue
			}
		}

		if !ent.IsDir() && isSmallWritableGameConfig(name) {
			if info, iErr := ent.Info(); iErr == nil && info.Size() >= 0 && info.Size() <= 256*1024 {
				if data, rErr := os.ReadFile(src); rErr == nil {
					if wErr := os.WriteFile(dst, data, 0o600); wErr == nil {
						continue
					}
				}
			}
		}

		if err := createCloudOverlayLink(src, dst, ent.IsDir()); err != nil {
			return err
		}
	}
	return nil
}

func copySmallWritableDir(srcDir, dstDir string, depth int) error {
	if err := os.MkdirAll(dstDir, 0o700); err != nil {
		return err
	}
	subEntries, err := os.ReadDir(srcDir)
	if err != nil {
		return nil
	}
	for _, se := range subEntries {
		sPath := filepath.Join(srcDir, se.Name())
		dPath := filepath.Join(dstDir, se.Name())
		if se.IsDir() {
			if depth < 2 {
				_ = copySmallWritableDir(sPath, dPath, depth+1)
			} else {
				_ = createCloudOverlayLink(sPath, dPath, true)
			}
			continue
		}
		if sInfo, siErr := se.Info(); siErr == nil && sInfo.Size() >= 0 && sInfo.Size() <= 2*1024*1024 {
			if data, rErr := os.ReadFile(sPath); rErr == nil {
				_ = os.WriteFile(dPath, data, 0o600)
				continue
			}
		}
		_ = createCloudOverlayLink(sPath, dPath, false)
	}
	return nil
}

func isStructuralOverlayDir(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if strings.HasSuffix(lower, "_data") {
		return true
	}
	switch lower {
	case "plugins", "x86_64", "x86", "bin", "binaries", "win64", "win32", "gamedata", "scripts", "config", "configs", "steam_settings", "cstrike", "valve":
		return true
	default:
		return false
	}
}

// dirContainsWritableSubdirOrFallout detecta subpastas de 1º nível (como DATA/ em Fallout 1/2)
// que abrigam pastas de savegame ou worldmap.dat, mantendo pastas puramente de pacotes (ex.: DMC3 data/GData.pak) como symlink.
func dirContainsWritableSubdirOrFallout(dirPath string) bool {
	if !strings.EqualFold(filepath.Base(dirPath), "data") {
		return false
	}
	entries, err := os.ReadDir(dirPath)
	if err != nil || len(entries) > 64 {
		return false
	}
	for _, e := range entries {
		low := strings.ToLower(e.Name())
		if e.IsDir() && isSmallWritableGameDir(low) {
			return true
		}
		if low == "worldmap.dat" || low == "critter.dat" {
			return true
		}
	}
	return false
}

func isSmallWritableGameDir(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "save", "saves", "savegame", "savegames", "log", "logs", "players", "players2", "userdata", "profiles", "settings":
		return true
	default:
		return false
	}
}

func isSmallWritableGameConfig(name string) bool {
	lower := strings.ToLower(name)
	switch strings.ToLower(filepath.Ext(lower)) {
	case ".ini", ".cfg", ".conf", ".json", ".xml", ".log", ".sav", ".dat":
		return true
	case ".txt":
		return strings.Contains(lower, "log") || strings.Contains(lower, "config") || strings.Contains(lower, "setting") || strings.Contains(lower, "save") || strings.Contains(lower, "appid")
	default:
		return false
	}
}

func isNonEssentialPrefetchDir(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "_ost", "ost", "soundtrack", "extras", "bonus", "artbook", "modtools", "docs", "_commonredist", "redist":
		return true
	default:
		return false
	}
}

func isLargeIndexedArchiveExt(ext string) bool {
	switch ext {
	case ".img", ".pak", ".vpk", ".bsa", ".ba2", ".rpf", ".ff", ".iwd", ".bundle", ".assets", ".bank", ".chd", ".iso", ".dat":
		return true
	default:
		return false
	}
}

func (s *Server) waitForQuietNetwork() {
	// Se o jogo estiver em tela de loading (miss real na nuvem nos últimos 600 ms),
	// o prefetch de background cede 100% da internet, CPU e disco para o jogo!
	for waited := 0; waited < 40 && s.isGameLoadingNow(); waited++ {
		time.Sleep(150 * time.Millisecond)
	}
}

func (s *Server) prewarmArchiveTOC(p string, sz int64) {
	s.waitForQuietNetwork()
	f, err := os.Open(p)
	if err != nil {
		return
	}
	defer f.Close()

	// Aquece os primeiros 2 MiB (cabeçalho/tabela TOC) e os últimos 512 KiB (rodapé ZIP/IMG/VPK/ISO)
	headBuf := make([]byte, 256*1024)
	var readTotal int64
	const headLimit = 2 * 1024 * 1024
	for readTotal < headLimit {
		s.waitForQuietNetwork()
		n, rErr := f.Read(headBuf)
		if n > 0 {
			readTotal += int64(n)
		}
		if rErr != nil {
			break
		}
	}
	const tailLimit = 512 * 1024
	if sz > headLimit+tailLimit {
		if _, sErr := f.Seek(sz-tailLimit, io.SeekStart); sErr == nil {
			s.waitForQuietNetwork()
			_, _ = io.CopyN(io.Discard, f, tailLimit)
		}
	}
}

// prefetchCloudGameAssets aquece em paralelo o cache VFS do rclone com estratégia Demand-First + Learned-First:
//   - Dimensiona workers e teto em MB automaticamente pelo perfil de hardware (4 GB / 8 GB / 16+ GB).
//   - Demand-First Yield: pausa automaticamente sempre que o jogo pede blocos reais (tela de loading),
//     garantindo zero competição de banda/CPU/disco e menor input lag.
//   - Prioridade 0 (Learned Trace): arquivos exatos lidos nas sessões anteriores desse jogo, na ordem real de boot!
//   - Prioridade 1 (Boot Crítico): raiz, Managed DLLs, Plugins, menus GoldSrc e UI Unity Addressables.
//   - Prioridade 2 (TOC Pre-Warm): primeiros 2 MiB + últimos 512 KiB de arquivos gigantes (.img/.pak/.bsa/.rpf/.ff/.vpk).
//   - Prioridade 3 (Assets pequenos/médios <= 24 MiB) ordenados do menor para o maior.
func (s *Server) prefetchCloudGameAssets(folderID, gameRelDir, cloudGameDir string) {
	if cloudGameDir == "" {
		return
	}
	s.mountMu.Lock()
	if s.prefetchGames == nil {
		s.prefetchGames = make(map[string]bool)
	}
	if s.prefetchGames[cloudGameDir] {
		s.mountMu.Unlock()
		return
	}
	s.prefetchGames[cloudGameDir] = true
	s.mountMu.Unlock()

	go func() {
		defer func() {
			s.mountMu.Lock()
			delete(s.prefetchGames, cloudGameDir)
			s.mountMu.Unlock()
		}()

		// Pequena pausa para deixar o wineserver/executável mapear o .exe principal sem disputar o arranque.
		time.Sleep(1200 * time.Millisecond)

		hp := s.hardwareProfile()
		maxWorkers := hp.GamePrefetchWorkers
		if maxWorkers < 2 {
			maxWorkers = 4
		}
		maxTotalBytes := hp.GamePrefetchMaxMB << 20
		if maxTotalBytes < 128<<20 {
			maxTotalBytes = 220 << 20
		}
		const (
			maxRootFile      = 32 * 1024 * 1024 // até 32 MiB na raiz (.win/.dat/.dll/índices/UI Addressables)
			maxSubdirFile    = 24 * 1024 * 1024 // até 24 MiB em subpastas (Managed DLLs, atlases, bundles de UI)
			maxScannedAssets = 5000             // evita travar walk em árvores gigantes
		)

		type assetItem struct {
			path    string
			size    int64
			tocOnly bool
		}
		var learnedAssets []assetItem
		learnedSeen := make(map[string]bool)
		if s.accessTraces != nil && folderID != "" && gameRelDir != "" {
			for _, subRel := range s.accessTraces.LoadLearnedFiles(folderID, gameRelDir) {
				fullP := filepath.Join(cloudGameDir, filepath.FromSlash(subRel))
				info, err := os.Stat(fullP)
				if err != nil || info.IsDir() || info.Size() <= 0 {
					continue
				}
				learnedSeen[fullP] = true
				if info.Size() <= maxRootFile {
					learnedAssets = append(learnedAssets, assetItem{path: fullP, size: info.Size()})
				} else {
					learnedAssets = append(learnedAssets, assetItem{path: fullP, size: info.Size(), tocOnly: true})
				}
			}
		}

		var criticalAssets []assetItem
		var tocArchives []assetItem
		var subAssets []assetItem
		scanned := 0

		_ = filepath.WalkDir(cloudGameDir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != cloudGameDir && isNonEssentialPrefetchDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			scanned++
			if scanned > maxScannedAssets {
				return filepath.SkipAll
			}
			if learnedSeen[p] {
				return nil
			}
			nameLower := strings.ToLower(d.Name())
			ext := filepath.Ext(nameLower)
			if ext == ".exe" {
				return nil
			}
			info, iErr := d.Info()
			if iErr != nil {
				return nil
			}
			sz := info.Size()
			if sz <= 0 {
				return nil
			}

			relLower := strings.ToLower(filepath.ToSlash(strings.TrimPrefix(p, cloudGameDir)))
			isCritical := filepath.Dir(p) == cloudGameDir ||
				strings.Contains(relLower, "/managed/") ||
				strings.Contains(relLower, "/plugins/") ||
				strings.Contains(relLower, "/resource/") ||
				strings.Contains(relLower, "/servers/") ||
				strings.HasPrefix(nameLower, "globalgamemanagers") ||
				strings.HasPrefix(nameLower, "sharedassets0") ||
				nameLower == "resources.assets" ||
				nameLower == "boot.config" ||
				nameLower == "level0" ||
				strings.Contains(nameLower, "catalog") ||
				strings.Contains(nameLower, "menu_title") ||
				strings.Contains(nameLower, "hud_assets") ||
				strings.Contains(nameLower, "fonts_assets") ||
				strings.Contains(nameLower, "tk2dcollections_assets_ui")

			if isCritical && sz <= maxRootFile {
				criticalAssets = append(criticalAssets, assetItem{path: p, size: sz})
			} else if sz > maxSubdirFile && isLargeIndexedArchiveExt(ext) {
				// Pacotes gigantes (ex.: gta3.img, GData.pak, Skyrim .bsa, CoD .ff): aquece só o TOC (2.5 MiB)
				tocArchives = append(tocArchives, assetItem{path: p, size: sz, tocOnly: true})
			} else if sz <= maxSubdirFile {
				subAssets = append(subAssets, assetItem{path: p, size: sz})
			}
			return nil
		})

		sort.Slice(criticalAssets, func(i, j int) bool { return criticalAssets[i].size < criticalAssets[j].size })
		sort.Slice(tocArchives, func(i, j int) bool { return tocArchives[i].size > tocArchives[j].size })
		sort.Slice(subAssets, func(i, j int) bool { return subAssets[i].size < subAssets[j].size })

		jobs := make(chan assetItem, 128)
		done := make(chan struct{}, maxWorkers)
		for i := 0; i < maxWorkers; i++ {
			go func() {
				defer func() { done <- struct{}{} }()
				buf := make([]byte, 256*1024)
				for item := range jobs {
					if item.tocOnly {
						s.prewarmArchiveTOC(item.path, item.size)
						continue
					}
					s.waitForQuietNetwork()
					f, err := os.Open(item.path)
					if err != nil {
						continue
					}
					for {
						s.waitForQuietNetwork()
						_, rErr := f.Read(buf)
						if rErr != nil {
							break
						}
					}
					_ = f.Close()
				}
			}()
		}

		var queuedBytes int64
		enqueue := func(list []assetItem) {
			for _, item := range list {
				cost := item.size
				if item.tocOnly {
					cost = 3 * 1024 * 1024 // custo efetivo de cabeçalho + rodapé
				}
				if queuedBytes+cost > maxTotalBytes {
					continue
				}
				queuedBytes += cost
				jobs <- item
			}
		}
		enqueue(learnedAssets)
		enqueue(criticalAssets)
		enqueue(tocArchives)
		enqueue(subAssets)
		close(jobs)
		for i := 0; i < maxWorkers; i++ {
			<-done
		}
	}()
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
						// Jogos de PC (.exe via Wine ou Windows Nativo) costumam gravar saves e .ini na própria pasta do executável.
						// Cria um overlay leve via symlinks/junctions (0 bytes de assets copiados) para permitir gravação local
						// enquanto todos os arquivos pesados continuam sendo lidos 100% da nuvem pelo disco virtual.
						if chosen.ID == "wine" || chosen.ID == "native_pc" {
							gameRelDir := path.Dir(relPath)
							if s.accessTraces != nil && !in.DryRun {
								s.accessTraces.StartSession(folder.ID, gameRelDir)
							}
							s.prefetchCloudGameAssets(folder.ID, gameRelDir, filepath.Dir(candidate))
							if workExe, wErr := s.prepareWritableCloudGameWorkdir(folder.ID, relPath, candidate); wErr == nil && workExe != "" {
								target = workExe
							}
						} else if chosen.ID == "rpcs3" && strings.HasSuffix(strings.ToLower(relPath), "/ps3_game/usrdir/eboot.bin") {
							// Aquece PARAM.SFO, EBOOT.BIN e cabeçalhos TOC dos pacotes grandes de PS3 no RPCS3
							gameRelDir := path.Dir(path.Dir(relPath))
							if s.accessTraces != nil && !in.DryRun {
								s.accessTraces.StartSession(folder.ID, gameRelDir)
							}
							s.prefetchCloudGameAssets(folder.ID, gameRelDir, filepath.Dir(filepath.Dir(candidate)))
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
		// Evita cliques duplos abrirem 2 instâncias pesadas do mesmo jogo em paralelo (crítico em PCs com 4 GB RAM).
		launchKey := folder.ID + "|" + relPath
		s.mountMu.Lock()
		if s.lastLaunch == nil {
			s.lastLaunch = make(map[string]time.Time)
		}
		if prev, ok := s.lastLaunch[launchKey]; ok && time.Since(prev) < 12*time.Second {
			s.mountMu.Unlock()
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
				Message:      fmt.Sprintf("%s já está iniciando — aguarde alguns segundos...", fileName),
			}, nil
		}
		s.lastLaunch[launchKey] = time.Now()
		s.mountMu.Unlock()

		if err := LaunchEmulatorWithSaveDir(chosen.ID, target, defaultSaveDir); err != nil {
			s.mountMu.Lock()
			delete(s.lastLaunch, launchKey)
			s.mountMu.Unlock()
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

	// Para jogos de PC (.exe) ou pastas JB de PS3 (PS3_GAME/USRDIR/EBOOT.BIN) em subpasta própria,
	// libera também todos os arquivos irmãos já sincronizados na mesma pasta do jogo
	// para que o jogo inteiro ocupe 0 bytes locais e rode 100% do disco virtual FUSE da nuvem.
	var bulkGameDir string
	lowRelPath := strings.ToLower(relPath)
	if strings.EqualFold(filepath.Ext(relPath), ".exe") {
		candDir := strings.Trim(path.Dir(relPath), "/")
		lowDir := strings.ToLower(candDir)
		if candDir != "" && candDir != "." &&
			lowDir != "biblioteca" && lowDir != "biblioteca/pc" && lowDir != "pc" &&
			strings.Contains(candDir, "/") {
			bulkGameDir = candDir
		}
	} else if strings.HasSuffix(lowRelPath, "/ps3_game/usrdir/eboot.bin") {
		candDir := strings.Trim(path.Dir(path.Dir(path.Dir(relPath))), "/")
		lowDir := strings.ToLower(candDir)
		if candDir != "" && candDir != "." &&
			lowDir != "biblioteca" && lowDir != "biblioteca/ps3" && lowDir != "ps3" &&
			strings.Contains(candDir, "/") {
			bulkGameDir = candDir
		}
	}
	if bulkGameDir != "" {
		prefix := bulkGameDir + "/"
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

	s.InvalidateCloudIndex(folder.ID)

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
