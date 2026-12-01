package gamer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
)

const usbKitDirName = "DriveSync-USB-Kit"

type usbKitManifest struct {
	Version             string   `json:"version"`
	KitFormat           string   `json:"kitFormat"`
	LibraryName         string   `json:"libraryName"`
	ShareCode           string   `json:"shareCode,omitempty"`
	DriveLink           string   `json:"driveLink,omitempty"`
	AllowLargeFiles     bool     `json:"allowLargeFiles"`
	MaxFileBytes        int64    `json:"maxFileBytes"`
	IncludeSeed         bool     `json:"includeSeed"`
	IncludeSaves        bool     `json:"includeSaves"`
	IncludeEmulators    bool     `json:"includeEmulators,omitempty"`
	IncludeFirmwareBios bool     `json:"includeFirmwareBios,omitempty"`
	IncludeCovers       bool     `json:"includeCovers,omitempty"`
	IncludeNativeUI     bool     `json:"includeNativeUI,omitempty"`
	RuntimePacks        []string `json:"runtimePacks,omitempty"`
	CreatedAt           string   `json:"createdAt"`
}

var candidateBinaryNames = []string{
	"drivesyncd",
	"drivesyncd.exe",
	"drivesync-tray",
	"linux-amd64-drivesyncd",
	"windows-amd64-drivesyncd.exe",
	"darwin-arm64-drivesyncd",
	"darwin-amd64-drivesyncd",
}

