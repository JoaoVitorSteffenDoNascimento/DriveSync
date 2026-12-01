package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/drive"
	"github.com/brendha/drivesync/engine/internal/gamer"
	"github.com/brendha/drivesync/engine/internal/netstream"
	"github.com/brendha/drivesync/engine/internal/services"
	"github.com/brendha/drivesync/engine/internal/syncer"
)

func TestExtendedAPIEndpointsEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "ext.db")
	store, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	folderDir := filepath.Join(tmp, "Jogos")
	if err := os.MkdirAll(folderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	isoPath := filepath.Join(folderDir, "gt4.iso")
	_ = os.WriteFile(isoPath, bytes.Repeat([]byte("PS2GT4"), 1024), 0o644)
	_ = store.UpsertFolder(config.SyncFolderConfig{
		ID:        "f-jogos",
		Name:      "Jogos",
		LocalPath: folderDir,
		Kind:      config.FolderKindPersonal,
	})

	auth := drive.NewAuthManager(store, tmp)
	sy := syncer.New(store, nil, nil)
	svcMgr := services.NewManager(store, tmp)
	streamSrv, err := netstream.NewServer(store, tmp, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer streamSrv.Stop()

	srv := NewServer("tok-ext", store, auth, sy, nil, nil)
	srv.SetServicesManager(svcMgr)
	srv.SetStreamServer(streamSrv)
	srv.SetGamerManager(gamer.NewManager(store, tmp))
	srv.SetDiagnosticsMeta(dbPath, time.Now().Add(-5*time.Second))
	h := srv.Handler()

	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var rBody *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rBody = bytes.NewReader(raw)
		} else {
			rBody = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rBody)
		req.Header.Set("X-DriveSync-Token", "tok-ext")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. Serviços externos (POST + GET + Snapshot sem vazar segredo)
	recSvc := doReq(http.MethodPost, "/api/services/external", map[string]any{
		"provider": "gitlab",
		"name":     "Meu GitLab",
		"endpoint": "https://gitlab.com",
		"secret":   "glpat-nao-pode-vazar",
		"enabled":  true,
	})
	if recSvc.Code != http.StatusOK || strings.Contains(recSvc.Body.String(), "glpat-nao-pode-vazar") {
		t.Fatalf("POST external service falhou ou vazou segredo: %d %s", recSvc.Code, recSvc.Body.String())
	}

	// 2. Stream Start (porta 0 efêmera) -> Status -> Files -> Share Link -> Emulators -> Stop
	recStart := doReq(http.MethodPost, "/api/stream/start", map[string]any{"port": 0, "bindLan": false})
	if recStart.Code != http.StatusOK {
		t.Fatalf("stream/start falhou: %d %s", recStart.Code, recStart.Body.String())
	}
	var st config.StreamStatus
	_ = json.Unmarshal(recStart.Body.Bytes(), &st)
	if !st.Running || st.Port <= 0 {
		t.Fatalf("stream deveria estar rodando: %+v", st)
	}

	recFiles := doReq(http.MethodGet, "/api/stream/files?category=game_iso", nil)
	if recFiles.Code != http.StatusOK || !strings.Contains(recFiles.Body.String(), "gt4.iso") {
		t.Fatalf("stream/files falhou: %d %s", recFiles.Code, recFiles.Body.String())
	}

	recShare := doReq(http.MethodPost, "/api/stream/share-link", map[string]any{
		"folderId":     "f-jogos",
		"relativePath": "gt4.iso",
		"ttlMinutes":   15,
	})
	var shareLink config.StreamShareLink
	_ = json.Unmarshal(recShare.Body.Bytes(), &shareLink)
	if recShare.Code != http.StatusCreated || !strings.HasPrefix(shareLink.QRSVG, "<svg ") {
		t.Fatalf("stream/share-link falhou: %d %+v", recShare.Code, shareLink)
	}

	recStop := doReq(http.MethodPost, "/api/stream/stop", nil)
	if recStop.Code != http.StatusOK {
		t.Fatalf("stream/stop falhou: %d", recStop.Code)
	}

	// 3. Search, Storage, Duplicates, Ignore, Verify, Tags, Vault, GameMode, MemoryProfile, Diagnostics, CompactDB, Backup
	if rec := doReq(http.MethodGet, "/api/search?q=gt4&ext=iso", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "gt4.iso") {
		t.Fatalf("/api/search falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPut, "/api/folders/f-jogos/ignore", map[string]string{"content": "*.tmp\n"}); rec.Code != http.StatusOK {
		t.Fatalf("PUT ignore falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/api/folders/f-jogos/ignore", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "*.tmp") {
		t.Fatalf("GET ignore falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/api/folders/f-jogos/verify", nil); rec.Code != http.StatusOK {
		t.Fatalf("POST verify falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/api/vault/encrypt", map[string]string{
		"sourcePath": filepath.Join(tmp, "fora.txt"),
		"destPath":   filepath.Join(folderDir, "fora.dsvault"),
		"passphrase": "123456-vault-pass",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("vault/encrypt deveria bloquear path fora da pasta autorizada, obtido %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/api/stream/launch", map[string]string{
		"emulatorId": "native_pc",
		"target":     filepath.Join(tmp, "calc.exe"),
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("stream/launch deveria bloquear execução fora da pasta autorizada, obtido %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/api/vault/encrypt", map[string]string{
		"sourcePath": isoPath,
		"destPath":   filepath.Join(folderDir, "gt4.iso.dsvault"),
		"passphrase": "123456-vault-pass",
	}); rec.Code != http.StatusOK {
		t.Fatalf("vault/encrypt falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/api/vault/decrypt", map[string]string{
		"sourcePath": filepath.Join(folderDir, "gt4.iso.dsvault"),
		"destPath":   filepath.Join(folderDir, "gt4-dec.iso"),
		"passphrase": "123456-vault-pass",
	}); rec.Code != http.StatusOK {
		t.Fatalf("vault/decrypt falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/api/settings/game-mode", map[string]bool{"enabled": true}); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"gameMode":true`) {
		t.Fatalf("game-mode falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/api/settings/memory-profile", map[string]string{"profile": "ultra_light"}); rec.Code != http.StatusOK {
		t.Fatalf("memory-profile falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/api/diagnostics", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"memoryProfile":"ultra_light"`) {
		t.Fatalf("diagnostics falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodPost, "/api/diagnostics/compact-db", nil); rec.Code != http.StatusOK {
		t.Fatalf("compact-db falhou: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(http.MethodGet, "/api/backup/export", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"f-jogos"`) {
		t.Fatalf("backup/export falhou: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Snapshot deve conter netstream e serviço externo cadastrado
	recSnap := doReq(http.MethodGet, "/api/snapshot", nil)
	if recSnap.Code != http.StatusOK || !strings.Contains(recSnap.Body.String(), `"netstream"`) || !strings.Contains(recSnap.Body.String(), `"Meu GitLab"`) {
		t.Fatalf("snapshot não enriqueceu services corretamente: %d %s", recSnap.Code, recSnap.Body.String())
	}

	// 5. Fluxo completo das rotas /api/gamer/*
	gamerLib := filepath.Join(tmp, "GamerLiveLib")
	recGamerInit := doReq(http.MethodPost, "/api/gamer/init", map[string]any{
		"basePath":       gamerLib,
		"playerName":     "Joao",
		"registerFolder": true,
		"kind":           "master",
	})
	if recGamerInit.Code != http.StatusOK {
		t.Fatalf("POST /api/gamer/init falhou: %d %s", recGamerInit.Code, recGamerInit.Body.String())
	}
	var gamerOv config.GamerOverview
	_ = json.Unmarshal(recGamerInit.Body.Bytes(), &gamerOv)
	if !gamerOv.Initialized || !gamerOv.AllowLargeFiles || gamerOv.MaxFileBytes != config.LargeLibraryMaxUploadBytes {
		t.Fatalf("GamerOverview inesperado após init: %+v", gamerOv)
	}

	recGamerOv := doReq(http.MethodGet, "/api/gamer/overview", nil)
	if recGamerOv.Code != http.StatusOK || !strings.Contains(recGamerOv.Body.String(), "SuperTuxKart") {
		t.Fatalf("GET /api/gamer/overview falhou: %d %s", recGamerOv.Code, recGamerOv.Body.String())
	}

	recNewProf := doReq(http.MethodPost, "/api/gamer/profiles", map[string]string{
		"name":        "Maria",
		"avatarColor": "#10b981",
	})
	if recNewProf.Code != http.StatusCreated {
		t.Fatalf("POST /api/gamer/profiles falhou: %d %s", recNewProf.Code, recNewProf.Body.String())
	}
	var mariaProf config.PlayerProfile
	_ = json.Unmarshal(recNewProf.Body.Bytes(), &mariaProf)

	recAct := doReq(http.MethodPost, "/api/gamer/profiles/activate", map[string]string{"playerId": mariaProf.ID})
	if recAct.Code != http.StatusOK || !strings.Contains(recAct.Body.String(), mariaProf.ID) {
		t.Fatalf("POST /api/gamer/profiles/activate falhou: %d %s", recAct.Code, recAct.Body.String())
	}

	_ = os.WriteFile(filepath.Join(mariaProf.SavePath, "fase1.sav"), []byte("SAVE_ORIGINAL"), 0o644)
	recSnapCreate := doReq(http.MethodPost, "/api/gamer/saves/snapshot", map[string]string{
		"playerId": mariaProf.ID,
		"label":    "Checkpoint 1",
	})
	if recSnapCreate.Code != http.StatusCreated {
		t.Fatalf("POST /api/gamer/saves/snapshot falhou: %d %s", recSnapCreate.Code, recSnapCreate.Body.String())
	}
	var createdSnap config.SaveSnapshot
	_ = json.Unmarshal(recSnapCreate.Body.Bytes(), &createdSnap)

	_ = os.WriteFile(filepath.Join(mariaProf.SavePath, "fase1.sav"), []byte("SAVE_ALTERADO"), 0o644)
	recRestore := doReq(http.MethodPost, "/api/gamer/saves/restore", map[string]string{
		"playerId":   mariaProf.ID,
		"snapshotId": createdSnap.ID,
	})
	if recRestore.Code != http.StatusOK || !strings.Contains(recRestore.Body.String(), `"restoredFiles":1`) {
		t.Fatalf("POST /api/gamer/saves/restore falhou: %d %s", recRestore.Code, recRestore.Body.String())
	}
	restoredData, _ := os.ReadFile(filepath.Join(mariaProf.SavePath, "fase1.sav"))
	if string(restoredData) != "SAVE_ORIGINAL" {
		t.Fatalf("conteúdo restaurado inesperado: %q", string(restoredData))
	}

	recSnapsList := doReq(http.MethodGet, "/api/gamer/saves/snapshots?playerId="+mariaProf.ID, nil)
	if recSnapsList.Code != http.StatusOK || !strings.Contains(recSnapsList.Body.String(), createdSnap.ID) {
		t.Fatalf("GET /api/gamer/saves/snapshots falhou: %d %s", recSnapsList.Code, recSnapsList.Body.String())
	}

	usbDir := filepath.Join(tmp, "USBDest")
	_ = os.MkdirAll(usbDir, 0o755)
	recUSB := doReq(http.MethodPost, "/api/gamer/usb-kit/build", map[string]any{
		"targetDir":    usbDir,
		"libraryName":  "Jogos API",
		"includeSeed":  true,
		"includeSaves": false,
	})
	if recUSB.Code != http.StatusCreated || !strings.Contains(recUSB.Body.String(), "instalar-neste-pc.bat") {
		t.Fatalf("POST /api/gamer/usb-kit/build falhou: %d %s", recUSB.Code, recUSB.Body.String())
	}

	recListProf := doReq(http.MethodGet, "/api/gamer/profiles", nil)
	if recListProf.Code != http.StatusOK || !strings.Contains(recListProf.Body.String(), "Maria") {
		t.Fatalf("GET /api/gamer/profiles falhou: %d %s", recListProf.Code, recListProf.Body.String())
	}

	recDelProf := doReq(http.MethodDelete, "/api/gamer/profiles?id="+mariaProf.ID, nil)
	if recDelProf.Code != http.StatusOK || !strings.Contains(recDelProf.Body.String(), `"deleted":true`) {
		t.Fatalf("DELETE /api/gamer/profiles falhou: %d %s", recDelProf.Code, recDelProf.Body.String())
	}
}

type gamerAutoLinkMockDrive struct {
	apiMockDrive
	createdName string
	createdID   string
}

func (g *gamerAutoLinkMockDrive) CreateFolder(_ context.Context, name, _ string) (config.RemoteFolderItem, error) {
	g.createdName = name
	g.createdID = "remote-jogos-auto-id"
	return config.RemoteFolderItem{ID: g.createdID, Name: name}, nil
}

func TestGamerInitAutoLinksRemoteGoogleDriveFolder(t *testing.T) {
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "gamer-autolink.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	gamerLib := filepath.Join(tmp, "Jogos-DriveSync")
	_ = os.MkdirAll(gamerLib, 0o755)
	// Simula pasta pré-registrada sem RemoteFolderID (cenário de quem inicializou antes de autenticar)
	_ = store.UpsertFolder(config.SyncFolderConfig{
		ID:        "f-gamer-sem-remoto",
		Name:      "Jogos DriveSync",
		LocalPath: gamerLib,
		Kind:      config.FolderKindMaster,
	})

	mockDrive := &gamerAutoLinkMockDrive{}
	auth := drive.NewAuthManager(store, tmp)
	gm := gamer.NewManager(store, tmp)
	srv := NewServer("tok-gamer", store, auth, nil, nil, nil)
	srv.SetDriveFactory(func(context.Context) (drive.API, error) { return mockDrive, nil })
	srv.SetGamerManager(gm)
	h := srv.Handler()

	body, _ := json.Marshal(map[string]any{
		"basePath":       gamerLib,
		"folderName":     "Jogos DriveSync",
		"registerFolder": true,
		"kind":           "master",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/gamer/init", bytes.NewReader(body))
	req.Header.Set("X-DriveSync-Token", "tok-gamer")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/gamer/init falhou: %d %s", rec.Code, rec.Body.String())
	}

	var ov config.GamerOverview
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if ov.FolderID != "f-gamer-sem-remoto" {
		t.Fatalf("esperava reaproveitar folderId existente, obtido %q", ov.FolderID)
	}
	f, err := store.GetFolder(ov.FolderID)
	if err != nil {
		t.Fatal(err)
	}
	if f.RemoteFolderID != "remote-jogos-auto-id" {
		t.Fatalf("esperava vínculo automático com remote-jogos-auto-id, obtido %q", f.RemoteFolderID)
	}
	if mockDrive.createdName != "Jogos DriveSync" {
		t.Fatalf("esperava criação da pasta remota 'Jogos DriveSync', obtido %q", mockDrive.createdName)
	}

	// Re-executar InitGamerLibrary offline (sem remoteFolderId) deve preservar o vínculo remoto já salvo
	_, err = gm.InitGamerLibrary(config.GamerInitInput{
		BasePath:       gamerLib,
		FolderName:     "Jogos DriveSync",
		RegisterFolder: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	fAfter, err := store.GetFolder(ov.FolderID)
	if err != nil {
		t.Fatal(err)
	}
	if fAfter.RemoteFolderID != "remote-jogos-auto-id" {
		t.Fatalf("esperava preservar RemoteFolderID após reinicialização offline, obtido %q", fAfter.RemoteFolderID)
	}
}
