package gamer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
)

func setupGamerTest(t *testing.T) (*db.Store, *Manager, string) {
	t.Helper()
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "gamer.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mgr := NewManager(store, tmp)
	return store, mgr, tmp
}

func TestInitGamerLibraryWith32GBMode(t *testing.T) {
	store, mgr, tmp := setupGamerTest(t)
	libPath := filepath.Join(tmp, "Jogos-DriveSync")

	ov, err := mgr.InitGamerLibrary(config.GamerInitInput{
		BasePath:       libPath,
		FolderName:     "Minha Biblioteca Gamer",
		PlayerName:     "Joao",
		RegisterFolder: true,
		Kind:           config.FolderKindMaster,
		Direction:      config.DirectionBidirectional,
	})
	if err != nil {
		t.Fatalf("InitGamerLibrary falhou: %v", err)
	}
	if !ov.Initialized {
		t.Fatal("esperava ov.Initialized=true")
	}
	if !ov.AllowLargeFiles || ov.MaxFileBytes != config.LargeLibraryMaxUploadBytes {
		t.Fatalf("esperava AllowLargeFiles=true e 32 GiB (%d), obtido allow=%v max=%d",
			config.LargeLibraryMaxUploadBytes, ov.AllowLargeFiles, ov.MaxFileBytes)
	}
	if ov.FolderID == "" {
		t.Fatal("esperava FolderID registrado no store")
	}

	// Verifica estrutura de diretórios e LEIA-ME-JOGOS.txt
	for _, sub := range []string{"Biblioteca", "Saves", "Emuladores-Portateis", "Freeware-OpenSource", "LEIA-ME-JOGOS.txt"} {
		if _, err := os.Stat(filepath.Join(libPath, sub)); err != nil {
			t.Fatalf("esperava %s criado na biblioteca: %v", sub, err)
		}
	}

	// Verifica pasta persistida no store com 32 GiB e OnRemoteDelete=keep_local
	folder, err := store.GetFolder(ov.FolderID)
	if err != nil {
		t.Fatalf("store.GetFolder falhou: %v", err)
	}
	if !folder.AllowLargeFiles || folder.MaxFileBytes != config.LargeLibraryMaxUploadBytes {
		t.Fatalf("pasta gamer deveria ter AllowLargeFiles=true e 32 GiB: %+v", folder)
	}
	if folder.OnRemoteDelete != config.RemoteDeleteKeepLocal {
		t.Fatalf("esperava OnRemoteDelete=keep_local, obtido %q", folder.OnRemoteDelete)
	}

	// Verifica EffectiveFolderMaxBytes: pasta normal respeita 4 GiB, pasta gamer permite 32 GiB
	st, _ := store.GetSettings()
	if got := config.EffectiveFolderMaxBytes(folder, st); got != config.LargeLibraryMaxUploadBytes {
		t.Fatalf("EffectiveFolderMaxBytes(pasta gamer) = %d, esperava %d", got, config.LargeLibraryMaxUploadBytes)
	}
	normalFolder := config.SyncFolderConfig{ID: "normal", AllowLargeFiles: false}
	if got := config.EffectiveFolderMaxBytes(normalFolder, st); got != config.MaxUploadBytes {
		t.Fatalf("EffectiveFolderMaxBytes(pasta normal) = %d, esperava %d", got, config.MaxUploadBytes)
	}

	// Verifica catálogo legal open-source (12 jogos + 6 emuladores oficiais)
	if len(ov.FreeGames) < 12 {
		t.Fatalf("esperava ao menos 12 jogos gratuitos open-source, obtido %d", len(ov.FreeGames))
	}
	if len(ov.OfficialEmulators) < 6 {
		t.Fatalf("esperava ao menos 6 emuladores oficiais open-source, obtido %d", len(ov.OfficialEmulators))
	}
	for _, g := range ov.FreeGames {
		if !strings.HasPrefix(g.OfficialURL, "https://") || g.License == "" {
			t.Fatalf("item de catálogo inválido: %+v", g)
		}
	}
}

