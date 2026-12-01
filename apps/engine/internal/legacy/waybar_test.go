package legacy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/brendha/drivesync/engine/internal/config"
)

func TestWriteWaybarStatusDisabledAndPayload(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "nuvem-status.json")
	t.Setenv(config.EnvNuvemStateDir, tmp)
	t.Setenv(config.EnvNuvemStatusFile, target)

	// Desabilitado: não deve criar arquivo em nenhum SO
	WriteWaybarStatus(false, "ok", 0, "idle", "/tmp/local", "gdrive:Sync")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("não deveria gravar nuvem-status.json quando disabled=false")
	}

	// Habilitado com 0 erros
	WriteWaybarStatus(true, "synced", 0, "tudo sincronizado", "/tmp/local", "gdrive:Sync")
	if runtime.GOOS != "linux" {
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("fora do Linux WriteWaybarStatus deve ser no-op seguro")
		}
		return
	}

	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("falha ao ler status Waybar no Linux: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("JSON Waybar inválido: %v", err)
	}
	if payload["status"] != "synced" || payload["exit_code"] != float64(0) || payload["errors"] != float64(0) {
		t.Fatalf("payload inesperado sem erros: %+v", payload)
	}

	// Habilitado com erros > 0 -> exit_code deve ser 1
	WriteWaybarStatus(true, "error", 2, "falha parcial", "/tmp/local", "gdrive:Sync")
	rawErr, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("falha ao reler status Waybar com erros: %v", err)
	}
	var payloadErr map[string]any
	if err := json.Unmarshal(rawErr, &payloadErr); err != nil {
		t.Fatalf("JSON Waybar com erros inválido: %v", err)
	}
	if payloadErr["exit_code"] != float64(1) || payloadErr["errors"] != float64(2) {
		t.Fatalf("esperado exit_code=1 e errors=2, obtido: %+v", payloadErr)
	}
}
