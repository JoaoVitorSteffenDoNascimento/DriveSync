package presence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/drive"
)

const remotePresenceMinInterval = 45 * time.Second

type folderPresenceState struct {
	lastRemoteSync time.Time
	lastStatus     string
	lastKindSig    string
	lastProfileSig string
}

type Manager struct {
	store *db.Store
	drive drive.API

	mu    sync.Mutex
	state map[string]folderPresenceState
}

func NewManager(store *db.Store, driveAPI drive.API) *Manager {
	return &Manager{
		store: store,
		drive: driveAPI,
		state: make(map[string]folderPresenceState),
	}
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func (m *Manager) SyncFolderDevices(ctx context.Context, folder config.SyncFolderConfig, settings config.AppSettings, account config.AccountInfo, folderStatus string) error {
	if !account.Connected || m.drive == nil {
		return nil
	}

	selfStatus := "online"
	if folder.Paused {
		selfStatus = "paused"
	} else if folderStatus == "syncing" {
		selfStatus = "syncing"
	} else if folder.Direction == config.DirectionReceiveOnly {
		selfStatus = "readonly"
	}

	selfDev := config.DeviceRegistration{
		DeviceID:        settings.DeviceID,
		DeviceName:      settings.DeviceName,
		Platform:        runtime.GOOS,
		Arch:            runtime.GOARCH,
		AppVersion:      config.AppVersion,
		AccountEmail:    account.Email,
		SyncMode:        folder.Direction,
		FolderID:        folder.ID,
		Status:          selfStatus,
		LastSeenAt:      time.Now().Format(time.RFC3339),
		IsCurrentDevice: true,
	}

	// Sempre grava localmente primeiro (0 ms de rede, mesmo se a pasta Drive for somente leitura)
	_ = m.store.UpsertDevice(selfDev)

	// Baixa latência: durante o estado transitório "syncing" (início do ciclo) não bloqueia o sync
	// com 10+ round-trips HTTPS de presença; a nuvem é atualizada de forma consolidada ao concluir o ciclo.
	if folderStatus == "syncing" {
		return nil
	}

	m.mu.Lock()
	prev := m.state[folder.ID]
	m.mu.Unlock()

	now := time.Now()
	statusChanged := prev.lastStatus != selfStatus
	if !prev.lastRemoteSync.IsZero() && !statusChanged && now.Sub(prev.lastRemoteSync) < remotePresenceMinInterval {
		return nil
	}

	kindSig := string(folder.Kind) + "|" + folder.Name
	if !folder.Paused && kindSig != prev.lastKindSig {
		if err := m.drive.EnsureFolderKindMetadata(ctx, folder.RemoteFolderID, folder.Kind, folder.Name); err == nil {
			prev.lastKindSig = kindSig
		}
	}

	// Executa escrita de presença, perfil (se alterado) e leitura de peers em paralelo sobre HTTP/2
	var wg sync.WaitGroup

	if payload, err := json.MarshalIndent(selfDev, "", "  "); err == nil {
		wg.Add(1)
		go func(data []byte) {
			defer wg.Done()
			writeErr := m.drive.WriteControlJSON(ctx, folder.RemoteFolderID, settings.DeviceID+".json", data)
			if writeErr != nil && !errors.Is(writeErr, drive.ErrInsufficientAccess) {
				_ = writeErr
			}
		}(payload)
	}

	var newProfileSig string
	if folder.Direction == config.DirectionBidirectional {
		profile := config.DiscoveredRemoteFolder{
			RemoteFolderID:   folder.RemoteFolderID,
			RemoteFolderName: folder.Name,
			Kind:             folder.Kind,
			ShortCode:        folder.ShareCode,
			OnRemoteDelete:   folder.OnRemoteDelete,
			OnLocalDelete:    folder.OnLocalDelete,
			Direction:        folder.Direction,
			SenderPolicy:     &folder.SenderPolicy,
		}
		if profPayload, profErr := json.MarshalIndent(profile, "", "  "); profErr == nil {
			sig := hashBytes(profPayload)
			if sig != prev.lastProfileSig {
				newProfileSig = sig
				wg.Add(1)
				go func(data []byte) {
					defer wg.Done()
					_ = m.drive.WriteFolderProfileJSON(ctx, folder.RemoteFolderID, data)
				}(profPayload)
			}
		}
	}

	var remoteFiles map[string][]byte
	var listErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		remoteFiles, listErr = m.drive.ListControlJSONs(ctx, folder.RemoteFolderID)
	}()

	wg.Wait()

	if newProfileSig != "" {
		prev.lastProfileSig = newProfileSig
	}
	prev.lastRemoteSync = now
	prev.lastStatus = selfStatus
	m.mu.Lock()
	m.state[folder.ID] = prev
	m.mu.Unlock()

	if listErr != nil {
		return nil
	}
	for _, raw := range remoteFiles {
		var peer config.DeviceRegistration
		if err := json.Unmarshal(raw, &peer); err != nil || peer.DeviceID == "" {
			continue
		}
		peer.FolderID = folder.ID
		peer.IsCurrentDevice = peer.DeviceID == settings.DeviceID
		_ = m.store.UpsertDevice(peer)
	}
	return nil
}
