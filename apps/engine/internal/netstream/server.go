package netstream

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/drive"
	"github.com/brendha/drivesync/engine/internal/services"
)

const DefaultStreamPort = 47832

// CloudRangeReader define o contrato mínimo para leitura sob demanda via HTTP Range da nuvem (Google Drive API v3).
type CloudRangeReader interface {
	DownloadRange(ctx context.Context, fileID string, start, end int64) ([]byte, int64, error)
	GetFileMeta(ctx context.Context, fileID string) (drive.RemoteEntry, error)
}

type shareEntry struct {
	Token        string
	FolderID     string
	RelativePath string
	FileName     string
	LocalPath    string
	ExpiresAt    time.Time
}

type inflightBlock struct {
	done chan struct{}
	data []byte
	err  error
}

type cachedFileMeta struct {
	size      int64
	name      string
	modTime   time.Time
	expiresAt time.Time
}

type cachedFolderEntry struct {
	folder    config.SyncFolderConfig
	expiresAt time.Time
}

// lowLatencyListener aplica TCP_NODELAY, KeepAlive curto e buffers maiores para múltiplos jogadores em LAN.
type lowLatencyListener struct {
	net.Listener
}

func (l *lowLatencyListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(15 * time.Second)
		_ = tc.SetWriteBuffer(512 * 1024)
		_ = tc.SetReadBuffer(256 * 1024)
	}
	return c, nil
}

// Server expõe streaming HTTP Byte-Range (arquivos locais e sob demanda da nuvem com Cache LRU L1 RAM + L2 Disco),
// WebDAV somente leitura RFC 4918, singleflight multi-jogador, read-ahead preditivo e links temporários na LAN.
type Server struct {
	store       *db.Store
	dataDir     string
	cache       *BlockCache
	cloudSource func(ctx context.Context) (CloudRangeReader, error)

	mu       sync.RWMutex
	running  bool
	port     int
	bindLAN  bool
	pin      string
	httpSrv  *http.Server
	listener net.Listener

	shareMu sync.RWMutex
	shares  map[string]shareEntry

	// Ponto de montagem virtual FUSE (rclone mount sobre o próprio WebDAV local) para play 100% nuvem em 1 clique
	mountMu   sync.Mutex
	mountDir  string
	mountPort int
	mountCmd  *exec.Cmd

	// Deduplicação (singleflight) de blocos em voo para múltiplos jogadores lendo o mesmo jogo da nuvem
	inFlightMu sync.Mutex
	inFlight   map[string]*inflightBlock

	// Semáforo de read-ahead em background para nunca saturar CPU/RAM/cota da nuvem
	prefetchSem chan struct{}

	// Caches leves com TTL para zerar queries SQLite e GetFileMeta repetidos a cada Range
	metaMu      sync.RWMutex
	metaCache   map[string]cachedFileMeta
	folderMu    sync.RWMutex
	folderCache map[string]cachedFolderEntry

	bytesServed        atomic.Int64
	rangeRequests      atomic.Int64
	activeStreams      atomic.Int64
	coalescedWaits     atomic.Int64
	prefetchCount      atomic.Int64
	cloudFetchCount    atomic.Int64
	cloudLatencySumMs  atomic.Int64
	lastCloudLatencyMs atomic.Int64
}

func NewServer(store *db.Store, dataDir string, cloudSource func(ctx context.Context) (CloudRangeReader, error)) (*Server, error) {
	cacheDir := filepath.Join(dataDir, "stream-cache")
	bc, err := NewBlockCache(cacheDir, DefaultCacheMaxSize, DefaultBlockSize)
	if err != nil {
		return nil, err
	}
	return &Server{
		store:       store,
		dataDir:     dataDir,
		cache:       bc,
		cloudSource: cloudSource,
		shares:      make(map[string]shareEntry),
		inFlight:    make(map[string]*inflightBlock),
		prefetchSem: make(chan struct{}, 4),
		metaCache:   make(map[string]cachedFileMeta),
		folderCache: make(map[string]cachedFolderEntry),
	}, nil
}

// SetRAMCacheProfile ajusta o cache quente L1 em RAM conforme o perfil de memória ativo.
func (s *Server) SetRAMCacheProfile(profile string) {
	if s == nil || s.cache == nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(profile)) {
	case "performance":
		s.cache.SetRAMMaxBytes(16 << 20) // 16 MiB em RAM quente
	case "balanced":
		s.cache.SetRAMMaxBytes(8 << 20) // 8 MiB em RAM quente
	default:
		s.cache.SetRAMMaxBytes(4 << 20) // 4 MiB em RAM quente (ultra_light, respeitando teto < 50 MiB)
	}
}

// SetBlockCache permite substituir o cache (útil para testes com blocos menores).
func (s *Server) SetBlockCache(bc *BlockCache) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache = bc
}

func (s *Server) Start(port int, bindLAN bool, pin string, cacheMaxMB int) (config.StreamStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cacheMaxMB > 0 {
		maxBytes := int64(cacheMaxMB) << 20
		if maxBytes < MinCacheMaxSize {
			maxBytes = MinCacheMaxSize
		}
		s.cache.SetMaxBytes(maxBytes)
	}

	if port < 0 || port > 65535 {
		port = DefaultStreamPort
	}
	if port == 0 && !s.running {
		// Permite porta 0 explicitamente (alocação efêmera útil em testes) ou usa DefaultStreamPort se não especificada em outra camada
	}

	if s.running {
		if s.port == port && s.bindLAN == bindLAN && s.pin == pin {
			return s.statusLocked(), nil
		}
		_ = s.stopLocked()
	}

	host := "127.0.0.1"
	if bindLAN {
		host = "0.0.0.0"
	}
	rawLn, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return config.StreamStatus{}, fmt.Errorf("não foi possível iniciar servidor de streaming em %s:%d: %w", host, port, err)
	}
	actualPort := rawLn.Addr().(*net.TCPAddr).Port
	ln := &lowLatencyListener{Listener: rawLn}

	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	s.listener = ln
	s.httpSrv = srv
	s.port = actualPort
	s.bindLAN = bindLAN
	s.pin = strings.TrimSpace(pin)
	s.running = true

	go func() {
		_ = srv.Serve(ln)
	}()

	return s.statusLocked(), nil
}

func (s *Server) stopLocked() error {
	s.unmountCloudDrive()
	if !s.running {
		return nil
	}
	srv := s.httpSrv
	ln := s.listener
	s.running = false
	s.httpSrv = nil
	s.listener = nil
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	} else if ln != nil {
		_ = ln.Close()
	}
	return nil
}

