package netstream

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/drive"
)

type fakeCloudReader struct {
	data      []byte
	downloads atomic.Int64
}

func (f *fakeCloudReader) DownloadRange(_ context.Context, _ string, start, end int64) ([]byte, int64, error) {
	f.downloads.Add(1)
	if start >= int64(len(f.data)) {
		return nil, int64(len(f.data)), io.EOF
	}
	if end >= int64(len(f.data)) {
		end = int64(len(f.data)) - 1
	}
	out := make([]byte, end-start+1)
	copy(out, f.data[start:end+1])
	return out, int64(len(f.data)), nil
}

func (f *fakeCloudReader) GetFileMeta(_ context.Context, fileID string) (drive.RemoteEntry, error) {
	return drive.RemoteEntry{
		ID:      fileID,
		Name:    "shadow-of-the-colossus.iso",
		Size:    int64(len(f.data)),
		ModTime: time.Now(),
	}, nil
}

func setupTestStreamServer(t *testing.T, cloud CloudRangeReader) (*Server, *db.Store, config.SyncFolderConfig) {
	t.Helper()
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "stream.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	folderDir := filepath.Join(tmp, "JogosPS2")
	if err := os.MkdirAll(folderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Cria pseudo-ISO de 128 KiB para testar seeks HTTP Range
	isoContent := make([]byte, 128*1024)
	for i := range isoContent {
		isoContent[i] = byte(i % 251)
	}
	copy(isoContent[0x8000:], []byte("CD001PLAYSTATION2_ISO"))
	if err := os.WriteFile(filepath.Join(folderDir, "god-of-war.iso"), isoContent, 0o644); err != nil {
		t.Fatal(err)
	}

	folder := config.SyncFolderConfig{
		ID:        "folder-ps2",
		Name:      "Jogos PS2",
		LocalPath: folderDir,
		Kind:      config.FolderKindPersonal,
	}
	if err := store.UpsertFolder(folder); err != nil {
		t.Fatal(err)
	}

	srv, err := NewServer(store, tmp, func(context.Context) (CloudRangeReader, error) {
		return cloud, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv, store, folder
}

func TestLocalHTTPByteRange206(t *testing.T) {
	srv, _, _ := setupTestStreamServer(t, nil)
	handler := srv.Handler()

	// Busca exatamente o descritor ISO9660 no offset 0x8000 (32768)
	req := httptest.NewRequest(http.MethodGet, "/files/folder-ps2/god-of-war.iso", nil)
	req.Header.Set("Range", "bytes=32768-32788")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusPartialContent {
		t.Fatalf("esperava 206 Partial Content, obtido %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "CD001PLAYSTATION2_ISO" {
		t.Fatalf("conteúdo Range inesperado: %q", got)
	}
	if rec.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("Accept-Ranges ausente: %v", rec.Header())
	}
	st := srv.Status()
	if st.RangeRequests != 1 || st.BytesServed != 21 {
		t.Fatalf("estatísticas inesperadas: rangeRequests=%d bytesServed=%d", st.RangeRequests, st.BytesServed)
	}
}

func TestCloudStreamingBlockCacheLRUAndPrefetch(t *testing.T) {
	cloudPayload := bytes.Repeat([]byte("PS2ISO-BLOCK-DATA-"), 2000) // ~36 KiB
	fake := &fakeCloudReader{data: cloudPayload}
	srv, _, _ := setupTestStreamServer(t, fake)

	// Usa blocos de 4 KiB e teto de 8 KiB para testar eviction LRU facilmente
	bc, err := NewBlockCache(filepath.Join(t.TempDir(), "lru"), 8*1024, 4*1024)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetBlockCache(bc)

	// 1. PrefetchHeader deve carregar blocos 0 e 1 (8 KiB)
	blocks, loadedBytes, err := srv.PrefetchHeader(context.Background(), "cloud-iso-1", int64(len(cloudPayload)))
	if err != nil {
		t.Fatalf("PrefetchHeader falhou: %v", err)
	}
	if blocks != 2 || loadedBytes != 8*1024 {
		t.Fatalf("esperava 2 blocos (8192 bytes), obtido %d blocos (%d bytes)", blocks, loadedBytes)
	}
	if fake.downloads.Load() != 2 {
		t.Fatalf("esperava 2 downloads remotos no prefetch, obtido %d", fake.downloads.Load())
	}

	// 2. Requisição Range dentro do bloco 0 deve ser 100% cache hit (zero novos downloads!)
	handler := srv.Handler()
	reqHit := httptest.NewRequest(http.MethodGet, "/cloud/folder-ps2/cloud-iso-1/sotc.iso", nil)
	reqHit.Header.Set("Range", "bytes=100-199")
	recHit := httptest.NewRecorder()
	handler.ServeHTTP(recHit, reqHit)
	if recHit.Code != http.StatusPartialContent {
		t.Fatalf("esperava 206 no cloud stream, obtido %d: %s", recHit.Code, recHit.Body.String())
	}
	if !bytes.Equal(recHit.Body.Bytes(), cloudPayload[100:200]) {
		t.Fatal("payload retornado pelo cloud stream não bate com origem")
	}
	if fake.downloads.Load() != 2 {
		t.Fatalf("esperava cache hit sem novos downloads, obtido %d downloads", fake.downloads.Load())
	}

	// 3. Requisição em bloco 5 força eviction LRU (teto = 8 KiB -> máx 2 blocos em disco)
	reqEvict := httptest.NewRequest(http.MethodGet, "/cloud/folder-ps2/cloud-iso-1/sotc.iso", nil)
	reqEvict.Header.Set("Range", "bytes=20480-20579")
	recEvict := httptest.NewRecorder()
	handler.ServeHTTP(recEvict, reqEvict)
	if recEvict.Code != http.StatusPartialContent {
		t.Fatalf("esperava 206 após seek distante, obtido %d", recEvict.Code)
	}
	hits, _, curBytes, maxBytes := bc.Stats()
	if hits == 0 || curBytes > maxBytes {
		t.Fatalf("LRU fora do limite: hits=%d cur=%d max=%d", hits, curBytes, maxBytes)
	}
}

func TestWebDAVPropfindAndRangeGet(t *testing.T) {
	srv, _, _ := setupTestStreamServer(t, nil)
	handler := srv.Handler()

	// OPTIONS /dav/
	reqOpt := httptest.NewRequest(http.MethodOptions, "/dav/", nil)
	recOpt := httptest.NewRecorder()
	handler.ServeHTTP(recOpt, reqOpt)
	if recOpt.Code != http.StatusOK || recOpt.Header().Get("DAV") != "1" {
		t.Fatalf("OPTIONS WebDAV falhou: code=%d DAV=%q", recOpt.Code, recOpt.Header().Get("DAV"))
	}

	// PROPFIND /dav/folder-ps2/
	reqPF := httptest.NewRequest("PROPFIND", "/dav/folder-ps2/", nil)
	reqPF.Header.Set("Depth", "1")
	recPF := httptest.NewRecorder()
	handler.ServeHTTP(recPF, reqPF)
	if recPF.Code != http.StatusMultiStatus {
		t.Fatalf("esperava 207 Multi-Status, obtido %d: %s", recPF.Code, recPF.Body.String())
	}

	var parsed struct {
		Responses []struct {
			Href string `xml:"href"`
		} `xml:"response"`
	}
	if err := xml.Unmarshal(recPF.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("XML WebDAV inválido: %v", err)
	}
	foundISO := false
	for _, r := range parsed.Responses {
		if strings.HasSuffix(r.Href, "/god-of-war.iso") {
			foundISO = true
		}
	}
	if !foundISO {
		t.Fatalf("god-of-war.iso não apareceu no PROPFIND: %+v", parsed.Responses)
	}

	// GET Range via /dav/
	reqGet := httptest.NewRequest(http.MethodGet, "/dav/folder-ps2/god-of-war.iso", nil)
	reqGet.Header.Set("Range", "bytes=32768-32772")
	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusPartialContent || recGet.Body.String() != "CD001" {
		t.Fatalf("GET Range WebDAV falhou: code=%d body=%q", recGet.Code, recGet.Body.String())
	}

	// Escrita WebDAV deve ser bloqueada (somente leitura)
	reqPut := httptest.NewRequest(http.MethodPut, "/dav/folder-ps2/hack.txt", strings.NewReader("nope"))
	recPut := httptest.NewRecorder()
	handler.ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusMethodNotAllowed {
		t.Fatalf("esperava 405 em PUT WebDAV, obtido %d", recPut.Code)
	}
}

func TestShareLinksValidExpiredAndQRSVG(t *testing.T) {
	srv, _, _ := setupTestStreamServer(t, nil)
	handler := srv.Handler()

	link, err := srv.CreateShareLink("folder-ps2", "god-of-war.iso", 30)
	if err != nil {
		t.Fatalf("CreateShareLink: %v", err)
	}
	if !strings.HasPrefix(link.QRSVG, "<svg ") || !strings.HasSuffix(link.QRSVG, "</svg>") {
		t.Fatalf("QR SVG inválido: %q", link.QRSVG[:min(80, len(link.QRSVG))])
	}

	// Link válido -> 200 OK
	reqValid := httptest.NewRequest(http.MethodGet, "/share/"+link.Token, nil)
	recValid := httptest.NewRecorder()
	handler.ServeHTTP(recValid, reqValid)
	if recValid.Code != http.StatusOK || recValid.Body.Len() != 128*1024 {
		t.Fatalf("share link válido falhou: code=%d len=%d", recValid.Code, recValid.Body.Len())
	}

	// Link expirado -> 410 Gone
	srv.RevokeShareLink(link.Token)
	reqExp := httptest.NewRequest(http.MethodGet, "/share/"+link.Token, nil)
	recExp := httptest.NewRecorder()
	handler.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusGone {
		t.Fatalf("esperava 410 Gone para share expirado, obtido %d", recExp.Code)
	}
}

type slowCloudReader struct {
	data      []byte
	delay     time.Duration
	downloads atomic.Int64
}

func (s *slowCloudReader) DownloadRange(_ context.Context, _ string, start, end int64) ([]byte, int64, error) {
	s.downloads.Add(1)
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	if start >= int64(len(s.data)) {
		return nil, int64(len(s.data)), io.EOF
	}
	if end >= int64(len(s.data)) {
		end = int64(len(s.data)) - 1
	}
	out := make([]byte, end-start+1)
	copy(out, s.data[start:end+1])
	return out, int64(len(s.data)), nil
}

func (s *slowCloudReader) GetFileMeta(_ context.Context, fileID string) (drive.RemoteEntry, error) {
	return drive.RemoteEntry{
		ID:      fileID,
		Name:    "multiplayer-iso.bin",
		Size:    int64(len(s.data)),
		ModTime: time.Now(),
	}, nil
}

func TestMultiPlayerSingleflightRAMCacheAndReadAhead(t *testing.T) {
	payload := bytes.Repeat([]byte("MP-LOW-LATENCY-"), 2048) // ~30 KiB (8 blocos de 4 KiB)
	slow := &slowCloudReader{data: payload, delay: 35 * time.Millisecond}
	srv, _, _ := setupTestStreamServer(t, slow)

	bc, err := NewBlockCache(filepath.Join(t.TempDir(), "mp-cache"), 64*1024, 4*1024)
	if err != nil {
		t.Fatal(err)
	}
	bc.SetRAMMaxBytes(32 * 1024)
	srv.SetBlockCache(bc)
	handler := srv.Handler()

	// 1) 12 jogadores simultâneos pedindo exatamente o mesmo bloco (bloco 0) -> singleflight deve fazer APENAS 1 download!
	const players = 12
	var wg sync.WaitGroup
	errs := make(chan string, players)
	for i := 0; i < players; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/cloud/folder-ps2/mp-game-1/game.iso", nil)
			req.Header.Set("Range", "bytes=0-127")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusPartialContent {
				errs <- "status != 206"
				return
			}
			if !bytes.Equal(rec.Body.Bytes(), payload[:128]) {
				errs <- "payload divergente"
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("erro em cliente concorrente: %s", e)
	}
	if dl := slow.downloads.Load(); dl != 1 {
		t.Fatalf("singleflight falhou: esperava exatamente 1 download remoto para %d jogadores, obtido %d", players, dl)
	}

	st := srv.Status()
	if st.CoalescedWaits == 0 {
		t.Fatalf("esperava CoalescedWaits > 0 para 12 jogadores simultâneos, obtido %d", st.CoalescedWaits)
	}
	if st.AvgCloudLatencyMs <= 0 || st.LastCloudLatencyMs <= 0 {
		t.Fatalf("esperava métricas de latência nuvem > 0, obtido avg=%d last=%d", st.AvgCloudLatencyMs, st.LastCloudLatencyMs)
	}

	// 2) Próximo jogador lendo bloco 0 deve vir 100% do L1 RAM Cache (0 downloads extras, ramCacheHits > 0)
	reqRam := httptest.NewRequest(http.MethodGet, "/cloud/folder-ps2/mp-game-1/game.iso", nil)
	reqRam.Header.Set("Range", "bytes=64-191")
	recRam := httptest.NewRecorder()
	handler.ServeHTTP(recRam, reqRam)
	if recRam.Code != http.StatusPartialContent || !bytes.Equal(recRam.Body.Bytes(), payload[64:192]) {
		t.Fatalf("leitura via RAM L1 falhou: code=%d", recRam.Code)
	}
	if slow.downloads.Load() != 1 {
		t.Fatalf("esperava 0 novos downloads após hit em L1 RAM, obtido %d", slow.downloads.Load())
	}
	stAfterRam := srv.Status()
	if stAfterRam.RAMCacheHits == 0 || stAfterRam.RAMCacheBytes == 0 {
		t.Fatalf("esperava RAMCacheHits > 0 e RAMCacheBytes > 0, obtido hits=%d bytes=%d", stAfterRam.RAMCacheHits, stAfterRam.RAMCacheBytes)
	}

	// 3) Leitura sequencial (blocos 0 -> 1) dispara read-ahead em background para blocos 2 e 3
	reqSeq := httptest.NewRequest(http.MethodGet, "/cloud/folder-ps2/mp-game-1/game.iso", nil)
	reqSeq.Header.Set("Range", "bytes=0-8191")
	recSeq := httptest.NewRecorder()
	handler.ServeHTTP(recSeq, reqSeq)
	if recSeq.Code != http.StatusPartialContent || len(recSeq.Body.Bytes()) != 8192 {
		t.Fatalf("leitura sequencial 0-8191 falhou: code=%d len=%d", recSeq.Code, len(recSeq.Body.Bytes()))
	}
	// Aguarda brevemente o read-ahead assíncrono terminar
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if bc.Has("mp-game-1", 2) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !bc.Has("mp-game-1", 2) {
		t.Fatal("esperava bloco 2 pré-carregado no cache via read-ahead sequencial")
	}
}

func TestWebDAVCloudOnlyPropfindAndRangeStream(t *testing.T) {
	romData := bytes.Repeat([]byte("GBA-ROM-CLOUD-STREAM-"), 1024) // 21 KiB
	fakeCloud := &fakeCloudReader{data: romData}
	srv, store, folder := setupTestStreamServer(t, fakeCloud)
	handler := srv.Handler()

	// Registra arquivo somente na nuvem (não existe em folder.LocalPath)
	err := store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:      folder.ID,
		RelativePath:  "Biblioteca/GBA/Celeste.gba",
		RemoteFileID:  "gdrive-celeste-123",
		RemoteModTime: time.Now().UTC().Format(time.RFC3339),
		LocalSize:     int64(len(romData)),
		Origin:        "remote",
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1) PROPFIND na raiz da pasta deve listar tanto o arquivo local quanto a pasta virtual Biblioteca/
	reqRoot := httptest.NewRequest("PROPFIND", "/dav/"+folder.ID+"/", nil)
	reqRoot.Header.Set("Depth", "1")
	recRoot := httptest.NewRecorder()
	handler.ServeHTTP(recRoot, reqRoot)
	if recRoot.Code != http.StatusMultiStatus {
		t.Fatalf("PROPFIND raiz falhou: %d %s", recRoot.Code, recRoot.Body.String())
	}
	if !strings.Contains(recRoot.Body.String(), "god-of-war.iso") || !strings.Contains(recRoot.Body.String(), "/Biblioteca/") {
		t.Fatalf("esperava god-of-war.iso e pasta virtual Biblioteca/ no PROPFIND raiz: %s", recRoot.Body.String())
	}

	// 2) PROPFIND na subpasta virtual Biblioteca/GBA/ (inexistente no disco local)
	reqSub := httptest.NewRequest("PROPFIND", "/dav/"+folder.ID+"/Biblioteca/GBA/", nil)
	reqSub.Header.Set("Depth", "1")
	recSub := httptest.NewRecorder()
	handler.ServeHTTP(recSub, reqSub)
	if recSub.Code != http.StatusMultiStatus {
		t.Fatalf("PROPFIND subpasta virtual falhou: %d %s", recSub.Code, recSub.Body.String())
	}
	if !strings.Contains(recSub.Body.String(), "Celeste.gba") {
		t.Fatalf("esperava Celeste.gba no PROPFIND da subpasta virtual: %s", recSub.Body.String())
	}

	// 3) PROPFIND Depth 0 diretamente no arquivo somente na nuvem
	reqFileProp := httptest.NewRequest("PROPFIND", "/dav/"+folder.ID+"/Biblioteca/GBA/Celeste.gba", nil)
	reqFileProp.Header.Set("Depth", "0")
	recFileProp := httptest.NewRecorder()
	handler.ServeHTTP(recFileProp, reqFileProp)
	if recFileProp.Code != http.StatusMultiStatus || !strings.Contains(recFileProp.Body.String(), "Celeste.gba") {
		t.Fatalf("PROPFIND do arquivo virtual falhou: %d %s", recFileProp.Code, recFileProp.Body.String())
	}

	// 4) GET com Range no WebDAV deve fazer streaming direto da nuvem (HTTP 206) sem existir no disco local
	reqGet := httptest.NewRequest(http.MethodGet, "/dav/"+folder.ID+"/Biblioteca/GBA/Celeste.gba", nil)
	reqGet.Header.Set("Range", "bytes=0-63")
	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusPartialContent {
		t.Fatalf("GET Range WebDAV nuvem falhou: %d %s", recGet.Code, recGet.Body.String())
	}
	if !bytes.Equal(recGet.Body.Bytes(), romData[:64]) {
		t.Fatalf("payload do WebDAV nuvem diverge do esperado")
	}
	if fakeCloud.downloads.Load() == 0 {
		t.Fatal("esperava ao menos 1 leitura na nuvem para arquivo WebDAV cloud-only")
	}
}

func TestCloudOnlyAndOneClickPlayDryRun(t *testing.T) {
	romData := bytes.Repeat([]byte("GBA-ONECLICK-CLOUD-"), 512)
	fakeCloud := &fakeCloudReader{data: romData}
	srv, store, folder := setupTestStreamServer(t, fakeCloud)
	defer srv.Stop()

	// Cria arquivo local + registro sincronizado no Google Drive
	gbaDir := filepath.Join(folder.LocalPath, "Biblioteca", "GBA")
	if err := os.MkdirAll(gbaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	localGBA := filepath.Join(gbaDir, "Celeste.gba")
	if err := os.WriteFile(localGBA, romData, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:      folder.ID,
		RelativePath:  "Biblioteca/GBA/Celeste.gba",
		RemoteFileID:  "gdrive-celeste-cloud-1",
		RemoteModTime: time.Now().UTC().Format(time.RFC3339),
		LocalSize:     int64(len(romData)),
		Origin:        "local",
	}); err != nil {
		t.Fatal(err)
	}

	// 1) Marca como 100% na nuvem -> deve apagar apenas cópia local e gravar IgnoredLocalDelete=true
	coRes, err := srv.SetFileCloudOnly(folder.ID, "Biblioteca/GBA/Celeste.gba")
	if err != nil {
		t.Fatalf("SetFileCloudOnly falhou: %v", err)
	}
	if !coRes.CloudOnly || coRes.FreedBytes != int64(len(romData)) {
		t.Fatalf("resultado cloud-only inesperado: %+v", coRes)
	}
	if _, statErr := os.Stat(localGBA); !os.IsNotExist(statErr) {
		t.Fatalf("esperava arquivo local removido após SetFileCloudOnly, statErr=%v", statErr)
	}
	syncedAfter, _ := store.GetSyncedFiles(folder.ID)
	rec := syncedAfter["Biblioteca/GBA/Celeste.gba"]
	if !rec.IgnoredLocalDelete {
		t.Fatal("esperava IgnoredLocalDelete=true após SetFileCloudOnly")
	}

	// 2) ListStreamFiles deve listar o jogo como 100% Nuvem com rótulo Game Boy Advance
	items, err := srv.ListStreamFiles(folder.ID, "game_iso")
	if err != nil {
		t.Fatal(err)
	}
	foundCloud := false
	for _, it := range items {
		if it.Name == "Celeste.gba" {
			foundCloud = true
			if it.LocalAvailable || !it.CloudAvailable || it.PlatformLabel != "Game Boy Advance" {
				t.Fatalf("item cloud-only inesperado: %+v", it)
			}
		}
	}
	if !foundCloud {
		t.Fatalf("Celeste.gba não apareceu em ListStreamFiles: %+v", items)
	}

	// 3) SelectBestEmulator deve priorizar mGBA para .gba quando instalado
	best, err := SelectBestEmulator(".gba", []config.EmulatorInfo{
		{ID: "retroarch", Name: "RetroArch", Installed: true, Category: "emulator", Extensions: []string{".gba"}},
		{ID: "mgba", Name: "mGBA", Installed: true, Category: "emulator", Extensions: []string{".gba"}},
	})
	if err != nil || best.ID != "mgba" {
		t.Fatalf("SelectBestEmulator(.gba) esperado mgba, obtido %+v err=%v", best, err)
	}

	// 4) PlayItem em modo DryRun deve auto-iniciar streaming e resolver alvo 100% nuvem sem precisar de configuração manual
	playRes, err := srv.PlayItem(context.Background(), config.StreamPlayInput{
		FolderID:     folder.ID,
		RelativePath: "Biblioteca/GBA/Celeste.gba",
		EmulatorID:   "mpv",
		DryRun:       true,
	}, "")
	if err != nil {
		t.Fatalf("PlayItem(DryRun) falhou: %v", err)
	}
	if !playRes.Launched || !playRes.CloudOnly || playRes.Mode != "cloud_http" || !strings.Contains(playRes.Target, "/cloud/") {
		t.Fatalf("PlayItem(DryRun) retornou resultado inesperado: %+v", playRes)
	}
}

func TestFolderAwareEmulatorSelectionAndPlatformLabels(t *testing.T) {
	allInstalled := []config.EmulatorInfo{
		{ID: "pcsx2", Name: "PCSX2 (PlayStation 2)", Installed: true, Category: "emulator", Extensions: []string{".iso", ".chd", ".elf"}},
		{ID: "rpcs3", Name: "RPCS3 (PlayStation 3)", Installed: true, Category: "emulator", Extensions: []string{".pkg", ".self"}},
		{ID: "duckstation", Name: "DuckStation (PlayStation 1)", Installed: true, Category: "emulator", Extensions: []string{".chd", ".cue", ".iso"}},
		{ID: "dolphin", Name: "Dolphin (GameCube / Wii)", Installed: true, Category: "emulator", Extensions: []string{".rvz", ".dol", ".iso"}},
		{ID: "ppsspp", Name: "PPSSPP (PlayStation Portable)", Installed: true, Category: "emulator", Extensions: []string{".iso", ".cso", ".pbp"}},
		{ID: "azahar", Name: "Azahar / Citra (Nintendo 3DS)", Installed: true, Category: "emulator", Extensions: []string{".3ds", ".3dsx"}},
		{ID: "ryujinx", Name: "Ryujinx (Nintendo Switch)", Installed: true, Category: "emulator", Extensions: []string{".nro", ".nsp", ".xci"}},
		{ID: "melonds", Name: "melonDS (Nintendo DS / DSi)", Installed: true, Category: "emulator", Extensions: []string{".nds"}},
		{ID: "mgba", Name: "mGBA (Game Boy Advance / GB / GBC)", Installed: true, Category: "emulator", Extensions: []string{".gba"}},
		{ID: "gzdoom", Name: "GZDoom / Freedoom (DOOM Open-Source)", Installed: true, Category: "emulator", Extensions: []string{".wad"}},
		{ID: "retroarch", Name: "RetroArch (Multi-Console)", Installed: true, Category: "emulator", Extensions: []string{".sfc", ".nes", ".n64"}},
	}

	cases := []struct {
		relPath  string
		ext      string
		wantID   string
		wantPlat string
	}{
		{"Biblioteca/PS2/demo.iso", ".iso", "pcsx2", "PlayStation 2"},
		{"Biblioteca/GameCube-Wii/demo.iso", ".iso", "dolphin", "GameCube / Wii"},
		{"Biblioteca/PSP/demo.iso", ".iso", "ppsspp", "PSP"},
		{"Biblioteca/PS1/demo.cue", ".cue", "duckstation", "PlayStation 1"},
		{"Biblioteca/PS3/demo.pkg", ".pkg", "rpcs3", "PlayStation 3"},
		{"Biblioteca/3DS/homebrew.3dsx", ".3dsx", "azahar", "Nintendo 3DS"},
		{"Biblioteca/Switch/homebrew.nro", ".nro", "ryujinx", "Nintendo Switch"},
		{"Biblioteca/NDS/homebrew.nds", ".nds", "melonds", "Nintendo DS"},
		{"Biblioteca/Doom-WADs/freedoom1.wad", ".wad", "gzdoom", "DOOM / Freedoom"},
		{"Biblioteca/GBA/celeste.gba", ".gba", "mgba", "Game Boy Advance"},
	}
	for _, tc := range cases {
		gotEmu, err := SelectBestEmulatorForPath(tc.relPath, tc.ext, allInstalled)
		if err != nil || gotEmu.ID != tc.wantID {
			t.Fatalf("SelectBestEmulatorForPath(%q, %q) = %q (err=%v), esperava %q", tc.relPath, tc.ext, gotEmu.ID, err, tc.wantID)
		}
		if gotPlat := PlatformLabelForPath(tc.relPath, tc.ext); gotPlat != tc.wantPlat {
			t.Fatalf("PlatformLabelForPath(%q, %q) = %q, esperava %q", tc.relPath, tc.ext, gotPlat, tc.wantPlat)
		}
	}

	// Garante que o binário 'dolphin' (gerenciador de arquivos KDE) nunca está na lista do Dolphin Emulator
	for _, spec := range knownEmulators {
		if spec.ID == "dolphin" {
			for _, b := range spec.Binaries {
				if b == "dolphin" {
					t.Fatal("binário 'dolphin' não deve ser usado para Dolphin Emulator no Linux (colide com gerenciador de arquivos KDE)")
				}
			}
		}
	}

	// Garante detecção de AppImage tanto direta quanto via symlink (ex.: ~/.local/bin/pcsx2-qt -> .../pcsx2-qt.AppImage)
	tmp := t.TempDir()
	appImg := filepath.Join(tmp, "pcsx2-qt.AppImage")
	if err := os.WriteFile(appImg, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sym := filepath.Join(tmp, "pcsx2-qt")
	if err := os.Symlink(appImg, sym); err != nil {
		t.Fatal(err)
	}
	if !isAppImagePath(appImg) || !isAppImagePath(sym) {
		t.Fatalf("isAppImagePath deveria reconhecer %q e symlink %q", appImg, sym)
	}
	plain := filepath.Join(tmp, "mgba-qt")
	if err := os.WriteFile(plain, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if isAppImagePath(plain) {
		t.Fatalf("isAppImagePath não deveria marcar binário comum %q", plain)
	}
}

func TestPCWindowsWineCloudOnlyFolderAndFilter(t *testing.T) {
	exeBytes := bytes.Repeat([]byte("MZ-PC-GAME-"), 256)
	pakBytes := bytes.Repeat([]byte("GAME-ASSET-PAK-"), 512)
	fakeCloud := &fakeCloudReader{data: exeBytes}
	srv, store, folder := setupTestStreamServer(t, fakeCloud)
	defer srv.Stop()

	pcGameDir := filepath.Join(folder.LocalPath, "Biblioteca", "PC", "MeuJogo")
	redistDir := filepath.Join(pcGameDir, "_CommonRedist")
	if err := os.MkdirAll(redistDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filesToCreate := map[string][]byte{
		"Biblioteca/PC/MeuJogo/MeuJogo.exe":                exeBytes,
		"Biblioteca/PC/MeuJogo/assets.pak":                 pakBytes,
		"Biblioteca/PC/MeuJogo/stage01.bin":                []byte("STAGE-BIN-DATA"),
		"Biblioteca/PC/MeuJogo/intro.wmv":                  []byte("CUTSCENE-WMV"),
		"Biblioteca/PC/MeuJogo/unins000.exe":               []byte("MZ-unins"),
		"Biblioteca/PC/MeuJogo/UnityCrashHandler64.exe":    []byte("MZ-crash"),
		"Biblioteca/PC/MeuJogo/_CommonRedist/vcredist.exe": []byte("MZ-vcred"),
	}
	for rel, content := range filesToCreate {
		abs := filepath.Join(folder.LocalPath, filepath.FromSlash(rel))
		if err := os.WriteFile(abs, content, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := store.UpsertSyncedFile(db.SyncedFileRecord{
			FolderID:      folder.ID,
			RelativePath:  rel,
			RemoteFileID:  "gdrive-" + filepath.Base(rel),
			RemoteModTime: time.Now().UTC().Format(time.RFC3339),
			LocalSize:     int64(len(content)),
			Origin:        "local",
		}); err != nil {
			t.Fatal(err)
		}
	}

	// 1) ListStreamFiles(game_iso) deve mostrar apenas MeuJogo.exe e filtrar unins000/UnityCrashHandler/vcredist
	items, err := srv.ListStreamFiles(folder.ID, "game_iso")
	if err != nil {
		t.Fatal(err)
	}
	foundMain := false
	for _, it := range items {
		switch it.Name {
		case "MeuJogo.exe":
			foundMain = true
			if it.PlatformLabel != "PC (Windows / Wine)" {
				t.Fatalf("esperava PlatformLabel 'PC (Windows / Wine)', obtido %q", it.PlatformLabel)
			}
		case "unins000.exe", "UnityCrashHandler64.exe", "vcredist.exe", "stage01.bin", "intro.wmv":
			t.Fatalf("arquivo interno/auxiliar %q não deveria aparecer na Biblioteca de Jogos", it.Name)
		}
	}
	if !foundMain {
		t.Fatalf("MeuJogo.exe não apareceu na Biblioteca de Jogos: %+v", items)
	}

	// 2) SelectBestEmulatorForPath deve escolher Wine para .exe
	emu, err := SelectBestEmulatorForPath("Biblioteca/PC/MeuJogo/MeuJogo.exe", ".exe", []config.EmulatorInfo{
		{ID: "wine", Name: "Wine (Jogos de PC Windows)", Installed: true, Category: "emulator", Extensions: []string{".exe"}},
	})
	if err != nil || emu.ID != "wine" {
		t.Fatalf("SelectBestEmulatorForPath(.exe) esperava wine, obtido %+v err=%v", emu, err)
	}

	// 3) SetFileCloudOnly no .exe deve liberar tanto o .exe quanto assets.pak (pasta inteira do jogo 100% nuvem!)
	res, err := srv.SetFileCloudOnly(folder.ID, "Biblioteca/PC/MeuJogo/MeuJogo.exe")
	if err != nil {
		t.Fatalf("SetFileCloudOnly falhou: %v", err)
	}
	if res.FreedBytes < int64(len(exeBytes)+len(pakBytes)) {
		t.Fatalf("esperava liberar .exe + assets.pak (>= %d bytes), liberou %d", len(exeBytes)+len(pakBytes), res.FreedBytes)
	}
	if _, err := os.Stat(filepath.Join(pcGameDir, "assets.pak")); !os.IsNotExist(err) {
		t.Fatalf("esperava assets.pak removido localmente após SetFileCloudOnly no .exe")
	}
	syncedAfter, _ := store.GetSyncedFiles(folder.ID)
	if !syncedAfter["Biblioteca/PC/MeuJogo/assets.pak"].IgnoredLocalDelete {
		t.Fatal("esperava assets.pak marcado com IgnoredLocalDelete=true")
	}
}

func TestWritableCloudGameWorkdirAndWineDLLOverrides(t *testing.T) {
	dataDir := t.TempDir()
	srv := &Server{dataDir: dataDir}

	cloudDir := filepath.Join(t.TempDir(), "gamedata")
	if err := os.MkdirAll(filepath.Join(cloudDir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	cloudExe := filepath.Join(cloudDir, "dmc3se.exe")
	if err := os.WriteFile(cloudExe, []byte("MZ-dummy-exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cloudDir, "dinput8.dll"), []byte("dll"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cloudDir, "DMC3SE.ini"), []byte("[WINDOW_STATE]\nScreenWidth=640\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cloudDir, "data", "GData.pak"), []byte("big-pak"), 0o644); err != nil {
		t.Fatal(err)
	}

	workExe, err := srv.prepareWritableCloudGameWorkdir("folder-1", "Biblioteca/PC/DMC3/gamedata/dmc3se.exe", cloudExe)
	if err != nil {
		t.Fatalf("prepareWritableCloudGameWorkdir falhou: %v", err)
	}
	workDir := filepath.Dir(workExe)

	// .exe e pasta data devem ser symlinks apontando para o FUSE (0 bytes copiados)
	if fi, err := os.Lstat(workExe); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("esperava symlink para dmc3se.exe, err=%v mode=%v", err, fi)
	}
	if fi, err := os.Lstat(filepath.Join(workDir, "data")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("esperava symlink para pasta data/, err=%v", err)
	}

	// DMC3SE.ini deve ser arquivo regular gravável (cópia leve) e preservado em execuções futuras
	iniPath := filepath.Join(workDir, "DMC3SE.ini")
	if fi, err := os.Lstat(iniPath); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("esperava DMC3SE.ini como arquivo regular gravável, err=%v", err)
	}
	if err := os.WriteFile(iniPath, []byte("[WINDOW_STATE]\nScreenWidth=1280\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Simula criação de save0.sav pelo jogo
	savePath := filepath.Join(workDir, "save0.sav")
	if err := os.WriteFile(savePath, []byte("SAVE-DATA"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 2ª execução não deve sobrescrever nem o .ini editado nem o save0.sav
	if _, err := srv.prepareWritableCloudGameWorkdir("folder-1", "Biblioteca/PC/DMC3/gamedata/dmc3se.exe", cloudExe); err != nil {
		t.Fatalf("2ª chamada prepareWritableCloudGameWorkdir falhou: %v", err)
	}
	gotIni, _ := os.ReadFile(iniPath)
	if !strings.Contains(string(gotIni), "1280") {
		t.Fatalf("DMC3SE.ini editado foi sobrescrito: %q", string(gotIni))
	}
	if gotSave, err := os.ReadFile(savePath); err != nil || string(gotSave) != "SAVE-DATA" {
		t.Fatalf("save0.sav não foi preservado: err=%v data=%q", err, string(gotSave))
	}

	// detectLocalWineDLLOverrides deve detectar dinput8.dll
	overrides := detectLocalWineDLLOverrides(workDir)
	if overrides != "dinput8=n,b" {
		t.Fatalf("esperava 'dinput8=n,b', obtido %q", overrides)
	}

	// isWinePrefixHealthy deve rejeitar prefixo vazio/corrompido
	if isWinePrefixHealthy(t.TempDir()) {
		t.Fatal("esperava isWinePrefixHealthy=false para prefixo vazio")
	}
}

func makeMockPE(magic uint16) []byte {
	buf := make([]byte, 0x100)
	buf[0] = 'M'
	buf[1] = 'Z'
	// e_lfanew = 0x80
	buf[60] = 0x80
	buf[0x80] = 'P'
	buf[0x81] = 'E'
	buf[0x82] = 0
	buf[0x83] = 0
	// Optional Header magic em peOff + 24 (0x98)
	buf[0x98] = byte(magic & 0xff)
	buf[0x99] = byte(magic >> 8)
	return buf
}

func TestPEArchitectureDetectionAndWineBackendSelection(t *testing.T) {
	tmp := t.TempDir()
	pe32 := filepath.Join(tmp, "Celeste.exe")
	pe64 := filepath.Join(tmp, "Hollow Knight Silksong.exe")
	notPE := filepath.Join(tmp, "readme.txt")
	if err := os.WriteFile(pe32, makeMockPE(0x010b), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pe64, makeMockPE(0x020b), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notPE, []byte("plain text"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !isPE32Executable(pe32) {
		t.Fatal("esperava isPE32Executable=true para binário PE32 (32-bit)")
	}
	if isPE32Executable(pe64) {
		t.Fatal("esperava isPE32Executable=false para binário PE32+ (64-bit)")
	}
	if isPE32Executable(notPE) {
		t.Fatal("esperava isPE32Executable=false para arquivo não-PE")
	}

	// Cria um WINEPREFIX fake saudável para não disparar wineboot durante o teste unitário
	fakePrefix := filepath.Join(tmp, "prefix")
	_ = os.MkdirAll(filepath.Join(fakePrefix, "drive_c", "windows", "system32"), 0o755)
	_ = os.MkdirAll(filepath.Join(fakePrefix, "drive_c", "windows", "syswow64"), 0o755)
	_ = os.WriteFile(filepath.Join(fakePrefix, "drive_c", "windows", "system32", "kernel32.dll"), []byte("ok"), 0o644)
	_ = os.WriteFile(filepath.Join(fakePrefix, "drive_c", "windows", "syswow64", "kernel32.dll"), []byte("ok"), 0o644)

	baseEnv := []string{"WINEPREFIX=" + fakePrefix}
	vulkanGPU := GPUCapabilities{HasVulkan: true, SupportsFsync: true, PrimaryVendor: "intel"}
	env32 := prepareWineEnvWithGPU("wine", pe32, tmp, "linux", vulkanGPU, baseEnv)
	if got := getEnvValue(env32, "WINE_D3D_CONFIG"); got != "renderer=gl" {
		t.Fatalf("PE32 deveria receber WINE_D3D_CONFIG=renderer=gl, obtido %q", got)
	}
	if got := getEnvValue(env32, "WINEDEBUG"); got != "-all" {
		t.Fatalf("esperava WINEDEBUG=-all, obtido %q", got)
	}

	env64 := prepareWineEnvWithGPU("wine", pe64, tmp, "linux", vulkanGPU, baseEnv)
	if got := getEnvValue(env64, "WINE_D3D_CONFIG"); got != "" {
		t.Fatalf("PE32+ (64-bit) NÃO deve forçar renderer=gl (quebra Unity 6/D3D11), obtido %q", got)
	}

	noVulkanGPU := GPUCapabilities{HasVulkan: false, IsSoftwareRenderer: true, RecommendedWineD3D: "gl"}
	env64Fallback := prepareWineEnvWithGPU("wine", pe64, tmp, "linux", noVulkanGPU, baseEnv)
	if got := getEnvValue(env64Fallback, "WINE_D3D_CONFIG"); got != "renderer=gl" {
		t.Fatalf("PE32+ sem Vulkan deve receber fallback WINE_D3D_CONFIG=renderer=gl, obtido %q", got)
	}

	envWin := prepareWineEnvWithGPU("wine", pe32, tmp, "windows", vulkanGPU, baseEnv)
	if got := getEnvValue(envWin, "WINE_D3D_CONFIG"); got != "" {
		t.Fatalf("targetOS=windows não deve injetar WINE_D3D_CONFIG, obtido %q", got)
	}

	// Em Windows (quando native_pc está instalado), deve priorizar native_pc antes de wine
	bestPC, err := SelectBestEmulatorForPath("Biblioteca/PC/Silksong/Hollow Knight Silksong.exe", ".exe", []config.EmulatorInfo{
		{ID: "wine", Name: "Wine", Installed: true, Category: "emulator", Extensions: []string{".exe"}},
		{ID: "native_pc", Name: "Windows Nativo", Installed: true, Category: "emulator", Extensions: []string{".exe"}},
	})
	if err != nil || bestPC.ID != "native_pc" {
		t.Fatalf("SelectBestEmulatorForPath(.exe) deveria priorizar native_pc, obtido %+v err=%v", bestPC, err)
	}
}

func TestMultiLevelCloudOverlayAndUnityPluginsWritable(t *testing.T) {
	srv := &Server{dataDir: t.TempDir()}
	cloudDir := filepath.Join(t.TempDir(), "Hollow Knight Silksong")
	pluginDir := filepath.Join(cloudDir, "Hollow Knight Silksong_Data", "Plugins", "x86_64")
	streamAssetsDir := filepath.Join(cloudDir, "Hollow Knight Silksong_Data", "StreamingAssets")
	saveDir := filepath.Join(cloudDir, "save")
	for _, d := range []string{pluginDir, streamAssetsDir, saveDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cloudExe := filepath.Join(cloudDir, "Hollow Knight Silksong.exe")
	_ = os.WriteFile(cloudExe, makeMockPE(0x020b), 0o644)
	_ = os.WriteFile(filepath.Join(pluginDir, "flt.ini"), []byte("[Steam]\nAppId=1030300\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pluginDir, "steam_api64.dll"), []byte("dll-big"), 0o644)
	_ = os.WriteFile(filepath.Join(streamAssetsDir, "menu_title.bundle"), []byte("bundle"), 0o644)
	_ = os.WriteFile(filepath.Join(cloudDir, "Hollow Knight Silksong_Data", "sharedassets0.assets"), []byte("assets"), 0o644)
	_ = os.WriteFile(filepath.Join(saveDir, "user1.dat"), []byte("save1"), 0o644)

	workExe, err := srv.prepareWritableCloudGameWorkdir("f1", "Biblioteca/PC/Hollow Knight Silksong/Hollow Knight Silksong.exe", cloudExe)
	if err != nil {
		t.Fatalf("prepareWritableCloudGameWorkdir falhou: %v", err)
	}
	workDir := filepath.Dir(workExe)

	// flt.ini dentro de *_Data/Plugins/x86_64 deve ser arquivo gravável real (não symlink)
	fltPath := filepath.Join(workDir, "Hollow Knight Silksong_Data", "Plugins", "x86_64", "flt.ini")
	if fi, err := os.Lstat(fltPath); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("esperava flt.ini gravável local, err=%v mode=%v", err, fi)
	}
	// StreamingAssets deve ser symlink leve (0 bytes copiados)
	saPath := filepath.Join(workDir, "Hollow Knight Silksong_Data", "StreamingAssets")
	if fi, err := os.Lstat(saPath); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("esperava StreamingAssets como symlink, err=%v mode=%v", err, fi)
	}
	// save/ deve ser diretório real gravável com user1.dat copiado
	if fi, err := os.Lstat(filepath.Join(workDir, "save")); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("esperava save/ como diretório real gravável, err=%v", err)
	}
	if fi, err := os.Lstat(filepath.Join(workDir, "save", "user1.dat")); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("esperava save/user1.dat gravável local, err=%v", err)
	}

	// Também valida cstrike/ (CS 1.6) e DATA/SAVEGAME (Fallout 1) como graváveis
	csCloud := filepath.Join(t.TempDir(), "CS16")
	_ = os.MkdirAll(filepath.Join(csCloud, "cstrike", "maps"), 0o755)
	_ = os.WriteFile(filepath.Join(csCloud, "Counter-Strike.exe"), makeMockPE(0x010b), 0o644)
	_ = os.WriteFile(filepath.Join(csCloud, "cstrike", "config.cfg"), []byte("name Player\n"), 0o644)
	_ = os.WriteFile(filepath.Join(csCloud, "cstrike", "maps", "de_dust2.bsp"), []byte("map"), 0o644)
	csWorkExe, err := srv.prepareWritableCloudGameWorkdir("f1", "Biblioteca/PC/CS16/Counter-Strike.exe", filepath.Join(csCloud, "Counter-Strike.exe"))
	if err != nil {
		t.Fatalf("overlay CS16 falhou: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(filepath.Dir(csWorkExe), "cstrike", "config.cfg")); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("esperava cstrike/config.cfg gravável, err=%v", err)
	}
	if fi, err := os.Lstat(filepath.Join(filepath.Dir(csWorkExe), "cstrike", "maps")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("esperava cstrike/maps como symlink, err=%v", err)
	}

	foCloud := filepath.Join(t.TempDir(), "Fallout1")
	_ = os.MkdirAll(filepath.Join(foCloud, "DATA", "SAVEGAME"), 0o755)
	_ = os.MkdirAll(filepath.Join(foCloud, "DATA", "MAPS"), 0o755)
	_ = os.WriteFile(filepath.Join(foCloud, "falloutwHR.exe"), makeMockPE(0x010b), 0o644)
	foWorkExe, err := srv.prepareWritableCloudGameWorkdir("f1", "Biblioteca/PC/Fallout1/falloutwHR.exe", filepath.Join(foCloud, "falloutwHR.exe"))
	if err != nil {
		t.Fatalf("overlay Fallout1 falhou: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(filepath.Dir(foWorkExe), "DATA", "SAVEGAME")); err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("esperava DATA/SAVEGAME gravável local, err=%v", err)
	}
	if fi, err := os.Lstat(filepath.Join(filepath.Dir(foWorkExe), "DATA", "MAPS")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("esperava DATA/MAPS como symlink, err=%v", err)
	}
}

func TestBlockCachePutAsyncAndCloudIndexInvalidation(t *testing.T) {
	bc, err := NewBlockCache(filepath.Join(t.TempDir(), "async-cache"), 64*1024, 4*1024)
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte("ASYNC-BLOCK-"), 200)
	bc.PutAsync("file-async-1", 0, payload)

	// Hit imediato no L1 RAM sem esperar escrita em disco
	got, ok := bc.Get("file-async-1", 0)
	if !ok || !bytes.Equal(got, payload) {
		t.Fatalf("PutAsync deveria popular L1 RAM imediatamente: ok=%v len=%d", ok, len(got))
	}

	// Aguarda worker persistir no cache L2 em disco
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, _, curDisk, _ := bc.Stats(); curDisk >= int64(len(payload)) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, _, curDisk, _ := bc.Stats(); curDisk < int64(len(payload)) {
		t.Fatalf("worker assíncrono não persistiu bloco no cache L2 em disco: curDisk=%d", curDisk)
	}

	// Testa índice O(1) de arquivos na nuvem + invalidação
	srv, store, folder := setupTestStreamServer(t, nil)
	if err := store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:     folder.ID,
		RelativePath: "Biblioteca/PC/GameA/game.exe",
		RemoteFileID: "id-a",
		LocalSize:    1234,
		Origin:       "remote",
	}); err != nil {
		t.Fatal(err)
	}
	idx1, err := srv.getCloudIndex(folder.ID)
	if err != nil || idx1.byPath["Biblioteca/PC/GameA/game.exe"].RemoteFileID != "id-a" {
		t.Fatalf("índice inicial não encontrou GameA: err=%v", err)
	}
	// Atualiza registro e invalida o cache
	if err := store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:     folder.ID,
		RelativePath: "Biblioteca/PC/GameB/game2.exe",
		RemoteFileID: "id-b",
		LocalSize:    5678,
		Origin:       "remote",
	}); err != nil {
		t.Fatal(err)
	}
	srv.InvalidateCloudIndex(folder.ID)
	idx2, err := srv.getCloudIndex(folder.ID)
	if err != nil || idx2.byPath["Biblioteca/PC/GameB/game2.exe"].RemoteFileID != "id-b" {
		t.Fatalf("índice pós-invalidação não encontrou GameB: err=%v", err)
	}
}

func TestHardwareProfileAutoScalingAcrossPCTiers(t *testing.T) {
	// 1) PC de entrada (2 cores, 3.6 GiB RAM) -> ultra_low seguro contra OOM
	low := SelectHardwareProfile(2, 3686, "auto")
	if low.Tier != "ultra_low" || low.RAMCacheBytes != 24<<20 || low.RangeBatchMaxBlocks != 4 || low.RcloneUseMmap {
		t.Fatalf("perfil ultra_low inesperado: %+v", low)
	}

	// 2) PC intermediário (4 cores, 8 GB RAM) -> mid_gamer com 160 MiB RAM L1 e 8 blocos paralelos
	mid := SelectHardwareProfile(4, 8192, "auto")
	if mid.Tier != "mid_gamer" || mid.RAMCacheBytes != 160<<20 || mid.RangeBatchMaxBlocks != 8 || mid.RcloneCacheMaxSize != "16G" || !mid.RcloneUseMmap {
		t.Fatalf("perfil mid_gamer (4c/8GB) inesperado: %+v", mid)
	}

	// 3) PC avançado (6 cores, 16 GB RAM) -> high_gamer com 384 MiB RAM L1 e 16 blocos paralelos
	high := SelectHardwareProfile(6, 16384, "auto")
	if high.Tier != "high_gamer" || high.RAMCacheBytes != 384<<20 || high.RangeBatchMaxBlocks != 16 || high.RcloneCacheMaxSize != "32G" {
		t.Fatalf("perfil high_gamer (6c/16GB) inesperado: %+v", high)
	}

	// 4) PC entusiasta (8 cores, 32 GB RAM) -> enthusiast com 640 MiB RAM L1 e 24 blocos paralelos
	enth := SelectHardwareProfile(8, 32768, "auto")
	if enth.Tier != "enthusiast" || enth.RAMCacheBytes != 640<<20 || enth.RangeBatchMaxBlocks != 24 {
		t.Fatalf("perfil enthusiast inesperado: %+v", enth)
	}

	// 5) Proteção contra OOM: escolher "performance" num PC de 4 GB mantém ultra_low seguro
	safeCap := SelectHardwareProfile(2, 4096, "performance")
	if safeCap.Tier != "ultra_low" || safeCap.RAMCacheBytes > 32<<20 {
		t.Fatalf("PC de 4 GB não deveria ativar perfil pesado mesmo com performance: %+v", safeCap)
	}
}

func TestParallelRangeBatchAndWebDAVSkipDiskL2(t *testing.T) {
	// 8 blocos de 4 KiB = 32 KiB; cada download demora 45 ms.
	// Em modo sequencial, 4 blocos levariam >= 180 ms; com Batch Parallel Range Fetch devem levar ~55-100 ms!
	payload := bytes.Repeat([]byte("LOAD-FAST-PACK--"), 2048) // 32 KiB
	slow := &slowCloudReader{data: payload, delay: 45 * time.Millisecond}
	srv, store, folder := setupTestStreamServer(t, slow)
	bc, err := NewBlockCache(filepath.Join(t.TempDir(), "dav-ram-only"), 128*1024, 4*1024)
	if err != nil {
		t.Fatal(err)
	}
	bc.SetRAMMaxBytes(64 * 1024)
	srv.SetBlockCache(bc)
	srv.mu.Lock()
	srv.hwProfile = SelectHardwareProfile(4, 8192, "auto")
	srv.prefetchSem = make(chan struct{}, srv.hwProfile.PrefetchSemSlots)
	srv.mu.Unlock()

	if err := store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:      folder.ID,
		RelativePath:  "Biblioteca/PC/BigGame/world.pak",
		RemoteFileID:  "gdrive-world-pak",
		RemoteModTime: time.Now().UTC().Format(time.RFC3339),
		LocalSize:     int64(len(payload)),
		Origin:        "remote",
	}); err != nil {
		t.Fatal(err)
	}
	srv.InvalidateCloudIndex(folder.ID)

	handler := srv.Handler()
	req := httptest.NewRequest(http.MethodGet, "/dav/"+folder.ID+"/Biblioteca/PC/BigGame/world.pak", nil)
	req.Header.Set("Range", "bytes=0-16383") // 4 blocos de 4 KiB
	rec := httptest.NewRecorder()
	t0 := time.Now()
	handler.ServeHTTP(rec, req)
	elapsed := time.Since(t0)

	if rec.Code != http.StatusPartialContent || !bytes.Equal(rec.Body.Bytes(), payload[:16384]) {
		t.Fatalf("GET Range /dav/ falhou: code=%d len=%d", rec.Code, rec.Body.Len())
	}
	// Deve ser bem mais rápido que o tempo sequencial (4 * 45ms = 180ms)
	if elapsed >= 150*time.Millisecond {
		t.Fatalf("Batch Parallel Range não rodou em paralelo como esperado: elapsed=%v (sequencial seria >=180ms)", elapsed)
	}
	// /dav/ deve usar PutRAMOnly -> 0 bytes gravados no cache L2 em disco (elimina dupla escrita com rclone!)
	time.Sleep(40 * time.Millisecond)
	_, _, curDisk, _ := bc.Stats()
	if curDisk != 0 {
		t.Fatalf("esperava curDisk=0 para /dav/ (RAM-only sem dupla escrita com rclone), obtido %d", curDisk)
	}
	if !srv.isGameLoadingNow() {
		t.Fatal("esperava isGameLoadingNow()=true logo após leitura sob demanda da nuvem")
	}
}

func TestParseHTTPRangeBoundsAndLowInputLagWineEnv(t *testing.T) {
	s, e, ok := parseHTTPRangeBounds("bytes=1024-8191", 100000)
	if !ok || s != 1024 || e != 8191 {
		t.Fatalf("range normal inesperado: %d-%d ok=%v", s, e, ok)
	}
	s, e, ok = parseHTTPRangeBounds("bytes=-512", 10000)
	if !ok || s != 9488 || e != 9999 {
		t.Fatalf("suffix range inesperado: %d-%d ok=%v", s, e, ok)
	}
	s, e, ok = parseHTTPRangeBounds("bytes=4096-", 10000)
	if !ok || s != 4096 || e != 9999 {
		t.Fatalf("open range inesperado: %d-%d ok=%v", s, e, ok)
	}

	tmp := t.TempDir()
	pe32 := filepath.Join(tmp, "gta-sa.exe")
	_ = os.WriteFile(pe32, makeMockPE(0x010b), 0o644)
	fakePrefix := filepath.Join(tmp, "prefix")
	_ = os.MkdirAll(filepath.Join(fakePrefix, "drive_c", "windows", "system32"), 0o755)
	_ = os.MkdirAll(filepath.Join(fakePrefix, "drive_c", "windows", "syswow64"), 0o755)
	_ = os.WriteFile(filepath.Join(fakePrefix, "drive_c", "windows", "system32", "kernel32.dll"), []byte("ok"), 0o644)
	_ = os.WriteFile(filepath.Join(fakePrefix, "drive_c", "windows", "syswow64", "kernel32.dll"), []byte("ok"), 0o644)

	vulkanGPU := GPUCapabilities{HasVulkan: true, SupportsFsync: true, PrimaryVendor: "intel"}
	env := prepareWineEnvWithGPU("wine", pe32, tmp, "linux", vulkanGPU, []string{"WINEPREFIX=" + fakePrefix})
	if getEnvValue(env, "WINE_LARGE_ADDRESS_AWARE") != "1" {
		t.Fatalf("PE32 deveria receber WINE_LARGE_ADDRESS_AWARE=1, obtido %q", getEnvValue(env, "WINE_LARGE_ADDRESS_AWARE"))
	}
	if getEnvValue(env, "MESA_VK_WSI_PRESENT_MODE") != "mailbox" {
		t.Fatalf("esperava MESA_VK_WSI_PRESENT_MODE=mailbox no Linux, obtido %q", getEnvValue(env, "MESA_VK_WSI_PRESENT_MODE"))
	}
	if getEnvValue(env, "MESA_SHADER_CACHE_MAX_SIZE") != "2G" {
		t.Fatalf("esperava MESA_SHADER_CACHE_MAX_SIZE=2G no Linux, obtido %q", getEnvValue(env, "MESA_SHADER_CACHE_MAX_SIZE"))
	}
	if getEnvValue(env, "PIPEWIRE_LATENCY") != "256/48000" {
		t.Fatalf("esperava PIPEWIRE_LATENCY=256/48000 no Linux, obtido %q", getEnvValue(env, "PIPEWIRE_LATENCY"))
	}
}

func TestSpanCoalescingReducesCloudRequestsAndAccessTraceLearnsBootOrder(t *testing.T) {
	// Arquivo de exatamente 4 blocos de 4 KiB = 16 KiB; com SpanFetchBlocks=4 (perfil mid_gamer 4c/8GB),
	// um Range de 16 KiB (blocos 0..3) deve disparar EXATAMENTE 1 chamada HTTP DownloadRange em vez de 4!
	payload := bytes.Repeat([]byte("SPAN-COALESCED--"), 1024) // 16 KiB exatos (4 blocos de 4 KiB)
	fake := &fakeCloudReader{data: payload}
	srv, store, folder := setupTestStreamServer(t, fake)
	bc, err := NewBlockCache(filepath.Join(t.TempDir(), "span-cache"), 128*1024, 4*1024)
	if err != nil {
		t.Fatal(err)
	}
	bc.SetRAMMaxBytes(64 * 1024)
	srv.SetBlockCache(bc)
	srv.mu.Lock()
	srv.hwProfile = SelectHardwareProfile(4, 8192, "auto") // SpanFetchBlocks = 4
	srv.prefetchSem = make(chan struct{}, srv.hwProfile.PrefetchSemSlots)
	srv.mu.Unlock()

	for _, rel := range []string{
		"Biblioteca/PC/BigGame/boot.bin",
		"Biblioteca/PC/BigGame/menu.pak",
		"Biblioteca/PS3/Demons Souls (USA)/PS3_GAME/USRDIR/EBOOT.BIN",
		"Biblioteca/PS3/Demons Souls (USA)/PS3_GAME/USRDIR/internal.bin",
	} {
		if err := store.UpsertSyncedFile(db.SyncedFileRecord{
			FolderID:      folder.ID,
			RelativePath:  rel,
			RemoteFileID:  "id-" + filepath.Base(rel),
			RemoteModTime: time.Now().UTC().Format(time.RFC3339),
			LocalSize:     int64(len(payload)),
			Origin:        "remote",
		}); err != nil {
			t.Fatal(err)
		}
	}
	srv.InvalidateCloudIndex(folder.ID)

	// Inicia sessão de aprendizado de boot para BigGame
	srv.accessTraces.StartSession(folder.ID, "Biblioteca/PC/BigGame")
	handler := srv.Handler()

	// 1) Range de 16 KiB (4 blocos de 4 KiB) -> deve fazer apenas 1 chamada DownloadRange coalescida!
	req := httptest.NewRequest(http.MethodGet, "/dav/"+folder.ID+"/Biblioteca/PC/BigGame/boot.bin", nil)
	req.Header.Set("Range", "bytes=0-16383")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || !bytes.Equal(rec.Body.Bytes(), payload[:16384]) {
		t.Fatalf("GET Range coalescido falhou: code=%d len=%d", rec.Code, rec.Body.Len())
	}
	if dl := fake.downloads.Load(); dl != 1 {
		t.Fatalf("Span Coalescing esperava exatamente 1 chamada DownloadRange para 4 blocos contíguos, obtido %d", dl)
	}

	// 2) Segundo arquivo lido durante a sessão de boot
	req2 := httptest.NewRequest(http.MethodGet, "/dav/"+folder.ID+"/Biblioteca/PC/BigGame/menu.pak", nil)
	req2.Header.Set("Range", "bytes=0-4095")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusPartialContent {
		t.Fatalf("GET menu.pak falhou: code=%d", rec2.Code)
	}

	// Persiste trace e valida ordem aprendida + QoS Game-First ativo após leitura /dav/
	if !srv.IsGameStreamingBusy() {
		t.Fatal("esperava IsGameStreamingBusy=true imediatamente após leitura de jogo em /dav/")
	}
	srv.accessTraces.Flush()
	learned := srv.accessTraces.LoadLearnedFiles(folder.ID, "Biblioteca/PC/BigGame")
	if len(learned) != 2 || learned[0] != "boot.bin" || learned[1] != "menu.pak" {
		t.Fatalf("ordem aprendida inesperada: %+v", learned)
	}

	// 2ª sessão curta (só boot.bin) deve preservar menu.pak via merge sem apagar aprendizado anterior
	srv.accessTraces.StartSession(folder.ID, "Biblioteca/PC/BigGame")
	srv.accessTraces.RecordAccess(folder.ID, "Biblioteca/PC/BigGame/boot.bin")
	srv.accessTraces.Flush()
	merged := srv.accessTraces.LoadLearnedFiles(folder.ID, "Biblioteca/PC/BigGame")
	if len(merged) != 2 || merged[0] != "boot.bin" || merged[1] != "menu.pak" {
		t.Fatalf("merge de trace perdeu arquivo da sessão anterior: %+v", merged)
	}

	// 3) Classificação PS3 JB Folder: apenas EBOOT.BIN aparece como game_iso, internal.bin fica oculto
	if cat := classifyStreamFile("Biblioteca/PS3/Demons Souls (USA)/PS3_GAME/USRDIR/EBOOT.BIN", "EBOOT.BIN", ".bin"); cat != "game_iso" {
		t.Fatalf("esperava EBOOT.BIN como game_iso, obtido %q", cat)
	}
	if cat := classifyStreamFile("Biblioteca/PS3/Demons Souls (USA)/PS3_GAME/USRDIR/internal.bin", "internal.bin", ".bin"); cat != "other" {
		t.Fatalf("esperava internal.bin de PS3_GAME oculto como other, obtido %q", cat)
	}
}

func TestHardwareProbeAndGameCompatibility(t *testing.T) {
	hw := DetectSystemHardware("auto")
	if hw.CPU.Cores <= 0 || hw.GPU.RecommendedBackend == "" || hw.GPU.Summary == "" {
		t.Fatalf("detecção de hardware incompleta: %+v", hw)
	}

	// Cenário 1: PC de entrada (2c / 4 GB / Intel integrada sem AVX2) tentando rodar PS3 (RPCS3)
	lowPC := SystemHardwareSnapshot{
		Profile: SelectHardwareProfile(2, 4096, "auto"),
		CPU:     CPUFeatures{Model: "Intel Celeron N4020", Cores: 2, HasAVX2: false},
		GPU:     GPUCapabilities{PrimaryVendor: "intel", PrimaryName: "Intel UHD 600", HasVulkan: true, VulkanMajorMinor: 1.2, HasOpenGL: true, RecommendedBackend: "opengl"},
	}
	ps3Meta := GameMetadata{Title: "Demon's Souls", Platform: "PlayStation 3"}
	applyPlatformBaseline(&ps3Meta)
	compatLow := EvaluateGameCompatibility(ps3Meta, lowPC)
	if compatLow.Tier != "incompatible" && compatLow.Tier != "heavy" {
		t.Fatalf("esperava alerta heavy/incompatible para PS3 em Celeron 2c/4GB, obtido %+v", compatLow)
	}

	// Cenário 2: PC Gamer (6c / 16 GB / AVX2 / NVIDIA dedicada híbrida com Vulkan 1.3)
	gamerPC := SystemHardwareSnapshot{
		Profile: SelectHardwareProfile(6, 16384, "auto"),
		CPU:     CPUFeatures{Model: "Ryzen 5 5600H", Cores: 6, HasAVX: true, HasAVX2: true},
		GPU: GPUCapabilities{
			PrimaryVendor: "intel", PrimaryName: "Intel UHD",
			HasDedicatedGPU: true, DedicatedVendor: "nvidia", DedicatedName: "NVIDIA RTX 3060",
			IsHybridGPU: true, HasVulkan: true, VulkanMajorMinor: 1.3, RecommendedBackend: "vulkan",
		},
	}
	compatHigh := EvaluateGameCompatibility(ps3Meta, gamerPC)
	if compatHigh.Tier != "optimal" || compatHigh.RecommendedBackend != "Vulkan (PRIME NVIDIA)" {
		t.Fatalf("esperava optimal + Vulkan (PRIME NVIDIA) em notebook gamer híbrido, obtido %+v", compatHigh)
	}

	// Cenário 3: Segurança contra argument injection em LaunchEmulatorWithSaveDir
	if err := LaunchEmulatorWithSaveDir("wine", "--evil-flag", ""); err == nil {
		t.Fatal("esperava bloqueio de target iniciando com '-'")
	}
}
