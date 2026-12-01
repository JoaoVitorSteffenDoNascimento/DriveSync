package daemon

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/brendha/drivesync/engine/internal/api"
	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/drive"
	"github.com/brendha/drivesync/engine/internal/gamer"
	ghpkg "github.com/brendha/drivesync/engine/internal/github"
	"github.com/brendha/drivesync/engine/internal/netstream"
	"github.com/brendha/drivesync/engine/internal/services"
	"github.com/brendha/drivesync/engine/internal/syncer"
	"github.com/brendha/drivesync/engine/internal/tools"
	"github.com/brendha/drivesync/engine/internal/watcher"
)

// Options configura o modo de execução do daemon (DriveSync padrão ou IFCloud).
type Options struct {
	BinaryName            string
	DefaultEdition        string
	DefaultPublicFolderID string
}

type daemonStateFile struct {
	PID       int    `json:"pid"`
	Port      int    `json:"port"`
	Token     string `json:"token"`
	Version   string `json:"version"`
	StartedAt string `json:"startedAt"`
}

func randomHexToken(bytesLen int) string {
	b := make([]byte, bytesLen)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("ds-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func writeDaemonState(path string, st daemonStateFile) {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func cleanupDaemonState(path string, expectedPID int) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var st daemonStateFile
	if json.Unmarshal(raw, &st) == nil && st.PID == expectedPID {
		_ = os.Remove(path)
	}
}

// Run inicia o daemon principal conforme as opções do aplicativo (DriveSync ou IFCloud).
func Run(opts Options) {
	if strings.TrimSpace(opts.BinaryName) == "" {
		opts.BinaryName = "drivesyncd"
	}
	if config.GetEnvTrimmed(config.EnvEdition) == "" && strings.TrimSpace(opts.DefaultEdition) != "" {
		_ = os.Setenv(config.EnvEdition, opts.DefaultEdition)
	}
	edition := strings.ToLower(config.GetEnvTrimmed(config.EnvEdition))
	isIFCloud := edition == "ifcloud"
	if isIFCloud && config.GetEnvTrimmed(config.EnvAppName) == "" {
		_ = os.Setenv(config.EnvAppName, "IFCloud")
	}

	autoHW := netstream.DetectHardwareProfile()
	if os.Getenv(config.EnvGoMemLimit) == "" {
		debug.SetMemoryLimit(autoHW.GoMemLimitMB << 20)
	}
	if os.Getenv(config.EnvGoGC) == "" {
		debug.SetGCPercent(autoHW.GOGC)
	}

	portFlag := flag.Int("port", 47831, "Porta HTTP local (0 = aleatória)")
	tokenFlag := flag.String("token", "", "Token de autenticação local (opcional)")
	autoTokenFlag := flag.Bool("auto-token", true, "Gera token aleatório automaticamente se nenhum for informado")
	dataDirFlag := flag.String("data-dir", "", "Diretório de dados (opcional)")
	showVersion := flag.Bool("version", false, "Exibe versão e encerra")
	flag.Parse()

	if *showVersion {
		fmt.Printf("%s %s\n", opts.BinaryName, config.AppVersion)
		return
	}

	if *dataDirFlag != "" {
		_ = os.Setenv(config.EnvDataDir, *dataDirFlag)
	}
	dataDir, err := config.DataDir()
	if err != nil {
		config.LogFatalf("erro ao inicializar diretório de dados: %v", err)
	}

	startTime := time.Now()
	dbPath := filepath.Join(dataDir, "drivesync.db")
	store, err := db.Open(dbPath)
	if err != nil {
		config.LogFatalf("erro ao abrir SQLite: %v", err)
	}
	defer store.Close()

	initialSettings, _ := store.GetSettings()
	if initialSettings.MemoryProfile != "" && initialSettings.MemoryProfile != "auto" {
		tuned := netstream.SelectHardwareProfile(autoHW.CPUCores, autoHW.TotalRAMMB, initialSettings.MemoryProfile)
		if os.Getenv(config.EnvGoMemLimit) == "" {
			debug.SetMemoryLimit(tuned.GoMemLimitMB << 20)
		}
		if os.Getenv(config.EnvGoGC) == "" {
			debug.SetGCPercent(tuned.GOGC)
		}
	}

	authMgr := drive.NewAuthManager(store, dataDir)
	servicesMgr := services.NewManager(store, dataDir)
	publicDriveCli := drive.NewPublicDriveClient()

	var (
		sharedDriveMu  sync.RWMutex
		sharedDriveCli *drive.GoogleDriveClient
	)
	getSharedDriveClient := func(ctx context.Context) (*drive.GoogleDriveClient, error) {
		sharedDriveMu.RLock()
		cli := sharedDriveCli
		sharedDriveMu.RUnlock()
		if cli != nil {
			return cli, nil
		}
		ts, _, err := authMgr.TokenSource(ctx)
		if err != nil {
			return nil, err
		}
		fresh := drive.NewGoogleDriveClient(ts)
		sharedDriveMu.Lock()
		if sharedDriveCli == nil {
			sharedDriveCli = fresh
		}
		cli = sharedDriveCli
		sharedDriveMu.Unlock()
		return cli, nil
	}

	streamSrv, streamErr := netstream.NewServer(store, dataDir, func(ctx context.Context) (netstream.CloudRangeReader, error) {
		if cli, err := getSharedDriveClient(ctx); err == nil && cli != nil {
			return cli, nil
		}
		return publicDriveCli, nil
	})
	if streamErr != nil {
		config.LogPrintf("aviso: não foi possível inicializar servidor de streaming: %v", streamErr)
	} else {
		defer streamSrv.Stop()
		streamSrv.SetRAMCacheProfile(initialSettings.MemoryProfile)
		if isIFCloud && initialSettings.StreamPort > 0 {
			if _, startErr := streamSrv.Start(initialSettings.StreamPort, initialSettings.StreamBindLAN, initialSettings.StreamPin, initialSettings.StreamCacheMaxMB); startErr != nil {
				config.LogPrintf("aviso: falha ao auto-iniciar streaming na porta %d: %v", initialSettings.StreamPort, startErr)
			} else {
				go func() {
					mCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
					defer cancel()
					_, _ = streamSrv.EnsureCloudMount(mCtx, "")
				}()
			}
		}
	}

	var initialAPI drive.API
	if cli, err := getSharedDriveClient(context.Background()); err == nil {
		initialAPI = cli
	}

	var apiSrv *api.Server
	sy := syncer.New(store, initialAPI, func(evType string, payload any) {
		if apiSrv != nil {
			apiSrv.Broadcast(evType, payload)
		}
		if evType == "folder_runtime" {
			if rt, ok := payload.(config.FolderRuntimeState); ok && rt.Status == "error" && rt.Message != "" {
				servicesMgr.NotifyAsync("error", "DriveSync — Erro na sincronização", rt.Message)
			}
		}
	})
	if streamSrv != nil {
		sy.SetPriorityYieldCheck(streamSrv.IsGameStreamingBusy)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fw, err := watcher.New(1200*time.Millisecond, func(folderID string) {
		if st, err := store.GetSettings(); err == nil {
			if st.GameMode || tools.IsQuietHoursActive(st, time.Now()) {
				return
			}
		}
		_ = sy.SyncFolder(ctx, folderID)
		if apiSrv != nil {
			apiSrv.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
		}
	})
	if err != nil {
		config.LogFatalf("erro ao iniciar watcher: %v", err)
	}
	defer fw.Close()

	if folders, err := store.ListFolders(); err == nil {
		_ = fw.SetFolders(folders)
	}
	go fw.Run(ctx)

	refreshDrive := func() {
		if ts, _, err := authMgr.TokenSource(context.Background()); err == nil {
			fresh := drive.NewGoogleDriveClient(ts)
			sharedDriveMu.Lock()
			sharedDriveCli = fresh
			sharedDriveMu.Unlock()
			sy.SetDriveAPI(fresh)
		} else {
			sharedDriveMu.Lock()
			sharedDriveCli = nil
			sharedDriveMu.Unlock()
			sy.SetDriveAPI(nil)
		}
	}

	effectiveToken := *tokenFlag
	if effectiveToken == "" {
		effectiveToken = os.Getenv(config.EnvToken)
	}
	if effectiveToken == "" && *autoTokenFlag {
		effectiveToken = randomHexToken(24)
	}
	apiSrv = api.NewServer(effectiveToken, store, authMgr, sy, fw, refreshDrive)
	apiSrv.SetGitHubManager(ghpkg.NewManager(store, dataDir))
	apiSrv.SetServicesManager(servicesMgr)
	gamerMgr := gamer.NewManager(store, dataDir)
	apiSrv.SetGamerManager(gamerMgr)
	if streamSrv != nil {
		apiSrv.SetStreamServer(streamSrv)
	}
	apiSrv.SetDiagnosticsMeta(dbPath, startTime)

	// Modo Plug & Play IFCloud: apenas quando o daemon roda como IFCloud ou recebe IFCLOUD_PUBLIC_FOLDER_ID explícito.
	pubFolderID := config.GetEnvTrimmed(config.EnvIFCloudPublicFolderID)
	if pubFolderID == "" && isIFCloud {
		pubFolderID = strings.TrimSpace(opts.DefaultPublicFolderID)
	}
	if pubFolderID != "" {
		gamesRoot := config.GetEnvTrimmed(config.EnvIFCloudGamesRoot)
		playerName := config.GetEnvTrimmed(config.EnvIFCloudPlayerName)
		if playerName == "" {
			playerName = "Jogador"
		}
		ov, initErr := gamerMgr.InitGamerLibrary(config.GamerInitInput{
			BasePath:         gamesRoot,
			FolderName:       "IFCloud Jogos",
			PlayerName:       playerName,
			RegisterFolder:   true,
			RemoteFolderID:   pubFolderID,
			RemoteFolderName: "IFCloud Jogos",
			Kind:             config.FolderKindMaster,
			Direction:        config.DirectionReceiveOnly,
			MaxFileBytes:     config.LargeLibraryMaxUploadBytes,
		})
		if initErr != nil {
			config.LogPrintf("aviso IFCloud: falha ao inicializar biblioteca local: %v", initErr)
		} else {
			if streamSrv != nil && !streamSrv.Status().Running {
				streamPort := initialSettings.StreamPort
				if streamPort <= 0 {
					streamPort = netstream.DefaultStreamPort
				}
				if _, sErr := streamSrv.Start(streamPort, true, "", initialSettings.StreamCacheMaxMB); sErr != nil {
					_, _ = streamSrv.Start(0, true, "", initialSettings.StreamCacheMaxMB)
				}
			}
			folderID := ov.FolderID
			go func() {
				if folderID == "" {
					return
				}
				knownSized := make(map[string]struct{})
				if catPath := config.GetEnvTrimmed(config.EnvIFCloudCatalogPath); catPath != "" {
					if f, err := os.Open(catPath); err == nil {
						var rdr *gzip.Reader
						var dec *json.Decoder
						if strings.HasSuffix(strings.ToLower(catPath), ".gz") {
							if gr, gErr := gzip.NewReader(f); gErr == nil {
								rdr = gr
								dec = json.NewDecoder(gr)
							}
						} else {
							dec = json.NewDecoder(f)
						}
						if dec != nil {
							type catItem struct {
								P  string `json:"p"`
								ID string `json:"id"`
								S  int64  `json:"s"`
							}
							var items []catItem
							if dec.Decode(&items) == nil && len(items) > 0 {
								loaded := 0
								for _, it := range items {
									if it.P == "" || it.ID == "" {
										continue
									}
									if it.S > 0 {
										knownSized[it.P] = struct{}{}
									}
									_ = store.UpsertSyncedFile(db.SyncedFileRecord{
										FolderID:           folderID,
										RelativePath:       it.P,
										RemoteFileID:       it.ID,
										LocalSize:          it.S,
										Origin:             "remote",
										IgnoredLocalDelete: true,
									})
									loaded++
								}
								config.LogPrintf("IFCloud: catálogo local carregado (%d arquivos com tamanhos reais)", loaded)
								apiSrv.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
							}
						}
						if rdr != nil {
							_ = rdr.Close()
						}
						_ = f.Close()
					}
				}

				indexCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
				defer cancel()
				var indexed int
				var idxMu sync.Mutex
				_, listErr := publicDriveCli.ListPublicFolderRecursive(indexCtx, pubFolderID, 12, func(e drive.PublicEntry) {
					if e.IsFolder || e.RelativePath == "" || e.ID == "" {
						return
					}
					idxMu.Lock()
					_, hasSize := knownSized[e.RelativePath]
					if !hasSize {
						if upErr := store.UpsertSyncedFile(db.SyncedFileRecord{
							FolderID:           folderID,
							RelativePath:       e.RelativePath,
							RemoteFileID:       e.ID,
							Origin:             "remote",
							IgnoredLocalDelete: true,
						}); upErr != nil {
							time.Sleep(25 * time.Millisecond)
							_ = store.UpsertSyncedFile(db.SyncedFileRecord{
								FolderID:           folderID,
								RelativePath:       e.RelativePath,
								RemoteFileID:       e.ID,
								Origin:             "remote",
								IgnoredLocalDelete: true,
							})
						}
						indexed++
					}
					count := indexed
					idxMu.Unlock()
					if !hasSize && (count == 1 || count%50 == 0) {
						apiSrv.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
					}
				})
				if listErr != nil {
					config.LogPrintf("aviso IFCloud: falha parcial ao listar pasta pública %s: %v", pubFolderID, listErr)
				}
				if indexed > 0 {
					config.LogPrintf("IFCloud: %d novo(s) arquivo(s) públicos descobertos", indexed)
					apiSrv.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
				}
			}()
		}
	}

	// Loop periódico de sincronização (DriveSync padrão)
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
			st, _ := store.GetSettings()
			if !st.GameMode && !tools.IsQuietHoursActive(st, time.Now()) {
				sy.SyncAll(ctx)
				apiSrv.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
			}
		}

		for {
			st, _ := store.GetSettings()
			interval := time.Duration(st.PollIntervalSeconds) * time.Second
			if interval < 5*time.Second {
				interval = 15 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(interval):
				stNow, _ := store.GetSettings()
				if stNow.GameMode || tools.IsQuietHoursActive(stNow, time.Now()) {
					continue
				}
				if sy.SyncAllSmart(ctx) {
					apiSrv.Broadcast("snapshot_dirty", map[string]bool{"dirty": true})
				}
			}
		}
	}()

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *portFlag))
	if err != nil {
		config.LogFatalf("erro ao escutar em 127.0.0.1:%d: %v", *portFlag, err)
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port
	statePath := filepath.Join(dataDir, "daemon.json")
	writeDaemonState(statePath, daemonStateFile{
		PID:       os.Getpid(),
		Port:      actualPort,
		Token:     effectiveToken,
		Version:   config.AppVersion,
		StartedAt: time.Now().Format(time.RFC3339),
	})
	defer cleanupDaemonState(statePath, os.Getpid())

	fmt.Printf("DRIVESYNCD_READY port=%d\n", actualPort)

	httpSrv := &http.Server{
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
	}()

	if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		config.LogFatalf("erro no servidor HTTP local: %v", err)
	}
}
