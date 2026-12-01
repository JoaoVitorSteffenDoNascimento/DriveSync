package db

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/brendha/drivesync/engine/internal/config"
)

func TestStoreMigrationCRUDAndConcurrentWAL(t *testing.T) {
	tmp := t.TempDir()
	store, err := Open(filepath.Join(tmp, "store-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// 1. Settings CRUD
	st, err := store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	st.MaxUploadKbps = 300
	st.MaxDownloadKbps = 600
	if err := store.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	stGot, err := store.GetSettings()
	if err != nil || stGot.MaxUploadKbps != 300 || stGot.MaxDownloadKbps != 600 {
		t.Fatalf("settings persistência falhou: %+v err=%v", stGot, err)
	}

	// 2. Folder CRUD
	folder := config.SyncFolderConfig{
		ID:             "f-db-1",
		Name:           "Docs",
		LocalPath:      filepath.Join(tmp, "Docs"),
		RemoteFolderID: "rem-1",
		Kind:           config.FolderKindPersonal,
		Direction:      config.DirectionBidirectional,
	}
	if err := store.UpsertFolder(folder); err != nil {
		t.Fatal(err)
	}
	gotFolder, err := store.GetFolder("f-db-1")
	if err != nil || gotFolder.Name != "Docs" {
		t.Fatalf("GetFolder falhou: %+v err=%v", gotFolder, err)
	}

	// 3. Concorrência WAL (12 goroutines escrevendo e lendo sync_entries + activity_logs sob -race)
	const workers = 12
	var wg sync.WaitGroup
	errCh := make(chan error, workers*4)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rel := fmt.Sprintf("dir/arq-%02d.txt", idx)
			if err := store.UpsertSyncedFile(SyncedFileRecord{
				FolderID:     folder.ID,
				RelativePath: rel,
				RemoteFileID: fmt.Sprintf("r-%02d", idx),
				LocalSize:    int64(100 + idx),
				LocalMD5:     fmt.Sprintf("md5-%02d", idx),
			}); err != nil {
				errCh <- err
				return
			}
			if err := store.AddActivity(config.ActivityEvent{
				FolderID:     folder.ID,
				FolderName:   folder.Name,
				Kind:         "upload",
				Level:        "info",
				RelativePath: rel,
				Message:      "ok",
			}); err != nil {
				errCh <- err
				return
			}
			if _, err := store.GetSyncedFiles(folder.ID); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("erro concorrente no SQLite WAL: %v", e)
	}

	entries, err := store.GetSyncedFiles(folder.ID)
	if err != nil || len(entries) != workers {
		t.Fatalf("esperava %d sync_entries, obtido %d (err=%v)", workers, len(entries), err)
	}
	acts, err := store.ListRecentActivity(30)
	if err != nil || len(acts) < workers {
		t.Fatalf("esperava >= %d eventos de atividade, obtido %d (err=%v)", workers, len(acts), err)
	}

	if err := store.DeleteFolder(folder.ID); err != nil {
		t.Fatal(err)
	}
}
