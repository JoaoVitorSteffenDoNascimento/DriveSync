package netstream

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
)

type emulatorSpec struct {
	ID         string
	Name       string
	Binaries   []string
	Category   string
	Extensions []string
	Guide      string
	BuildArgs  func(target string) []string
}

var knownEmulators = []emulatorSpec{
	{
		ID:         "pcsx2",
		Name:       "PCSX2 (PlayStation 2)",
		Binaries:   []string{"pcsx2-qt", "pcsx2", "PCSX2"},
		Category:   "emulator",
		Extensions: []string{".iso", ".chd", ".cso", ".gz", ".bin", ".elf"},
		Guide:      "Emulador open-source de PlayStation 2. Coloque seus backups/homebrews em Biblioteca/PS2/ e clique em Jogar (inclusive 100% na nuvem).",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "rpcs3",
		Name:       "RPCS3 (PlayStation 3)",
		Binaries:   []string{"rpcs3", "RPCS3"},
		Category:   "emulator",
		Extensions: []string{".pkg", ".self", ".edat", ".bin"},
		Guide:      "Emulador open-source de PlayStation 3. Coloque backups próprios ou homebrews em Biblioteca/PS3/.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "duckstation",
		Name:       "DuckStation (PlayStation 1)",
		Binaries:   []string{"duckstation-qt", "duckstation-qt-x64-ReleaseLTCG", "duckstation", "DuckStation"},
		Category:   "emulator",
		Extensions: []string{".chd", ".cue", ".bin", ".iso", ".pbp", ".ps-exe"},
		Guide:      "Emulador open-source leve de PlayStation 1. Coloque arquivos em Biblioteca/PS1/ e abra em 1 clique.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "dolphin",
		Name:       "Dolphin (GameCube / Wii)",
		Binaries:   []string{"dolphin-emu", "dolphin-emu-qt", "Dolphin"},
		Category:   "emulator",
		Extensions: []string{".rvz", ".wbfs", ".gcm", ".gcz", ".dol", ".iso"},
		Guide:      "Emulador open-source de GameCube e Wii. Coloque backups ou homebrews .dol/.rvz em Biblioteca/GameCube-Wii/.",
		BuildArgs:  func(target string) []string { return []string{"-e", target} },
	},
	{
		ID:         "ppsspp",
		Name:       "PPSSPP (PlayStation Portable)",
		Binaries:   []string{"PPSSPPSDL", "PPSSPPQt", "PPSSPPWindows64", "PPSSPPWindows", "ppsspp"},
		Category:   "emulator",
		Extensions: []string{".cso", ".pbp", ".iso"},
		Guide:      "Emulador open-source de PSP com suporte a streaming por blocos. Coloque arquivos em Biblioteca/PSP/.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "azahar",
		Name:       "Azahar / Citra (Nintendo 3DS)",
		Binaries:   []string{"azahar", "azahar-qt", "citra-qt", "lime3ds"},
		Category:   "emulator",
		Extensions: []string{".3ds", ".cci", ".cxi", ".3dsx", ".cia"},
		Guide:      "Emulador open-source de Nintendo 3DS. Homebrews .3dsx/.3ds e backups próprios em Biblioteca/3DS/.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "ryujinx",
		Name:       "Ryujinx (Nintendo Switch)",
		Binaries:   []string{"Ryujinx", "ryujinx", "eden", "citron", "sudachi"},
		Category:   "emulator",
		Extensions: []string{".nsp", ".xci", ".nro", ".nca", ".nso"},
		Guide:      "Emulador open-source de Nintendo Switch. Coloque suas chaves próprias (prod.keys) em ~/.config/Ryujinx/system/ e jogos em Biblioteca/Switch/.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "melonds",
		Name:       "melonDS (Nintendo DS / DSi)",
		Binaries:   []string{"melonDS", "melonds"},
		Category:   "emulator",
		Extensions: []string{".nds", ".dsi"},
		Guide:      "Emulador open-source preciso de Nintendo DS. Coloque homebrews ou backups em Biblioteca/NDS/.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "mgba",
		Name:       "mGBA (Game Boy Advance / GB / GBC)",
		Binaries:   []string{"mgba-qt", "mgba", "mGBA"},
		Category:   "emulator",
		Extensions: []string{".gba", ".gbc", ".gb"},
		Guide:      "Emulador leve de GBA/GB/GBC com pasta de saves do jogador ativo configurada automaticamente pelo DriveSync.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "gzdoom",
		Name:       "GZDoom / Freedoom (DOOM Open-Source)",
		Binaries:   []string{"gzdoom", "uzdoom", "dsda-doom", "prboom-plus", "chocolate-doom"},
		Category:   "emulator",
		Extensions: []string{".wad", ".ipk3", ".pk3"},
		Guide:      "Motor open-source de FPS clássico. Roda Freedoom Phase 1/2 (.wad) e mods livres diretamente de Biblioteca/Doom-WADs/.",
		BuildArgs:  func(target string) []string { return []string{"-iwad", target} },
	},
	{
		ID:         "retroarch",
		Name:       "RetroArch (Multi-Console)",
		Binaries:   []string{"retroarch"},
		Category:   "emulator",
		Extensions: []string{".sfc", ".smc", ".nes", ".n64", ".z64", ".v64", ".md", ".gen", ".sms", ".gba", ".nds", ".chd", ".cue", ".iso"},
		Guide:      "Frontend multi-sistema (SNES, NES, N64, Mega Drive, GBA, NDS, PS1) em Biblioteca/Retro/.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "native_pc",
		Name:       "Windows Nativo (Jogos de PC)",
		Binaries:   nil,
		Category:   "emulator",
		Extensions: []string{".exe"},
		Guide:      "Executa jogos de PC Windows (.exe) nativamente no Windows direto da pasta local ou 100% na nuvem via disco virtual WebDAV/WinFsp.",
		BuildArgs:  func(target string) []string { return nil },
	},
	{
		ID:         "wine",
		Name:       "Wine (Jogos de PC Windows)",
		Binaries:   []string{"wine", "wine64"},
		Category:   "emulator",
		Extensions: []string{".exe"},
		Guide:      "Executa jogos de PC Windows (.exe) em Biblioteca/PC/<NomeDoJogo>/ direto da pasta local ou 100% na nuvem via disco virtual FUSE/WebDAV.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "mpv",
		Name:       "MPV Media Player",
		Binaries:   []string{"mpv"},
		Category:   "player",
		Extensions: []string{".mkv", ".mp4", ".webm", ".avi", ".mov", ".flac", ".mp3"},
		Guide:      "Suporta reprodução direta via URL HTTP Byte-Range (streaming instantâneo 4K sem baixar o arquivo!).",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "vlc",
		Name:       "VLC Media Player",
		Binaries:   []string{"vlc"},
		Category:   "player",
		Extensions: []string{".mkv", ".mp4", ".webm", ".avi", ".mov", ".iso", ".mp3"},
		Guide:      "Reproduz diretamente qualquer URL /files/ ou /cloud/ da rede LAN com seeks rápidos.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "rclone",
		Name:       "Rclone Mount (Disco Virtual)",
		Binaries:   []string{"rclone"},
		Category:   "mount",
		Extensions: []string{".iso", ".chd", ".mkv", ".mp4"},
		Guide:      "Monta o servidor HTTP/WebDAV do DriveSync como pasta local com cache VFS otimizado para jogos 100% na nuvem.",
		BuildArgs:  nil,
	},
	{
		ID:         "gio",
		Name:       "GIO / GVFS Mount (Linux)",
		Binaries:   []string{"gio"},
		Category:   "mount",
		Extensions: []string{".iso", ".chd", ".mkv", ".mp4"},
		Guide:      "Monta dav:// diretamente no gerenciador de arquivos do Linux sem precisar de root.",
		BuildArgs:  nil,
	},
}