func (s *Server) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopLocked()
}

func (s *Server) ClearCache() error {
	return s.cache.Clear()
}

func (s *Server) statusLocked() config.StreamStatus {
	port := s.port
	if port <= 0 {
		port = DefaultStreamPort
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	webdavURL := baseURL + "/dav/"

	ifaces := services.DetectNetworkInterfaces()
	lanURLs := make([]string, 0, len(ifaces))
	lanDAVURLs := make([]string, 0, len(ifaces))
	primaryLAN := ""
	if s.bindLAN {
		for _, nic := range ifaces {
			if primaryLAN == "" && !nic.IsMesh {
				primaryLAN = nic.IP
			}
			lanURLs = append(lanURLs, fmt.Sprintf("http://%s:%d", nic.IP, port))
			lanDAVURLs = append(lanDAVURLs, fmt.Sprintf("http://%s:%d/dav/", nic.IP, port))
		}
		if primaryLAN == "" && len(ifaces) > 0 {
			primaryLAN = ifaces[0].IP
		}
	}

	hits, misses, cacheBytes, cacheMax := s.cache.Stats()
	ramHits, ramBytes, ramMax := s.cache.RAMStats()
	var avgLatencyMs int64
	if cnt := s.cloudFetchCount.Load(); cnt > 0 {
		avgLatencyMs = s.cloudLatencySumMs.Load() / cnt
	}
	return config.StreamStatus{
		Running:            s.running,
		Port:               port,
		BindLAN:            s.bindLAN,
		HasPin:             s.pin != "",
		BaseURL:            baseURL,
		LANURLs:            lanURLs,
		WebDAVURL:          webdavURL,
		LANWebDAVURLs:      lanDAVURLs,
		BytesServed:        s.bytesServed.Load(),
		RangeRequests:      s.rangeRequests.Load(),
		CacheHits:          hits,
		CacheMisses:        misses,
		CacheBytes:         cacheBytes,
		CacheMaxBytes:      cacheMax,
		RAMCacheBytes:      ramBytes,
		RAMCacheMaxBytes:   ramMax,
		RAMCacheHits:       ramHits,
		CoalescedWaits:     s.coalescedWaits.Load(),
		PrefetchCount:      s.prefetchCount.Load(),
		AvgCloudLatencyMs:  avgLatencyMs,
		LastCloudLatencyMs: s.lastCloudLatencyMs.Load(),
		ActiveStreams:      int(s.activeStreams.Load()),
		MountCommands:      BuildMountCommands(baseURL, webdavURL, primaryLAN, port),
	}
}

func (s *Server) Status() config.StreamStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.statusLocked()
}

// Handler retorna o roteador HTTP do servidor de streaming (também utilizável diretamente em httptest).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/share/", s.handleShare)
	mux.HandleFunc("/files/", s.withPin(s.handleLocalFiles))
	mux.HandleFunc("/cloud/", s.withPin(s.handleCloudStream))
	mux.HandleFunc("/dav", s.withPin(s.handleWebDAV))
	mux.HandleFunc("/dav/", s.withPin(s.handleWebDAV))
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"drivesync-netstream"}`))
	})
	return mux
}

func (s *Server) withPin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		pin := s.pin
		s.mu.RUnlock()

		if pin != "" && r.Method != http.MethodOptions {
			got := strings.TrimSpace(r.Header.Get("X-DriveSync-Pin"))
			if got == "" {
				got = strings.TrimSpace(r.URL.Query().Get("pin"))
			}
			if got == "" {
				if _, pass, ok := r.BasicAuth(); ok {
					got = pass
				}
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(pin)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="DriveSync Stream"`)
				http.Error(w, "PIN inválido ou ausente", http.StatusUnauthorized)
				return
			}
		}
		next(w, r)
	}
}

type countingResponseWriter struct {
	http.ResponseWriter
	counter *atomic.Int64
}

func (cw *countingResponseWriter) Write(p []byte) (int, error) {
	n, err := cw.ResponseWriter.Write(p)
	if n > 0 {
		cw.counter.Add(int64(n))
	}
	return n, err
}

type writerOnly struct{ io.Writer }

// ReadFrom preserva o caminho zero-copy sendfile(2) do Go net/http ao servir arquivos locais na LAN.
func (cw *countingResponseWriter) ReadFrom(src io.Reader) (int64, error) {
	if rf, ok := cw.ResponseWriter.(io.ReaderFrom); ok {
		n, err := rf.ReadFrom(src)
		if n > 0 {
			cw.counter.Add(n)
		}
		return n, err
	}
	return io.Copy(writerOnly{cw}, src)
}

// Unwrap permite que http.ResponseController acesse recursos nativos do ResponseWriter subjacente.
func (cw *countingResponseWriter) Unwrap() http.ResponseWriter {
	return cw.ResponseWriter
}

func (s *Server) getFolderCached(folderID string) (config.SyncFolderConfig, error) {
	now := time.Now()
	s.folderMu.RLock()
	if ent, ok := s.folderCache[folderID]; ok && now.Before(ent.expiresAt) {
		s.folderMu.RUnlock()
		return ent.folder, nil
	}
	s.folderMu.RUnlock()

	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.SyncFolderConfig{}, err
	}
	s.folderMu.Lock()
	if len(s.folderCache) > 256 {
		s.folderCache = make(map[string]cachedFolderEntry)
	}
	s.folderCache[folderID] = cachedFolderEntry{
		folder:    folder,
		expiresAt: now.Add(15 * time.Second),
	}
	s.folderMu.Unlock()
	return folder, nil
}

func resolveSafeLocalFile(rootDir, relPath string) (string, error) {
	decoded, err := url.PathUnescape(relPath)
	if err != nil {
		return "", errors.New("caminho inválido")
	}
	cleanSlash := strings.Trim(path.Clean("/"+filepath.ToSlash(decoded)), "/")
	if cleanSlash == "" || cleanSlash == "." || strings.Contains(cleanSlash, "\x00") {
		return "", errors.New("caminho vazio")
	}
	if !config.IsSafeRelativePath(cleanSlash) {
		return "", errors.New("caminho bloqueado por segurança")
	}
	rootAbs, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	fullAbs, err := filepath.Abs(filepath.Join(rootAbs, filepath.FromSlash(cleanSlash)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, fullAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("acesso fora da pasta não permitido")
	}
	return fullAbs, nil
}

func (s *Server) serveLocalFile(w http.ResponseWriter, r *http.Request, absPath string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
		return
	}
	fh, err := os.Open(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer fh.Close()

	st, err := fh.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}

	s.activeStreams.Add(1)
	defer s.activeStreams.Add(-1)
	if r.Header.Get("Range") != "" {
		s.rangeRequests.Add(1)
	}

	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, max-age=30")
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(st.Name()))); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	cw := &countingResponseWriter{ResponseWriter: w, counter: &s.bytesServed}
	http.ServeContent(cw, r, st.Name(), st.ModTime(), fh)
}

