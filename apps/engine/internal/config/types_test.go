package config

import "testing"

func TestShouldIgnore(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"documentos/relatorio.pdf", false},
		{"node_modules/pkg/index.js", true},
		{"projeto/.git/HEAD", true},
		{"backup.iso", true},
		{"video.tmp", true},
		{".drivesync/devices/abc.json", true},
		{".DriveSync-Quarentena/2026-11-17/a.txt", true},
		{"fotos/viagem.jpg", false},
	}

	for _, tc := range cases {
		if got := ShouldIgnore(tc.path); got != tc.want {
			t.Fatalf("ShouldIgnore(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestIsSenderAllowed(t *testing.T) {
	policyBlock := SenderPolicy{
		Mode:                SenderModeBlocklist,
		UnknownSenderAction: "block",
		Rules: []SenderRule{
			{Email: "joao@gmail.com", Allowed: true},
			{Email: "luiz@gmail.com", Allowed: false},
		},
	}

	if !IsSenderAllowed("Joao@gmail.com", policyBlock) {
		t.Fatal("esperava joao@gmail.com permitido")
	}
	if IsSenderAllowed("luiz@gmail.com", policyBlock) {
		t.Fatal("esperava luiz@gmail.com bloqueado")
	}
	if IsSenderAllowed("", policyBlock) {
		t.Fatal("esperava remetente desconhecido bloqueado")
	}

	policyAllow := SenderPolicy{
		Mode:                SenderModeAllowlist,
		UnknownSenderAction: "block",
		Rules: []SenderRule{
			{Email: "joao@gmail.com", Allowed: true},
		},
	}
	if !IsSenderAllowed("joao@gmail.com", policyAllow) {
		t.Fatal("esperava joao@gmail.com permitido na allowlist")
	}
	if IsSenderAllowed("outro@gmail.com", policyAllow) {
		t.Fatal("esperava outro@gmail.com bloqueado na allowlist")
	}
}

func TestEffectiveFolderMaxBytesAndLargeMediaFilter(t *testing.T) {
	st := AppSettings{MaxUploadBytes: 2 * 1024 * 1024 * 1024}

	normal := SyncFolderConfig{AllowLargeFiles: false}
	if got := EffectiveFolderMaxBytes(normal, st); got != 2*1024*1024*1024 {
		t.Fatalf("pasta normal deveria respeitar settings (2 GiB), obtido %d", got)
	}

	stOver := AppSettings{MaxUploadBytes: 10 * 1024 * 1024 * 1024}
	if got := EffectiveFolderMaxBytes(normal, stOver); got != MaxUploadBytes {
		t.Fatalf("pasta normal nunca pode passar de 4 GiB, obtido %d", got)
	}

	largeDefault := SyncFolderConfig{AllowLargeFiles: true}
	if got := EffectiveFolderMaxBytes(largeDefault, st); got != LargeLibraryMaxUploadBytes {
		t.Fatalf("pasta grande sem MaxFileBytes deveria usar 32 GiB, obtido %d", got)
	}

	largeCustom := SyncFolderConfig{AllowLargeFiles: true, MaxFileBytes: 12 * 1024 * 1024 * 1024}
	if got := EffectiveFolderMaxBytes(largeCustom, st); got != 12*1024*1024*1024 {
		t.Fatalf("pasta grande com 12 GiB deveria usar 12 GiB, obtido %d", got)
	}

	largeCap := SyncFolderConfig{AllowLargeFiles: true, MaxFileBytes: 100 * 1024 * 1024 * 1024}
	if got := EffectiveFolderMaxBytes(largeCap, st); got != LargeLibraryMaxUploadBytes {
		t.Fatalf("pasta grande acima de 32 GiB deve travar em 32 GiB, obtido %d", got)
	}

	if ShouldIgnoreForFolder("Biblioteca/jogo.iso", true) {
		t.Fatal("ShouldIgnoreForFolder deveria permitir .iso quando allowLargeMedia=true")
	}
	if !ShouldIgnoreForFolder("Biblioteca/jogo.iso", false) {
		t.Fatal("ShouldIgnoreForFolder deveria ignorar .iso quando allowLargeMedia=false")
	}
	if !ShouldIgnoreForFolder("node_modules/pkg/jogo.iso", true) {
		t.Fatal("ShouldIgnoreForFolder deveria continuar ignorando node_modules mesmo com allowLargeMedia=true")
	}
}