func TestPlayerProfilesSaveIsolationBetweenJoaoAndMaria(t *testing.T) {
	_, mgr, tmp := setupGamerTest(t)
	libPath := filepath.Join(tmp, "Jogos-Iso")

	ov, err := mgr.InitGamerLibrary(config.GamerInitInput{
		BasePath:   libPath,
		PlayerName: "Joao",
	})
	if err != nil {
		t.Fatalf("InitGamerLibrary: %v", err)
	}
	if len(ov.Profiles) != 1 || ov.Profiles[0].Slug != "joao" {
		t.Fatalf("perfil inicial inesperado: %+v", ov.Profiles)
	}
	joao := ov.Profiles[0]

	maria, err := mgr.CreateProfile("Maria", "#ec4899")
	if err != nil {
		t.Fatalf("CreateProfile(Maria) falhou: %v", err)
	}
	if maria.Slug != "maria" || maria.SavePath == joao.SavePath {
		t.Fatalf("pastas de save não estão isoladas: joao=%+v maria=%+v", joao, maria)
	}

	// Escreve saves distintos para Joao e Maria
	joaoSaveFile := filepath.Join(joao.SavePath, "campanha", "slot1.sav")
	mariaSaveFile := filepath.Join(maria.SavePath, "campanha", "slot1.sav")
	if err := os.MkdirAll(filepath.Dir(joaoSaveFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(mariaSaveFile), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(joaoSaveFile, []byte("PROGRESSO_JOAO_FASE_99"), 0o644)
	_ = os.WriteFile(mariaSaveFile, []byte("PROGRESSO_MARIA_FASE_12"), 0o644)

	// Alterna jogador ativo para Maria -> não altera saves de Joao e atualiza JOGADOR-ATIVO.txt
	activeMaria, err := mgr.ActivateProfile(maria.ID)
	if err != nil {
		t.Fatalf("ActivateProfile(Maria) falhou: %v", err)
	}
	if !activeMaria.Active || activeMaria.FileCount != 1 {
		t.Fatalf("esperava Maria ativa com 1 arquivo de save: %+v", activeMaria)
	}
	markerRaw, err := os.ReadFile(filepath.Join(libPath, "Saves", "JOGADOR-ATIVO.txt"))
	if err != nil || !strings.Contains(string(markerRaw), "Maria") {
		t.Fatalf("JOGADOR-ATIVO.txt não atualizado para Maria: err=%v content=%q", err, string(markerRaw))
	}

	// Garante que o save de Joao permanece intocado e isolado
	gotJoao, _ := os.ReadFile(joaoSaveFile)
	gotMaria, _ := os.ReadFile(mariaSaveFile)
	if string(gotJoao) != "PROGRESSO_JOAO_FASE_99" || string(gotMaria) != "PROGRESSO_MARIA_FASE_12" {
		t.Fatalf("isolamento comprometido: joao=%q maria=%q", string(gotJoao), string(gotMaria))
	}

	// Tenta criar perfil com nome malicioso de path traversal -> slug seguro dentro de Saves/
	weird, err := mgr.CreateProfile("../../etc/passwd", "")
	if err != nil {
		t.Fatalf("slug sanitizado deveria ter sido criado com segurança: %v", err)
	}
	savesRoot := filepath.Join(libPath, "Saves")
	if !isStrictSubpath(savesRoot, weird.SavePath) {
		t.Fatalf("path traversal não foi contido dentro de Saves/: %s", weird.SavePath)
	}

	// DeleteProfile com deleteFiles=false preserva os arquivos em disco
	if err := mgr.DeleteProfile(joao.ID, false); err != nil {
		t.Fatalf("DeleteProfile(Joao, false) falhou: %v", err)
	}
	if _, err := os.Stat(joaoSaveFile); err != nil {
		t.Fatalf("DeleteProfile(deleteFiles=false) não deveria apagar saves de Joao: %v", err)
	}
}

func TestSaveSnapshotAndRestore(t *testing.T) {
	_, mgr, tmp := setupGamerTest(t)
	libPath := filepath.Join(tmp, "Jogos-Snap")

	ov, err := mgr.InitGamerLibrary(config.GamerInitInput{
		BasePath:   libPath,
		PlayerName: "Joao",
	})
	if err != nil {
		t.Fatal(err)
	}
	joao := ov.Profiles[0]

	saveMain := filepath.Join(joao.SavePath, "rpg", "heroi.sav")
	saveExtra := filepath.Join(joao.SavePath, "config.ini")
	_ = os.MkdirAll(filepath.Dir(saveMain), 0o755)
	_ = os.WriteFile(saveMain, []byte("NIVEL=50;OURO=9999"), 0o644)
	_ = os.WriteFile(saveExtra, []byte("volume=80"), 0o644)

	// 1) Cria snapshot inicial
	snap, err := mgr.CreateSaveSnapshot(joao.ID, "Antes do chefe final")
	if err != nil {
		t.Fatalf("CreateSaveSnapshot falhou: %v", err)
	}
	if snap.FileCount != 2 || snap.TotalBytes <= 0 || snap.PlayerID != joao.ID {
		t.Fatalf("snapshot inesperado: %+v", snap)
	}

	// 2) Simula corrupção/modificação + arquivo extra indesejado
	_ = os.WriteFile(saveMain, []byte("CORROMPIDO_ZERO"), 0o644)
	_ = os.Remove(saveExtra)
	junkFile := filepath.Join(joao.SavePath, "lixo_novo.sav")
	_ = os.WriteFile(junkFile, []byte("lixo"), 0o644)

	// 3) Restaura snapshot -> deve recuperar estado original e gerar backup automático pre-restore
	restoredCount, backupID, err := mgr.RestoreSaveSnapshot(joao.ID, snap.ID)
	if err != nil {
		t.Fatalf("RestoreSaveSnapshot falhou: %v", err)
	}
	if restoredCount != 2 || backupID == "" {
		t.Fatalf("esperava 2 arquivos restaurados e backup pre-restore, obtido count=%d backup=%q", restoredCount, backupID)
	}

	gotMain, err := os.ReadFile(saveMain)
	if err != nil || string(gotMain) != "NIVEL=50;OURO=9999" {
		t.Fatalf("heroi.sav não recuperou conteúdo original: err=%v data=%q", err, string(gotMain))
	}
	gotExtra, err := os.ReadFile(saveExtra)
	if err != nil || string(gotExtra) != "volume=80" {
		t.Fatalf("config.ini não restaurado: err=%v data=%q", err, string(gotExtra))
	}
	if _, err := os.Stat(junkFile); !os.IsNotExist(err) {
		t.Fatalf("arquivo criado após o snapshot deveria ter sido limpo na restauração")
	}

	// Lista snapshots deve conter o original + backup pre-restore
	snaps, err := mgr.ListSaveSnapshots(joao.ID)
	if err != nil {
		t.Fatalf("ListSaveSnapshots falhou: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("esperava 2 snapshots (original + pre-restore), obtido %d: %+v", len(snaps), snaps)
	}
}

func TestBuildUSBKit(t *testing.T) {
	_, mgr, tmp := setupGamerTest(t)
	libPath := filepath.Join(tmp, "MinhaBiblioteca")
	usbTarget := filepath.Join(tmp, "Pendrive")
	fakeBinDir := filepath.Join(tmp, "FakeBins")
	_ = os.MkdirAll(usbTarget, 0o755)
	_ = os.MkdirAll(fakeBinDir, 0o755)
	_ = os.WriteFile(filepath.Join(fakeBinDir, "drivesyncd"), []byte("#!/bin/sh\necho ok\n"), 0o755)
	_ = os.WriteFile(filepath.Join(fakeBinDir, "drivesyncd.exe"), []byte("MZ-fake-exe"), 0o644)

	ov, err := mgr.InitGamerLibrary(config.GamerInitInput{
		BasePath:   libPath,
		PlayerName: "Joao",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Cria um arquivo na Biblioteca/ e um save privado em Saves/joao/
	_ = os.WriteFile(filepath.Join(libPath, "Biblioteca", "supertuxkart-demo.iso"), []byte("ISO-FREEWARE-DATA"), 0o644)
	_ = os.WriteFile(filepath.Join(ov.Profiles[0].SavePath, "privado.sav"), []byte("SEGREDO_JOAO"), 0o644)

	// Rejeita targetDir raiz "/"
	if _, err := mgr.BuildUSBKit(config.UsbKitRequest{TargetDir: "/"}); err == nil {
		t.Fatal("esperava erro ao apontar targetDir para '/'")
	}

	// Gera kit com seed=true e includeSaves=false (saves privados NÃO devem ir para o pendrive)
	res, err := mgr.BuildUSBKit(config.UsbKitRequest{
		TargetDir:    usbTarget,
		LibraryName:  "Jogos da Galera",
		ShareCode:    "DS-1234-ABCD",
		DriveLink:    "https://drive.google.com/drive/folders/exemplo123",
		IncludeSeed:  true,
		IncludeSaves: false,
		BinariesDir:  fakeBinDir,
	})
	if err != nil {
		t.Fatalf("BuildUSBKit falhou: %v", err)
	}

	// Valida scripts, manifesto, binários e seed
	expectedFiles := []string{
		"kit-manifest.json",
		"instalar-neste-pc.bat",
		"instalar-neste-pc.sh",
		"instalar-neste-mac.sh",
		"LEIA-ME-PENDRIVE.txt",
		filepath.Join("bin", "drivesyncd"),
		filepath.Join("bin", "drivesyncd.exe"),
		filepath.Join("seed", "Jogos", "Biblioteca", "supertuxkart-demo.iso"),
	}
	for _, rel := range expectedFiles {
		full := filepath.Join(res.KitPath, rel)
		if _, err := os.Stat(full); err != nil {
			t.Fatalf("esperava arquivo %s no Kit Pendrive: %v", rel, err)
		}
	}

	// Saves privados não podem ter sido copiados quando IncludeSaves=false
	if _, err := os.Stat(filepath.Join(res.KitPath, "seed", "Jogos", "Saves", "joao", "privado.sav")); !os.IsNotExist(err) {
		t.Fatal("saves privados não deveriam ser copiados quando IncludeSaves=false")
	}

	// Valida conteúdo do kit-manifest.json
	rawManifest, err := os.ReadFile(res.ManifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("kit-manifest.json inválido: %v", err)
	}
	if manifest["allowLargeFiles"] != true || manifest["shareCode"] != "DS-1234-ABCD" {
		t.Fatalf("conteúdo inesperado do manifesto: %+v", manifest)
	}
	if int64(manifest["maxFileBytes"].(float64)) != config.LargeLibraryMaxUploadBytes {
		t.Fatalf("manifesto deveria indicar 32 GiB, obtido: %v", manifest["maxFileBytes"])
	}

	// Valida que .bat usa %LOCALAPPDATA% e robocopy /E /XO sem exigir admin
	batRaw, _ := os.ReadFile(filepath.Join(res.KitPath, "instalar-neste-pc.bat"))
	batStr := string(batRaw)
	if !strings.Contains(batStr, `%LOCALAPPDATA%\DriveSync`) || !strings.Contains(batStr, `robocopy`) || !strings.Contains(batStr, `/XO`) {
		t.Fatalf("instalar-neste-pc.bat sem instruções esperadas: %s", batStr)
	}

	// Valida que .sh Linux usa ~/.local/share/drivesync e macOS usa ~/Applications/DriveSync sem sudo
	linRaw, _ := os.ReadFile(filepath.Join(res.KitPath, "instalar-neste-pc.sh"))
	if !strings.Contains(string(linRaw), `.local/share}/drivesync`) || strings.Contains(string(linRaw), "sudo ") {
		t.Fatalf("instalar-neste-pc.sh inválido: %s", string(linRaw))
	}
	macRaw, _ := os.ReadFile(filepath.Join(res.KitPath, "instalar-neste-mac.sh"))
	if !strings.Contains(string(macRaw), `$HOME/Applications/DriveSync`) || strings.Contains(string(macRaw), "sudo ") {
		t.Fatalf("instalar-neste-mac.sh inválido: %s", string(macRaw))
	}
}

func TestShouldIgnoreForFolderLargeMedia(t *testing.T) {
	mediaFiles := []string{
		"Biblioteca/supertuxkart.iso",
		"Biblioteca/imagem.img",
		"Biblioteca/homebrew.chd",
		"Biblioteca/jogo.cso",
		"Biblioteca/jogo.rvz",
		"Biblioteca/jogo.wbfs",
		"Biblioteca/faixa.bin",
		"Biblioteca/faixa.cue",
		"Biblioteca/pacote.7z",
		"Biblioteca/pacote.zip",
	}
	for _, f := range mediaFiles {
		if config.ShouldIgnoreForFolder(f, true) {
			t.Fatalf("esperava %q PERMITIDO quando allowLargeMedia=true", f)
		}
	}

	// Quando allowLargeMedia=false, .iso e .img continuam ignorados!
	if !config.ShouldIgnoreForFolder("Biblioteca/supertuxkart.iso", false) {
		t.Fatal("esperava .iso IGNORADO quando allowLargeMedia=false")
	}
	if !config.ShouldIgnoreForFolder("Biblioteca/imagem.img", false) {
		t.Fatal("esperava .img IGNORADO quando allowLargeMedia=false")
	}

	// Diretórios e temporários continuam SEMPRE ignorados mesmo com allowLargeMedia=true
	alwaysIgnored := []string{
		"node_modules/pkg/file.iso",
		".git/objects/pack.zip",
		".drivesync/devices/dev.json",
		".DriveSync-Quarentena/old.iso",
		"Biblioteca/temp.tmp",
		"Biblioteca/parcial.drivesync.part",
	}
	for _, f := range alwaysIgnored {
		if !config.ShouldIgnoreForFolder(f, true) {
			t.Fatalf("esperava %q SEMPRE ignorado mesmo com allowLargeMedia=true", f)
		}
	}
}