func (s *Server) handleLocalFiles(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/files/")
	slashIdx := strings.Index(rest, "/")
	if slashIdx <= 0 || slashIdx == len(rest)-1 {
		http.NotFound(w, r)
		return
	}
	folderID := rest[:slashIdx]
	relPath := rest[slashIdx+1:]

	folder, err := s.getFolderCached(folderID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	absPath, err := resolveSafeLocalFile(folder.LocalPath, relPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.serveLocalFile(w, r, absPath)
}

// --- Cloud Streaming sob demanda com L1 RAM + L2 Disco + Singleflight Multi-Jogador + Read-Ahead ---

func (s *Server) fetchBlock(ctx context.Context, reader CloudRangeReader, fileID string, blkIdx int64, totalSize int64) ([]byte, error) {
	if data, ok := s.cache.Get(fileID, blkIdx); ok {
		return data, nil
	}

	blkSize := s.cache.BlockSize()
	start := blkIdx * blkSize
	if start >= totalSize {
		return nil, io.EOF
	}
	end := start + blkSize - 1
	if end >= totalSize {
		end = totalSize - 1
	}

	flightKey := fmt.Sprintf("%s:%d", fileID, blkIdx)
	s.inFlightMu.Lock()
	if existing, ok := s.inFlight[flightKey]; ok {
		s.inFlightMu.Unlock()
		s.coalescedWaits.Add(1)
		select {
		case <-existing.done:
			return existing.data, existing.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &inflightBlock{done: make(chan struct{})}
	s.inFlight[flightKey] = call
	s.inFlightMu.Unlock()

	t0 := time.Now()
	// Usa contexto desacoplado com timeout para que o cancelamento de 1 jogador não aborte
	// o download que outros jogadores já estão aguardando no mesmo singleflight.
	dlCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	data, _, err := reader.DownloadRange(dlCtx, fileID, start, end)
	cancel()

	if err == nil && len(data) > 0 {
		latMs := time.Since(t0).Milliseconds()
		if latMs < 1 {
			latMs = 1
		}
		s.lastCloudLatencyMs.Store(latMs)
		s.cloudLatencySumMs.Add(latMs)
		s.cloudFetchCount.Add(1)
		_ = s.cache.Put(fileID, blkIdx, data)
	}

	call.data = data
	call.err = err
	close(call.done)

	s.inFlightMu.Lock()
	delete(s.inFlight, flightKey)
	s.inFlightMu.Unlock()

	if ctx.Err() != nil && err != nil {
		return nil, ctx.Err()
	}
	return data, err
}

// scheduleReadAhead antecipa os próximos blocos sequenciais em background sem bloquear o jogador atual.
func (s *Server) scheduleReadAhead(reader CloudRangeReader, fileID string, startBlk int64, count int64, totalSize int64) {
	if s.cache == nil || reader == nil || totalSize <= 0 {
		return
	}
	blkSize := s.cache.BlockSize()
	for i := int64(0); i < count; i++ {
		nextBlk := startBlk + i
		if nextBlk*blkSize >= totalSize {
			break
		}
		if s.cache.Has(fileID, nextBlk) {
			continue
		}
		// Não dispara se já está em voo
		flightKey := fmt.Sprintf("%s:%d", fileID, nextBlk)
		s.inFlightMu.Lock()
		_, alreadyInFlight := s.inFlight[flightKey]
		s.inFlightMu.Unlock()
		if alreadyInFlight {
			continue
		}

		select {
		case s.prefetchSem <- struct{}{}:
			go func(bIdx int64) {
				defer func() { <-s.prefetchSem }()
				if s.cache.Has(fileID, bIdx) {
					return
				}
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				if _, err := s.fetchBlock(ctx, reader, fileID, bIdx, totalSize); err == nil {
					s.prefetchCount.Add(1)
				}
			}(nextBlk)
		default:
			// Semáforo cheio — evita sobrecarga de memória/rede
			return
		}
	}
}

type cloudBlockReadSeeker struct {
	ctx       context.Context
	srv       *Server
	reader    CloudRangeReader
	fileID    string
	totalSize int64
	offset    int64

	// Cache local do bloco ativo no reader: evita 32 leituras do cache para cada bloco de 1 MiB
	curBlkIdx      int64
	curBlkValid    bool
	curBlkData     []byte
	lastFetchedBlk int64
	hasLastFetched bool
}

func (rs *cloudBlockReadSeeker) Read(p []byte) (int, error) {
	if rs.offset >= rs.totalSize {
		return 0, io.EOF
	}
	blkSize := rs.srv.cache.BlockSize()
	blkIdx := rs.offset / blkSize
	blkOffset := rs.offset % blkSize

	var blockData []byte
	if rs.curBlkValid && rs.curBlkIdx == blkIdx {
		blockData = rs.curBlkData
	} else {
		var err error
		blockData, err = rs.srv.fetchBlock(rs.ctx, rs.reader, rs.fileID, blkIdx, rs.totalSize)
		if err != nil {
			return 0, err
		}
		rs.curBlkIdx = blkIdx
		rs.curBlkData = blockData
		rs.curBlkValid = true

		// Detecta padrão sequencial (ou bloco inicial) para pré-carregar próximos blocos sem stall
		if rs.hasLastFetched && blkIdx == rs.lastFetchedBlk+1 {
			rs.srv.scheduleReadAhead(rs.reader, rs.fileID, blkIdx+1, 2, rs.totalSize)
		}
		rs.lastFetchedBlk = blkIdx
		rs.hasLastFetched = true
	}

	if blkOffset >= int64(len(blockData)) {
		return 0, io.EOF
	}
	n := copy(p, blockData[blkOffset:])
	rs.offset += int64(n)
	return n, nil
}

func (rs *cloudBlockReadSeeker) Seek(offset int64, whence int) (int64, error) {
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = rs.offset + offset
	case io.SeekEnd:
		target = rs.totalSize + offset
	default:
		return 0, errors.New("whence inválido")
	}
	if target < 0 {
		return 0, errors.New("offset negativo")
	}
	rs.offset = target
	return target, nil
}

// PrefetchHeader pré-carrega os 2 primeiros blocos (2 MiB, cabeçalho ISO9660/UDF) em PARALELO
// no Cache LRU L1 RAM + L2 Disco para reduzir pela metade a latência inicial ao abrir ISOs da nuvem.
func (s *Server) PrefetchHeader(ctx context.Context, fileID string, knownSize int64) (int, int64, error) {
	fileID = strings.TrimSpace(fileID)
	if fileID == "" {
		return 0, 0, errors.New("fileId é obrigatório")
	}
	if s.cloudSource == nil {
		return 0, 0, errors.New("fonte de streaming na nuvem não configurada")
	}
	reader, err := s.cloudSource(ctx)
	if err != nil {
		return 0, 0, err
	}

	totalSize := knownSize
	if totalSize <= 0 {
		meta, mErr := reader.GetFileMeta(ctx, fileID)
		if mErr != nil {
			return 0, 0, mErr
		}
		totalSize = meta.Size
	}
	if totalSize <= 0 {
		return 0, 0, errors.New("arquivo remoto vazio")
	}

	blkSize := s.cache.BlockSize()
	type blkRes struct {
		n   int64
		err error
	}
	indices := make([]int64, 0, 2)
	for blkIdx := int64(0); blkIdx < 2; blkIdx++ {
		if blkIdx*blkSize >= totalSize {
			break
		}
		indices = append(indices, blkIdx)
	}

	results := make([]blkRes, len(indices))
	var wg sync.WaitGroup
	for i, bIdx := range indices {
		wg.Add(1)
		go func(slot int, idx int64) {
			defer wg.Done()
			data, fErr := s.fetchBlock(ctx, reader, fileID, idx, totalSize)
			results[slot] = blkRes{n: int64(len(data)), err: fErr}
		}(i, bIdx)
	}
	wg.Wait()

	blocksLoaded := 0
	var bytesLoaded int64
	var firstErr error
	for _, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		blocksLoaded++
		bytesLoaded += r.n
	}
	return blocksLoaded, bytesLoaded, firstErr
}

func (s *Server) resolveCloudMeta(ctx context.Context, reader CloudRangeReader, folderID, fileID, fallbackName string) (totalSize int64, name string, modTime time.Time, err error) {
	name = fallbackName
	now := time.Now()
	s.metaMu.RLock()
	if ent, ok := s.metaCache[fileID]; ok && now.Before(ent.expiresAt) {
		s.metaMu.RUnlock()
		if ent.name != "" && name == "stream.bin" {
			name = ent.name
		}
		return ent.size, name, ent.modTime, nil
	}
	s.metaMu.RUnlock()

	if synced, sErr := s.store.GetSyncedFiles(folderID); sErr == nil {
		for _, rec := range synced {
			if rec.RemoteFileID == fileID && rec.LocalSize > 0 {
				totalSize = rec.LocalSize
				if t, pErr := time.Parse(time.RFC3339Nano, rec.RemoteModTime); pErr == nil {
					modTime = t
				}
				break
			}
		}
	}
	if totalSize <= 0 {
		meta, mErr := reader.GetFileMeta(ctx, fileID)
		if mErr != nil {
			return 0, name, time.Time{}, mErr
		}
		totalSize = meta.Size
		if meta.Name != "" && name == "stream.bin" {
			name = meta.Name
		}
		modTime = meta.ModTime
	}
	if modTime.IsZero() {
		modTime = now
	}

	s.metaMu.Lock()
	if len(s.metaCache) > 512 {
		s.metaCache = make(map[string]cachedFileMeta)
	}
	s.metaCache[fileID] = cachedFileMeta{
		size:      totalSize,
		name:      name,
		modTime:   modTime,
		expiresAt: now.Add(60 * time.Second),
	}
	s.metaMu.Unlock()
	return totalSize, name, modTime, nil
}

func (s *Server) serveCloudFile(w http.ResponseWriter, r *http.Request, folderID, fileID, name string) {
	if s.cloudSource == nil {
		http.Error(w, "streaming na nuvem indisponível", http.StatusServiceUnavailable)
		return
	}
	reader, err := s.cloudSource(r.Context())
	if err != nil {
		http.Error(w, "conecte a conta Google Drive para streaming na nuvem: "+err.Error(), http.StatusUnauthorized)
		return
	}

	totalSize, resolvedName, modTime, mErr := s.resolveCloudMeta(r.Context(), reader, folderID, fileID, name)
	if mErr != nil {
		http.Error(w, "arquivo remoto não encontrado: "+mErr.Error(), http.StatusNotFound)
		return
	}
	name = resolvedName

	s.activeStreams.Add(1)
	defer s.activeStreams.Add(-1)
	if r.Header.Get("Range") != "" {
		s.rangeRequests.Add(1)
	}

	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, max-age=30")
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}

	rs := &cloudBlockReadSeeker{
		ctx:       r.Context(),
		srv:       s,
		reader:    reader,
		fileID:    fileID,
		totalSize: totalSize,
	}
	cw := &countingResponseWriter{ResponseWriter: w, counter: &s.bytesServed}
	http.ServeContent(cw, r, name, modTime, rs)
}

func (s *Server) handleCloudStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
		return
	}
	// /cloud/{folderId}/{fileId}/{name}
	rest := strings.TrimPrefix(r.URL.Path, "/cloud/")
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		http.NotFound(w, r)
		return
	}
	folderID := parts[0]
	fileID := parts[1]
	name := "stream.bin"
	if len(parts) == 3 && parts[2] != "" {
		if unesc, err := url.PathUnescape(parts[2]); err == nil && unesc != "" {
			name = path.Base(unesc)
		}
	}
	s.serveCloudFile(w, r, folderID, fileID, name)
}

