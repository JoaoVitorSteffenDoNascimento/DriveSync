package api

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path"
	"runtime"
	"strings"

	"github.com/brendha/drivesync/engine/internal/config"
)

//go:embed all:webui/dist
var embeddedWebUI embed.FS

func (s *Server) registerWebUIRoutes(mux *http.ServeMux) {
	sub, err := fs.Sub(embeddedWebUI, "webui/dist")
	if err != nil {
		return
	}
	fileServer := http.FileServer(http.FS(sub))

	mux.HandleFunc("/drivesync-bridge.js", func(w http.ResponseWriter, r *http.Request) {
		tokJSON, _ := json.Marshal(s.token)
		platJSON, _ := json.Marshal(runtime.GOOS)
		archJSON, _ := json.Marshal(runtime.GOARCH)
		edition := strings.ToLower(strings.TrimSpace(os.Getenv("DRIVESYNC_EDITION")))
		if edition == "" {
			edition = "drivesync"
		}
		appName := strings.TrimSpace(os.Getenv("DRIVESYNC_APP_NAME"))
		if appName == "" {
			if edition == "ifcloud" {
				appName = "IFCloud"
			} else {
				appName = "DriveSync"
			}
		}
		editionJSON, _ := json.Marshal(edition)
		appNameJSON, _ := json.Marshal(appName)
		gamesRootJSON, _ := json.Marshal(strings.TrimSpace(os.Getenv("IFCLOUD_GAMES_ROOT")))
		dataDirJSON, _ := json.Marshal(strings.TrimSpace(os.Getenv("DRIVESYNC_DATA_DIR")))
		playerNameJSON, _ := json.Marshal(strings.TrimSpace(os.Getenv("IFCLOUD_PLAYER_NAME")))
		verJSON, _ := json.Marshal(config.AppVersion)
		js := `(function(){
  if (window.driveSyncDesktop) return;
  var tok = ` + string(tokJSON) + `;
  window.driveSyncDesktop = {
    getDaemonConnection: async function(){
      var origin = window.location.origin;
      var ws = origin.replace(/^http/i, 'ws') + '/ws';
      return { baseUrl: origin, wsUrl: ws, token: tok };
    },
    selectLocalFolder: async function(){ return window.prompt('Informe o caminho completo da pasta local:') || null; },
    selectFilesToAdd: async function(){ return []; },
    selectFoldersToAdd: async function(){ return []; },
    getDroppedFilePaths: function(){ return []; },
    openExternalUrl: async function(u){ window.open(u, '_blank', 'noopener'); },
    openPathInExplorer: async function(){},
    setAutoStart: async function(){},
    getPlatformInfo: function(){ return { platform: ` + string(platJSON) + `, arch: ` + string(archJSON) + ` }; },
    getEditionInfo: async function(){ return { edition: ` + string(editionJSON) + `, appName: ` + string(appNameJSON) + `, gamesRoot: ` + string(gamesRootJSON) + `, dataDir: ` + string(dataDirJSON) + `, playerName: ` + string(playerNameJSON) + ` }; },
    checkForUpdates: async function(){ return { hasUpdate: false, currentVersion: ` + string(verJSON) + `, latestVersion: ` + string(verJSON) + ` }; },
    installUpdate: async function(){ return { started: false, mode: 'web', detail: 'Atualize pelo instalador do DriveSync.' }; },
    onUpdateAvailable: function(){ return function(){}; },
    uninstallApp: async function(){ return { started: false, detail: 'Remova a pasta de instalação do DriveSync.' }; }
  };
})();`
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(js))
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/ws" || r.URL.Path == "/health" {
			http.NotFound(w, r)
			return
		}
		cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleanPath != "" && cleanPath != "index.html" {
			if f, openErr := sub.Open(cleanPath); openErr == nil {
				_ = f.Close()
				fileServer.ServeHTTP(w, r)
				return
			}
		}

		raw, readErr := fs.ReadFile(sub, "index.html")
		if readErr != nil {
			http.Error(w, "interface web indisponível", http.StatusNotFound)
			return
		}
		html := strings.Replace(string(raw), "<script type=\"module\"", "<script src=\"/drivesync-bridge.js\"></script>\n    <script type=\"module\"", 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(html))
	})
}
