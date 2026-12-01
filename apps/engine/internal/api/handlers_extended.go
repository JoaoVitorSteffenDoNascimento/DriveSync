package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/netstream"
	"github.com/brendha/drivesync/engine/internal/services"
	"github.com/brendha/drivesync/engine/internal/tools"
)

func (s *Server) registerExtendedRoutes(mux *http.ServeMux) {
	// Hub de serviços externos, rclone e LAN/Mesh
	mux.HandleFunc("/api/services/external", s.withAuth(s.handleExternalServices))
	mux.HandleFunc("/api/services/external/", s.withAuth(s.handleExternalServices))
	mux.HandleFunc("/api/services/external/test", s.withAuth(s.handleExternalServiceTest))
	mux.HandleFunc("/api/services/rclone", s.withAuth(s.handleRcloneRemotes))
	mux.HandleFunc("/api/services/network", s.withAuth(s.handleNetworkInterfaces))

	// Webhooks
	mux.HandleFunc("/api/webhooks", s.withAuth(s.handleWebhooks))
	mux.HandleFunc("/api/webhooks/", s.withAuth(s.handleWebhooks))
	mux.HandleFunc("/api/webhooks/test", s.withAuth(s.handleWebhookTest))

	// Streaming de Rede & Jogos/Emuladores/WebDAV
	mux.HandleFunc("/api/stream/status", s.withAuth(s.handleStreamStatus))
	mux.HandleFunc("/api/stream/start", s.withAuth(s.handleStreamStart))
	mux.HandleFunc("/api/stream/stop", s.withAuth(s.handleStreamStop))
	mux.HandleFunc("/api/stream/files", s.withAuth(s.handleStreamFiles))
	mux.HandleFunc("/api/stream/prefetch", s.withAuth(s.handleStreamPrefetch))
	mux.HandleFunc("/api/stream/share-link", s.withAuth(s.handleStreamShareLink))
	mux.HandleFunc("/api/stream/emulators", s.withAuth(s.handleStreamEmulators))
	mux.HandleFunc("/api/stream/launch", s.withAuth(s.handleStreamLaunch))
	mux.HandleFunc("/api/stream/play", s.withAuth(s.handleStreamPlay))
	mux.HandleFunc("/api/stream/cloud-only", s.withAuth(s.handleStreamCloudOnly))
	mux.HandleFunc("/api/stream/cache/clear", s.withAuth(s.handleStreamCacheClear))

	// Busca, Ferramentas, Quarentena, Cofre E2E, Tags, Backup e Diagnóstico
	mux.HandleFunc("/api/search", s.withAuth(s.handleGlobalSearch))
	mux.HandleFunc("/api/tools/duplicates", s.withAuth(s.handleToolsDuplicates))
	mux.HandleFunc("/api/tools/storage", s.withAuth(s.handleToolsStorage))
	mux.HandleFunc("/api/quarantine", s.withAuth(s.handleQuarantine))
	mux.HandleFunc("/api/quarantine/restore", s.withAuth(s.handleQuarantineRestore))
	mux.HandleFunc("/api/vault/encrypt", s.withAuth(s.handleVaultEncrypt))
	mux.HandleFunc("/api/vault/decrypt", s.withAuth(s.handleVaultDecrypt))
	mux.HandleFunc("/api/tags", s.withAuth(s.handleTags))
	mux.HandleFunc("/api/tags/", s.withAuth(s.handleTags))
	mux.HandleFunc("/api/backup/export", s.withAuth(s.handleBackupExport))
	mux.HandleFunc("/api/backup/import", s.withAuth(s.handleBackupImport))
	mux.HandleFunc("/api/diagnostics", s.withAuth(s.handleDiagnostics))
	mux.HandleFunc("/api/diagnostics/compact-db", s.withAuth(s.handleCompactDB))
	mux.HandleFunc("/api/settings/game-mode", s.withAuth(s.handleGameMode))
	mux.HandleFunc("/api/settings/memory-profile", s.withAuth(s.handleMemoryProfile))

	// Gamer Live, Saves Isolados por Jogador e Kit Pendrive Portátil
	mux.HandleFunc("/api/gamer/overview", s.withAuth(s.handleGamerOverview))
	mux.HandleFunc("/api/gamer/init", s.withAuth(s.handleGamerInit))
	mux.HandleFunc("/api/gamer/profiles", s.withAuth(s.handleGamerProfiles))
	mux.HandleFunc("/api/gamer/profiles/", s.withAuth(s.handleGamerProfiles))
	mux.HandleFunc("/api/gamer/profiles/activate", s.withAuth(s.handleGamerProfileActivate))
	mux.HandleFunc("/api/gamer/saves/snapshots", s.withAuth(s.handleGamerSaveSnapshots))
	mux.HandleFunc("/api/gamer/saves/snapshot", s.withAuth(s.handleGamerSaveSnapshotCreate))
	mux.HandleFunc("/api/gamer/saves/restore", s.withAuth(s.handleGamerSaveRestore))
	mux.HandleFunc("/api/gamer/usb-kit/build", s.withAuth(s.handleGamerUSBKitBuild))
}

