package tools

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
)

func setupToolsFixture(t *testing.T) (*db.Store, string, string) {
	t.Helper()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "tools.db")
	store, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	folderDir := filepath.Join(tmp, "PastaA")
	if err := os.MkdirAll(filepath.Join(folderDir, "jogos"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(folderDir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}

	dupContent := bytes.Repeat([]byte("conteudo-duplicado-123456"), 200)
	_ = os.WriteFile(filepath.Join(folderDir, "docs", "relatorio.pdf"), dupContent, 0o644)
	_ = os.WriteFile(filepath.Join(folderDir, "docs", "relatorio-copia.pdf"), dupContent, 0o644)
	_ = os.WriteFile(filepath.Join(folderDir, "jogos", "burnout3.iso"), bytes.Repeat([]byte("ISO"), 5000), 0o644)
	_ = os.WriteFile(filepath.Join(folderDir, "main.go"), []byte("package main\nfunc main(){}\n"), 0o644)

	if err := store.UpsertFolder(config.SyncFolderConfig{
		ID:        "f1",
		Name:      "Pasta A",
		LocalPath: folderDir,
		Kind:      config.FolderKindPersonal,
	}); err != nil {
		t.Fatal(err)
	}
	return store, dbPath, folderDir
}

func TestVaultEncryptDecryptStreamingAndWrongPassword(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "segredo.bin")
	// 160 KiB (> 2 chunks de 64 KiB) para validar streaming multi-chunk
	orig := make([]byte, 160*1024+137)
	for i := range orig {
		orig[i] = byte((i*31 + 7) % 256)
	}
	if err := os.WriteFile(src, orig, 0o600); err != nil {
		t.Fatal(err)
	}

	encPath, encSize, err := VaultEncryptFile(src, "", "SenhaSuperForte!2026")
	if err != nil {
		t.Fatalf("VaultEncryptFile: %v", err)
	}
	if encSize <= int64(len(orig)) || !strings.HasSuffix(encPath, ".dsvault") {
		t.Fatalf("saída cifrada inesperada: path=%q size=%d", encPath, encSize)
	}

	// Senha errada deve falhar e não gravar destino corrompido
	badOut := filepath.Join(tmp, "bad.bin")
	if _, _, err := VaultDecryptFile(encPath, badOut, "SenhaErrada"); err == nil {
		t.Fatal("esperava erro ao decifrar com senha incorreta")
	}
	if _, statErr := os.Stat(badOut); !os.IsNotExist(statErr) {
		t.Fatal("arquivo de destino não deveria existir após falha de senha")
	}

	// Senha correta deve restaurar exatamente byte a byte
	decOut := filepath.Join(tmp, "restaurado.bin")
	_, decSize, err := VaultDecryptFile(encPath, decOut, "SenhaSuperForte!2026")
	if err != nil {
		t.Fatalf("VaultDecryptFile: %v", err)
	}
	got, err := os.ReadFile(decOut)
	if err != nil {
		t.Fatal(err)
	}
	if decSize != int64(len(orig)) || !bytes.Equal(got, orig) {
		t.Fatalf("conteúdo restaurado diverge do original (decSize=%d len=%d)", decSize, len(orig))
	}
}

func TestSearchDuplicatesAndStorageAnalysis(t *testing.T) {
	store, _, _ := setupToolsFixture(t)

	// Busca por extensão .iso
	resISO, err := SearchFiles(store, "burnout", "iso", 1000)
	if err != nil {
		t.Fatalf("SearchFiles: %v", err)
	}
	if len(resISO) != 1 || resISO[0].Name != "burnout3.iso" {
		t.Fatalf("busca ISO inesperada: %+v", resISO)
	}

	// Duplicados
	groups, reclaimable, err := FindDuplicates(store)
	if err != nil {
		t.Fatalf("FindDuplicates: %v", err)
	}
	if len(groups) != 1 || groups[0].Count != 2 || reclaimable != 5000 {
		t.Fatalf("duplicados inesperados: groups=%+v reclaimable=%d", groups, reclaimable)
	}

	// Análise de espaço
	analysis, err := AnalyzeStorage(store)
	if err != nil {
		t.Fatalf("AnalyzeStorage: %v", err)
	}
	if analysis.TotalFiles != 4 || len(analysis.ByFolder) != 1 || len(analysis.LargestFiles) != 4 {
		t.Fatalf("análise de espaço inesperada: %+v", analysis)
	}
	if analysis.LargestFiles[0].RelativePath != "jogos/burnout3.iso" || analysis.LargestFiles[0].Category != "Jogos/ISOs" {
		t.Fatalf("maior arquivo inesperado: %+v", analysis.LargestFiles[0])
	}
}

