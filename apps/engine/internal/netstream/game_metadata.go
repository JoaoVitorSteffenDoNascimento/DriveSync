package netstream

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GameCompatibility descreve o diagnóstico automático de compatibilidade de um jogo com o PC atual.
type GameCompatibility struct {
	Tier               string   `json:"tier"` // optimal | playable | heavy | incompatible
	Label              string   `json:"label"`
	Reason             string   `json:"reason"`
	RecommendedBackend string   `json:"recommendedBackend"`
	Warnings           []string `json:"warnings,omitempty"`
}

// GameMetadata reúne capa HD, banner hero, sinopse, gêneros e requisitos reais do jogo.
type GameMetadata struct {
	Slug                 string            `json:"slug"`
	Title                string            `json:"title"`
	Platform             string            `json:"platform"`
	Source               string            `json:"source"` // steam | wikipedia | builtin
	SteamAppID           int               `json:"steamAppId,omitempty"`
	Summary              string            `json:"summary,omitempty"`
	Developer            string            `json:"developer,omitempty"`
	Publisher            string            `json:"publisher,omitempty"`
	ReleaseDate          string            `json:"releaseDate,omitempty"`
	Genres               []string          `json:"genres,omitempty"`
	CoverURL             string            `json:"coverUrl,omitempty"`
	HeroURL              string            `json:"heroUrl,omitempty"`
	CoverLocalPath       string            `json:"coverLocalPath,omitempty"`
	HeroLocalPath        string            `json:"heroLocalPath,omitempty"`
	MinRAMMB             int64             `json:"minRamMb"`
	RecRAMMB             int64             `json:"recRamMb,omitempty"`
	MinCPUCores          int               `json:"minCpuCores"`
	MinStorageGB         int               `json:"minStorageGb,omitempty"`
	RequiresAVX2         bool              `json:"requiresAvx2"`
	RequiresVulkan       bool              `json:"requiresVulkan"`
	RequiresDedicatedGPU bool              `json:"requiresDedicatedGpu"`
	MinRequirementsText  string            `json:"minRequirementsText,omitempty"`
	RecRequirementsText  string            `json:"recRequirementsText,omitempty"`
	UpdatedAt            string            `json:"updatedAt"`
	Compatibility        GameCompatibility `json:"compatibility"`
}

var knownSteamAppIDs = map[string]int{
	"fallout 1":                       38400,
	"fallout":                         38400,
	"fallout 2":                       38410,
	"counter strike 1.6":              10,
	"counter-strike 1.6":              10,
	"cs 1.6":                          10,
	"grand theft auto san andreas":    12120,
	"gta san andreas":                 12120,
	"dark souls remastered":           570940,
	"dead cells":                      588650,
	"hollow knight":                   367520,
	"hollow knight silksong":          1030300,
	"celeste":                         504230,
	"undertale":                       391540,
	"devil may cry 3 special edition": 6550,
	"the binding of isaac repentance": 250900,
	"castle crashers":                 204360,
}

var knownConsoleCovers = map[string]string{
	"shadow of the colossus": "https://upload.wikimedia.org/wikipedia/en/f/f8/Shadow_of_the_Colossus_%282005%29_cover.jpg",
	"demons souls":           "https://upload.wikimedia.org/wikipedia/en/9/91/Demon%27s_Souls_Cover.jpg",
	"demon's souls":          "https://upload.wikimedia.org/wikipedia/en/9/91/Demon%27s_Souls_Cover.jpg",
}

var (
	metaMu       sync.Mutex
	metaInFlight = map[string]chan struct{}{}
	metaHTTP     = &http.Client{Timeout: 10 * time.Second}
	reHTMLTags   = regexp.MustCompile(`<[^>]+>`)
	reNonAlnum   = regexp.MustCompile(`[^a-z0-9]+`)
	reRegionTags = regexp.MustCompile(`(?i)\s*\((?:USA|EUR|Europe|Japan|JPN|World|Brazil|BR|Rev\s*\d+|v\d+(?:\.\d+)*|En(?:,[A-Za-z]{2})+)\)\s*`)
	reRAMGB      = regexp.MustCompile(`(?i)(?:memory|mem[oó]ria|ram)[^0-9]{0,20}(\d+(?:[.,]\d+)?)\s*(gb|gib|mb|mib)`)
	reStorageGB  = regexp.MustCompile(`(?i)(?:storage|armazenamento|hard drive|espa[cç]o)[^0-9]{0,25}(\d+)\s*(gb|gib)`)
)