// --- Serviços Externos, Rclone e LAN/Mesh ---

func (s *Server) handleExternalServices(w http.ResponseWriter, r *http.Request) {
	if s.services == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador de serviços externos indisponível")
		return
	}
	pathID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/services/external"), "/")

	switch r.Method {
	case http.MethodGet:
		list, err := s.services.ListExternalPublic()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)

	case http.MethodPost:
		var in config.ExternalServiceConfig
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		if in.ID == "" && pathID != "" {
			in.ID = pathID
		}
		saved, err := s.services.UpsertExternal(in)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
		writeJSON(w, http.StatusOK, saved)

	case http.MethodDelete:
		id := config.FirstNonEmpty(pathID, r.URL.Query().Get("id"))
		if id == "" && r.Body != nil {
			var body struct {
				ID string `json:"id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			id = strings.TrimSpace(body.ID)
		}
		if id == "" {
			writeErr(w, http.StatusBadRequest, "informe o id do serviço a remover")
			return
		}
		if err := s.services.DeleteExternal(id); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})

	default:
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

func (s *Server) handleExternalServiceTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.services == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador de serviços externos indisponível")
		return
	}
	var in config.ExternalServiceConfig
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	res := s.services.TestExternal(r.Context(), in)
	if in.ID != "" {
		s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRcloneRemotes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	remotes, confPath, err := services.ListRcloneRemotes()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if remotes == nil {
		remotes = []config.RcloneRemoteInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configPath": confPath,
		"remotes":    remotes,
	})
}

func (s *Server) handleNetworkInterfaces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	ifaces := services.DetectNetworkInterfaces()
	if ifaces == nil {
		ifaces = []config.NetworkInterfaceInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"interfaces": ifaces,
	})
}

// --- Webhooks ---

func (s *Server) handleWebhooks(w http.ResponseWriter, r *http.Request) {
	if s.services == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador de webhooks indisponível")
		return
	}
	pathID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/webhooks"), "/")

	switch r.Method {
	case http.MethodGet:
		list, err := s.services.ListWebhooks()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)

	case http.MethodPost:
		var in config.WebhookConfig
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		if in.ID == "" && pathID != "" {
			in.ID = pathID
		}
		saved, err := s.services.UpsertWebhook(in)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
		writeJSON(w, http.StatusOK, saved)

	case http.MethodDelete:
		id := config.FirstNonEmpty(pathID, r.URL.Query().Get("id"))
		if id == "" && r.Body != nil {
			var body struct {
				ID string `json:"id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			id = strings.TrimSpace(body.ID)
		}
		if id == "" {
			writeErr(w, http.StatusBadRequest, "informe o id do webhook a remover")
			return
		}
		if err := s.services.DeleteWebhook(id); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})

	default:
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

func (s *Server) handleWebhookTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.services == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador de webhooks indisponível")
		return
	}
	var in config.WebhookConfig
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if err := s.services.TestWebhook(r.Context(), in); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- Streaming de Rede & Emuladores ---

func (s *Server) handleStreamStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeJSON(w, http.StatusOK, config.StreamStatus{Running: false, LANURLs: []string{}})
		return
	}
	writeJSON(w, http.StatusOK, s.stream.Status())
}