// BuildUSBKit cria o Kit Pendrive Portátil em <TargetDir>/DriveSync-USB-Kit/
// com scripts de instalação sem privilégios de administrador (Windows, Linux, macOS),
// manifesto JSON, binários detectados e cópia seed opcional preservando privacidade de saves.
func (m *Manager) BuildUSBKit(req config.UsbKitRequest) (config.UsbKitResult, error) {
	m.mu.Lock()
	st, err := m.loadState()
	m.mu.Unlock()
	if err != nil {
		return config.UsbKitResult{}, err
	}

	targetDir, err := validateUSBTargetDir(req.TargetDir)
	if err != nil {
		return config.UsbKitResult{}, err
	}

	kitDir := filepath.Join(targetDir, usbKitDirName)
	binDir := filepath.Join(kitDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return config.UsbKitResult{}, fmt.Errorf("falha ao criar pasta do Kit Pendrive: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	libName := strings.TrimSpace(req.LibraryName)
	if libName == "" {
		libName = "Jogos-DriveSync"
	}
	shareCode := strings.TrimSpace(req.ShareCode)
	driveLink := strings.TrimSpace(req.DriveLink)
	maxFileBytes := st.MaxFileBytes
	if maxFileBytes <= 0 || maxFileBytes > config.LargeLibraryMaxUploadBytes {
		maxFileBytes = config.LargeLibraryMaxUploadBytes
	}

	warnings := []string{}

	// 1) Copia binários drivesyncd/drivesyncd.exe encontrados (sem falhar caso não existam)
	copiedBins := copyAvailableBinaries(binDir, req.BinariesDir, m.dataDir)
	if len(copiedBins) == 0 {
		warnings = append(warnings, "Nenhum binário drivesyncd/drivesyncd.exe foi encontrado automaticamente; copie os executáveis compilados para a pasta bin/ do kit se desejar instalação 100% offline.")
	}

	// 1.1) Emuladores portáteis, BIOS/chaves/firmware, capas em cache e UI nativa Linux (Kit Plug-and-Play v2)
	var emulatorsCopied []string
	if req.IncludeEmulators {
		emulatorsCopied = copyPortableEmulators(kitDir)
	}
	var runtimePacks []string
	if req.IncludeFirmwareBios {
		runtimePacks = copyFirmwareAndBiosPack(kitDir)
	}
	coversCopied := 0
	if req.IncludeCovers {
		coversCopied = copyCoverCachePack(kitDir)
	}
	if req.IncludeNativeUI {
		copyNativeLinuxUI(kitDir)
	}

	// 2) Grava kit-manifest.json
	kitFormat := "drivesync-usb-kit-v1"
	if req.IncludeEmulators || req.IncludeFirmwareBios || req.IncludeCovers || req.IncludeNativeUI {
		kitFormat = "drivesync-usb-kit-v2"
	}
	manifest := usbKitManifest{
		Version:             config.AppVersion,
		KitFormat:           kitFormat,
		LibraryName:         libName,
		ShareCode:           shareCode,
		DriveLink:           driveLink,
		AllowLargeFiles:     true,
		MaxFileBytes:        maxFileBytes,
		IncludeSeed:         req.IncludeSeed,
		IncludeSaves:        req.IncludeSaves,
		IncludeEmulators:    req.IncludeEmulators,
		IncludeFirmwareBios: req.IncludeFirmwareBios,
		IncludeCovers:       req.IncludeCovers,
		IncludeNativeUI:     req.IncludeNativeUI,
		RuntimePacks:        runtimePacks,
		CreatedAt:           now,
	}
	manifestPath := filepath.Join(kitDir, "kit-manifest.json")
	rawManifest, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return config.UsbKitResult{}, err
	}
	if err := os.WriteFile(manifestPath, rawManifest, 0o644); err != nil {
		return config.UsbKitResult{}, fmt.Errorf("falha ao gravar kit-manifest.json: %w", err)
	}

	// 3) Scripts de instalação sem admin/root + LEIA-ME-PENDRIVE.txt
	safeLibBanner := sanitizeBannerText(libName)
	safeShareBanner := sanitizeBannerText(shareCode)
	safeLinkBanner := sanitizeBannerText(driveLink)

	scriptsCreated := []string{}
	scriptSpecs := []struct {
		name    string
		content string
		mode    os.FileMode
	}{
		{
			name:    "instalar-neste-pc.bat",
			content: buildWindowsInstallBat(safeLibBanner, safeShareBanner, safeLinkBanner),
			mode:    0o644,
		},
		{
			name:    "instalar-neste-pc.sh",
			content: buildLinuxInstallSh(safeLibBanner, safeShareBanner, safeLinkBanner),
			mode:    0o755,
		},
		{
			name:    "instalar-neste-mac.sh",
			content: buildMacInstallSh(safeLibBanner, safeShareBanner, safeLinkBanner),
			mode:    0o755,
		},
		{
			name:    "LEIA-ME-PENDRIVE.txt",
			content: buildUSBReadmeTxt(safeLibBanner, safeShareBanner, safeLinkBanner),
			mode:    0o644,
		},
	}
	for _, spec := range scriptSpecs {
		dst := filepath.Join(kitDir, spec.name)
		if err := os.WriteFile(dst, []byte(spec.content), spec.mode); err != nil {
			return config.UsbKitResult{}, fmt.Errorf("falha ao gravar %s: %w", spec.name, err)
		}
		scriptsCreated = append(scriptsCreated, spec.name)
	}

	// 4) Cópia seed/Jogos/ opcional com proteção de saves e teto de segurança
	seedFiles := 0
	var seedBytes int64
	seedSkipped := 0
	if req.IncludeSeed {
		if !st.Initialized || st.LibraryPath == "" {
			warnings = append(warnings, "IncludeSeed solicitado, mas a biblioteca Gamer Live ainda não foi inicializada.")
		} else if info, statErr := os.Stat(st.LibraryPath); statErr != nil || !info.IsDir() {
			warnings = append(warnings, fmt.Sprintf("Pasta da biblioteca não encontrada em %s; seed ignorado.", st.LibraryPath))
		} else {
			maxSeedBytes := req.MaxSeedBytes
			if maxSeedBytes <= 0 {
				maxSeedBytes = config.LargeLibraryMaxUploadBytes
			}
			seedRoot := filepath.Join(kitDir, "seed", "Jogos")
			if err := os.MkdirAll(seedRoot, 0o755); err != nil {
				return config.UsbKitResult{}, fmt.Errorf("falha ao criar seed/Jogos: %w", err)
			}
			copied, bytesCopied, skipped, seedWarnings, seedErr := copyLibrarySeed(st.LibraryPath, seedRoot, req.IncludeSaves, maxSeedBytes)
			if seedErr != nil {
				return config.UsbKitResult{}, fmt.Errorf("falha ao copiar seed/Jogos: %w", seedErr)
			}
			seedFiles = copied
			seedBytes = bytesCopied
			seedSkipped = skipped
			warnings = append(warnings, seedWarnings...)
		}
	}

	return config.UsbKitResult{
		KitPath:          kitDir,
		ManifestPath:     manifestPath,
		ScriptsCreated:   scriptsCreated,
		BinariesCopied:   copiedBins,
		EmulatorsCopied:  emulatorsCopied,
		RuntimePacks:     runtimePacks,
		CoversCopied:     coversCopied,
		SeedFilesCopied:  seedFiles,
		SeedBytesCopied:  seedBytes,
		SeedSkippedCount: seedSkipped,
		Warnings:         warnings,
		CreatedAt:        now,
	}, nil
}

func validateUSBTargetDir(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("informe o diretório de destino do pendrive (targetDir)")
	}
	if strings.ContainsRune(trimmed, '\x00') {
		return "", errors.New("diretório de destino inválido")
	}
	expanded, err := expandHomePath(trimmed)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	clean := filepath.Clean(abs)
	if clean == "/" || clean == "." || filepath.Dir(clean) == clean {
		return "", errors.New("o destino do Kit Pendrive não pode apontar para a raiz do sistema '/'")
	}
	if runtime.GOOS != "windows" {
		blockedRoots := []string{"/etc", "/usr", "/bin", "/sbin", "/boot", "/proc", "/sys", "/dev"}
		for _, b := range blockedRoots {
			if clean == b || strings.HasPrefix(clean, b+"/") {
				return "", fmt.Errorf("diretório de sistema não permitido como destino: %s", clean)
			}
		}
	} else {
		winDir := strings.TrimSpace(os.Getenv("WINDIR"))
		if winDir == "" {
			winDir = `C:\Windows`
		}
		winClean := filepath.Clean(winDir)
		sep := string(filepath.Separator)
		if strings.EqualFold(clean, winClean) || strings.HasPrefix(strings.ToLower(clean), strings.ToLower(winClean)+sep) {
			return "", fmt.Errorf("diretório de sistema não permitido como destino: %s", clean)
		}
	}
	return clean, nil
}