func slugifyGameTitle(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = reNonAlnum.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "game"
	}
	return s
}

func cleanSearchTitle(title string) string {
	s := reRegionTags.ReplaceAllString(title, " ")
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(s)
}

func gameMetadataCacheDir() string {
	home, _ := os.UserHomeDir()
	if home == "" {
		return filepath.Join(os.TempDir(), "drivesync-game-metadata")
	}
	return filepath.Join(home, ".cache", "drivesync", "game-metadata")
}

func gameCoversCacheDir() string {
	home, _ := os.UserHomeDir()
	if home == "" {
		return filepath.Join(os.TempDir(), "drivesync-game-covers")
	}
	return filepath.Join(home, ".cache", "drivesync", "game-covers")
}

// GetGameMetadata obtém (do cache local ou via Steam/Wikipedia) metadados, capa HD, requisitos e compatibilidade com o PC atual.
func GetGameMetadata(ctx context.Context, title, platform string, forceRefresh bool) GameMetadata {
	cleanTitle := cleanSearchTitle(title)
	if cleanTitle == "" {
		cleanTitle = strings.TrimSpace(title)
	}
	slug := slugifyGameTitle(cleanTitle)
	hw := DetectSystemHardware("auto")

	cacheDir := gameMetadataCacheDir()
	cachePath := filepath.Join(cacheDir, slug+".json")

	// 1) Tenta cache local válido (30 dias)
	if !forceRefresh {
		if b, err := os.ReadFile(cachePath); err == nil {
			var cached GameMetadata
			if json.Unmarshal(b, &cached) == nil && cached.Title != "" {
				if cached.Platform == "" {
					cached.Platform = platform
				}
				cached.CoverLocalPath = findLocalCoverFile(slug)
				cached.HeroLocalPath = findLocalHeroFile(slug)
				cached.Compatibility = EvaluateGameCompatibility(cached, hw)
				return cached
			}
		}
	}

	// Evita requisições duplicadas simultâneas para o mesmo slug
	metaMu.Lock()
	if ch, ok := metaInFlight[slug]; ok {
		metaMu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
		}
		if b, err := os.ReadFile(cachePath); err == nil {
			var cached GameMetadata
			if json.Unmarshal(b, &cached) == nil && cached.Title != "" {
				cached.CoverLocalPath = findLocalCoverFile(slug)
				cached.HeroLocalPath = findLocalHeroFile(slug)
				cached.Compatibility = EvaluateGameCompatibility(cached, hw)
				return cached
			}
		}
	} else {
		ch = make(chan struct{})
		metaInFlight[slug] = ch
		metaMu.Unlock()
		defer func() {
			metaMu.Lock()
			delete(metaInFlight, slug)
			close(ch)
			metaMu.Unlock()
		}()
	}

	meta := GameMetadata{
		Slug:        slug,
		Title:       cleanTitle,
		Platform:    platform,
		Source:      "builtin",
		MinRAMMB:    2048,
		MinCPUCores: 2,
		UpdatedAt:   time.Now().UTC().Format(time.RFC3339),
	}

	// 2) Aplica baseline de requisitos por console/plataforma
	applyPlatformBaseline(&meta)

	// 3) Tenta Steam Store (para PC ou títulos multiplataforma conhecidos)
	lowPlat := strings.ToLower(platform)
	isConsoleOnly := strings.Contains(lowPlat, "playstation 2") ||
		strings.Contains(lowPlat, "playstation 3") ||
		strings.Contains(lowPlat, "ps2") ||
		strings.Contains(lowPlat, "ps3") ||
		strings.Contains(lowPlat, "switch") ||
		strings.Contains(lowPlat, "gamecube") ||
		strings.Contains(lowPlat, "wii") ||
		strings.Contains(lowPlat, "psp") ||
		strings.Contains(lowPlat, "nintendo")

	if !isConsoleOnly {
		enrichFromSteam(ctx, &meta)
	}

	// 4) Fallback Wikipedia (exclusivos de console ou jogos não encontrados na Steam)
	if meta.Summary == "" || meta.CoverURL == "" {
		enrichFromWikipedia(ctx, &meta)
	}

	// 5) Capa curada para exclusivos conhecidos (se ainda faltou)
	if meta.CoverURL == "" {
		lowT := strings.ToLower(cleanTitle)
		for k, u := range knownConsoleCovers {
			if strings.Contains(lowT, k) {
				meta.CoverURL = u
				break
			}
		}
	}

	// 6) Baixa capa vertical HD e banner hero no cache local se ainda não existir
	if meta.CoverURL != "" && findLocalCoverFile(slug) == "" {
		_ = downloadImageToCache(ctx, meta.CoverURL, filepath.Join(gameCoversCacheDir(), slug+".jpg"))
	}
	if meta.HeroURL != "" && findLocalHeroFile(slug) == "" {
		_ = downloadImageToCache(ctx, meta.HeroURL, filepath.Join(gameCoversCacheDir(), slug+"-hero.jpg"))
	}
	meta.CoverLocalPath = findLocalCoverFile(slug)
	meta.HeroLocalPath = findLocalHeroFile(slug)

	// 7) Avalia compatibilidade com o hardware real deste PC
	meta.Compatibility = EvaluateGameCompatibility(meta, hw)

	// Persiste JSON no cache
	if os.MkdirAll(cacheDir, 0o755) == nil {
		if encoded, err := json.MarshalIndent(meta, "", "  "); err == nil {
			_ = os.WriteFile(cachePath, encoded, 0o644)
		}
	}
	return meta
}