func (s *Server) handleStreamStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeErr(w, http.StatusServiceUnavailable, "servidor de streaming indisponível")
		return
	}
	var body struct {
		Port       *int    `json:"port"`
		BindLAN    *bool   `json:"bindLan"`
		Pin        *string `json:"pin"`
		CacheMaxMB *int    `json:"cacheMaxMb"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	settings, _ := s.store.GetSettings()
	port := settings.StreamPort
	if port <= 0 {
		port = netstream.DefaultStreamPort
	}
	if body.Port != nil && *body.Port >= 0 {
		port = *body.Port
	}
	bindLAN := settings.StreamBindLAN
	if body.BindLAN != nil {
		bindLAN = *body.BindLAN
	}
	pin := settings.StreamPin
	if body.Pin != nil {
		pin = *body.Pin
	}
	cacheMaxMB := settings.StreamCacheMaxMB
	if body.CacheMaxMB != nil && *body.CacheMaxMB > 0 {
		cacheMaxMB = *body.CacheMaxMB
	}

	st, err := s.stream.Start(port, bindLAN, pin, cacheMaxMB)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	settings.StreamPort = st.Port
	settings.StreamBindLAN = st.BindLAN
	settings.StreamPin = pin
	if cacheMaxMB > 0 {
		settings.StreamCacheMaxMB = cacheMaxMB
	}
	_ = s.store.SaveSettings(settings)
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleStreamStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeJSON(w, http.StatusOK, config.StreamStatus{Running: false, LANURLs: []string{}})
		return
	}
	_ = s.stream.Stop()
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, s.stream.Status())
}

func (s *Server) handleStreamFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeJSON(w, http.StatusOK, []config.StreamFileItem{})
		return
	}
	folderID := strings.TrimSpace(r.URL.Query().Get("folderId"))
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	files, err := s.stream.ListStreamFiles(folderID, category)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if files == nil {
		files = []config.StreamFileItem{}
	}
	writeJSON(w, http.StatusOK, files)
}

func (s *Server) handleStreamPrefetch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeErr(w, http.StatusServiceUnavailable, "servidor de streaming indisponível")
		return
	}
	var body struct {
		FileID    string `json:"fileId"`
		SizeBytes int64  `json:"sizeBytes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.FileID) == "" {
		writeErr(w, http.StatusBadRequest, "fileId é obrigatório")
		return
	}
	blocks, loadedBytes, err := s.stream.PrefetchHeader(r.Context(), body.FileID, body.SizeBytes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"fileId":       body.FileID,
		"blocksLoaded": blocks,
		"bytesLoaded":  loadedBytes,
	})
}