func copyAvailableBinaries(destBinDir, overrideDir, dataDir string) []string {
	searchDirs := []string{}
	addDir := func(d string) {
		if strings.TrimSpace(d) == "" {
			return
		}
		clean := filepath.Clean(d)
		for _, ex := range searchDirs {
			if ex == clean {
				return
			}
		}
		searchDirs = append(searchDirs, clean)
	}

	addDir(overrideDir)
	if exe, err := os.Executable(); err == nil && exe != "" {
		exeDir := filepath.Dir(exe)
		addDir(exeDir)
		addDir(filepath.Join(exeDir, "bin"))
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		curr := wd
		for i := 0; i < 4; i++ {
			addDir(filepath.Join(curr, "bin"))
			addDir(filepath.Join(curr, "apps", "engine", "bin"))
			parent := filepath.Dir(curr)
			if parent == curr {
				break
			}
			curr = parent
		}
	}
	if dataDir != "" {
		addDir(filepath.Join(dataDir, "bin"))
	}

	copied := []string{}
	copiedSet := map[string]struct{}{}
	for _, dir := range searchDirs {
		for _, binName := range candidateBinaryNames {
			if _, already := copiedSet[binName]; already {
				continue
			}
			src := filepath.Join(dir, binName)
			info, err := os.Stat(src)
			if err != nil || info.IsDir() || !info.Mode().IsRegular() {
				continue
			}
			mode := os.FileMode(0o755)
			if strings.HasSuffix(strings.ToLower(binName), ".exe") {
				mode = 0o644
			}
			if err := copyRegularFile(src, filepath.Join(destBinDir, binName), mode); err == nil {
				copied = append(copied, binName)
				copiedSet[binName] = struct{}{}
			}
		}
	}
	return copied
}

func copyDirRecursiveFiltered(srcDir, dstDir string, skipDirNames map[string]bool) (int, error) {
	info, err := os.Stat(srcDir)
	if err != nil || !info.IsDir() {
		return 0, err
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return 0, err
	}
	count := 0
	err = filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || p == srcDir {
			return nil
		}
		if d.IsDir() {
			if skipDirNames[d.Name()] {
				return filepath.SkipDir
			}
			rel, _ := filepath.Rel(srcDir, p)
			return os.MkdirAll(filepath.Join(dstDir, rel), 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		fi, iErr := d.Info()
		if iErr != nil || !fi.Mode().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(srcDir, p)
		mode := os.FileMode(0o644)
		if fi.Mode()&0o111 != 0 {
			mode = 0o755
		}
		if err := copyRegularFile(p, filepath.Join(dstDir, rel), mode); err != nil {
			return err
		}
		count++
		return nil
	})
	return count, err
}

func copyPortableEmulators(kitDir string) []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	srcDir := filepath.Join(home, ".local", "share", "drivesync", "emulators")
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return nil
	}
	dstDir := filepath.Join(kitDir, "emulators", "linux")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return nil
	}
	copied := []string{}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		// Ignora AppImages que podem ter sido substituídos por Flatpak se o arquivo for muito antigo/corrompido
		if !strings.HasSuffix(strings.ToLower(name), ".appimage") {
			continue
		}
		src := filepath.Join(srcDir, name)
		if err := copyRegularFile(src, filepath.Join(dstDir, name), 0o755); err == nil {
			copied = append(copied, name)
		}
	}
	return copied
}

func copyFirmwareAndBiosPack(kitDir string) []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	rtDir := filepath.Join(kitDir, "runtime-data")
	packs := []string{}

	// 1) PCSX2 BIOS + PCSX2.ini pré-configurado
	pcsx2Bios := filepath.Join(home, ".config", "PCSX2", "bios")
	if n, err := copyDirRecursiveFiltered(pcsx2Bios, filepath.Join(rtDir, "pcsx2", "bios"), nil); err == nil && n > 0 {
		packs = append(packs, fmt.Sprintf("pcsx2-bios (%d arquivos)", n))
		iniSrc := filepath.Join(home, ".config", "PCSX2", "inis", "PCSX2.ini")
		if _, stErr := os.Stat(iniSrc); stErr == nil {
			_ = os.MkdirAll(filepath.Join(rtDir, "pcsx2", "inis"), 0o755)
			_ = copyRegularFile(iniSrc, filepath.Join(rtDir, "pcsx2", "inis", "PCSX2.ini"), 0o644)
		}
	}

	// 2) DuckStation BIOS (PS1)
	for _, dBios := range []string{
		filepath.Join(home, ".local", "share", "duckstation", "bios"),
		filepath.Join(home, ".config", "duckstation", "bios"),
	} {
		if n, err := copyDirRecursiveFiltered(dBios, filepath.Join(rtDir, "duckstation", "bios"), nil); err == nil && n > 0 {
			packs = append(packs, fmt.Sprintf("duckstation-bios (%d arquivos)", n))
			break
		}
	}

	// 3) Ryujinx: chaves (prod.keys/title.keys), Firmware Switch (bis/system/Contents/registered), Config.json e sdcard
	for _, ryuBase := range []string{
		filepath.Join(home, ".var", "app", "io.github.ryubing.Ryujinx", "config", "Ryujinx"),
		filepath.Join(home, ".config", "Ryujinx"),
	} {
		if _, stErr := os.Stat(filepath.Join(ryuBase, "system", "prod.keys")); stErr != nil {
			continue
		}
		ryuDst := filepath.Join(rtDir, "ryujinx")
		total := 0
		if n, _ := copyDirRecursiveFiltered(filepath.Join(ryuBase, "system"), filepath.Join(ryuDst, "system"), nil); n > 0 {
			total += n
		}
		if n, _ := copyDirRecursiveFiltered(filepath.Join(ryuBase, "bis", "system", "Contents", "registered"), filepath.Join(ryuDst, "bis", "system", "Contents", "registered"), nil); n > 0 {
			total += n
		}
		if n, _ := copyDirRecursiveFiltered(filepath.Join(ryuBase, "sdcard"), filepath.Join(ryuDst, "sdcard"), nil); n > 0 {
			total += n
		}
		cfgSrc := filepath.Join(ryuBase, "Config.json")
		if _, cErr := os.Stat(cfgSrc); cErr == nil {
			_ = copyRegularFile(cfgSrc, filepath.Join(ryuDst, "Config.json"), 0o644)
			total++
		}
		if total > 0 {
			packs = append(packs, fmt.Sprintf("ryujinx-keys-firmware (%d arquivos)", total))
			break
		}
	}

	// 4) RPCS3: dev_flash (PS3 Firmware) + cache PPU/SPU pré-compilado
	for _, rpcs3Pair := range [][2]string{
		{
			filepath.Join(home, ".var", "app", "net.rpcs3.RPCS3", "config", "rpcs3", "dev_flash"),
			filepath.Join(home, ".var", "app", "net.rpcs3.RPCS3", "cache", "rpcs3", "cache"),
		},
		{
			filepath.Join(home, ".config", "rpcs3", "dev_flash"),
			filepath.Join(home, ".cache", "rpcs3", "cache"),
		},
	} {
		if n, err := copyDirRecursiveFiltered(rpcs3Pair[0], filepath.Join(rtDir, "rpcs3", "dev_flash"), nil); err == nil && n > 0 {
			cacheN, _ := copyDirRecursiveFiltered(rpcs3Pair[1], filepath.Join(rtDir, "rpcs3", "cache"), nil)
			packs = append(packs, fmt.Sprintf("rpcs3-firmware-cache (%d fw + %d cache)", n, cacheN))
			break
		}
	}

	return packs
}

