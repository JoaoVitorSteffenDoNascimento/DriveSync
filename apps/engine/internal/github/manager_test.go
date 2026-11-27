package github

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brendha/drivesync/engine/internal/config"
)

func TestNormalizeRepoLinkSecurity(t *testing.T) {
	okCases := []config.GitHubRepoLink{
		{CloneURL: "https://github.com/JoaoVitor/DriveSync"},
		{CloneURL: "https://github.com/JoaoVitor/DriveSync.git"},
		{FullName: "JoaoVitor/DriveSync", Branch: "main"},
	}
	for _, tc := range okCases {
		got, err := NormalizeRepoLink(&tc)
		if err != nil {
			t.Fatalf("esperava sucesso para %+v, obtido erro: %v", tc, err)
		}
		if got.CloneURL != "https://github.com/JoaoVitor/DriveSync.git" {
			t.Fatalf("CloneURL inesperada: %q", got.CloneURL)
		}
	}

	badCases := []config.GitHubRepoLink{
		{CloneURL: "http://evil.com/user/repo.git"},
		{CloneURL: "https://github.com/user/repo.git;rm -rf /"},
		{CloneURL: "ext::sh -c evil"},
		{FullName: "../etc/passwd"},
	}
	for _, tc := range badCases {
		if _, err := NormalizeRepoLink(&tc); err == nil {
			t.Fatalf("SEGURANÇA: esperava bloqueio para link malicioso %+v", tc)
		}
	}
}

func TestEnsureSafeGitignoreProtectsSecrets(t *testing.T) {
	dir := t.TempDir()
	ensureSafeGitignore(dir)
	raw, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, rule := range []string{".drivesync/", ".vault.key", ".env", "*.key"} {
		if !strings.Contains(text, rule) {
			t.Fatalf("esperava regra %q no .gitignore, obtido:\n%s", rule, text)
		}
	}
}