// findEmulatorBinary procura o executável no PATH e em diretórios portáteis/padrão de Linux, Windows e macOS.
func findEmulatorBinary(binaries []string) (string, string) {
	home, _ := os.UserHomeDir()
	extraDirs := []string{}
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		exeDir := filepath.Dir(exePath)
		extraDirs = append(extraDirs,
			exeDir,
			filepath.Join(exeDir, "emulators"),
			filepath.Join(filepath.Dir(exeDir), "emulators"),
		)
	}
	switch runtime.GOOS {
	case "windows":
		if lad := os.Getenv("LOCALAPPDATA"); lad != "" {
			extraDirs = append(extraDirs,
				filepath.Join(lad, "DriveSync", "bin"),
				filepath.Join(lad, "DriveSync", "emulators"),
			)
		}
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			extraDirs = append(extraDirs,
				filepath.Join(pf, "VideoLAN", "VLC"),
				filepath.Join(pf, "mpv"),
				filepath.Join(pf, "RetroArch"),
				filepath.Join(pf, "Dolphin"),
				filepath.Join(pf, "PCSX2"),
				filepath.Join(pf, "rclone"),
			)
		}
		if pf86 := os.Getenv("ProgramFiles(x86)"); pf86 != "" {
			extraDirs = append(extraDirs, filepath.Join(pf86, "VideoLAN", "VLC"))
		}
	case "darwin":
		extraDirs = append(extraDirs, "/opt/homebrew/bin", "/usr/local/bin")
		if home != "" {
			extraDirs = append(extraDirs,
				filepath.Join(home, "Applications", "DriveSync", "bin"),
				filepath.Join(home, "Applications", "DriveSync", "emulators"),
				filepath.Join(home, ".local", "bin"),
			)
		}
	default:
		if home != "" {
			extraDirs = append(extraDirs,
				filepath.Join(home, ".local", "bin"),
				filepath.Join(home, ".local", "share", "drivesync", "emulators"),
			)
		}
	}

	// Expande subpastas de 1 nível dentro de diretórios "emulators" (ex.: emulators/pcsx2/pcsx2-qt.exe no Kit Pendrive)
	expandedDirs := make([]string, 0, len(extraDirs)*2)
	for _, d := range extraDirs {
		expandedDirs = append(expandedDirs, d)
		if strings.EqualFold(filepath.Base(d), "emulators") {
			if subs, err := os.ReadDir(d); err == nil {
				for _, se := range subs {
					if se.IsDir() {
						expandedDirs = append(expandedDirs, filepath.Join(d, se.Name()))
					}
				}
			}
		}
	}

	for _, bin := range binaries {
		if p, err := exec.LookPath(bin); err == nil {
			return bin, p
		}
		if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(bin), ".exe") {
			if p, err := exec.LookPath(bin + ".exe"); err == nil {
				return bin + ".exe", p
			}
		}
		candidates := []string{bin}
		switch runtime.GOOS {
		case "windows":
			if !strings.HasSuffix(strings.ToLower(bin), ".exe") {
				candidates = append(candidates, bin+".exe")
			}
		case "linux":
			candidates = append(candidates, bin+".AppImage")
		}
		for _, dir := range expandedDirs {
			for _, candidateName := range candidates {
				cand := filepath.Join(dir, candidateName)
				if st, err := os.Stat(cand); err == nil && !st.IsDir() && (runtime.GOOS == "windows" || st.Mode()&0o111 != 0) {
					return bin, cand
				}
			}
		}
		// No macOS, também verifica bundles .app em /Applications e ~/Applications
		if runtime.GOOS == "darwin" {
			appRoots := []string{"/Applications"}
			if home != "" {
				appRoots = append(appRoots, filepath.Join(home, "Applications"))
			}
			for _, root := range appRoots {
				cand := filepath.Join(root, bin+".app", "Contents", "MacOS", bin)
				if st, err := os.Stat(cand); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
					return bin, cand
				}
			}
		}
	}
	return "", ""
}

