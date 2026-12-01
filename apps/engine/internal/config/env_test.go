package config

import "testing"

func TestGetEnvTrimmed(t *testing.T) {
	t.Setenv(EnvToken, "  meu-token-local \t ")
	if got := GetEnvTrimmed(EnvToken); got != "meu-token-local" {
		t.Fatalf("esperado 'meu-token-local', obtido %q", got)
	}

	t.Setenv(EnvAppName, "   ")
	if got := GetEnvTrimmed(EnvAppName); got != "" {
		t.Fatalf("esperado string vazia para espaços, obtido %q", got)
	}
}

func TestRedactSecrets(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "bearer header",
			in:   "Authorization: Bearer ya29.abc123-DEF_456==",
			want: "Authorization: Bearer [REDACTED]",
		},
		{
			name: "query and kv secrets",
			in:   "GET /callback?access_token=secretxyz&client_secret=super-secret&refresh_token=ref999",
			want: "GET /callback?access_token=[REDACTED]&client_secret=[REDACTED]&refresh_token=[REDACTED]",
		},
		{
			name: "github pat and google api key",
			in:   "gh=ghp_1234567890abcdefghij123456 key=AIzaSyA1234567890abcdefghij",
			want: "gh=[REDACTED] key=[REDACTED]",
		},
		{
			name: "normal sync log preserved",
			in:   "sync concluído em /home/user/DriveSync/Docs (12 arquivos)",
			want: "sync concluído em /home/user/DriveSync/Docs (12 arquivos)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RedactSecrets(tc.in); got != tc.want {
				t.Fatalf("RedactSecrets(%q) = %q, esperado %q", tc.in, got, tc.want)
			}
		})
	}
}
