package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRandomHexTokenUniquenessAndLength(t *testing.T) {
	t1 := randomHexToken(24)
	t2 := randomHexToken(24)
	if len(t1) != 48 {
		t.Fatalf("esperado token hex de 48 chars (24 bytes), obtido %d (%q)", len(t1), t1)
	}
	if t1 == t2 {
		t.Fatalf("tokens aleatórios não devem colidir: %q", t1)
	}
}

func TestWriteAndCleanupDaemonState(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "daemon.json")
	st := daemonStateFile{
		PID:       4242,
		Port:      47831,
		Token:     "tok-test",
		Version:   "0.8.1",
		StartedAt: "2026-12-01T00:00:00Z",
	}

	writeDaemonState(statePath, st)

	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("falha ao ler daemon.json gravado: %v", err)
	}
	var got daemonStateFile
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("daemon.json inválido: %v", err)
	}
	if got.PID != 4242 || got.Port != 47831 || got.Token != "tok-test" || got.Version != "0.8.1" {
		t.Fatalf("estado restaurado divergente: %+v", got)
	}

	// Não deve apagar estado pertencente a outro PID ativo
	cleanupDaemonState(statePath, 9999)
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("cleanupDaemonState apagou arquivo de outro PID: %v", err)
	}

	// Deve apagar quando expectedPID coincide
	cleanupDaemonState(statePath, 4242)
	if _, err := os.Stat(statePath); !os.IsNotExist(err) {
		t.Fatalf("esperava remoção de daemon.json quando PID coincide, stat err=%v", err)
	}
}