func copyCoverCachePack(kitDir string) int {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return 0
	}
	src := filepath.Join(home, ".cache", "drivesync", "game-covers")
	n, err := copyDirRecursiveFiltered(src, filepath.Join(kitDir, "runtime-data", "game-covers"), nil)
	if err != nil {
		return 0
	}
	return n
}

func copyNativeLinuxUI(kitDir string) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	src := filepath.Join(home, ".local", "share", "drivesync", "app", "native")
	_, _ = copyDirRecursiveFiltered(src, filepath.Join(kitDir, "native-linux"), map[string]bool{"__pycache__": true})
}

func copyLibrarySeed(libRoot, seedRoot string, includeSaves bool, maxSeedBytes int64) (int, int64, int, []string, error) {
	// Evita recursão caso o usuário aponte o kit para dentro da própria biblioteca
	absLib, _ := filepath.Abs(libRoot)
	absSeed, _ := filepath.Abs(seedRoot)
	if absSeed == absLib || isStrictSubpath(absLib, absSeed) {
		return 0, 0, 0, []string{"Destino do Kit Pendrive está dentro da própria biblioteca; cópia seed ignorada para evitar recursão."}, nil
	}

	allowedDirs := []string{"Biblioteca", "Emuladores-Portateis", "Freeware-OpenSource"}
	if includeSaves {
		allowedDirs = append(allowedDirs, "Saves")
	}

	copiedFiles := 0
	var copiedBytes int64
	skippedCount := 0
	warnings := []string{}
	limitWarned := false

	// Copia LEIA-ME-JOGOS.txt se existir
	readmeSrc := filepath.Join(libRoot, "LEIA-ME-JOGOS.txt")
	if info, err := os.Stat(readmeSrc); err == nil && info.Mode().IsRegular() {
		if copiedBytes+info.Size() <= maxSeedBytes {
			if err := copyRegularFile(readmeSrc, filepath.Join(seedRoot, "LEIA-ME-JOGOS.txt"), 0o644); err == nil {
				copiedFiles++
				copiedBytes += info.Size()
			}
		}
	}

	for _, topDir := range allowedDirs {
		srcTop := filepath.Join(libRoot, topDir)
		info, err := os.Stat(srcTop)
		if err != nil || !info.IsDir() {
			continue
		}
		dstTop := filepath.Join(seedRoot, topDir)
		if err := os.MkdirAll(dstTop, 0o755); err != nil {
			return copiedFiles, copiedBytes, skippedCount, warnings, err
		}

		walkErr := filepath.WalkDir(srcTop, func(p string, d fs.DirEntry, wErr error) error {
			if wErr != nil || p == srcTop {
				return nil
			}
			rel, relErr := filepath.Rel(srcTop, p)
			if relErr != nil {
				return nil
			}
			slash := filepath.ToSlash(rel)
			if d.IsDir() {
				if d.Name() == snapshotsDirName || d.Name() == config.ControlDirName || d.Name() == config.QuarantineDirName || config.ShouldIgnoreForFolder(slash, true) {
					return filepath.SkipDir
				}
				return os.MkdirAll(filepath.Join(dstTop, rel), 0o755)
			}
			if d.Type()&os.ModeSymlink != 0 || config.ShouldIgnoreForFolder(slash, true) {
				return nil
			}
			fi, iErr := d.Info()
			if iErr != nil || !fi.Mode().IsRegular() {
				return nil
			}
			if copiedBytes+fi.Size() > maxSeedBytes {
				skippedCount++
				if !limitWarned {
					warnings = append(warnings, fmt.Sprintf("Limite de segurança de seed atingido (%d bytes); arquivos excedentes foram ignorados para evitar lotar o pendrive.", maxSeedBytes))
					limitWarned = true
				}
				return nil
			}
			if err := copyRegularFile(p, filepath.Join(dstTop, rel), 0o644); err != nil {
				return err
			}
			copiedFiles++
			copiedBytes += fi.Size()
			return nil
		})
		if walkErr != nil {
			return copiedFiles, copiedBytes, skippedCount, warnings, walkErr
		}
	}

	return copiedFiles, copiedBytes, skippedCount, warnings, nil
}

