package presence

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/drive"
)

type stubDrive struct {
	drive.API
}

func TestHashBytesDeterministic(t *testing.T) {
	h1 := hashBytes([]byte("drivesync-presence-test"))
	h2 := hashBytes([]byte("drivesync-presence-test"))
	h3 := hashBytes([]byte("drivesync-presence-other"))

	if len(h1) != 16 {
		t.Fatalf("esperado hash hex curto de 16 caracteres, obtido %d (%q)", len(h1), h1)
	}
	if h1 != h2 {
		t.Fatalf("hashBytes deve ser determinístico: %q != %q", h1, h2)
	}
	if h1 == h3 {
		t.Fatalf("entradas distintas não devem gerar mesmo hash: %q", h1)
	}
}

func TestSyncFolderDevicesLocalFastPath(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "drivesync.db"))
	if err != nil {
		t.Fatalf("falha ao abrir SQLite: %v", err)
	}
	defer store.Close()

	mgr := NewManager(store, stubDrive{})
	ctx := context.Background()

	folder := config.SyncFolderConfig{
		ID:        "fld-1",
		Name:      "Projetos",
		Kind:      config.FolderKindMaster,
		Direction: config.DirectionBidirectional,
	}
	settings := config.AppSettings{
		DeviceID:   "dev-local-1",
		DeviceName: "Notebook QA",
	}

	// Conta desconectada -> no-op sem gravar dispositivo
	if err := mgr.SyncFolderDevices(ctx, folder, settings, config.AccountInfo{Connected: false}, "syncing"); err != nil {
		t.Fatalf("esperava nil para conta desconectada, obtido %v", err)
	}
	devs, err := store.ListDevices()
	if err != nil || len(devs) != 0 {
		t.Fatalf("não esperava dispositivos gravados sem conta conectada (len=%d, err=%v)", len(devs), err)
	}

	// Fast-path local ("syncing"): persiste no SQLite sem depender de round-trips remotos
	acc := config.AccountInfo{Connected: true, Email: "qa@drivesync.local"}
	if err := mgr.SyncFolderDevices(ctx, folder, settings, acc, "syncing"); err != nil {
		t.Fatalf("erro inesperado no fast-path syncing: %v", err)
	}
	devs, err = store.ListDevices()
	if err != nil || len(devs) != 1 {
		t.Fatalf("esperava 1 dispositivo salvo localmente, obtido %d (err=%v)", len(devs), err)
	}
	if devs[0].Status != "syncing" || devs[0].DeviceID != "dev-local-1" {
		t.Fatalf("registro de dispositivo inesperado: %+v", devs[0])
	}

	// Pasta pausada deve prevalecer sobre status "syncing"
	folder.Paused = true
	if err := mgr.SyncFolderDevices(ctx, folder, settings, acc, "syncing"); err != nil {
		t.Fatalf("erro inesperado com pasta pausada: %v", err)
	}
	devs, err = store.ListDevices()
	if err != nil || len(devs) != 1 || devs[0].Status != "paused" {
		t.Fatalf("esperava status 'paused' após pausa, obtido %+v (err=%v)", devs, err)
	}
}