// --- WebDAV somente leitura (RFC 4918) ---

type davMultistatus struct {
	XMLName   xml.Name      `xml:"D:multistatus"`
	XmlnsD    string        `xml:"xmlns:D,attr"`
	Responses []davResponse `xml:"D:response"`
}

type davResponse struct {
	Href     string      `xml:"D:href"`
	Propstat davPropstat `xml:"D:propstat"`
}

type davPropstat struct {
	Prop   davProp `xml:"D:prop"`
	Status string  `xml:"D:status"`
}

type davProp struct {
	DisplayName      string           `xml:"D:displayname,omitempty"`
	ResourceType     *davResourceType `xml:"D:resourcetype"`
	GetContentLength *int64           `xml:"D:getcontentlength,omitempty"`
	GetLastModified  string           `xml:"D:getlastmodified,omitempty"`
	GetContentType   string           `xml:"D:getcontenttype,omitempty"`
}

type davResourceType struct {
	Collection *struct{} `xml:"D:collection,omitempty"`
}

func escapeDAVPath(parts ...string) string {
	escaped := make([]string, 0, len(parts))
	for _, p := range parts {
		for _, seg := range strings.Split(strings.Trim(p, "/"), "/") {
			if seg == "" {
				continue
			}
			escaped = append(escaped, url.PathEscape(seg))
		}
	}
	return "/" + strings.Join(escaped, "/")
}

