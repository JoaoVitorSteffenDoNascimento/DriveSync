package syncer

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
)

func setupIntegritySyncer(t *testing.T) (*db.Store, *mockDrive, *Syncer, config.SyncFolderConfig, string) {
	t.Helper()
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "int.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	_ = store.SaveAccount(config.AccountInfo{
		Connected:   true,
		Email:       "brendha@gmail.com",
		DisplayName: "Brendha",
	})

	localDir := filepath.Join(tmp, "Pasta")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	folder := config.SyncFolderConfig{
		ID:             "f-int",
		Name:           "Pasta",
		LocalPath:      localDir,
		RemoteFolderID: "rem-root",
		Kind:           config.FolderKindPersonal,
		Direction:      config.DirectionBidirectional,
		OnRemoteDelete: config.RemoteDeleteKeepLocal,
		SenderPolicy: config.SenderPolicy{
			Mode:                config.SenderModeAll,
			UnknownSenderAction: "allow",
		},
	}
	if err := store.UpsertFolder(folder); err != nil {
		t.Fatal(err)
	}

	drv := newMockDrive()
	sy := New(store, drv, nil)
	return store, drv, sy, folder, localDir
}

func TestConflictLocalWinsAbortsOverwriteWhenRemoteBackupFails(t *testing.T) {
	store, drv, sy, folder, localDir := setupIntegritySyncer(t)

	localFile := filepath.Join(localDir, "relatorio.txt")
	if err := os.WriteFile(localFile, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatal(err)
	}

	// Altera o remoto com timestamp mais antigo e o local com timestamp mais recente -> vitória local
	oldRemote := time.Now().Add(-10 * time.Minute)
	newRemoteData := []byte("versao-remota-que-nao-pode-ser-perdida")
	remSum := md5.Sum(newRemoteData)
	drv.mu.Lock()
	for _, obj := range drv.filesByID {
		if obj.entry.RelativePath == "relatorio.txt" {
			obj.content = newRemoteData
			obj.entry.Size = int64(len(newRemoteData))
			obj.entry.MD5 = hex.EncodeToString(remSum[:])
			obj.entry.ModTime = oldRemote
		}
	}
	uploadsBefore := drv.uploads
	drv.failDownloadErr = errors.New("timeout simulado no download da cópia de conflito")
	drv.mu.Unlock()

	if err := os.WriteFile(localFile, []byte("versao-local-mais-recente"), 0o644); err != nil {
		t.Fatal(err)
	}
	futureLocal := time.Now().Add(2 * time.Minute)
	if err := os.Chtimes(localFile, futureLocal, futureLocal); err != nil {
		t.Fatal(err)
	}

	_ = sy.SyncFolder(context.Background(), folder.ID)

	drv.mu.Lock()
	uploadsAfter := drv.uploads
	var remoteContent string
	for _, obj := range drv.filesByID {
		if obj.entry.RelativePath == "relatorio.txt" {
			remoteContent = string(obj.content)
		}
	}
	drv.mu.Unlock()

	if uploadsAfter != uploadsBefore {
		t.Fatalf("sobrescrita remota deveria ter sido abortada quando backup falhou (uploads antes=%d depois=%d)", uploadsBefore, uploadsAfter)
	}
	if remoteContent != "versao-remota-que-nao-pode-ser-perdida" {
		t.Fatalf("conteúdo remoto foi alterado indevidamente: %q", remoteContent)
	}

	acts, err := store.ListRecentActivity(20)
	if err != nil {
		t.Fatal(err)
	}
	foundErr := false
	for _, a := range acts {
		if a.Kind == "conflict" && a.Level == "error" && strings.Contains(a.Message, "abortada") {
			foundErr = true
			break
		}
	}
	if !foundErr {
		t.Fatalf("esperava evento de erro em activity_logs explicando aborto da sobrescrita")
	}
}

func TestConflictRemoteWinsRestoresLocalOnDownloadFailure(t *testing.T) {
	_, drv, sy, folder, localDir := setupIntegritySyncer(t)

	localFile := filepath.Join(localDir, "notas.txt")
	if err := os.WriteFile(localFile, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatal(err)
	}

	// Remoto fica mais recente (vence conflito), mas DownloadFile falha
	newerRemote := time.Now().Add(5 * time.Minute)
	remData := []byte("remoto-mais-novo")
	remSum := md5.Sum(remData)
	drv.mu.Lock()
	for _, obj := range drv.filesByID {
		if obj.entry.RelativePath == "notas.txt" {
			obj.content = remData
			obj.entry.Size = int64(len(remData))
			obj.entry.MD5 = hex.EncodeToString(remSum[:])
			obj.entry.ModTime = newerRemote
		}
	}
	drv.failDownloadErr = errors.New("falha simulada no download vencedor")
	drv.mu.Unlock()

	if err := os.WriteFile(localFile, []byte("edicao-local"), 0o644); err != nil {
		t.Fatal(err)
	}
	olderLocal := time.Now().Add(-5 * time.Minute)
	_ = os.Chtimes(localFile, olderLocal, olderLocal)

	_ = sy.SyncFolder(context.Background(), folder.ID)

	raw, err := os.ReadFile(localFile)
	if err != nil {
		t.Fatalf("arquivo local original deveria ter sido restaurado após falha no download: %v", err)
	}
	if string(raw) != "edicao-local" {
		t.Fatalf("conteúdo restaurado inesperado: %q", string(raw))
	}
}