// DetectEmulators inspeciona o PATH e os diretórios locais do usuário para localizar emuladores, players e montadores.
func DetectEmulators(baseURL, webdavURL string) []config.EmulatorInfo {
	if baseURL == "" {
		baseURL = "http://127.0.0.1:47832"
	}
	if webdavURL == "" {
		webdavURL = baseURL + "/dav/"
	}
	out := make([]config.EmulatorInfo, 0, len(knownEmulators))
	for _, spec := range knownEmulators {
		if spec.ID == "native_pc" {
			if runtime.GOOS != "windows" {
				continue
			}
			out = append(out, config.EmulatorInfo{
				ID:            spec.ID,
				Name:          spec.Name,
				Binary:        "native",
				Path:          "windows-native",
				Installed:     true,
				Category:      spec.Category,
				Extensions:    spec.Extensions,
				Guide:         spec.Guide,
				SampleCommand: `start "" "<jogo>.exe"`,
			})
			continue
		}
		foundBin, foundPath := findEmulatorBinary(spec.Binaries)
		displayBin := foundBin
		if displayBin == "" && len(spec.Binaries) > 0 {
			displayBin = spec.Binaries[0]
		}
		sample := buildSampleCommand(spec.ID, displayBin, baseURL, webdavURL)
		out = append(out, config.EmulatorInfo{
			ID:            spec.ID,
			Name:          spec.Name,
			Binary:        displayBin,
			Path:          foundPath,
			Installed:     foundPath != "",
			Category:      spec.Category,
			Extensions:    spec.Extensions,
			Guide:         spec.Guide,
			SampleCommand: sample,
		})
	}
	return out
}

func buildSampleCommand(id, bin, baseURL, webdavURL string) string {
	davScheme := strings.Replace(webdavURL, "http://", "dav://", 1)
	switch id {
	case "pcsx2":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/PS2/<jogo>.iso`, bin)
	case "rpcs3":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/PS3/<jogo>.pkg`, bin)
	case "dolphin":
		return fmt.Sprintf(`%s -e ~/DriveSync-Stream/<pasta>/GameCube-Wii/<jogo>.rvz`, bin)
	case "ppsspp":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/PSP/<jogo>.iso`, bin)
	case "azahar":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/3DS/<jogo>.3dsx`, bin)
	case "ryujinx":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/Switch/<homebrew>.nro`, bin)
	case "melonds":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/NDS/<jogo>.nds`, bin)
	case "mgba":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/GBA/<jogo>.gba`, bin)
	case "gzdoom":
		return fmt.Sprintf(`%s -iwad ~/DriveSync-Stream/<pasta>/Doom-WADs/freedoom1.wad`, bin)
	case "wine":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/PC/<jogo>/<jogo>.exe`, bin)
	case "mpv":
		return fmt.Sprintf(`%s "%s/files/<folderId>/<video>.mkv"`, bin, baseURL)
	case "vlc":
		return fmt.Sprintf(`%s "%s/files/<folderId>/<video>.mp4"`, bin, baseURL)
	case "rclone":
		return fmt.Sprintf(`rclone mount :http: ~/DriveSync-Stream --http-url "%s/files/" --vfs-cache-mode full --vfs-read-chunk-size 1M --buffer-size 16M`, baseURL)
	case "gio":
		return fmt.Sprintf(`gio mount "%s"`, davScheme)
	default:
		return fmt.Sprintf(`%s "%s"`, bin, baseURL)
	}
}

// BuildMountCommands retorna comandos prontos para montar o servidor DriveSync em Linux, Windows, macOS e PS2 OPL.
func BuildMountCommands(baseURL, webdavURL, lanIP string, port int) map[string]string {
	if port <= 0 {
		port = 47832
	}
	if baseURL == "" {
		baseURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	}
	if webdavURL == "" {
		webdavURL = baseURL + "/dav/"
	}
	lanHost := lanIP
	if lanHost == "" {
		lanHost = "127.0.0.1"
	}
	lanDAV := fmt.Sprintf("http://%s:%d/dav/", lanHost, port)
	davScheme := strings.Replace(webdavURL, "http://", "dav://", 1)

	return map[string]string{
		"linux_gio":      fmt.Sprintf(`gio mount "%s"`, davScheme),
		"linux_rclone":   fmt.Sprintf(`rclone mount :webdav: ~/DriveSync-Stream --webdav-url "%s" --webdav-vendor other --vfs-cache-mode full --vfs-read-chunk-size 1M --buffer-size 16M`, webdavURL),
		"windows_webdav": fmt.Sprintf(`net use Z: "%s"`, lanDAV),
		"macos_finder":   fmt.Sprintf(`open "%s"  # ou no Finder pressione Cmd+K e cole: %s`, webdavURL, webdavURL),
		"pcsx2_guide":    fmt.Sprintf(`1) Monte com rclone/WebDAV (Linux: ~/DriveSync-Stream | Windows: Z: | macOS: /Volumes/dav)  2) No PCSX2 adicione o diretório montado em Configurações > Lista de Jogos  3) Inicie a ISO PS2 direto da rede (Prefetch 2 MiB acelera o boot)!`),
		"ps2_opl_lan":    fmt.Sprintf(`PS2 OPL na LAN: ative 'Compartilhar na LAN' (IP %s:%d). Para console PS2 físico via Ethernet, use a pasta sincronizada no PC como pasta SMB do OPL (DVD/*.iso, CD/*.iso) ou monte %s em um roteador/Raspberry Pi com Samba para o OPL!`, lanHost, port, lanDAV),
		"platform":       runtime.GOOS,
	}
}

// PlatformLabelForExt retorna um rótulo amigável de plataforma/tipo para exibição limpa na biblioteca.
func PlatformLabelForExt(ext string) string {
	return PlatformLabelForPath("", ext)
}

func folderHintFromPath(relPath string) string {
	low := "/" + strings.ToLower(filepath.ToSlash(strings.TrimSpace(relPath))) + "/"
	switch {
	case strings.Contains(low, "/ps3/"):
		return "ps3"
	case strings.Contains(low, "/ps2/"):
		return "ps2"
	case strings.Contains(low, "/ps1/"), strings.Contains(low, "/psx/"):
		return "ps1"
	case strings.Contains(low, "/psp/"):
		return "psp"
	case strings.Contains(low, "/3ds/"):
		return "3ds"
	case strings.Contains(low, "/nds/"), strings.Contains(low, "/ds/"):
		return "nds"
	case strings.Contains(low, "/switch/"):
		return "switch"
	case strings.Contains(low, "/gamecube"), strings.Contains(low, "/wii/"), strings.Contains(low, "/gc/"):
		return "gamecube"
	case strings.Contains(low, "/doom"), strings.Contains(low, "/wad"):
		return "doom"
	case strings.Contains(low, "/gba/"):
		return "gba"
	case strings.Contains(low, "/pc/"), strings.Contains(low, "/windows/"):
		return "pc"
	default:
		return ""
	}
}