func makeDAVDirResponse(href, displayName string, modTime time.Time) davResponse {
	if !strings.HasSuffix(href, "/") {
		href += "/"
	}
	if modTime.IsZero() {
		modTime = time.Now()
	}
	return davResponse{
		Href: href,
		Propstat: davPropstat{
			Prop: davProp{
				DisplayName:     displayName,
				ResourceType:    &davResourceType{Collection: &struct{}{}},
				GetLastModified: modTime.UTC().Format(http.TimeFormat),
			},
			Status: "HTTP/1.1 200 OK",
		},
	}
}

func makeDAVFileResponse(href, displayName string, size int64, modTime time.Time) davResponse {
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(displayName)))
	if ct == "" {
		ct = "application/octet-stream"
	}
	sz := size
	return davResponse{
		Href: href,
		Propstat: davPropstat{
			Prop: davProp{
				DisplayName:      displayName,
				ResourceType:     &davResourceType{},
				GetContentLength: &sz,
				GetLastModified:  modTime.UTC().Format(http.TimeFormat),
				GetContentType:   ct,
			},
			Status: "HTTP/1.1 200 OK",
		},
	}
}

func parseSyncedModTime(rec db.SyncedFileRecord) time.Time {
	if s := strings.TrimSpace(rec.RemoteModTime); s != "" {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t
		}
	}
	if rec.LocalMtimeNs > 0 {
		return time.Unix(0, rec.LocalMtimeNs)
	}
	return time.Now()
}

func appendVirtualCloudDAVEntries(ms *davMultistatus, folderID, cleanSub string, synced map[string]db.SyncedFileRecord, seen map[string]bool) {
	if len(synced) == 0 {
		return
	}
	prefix := ""
	if cleanSub != "" {
		prefix = cleanSub + "/"
	}
	virtualDirs := make(map[string]time.Time)
	virtualFiles := make(map[string]db.SyncedFileRecord)

	for relKey, rec := range synced {
		if rec.RemoteFileID == "" || rec.DeletedOnRemote {
			continue
		}
		normKey := strings.Trim(path.Clean("/"+filepath.ToSlash(relKey)), "/")
		if normKey == "" {
			continue
		}
		if prefix != "" && !strings.HasPrefix(normKey, prefix) {
			continue
		}
		rest := strings.TrimPrefix(normKey, prefix)
		if rest == "" {
			continue
		}
		if idx := strings.Index(rest, "/"); idx >= 0 {
			dirName := rest[:idx]
			if dirName == "" || dirName == config.ControlDirName || dirName == config.QuarantineDirName || seen[dirName] {
				continue
			}
			mt := parseSyncedModTime(rec)
			if prev, ok := virtualDirs[dirName]; !ok || mt.After(prev) {
				virtualDirs[dirName] = mt
			}
		} else {
			fileName := rest
			if fileName == config.ControlDirName || fileName == config.QuarantineDirName || strings.HasSuffix(fileName, ".drivesync.part") || seen[fileName] {
				continue
			}
			virtualFiles[fileName] = rec
		}
	}

	dirNames := make([]string, 0, len(virtualDirs))
	for name := range virtualDirs {
		dirNames = append(dirNames, name)
	}
	sort.Strings(dirNames)
	for _, name := range dirNames {
		childRel := name
		if cleanSub != "" {
			childRel = cleanSub + "/" + name
		}
		ms.Responses = append(ms.Responses, makeDAVDirResponse(escapeDAVPath("dav", folderID, childRel)+"/", name, virtualDirs[name]))
	}

	fileNames := make([]string, 0, len(virtualFiles))
	for name := range virtualFiles {
		fileNames = append(fileNames, name)
	}
	sort.Strings(fileNames)
	for _, name := range fileNames {
		rec := virtualFiles[name]
		childRel := name
		if cleanSub != "" {
			childRel = cleanSub + "/" + name
		}
		ms.Responses = append(ms.Responses, makeDAVFileResponse(escapeDAVPath("dav", folderID, childRel), name, rec.LocalSize, parseSyncedModTime(rec)))
	}
}

