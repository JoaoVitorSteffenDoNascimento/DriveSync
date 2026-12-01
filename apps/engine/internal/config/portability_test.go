package config

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestValidateCrossPlatformSegment(t *testing.T) {
	cases := []struct {
		name    string
		segment string
		wantErr bool
	}{
		{name: "ascii_normal", segment: "relatorio_final-2026.pdf", wantErr: false},
		{name: "unicode_nfc", segment: "café_resumo.txt", wantErr: false},
		{name: "hidden_unix_ok", segment: ".drivesyncignore", wantErr: false},
		{name: "traversal_dotdot", segment: "..", wantErr: true},
		{name: "slash_inside", segment: "sub/arq.txt", wantErr: true},
		{name: "backslash_inside", segment: `sub\arq.txt`, wantErr: true},
		{name: "win_colon", segment: "hora:10.txt", wantErr: true},
		{name: "win_question", segment: "qual?.txt", wantErr: true},
		{name: "win_pipe", segment: "a|b.txt", wantErr: true},
		{name: "win_ctrl_char", segment: "abc\x07def.txt", wantErr: true},
		{name: "win_trailing_dot", segment: "arquivo.", wantErr: true},
		{name: "win_trailing_space", segment: "arquivo ", wantErr: true},
		{name: "win_reserved_con", segment: "CON", wantErr: true},
		{name: "win_reserved_nul_ext", segment: "nul.txt", wantErr: true},
		{name: "win_reserved_com1_ext", segment: "COM1.log", wantErr: true},
		{name: "win_reserved_lpt9", segment: "lpt9.dat", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateCrossPlatformSegment(tc.segment)
			if tc.wantErr && err == nil {
				t.Fatalf("esperava erro para segmento %q, obteve nil", tc.segment)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("não esperava erro para segmento %q, obteve %v", tc.segment, err)
			}
		})
	}
}

func TestIgnoreMatcherRules(t *testing.T) {
	raw := `
# Comentário deve ser ignorado
*.bak
temp/**
!temp/keep.txt
**/*.log
logs/
/raiz.txt
win\dir\*.tmp
`
	m := ParseIgnoreRules(raw)
	if m == nil {
		t.Fatal("esperava IgnoreMatcher não nulo")
	}
	if !m.HasNegations() {
		t.Fatal("esperava HasNegations() == true")
	}

	checks := []struct {
		path string
		want bool
	}{
		{"old.bak", true},
		{"sub/old.bak", true},
		{"temp/lixo.txt", true},
		{"temp/sub/outro.bin", true},
		{"temp/keep.txt", false},
		{"app/debug.log", true},
		{"logs/2026/a.txt", true},
		{"raiz.txt", true},
		{"sub/raiz.txt", false},
		{"win/dir/cache.tmp", true},
		{"src/main.go", false},
	}
	for _, c := range checks {
		if got := m.Match(c.path); got != c.want {
			t.Errorf("Match(%q) = %v, esperado %v", c.path, got, c.want)
		}
	}

	dir := t.TempDir()
	if got := LoadFolderIgnoreRules(dir); got != nil {
		t.Fatalf("esperava nil quando .drivesyncignore não existe")
	}
	if err := os.WriteFile(filepath.Join(dir, IgnoreFileName), []byte("secret/**\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := LoadFolderIgnoreRules(dir)
	if loaded == nil || !loaded.Match("secret/a.txt") || loaded.Match("public/a.txt") {
		t.Fatalf("LoadFolderIgnoreRules não aplicou regras corretamente")
	}
}

func TestLoadOrCreateMasterKeyConcurrent(t *testing.T) {
	dir := t.TempDir()
	const workers = 20
	keys := make([][]byte, workers)
	errs := make([]error, workers)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			keys[idx], errs[idx] = LoadOrCreateMasterKey(dir)
		}(i)
	}
	close(start)
	wg.Wait()

	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d falhou: %v", i, errs[i])
		}
		if len(keys[i]) != 32 {
			t.Fatalf("worker %d recebeu tamanho de chave %d != 32", i, len(keys[i]))
		}
		if !bytes.Equal(keys[i], keys[0]) {
			t.Fatalf("worker %d recebeu chave divergente", i)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".vault.key")); err != nil {
		t.Fatalf(".vault.key deveria existir: %v", err)
	}
}
