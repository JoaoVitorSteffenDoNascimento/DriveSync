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
	"runtime"
	"sort"
	"strconv"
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

// folderCloudIndex mantém um índice em memória O(1) por caminho/fileID e árvore pré-calculada
// por diretório para eliminar consultas SQLite completas (SELECT * FROM synced_files) e varreduras
// O(N) a cada requisição GET/HEAD/PROPFIND do WebDAV/rclone — essencial para bibliotecas com 10k-100k arquivos.
type folderCloudIndex struct {
	expiresAt  time.Time
	byPath     map[string]db.SyncedFileRecord
	byFileID   map[string]db.SyncedFileRecord
	dirModTime map[string]time.Time
	dirSubdirs map[string][]string
	dirFiles   map[string][]string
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
	mountMu       sync.Mutex
	mountDir      string
	mountPort     int
	mountCmd      *exec.Cmd
	prefetchGames map[string]bool
	lastLaunch    map[string]time.Time

	// Deduplicação (singleflight) de blocos em voo para múltiplos jogadores lendo o mesmo jogo da nuvem
	inFlightMu sync.Mutex
	inFlight   map[string]*inflightBlock

	// Perfil auto-adaptativo de hardware (ultra_low / mid_gamer 4c-8GB / high_gamer 6c-16GB / enthusiast)
	hwProfile   HardwareProfile
	prefetchSem chan struct{}

	// Sinalização Demand-First: pausa prefetch de background enquanto o jogo está em tela de loading real
	activeDemandMisses atomic.Int64
	lastDemandUnixNano atomic.Int64

	// Aprendizado de padrão de boot/loading por jogo (.access-trace)
	accessTraces *accessTraceManager

	// Caches leves com TTL para zerar queries SQLite e GetFileMeta repetidos a cada Range/PROPFIND
	metaMu      sync.RWMutex
	metaCache   map[string]cachedFileMeta
	folderMu    sync.RWMutex
	folderCache map[string]cachedFolderEntry
	cloudIdxMu  sync.RWMutex
	cloudIdx    map[string]*folderCloudIndex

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
	hp := DetectHardwareProfile()
	cacheDir := filepath.Join(dataDir, "stream-cache")
	bc, err := NewBlockCache(cacheDir, DefaultCacheMaxSize, DefaultBlockSize)
	if err != nil {
		return nil, err
	}
	bc.SetRAMMaxBytes(hp.RAMCacheBytes)
	slots := hp.PrefetchSemSlots
	if slots < 8 {
		slots = 8
	}
	return &Server{
		store:        store,
		dataDir:      dataDir,
		cache:        bc,
		cloudSource:  cloudSource,
		shares:       make(map[string]shareEntry),
		inFlight:     make(map[string]*inflightBlock),
		hwProfile:    hp,
		prefetchSem:  make(chan struct{}, slots),
		accessTraces: newAccessTraceManager(dataDir),
		metaCache:    make(map[string]cachedFileMeta),
		folderCache:  make(map[string]cachedFolderEntry),
		cloudIdx:     make(map[string]*folderCloudIndex),
	}, nil
}

func (s *Server) hardwareProfile() HardwareProfile {
	s.mu.RLock()
	hp := s.hwProfile
	s.mu.RUnlock()
	if hp.RangeBatchMaxBlocks <= 0 {
		return DetectHardwareProfile()
	}
	return hp
}

func (s *Server) getPrefetchSem() chan struct{} {
	s.mu.RLock()
	sem := s.prefetchSem
	s.mu.RUnlock()
	return sem
}

// isGameLoadingNow indica se há tela de loading / demanda real da nuvem acontecendo agora
// (ou nos últimos 600 ms), para que o prefetch de background ceda 100% da rede e CPU ao jogo.
func (s *Server) isGameLoadingNow() bool {
	if s.activeDemandMisses.Load() > 0 {
		return true
	}
	last := s.lastDemandUnixNano.Load()
	return last > 0 && time.Now().UnixNano()-last < int64(600*time.Millisecond)
}