func (s *Server) handleWebDAV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("DAV", "1")
	w.Header().Set("MS-Author-Via", "DAV")
	w.Header().Set("Allow", "OPTIONS, GET, HEAD, PROPFIND")

	switch r.Method {
	case http.MethodOptions:
		w.WriteHeader(http.StatusOK)
		return

	case http.MethodGet, http.MethodHead:
		rest := strings.TrimPrefix(r.URL.Path, "/dav")
		rest = strings.TrimPrefix(rest, "/")
		if rest == "" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("DriveSync WebDAV (somente leitura) — monte com Finder, Windows Net Use, GIO ou rclone.\n"))
			return
		}
		slashIdx := strings.Index(rest, "/")
		if slashIdx <= 0 || slashIdx == len(rest)-1 {
			http.NotFound(w, r)
			return
		}
		folderID := rest[:slashIdx]
		relPath := rest[slashIdx+1:]
		folder, err := s.getFolderCached(folderID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		absPath, err := resolveSafeLocalFile(folder.LocalPath, relPath)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if st, sErr := os.Stat(absPath); sErr == nil && !st.IsDir() {
			s.serveLocalFile(w, r, absPath)
			return
		}
		// Fallback transparente para streaming sob demanda direto do Google Drive!
		decodedRel, _ := url.PathUnescape(relPath)
		cleanRel := strings.Trim(path.Clean("/"+filepath.ToSlash(decodedRel)), "/")
		if synced, sErr := s.store.GetSyncedFiles(folder.ID); sErr == nil {
			if rec, ok := synced[cleanRel]; ok && rec.RemoteFileID != "" && !rec.DeletedOnRemote {
				s.serveCloudFile(w, r, folder.ID, rec.RemoteFileID, path.Base(cleanRel))
				return
			}
		}
		http.NotFound(w, r)
		return

	case "PROPFIND":
		depth := strings.TrimSpace(r.Header.Get("Depth"))
		if depth == "" {
			depth = "1"
		}
		rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/dav"), "/")
		ms := davMultistatus{XmlnsD: "DAV:"}

		// Raiz /dav/ lista todas as pastas conectadas
		if rest == "" {
			ms.Responses = append(ms.Responses, makeDAVDirResponse("/dav/", "DriveSync", time.Now()))
			if depth != "0" {
				folders, _ := s.store.ListFolders()
				for _, f := range folders {
					href := escapeDAVPath("dav", f.ID) + "/"
					modT := time.Now()
					if st, err := os.Stat(f.LocalPath); err == nil {
						modT = st.ModTime()
					}
					ms.Responses = append(ms.Responses, makeDAVDirResponse(href, f.Name, modT))
				}
			}
			writeDAVXML(w, ms)
			return
		}

		parts := strings.SplitN(rest, "/", 2)
		folderID := parts[0]
		sub := ""
		if len(parts) == 2 {
			sub = parts[1]
		}
		folder, err := s.store.GetFolder(folderID)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		targetAbs := folder.LocalPath
		cleanSub := ""
		if sub != "" {
			resolved, rErr := resolveSafeLocalFile(folder.LocalPath, sub)
			if rErr != nil {
				http.Error(w, rErr.Error(), http.StatusBadRequest)
				return
			}
			targetAbs = resolved
			relFromRoot, _ := filepath.Rel(folder.LocalPath, targetAbs)
			cleanSub = strings.Trim(filepath.ToSlash(relFromRoot), "/")
		}

		synced, _ := s.store.GetSyncedFiles(folder.ID)
		info, err := os.Stat(targetAbs)
		if err != nil {
			// Fallback WebDAV para arquivos ou subpastas virtuais presentes apenas no Google Drive (synced_files)
			if cleanSub != "" {
				if rec, ok := synced[cleanSub]; ok && rec.RemoteFileID != "" && !rec.DeletedOnRemote {
					href := escapeDAVPath("dav", folder.ID, cleanSub)
					ms.Responses = append(ms.Responses, makeDAVFileResponse(href, path.Base(cleanSub), rec.LocalSize, parseSyncedModTime(rec)))
					writeDAVXML(w, ms)
					return
				}
			}
			prefix := ""
			if cleanSub != "" {
				prefix = cleanSub + "/"
			}
			hasVirtualChildren := false
			latestMod := time.Time{}
			for relKey, rec := range synced {
				if rec.RemoteFileID == "" || rec.DeletedOnRemote {
					continue
				}
				normKey := strings.Trim(path.Clean("/"+filepath.ToSlash(relKey)), "/")
				if prefix == "" || strings.HasPrefix(normKey, prefix) {
					hasVirtualChildren = true
					if mt := parseSyncedModTime(rec); mt.After(latestMod) {
						latestMod = mt
					}
				}
			}
			if !hasVirtualChildren {
				http.NotFound(w, r)
				return
			}
			dirHref := escapeDAVPath("dav", folder.ID, cleanSub) + "/"
			dirDisplay := folder.Name
			if cleanSub != "" {
				dirDisplay = path.Base(cleanSub)
			}
			ms.Responses = append(ms.Responses, makeDAVDirResponse(dirHref, dirDisplay, latestMod))
			if depth != "0" {
				appendVirtualCloudDAVEntries(&ms, folder.ID, cleanSub, synced, map[string]bool{})
			}
			writeDAVXML(w, ms)
			return
		}

		if !info.IsDir() {
			href := escapeDAVPath("dav", folder.ID, cleanSub)
			ms.Responses = append(ms.Responses, makeDAVFileResponse(href, info.Name(), info.Size(), info.ModTime()))
			writeDAVXML(w, ms)
			return
		}

		dirHref := escapeDAVPath("dav", folder.ID, cleanSub) + "/"
		dirDisplay := folder.Name
		if cleanSub != "" {
			dirDisplay = info.Name()
		}
		ms.Responses = append(ms.Responses, makeDAVDirResponse(dirHref, dirDisplay, info.ModTime()))

		if depth != "0" {
			seen := make(map[string]bool)
			entries, _ := os.ReadDir(targetAbs)
			for _, ent := range entries {
				name := ent.Name()
				if name == config.ControlDirName || name == config.QuarantineDirName || strings.HasSuffix(name, ".drivesync.part") {
					continue
				}
				eInfo, eErr := ent.Info()
				if eErr != nil {
					continue
				}
				seen[name] = true
				childRel := name
				if cleanSub != "" {
					childRel = cleanSub + "/" + name
				}
				if ent.IsDir() {
					ms.Responses = append(ms.Responses, makeDAVDirResponse(escapeDAVPath("dav", folder.ID, childRel)+"/", name, eInfo.ModTime()))
				} else if eInfo.Mode().IsRegular() {
					ms.Responses = append(ms.Responses, makeDAVFileResponse(escapeDAVPath("dav", folder.ID, childRel), name, eInfo.Size(), eInfo.ModTime()))
				}
			}
			appendVirtualCloudDAVEntries(&ms, folder.ID, cleanSub, synced, seen)
		}
		writeDAVXML(w, ms)
		return

	default:
		http.Error(w, "WebDAV em modo somente leitura (método não permitido)", http.StatusMethodNotAllowed)
	}
}

func writeDAVXML(w http.ResponseWriter, ms davMultistatus) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	_ = enc.Encode(ms)
}

// --- Links Temporários de Compartilhamento LAN/Local ---