func findLocalCoverFile(slug string) string {
	dir := gameCoversCacheDir()
	for _, ext := range []string{".jpg", ".png", ".webp"} {
		p := filepath.Join(dir, slug+ext)
		if st, err := os.Stat(p); err == nil && st.Size() > 1024 {
			return p
		}
	}
	return ""
}

func findLocalHeroFile(slug string) string {
	dir := gameCoversCacheDir()
	for _, ext := range []string{".jpg", ".png", ".webp"} {
		p := filepath.Join(dir, slug+"-hero"+ext)
		if st, err := os.Stat(p); err == nil && st.Size() > 1024 {
			return p
		}
	}
	return ""
}

func applyPlatformBaseline(m *GameMetadata) {
	low := strings.ToLower(m.Platform)
	switch {
	case strings.Contains(low, "playstation 3") || strings.Contains(low, "ps3"):
		m.MinRAMMB = 8192
		m.RecRAMMB = 16384
		m.MinCPUCores = 6
		m.RequiresAVX2 = true
		m.RequiresVulkan = true
		m.RequiresDedicatedGPU = true
		m.MinRequirementsText = "CPU 6+ núcleos com AVX2, 8 GB RAM, GPU compatível com Vulkan 1.2+ (RPCS3)."
	case strings.Contains(low, "switch"):
		m.MinRAMMB = 8192
		m.RecRAMMB = 16384
		m.MinCPUCores = 4
		m.RequiresVulkan = true
		m.RequiresDedicatedGPU = true
		m.MinRequirementsText = "CPU 4+ núcleos, 8 GB RAM, GPU com Vulkan 1.2+ / OpenGL 4.6 (Ryujinx)."
	case strings.Contains(low, "playstation 2") || strings.Contains(low, "ps2"):
		m.MinRAMMB = 4096
		m.RecRAMMB = 8192
		m.MinCPUCores = 2
		m.MinRequirementsText = "CPU 2+ núcleos, 4 GB RAM, GPU com OpenGL 3.3+ ou Vulkan (PCSX2)."
	case strings.Contains(low, "gamecube") || strings.Contains(low, "wii"):
		m.MinRAMMB = 4096
		m.RecRAMMB = 8192
		m.MinCPUCores = 2
		m.MinRequirementsText = "CPU 2+ núcleos, 4 GB RAM, OpenGL 3.3+ ou Vulkan (Dolphin)."
	case strings.Contains(low, "playstation 1") || strings.Contains(low, "ps1") ||
		strings.Contains(low, "psp") || strings.Contains(low, "gba") || strings.Contains(low, "ds"):
		m.MinRAMMB = 2048
		m.RecRAMMB = 4096
		m.MinCPUCores = 2
		m.MinRequirementsText = "CPU 2 núcleos, 2 GB RAM, qualquer GPU com OpenGL 3.0+."
	default:
		m.MinRAMMB = 4096
		m.RecRAMMB = 8192
		m.MinCPUCores = 2
	}
}

