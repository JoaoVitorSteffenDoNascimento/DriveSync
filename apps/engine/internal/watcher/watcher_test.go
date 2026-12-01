package watcher

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
)

func TestFolderWatcherDebounceAndDrivesyncIgnore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, config.IgnoreFileName), []byte("*.ign\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var (
		mu     sync.Mutex
		events []string
	)
	fw, err := New(60*time.Millisecond, func(folderID string) {
		mu.Lock()
		events = append(events, folderID)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer fw.Close()

	if err := fw.SetFolders([]config.SyncFolderConfig{
		{
			ID:        "f-watch",
			Name:      "WatchDir",
			LocalPath: dir,
			Direction: config.DirectionBidirectional,
		},
	}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go fw.Run(ctx)

	// Aguarda inicialização do loop fsnotify antes de criar arquivos
	time.Sleep(50 * time.Millisecond)

	// 1. Arquivo ignorado por .drivesyncignore não deve disparar evento
	if err := os.WriteFile(filepath.Join(dir, "oculto.ign"), []byte("ignorar"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(180 * time.Millisecond)

	mu.Lock()
	ignoredCount := len(events)
	mu.Unlock()
	if ignoredCount != 0 {
		t.Fatalf("arquivo .ign não deveria disparar callback do watcher, eventos=%v", events)
	}

	// 2. Arquivo válido deve disparar callback com folderID
	if err := os.WriteFile(filepath.Join(dir, "valido.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	triggered := false
	for time.Now().Before(deadline) {
		mu.Lock()
		if len(events) > 0 && events[0] == "f-watch" {
			triggered = true
		}
		mu.Unlock()
		if triggered {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !triggered {
		t.Fatalf("esperava callback do watcher para f-watch após criar valido.txt")
	}
}