// IsGameStreamingBusy informa ao syncer em background se há streaming ativo ou demanda recente
// (últimos 4s) de um jogo 100% nuvem, ativando QoS Game-First automático para evitar bufferbloat.
func (s *Server) IsGameStreamingBusy() bool {
	if s == nil {
		return false
	}
	if s.activeDemandMisses.Load() > 0 || s.activeStreams.Load() > 0 {
		return true
	}
	last := s.lastDemandUnixNano.Load()
	return last > 0 && time.Now().UnixNano()-last < int64(4*time.Second)
}

// SetRAMCacheProfile ajusta o perfil de streaming/RAM conforme a preferência escolhida
// respeitando o hardware real (CPU e RAM) para evitar OOM em PCs fracos e extrair máximo desempenho em 8-16 GB.
func (s *Server) SetRAMCacheProfile(profile string) {
	if s == nil || s.cache == nil {
		return
	}
	hp := SelectHardwareProfile(runtime.NumCPU(), detectTotalRAMMB(), profile)
	s.mu.Lock()
	s.hwProfile = hp
	if hp.PrefetchSemSlots > 0 && (s.prefetchSem == nil || cap(s.prefetchSem) != hp.PrefetchSemSlots) {
		s.prefetchSem = make(chan struct{}, hp.PrefetchSemSlots)
	}
	s.mu.Unlock()
	s.cache.SetRAMMaxBytes(hp.RAMCacheBytes)
}

// InvalidateCloudIndex limpa o índice WebDAV/nuvem em memória para uma pasta (ou todas se vazio).
func (s *Server) InvalidateCloudIndex(folderID string) {
	if s == nil {
		return
	}
	s.cloudIdxMu.Lock()
	defer s.cloudIdxMu.Unlock()
	if folderID == "" {
		s.cloudIdx = make(map[string]*folderCloudIndex)
		return
	}
	delete(s.cloudIdx, folderID)
}

