package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/drive"
	"github.com/brendha/drivesync/engine/internal/syncer"
)

func newSecurityTestHandler(t *testing.T, token string) (http.Handler, string, string) {
	t.Helper()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "sec.db")
	store, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	authDir := filepath.Join(tmp, "Sincronizada")
	if err := os.MkdirAll(authDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertFolder(config.SyncFolderConfig{
		ID:        "f-sec",
		Name:      "Sincronizada",
		LocalPath: authDir,
		Kind:      config.FolderKindPersonal,
	}); err != nil {
		t.Fatal(err)
	}

	auth := drive.NewAuthManager(store, tmp)
	sy := syncer.New(store, nil, nil)
	srv := NewServer(token, store, auth, sy, nil, nil)
	srv.SetDiagnosticsMeta(dbPath, srv.startedAt)
	return srv.Handler(), tmp, authDir
}

func TestBridgeJSXSSINonceAndFetchSiteProtection(t *testing.T) {
	const tok = "segredo-super-forte-123"
	h, _, _ := newSecurityTestHandler(t, tok)

	// 1. Acesso direto sem nonce deve falhar com 403 e nunca vazar o token
	recNoNonce := httptest.NewRecorder()
	h.ServeHTTP(recNoNonce, httptest.NewRequest(http.MethodGet, "/drivesync-bridge.js", nil))
	if recNoNonce.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 sem nonce, obtido %d", recNoNonce.Code)
	}
	if strings.Contains(recNoNonce.Body.String(), tok) {
		t.Fatalf("token vazou na resposta 403!")
	}

	// 2. GET / deve trazer headers anti-framing e injetar nonce único
	recIndex := httptest.NewRecorder()
	h.ServeHTTP(recIndex, httptest.NewRequest(http.MethodGet, "/", nil))
	if recIndex.Code != http.StatusOK {
		t.Fatalf("esperava 200 em GET /, obtido %d", recIndex.Code)
	}
	if recIndex.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("esperava X-Frame-Options: DENY, obtido %q", recIndex.Header().Get("X-Frame-Options"))
	}
	if recIndex.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Fatalf("esperava CORP same-origin, obtido %q", recIndex.Header().Get("Cross-Origin-Resource-Policy"))
	}
	m := regexp.MustCompile(`/drivesync-bridge\.js\?nonce=([a-f0-9]+)`).FindStringSubmatch(recIndex.Body.String())
	if len(m) != 2 {
		t.Fatalf("nonce do bridge não encontrado no HTML")
	}
	nonce := m[1]

	// 3. Requisição cross-site com nonce válido deve ser bloqueada (sem consumir o nonce antes da checagem Sec-Fetch-Site)
	reqCross := httptest.NewRequest(http.MethodGet, "/drivesync-bridge.js?nonce="+nonce, nil)
	reqCross.Header.Set("Sec-Fetch-Site", "cross-site")
	recCross := httptest.NewRecorder()
	h.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden || strings.Contains(recCross.Body.String(), tok) {
		t.Fatalf("cross-site deveria ser bloqueado sem vazar token: code=%d", recCross.Code)
	}

	// 4. Requisição same-origin com nonce válido retorna 200 com o token
	reqOK := httptest.NewRequest(http.MethodGet, "/drivesync-bridge.js?nonce="+nonce, nil)
	reqOK.Header.Set("Sec-Fetch-Site", "same-origin")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK || !strings.Contains(recOK.Body.String(), tok) {
		t.Fatalf("esperava 200 com bridge JS na primeira leitura same-origin, obtido %d", recOK.Code)
	}

	// 5. Reutilizar o mesmo nonce (replay) deve falhar com 403
	reqReplay := httptest.NewRequest(http.MethodGet, "/drivesync-bridge.js?nonce="+nonce, nil)
	reqReplay.Header.Set("Sec-Fetch-Site", "same-origin")
	recReplay := httptest.NewRecorder()
	h.ServeHTTP(recReplay, reqReplay)
	if recReplay.Code != http.StatusForbidden || strings.Contains(recReplay.Body.String(), tok) {
		t.Fatalf("replay do nonce deveria falhar com 403, obtido %d", recReplay.Code)
	}
}