// PlatformLabelForPath combina o caminho da pasta (ex.: Biblioteca/PS2/) e a extensão para rotular a plataforma exata.
func PlatformLabelForPath(relPath, ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	switch folderHintFromPath(relPath) {
	case "ps3":
		return "PlayStation 3"
	case "ps2":
		return "PlayStation 2"
	case "ps1":
		return "PlayStation 1"
	case "psp":
		return "PSP"
	case "3ds":
		return "Nintendo 3DS"
	case "nds":
		return "Nintendo DS"
	case "switch":
		return "Nintendo Switch"
	case "gamecube":
		return "GameCube / Wii"
	case "doom":
		return "DOOM / Freedoom"
	case "pc":
		return "PC (Windows / Wine)"
	}

	switch ext {
	case ".gba":
		return "Game Boy Advance"
	case ".gbc":
		return "Game Boy Color"
	case ".gb":
		return "Game Boy"
	case ".nds", ".dsi":
		return "Nintendo DS"
	case ".3ds", ".cci", ".cxi", ".3dsx", ".cia":
		return "Nintendo 3DS"
	case ".nsp", ".xci", ".nro", ".nca", ".nso":
		return "Nintendo Switch"
	case ".sfc", ".smc":
		return "Super Nintendo"
	case ".nes":
		return "NES"
	case ".n64", ".z64", ".v64":
		return "Nintendo 64"
	case ".md", ".gen":
		return "Mega Drive"
	case ".sms":
		return "Master System"
	case ".rvz", ".wbfs", ".gcm", ".gcz", ".dol":
		return "GameCube / Wii"
	case ".pkg", ".self", ".edat":
		return "PlayStation 3"
	case ".elf":
		return "PlayStation 2"
	case ".pbp", ".cso":
		return "PSP / PS1"
	case ".chd", ".cue", ".bin":
		return "PlayStation / Disco"
	case ".iso":
		return "ISO / Console"
	case ".wad", ".ipk3", ".pk3":
		return "DOOM / Freedoom"
	case ".exe":
		return "PC (Windows / Wine)"
	case ".mkv", ".mp4", ".webm", ".avi", ".mov", ".m4v", ".ts", ".wmv":
		return "Vídeo"
	case ".mp3", ".flac", ".ogg", ".wav", ".aac", ".m4a", ".opus":
		return "Áudio"
	default:
		return "Arquivo"
	}
}

// SelectBestEmulator escolhe automaticamente o melhor emulador/player instalado para a extensão do arquivo.
func SelectBestEmulator(ext string, emulators []config.EmulatorInfo) (config.EmulatorInfo, error) {
	return SelectBestEmulatorForPath("", ext, emulators)
}

// SelectBestEmulatorForPath considera também a pasta de origem (ex.: PS2, PS3, 3DS, Switch, GameCube-Wii, Doom-WADs).
func SelectBestEmulatorForPath(relPath, ext string, emulators []config.EmulatorInfo) (config.EmulatorInfo, error) {
	ext = strings.ToLower(strings.TrimSpace(ext))
	preferredOrder := []string{}

	switch folderHintFromPath(relPath) {
	case "ps3":
		preferredOrder = append(preferredOrder, "rpcs3")
	case "ps2":
		preferredOrder = append(preferredOrder, "pcsx2")
	case "ps1":
		preferredOrder = append(preferredOrder, "duckstation", "retroarch")
	case "psp":
		preferredOrder = append(preferredOrder, "ppsspp")
	case "gamecube":
		preferredOrder = append(preferredOrder, "dolphin")
	case "3ds":
		preferredOrder = append(preferredOrder, "azahar")
	case "nds":
		preferredOrder = append(preferredOrder, "melonds", "retroarch")
	case "switch":
		preferredOrder = append(preferredOrder, "ryujinx")
	case "doom":
		preferredOrder = append(preferredOrder, "gzdoom", "retroarch")
	case "gba":
		preferredOrder = append(preferredOrder, "mgba", "retroarch")
	case "pc":
		preferredOrder = append(preferredOrder, "native_pc", "wine")
	}

	switch ext {
	case ".exe":
		preferredOrder = append(preferredOrder, "native_pc", "wine")
	case ".gba", ".gbc", ".gb":
		preferredOrder = append(preferredOrder, "mgba", "retroarch")
	case ".nds", ".dsi":
		preferredOrder = append(preferredOrder, "melonds", "retroarch")
	case ".3ds", ".cci", ".cxi", ".3dsx", ".cia":
		preferredOrder = append(preferredOrder, "azahar")
	case ".nsp", ".xci", ".nro", ".nca", ".nso":
		preferredOrder = append(preferredOrder, "ryujinx")
	case ".pkg", ".self", ".edat":
		preferredOrder = append(preferredOrder, "rpcs3")
	case ".elf":
		preferredOrder = append(preferredOrder, "pcsx2")
	case ".rvz", ".wbfs", ".gcm", ".gcz", ".dol":
		preferredOrder = append(preferredOrder, "dolphin", "retroarch")
	case ".pbp", ".cso":
		preferredOrder = append(preferredOrder, "ppsspp", "duckstation", "pcsx2", "retroarch")
	case ".chd", ".cue", ".bin":
		preferredOrder = append(preferredOrder, "pcsx2", "duckstation", "rpcs3", "retroarch")
	case ".iso":
		preferredOrder = append(preferredOrder, "pcsx2", "dolphin", "duckstation", "ppsspp", "retroarch", "vlc")
	case ".wad", ".ipk3", ".pk3":
		preferredOrder = append(preferredOrder, "gzdoom", "retroarch")
	case ".sfc", ".smc", ".nes", ".n64", ".z64", ".v64", ".md", ".gen", ".sms":
		preferredOrder = append(preferredOrder, "retroarch")
	case ".mkv", ".mp4", ".webm", ".avi", ".mov", ".m4v", ".ts", ".wmv", ".mp3", ".flac", ".ogg", ".wav", ".aac", ".m4a", ".opus":
		preferredOrder = append(preferredOrder, "mpv", "vlc")
	}

	byID := make(map[string]config.EmulatorInfo, len(emulators))
	for _, e := range emulators {
		byID[strings.ToLower(e.ID)] = e
	}
	for _, id := range preferredOrder {
		if e, ok := byID[id]; ok && e.Installed {
			return e, nil
		}
	}
	for _, e := range emulators {
		if !e.Installed || (e.Category != "emulator" && e.Category != "player") {
			continue
		}
		for _, supported := range e.Extensions {
			if strings.EqualFold(supported, ext) {
				return e, nil
			}
		}
	}
	for _, e := range emulators {
		if e.Installed && (e.Category == "emulator" || e.Category == "player") {
			return e, nil
		}
	}
	return config.EmulatorInfo{}, fmt.Errorf("nenhum emulador ou player compatível com %s está instalado neste dispositivo", ext)
}