func (s *Server) handleStreamShareLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeErr(w, http.StatusServiceUnavailable, "servidor de streaming indisponível")
		return
	}
	var body struct {
		FolderID     string `json:"folderId"`
		RelativePath string `json:"relativePath"`
		TTLMinutes   int    `json:"ttlMinutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	link, err := s.stream.CreateShareLink(body.FolderID, body.RelativePath, body.TTLMinutes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, link)
}

func (s *Server) handleStreamEmulators(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	baseURL, davURL := "", ""
	if s.stream != nil {
		st := s.stream.Status()
		baseURL = st.BaseURL
		davURL = st.WebDAVURL
	}
	writeJSON(w, http.StatusOK, netstream.DetectEmulators(baseURL, davURL))
}

func evalPathWithAncestors(rawPath string) (string, error) {
	cleaned := filepath.Clean(strings.TrimSpace(rawPath))
	if cleaned == "" || cleaned == "." || strings.ContainsRune(rawPath, '\x00') {
		return "", errors.New("caminho inválido")
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		base := filepath.Base(cur)
		if parent == cur {
			break
		}
		tail = append([]string{base}, tail...)
		cur = parent
		if resolvedParent, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{resolvedParent}, tail...)
			return filepath.Join(parts...), nil
		}
	}
	return abs, nil
}

func isWithinRoot(rootReal, targetReal string) bool {
	rel, err := filepath.Rel(rootReal, targetReal)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func (s *Server) authorizedLocalRoots() []string {
	var rawRoots []string
	if s.store != nil {
		if folders, err := s.store.ListFolders(); err == nil {
			for _, f := range folders {
				if p := strings.TrimSpace(f.LocalPath); p != "" {
					rawRoots = append(rawRoots, p)
				}
			}
		}
	}
	if s.gamer != nil {
		if ov, err := s.gamer.GetOverview(); err == nil && ov.Initialized {
			if p := strings.TrimSpace(ov.LibraryPath); p != "" {
				rawRoots = append(rawRoots, p)
			}
			for _, prof := range ov.Profiles {
				if p := strings.TrimSpace(prof.SavePath); p != "" {
					rawRoots = append(rawRoots, p)
				}
			}
		}
	}
	if strings.TrimSpace(s.dbPath) != "" {
		rawRoots = append(rawRoots, filepath.Join(filepath.Dir(s.dbPath), "cloud-drive"))
	}

	seen := make(map[string]struct{}, len(rawRoots))
	out := make([]string, 0, len(rawRoots))
	for _, r := range rawRoots {
		resolved, err := evalPathWithAncestors(r)
		if err != nil || resolved == "" {
			continue
		}
		if _, ok := seen[resolved]; !ok {
			seen[resolved] = struct{}{}
			out = append(out, resolved)
		}
	}
	return out
}

func (s *Server) isPathWithinAuthorizedRoots(rawPath string) (string, error) {
	targetReal, err := evalPathWithAncestors(rawPath)
	if err != nil {
		return "", err
	}
	roots := s.authorizedLocalRoots()
	if len(roots) == 0 {
		return "", errors.New("nenhuma pasta autorizada configurada")
	}
	for _, root := range roots {
		if isWithinRoot(root, targetReal) {
			return targetReal, nil
		}
	}
	return "", errors.New("caminho fora das pastas autorizadas")
}

func (s *Server) handleStreamLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var body struct {
		EmulatorID string `json:"emulatorId"`
		Target     string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	target := strings.TrimSpace(body.Target)
	lowerTarget := strings.ToLower(target)
	if strings.HasPrefix(lowerTarget, "http://") || strings.HasPrefix(lowerTarget, "https://") {
		u, uErr := url.Parse(target)
		if uErr != nil {
			writeErr(w, http.StatusForbidden, "URL alvo inválida")
			return
		}
		host := strings.ToLower(u.Hostname())
		if host != "127.0.0.1" && host != "localhost" {
			writeErr(w, http.StatusForbidden, "URL alvo deve apontar para o servidor local (localhost/127.0.0.1)")
			return
		}
	} else {
		if _, pErr := s.isPathWithinAuthorizedRoots(target); pErr != nil {
			writeErr(w, http.StatusForbidden, pErr.Error())
			return
		}
		if strings.EqualFold(strings.TrimSpace(body.EmulatorID), "native_pc") && !strings.EqualFold(filepath.Ext(target), ".exe") {
			writeErr(w, http.StatusForbidden, "execução nativa exige arquivo .exe dentro de pasta autorizada")
			return
		}
	}
	if err := netstream.LaunchEmulator(body.EmulatorID, target); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"launched": true})
}

func (s *Server) resolveActiveGamerSaveDir() string {
	if s.gamer == nil {
		return ""
	}
	ov, err := s.gamer.GetOverview()
	if err != nil || !ov.Initialized {
		return ""
	}
	for _, p := range ov.Profiles {
		if p.Active && strings.TrimSpace(p.SavePath) != "" {
			return p.SavePath
		}
	}
	if strings.TrimSpace(ov.LibraryPath) != "" {
		return filepath.Join(ov.LibraryPath, "Saves", "ATIVO")
	}
	return ""
}

func (s *Server) handleStreamPlay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeErr(w, http.StatusServiceUnavailable, "servidor de streaming indisponível")
		return
	}
	var body config.StreamPlayInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	res, err := s.stream.PlayItem(r.Context(), body, s.resolveActiveGamerSaveDir())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStreamCloudOnly(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeErr(w, http.StatusServiceUnavailable, "servidor de streaming indisponível")
		return
	}
	var body config.StreamCloudOnlyInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	res, err := s.stream.SetFileCloudOnly(body.FolderID, body.RelativePath)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStreamCacheClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.stream == nil {
		writeErr(w, http.StatusServiceUnavailable, "servidor de streaming indisponível")
		return
	}
	if err := s.stream.ClearCache(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.stream.Status())
}

// --- Busca, Ferramentas, Quarentena, Cofre E2E, Ignore, Integridade, Tags, Backup, Diagnóstico ---

func (s *Server) handleGlobalSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	q := r.URL.Query().Get("q")
	ext := r.URL.Query().Get("ext")
	var minSize int64
	if rawMin := strings.TrimSpace(r.URL.Query().Get("minSize")); rawMin != "" {
		minSize, _ = strconv.ParseInt(rawMin, 10, 64)
	}
	items, err := tools.SearchFiles(s.store, q, ext, minSize)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleToolsDuplicates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	groups, reclaimable, err := tools.FindDuplicates(s.store)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"groups":                groups,
		"totalReclaimableBytes": reclaimable,
	})
}

func (s *Server) handleToolsStorage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	analysis, err := tools.AnalyzeStorage(s.store)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, analysis)
}

func (s *Server) handleQuarantine(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := tools.ListQuarantine(s.store)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, items)

	case http.MethodDelete:
		folderID := strings.TrimSpace(r.URL.Query().Get("folderId"))
		qRel := strings.TrimSpace(r.URL.Query().Get("quarantineRelPath"))
		if folderID == "" && qRel == "" && r.Body != nil {
			var body struct {
				FolderID          string `json:"folderId"`
				QuarantineRelPath string `json:"quarantineRelPath"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			folderID = strings.TrimSpace(body.FolderID)
			qRel = strings.TrimSpace(body.QuarantineRelPath)
		}
		removed, freed, err := tools.PurgeQuarantine(s.store, folderID, qRel)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"removedCount": removed,
			"freedBytes":   freed,
		})

	default:
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