func TestQuarantineRestorePurgeAndPathTraversal(t *testing.T) {
	store, _, folderDir := setupToolsFixture(t)

	qFile := filepath.Join(folderDir, config.QuarantineDirName, "2026-11-27", "sub", "antigo.txt")
	if err := os.MkdirAll(filepath.Dir(qFile), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(qFile, []byte("salvo na quarentena"), 0o644)

	items, err := ListQuarantine(store)
	if err != nil || len(items) != 1 {
		t.Fatalf("ListQuarantine: len=%d err=%v", len(items), err)
	}
	if items[0].OriginalRelPath != "sub/antigo.txt" {
		t.Fatalf("OriginalRelPath inesperado: %q", items[0].OriginalRelPath)
	}

	// Path traversal deve ser bloqueado
	if _, err := RestoreQuarantine(store, "f1", "../../etc/passwd"); err == nil {
		t.Fatal("esperava bloqueio de path traversal na quarentena")
	}

	// Restore válido
	restoredRel, err := RestoreQuarantine(store, "f1", items[0].QuarantineRelPath)
	if err != nil {
		t.Fatalf("RestoreQuarantine: %v", err)
	}
	if restoredRel != "sub/antigo.txt" {
		t.Fatalf("restoredRel inesperado: %q", restoredRel)
	}
	if raw, err := os.ReadFile(filepath.Join(folderDir, "sub", "antigo.txt")); err != nil || string(raw) != "salvo na quarentena" {
		t.Fatalf("arquivo restaurado incorreto: err=%v raw=%q", err, string(raw))
	}

	// Adiciona outro e testa Purge
	qFile2 := filepath.Join(folderDir, config.QuarantineDirName, "2026-11-27", "lixo.bin")
	_ = os.WriteFile(qFile2, []byte("12345"), 0o644)
	removed, freed, err := PurgeQuarantine(store, "f1", "")
	if err != nil || removed != 1 || freed != 5 {
		t.Fatalf("PurgeQuarantine inesperado: removed=%d freed=%d err=%v", removed, freed, err)
	}
}

func TestIgnoreRulesVerifyBackupAndDiagnostics(t *testing.T) {
	store, dbPath, folderDir := setupToolsFixture(t)

	// Ignore rules
	if err := SaveIgnoreRules(store, "f1", "*.bak\ntemp/\n"); err != nil {
		t.Fatalf("SaveIgnoreRules: %v", err)
	}
	gotIgnore, err := GetIgnoreRules(store, "f1")
	if err != nil || !strings.Contains(gotIgnore, "*.bak") {
		t.Fatalf("GetIgnoreRules inesperado: %q err=%v", gotIgnore, err)
	}

	// VerifyFolderIntegrity: registra main.go ok e fantasma.txt missing
	mainPath := filepath.Join(folderDir, "main.go")
	mainHash, _ := computeFileMD5(mainPath)
	mainInfo, _ := os.Stat(mainPath)
	_ = store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:     "f1",
		RelativePath: "main.go",
		LocalSize:    mainInfo.Size(),
		LocalMtimeNs: mainInfo.ModTime().UnixNano(),
		LocalMD5:     mainHash,
	})
	_ = store.UpsertSyncedFile(db.SyncedFileRecord{
		FolderID:     "f1",
		RelativePath: "fantasma.txt",
		LocalMD5:     "deadbeef",
	})
	verifyRes, err := VerifyFolderIntegrity(store, "f1")
	if err != nil {
		t.Fatalf("VerifyFolderIntegrity: %v", err)
	}
	if verifyRes.OKCount != 1 || verifyRes.MissingCount != 1 {
		t.Fatalf("verificação inesperada: %+v", verifyRes)
	}

	// Tags & Pins
	tag, err := UpsertTag(store, config.TagPinItem{FolderID: "f1", RelativePath: "jogos/burnout3.iso", Tag: "favorito", Pinned: true})
	if err != nil || tag.ID == "" {
		t.Fatalf("UpsertTag: %+v err=%v", tag, err)
	}

	// Backup Export / Import (PIN não pode vazar!)
	st, _ := store.GetSettings()
	st.StreamPin = "9999"
	st.GameMode = true
	_ = store.SaveSettings(st)

	backup, err := ExportConfigBackup(store, []config.WebhookConfig{{ID: "w1", Name: "Hook", Provider: "custom", URL: "https://example.com/hook", Enabled: true}})
	if err != nil {
		t.Fatalf("ExportConfigBackup: %v", err)
	}
	if backup.Settings.StreamPin != "" {
		t.Fatal("ExportConfigBackup não pode exportar StreamPin!")
	}
	counts, err := ImportConfigBackup(store, backup, nil)
	if err != nil || counts["folders"] != 1 {
		t.Fatalf("ImportConfigBackup: %+v err=%v", counts, err)
	}

	// Quiet hours (janela noturna 23:00 - 07:00)
	qhSettings := config.AppSettings{QuietHoursStart: "23:00", QuietHoursEnd: "07:00"}
	if !IsQuietHoursActive(qhSettings, time.Date(2026, 11, 27, 23, 30, 0, 0, time.Local)) {
		t.Fatal("23:30 deveria estar em quiet hours")
	}
	if IsQuietHoursActive(qhSettings, time.Date(2026, 11, 27, 14, 0, 0, 0, time.Local)) {
		t.Fatal("14:00 não deveria estar em quiet hours")
	}

	// Memory profile + CompactDatabase + Diagnostics
	if got := ApplyMemoryProfile("balanced"); got != "balanced" {
		t.Fatalf("ApplyMemoryProfile: %q", got)
	}
	_ = ApplyMemoryProfile("ultra_light")
	if _, _, err := CompactDatabase(store, dbPath); err != nil {
		t.Fatalf("CompactDatabase: %v", err)
	}
	diag := CollectDiagnostics(store, dbPath, config.StreamStatus{Running: false}, time.Now().Add(-10*time.Second), st)
	if diag.Version != config.AppVersion || diag.FoldersCount != 1 || diag.SQLiteBytes <= 0 {
		t.Fatalf("Diagnostics inesperado: %+v", diag)
	}
}