func enrichFromSteam(ctx context.Context, m *GameMetadata) {
	lowTitle := strings.ToLower(m.Title)
	appID := 0
	for k, id := range knownSteamAppIDs {
		if lowTitle == k || strings.Contains(lowTitle, k) {
			appID = id
			break
		}
	}

	if appID == 0 {
		q := url.QueryEscape(m.Title)
		for _, lang := range []string{"l=portuguese&cc=BR", "l=english&cc=US"} {
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
				fmt.Sprintf("https://store.steampowered.com/api/storesearch/?term=%s&%s", q, lang), nil)
			req.Header.Set("User-Agent", "DriveSync/0.8")
			resp, err := metaHTTP.Do(req)
			if err != nil {
				continue
			}
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
			resp.Body.Close()
			var parsed struct {
				Items []struct {
					ID   int    `json:"id"`
					Name string `json:"name"`
				} `json:"items"`
			}
			if json.Unmarshal(body, &parsed) != nil || len(parsed.Items) == 0 {
				continue
			}
			for _, it := range parsed.Items {
				ln := strings.ToLower(it.Name)
				if strings.Contains(ln, "soundtrack") || strings.Contains(ln, " ost") ||
					strings.Contains(ln, "artbook") || strings.Contains(ln, "demo") ||
					strings.Contains(ln, "dlc") || strings.Contains(ln, "1st") ||
					strings.Contains(ln, "membership") || strings.Contains(ln, "season pass") {
					continue
				}
				appID = it.ID
				break
			}
			if appID == 0 && len(parsed.Items) > 0 {
				appID = parsed.Items[0].ID
			}
			if appID > 0 {
				break
			}
		}
	}

	if appID <= 0 {
		return
	}

	m.SteamAppID = appID
	m.Source = "steam"
	m.CoverURL = fmt.Sprintf("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/%d/library_600x900_2x.jpg", appID)
	m.HeroURL = fmt.Sprintf("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/%d/library_hero.jpg", appID)

	// Busca detalhes completos + requisitos mínimos/recomendados
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("https://store.steampowered.com/api/appdetails?appids=%d&l=portuguese&cc=BR", appID), nil)
	req.Header.Set("User-Agent", "DriveSync/0.8")
	resp, err := metaHTTP.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))

	var outer map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Name             string   `json:"name"`
			ShortDescription string   `json:"short_description"`
			HeaderImage      string   `json:"header_image"`
			Developers       []string `json:"developers"`
			Publishers       []string `json:"publishers"`
			ReleaseDate      struct {
				Date string `json:"date"`
			} `json:"release_date"`
			Genres []struct {
				Description string `json:"description"`
			} `json:"genres"`
			PCRequirements json.RawMessage `json:"pc_requirements"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &outer) != nil {
		return
	}
	entry, ok := outer[strconv.Itoa(appID)]
	if !ok || !entry.Success {
		return
	}
	d := entry.Data
	if d.ShortDescription != "" {
		m.Summary = strings.TrimSpace(html.UnescapeString(reHTMLTags.ReplaceAllString(d.ShortDescription, "")))
	}
	if len(d.Developers) > 0 {
		m.Developer = d.Developers[0]
	}
	if len(d.Publishers) > 0 {
		m.Publisher = d.Publishers[0]
	}
	if d.ReleaseDate.Date != "" {
		m.ReleaseDate = d.ReleaseDate.Date
	}
	for _, g := range d.Genres {
		if g.Description != "" {
			m.Genres = append(m.Genres, g.Description)
		}
	}
	if m.HeroURL == "" && d.HeaderImage != "" {
		m.HeroURL = d.HeaderImage
	}

	var pcReq struct {
		Minimum     string `json:"minimum"`
		Recommended string `json:"recommended"`
	}
	if json.Unmarshal(d.PCRequirements, &pcReq) == nil {
		minTxt := cleanRequirementHTML(pcReq.Minimum)
		recTxt := cleanRequirementHTML(pcReq.Recommended)
		if minTxt != "" {
			m.MinRequirementsText = minTxt
			parseRequirementsIntoMeta(minTxt, m, false)
		}
		if recTxt != "" {
			m.RecRequirementsText = recTxt
			parseRequirementsIntoMeta(recTxt, m, true)
		}
	}
}

func cleanRequirementHTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	s := strings.ReplaceAll(raw, "<br>", "\n")
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = strings.ReplaceAll(s, "</li>", "\n")
	s = reHTMLTags.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" && !strings.EqualFold(l, "Mínimos:") && !strings.EqualFold(l, "Minimum:") &&
			!strings.EqualFold(l, "Recomendados:") && !strings.EqualFold(l, "Recommended:") {
			out = append(out, l)
		}
	}
	return strings.Join(out, " • ")
}

func parseRequirementsIntoMeta(txt string, m *GameMetadata, isRec bool) {
	if matches := reRAMGB.FindStringSubmatch(txt); len(matches) >= 3 {
		valStr := strings.ReplaceAll(matches[1], ",", ".")
		if val, err := strconv.ParseFloat(valStr, 64); err == nil && val > 0 {
			unit := strings.ToLower(matches[2])
			mb := int64(val)
			if strings.HasPrefix(unit, "g") {
				mb = int64(val * 1024)
			}
			if isRec {
				m.RecRAMMB = mb
			} else {
				m.MinRAMMB = mb
			}
		}
	}
	if !isRec {
		if matches := reStorageGB.FindStringSubmatch(txt); len(matches) >= 2 {
			if gb, err := strconv.Atoi(matches[1]); err == nil && gb > 0 {
				m.MinStorageGB = gb
			}
		}
		low := strings.ToLower(txt)
		if strings.Contains(low, "gtx 6") || strings.Contains(low, "gtx 7") ||
			strings.Contains(low, "gtx 9") || strings.Contains(low, "gtx 10") ||
			strings.Contains(low, "rtx ") || strings.Contains(low, "rx 4") ||
			strings.Contains(low, "rx 5") || strings.Contains(low, "hd 78") ||
			strings.Contains(low, "directx: versão 11") || strings.Contains(low, "directx 11") ||
			strings.Contains(low, "directx: version 11") || strings.Contains(low, "directx 12") {
			if m.MinRAMMB >= 6144 || strings.Contains(low, "gtx ") || strings.Contains(low, "rtx ") || strings.Contains(low, "rx ") {
				m.RequiresDedicatedGPU = true
				m.RequiresVulkan = true
			}
		}
		if strings.Contains(low, "i5") || strings.Contains(low, "ryzen 5") || strings.Contains(low, "quad") {
			if m.MinCPUCores < 4 {
				m.MinCPUCores = 4
			}
		}
	}
}

func enrichFromWikipedia(ctx context.Context, m *GameMetadata) {
	queries := []string{m.Title + " video game", m.Title}
	for _, wq := range queries {
		u := fmt.Sprintf("https://en.wikipedia.org/w/api.php?action=opensearch&search=%s&limit=2&format=json", url.QueryEscape(wq))
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("User-Agent", "DriveSync/0.8 (https://github.com/JoaoVitorSteffenDoNascimento/DriveSync)")
		resp, err := metaHTTP.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		resp.Body.Close()

		var arr []json.RawMessage
		if json.Unmarshal(body, &arr) != nil || len(arr) < 2 {
			continue
		}
		var titles []string
		if json.Unmarshal(arr[1], &titles) != nil {
			continue
		}
		for _, wt := range titles {
			sumURL := "https://en.wikipedia.org/api/rest_v1/page/summary/" + url.PathEscape(strings.ReplaceAll(wt, " ", "_"))
			req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, sumURL, nil)
			req2.Header.Set("User-Agent", "DriveSync/0.8 (https://github.com/JoaoVitorSteffenDoNascimento/DriveSync)")
			resp2, err2 := metaHTTP.Do(req2)
			if err2 != nil {
				continue
			}
			b2, _ := io.ReadAll(io.LimitReader(resp2.Body, 128*1024))
			resp2.Body.Close()
			var summary struct {
				Extract       string `json:"extract"`
				OriginalImage struct {
					Source string `json:"source"`
				} `json:"originalimage"`
				Thumbnail struct {
					Source string `json:"source"`
				} `json:"thumbnail"`
			}
			if json.Unmarshal(b2, &summary) != nil {
				continue
			}
			if m.Summary == "" && summary.Extract != "" {
				m.Summary = summary.Extract
				if m.Source == "builtin" {
					m.Source = "wikipedia"
				}
			}
			img := summary.OriginalImage.Source
			if img == "" {
				img = summary.Thumbnail.Source
			}
			if m.CoverURL == "" && img != "" && !strings.HasSuffix(strings.ToLower(img), ".svg") {
				m.CoverURL = img
			}
			if m.Summary != "" && m.CoverURL != "" {
				return
			}
		}
	}
}

func downloadImageToCache(ctx context.Context, imgURL, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "DriveSync/0.8")
	resp, err := metaHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
	if err != nil || len(data) < 1024 {
		return fmt.Errorf("imagem inválida")
	}
	tmp := destPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, destPath)
}

// EvaluateGameCompatibility compara os requisitos do jogo com o hardware real detectado (CPU, RAM, GPU, Vulkan/OpenGL).
func EvaluateGameCompatibility(meta GameMetadata, hw SystemHardwareSnapshot) GameCompatibility {
	backend := "OpenGL"
	switch hw.GPU.RecommendedBackend {
	case "vulkan":
		if hw.GPU.IsHybridGPU && hw.GPU.DedicatedVendor == "nvidia" {
			backend = "Vulkan (PRIME NVIDIA)"
		} else if hw.GPU.IsHybridGPU && hw.GPU.DedicatedVendor == "amd" {
			backend = "Vulkan (DRI_PRIME AMD)"
		} else {
			backend = "Vulkan"
		}
	case "d3d11":
		backend = "Direct3D 11"
	case "metal":
		backend = "Metal"
	case "software":
		backend = "Software (OpenGL)"
	}

	var warnings []string
	scorePenalty := 0

	// Checagem de RAM (com tolerância de 15% para RAM reservada pelo sistema, ex.: 3.6 GiB em notebook 4 GB)
	if meta.MinRAMMB > 0 && hw.Profile.TotalRAMMB < int64(float64(meta.MinRAMMB)*0.85) {
		warnings = append(warnings, fmt.Sprintf("Exige %.0f GB RAM (PC tem %.1f GB)", float64(meta.MinRAMMB)/1024.0, float64(hw.Profile.TotalRAMMB)/1024.0))
		scorePenalty += 2
	}
	// Checagem de CPU / núcleos
	if meta.MinCPUCores > 0 && hw.CPU.Cores < meta.MinCPUCores {
		warnings = append(warnings, fmt.Sprintf("Exige %d+ núcleos (PC tem %d)", meta.MinCPUCores, hw.CPU.Cores))
		scorePenalty += 2
	}
	// Checagem de AVX2 (ex.: RPCS3 PS3)
	if meta.RequiresAVX2 && !hw.CPU.HasAVX2 {
		warnings = append(warnings, "CPU sem AVX2 (emulação PS3 ficará lenta)")
		scorePenalty += 2
	}
	// Checagem de GPU dedicada / Vulkan
	if meta.RequiresVulkan && !hw.GPU.HasVulkan {
		warnings = append(warnings, "GPU sem suporte a Vulkan (cairá para OpenGL)")
		scorePenalty += 2
		backend = "OpenGL (Fallback)"
	}
	if meta.RequiresDedicatedGPU && !hw.GPU.HasDedicatedGPU {
		warnings = append(warnings, fmt.Sprintf("GPU integrada (%s) — recomenda placa dedicada", hw.GPU.PrimaryName))
		scorePenalty += 1
	}
	if hw.GPU.IsSoftwareRenderer {
		warnings = append(warnings, "Sem aceleração de GPU por hardware")
		scorePenalty += 3
	}

	switch {
	case scorePenalty >= 4:
		return GameCompatibility{
			Tier:               "incompatible",
			Label:              "Abaixo do mínimo",
			Reason:             strings.Join(warnings, " · "),
			RecommendedBackend: backend,
			Warnings:           warnings,
		}
	case scorePenalty >= 2:
		return GameCompatibility{
			Tier:               "heavy",
			Label:              "Pesado neste PC",
			Reason:             strings.Join(warnings, " · "),
			RecommendedBackend: backend,
			Warnings:           warnings,
		}
	case scorePenalty == 1:
		return GameCompatibility{
			Tier:               "playable",
			Label:              "Modo Leve",
			Reason:             strings.Join(warnings, " · "),
			RecommendedBackend: backend,
			Warnings:           warnings,
		}
	default:
		reason := fmt.Sprintf("Pronto para rodar com %s (%d núcleos · %.0f GB RAM)", backend, hw.CPU.Cores, float64(hw.Profile.TotalRAMMB)/1024.0)
		return GameCompatibility{
			Tier:               "optimal",
			Label:              "Ótimo neste PC",
			Reason:             reason,
			RecommendedBackend: backend,
		}
	}
}