func (s *Server) handleQuarantineRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var body struct {
		FolderID          string `json:"folderId"`
		QuarantineRelPath string `json:"quarantineRelPath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	restoredPath, err := tools.RestoreQuarantine(s.store, body.FolderID, body.QuarantineRelPath)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"restoredPath": restoredPath,
	})
}

func (s *Server) handleVaultEncrypt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var body struct {
		SourcePath string `json:"sourcePath"`
		DestPath   string `json:"destPath"`
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if _, err := s.isPathWithinAuthorizedRoots(body.SourcePath); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	if strings.TrimSpace(body.DestPath) != "" {
		if _, err := s.isPathWithinAuthorizedRoots(body.DestPath); err != nil {
			writeErr(w, http.StatusForbidden, err.Error())
			return
		}
	}
	outPath, sizeBytes, err := tools.VaultEncryptFile(body.SourcePath, body.DestPath, body.Passphrase)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"outputPath": outPath,
		"sizeBytes":  sizeBytes,
	})
}

func (s *Server) handleVaultDecrypt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var body struct {
		SourcePath string `json:"sourcePath"`
		DestPath   string `json:"destPath"`
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if _, err := s.isPathWithinAuthorizedRoots(body.SourcePath); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	if strings.TrimSpace(body.DestPath) != "" {
		if _, err := s.isPathWithinAuthorizedRoots(body.DestPath); err != nil {
			writeErr(w, http.StatusForbidden, err.Error())
			return
		}
	}
	outPath, sizeBytes, err := tools.VaultDecryptFile(body.SourcePath, body.DestPath, body.Passphrase)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"outputPath": outPath,
		"sizeBytes":  sizeBytes,
	})
}

func (s *Server) handleFolderIgnore(w http.ResponseWriter, r *http.Request, folderID string) {
	switch r.Method {
	case http.MethodGet:
		content, err := tools.GetIgnoreRules(s.store, folderID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"folderId": folderID,
			"content":  content,
		})

	case http.MethodPut:
		var body struct {
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		if err := tools.SaveIgnoreRules(s.store, folderID, body.Content); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"saved": true})

	default:
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

func (s *Server) handleFolderVerify(w http.ResponseWriter, r *http.Request, folderID string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	res, err := tools.VerifyFolderIntegrity(s.store, folderID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTags(w http.ResponseWriter, r *http.Request) {
	pathID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tags"), "/")

	switch r.Method {
	case http.MethodGet:
		folderID := strings.TrimSpace(r.URL.Query().Get("folderId"))
		items, err := tools.ListTags(s.store, folderID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, items)

	case http.MethodPost:
		var in config.TagPinItem
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		saved, err := tools.UpsertTag(s.store, in)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, saved)

	case http.MethodDelete:
		id := config.FirstNonEmpty(pathID, r.URL.Query().Get("id"))
		if id == "" && r.Body != nil {
			var body struct {
				ID string `json:"id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			id = strings.TrimSpace(body.ID)
		}
		if id == "" {
			writeErr(w, http.StatusBadRequest, "informe o id da tag/pin")
			return
		}
		if err := tools.DeleteTag(s.store, id); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})

	default:
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