func sanitizeBannerText(raw string) string {
	s := strings.TrimSpace(raw)
	replacer := strings.NewReplacer(
		"\r", "", "\n", " ",
		"&", "", "|", "", ">", "", "<", "", "^", "", "%", "", "$", "", "`", "", `"`, "", "'", "", ";", "", "!", "",
	)
	s = replacer.Replace(s)
	if len(s) > 180 {
		s = s[:180]
	}
	return s
}

func buildWindowsInstallBat(libName, shareCode, driveLink string) string {
	var b strings.Builder
	lines := []string{
		`@echo off`,
		`setlocal EnableDelayedExpansion`,
		`chcp 65001 >nul`,
		`echo ============================================================`,
		`echo   DriveSync Gamer Live - Instalador Plug-and-Play (SEM ADMIN)`,
		`echo   Biblioteca: ` + libName,
		`echo ============================================================`,
		`set "KIT_DIR=%~dp0"`,
		`set "APP_DIR=%LOCALAPPDATA%\DriveSync"`,
		`set "BIN_DIR=%APP_DIR%\bin"`,
		`set "CFG_DIR=%APPDATA%\DriveSync"`,
		`set "DEST_JOGOS=%USERPROFILE%\Jogos-DriveSync"`,
		`if not exist "%BIN_DIR%" mkdir "%BIN_DIR%"`,
		`if not exist "%CFG_DIR%" mkdir "%CFG_DIR%"`,
		`if not exist "%DEST_JOGOS%\Saves" mkdir "%DEST_JOGOS%\Saves"`,
		``,
		`echo [1/5] Instalando DriveSync em "%APP_DIR%"...`,
		`if exist "%KIT_DIR%kit-manifest.json" (`,
		`    copy /Y "%KIT_DIR%kit-manifest.json" "%APP_DIR%\kit-manifest.json" >nul`,
		`    copy /Y "%KIT_DIR%kit-manifest.json" "%CFG_DIR%\kit-manifest.json" >nul`,
		`)`,
		`if exist "%KIT_DIR%bin\drivesyncd.exe" copy /Y "%KIT_DIR%bin\drivesyncd.exe" "%BIN_DIR%\drivesyncd.exe" >nul`,
		`if not exist "%BIN_DIR%\drivesyncd.exe" if exist "%KIT_DIR%bin\windows-amd64-drivesyncd.exe" copy /Y "%KIT_DIR%bin\windows-amd64-drivesyncd.exe" "%BIN_DIR%\drivesyncd.exe" >nul`,
		`if exist "%KIT_DIR%bin\rclone.exe" copy /Y "%KIT_DIR%bin\rclone.exe" "%BIN_DIR%\rclone.exe" >nul`,
		``,
		`echo [2/5] Restaurando BIOS, chaves, firmware e capas dos jogos...`,
		`if exist "%KIT_DIR%runtime-data\pcsx2\bios" robocopy "%KIT_DIR%runtime-data\pcsx2\bios" "%USERPROFILE%\Documents\PCSX2\bios" /E /XO /NFL /NDL /NJH /NJS >nul`,
		`if exist "%KIT_DIR%runtime-data\pcsx2\inis" robocopy "%KIT_DIR%runtime-data\pcsx2\inis" "%USERPROFILE%\Documents\PCSX2\inis" /E /XO /NFL /NDL /NJH /NJS >nul`,
		`if exist "%KIT_DIR%runtime-data\duckstation\bios" robocopy "%KIT_DIR%runtime-data\duckstation\bios" "%USERPROFILE%\Documents\DuckStation\bios" /E /XO /NFL /NDL /NJH /NJS >nul`,
		`if exist "%KIT_DIR%runtime-data\ryujinx" robocopy "%KIT_DIR%runtime-data\ryujinx" "%APPDATA%\Ryujinx" /E /XO /NFL /NDL /NJH /NJS >nul`,
		`if exist "%KIT_DIR%runtime-data\rpcs3\dev_flash" robocopy "%KIT_DIR%runtime-data\rpcs3\dev_flash" "%APP_DIR%\emulators\rpcs3\dev_flash" /E /XO /NFL /NDL /NJH /NJS >nul`,
		`if exist "%KIT_DIR%runtime-data\game-covers" robocopy "%KIT_DIR%runtime-data\game-covers" "%USERPROFILE%\.cache\drivesync\game-covers" /E /XO /NFL /NDL /NJH /NJS >nul`,
		`if exist "%KIT_DIR%emulators\windows" robocopy "%KIT_DIR%emulators\windows" "%APP_DIR%\emulators" /E /XO /NFL /NDL /NJH /NJS >nul`,
		``,
		`echo [3/5] Copiando seed de jogos (preservando saves existentes)...`,
		`if exist "%KIT_DIR%seed\Jogos" (`,
		`    robocopy "%KIT_DIR%seed\Jogos" "%DEST_JOGOS%" /E /XO /XD Saves /NFL /NDL /NJH /NJS >nul`,
		`    if exist "%KIT_DIR%seed\Jogos\Saves" robocopy "%KIT_DIR%seed\Jogos\Saves" "%DEST_JOGOS%\Saves" /E /XC /XN /XO /NFL /NDL /NJH /NJS >nul`,
		`)`,
		``,
		`echo [4/5] Criando lancador e atalho na Area de Trabalho (SEM ADMIN)...`,
		`set "LAUNCHER=%APP_DIR%\Abrir-DriveSync.bat"`,
		`(`,
		`    echo @echo off`,
		`    echo set "PATH=%BIN_DIR%;%APP_DIR%\emulators;%%PATH%%"`,
		`    echo start "DriveSync Motor" /B "%BIN_DIR%\drivesyncd.exe" --port 47831 --auto-token`,
		`    echo timeout /t 2 /nobreak ^>nul`,
		`    echo if exist "%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe" (`,
		`    echo     start "" "%ProgramFiles(x86)%\Microsoft\Edge\Application\msedge.exe" --app=http://127.0.0.1:47831`,
		`    echo ^) else (`,
		`    echo     start "" "http://127.0.0.1:47831"`,
		`    echo ^)`,
		`) > "%LAUNCHER%"`,
		`powershell -NoProfile -ExecutionPolicy Bypass -Command "$ws=New-Object -ComObject WScript.Shell; $sc=$ws.CreateShortcut([Environment]::GetFolderPath('Desktop') + '\DriveSync Gamer.lnk'); $sc.TargetPath=$env:LAUNCHER; $sc.WorkingDirectory=$env:APP_DIR; $sc.WindowStyle=7; $sc.Save()" >nul 2>&1`,
		``,
		`echo [5/5] Abrindo DriveSync Gamer...`,
		`if exist "%BIN_DIR%\drivesyncd.exe" (`,
		`    call "%LAUNCHER%"`,
		`    echo DriveSync aberto em http://127.0.0.1:47831`,
		`) else (`,
		`    echo Aviso: drivesyncd.exe nao encontrado em bin\.`,
		`)`,
	}
	if shareCode != "" {
		lines = append(lines, `echo Codigo de compartilhamento: `+shareCode)
	}
	if driveLink != "" {
		lines = append(lines, `echo Link da biblioteca na nuvem: `+driveLink)
	}
	lines = append(lines,
		`echo.`,
		`echo Pronto! Faca login na sua conta Google no DriveSync para carregar todos os jogos da nuvem.`,
		`echo Voce ja pode remover o pendrive com seguranca.`,
		`pause`,
	)
	for _, l := range lines {
		b.WriteString(l)
		b.WriteString("\r\n")
	}
	return b.String()
}