func (s *Server) CreateShareLink(folderID, relativePath string, ttlMinutes int) (config.StreamShareLink, error) {
	folder, err := s.store.GetFolder(folderID)
	if err != nil {
		return config.StreamShareLink{}, errors.New("pasta não encontrada")
	}
	absPath, err := resolveSafeLocalFile(folder.LocalPath, relativePath)
	if err != nil {
		return config.StreamShareLink{}, err
	}
	st, err := os.Stat(absPath)
	if err != nil || st.IsDir() {
		return config.StreamShareLink{}, errors.New("arquivo local não encontrado para compartilhamento")
	}

	if ttlMinutes <= 0 {
		ttlMinutes = 60
	}
	if ttlMinutes > 7*24*60 {
		ttlMinutes = 7 * 24 * 60
	}

	tokBytes := make([]byte, 16)
	if _, err := rand.Read(tokBytes); err != nil {
		return config.StreamShareLink{}, err
	}
	token := hex.EncodeToString(tokBytes)
	expiresAt := time.Now().Add(time.Duration(ttlMinutes) * time.Minute)

	s.shareMu.Lock()
	s.shares[token] = shareEntry{
		Token:        token,
		FolderID:     folder.ID,
		RelativePath: filepath.ToSlash(strings.TrimPrefix(relativePath, "/")),
		FileName:     st.Name(),
		LocalPath:    absPath,
		ExpiresAt:    expiresAt,
	}
	s.shareMu.Unlock()

	status := s.Status()
	localURL := fmt.Sprintf("%s/share/%s", status.BaseURL, token)
	lanURL := ""
	qrTarget := localURL
	if len(status.LANURLs) > 0 {
		lanURL = fmt.Sprintf("%s/share/%s", status.LANURLs[0], token)
		qrTarget = lanURL
	}

	return config.StreamShareLink{
		Token:        token,
		FolderID:     folder.ID,
		RelativePath: filepath.ToSlash(strings.TrimPrefix(relativePath, "/")),
		FileName:     st.Name(),
		URL:          localURL,
		LANURL:       lanURL,
		ExpiresAt:    expiresAt.Format(time.RFC3339),
		QRSVG:        GenerateSimpleQRSVG(qrTarget),
	}, nil
}

// ExpireShareLinkForTest força a expiração de um token (auxiliar de testes e revogação).
func (s *Server) RevokeShareLink(token string) {
	s.shareMu.Lock()
	defer s.shareMu.Unlock()
	if ent, ok := s.shares[token]; ok {
		ent.ExpiresAt = time.Now().Add(-1 * time.Second)
		s.shares[token] = ent
	}
}

func (s *Server) handleShare(w http.ResponseWriter, r *http.Request) {
	token := strings.Trim(strings.TrimPrefix(r.URL.Path, "/share/"), "/")
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}
	s.shareMu.RLock()
	ent, ok := s.shares[token]
	s.shareMu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	if time.Now().After(ent.ExpiresAt) {
		s.shareMu.Lock()
		delete(s.shares, token)
		s.shareMu.Unlock()
		http.Error(w, "link de compartilhamento expirado", http.StatusGone)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, strings.ReplaceAll(ent.FileName, `"`, "")))
	s.serveLocalFile(w, r, ent.LocalPath)
}

// --- Listagem de Arquivos Streamáveis (ISOs de Jogos, Vídeos, Áudio, etc.) ---

func isIgnoredWindowsHelperExe(relPath, name string) bool {
	lowName := strings.ToLower(strings.TrimSpace(name))
	lowPath := "/" + strings.ToLower(filepath.ToSlash(strings.TrimSpace(relPath))) + "/"
	for _, badDir := range []string{"/_commonredist/", "/redist/", "/directx/", "/vcredist/", "/dotnet/", "/support/", "/installers/"} {
		if strings.Contains(lowPath, badDir) {
			return true
		}
	}
	for _, prefix := range []string{
		"unins", "uninstall", "vcredist", "vc_redist", "dxsetup", "dxwebsetup", "directx",
		"dotnet", "crashhandler", "unitycrashhandler", "ue4prereq", "ueprereq", "redist",
		"physx", "openal", "oalinst", "xnafx", "ndp4", "easyanticheat_setup",
		"wget", "curl", "gpadcfg", "gamepad", "joycfg", "configtool", "updater", "patcher", "7za", "7z",
	} {
		if strings.HasPrefix(lowName, prefix) {
			return true
		}
	}
	switch lowName {
	case "setup.exe", "install.exe", "uninstall.exe", "config.exe", "crashreportclient.exe", "settings.exe", "options.exe":
		return true
	}
	return false
}

func classifyStreamFile(relPath, name, ext string) string {
	lowExt := strings.ToLower(ext)
	// Dentro de Biblioteca/PC/ (jogos de PC em pasta), apenas o .exe principal do jogo deve aparecer na Biblioteca;
	// arquivos internos de assets (.bin, .img, .wav, .ogg, .wmv, .mpg, .dll, etc.) ficam ocultos como "other".
	if folderHintFromPath(relPath) == "pc" {
		if lowExt == ".exe" && !isIgnoredWindowsHelperExe(relPath, name) {
			return "game_iso"
		}
		return "other"
	}
	if lowExt == ".exe" {
		if isIgnoredWindowsHelperExe(relPath, name) {
			return "other"
		}
		return "game_iso"
	}
	return classifyStreamCategory(lowExt)
}

func classifyStreamCategory(ext string) string {
	switch strings.ToLower(ext) {
	case ".iso", ".chd", ".cso", ".bin", ".cue", ".rvz", ".wbfs", ".gcm", ".gcz", ".dol",
		".nsp", ".xci", ".nro", ".3ds", ".cci", ".cxi", ".3dsx", ".cia",
		".pbp", ".pkg", ".self", ".elf", ".img", ".rom", ".wad", ".ipk3",
		".gba", ".gbc", ".gb", ".nds", ".dsi", ".sfc", ".smc", ".nes", ".n64", ".z64", ".v64", ".md", ".gen", ".sms":
		return "game_iso"
	case ".mkv", ".mp4", ".webm", ".avi", ".mov", ".m4v", ".ts", ".wmv":
		return "video"
	case ".mp3", ".flac", ".ogg", ".wav", ".aac", ".m4a", ".opus":
		return "audio"
	case ".zip", ".7z", ".rar", ".tar", ".gz", ".zst":
		return "archive"
	default:
		return "other"
	}
}