func TestDownloadEntryRejectsCorruptedMD5(t *testing.T) {
	store, drv, sy, folder, localDir := setupIntegritySyncer(t)

	drv.addRemoteFile("video.bin", []byte("conteudo-integro"), "brendha@gmail.com", "Brendha")
	drv.mu.Lock()
	drv.corruptMD5 = true
	drv.mu.Unlock()

	_ = sy.SyncFolder(context.Background(), folder.ID)

	if _, err := os.Stat(filepath.Join(localDir, "video.bin")); !os.IsNotExist(err) {
		t.Fatalf("arquivo com MD5 corrompido deveria ter sido removido do disco")
	}
	entries, err := store.GetSyncedFiles(folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := entries["video.bin"]; ok {
		t.Fatalf("arquivo com MD5 divergente não pode ser marcado como sincronizado")
	}
}

func TestMirrorTrashMassDeleteSafety15Percent(t *testing.T) {
	store, drv, sy, folder, localDir := setupIntegritySyncer(t)
	folder.OnRemoteDelete = config.RemoteDeleteMirrorTrash
	if err := store.UpsertFolder(folder); err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= 20; i++ {
		name := fmt.Sprintf("arq-%02d.txt", i)
		if err := os.WriteFile(filepath.Join(localDir, name), []byte("dados"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatal(err)
	}

	// Remove 5 arquivos no remoto (25% > 15%) -> trava deve abortar exclusões locais
	for i := 1; i <= 5; i++ {
		drv.removeRemoteByPath(fmt.Sprintf("arq-%02d.txt", i))
	}
	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= 5; i++ {
		name := fmt.Sprintf("arq-%02d.txt", i)
		if _, err := os.Stat(filepath.Join(localDir, name)); err != nil {
			t.Fatalf("trava anti-deleção deveria preservar %s: %v", name, err)
		}
	}
}

func TestDrivesyncIgnoreRulesAppliedInSync(t *testing.T) {
	_, drv, sy, folder, localDir := setupIntegritySyncer(t)

	if err := os.WriteFile(filepath.Join(localDir, config.IgnoreFileName), []byte("temp/**\n*.bak\n!temp/manter.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(localDir, "temp"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(localDir, "temp", "lixo.txt"), []byte("ignorar"), 0o644)
	_ = os.WriteFile(filepath.Join(localDir, "temp", "manter.txt"), []byte("subir"), 0o644)
	_ = os.WriteFile(filepath.Join(localDir, "old.bak"), []byte("ignorar"), 0o644)
	_ = os.WriteFile(filepath.Join(localDir, "normal.txt"), []byte("subir"), 0o644)

	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatal(err)
	}

	drv.mu.Lock()
	uploaded := make(map[string]bool)
	for _, obj := range drv.filesByID {
		uploaded[obj.entry.RelativePath] = true
	}
	drv.mu.Unlock()

	if uploaded["temp/lixo.txt"] || uploaded["old.bak"] {
		t.Fatalf("arquivos ignorados por .drivesyncignore não deveriam subir: %+v", uploaded)
	}
	if !uploaded["temp/manter.txt"] || !uploaded["normal.txt"] {
		t.Fatalf("arquivos permitidos deveriam ter subido: %+v", uploaded)
	}
}

func TestSyncFolderPropagatesBandwidthLimits(t *testing.T) {
	store, drv, sy, folder, _ := setupIntegritySyncer(t)

	settings, err := store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.MaxUploadKbps = 256
	settings.MaxDownloadKbps = 512
	if err := store.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}

	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatal(err)
	}

	drv.mu.Lock()
	gotUp, gotDown := drv.lastUploadKbps, drv.lastDownloadKbps
	drv.mu.Unlock()
	if gotUp != 256 || gotDown != 512 {
		t.Fatalf("esperava limites (256, 512), obtido (%d, %d)", gotUp, gotDown)
	}
}