// LaunchEmulator inicia um emulador ou player detectado de forma segura (sem shell, whitelist estrita).
func LaunchEmulator(emulatorID, target string) error {
	return LaunchEmulatorWithSaveDir(emulatorID, target, "")
}

// LaunchEmulatorWithSaveDir inicia um emulador ou player configurando automaticamente a pasta de saves quando suportado.
func LaunchEmulatorWithSaveDir(emulatorID, target, saveDir string) error {
	id := strings.ToLower(strings.TrimSpace(emulatorID))
	target = strings.TrimSpace(target)
	saveDir = strings.TrimSpace(saveDir)
	if target == "" || strings.ContainsRune(target, '\x00') {
		return errors.New("arquivo ou URL alvo inválido")
	}
	if strings.HasPrefix(target, "-") {
		return errors.New("caminho alvo inválido (não pode iniciar com '-')")
	}

	var spec *emulatorSpec
	for i := range knownEmulators {
		if knownEmulators[i].ID == id {
			spec = &knownEmulators[i]
			break
		}
	}
	if spec == nil || spec.BuildArgs == nil {
		return fmt.Errorf("emulador/player %q não é executável diretamente", emulatorID)
	}

	isHTTP := strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://")
	if !isHTTP {
		clean := filepath.Clean(target)
		if _, err := os.Stat(clean); err != nil {
			return fmt.Errorf("arquivo local não encontrado: %w", err)
		}
		target = clean
	} else if spec.Category == "emulator" {
		// Emuladores clássicos exigem arquivo local ou caminho montado via WebDAV/rclone
		return errors.New("este emulador precisa de um caminho de arquivo local ou montado via WebDAV/rclone (não URL HTTP direta)")
	}

	// Execução nativa de jogos .exe no Windows (sem Wine!)
	if id == "native_pc" {
		if runtime.GOOS != "windows" {
			return errors.New("execução nativa .exe disponível apenas no Windows (use Wine no Linux/macOS)")
		}
		if isHTTP {
			return errors.New("jogos de PC precisam de caminho local ou montado no disco virtual")
		}
		cmd := exec.Command(target)
		cmd.Dir = filepath.Dir(target)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("falha ao iniciar %s: %w", filepath.Base(target), err)
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}

	_, binPath := findEmulatorBinary(spec.Binaries)
	if binPath == "" {
		return fmt.Errorf("%s não está instalado no sistema (binários verificados: %s)", spec.Name, strings.Join(spec.Binaries, ", "))
	}

	if err := checkEmulatorPrerequisites(id, binPath); err != nil {
		return err
	}

	args := spec.BuildArgs(target)
	// Configura automaticamente a pasta de saves do jogador ativo quando o emulador suporta via CLI (essencial para ROMs 100% nuvem read-only)
	if saveDir != "" && !strings.ContainsRune(saveDir, '\x00') {
		if err := os.MkdirAll(saveDir, 0o755); err == nil {
			switch id {
			case "mgba":
				args = append([]string{
					"-C", "savegamePath=" + saveDir,
					"-C", "savestatePath=" + saveDir,
				}, args...)
			case "gzdoom":
				args = append([]string{"-savedir", saveDir}, args...)
			}
		}
	}
	launchBin := binPath
	launchArgs := args
	if runtime.GOOS == "linux" && spec.Category == "emulator" {
		if gmBin, gErr := exec.LookPath("gamemoderun"); gErr == nil && gmBin != "" {
			launchArgs = append([]string{binPath}, args...)
			launchBin = gmBin
		}
	}
	cmd := exec.Command(launchBin, launchArgs...)
	cmd.Env = applyGPUHybridEnv(emulatorLaunchEnv(binPath, os.Environ()), DetectGPUCapabilities())
	if id == "wine" && !isHTTP {
		// Jogos de PC precisam do diretório de trabalho na pasta do .exe para localizar DLLs e assets (inclusive via FUSE 100% nuvem)
		gameDir := filepath.Dir(target)
		cmd.Dir = gameDir
		cmd.Env = prepareWineEnvForTarget(binPath, target, gameDir, cmd.Env)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("falha ao iniciar %s: %w", spec.Name, err)
	}
	// Libera recursos do processo filho em background para evitar zumbis
	go func() { _ = cmd.Wait() }()
	return nil
}

// isPE32Executable lê o cabeçalho PE de um executável Windows (.exe) e retorna true se for 32-bit (PE32, magic 0x010b)
// e false se for 64-bit (PE32+, magic 0x020b) ou desconhecido.
func isPE32Executable(exePath string) bool {
	if exePath == "" {
		return false
	}
	f, err := os.Open(exePath)
	if err != nil {
		return false
	}
	defer f.Close()

	var dos [64]byte
	if _, err := f.ReadAt(dos[:], 0); err != nil || dos[0] != 'M' || dos[1] != 'Z' {
		return false
	}
	peOff := int64(uint32(dos[60]) | uint32(dos[61])<<8 | uint32(dos[62])<<16 | uint32(dos[63])<<24)
	if peOff <= 0 || peOff > 4*1024*1024 {
		return false
	}
	var hdr [26]byte
	if _, err := f.ReadAt(hdr[:], peOff); err != nil {
		return false
	}
	if hdr[0] != 'P' || hdr[1] != 'E' || hdr[2] != 0 || hdr[3] != 0 {
		return false
	}
	// Optional Header começa em peOff + 4 (sig) + 20 (COFF header) = peOff + 24
	magic := uint16(hdr[24]) | uint16(hdr[25])<<8
	return magic == 0x010b // PE32 (32-bit); 0x020b = PE32+ (64-bit)
}