func buildLinuxInstallSh(libName, shareCode, driveLink string) string {
	extra := ""
	if shareCode != "" {
		extra += fmt.Sprintf("echo \"Código de compartilhamento: %s\"\n", shareCode)
	}
	if driveLink != "" {
		extra += fmt.Sprintf("echo \"Link da biblioteca na nuvem: %s\"\n", driveLink)
	}
	return fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail

# Instalador portátil DriveSync Gamer Live para Linux (SEM ROOT / SEM SUDO)
KIT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/drivesync/app"
BIN_DIR="$APP_DIR/bin"
EMU_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/drivesync/emulators"
LOCAL_BIN="$HOME/.local/bin"
CFG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/DriveSync"
DEST_JOGOS="$HOME/Jogos-DriveSync"

echo "============================================================"
echo "  DriveSync Gamer Live - Instalador Plug-and-Play Linux"
echo "  Biblioteca: %s"
echo "============================================================"

mkdir -p "$BIN_DIR" "$APP_DIR/native" "$EMU_DIR" "$LOCAL_BIN" "$CFG_DIR" "$DEST_JOGOS/Saves"

echo "[1/5] Instalando DriveSync (motor + interface)..."
if [ -f "$KIT_DIR/kit-manifest.json" ]; then
  cp -f "$KIT_DIR/kit-manifest.json" "$CFG_DIR/kit-manifest.json"
fi
for cand in drivesyncd linux-amd64-drivesyncd; do
  if [ -f "$KIT_DIR/bin/$cand" ]; then
    cp -f "$KIT_DIR/bin/$cand" "$BIN_DIR/drivesyncd"
    chmod +x "$BIN_DIR/drivesyncd"
    break
  fi
done
if [ -f "$KIT_DIR/bin/drivesync-tray" ]; then
  cp -f "$KIT_DIR/bin/drivesync-tray" "$BIN_DIR/drivesync-tray"
  chmod +x "$BIN_DIR/drivesync-tray"
fi
if [ -d "$KIT_DIR/native-linux" ]; then
  cp -rf "$KIT_DIR/native-linux/." "$APP_DIR/native/"
fi

echo "[2/5] Instalando emuladores portáteis..."
if [ -d "$KIT_DIR/emulators/linux" ]; then
  cp -f "$KIT_DIR/emulators/linux/"*.AppImage "$EMU_DIR/" 2>/dev/null || true
  chmod +x "$EMU_DIR/"*.AppImage 2>/dev/null || true
  for app in "$EMU_DIR/"*.AppImage; do
    [ -f "$app" ] || continue
    base="$(basename "$app" .AppImage)"
    ln -sf "$app" "$LOCAL_BIN/$base"
  done
fi

echo "[3/5] Restaurando BIOS, chaves, firmware, caches e capas..."
if [ -d "$KIT_DIR/runtime-data/pcsx2" ]; then
  mkdir -p "$HOME/.config/PCSX2"
  cp -rn "$KIT_DIR/runtime-data/pcsx2/." "$HOME/.config/PCSX2/" 2>/dev/null || true
fi
if [ -d "$KIT_DIR/runtime-data/duckstation/bios" ]; then
  mkdir -p "$HOME/.local/share/duckstation/bios" "$HOME/.config/duckstation/bios"
  cp -rn "$KIT_DIR/runtime-data/duckstation/bios/." "$HOME/.local/share/duckstation/bios/" 2>/dev/null || true
  cp -rn "$KIT_DIR/runtime-data/duckstation/bios/." "$HOME/.config/duckstation/bios/" 2>/dev/null || true
fi
if [ -d "$KIT_DIR/runtime-data/ryujinx" ]; then
  mkdir -p "$HOME/.config/Ryujinx" "$HOME/.var/app/io.github.ryubing.Ryujinx/config/Ryujinx"
  cp -rn "$KIT_DIR/runtime-data/ryujinx/." "$HOME/.config/Ryujinx/" 2>/dev/null || true
  cp -rn "$KIT_DIR/runtime-data/ryujinx/." "$HOME/.var/app/io.github.ryubing.Ryujinx/config/Ryujinx/" 2>/dev/null || true
fi
if [ -d "$KIT_DIR/runtime-data/rpcs3/dev_flash" ]; then
  mkdir -p "$HOME/.config/rpcs3/dev_flash" "$HOME/.var/app/net.rpcs3.RPCS3/config/rpcs3/dev_flash"
  cp -rn "$KIT_DIR/runtime-data/rpcs3/dev_flash/." "$HOME/.config/rpcs3/dev_flash/" 2>/dev/null || true
  cp -rn "$KIT_DIR/runtime-data/rpcs3/dev_flash/." "$HOME/.var/app/net.rpcs3.RPCS3/config/rpcs3/dev_flash/" 2>/dev/null || true
fi
if [ -d "$KIT_DIR/runtime-data/rpcs3/cache" ]; then
  mkdir -p "$HOME/.var/app/net.rpcs3.RPCS3/cache/rpcs3/cache"
  cp -rn "$KIT_DIR/runtime-data/rpcs3/cache/." "$HOME/.var/app/net.rpcs3.RPCS3/cache/rpcs3/cache/" 2>/dev/null || true
fi
if [ -d "$KIT_DIR/runtime-data/game-covers" ]; then
  mkdir -p "$HOME/.cache/drivesync/game-covers"
  cp -rn "$KIT_DIR/runtime-data/game-covers/." "$HOME/.cache/drivesync/game-covers/" 2>/dev/null || true
fi

if [ -d "$KIT_DIR/seed/Jogos" ]; then
  if command -v rsync >/dev/null 2>&1; then
    rsync -a --ignore-existing "$KIT_DIR/seed/Jogos/" "$DEST_JOGOS/"
  else
    cp -rn "$KIT_DIR/seed/Jogos/." "$DEST_JOGOS/" 2>/dev/null || true
  fi
fi

echo "[4/5] Criando lançador e atalho de aplicativo (SEM ROOT)..."
cat > "$LOCAL_BIN/drivesync" <<'LAUNCHEOF'
#!/usr/bin/env bash
APP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/drivesync/app"
nohup "$APP_DIR/bin/drivesyncd" --port 47831 --auto-token >/dev/null 2>&1 &
sleep 1
if [ -f "$APP_DIR/native/drivesync_ui.py" ] && python3 -c "import gi; gi.require_version('Gtk', '3.0'); from gi.repository import Gtk" >/dev/null 2>&1; then
  exec python3 "$APP_DIR/native/drivesync_ui.py"
fi
xdg-open "http://127.0.0.1:47831" >/dev/null 2>&1 || true
LAUNCHEOF
chmod +x "$LOCAL_BIN/drivesync"

DESKTOP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
mkdir -p "$DESKTOP_DIR"
cat > "$DESKTOP_DIR/drivesync-gamer.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=DriveSync Gamer Live
Exec=$LOCAL_BIN/drivesync
Terminal=false
Categories=Game;Utility;
EOF

echo "[5/5] Iniciando DriveSync..."
nohup "$LOCAL_BIN/drivesync" >/dev/null 2>&1 &
%secho "Pronto! Faça login Google no DriveSync para carregar todos os jogos da nuvem."
echo "Você já pode remover o pendrive com segurança."
`, libName, extra)
}

func buildMacInstallSh(libName, shareCode, driveLink string) string {
	extra := ""
	if shareCode != "" {
		extra += fmt.Sprintf("echo \"Código de compartilhamento: %s\"\n", shareCode)
	}
	if driveLink != "" {
		extra += fmt.Sprintf("echo \"Link da biblioteca: %s\"\n", driveLink)
	}
	return fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail

# Instalador portátil DriveSync Gamer Live para macOS (SEM SUDO)
KIT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$HOME/Applications/DriveSync"
BIN_DIR="$APP_DIR/bin"
CFG_DIR="$HOME/Library/Application Support/DriveSync"
DEST_JOGOS="$HOME/Jogos-DriveSync"

echo "============================================================"
echo "  DriveSync Gamer Live - Instalador Portátil macOS (SEM SUDO)"
echo "  Biblioteca: %s"
echo "============================================================"

mkdir -p "$BIN_DIR" "$CFG_DIR" "$DEST_JOGOS/Saves"

echo "[1/4] Instalando DriveSync em $APP_DIR..."
if [ -f "$KIT_DIR/kit-manifest.json" ]; then
  cp -f "$KIT_DIR/kit-manifest.json" "$APP_DIR/kit-manifest.json"
  cp -f "$KIT_DIR/kit-manifest.json" "$CFG_DIR/kit-manifest.json"
fi

ARCH="$(uname -m)"
SRC_BIN=""
if [ "$ARCH" = "arm64" ] && [ -f "$KIT_DIR/bin/darwin-arm64-drivesyncd" ]; then
  SRC_BIN="$KIT_DIR/bin/darwin-arm64-drivesyncd"
elif [ -f "$KIT_DIR/bin/darwin-amd64-drivesyncd" ]; then
  SRC_BIN="$KIT_DIR/bin/darwin-amd64-drivesyncd"
elif [ -f "$KIT_DIR/bin/drivesyncd" ]; then
  SRC_BIN="$KIT_DIR/bin/drivesyncd"
fi
if [ -n "$SRC_BIN" ]; then
  cp -f "$SRC_BIN" "$BIN_DIR/drivesyncd"
  chmod +x "$BIN_DIR/drivesyncd"
fi

echo "[2/4] Restaurando BIOS, chaves, firmware e capas dos jogos..."
if [ -d "$KIT_DIR/runtime-data/pcsx2" ]; then
  mkdir -p "$HOME/Library/Application Support/PCSX2"
  cp -rn "$KIT_DIR/runtime-data/pcsx2/." "$HOME/Library/Application Support/PCSX2/" 2>/dev/null || true
fi
if [ -d "$KIT_DIR/runtime-data/duckstation/bios" ]; then
  mkdir -p "$HOME/Library/Application Support/DuckStation/bios"
  cp -rn "$KIT_DIR/runtime-data/duckstation/bios/." "$HOME/Library/Application Support/DuckStation/bios/" 2>/dev/null || true
fi
if [ -d "$KIT_DIR/runtime-data/ryujinx" ]; then
  mkdir -p "$HOME/Library/Application Support/Ryujinx"
  cp -rn "$KIT_DIR/runtime-data/ryujinx/." "$HOME/Library/Application Support/Ryujinx/" 2>/dev/null || true
fi
if [ -d "$KIT_DIR/runtime-data/game-covers" ]; then
  mkdir -p "$HOME/.cache/drivesync/game-covers"
  cp -rn "$KIT_DIR/runtime-data/game-covers/." "$HOME/.cache/drivesync/game-covers/" 2>/dev/null || true
fi

echo "[3/4] Copiando seed/Jogos preservando saves existentes..."
if [ -d "$KIT_DIR/seed/Jogos" ]; then
  if command -v rsync >/dev/null 2>&1; then
    rsync -a --ignore-existing "$KIT_DIR/seed/Jogos/" "$DEST_JOGOS/"
  else
    cp -rn "$KIT_DIR/seed/Jogos/." "$DEST_JOGOS/" 2>/dev/null || true
  fi
fi

echo "[4/4] Criando lançador e iniciando DriveSync..."
cat > "$APP_DIR/Abrir-DriveSync.command" <<'MACLAUNCHEOF'
#!/usr/bin/env bash
export PATH="/opt/homebrew/bin:/usr/local/bin:$HOME/Applications/DriveSync/bin:$PATH"
nohup "$HOME/Applications/DriveSync/bin/drivesyncd" --port 47831 --auto-token >/dev/null 2>&1 &
sleep 1
open "http://127.0.0.1:47831" >/dev/null 2>&1 || true
MACLAUNCHEOF
chmod +x "$APP_DIR/Abrir-DriveSync.command"

if [ -x "$BIN_DIR/drivesyncd" ]; then
  nohup "$BIN_DIR/drivesyncd" --port 47831 --auto-token >/dev/null 2>&1 &
  sleep 1
  open "http://127.0.0.1:47831" >/dev/null 2>&1 || true
  echo "DriveSync iniciado em segundo plano (http://127.0.0.1:47831)."
else
  echo "Aviso: binário macOS do drivesyncd não encontrado em $KIT_DIR/bin."
fi
%secho "Pronto! Seus saves existentes foram preservados em $DEST_JOGOS/Saves."
echo "Escolha seu perfil de jogador no DriveSync e ejete o pendrive com segurança."
`, libName, extra)
}