func (s *Server) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var webhooks []config.WebhookConfig
	if s.services != nil {
		webhooks, _ = s.services.ListWebhooks()
	}
	payload, err := tools.ExportConfigBackup(s.store, webhooks)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleBackupImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var payload config.ConfigBackupPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON de backup inválido")
		return
	}
	var upsertWH func(config.WebhookConfig) (config.WebhookConfig, error)
	if s.services != nil {
		upsertWH = s.services.UpsertWebhook
	}
	counts, err := tools.ImportConfigBackup(s.store, payload, upsertWH)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.reloadWatcher()
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, map[string]any{"imported": counts})
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	settings, _ := s.store.GetSettings()
	var st config.StreamStatus
	if s.stream != nil {
		st = s.stream.Status()
	}
	report := tools.CollectDiagnostics(s.store, s.dbPath, st, s.startedAt, settings)
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleCompactDB(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	before, after, err := tools.CompactDatabase(s.store, s.dbPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	saved := before - after
	if saved < 0 {
		saved = 0
	}
	writeJSON(w, http.StatusOK, map[string]int64{
		"beforeBytes": before,
		"afterBytes":  after,
		"savedBytes":  saved,
	})
}

func (s *Server) handleGameMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	settings.GameMode = body.Enabled
	if err := s.store.SaveSettings(settings); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	saved, _ := s.store.GetSettings()
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleMemoryProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	var body struct {
		Profile string `json:"profile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	applied := tools.ApplyMemoryProfile(body.Profile)
	if s.stream != nil {
		s.stream.SetRAMCacheProfile(applied)
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	settings.MemoryProfile = applied
	if err := s.store.SaveSettings(settings); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	saved, _ := s.store.GetSettings()
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, saved)
}

// --- Gamer Live, Saves Isolados por Jogador e Kit Pendrive Portátil ---

func (s *Server) handleGamerOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.gamer == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador Gamer Live indisponível")
		return
	}
	ov, err := s.gamer.GetOverview()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleGamerInit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.gamer == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador Gamer Live indisponível")
		return
	}
	var in config.GamerInitInput
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil && err.Error() != "EOF" {
			writeErr(w, http.StatusBadRequest, "JSON inválido")
			return
		}
	}

	// Se o usuário pediu para registrar a pasta no DriveSync e está autenticado no Google Drive,
	// vincula ou cria automaticamente a pasta remota na raiz do Google Drive para sincronização imediata.
	if in.RegisterFolder && strings.TrimSpace(in.RemoteFolderID) == "" {
		if cli, cErr := s.currentDriveClient(r.Context()); cErr == nil && cli != nil {
			targetName := config.FirstNonEmpty(in.RemoteFolderName, in.FolderName, "Jogos DriveSync")
			foundID := ""
			if existing, lErr := cli.ListFolders(r.Context(), "root", false); lErr == nil {
				for _, rf := range existing {
					if strings.EqualFold(strings.TrimSpace(rf.Name), strings.TrimSpace(targetName)) {
						foundID = rf.ID
						targetName = rf.Name
						break
					}
				}
			}
			if foundID == "" {
				if created, crErr := cli.CreateFolder(r.Context(), targetName, "root"); crErr == nil && created.ID != "" {
					foundID = created.ID
					targetName = created.Name
				}
			}
			if foundID != "" {
				in.RemoteFolderID = foundID
				in.RemoteFolderName = targetName
			}
		}
	}

	ov, err := s.gamer.InitGamerLibrary(in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.RegisterFolder {
		s.reloadWatcher()
		if s.syncer != nil && ov.FolderID != "" && strings.TrimSpace(in.RemoteFolderID) != "" {
			go func(fid string) {
				_ = s.syncer.SyncFolder(context.Background(), fid)
				s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
			}(ov.FolderID)
		}
	}
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleGamerProfiles(w http.ResponseWriter, r *http.Request) {
	if s.gamer == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador Gamer Live indisponível")
		return
	}
	pathID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/gamer/profiles"), "/")

	switch r.Method {
	case http.MethodGet:
		profiles, err := s.gamer.ListProfiles()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if profiles == nil {
			profiles = []config.PlayerProfile{}
		}
		writeJSON(w, http.StatusOK, profiles)

	case http.MethodPost:
		var body struct {
			Name        string `json:"name"`
			AvatarColor string `json:"avatarColor"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "JSON inválido")
			return
		}
		prof, err := s.gamer.CreateProfile(body.Name, body.AvatarColor)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
		writeJSON(w, http.StatusCreated, prof)

	case http.MethodDelete:
		id := config.FirstNonEmpty(pathID, r.URL.Query().Get("id"))
		deleteFiles := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("deleteFiles")), "true")
		if r.Body != nil && (id == "" || !deleteFiles) {
			var body struct {
				ID          string `json:"id"`
				DeleteFiles bool   `json:"deleteFiles"`
			}
			if json.NewDecoder(r.Body).Decode(&body) == nil {
				if id == "" {
					id = strings.TrimSpace(body.ID)
				}
				if body.DeleteFiles {
					deleteFiles = true
				}
			}
		}
		if id == "" {
			writeErr(w, http.StatusBadRequest, "informe o id do perfil a remover")
			return
		}
		if err := s.gamer.DeleteProfile(id, deleteFiles); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})

	default:
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
	}
}