// prepareWineEnv mantém compatibilidade com testes existentes chamando prepareWineEnvForTarget.
func prepareWineEnv(wineBin, gameDir string, baseEnv []string) []string {
	return prepareWineEnvForTarget(wineBin, "", gameDir, baseEnv)
}

// applyGPUHybridEnv ativa automaticamente a GPU dedicada (NVIDIA PRIME / AMD DRI_PRIME)
// em notebooks híbridos no Linux para emuladores e Wine.
func applyGPUHybridEnv(baseEnv []string, gpu GPUCapabilities) []string {
	if runtime.GOOS != "linux" || !gpu.IsHybridGPU || !gpu.HasDedicatedGPU {
		return baseEnv
	}
	env := make([]string, len(baseEnv))
	copy(env, baseEnv)
	switch gpu.DedicatedVendor {
	case "nvidia":
		if getEnvValue(env, "__NV_PRIME_RENDER_OFFLOAD") == "" {
			env = setEnvValue(env, "__NV_PRIME_RENDER_OFFLOAD", "1")
		}
		if getEnvValue(env, "__GLX_VENDOR_LIBRARY_NAME") == "" {
			env = setEnvValue(env, "__GLX_VENDOR_LIBRARY_NAME", "nvidia")
		}
		if getEnvValue(env, "__VK_LAYER_NV_optimus") == "" {
			env = setEnvValue(env, "__VK_LAYER_NV_optimus", "NVIDIA_only")
		}
	case "amd":
		if getEnvValue(env, "DRI_PRIME") == "" {
			env = setEnvValue(env, "DRI_PRIME", "1")
		}
	}
	return env
}

// prepareWineEnvForTarget garante um WINEPREFIX dedicado e íntegro (com suporte 32-bit/WoW64 quando disponível),
// ajusta automaticamente o backend gráfico conforme a GPU real (Vulkan vs OpenGL, PRIME híbrido, Fsync do kernel)
// e arquitetura do executável (PE32 32-bit vs PE32+ 64-bit), além de overrides (n,b) para DLLs locais.
func prepareWineEnvForTarget(wineBin, targetExe, gameDir string, baseEnv []string) []string {
	gpu := DetectGPUCapabilities()
	return prepareWineEnvWithGPU(wineBin, targetExe, gameDir, runtime.GOOS, gpu, baseEnv)
}

func prepareWineEnvWithGPU(wineBin, targetExe, gameDir, targetOS string, gpu GPUCapabilities, baseEnv []string) []string {
	env := applyGPUHybridEnv(baseEnv, gpu)

	if targetOS == "windows" {
		return env
	}

	prefix := getEnvValue(env, "WINEPREFIX")
	if prefix == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if targetOS == "darwin" {
				prefix = filepath.Join(home, "Library", "Application Support", "DriveSync", "wineprefix")
			} else {
				prefix = filepath.Join(home, ".local", "share", "drivesync", "wineprefix")
			}
			env = setEnvValue(env, "WINEPREFIX", prefix)
		}
	}
	if prefix != "" {
		ensureHealthyWinePrefix(wineBin, prefix, env)
	}

	// Otimizações de desempenho e estabilidade no Wine adaptadas à GPU e kernel reais:
	if getEnvValue(env, "WINEDEBUG") == "" {
		env = setEnvValue(env, "WINEDEBUG", "-all")
	}
	if getEnvValue(env, "FNA3D_FORCE_DRIVER") == "" {
		env = setEnvValue(env, "FNA3D_FORCE_DRIVER", "OpenGL")
	}
	useOpenGLFallback := !gpu.HasVulkan || gpu.IsSoftwareRenderer || gpu.RecommendedWineD3D == "gl"
	if targetOS == "linux" {
		if getEnvValue(env, "WINEESYNC") == "" {
			env = setEnvValue(env, "WINEESYNC", "1")
		}
		// Só habilita Fsync se o kernel realmente suporta futex_waitv (Linux 5.16+)
		if gpu.SupportsFsync && getEnvValue(env, "WINEFSYNC") == "" {
			env = setEnvValue(env, "WINEFSYNC", "1")
		}
		if getEnvValue(env, "STAGING_SHARED_MEMORY") == "" {
			env = setEnvValue(env, "STAGING_SHARED_MEMORY", "1")
		}
		// Cache de shaders persistente de 2 GiB isolado por fabricante de GPU
		if getEnvValue(env, "MESA_SHADER_CACHE_MAX_SIZE") == "" {
			env = setEnvValue(env, "MESA_SHADER_CACHE_MAX_SIZE", "2G")
		}
		if getEnvValue(env, "MESA_SHADER_CACHE_DIR") == "" {
			if home, hErr := os.UserHomeDir(); hErr == nil && home != "" {
				vendorDir := gpu.PrimaryVendor
				if vendorDir == "" {
					vendorDir = "default"
				}
				shaderDir := filepath.Join(home, ".cache", "drivesync", "shaders", vendorDir)
				if os.MkdirAll(shaderDir, 0o755) == nil {
					env = setEnvValue(env, "MESA_SHADER_CACHE_DIR", shaderDir)
				}
			}
		}
		if !useOpenGLFallback {
			// Vulkan suportado: reduz input lag de VSync FIFO e habilita cache de estado DXVK
			if getEnvValue(env, "MESA_VK_WSI_PRESENT_MODE") == "" {
				env = setEnvValue(env, "MESA_VK_WSI_PRESENT_MODE", "mailbox")
			}
			if getEnvValue(env, "DXVK_STATE_CACHE") == "" {
				env = setEnvValue(env, "DXVK_STATE_CACHE", "1")
			}
		}
		// Baixa latência de áudio/input no PipeWire e PulseAudio
		if getEnvValue(env, "PIPEWIRE_LATENCY") == "" {
			env = setEnvValue(env, "PIPEWIRE_LATENCY", "256/48000")
		}
		if getEnvValue(env, "PULSE_LATENCY_MSEC") == "" {
			env = setEnvValue(env, "PULSE_LATENCY_MSEC", "30")
		}
		if getEnvValue(env, "SDL_VIDEO_MINIMIZE_ON_FOCUS_LOSS") == "" {
			env = setEnvValue(env, "SDL_VIDEO_MINIMIZE_ON_FOCUS_LOSS", "0")
		}
	}
	if useOpenGLFallback || (targetExe != "" && isPE32Executable(targetExe)) {
		if getEnvValue(env, "WINE_D3D_CONFIG") == "" {
			env = setEnvValue(env, "WINE_D3D_CONFIG", "renderer=gl")
		}
		if targetOS == "linux" && getEnvValue(env, "mesa_glthread") == "" {
			env = setEnvValue(env, "mesa_glthread", "true")
		}
	}
	if targetExe != "" && isPE32Executable(targetExe) {
		if getEnvValue(env, "WINE_LARGE_ADDRESS_AWARE") == "" {
			env = setEnvValue(env, "WINE_LARGE_ADDRESS_AWARE", "1")
		}
	}

	if overrides := detectLocalWineDLLOverrides(gameDir); overrides != "" {
		existing := strings.TrimSpace(getEnvValue(env, "WINEDLLOVERRIDES"))
		if existing != "" {
			env = setEnvValue(env, "WINEDLLOVERRIDES", existing+";"+overrides)
		} else {
			env = setEnvValue(env, "WINEDLLOVERRIDES", overrides)
		}
	}
	return env
}