// ListStreamFiles lista arquivos locais e remotos (synced_files) prontos para streaming HTTP/WebDAV/Cloud.
func (s *Server) ListStreamFiles(filterFolderID, filterCategory string) ([]config.StreamFileItem, error) {
	folders, err := s.store.ListFolders()
	if err != nil {
		return nil, err
	}
	st := s.Status()
	lanBase := ""
	if len(st.LANURLs) > 0 {
		lanBase = st.LANURLs[0]
	}
	emus := DetectEmulators(st.BaseURL, st.WebDAVURL)
	pickRecEmu := func(relPath, ext string) string {
		if best, err := SelectBestEmulatorForPath(relPath, ext, emus); err == nil {
			return best.Name
		}
		return ""
	}

	var out []config.StreamFileItem
	for _, folder := range folders {
		if filterFolderID != "" && folder.ID != filterFolderID {
			continue
		}
		syncedMap, _ := s.store.GetSyncedFiles(folder.ID)
		seenRel := make(map[string]struct{})

		_ = filepath.WalkDir(folder.LocalPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if p == folder.LocalPath {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				if name == config.ControlDirName || name == config.QuarantineDirName || name == ".git" || name == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(name, ".drivesync.part") || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			info, iErr := d.Info()
			if iErr != nil || !info.Mode().IsRegular() {
				return nil
			}
			rel, rErr := filepath.Rel(folder.LocalPath, p)
			if rErr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			seenRel[relSlash] = struct{}{}

			ext := strings.ToLower(filepath.Ext(name))
			cat := classifyStreamFile(relSlash, name, ext)
			if filterCategory != "" && filterCategory != "all" && cat != filterCategory {
				return nil
			}

			rec, hasSynced := syncedMap[relSlash]
			cloudAvail := hasSynced && rec.RemoteFileID != "" && !rec.DeletedOnRemote
			escapedRel := escapeDAVPath(relSlash)
			streamURL := fmt.Sprintf("%s/files/%s%s", st.BaseURL, url.PathEscape(folder.ID), escapedRel)
			lanStreamURL := ""
			if lanBase != "" {
				lanStreamURL = fmt.Sprintf("%s/files/%s%s", lanBase, url.PathEscape(folder.ID), escapedRel)
			}
			davURL := fmt.Sprintf("%s/dav/%s%s", st.BaseURL, url.PathEscape(folder.ID), escapedRel)

			out = append(out, config.StreamFileItem{
				FolderID:            folder.ID,
				FolderName:          folder.Name,
				Name:                name,
				RelativePath:        relSlash,
				Extension:           ext,
				Category:            cat,
				PlatformLabel:       PlatformLabelForPath(relSlash, ext),
				RecommendedEmulator: pickRecEmu(relSlash, ext),
				SizeBytes:           info.Size(),
				LocalAvailable:      true,
				CloudAvailable:      cloudAvail,
				RemoteFileID:        rec.RemoteFileID,
				LocalPath:           p,
				StreamURL:           streamURL,
				LANStreamURL:        lanStreamURL,
				WebDAVURL:           davURL,
				ModifiedAt:          info.ModTime().Format(time.RFC3339),
			})
			return nil
		})

		// Inclui também arquivos na nuvem que ainda não existem localmente (streaming sob demanda /cloud/!)
		for relSlash, rec := range syncedMap {
			if _, already := seenRel[relSlash]; already || rec.RemoteFileID == "" || rec.DeletedOnRemote {
				continue
			}
			name := path.Base(relSlash)
			ext := strings.ToLower(filepath.Ext(name))
			cat := classifyStreamFile(relSlash, name, ext)
			if filterCategory != "" && filterCategory != "all" && cat != filterCategory {
				continue
			}
			cloudURL := fmt.Sprintf("%s/cloud/%s/%s/%s", st.BaseURL, url.PathEscape(folder.ID), url.PathEscape(rec.RemoteFileID), url.PathEscape(name))
			lanStreamURL := ""
			if lanBase != "" {
				lanStreamURL = fmt.Sprintf("%s/cloud/%s/%s/%s", lanBase, url.PathEscape(folder.ID), url.PathEscape(rec.RemoteFileID), url.PathEscape(name))
			}
			out = append(out, config.StreamFileItem{
				FolderID:            folder.ID,
				FolderName:          folder.Name,
				Name:                name,
				RelativePath:        relSlash,
				Extension:           ext,
				Category:            cat,
				PlatformLabel:       PlatformLabelForPath(relSlash, ext),
				RecommendedEmulator: pickRecEmu(relSlash, ext),
				SizeBytes:           rec.LocalSize,
				LocalAvailable:      false,
				CloudAvailable:      true,
				RemoteFileID:        rec.RemoteFileID,
				StreamURL:           cloudURL,
				LANStreamURL:        lanStreamURL,
				WebDAVURL:           fmt.Sprintf("%s/dav/%s%s", st.BaseURL, url.PathEscape(folder.ID), escapeDAVPath(relSlash)),
				ModifiedAt:          rec.RemoteModTime,
			})
		}
	}

	// Deduplica jogos de PC por subpasta raiz (ex.: Biblioteca/PC/<NomeDoJogo>/...),
	// mantendo apenas 1 executável principal por jogo (o maior .exe válido) para evitar cards repetidos.
	out = deduplicatePCGameFolders(out)

	sort.Slice(out, func(i, j int) bool {
		if out[i].Category == "game_iso" && out[j].Category != "game_iso" {
			return true
		}
		if out[i].Category != "game_iso" && out[j].Category == "game_iso" {
			return false
		}
		return out[i].SizeBytes > out[j].SizeBytes
	})
	return out, nil
}

func pcGameRootKey(folderID, relPath string) string {
	parts := strings.Split(strings.Trim(filepath.ToSlash(relPath), "/"), "/")
	for i, seg := range parts {
		low := strings.ToLower(seg)
		if (low == "pc" || low == "windows") && i+2 < len(parts) {
			return folderID + "::" + strings.ToLower(strings.Join(parts[:i+2], "/"))
		}
	}
	return ""
}

func deduplicatePCGameFolders(items []config.StreamFileItem) []config.StreamFileItem {
	bestIdx := make(map[string]int)
	for i, it := range items {
		if it.Category != "game_iso" || !strings.EqualFold(it.Extension, ".exe") {
			continue
		}
		key := pcGameRootKey(it.FolderID, it.RelativePath)
		if key == "" {
			continue
		}
		if prev, ok := bestIdx[key]; !ok || it.SizeBytes > items[prev].SizeBytes {
			bestIdx[key] = i
		}
	}
	if len(bestIdx) == 0 {
		return items
	}
	res := make([]config.StreamFileItem, 0, len(items))
	for i, it := range items {
		if it.Category == "game_iso" && strings.EqualFold(it.Extension, ".exe") {
			if key := pcGameRootKey(it.FolderID, it.RelativePath); key != "" && bestIdx[key] != i {
				continue
			}
		}
		res = append(res, it)
	}
	return res
}
