package api

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"runtime"
	"strings"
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
    checkForUpdates: async function(){ return { hasUpdate: false, currentVersion: '0.8.0', latestVersion: '0.8.0' }; },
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