func (s *Server) getCloudIndex(folderID string) (*folderCloudIndex, error) {
	now := time.Now()
	s.cloudIdxMu.RLock()
	if idx, ok := s.cloudIdx[folderID]; ok && now.Before(idx.expiresAt) {
		s.cloudIdxMu.RUnlock()
		return idx, nil
	}
	s.cloudIdxMu.RUnlock()

	synced, err := s.store.GetSyncedFiles(folderID)
	if err != nil {
		return nil, err
	}

	idx := &folderCloudIndex{
		expiresAt:  now.Add(10 * time.Second),
		byPath:     make(map[string]db.SyncedFileRecord, len(synced)),
		byFileID:   make(map[string]db.SyncedFileRecord, len(synced)),
		dirModTime: make(map[string]time.Time),
		dirSubdirs: make(map[string][]string),
		dirFiles:   make(map[string][]string),
	}
	subdirSeen := make(map[string]map[string]bool)

	for relKey, rec := range synced {
		if rec.RemoteFileID == "" || rec.DeletedOnRemote {
			continue
		}
		normKey := strings.Trim(path.Clean("/"+filepath.ToSlash(relKey)), "/")
		if normKey == "" {
			continue
		}
		idx.byPath[normKey] = rec
		if _, exists := idx.byFileID[rec.RemoteFileID]; !exists || rec.LocalSize > idx.byFileID[rec.RemoteFileID].LocalSize {
			idx.byFileID[rec.RemoteFileID] = rec
		}

		mt := parseSyncedModTime(rec)
		// Registra arquivo no seu diretório pai direto
		parent := ""
		base := normKey
		if slash := strings.LastIndexByte(normKey, '/'); slash >= 0 {
			parent = normKey[:slash]
			base = normKey[slash+1:]
		}
		if base != "" && base != config.ControlDirName && base != config.QuarantineDirName && !strings.HasSuffix(base, ".drivesync.part") {
			idx.dirFiles[parent] = append(idx.dirFiles[parent], base)
		}

		// Registra todos os diretórios ancestrais na árvore para PROPFIND O(filhos)
		cur := parent
		for {
			if prev, ok := idx.dirModTime[cur]; !ok || mt.After(prev) {
				idx.dirModTime[cur] = mt
			}
			if cur == "" {
				break
			}
			up := ""
			seg := cur
			if slash := strings.LastIndexByte(cur, '/'); slash >= 0 {
				up = cur[:slash]
				seg = cur[slash+1:]
			}
			if seg != "" && seg != config.ControlDirName && seg != config.QuarantineDirName {
				m := subdirSeen[up]
				if m == nil {
					m = make(map[string]bool)
					subdirSeen[up] = m
				}
				if !m[seg] {
					m[seg] = true
					idx.dirSubdirs[up] = append(idx.dirSubdirs[up], seg)
				}
			}
			cur = up
		}
	}

	for d := range idx.dirSubdirs {
		sort.Strings(idx.dirSubdirs[d])
	}
	for d := range idx.dirFiles {
		sort.Strings(idx.dirFiles[d])
	}

	s.cloudIdxMu.Lock()
	if s.cloudIdx == nil {
		s.cloudIdx = make(map[string]*folderCloudIndex)
	}
	s.cloudIdx[folderID] = idx
	s.cloudIdxMu.Unlock()
	return idx, nil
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
	if s.accessTraces != nil {
		s.accessTraces.Flush()
	}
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
		HardwareTier:       s.hwProfile.Tier,
		CPUCores:           s.hwProfile.CPUCores,
		TotalRAMMB:         s.hwProfile.TotalRAMMB,
		RangeBatchMax:      s.hwProfile.RangeBatchMaxBlocks,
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

func (s *Server) fetchBlock(ctx context.Context, reader CloudRangeReader, fileID string, blkIdx int64, totalSize int64, skipDiskL2 bool, isDemand bool) ([]byte, error) {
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

	if isDemand {
		s.activeDemandMisses.Add(1)
		s.lastDemandUnixNano.Store(time.Now().UnixNano())
		defer func() {
			s.activeDemandMisses.Add(-1)
			s.lastDemandUnixNano.Store(time.Now().UnixNano())
		}()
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
	dlCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
		if skipDiskL2 {
			// FUSE/rclone já persiste no cache VFS em disco: evita dupla escrita em SSD/eMMC!
			s.cache.PutRAMOnly(fileID, blkIdx, data)
		} else {
			s.cache.PutAsync(fileID, blkIdx, data)
		}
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

// fetchBlockSpan baixa até `spanCount` blocos contíguos a partir de `startBlk` em UMA ÚNICA
// requisição HTTP Range ao Google Drive (ex.: 2/4/8 MiB em 1 round-trip em vez de 2/4/8 round-trips!),
// registrando singleflight para todos os blocos da janela e populando cada fatia de 1 MiB no cache.
func (s *Server) fetchBlockSpan(ctx context.Context, reader CloudRangeReader, fileID string, startBlk int64, spanCount int64, totalSize int64, skipDiskL2 bool, isDemand bool) ([]byte, error) {
	if spanCount <= 1 {
		return s.fetchBlock(ctx, reader, fileID, startBlk, totalSize, skipDiskL2, isDemand)
	}
	if data, ok := s.cache.Get(fileID, startBlk); ok {
		return data, nil
	}

	blkSize := s.cache.BlockSize()
	if startBlk*blkSize >= totalSize {
		return nil, io.EOF
	}

	// Reserva contiguamente no singleflight os blocos ainda ausentes no cache e fora de voo
	var calls []*inflightBlock
	var keys []string
	var blkIndices []int64

	s.inFlightMu.Lock()
	// Se o bloco inicial já está em voo por outra goroutine, aguarda ele diretamente
	firstKey := fmt.Sprintf("%s:%d", fileID, startBlk)
	if existing, ok := s.inFlight[firstKey]; ok {
		s.inFlightMu.Unlock()
		s.coalescedWaits.Add(1)
		select {
		case <-existing.done:
			return existing.data, existing.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	for i := int64(0); i < spanCount; i++ {
		bIdx := startBlk + i
		if bIdx*blkSize >= totalSize {
			break
		}
		if i > 0 && s.cache.Has(fileID, bIdx) {
			break
		}
		k := fmt.Sprintf("%s:%d", fileID, bIdx)
		if _, busy := s.inFlight[k]; busy {
			break
		}
		c := &inflightBlock{done: make(chan struct{})}
		s.inFlight[k] = c
		calls = append(calls, c)
		keys = append(keys, k)
		blkIndices = append(blkIndices, bIdx)
	}
	s.inFlightMu.Unlock()

	if len(calls) == 0 {
		return s.fetchBlock(ctx, reader, fileID, startBlk, totalSize, skipDiskL2, isDemand)
	}

	if isDemand {
		s.activeDemandMisses.Add(1)
		s.lastDemandUnixNano.Store(time.Now().UnixNano())
		defer func() {
			s.activeDemandMisses.Add(-1)
			s.lastDemandUnixNano.Store(time.Now().UnixNano())
		}()
	}

	startByte := startBlk * blkSize
	endByte := (startBlk+int64(len(calls)))*blkSize - 1
	if endByte >= totalSize {
		endByte = totalSize - 1
	}

	t0 := time.Now()
	dlCtx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	raw, _, err := reader.DownloadRange(dlCtx, fileID, startByte, endByte)
	cancel()

	if err == nil && len(raw) > 0 {
		latMs := time.Since(t0).Milliseconds()
		if latMs < 1 {
			latMs = 1
		}
		s.lastCloudLatencyMs.Store(latMs)
		s.cloudLatencySumMs.Add(latMs)
		s.cloudFetchCount.Add(1)
	}

	var firstData []byte
	var firstErr error
	for i, bIdx := range blkIndices {
		off := int64(i) * blkSize
		var chunk []byte
		var bErr error
		if err != nil {
			bErr = err
		} else if off >= int64(len(raw)) {
			bErr = io.ErrUnexpectedEOF
		} else {
			take := blkSize
			if rem := int64(len(raw)) - off; rem < take {
				take = rem
			}
			// Copia independente por bloco para que o LRU da RAM libere 1 MiB por vez sem reter o span inteiro
			chunk = make([]byte, take)
			copy(chunk, raw[off:off+take])
			if skipDiskL2 {
				s.cache.PutRAMOnly(fileID, bIdx, chunk)
			} else {
				s.cache.PutAsync(fileID, bIdx, chunk)
			}
		}
		calls[i].data = chunk
		calls[i].err = bErr
		close(calls[i].done)
		if i == 0 {
			firstData = chunk
			firstErr = bErr
		}
	}

	s.inFlightMu.Lock()
	for _, k := range keys {
		delete(s.inFlight, k)
	}
	s.inFlightMu.Unlock()

	if ctx.Err() != nil && firstErr != nil {
		return nil, ctx.Err()
	}
	return firstData, firstErr
}

// scheduleReadAhead antecipa os próximos blocos em PARALELO agrupando blocos contíguos em spans
// (2/4/8 MiB por chamada HTTP/2 conforme o perfil de hardware), reduzindo em até 87% o overhead de API.
func (s *Server) scheduleReadAhead(reader CloudRangeReader, fileID string, startBlk int64, count int64, totalSize int64, skipDiskL2 bool) {
	if s.cache == nil || reader == nil || totalSize <= 0 || count <= 0 {
		return
	}
	sem := s.getPrefetchSem()
	if sem == nil {
		return
	}
	blkSize := s.cache.BlockSize()
	hp := s.hardwareProfile()
	spanStep := hp.SpanFetchBlocks
	if spanStep < 1 {
		spanStep = 1
	}

	for i := int64(0); i < count; {
		nextBlk := startBlk + i
		if nextBlk*blkSize >= totalSize {
			break
		}
		if s.cache.Has(fileID, nextBlk) {
			i++
			continue
		}
		flightKey := fmt.Sprintf("%s:%d", fileID, nextBlk)
		s.inFlightMu.Lock()
		_, alreadyInFlight := s.inFlight[flightKey]
		s.inFlightMu.Unlock()
		if alreadyInFlight {
			i++
			continue
		}

		curSpan := spanStep
		if rem := count - i; rem < curSpan {
			curSpan = rem
		}
		select {
		case sem <- struct{}{}:
			go func(bIdx, sp int64) {
				defer func() { <-sem }()
				if s.cache.Has(fileID, bIdx) {
					return
				}
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				if _, err := s.fetchBlockSpan(ctx, reader, fileID, bIdx, sp, totalSize, skipDiskL2, false); err == nil {
					s.prefetchCount.Add(sp)
				}
			}(nextBlk, curSpan)
		default:
			// Semáforo cheio — evita sobrecarga de memória/rede
			return
		}
		i += curSpan
	}
}

type cloudBlockReadSeeker struct {
	ctx        context.Context
	srv        *Server
	reader     CloudRangeReader
	fileID     string
	totalSize  int64
	offset     int64
	skipDiskL2 bool

	// Cache local do bloco ativo no reader: evita 32 leituras do cache para cada bloco de 1 MiB
	curBlkIdx      int64
	curBlkValid    bool
	curBlkData     []byte
	lastFetchedBlk int64
	hasLastFetched bool
	seqStreak      int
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
		blockData, err = rs.srv.fetchBlock(rs.ctx, rs.reader, rs.fileID, blkIdx, rs.totalSize, rs.skipDiskL2, true)
		if err != nil {
			return 0, err
		}
		rs.curBlkIdx = blkIdx
		rs.curBlkData = blockData
		rs.curBlkValid = true

		// Read-ahead adaptativo dimensionado pelo perfil de hardware (ultra_low 2->6 MiB,
		// mid_gamer 4c/8GB 3->10 MiB, high_gamer 6c/16GB 4->16 MiB, enthusiast 6->24 MiB).
		if rs.hasLastFetched && blkIdx == rs.lastFetchedBlk+1 {
			rs.seqStreak++
			hp := rs.srv.hardwareProfile()
			ahead := hp.ReadAheadInit
			if rs.seqStreak >= 4 {
				ahead = hp.ReadAheadMax
			} else if rs.seqStreak >= 2 {
				ahead = hp.ReadAheadMid
			}
			rs.srv.scheduleReadAhead(rs.reader, rs.fileID, blkIdx+1, ahead, rs.totalSize, rs.skipDiskL2)
		} else {
			rs.seqStreak = 0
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
			data, fErr := s.fetchBlock(ctx, reader, fileID, idx, totalSize, false, true)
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

	if idx, iErr := s.getCloudIndex(folderID); iErr == nil {
		if rec, ok := idx.byFileID[fileID]; ok && rec.LocalSize > 0 {
			totalSize = rec.LocalSize
			modTime = parseSyncedModTime(rec)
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

func parseHTTPRangeBounds(rangeHeader string, totalSize int64) (start int64, end int64, hasRange bool) {
	if totalSize <= 0 {
		return 0, -1, false
	}
	rh := strings.TrimSpace(rangeHeader)
	if !strings.HasPrefix(rh, "bytes=") {
		return 0, totalSize - 1, false
	}
	spec := strings.TrimPrefix(rh, "bytes=")
	if comma := strings.IndexByte(spec, ','); comma >= 0 {
		spec = spec[:comma]
	}
	dash := strings.IndexByte(spec, '-')
	if dash < 0 {
		return 0, totalSize - 1, false
	}
	left := strings.TrimSpace(spec[:dash])
	right := strings.TrimSpace(spec[dash+1:])
	if left == "" {
		// Suffix range: bytes=-524288 (últimos N bytes, típico de TOC/footer ZIP/IMG/VPK)
		suf, err := strconv.ParseInt(right, 10, 64)
		if err != nil || suf <= 0 {
			return 0, totalSize - 1, false
		}
		start = totalSize - suf
		if start < 0 {
			start = 0
		}
		return start, totalSize - 1, true
	}
	st, err := strconv.ParseInt(left, 10, 64)
	if err != nil || st < 0 {
		return 0, totalSize - 1, false
	}
	if right == "" {
		return st, totalSize - 1, true
	}
	en, err := strconv.ParseInt(right, 10, 64)
	if err != nil || en < st {
		return st, totalSize - 1, true
	}
	if en >= totalSize {
		en = totalSize - 1
	}
	return st, en, true
}

func (s *Server) serveCloudFile(w http.ResponseWriter, r *http.Request, folderID, fileID, name string, skipDiskL2 bool) {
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

	// Batch Parallel Range Prefetch + validação prévia do bloco inicial:
	// 1) Se o cliente (ex.: rclone FUSE em tela de loading) pediu um Range multi-bloco (ex.: 4-32 MiB),
	//    dispara EM PARALELO via HTTP/2 os próximos blocos daquela requisição (até RangeBatchMaxBlocks)
	//    enquanto busca o bloco inicial — cortando drasticamente telas de loading!
	// 2) Valida o bloco inicial antes de chamar http.ServeContent, retornando HTTP 403/502 limpo
	//    em caso de bloqueio/erro em vez de 206 com 0 bytes (IncompleteRead).
	if r.Method == http.MethodGet && totalSize > 0 && s.cache != nil {
		startOff, endOff, _ := parseHTTPRangeBounds(r.Header.Get("Range"), totalSize)
		if startOff < totalSize {
			blkSize := s.cache.BlockSize()
			initBlk := startOff / blkSize
			endBlk := endOff / blkSize
			hp := s.hardwareProfile()
			initSpan := int64(1)
			if endBlk > initBlk {
				wantTotal := endBlk - initBlk + 1
				maxBatch := int64(hp.RangeBatchMaxBlocks)
				if maxBatch < 2 {
					maxBatch = 2
				}
				if wantTotal > maxBatch {
					wantTotal = maxBatch
				}
				// Primeiro span coalescido (2/4/8 MiB em 1 única chamada HTTP/2!)
				initSpan = hp.SpanFetchBlocks
				if initSpan < 1 {
					initSpan = 1
				}
				if initSpan > wantTotal {
					initSpan = wantTotal
				}
				// Spans restantes da mesma requisição Range baixam em PARALELO simultaneamente!
				if remBlocks := wantTotal - initSpan; remBlocks > 0 {
					s.scheduleReadAhead(reader, fileID, initBlk+initSpan, remBlocks, totalSize, skipDiskL2)
				}
			}
			if _, fErr := s.fetchBlockSpan(r.Context(), reader, fileID, initBlk, initSpan, totalSize, skipDiskL2, true); fErr != nil {
				if errors.Is(fErr, drive.ErrInsufficientAccess) {
					http.Error(w, "arquivo bloqueado ou sem permissão de leitura no Google Drive: "+fErr.Error(), http.StatusForbidden)
				} else {
					http.Error(w, "falha ao ler bloco da nuvem: "+fErr.Error(), http.StatusBadGateway)
				}
				return
			}
		}
	}

	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, max-age=30")
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}

	rs := &cloudBlockReadSeeker{
		ctx:        r.Context(),
		srv:        s,
		reader:     reader,
		fileID:     fileID,
		totalSize:  totalSize,
		skipDiskL2: skipDiskL2,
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
	s.serveCloudFile(w, r, folderID, fileID, name, false)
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

func appendVirtualCloudDAVEntriesIndexed(ms *davMultistatus, folderID, cleanSub string, idx *folderCloudIndex, seen map[string]bool) {
	if idx == nil {
		return
	}
	for _, name := range idx.dirSubdirs[cleanSub] {
		if seen[name] {
			continue
		}
		childRel := name
		if cleanSub != "" {
			childRel = cleanSub + "/" + name
		}
		mt := idx.dirModTime[childRel]
		if mt.IsZero() {
			mt = time.Now()
		}
		ms.Responses = append(ms.Responses, makeDAVDirResponse(escapeDAVPath("dav", folderID, childRel)+"/", name, mt))
	}
	for _, name := range idx.dirFiles[cleanSub] {
		if seen[name] {
			continue
		}
		childRel := name
		if cleanSub != "" {
			childRel = cleanSub + "/" + name
		}
		rec, ok := idx.byPath[childRel]
		if !ok {
			continue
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
		// Fallback transparente O(1) para streaming sob demanda direto do Google Drive!
		// Passa skipDiskL2=true porque o rclone VFS (--vfs-cache-mode full) já persiste no disco,
		// eliminando dupla escrita em SSD/eMMC durante telas de loading.
		decodedRel, _ := url.PathUnescape(relPath)
		cleanRel := strings.Trim(path.Clean("/"+filepath.ToSlash(decodedRel)), "/")
		if idx, iErr := s.getCloudIndex(folder.ID); iErr == nil {
			if rec, ok := idx.byPath[cleanRel]; ok && rec.RemoteFileID != "" && !rec.DeletedOnRemote {
				if r.Method == http.MethodGet {
					s.lastDemandUnixNano.Store(time.Now().UnixNano())
					if s.accessTraces != nil {
						s.accessTraces.RecordAccess(folder.ID, cleanRel)
					}
				}
				s.serveCloudFile(w, r, folder.ID, rec.RemoteFileID, path.Base(cleanRel), true)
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
		folder, err := s.getFolderCached(folderID)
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

		cloudIdx, _ := s.getCloudIndex(folder.ID)
		info, err := os.Stat(targetAbs)
		if err != nil {
			// Fallback WebDAV O(1)/O(filhos) para arquivos ou subpastas virtuais presentes apenas no Google Drive
			if cloudIdx != nil && cleanSub != "" {
				if rec, ok := cloudIdx.byPath[cleanSub]; ok && rec.RemoteFileID != "" && !rec.DeletedOnRemote {
					href := escapeDAVPath("dav", folder.ID, cleanSub)
					ms.Responses = append(ms.Responses, makeDAVFileResponse(href, path.Base(cleanSub), rec.LocalSize, parseSyncedModTime(rec)))
					writeDAVXML(w, ms)
					return
				}
			}
			latestMod, hasVirtualDir := time.Time{}, false
			if cloudIdx != nil {
				latestMod, hasVirtualDir = cloudIdx.dirModTime[cleanSub]
			}
			if !hasVirtualDir {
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
				appendVirtualCloudDAVEntriesIndexed(&ms, folder.ID, cleanSub, cloudIdx, map[string]bool{})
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
			appendVirtualCloudDAVEntriesIndexed(&ms, folder.ID, cleanSub, cloudIdx, seen)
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
	// Dentro de Biblioteca/PS3/ com jogos extraídos em pasta JB (PS3_GAME/USRDIR/EBOOT.BIN para RPCS3),
	// apenas o EBOOT.BIN principal aparece na Biblioteca de Jogos (evita listar centenas de .bin/.img internos).
	if folderHintFromPath(relPath) == "ps3" {
		lowRel := "/" + strings.ToLower(filepath.ToSlash(strings.TrimSpace(relPath)))
		if strings.Contains(lowRel, "/ps3_game/") || strings.Contains(lowRel, "/ps3_update/") {
			if strings.HasSuffix(lowRel, "/ps3_game/usrdir/eboot.bin") {
				return "game_iso"
			}
			return "other"
		}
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
