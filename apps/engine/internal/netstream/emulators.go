package netstream

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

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
		Binaries:   []string{"pcsx2-qt", "pcsx2"},
		Category:   "emulator",
		Extensions: []string{".iso", ".chd", ".cso", ".gz", ".bin"},
		Guide:      "Monte a pasta via WebDAV/rclone mount (ou aponte o caminho local) e abra o .iso/.chd no PCSX2. Ative o Prefetch de cabeçalho de 2 MiB para boot imediato.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "duckstation",
		Name:       "DuckStation (PlayStation 1)",
		Binaries:   []string{"duckstation-qt", "duckstation"},
		Category:   "emulator",
		Extensions: []string{".chd", ".cue", ".bin", ".iso", ".pbp"},
		Guide:      "Compatível com ISOs/CHDs montados via WebDAV ou pastas locais sincronizadas.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "dolphin",
		Name:       "Dolphin (GameCube / Wii)",
		Binaries:   []string{"dolphin-emu", "dolphin"},
		Category:   "emulator",
		Extensions: []string{".iso", ".rvz", ".wbfs", ".gcm", ".gcz"},
		Guide:      "Execute direto com -e <arquivo.iso|rvz> a partir do ponto de montagem WebDAV/rclone ou pasta local.",
		BuildArgs:  func(target string) []string { return []string{"-e", target} },
	},
	{
		ID:         "ppsspp",
		Name:       "PPSSPP (PlayStation Portable)",
		Binaries:   []string{"PPSSPPSDL", "ppsspp", "PPSSPPQt"},
		Category:   "emulator",
		Extensions: []string{".iso", ".cso", ".pbp"},
		Guide:      "Carrega ISOs/CSOs de PSP com seek rápido via HTTP Byte-Range montado em disco virtual.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "mgba",
		Name:       "mGBA (Game Boy Advance / GB / GBC)",
		Binaries:   []string{"mgba-qt", "mgba", "mGBA"},
		Category:   "emulator",
		Extensions: []string{".gba", ".gbc", ".gb", ".zip", ".7z"},
		Guide:      "Emulador leve e portátil de Game Boy Advance. Configure a pasta de saves em Ferramentas > Configurações > Caminhos para Saves/<seu-jogador>/.",
		BuildArgs:  func(target string) []string { return []string{target} },
	},
	{
		ID:         "retroarch",
		Name:       "RetroArch (Multi-Console)",
		Binaries:   []string{"retroarch"},
		Category:   "emulator",
		Extensions: []string{".iso", ".chd", ".cue", ".zip", ".7z", ".sfc", ".nes", ".gba", ".n64"},
		Guide:      "Use o ponto de montagem WebDAV/rclone como diretório de ROMs no RetroArch.",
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
		Guide:      "Monta o servidor HTTP/WebDAV do DriveSync como pasta local com cache VFS otimizado para ISOs de 4 GB.",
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

// DetectEmulators inspeciona o PATH do sistema para localizar emuladores, players e ferramentas de montagem.
func DetectEmulators(baseURL, webdavURL string) []config.EmulatorInfo {
	if baseURL == "" {
		baseURL = "http://127.0.0.1:47832"
	}
	if webdavURL == "" {
		webdavURL = baseURL + "/dav/"
	}
	out := make([]config.EmulatorInfo, 0, len(knownEmulators))
	for _, spec := range knownEmulators {
		var foundBin, foundPath string
		for _, bin := range spec.Binaries {
			if p, err := exec.LookPath(bin); err == nil {
				foundBin = bin
				foundPath = p
				break
			}
		}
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
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/<jogo>.iso`, bin)
	case "dolphin":
		return fmt.Sprintf(`%s -e ~/DriveSync-Stream/<pasta>/<jogo>.rvz`, bin)
	case "ppsspp":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/<jogo>.iso`, bin)
	case "mgba":
		return fmt.Sprintf(`%s ~/DriveSync-Stream/<pasta>/<jogo>.gba`, bin)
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
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".gba":
		return "Game Boy Advance"
	case ".gbc":
		return "Game Boy Color"
	case ".gb":
		return "Game Boy"
	case ".nds":
		return "Nintendo DS"
	case ".sfc", ".smc":
		return "Super Nintendo"
	case ".nes":
		return "NES"
	case ".n64", ".z64":
		return "Nintendo 64"
	case ".md":
		return "Mega Drive"
	case ".sms":
		return "Master System"
	case ".rvz", ".wbfs", ".gcm", ".gcz":
		return "GameCube / Wii"
	case ".pbp", ".cso":
		return "PSP / PS1"
	case ".chd", ".cue", ".bin":
		return "PlayStation / Disco"
	case ".iso":
		return "ISO / Console"
	case ".nsp", ".xci":
		return "Nintendo Switch"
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
	ext = strings.ToLower(strings.TrimSpace(ext))
	preferredOrder := []string{}
	switch ext {
	case ".gba", ".gbc", ".gb":
		preferredOrder = []string{"mgba", "retroarch"}
	case ".rvz", ".wbfs", ".gcm", ".gcz":
		preferredOrder = []string{"dolphin", "retroarch"}
	case ".pbp", ".cso":
		preferredOrder = []string{"ppsspp", "duckstation", "pcsx2", "retroarch"}
	case ".chd", ".cue", ".bin":
		preferredOrder = []string{"pcsx2", "duckstation", "retroarch"}
	case ".iso":
		preferredOrder = []string{"pcsx2", "dolphin", "duckstation", "ppsspp", "retroarch", "vlc"}
	case ".nds", ".sfc", ".smc", ".nes", ".n64", ".z64", ".md", ".sms":
		preferredOrder = []string{"retroarch", "mgba"}
	case ".mkv", ".mp4", ".webm", ".avi", ".mov", ".m4v", ".ts", ".wmv", ".mp3", ".flac", ".ogg", ".wav", ".aac", ".m4a", ".opus":
		preferredOrder = []string{"mpv", "vlc"}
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

	var binPath string
	for _, bin := range spec.Binaries {
		if p, err := exec.LookPath(bin); err == nil {
			binPath = p
			break
		}
	}
	if binPath == "" {
		return fmt.Errorf("%s não está instalado no sistema (binários verificados: %s)", spec.Name, strings.Join(spec.Binaries, ", "))
	}

	args := spec.BuildArgs(target)
	// No mGBA, injeta automaticamente o diretório de saves do jogador ativo para funcionar mesmo com ROM 100% nuvem (read-only)
	if id == "mgba" && saveDir != "" && !strings.ContainsRune(saveDir, '\x00') {
		if err := os.MkdirAll(saveDir, 0o755); err == nil {
			args = append([]string{
				"-C", "savegamePath=" + saveDir,
				"-C", "savestatePath=" + saveDir,
			}, args...)
		}
	}
	cmd := exec.Command(binPath, args...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("falha ao iniciar %s: %w", spec.Name, err)
	}
	// Libera recursos do processo filho em background para evitar zumbis
	go func() { _ = cmd.Wait() }()
	return nil
}