func TestAPIAuthAntiCSRFAndHeaderOnly(t *testing.T) {
	const tok = "tok-api-test"
	h, _, _ := newSecurityTestHandler(t, tok)

	// 1. ?token= na query string NÃO pode autenticar rotas /api/*
	recQuery := httptest.NewRecorder()
	h.ServeHTTP(recQuery, httptest.NewRequest(http.MethodGet, "/api/snapshot?token="+tok, nil))
	if recQuery.Code != http.StatusUnauthorized {
		t.Fatalf("query ?token= deveria retornar 401 em /api/*, obtido %d", recQuery.Code)
	}

	// 2. Sec-Fetch-Site: cross-site bloqueado mesmo com header
	reqCross := httptest.NewRequest(http.MethodPost, "/api/sync-all", nil)
	reqCross.Header.Set("X-DriveSync-Token", tok)
	reqCross.Header.Set("Sec-Fetch-Site", "cross-site")
	recCross := httptest.NewRecorder()
	h.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("Sec-Fetch-Site: cross-site deveria retornar 403, obtido %d", recCross.Code)
	}

	// 3. Origin externo e Origin: null bloqueados
	for _, orig := range []string{"https://evil.example", "null"} {
		reqOrig := httptest.NewRequest(http.MethodPost, "/api/sync-all", nil)
		reqOrig.Header.Set("X-DriveSync-Token", tok)
		reqOrig.Header.Set("Origin", orig)
		recOrig := httptest.NewRecorder()
		h.ServeHTTP(recOrig, reqOrig)
		if recOrig.Code != http.StatusForbidden {
			t.Fatalf("Origin %q deveria retornar 403, obtido %d", orig, recOrig.Code)
		}
	}

	// 4. Content-Type: text/plain em mutação bloqueado com 415
	reqText := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(`{"pollIntervalSeconds":15}`))
	reqText.Header.Set("X-DriveSync-Token", tok)
	reqText.Header.Set("Content-Type", "text/plain")
	recText := httptest.NewRecorder()
	h.ServeHTTP(recText, reqText)
	if recText.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("Content-Type: text/plain deveria retornar 415, obtido %d", recText.Code)
	}

	// 5. Header válido + application/json retorna 200
	reqJSON := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(`{"pollIntervalSeconds":20}`))
	reqJSON.Header.Set("X-DriveSync-Token", tok)
	reqJSON.Header.Set("Content-Type", "application/json")
	recJSON := httptest.NewRecorder()
	h.ServeHTTP(recJSON, reqJSON)
	if recJSON.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings válido deveria retornar 200, obtido %d: %s", recJSON.Code, recJSON.Body.String())
	}
}

func TestVaultAndStreamLaunchPathConfinement(t *testing.T) {
	const tok = "tok-path-test"
	h, tmp, authDir := newSecurityTestHandler(t, tok)

	outsideFile := filepath.Join(tmp, "segredo-externo.txt")
	if err := os.WriteFile(outsideFile, []byte("confidencial"), 0o600); err != nil {
		t.Fatal(err)
	}
	insideFile := filepath.Join(authDir, "doc.txt")
	if err := os.WriteFile(insideFile, []byte("conteudo-ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	postJSON := func(path string, payload any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("X-DriveSync-Token", tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. Vault encrypt/decrypt fora das raízes autorizadas (incluindo ../)
	if rec := postJSON("/api/vault/encrypt", map[string]string{
		"sourcePath": outsideFile,
		"destPath":   filepath.Join(authDir, "out.dsvault"),
		"passphrase": "pass-segura-123",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para sourcePath externo, obtido %d", rec.Code)
	}
	if rec := postJSON("/api/vault/encrypt", map[string]string{
		"sourcePath": insideFile,
		"destPath":   filepath.Join(authDir, "..", "escape.dsvault"),
		"passphrase": "pass-segura-123",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para destPath com .. escapando da raiz, obtido %d", rec.Code)
	}
	if rec := postJSON("/api/vault/decrypt", map[string]string{
		"sourcePath": outsideFile,
		"destPath":   filepath.Join(authDir, "out.txt"),
		"passphrase": "pass-segura-123",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 em decrypt externo, obtido %d", rec.Code)
	}

	// 2. Symlink dentro da pasta apontando para arquivo externo (Unix)
	if runtime.GOOS != "windows" {
		symPath := filepath.Join(authDir, "link-fora.txt")
		if err := os.Symlink(outsideFile, symPath); err == nil {
			if rec := postJSON("/api/vault/encrypt", map[string]string{
				"sourcePath": symPath,
				"destPath":   filepath.Join(authDir, "sym.dsvault"),
				"passphrase": "pass-segura-123",
			}); rec.Code != http.StatusForbidden {
				t.Fatalf("esperava 403 para symlink apontando fora da raiz, obtido %d", rec.Code)
			}
		}
	}

	// 3. Stream launch: URL externa, caminho externo e native_pc não .exe
	if rec := postJSON("/api/stream/launch", map[string]string{
		"emulatorId": "mpv",
		"target":     "https://evil.example/video.mp4",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para URL externa em stream/launch, obtido %d", rec.Code)
	}
	if rec := postJSON("/api/stream/launch", map[string]string{
		"emulatorId": "pcsx2",
		"target":     outsideFile,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para caminho externo em stream/launch, obtido %d", rec.Code)
	}
	if rec := postJSON("/api/stream/launch", map[string]string{
		"emulatorId": "native_pc",
		"target":     insideFile,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para native_pc com arquivo não-.exe, obtido %d", rec.Code)
	}
}