func buildUSBReadmeTxt(libName, shareCode, driveLink string) string {
	extra := ""
	if shareCode != "" {
		extra += "Código da pasta DriveSync: " + shareCode + "\n"
	}
	if driveLink != "" {
		extra += "Link da biblioteca: " + driveLink + "\n"
	}
	if extra != "" {
		extra = "\nInformações da Biblioteca:\n" + extra
	}
	return fmt.Sprintf(`DriveSync — Kit Pendrive Portátil (Gamer Live)
==============================================
Biblioteca: %s%s
Passo a passo simples (funciona SEM senha de administrador / SEM root):

1. Plugue o pendrive no computador desejado (Windows, Linux ou macOS).
2. Execute o instalador do seu sistema:
   - Windows: clique duas vezes em instalar-neste-pc.bat
   - Linux:   execute ./instalar-neste-pc.sh
   - macOS:   execute ./instalar-neste-mac.sh
3. Abra o DriveSync e escolha (ou crie) o seu nome de jogador na aba Gamer Live.
   Cada jogador recebe sua própria pasta isolada em Jogos-DriveSync/Saves/<seu-nome>/,
   garantindo que ninguém sobrescreva o progresso de outra pessoa!
4. Ejete e remova o pendrive com segurança, e repita o mesmo processo no próximo PC.

Observações de segurança:
- Os scripts NUNCA sobrescrevem saves já existentes no computador de destino.
- O Modo Biblioteca Grande permite sincronizar arquivos legais de até 32 GiB por arquivo.
- Para jogos 100%% gratuitos e open-source, confira o catálogo oficial integrado no DriveSync.
`, libName, extra)
}