func getEnvValue(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return strings.TrimPrefix(kv, prefix)
		}
	}
	return ""
}

func setEnvValue(env []string, key, value string) []string {
	prefix := key + "="
	for i, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

func wineSystemHasWoW64() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	for _, p := range []string{"/usr/lib/wine/i386-windows", "/usr/lib32/wine", "/usr/lib/i386-linux-gnu/wine"} {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

func isWinePrefixHealthy(prefix string) bool {
	if prefix == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(prefix, "drive_c", "windows", "system32", "kernel32.dll")); err != nil {
		return false
	}
	if wineSystemHasWoW64() {
		if _, err := os.Stat(filepath.Join(prefix, "drive_c", "windows", "syswow64", "kernel32.dll")); err != nil {
			return false
		}
	}
	return true
}

func ensureHealthyWinePrefix(wineBin, prefix string, baseEnv []string) {
	if isWinePrefixHealthy(prefix) {
		return
	}
	_ = os.MkdirAll(filepath.Dir(prefix), 0o755)

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	siblingBoot := filepath.Join(filepath.Dir(wineBin), "wineboot")
	if st, err := os.Stat(siblingBoot); err == nil && !st.IsDir() {
		cmd = exec.CommandContext(ctx, siblingBoot, "-u")
	} else if wb, err := exec.LookPath("wineboot"); err == nil {
		cmd = exec.CommandContext(ctx, wb, "-u")
	} else {
		cmd = exec.CommandContext(ctx, wineBin, "wineboot", "-u")
	}
	bootEnv := make([]string, len(baseEnv))
	copy(bootEnv, baseEnv)
	bootEnv = setEnvValue(bootEnv, "WINEPREFIX", prefix)
	// Evita diálogos interativos de download do Mono/Gecko durante a criação automática do prefixo
	bootEnv = setEnvValue(bootEnv, "WINEDLLOVERRIDES", "mscoree,mshtml=")
	cmd.Env = bootEnv
	_ = cmd.Run()
}

func detectLocalWineDLLOverrides(gameDir string) string {
	if gameDir == "" {
		return ""
	}
	entries, err := os.ReadDir(gameDir)
	if err != nil {
		return ""
	}
	knownWrappers := map[string]string{
		"dinput.dll":      "dinput",
		"dinput8.dll":     "dinput8",
		"d3d8.dll":        "d3d8",
		"d3d9.dll":        "d3d9",
		"ddraw.dll":       "ddraw",
		"dsound.dll":      "dsound",
		"dxgi.dll":        "dxgi",
		"version.dll":     "version",
		"winhttp.dll":     "winhttp",
		"winmm.dll":       "winmm",
		"xinput1_3.dll":   "xinput1_3",
		"xinput1_4.dll":   "xinput1_4",
		"xinput9_1_0.dll": "xinput9_1_0",
	}
	found := []string{}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		if mod, ok := knownWrappers[strings.ToLower(ent.Name())]; ok {
			found = append(found, mod)
		}
	}
	if len(found) == 0 {
		return ""
	}
	sort.Strings(found)
	return strings.Join(found, ",") + "=n,b"
}