func (s *Server) handleGamerProfileActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.gamer == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador Gamer Live indisponível")
		return
	}
	var body struct {
		ID       string `json:"id"`
		PlayerID string `json:"playerId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	targetID := config.FirstNonEmpty(body.PlayerID, body.ID)
	prof, err := s.gamer.ActivateProfile(targetID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, map[string]any{
		"activePlayerId": prof.ID,
		"profile":        prof,
	})
}

func (s *Server) handleGamerSaveSnapshots(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.gamer == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador Gamer Live indisponível")
		return
	}
	playerID := strings.TrimSpace(r.URL.Query().Get("playerId"))
	snaps, err := s.gamer.ListSaveSnapshots(playerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if snaps == nil {
		snaps = []config.SaveSnapshot{}
	}
	writeJSON(w, http.StatusOK, snaps)
}

func (s *Server) handleGamerSaveSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.gamer == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador Gamer Live indisponível")
		return
	}
	var body struct {
		PlayerID string `json:"playerId"`
		Label    string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	snap, err := s.gamer.CreateSaveSnapshot(body.PlayerID, body.Label)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) handleGamerSaveRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.gamer == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador Gamer Live indisponível")
		return
	}
	var body struct {
		PlayerID   string `json:"playerId"`
		SnapshotID string `json:"snapshotId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	restoredFiles, backupID, err := s.gamer.RestoreSaveSnapshot(body.PlayerID, body.SnapshotID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
	writeJSON(w, http.StatusOK, map[string]any{
		"restoredFiles":    restoredFiles,
		"backupSnapshotId": backupID,
	})
}

func (s *Server) handleGamerUSBKitBuild(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if s.gamer == nil {
		writeErr(w, http.StatusServiceUnavailable, "gerenciador Gamer Live indisponível")
		return
	}
	var req config.UsbKitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	res, err := s.gamer.BuildUSBKit(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, res)
}