// checkEmulatorPrerequisites verifica arquivos obrigatórios do console (chaves/BIOS/firmware)
// em Linux, Windows e macOS antes de lançar o emulador, devolvendo uma orientação clara.
func checkEmulatorPrerequisites(emulatorID, binPath string) error {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	binDir := ""
	if binPath != "" {
		binDir = filepath.Dir(binPath)
	}
	appData := os.Getenv("APPDATA")
	localAppData := os.Getenv("LOCALAPPDATA")

	switch strings.ToLower(strings.TrimSpace(emulatorID)) {
	case "ryujinx":
		keyPaths := []string{}
		switch runtime.GOOS {
		case "windows":
			if appData != "" {
				keyPaths = append(keyPaths, filepath.Join(appData, "Ryujinx", "system", "prod.keys"))
			}
			if localAppData != "" {
				keyPaths = append(keyPaths, filepath.Join(localAppData, "DriveSync", "emulators", "ryujinx", "portable", "system", "prod.keys"))
			}
			if binDir != "" {
				keyPaths = append(keyPaths, filepath.Join(binDir, "portable", "system", "prod.keys"))
			}
		case "darwin":
			keyPaths = append(keyPaths,
				filepath.Join(home, "Library", "Application Support", "Ryujinx", "system", "prod.keys"),
				filepath.Join(home, ".config", "Ryujinx", "system", "prod.keys"),
			)
		default:
			keyPaths = append(keyPaths,
				filepath.Join(home, ".config", "Ryujinx", "system", "prod.keys"),
				filepath.Join(home, ".var", "app", "io.github.ryubing.Ryujinx", "config", "Ryujinx", "system", "prod.keys"),
				filepath.Join(home, ".local", "share", "Ryujinx", "system", "prod.keys"),
			)
		}
		for _, kp := range keyPaths {
			if st, err := os.Stat(kp); err == nil && !st.IsDir() && st.Size() > 0 {
				return nil
			}
		}
		if len(keyPaths) > 0 {
			return fmt.Errorf("Ryujinx precisa do arquivo prod.keys do seu Nintendo Switch em %s para iniciar jogos", keyPaths[0])
		}
	case "pcsx2":
		dirs := []string{}
		switch runtime.GOOS {
		case "windows":
			dirs = append(dirs, filepath.Join(home, "Documents", "PCSX2", "bios"))
			if appData != "" {
				dirs = append(dirs, filepath.Join(appData, "PCSX2", "bios"))
			}
			if localAppData != "" {
				dirs = append(dirs, filepath.Join(localAppData, "DriveSync", "emulators", "pcsx2", "bios"))
			}
			if binDir != "" {
				dirs = append(dirs, filepath.Join(binDir, "bios"))
			}
		case "darwin":
			dirs = append(dirs,
				filepath.Join(home, "Library", "Application Support", "PCSX2", "bios"),
				filepath.Join(home, ".config", "PCSX2", "bios"),
			)
		default:
			dirs = append(dirs,
				filepath.Join(home, ".config", "PCSX2", "bios"),
				filepath.Join(home, ".var", "app", "net.pcsx2.PCSX2", "config", "PCSX2", "bios"),
			)
		}
		for _, d := range dirs {
			if dirHasAnyFileWithExt(d, ".bin", ".rom", ".rom1", ".rom2", ".nvm", ".mec") {
				return nil
			}
		}
		if len(dirs) > 0 {
			return fmt.Errorf("PCSX2 precisa de uma BIOS do PlayStation 2 (ex.: scph*.bin) na pasta %s para iniciar jogos", dirs[0])
		}
	case "duckstation":
		dirs := []string{}
		switch runtime.GOOS {
		case "windows":
			dirs = append(dirs, filepath.Join(home, "Documents", "DuckStation", "bios"))
			if localAppData != "" {
				dirs = append(dirs, filepath.Join(localAppData, "DriveSync", "emulators", "duckstation", "bios"))
			}
			if binDir != "" {
				dirs = append(dirs, filepath.Join(binDir, "bios"))
			}
		case "darwin":
			dirs = append(dirs,
				filepath.Join(home, "Library", "Application Support", "DuckStation", "bios"),
				filepath.Join(home, ".local", "share", "duckstation", "bios"),
			)
		default:
			dirs = append(dirs,
				filepath.Join(home, ".local", "share", "duckstation", "bios"),
				filepath.Join(home, ".config", "duckstation", "bios"),
				filepath.Join(home, ".var", "app", "org.duckstation.DuckStation", "config", "duckstation", "bios"),
			)
		}
		for _, d := range dirs {
			if dirHasAnyFileWithExt(d, ".bin", ".rom") {
				return nil
			}
		}
		if len(dirs) > 0 {
			return fmt.Errorf("DuckStation precisa de uma BIOS do PlayStation 1 (ex.: scph5501.bin) em %s", dirs[0])
		}
	case "rpcs3":
		flashDirs := []string{}
		switch runtime.GOOS {
		case "windows":
			if localAppData != "" {
				flashDirs = append(flashDirs, filepath.Join(localAppData, "DriveSync", "emulators", "rpcs3", "dev_flash"))
			}
			if appData != "" {
				flashDirs = append(flashDirs, filepath.Join(appData, "rpcs3", "dev_flash"))
			}
			if binDir != "" {
				flashDirs = append(flashDirs, filepath.Join(binDir, "dev_flash"))
			}
		case "darwin":
			flashDirs = append(flashDirs,
				filepath.Join(home, "Library", "Application Support", "rpcs3", "dev_flash"),
				filepath.Join(home, ".config", "rpcs3", "dev_flash"),
			)
		default:
			flashDirs = append(flashDirs,
				filepath.Join(home, ".var", "app", "net.rpcs3.RPCS3", "config", "rpcs3", "dev_flash"),
				filepath.Join(home, ".config", "rpcs3", "dev_flash"),
			)
		}
		for _, fd := range flashDirs {
			if entries, err := os.ReadDir(fd); err == nil && len(entries) > 0 {
				return nil
			}
		}
		return fmt.Errorf("RPCS3 precisa do firmware oficial do PS3 (PS3UPDAT.PUP) instalado via File > Install Firmware")
	}
	return nil
}

func dirHasAnyFileWithExt(dir string, exts ...string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(ent.Name()))
		for _, want := range exts {
			if ext == want {
				return true
			}
		}
	}
	return false
}

func isAppImagePath(binPath string) bool {
	if strings.HasSuffix(strings.ToLower(binPath), ".appimage") {
		return true
	}
	if resolved, err := filepath.EvalSymlinks(binPath); err == nil {
		if strings.HasSuffix(strings.ToLower(resolved), ".appimage") {
			return true
		}
	}
	return false
}

func hasLibFuse2() bool {
	if runtime.GOOS != "linux" {
		return true
	}
	for _, p := range []string{
		"/usr/lib/libfuse.so.2",
		"/usr/lib64/libfuse.so.2",
		"/lib/x86_64-linux-gnu/libfuse.so.2",
		"/usr/lib/x86_64-linux-gnu/libfuse.so.2",
		"/lib/libfuse.so.2",
	} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// emulatorLaunchEnv injeta APPIMAGE_EXTRACT_AND_RUN=1 no Linux sem libfuse2 quando o emulador é um AppImage,
// garantindo funcionamento em 1 clique no Arch/Ubuntu 24.04+/Fedora sem exigir instalação de pacotes root.
func emulatorLaunchEnv(binPath string, baseEnv []string) []string {
	env := make([]string, len(baseEnv))
	copy(env, baseEnv)
	if runtime.GOOS == "linux" && isAppImagePath(binPath) && !hasLibFuse2() {
		hasFlag := false
		for _, kv := range env {
			if strings.HasPrefix(kv, "APPIMAGE_EXTRACT_AND_RUN=") {
				hasFlag = true
				break
			}
		}
		if !hasFlag {
			env = append(env, "APPIMAGE_EXTRACT_AND_RUN=1")
		}
	}
	return env
}
