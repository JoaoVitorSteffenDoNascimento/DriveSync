package config

import (
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
)

// Chaves oficiais de variáveis de ambiente consumidas pelo motor Go.
const (
	EnvDataDir               = "DRIVESYNC_DATA_DIR"
	EnvEdition               = "DRIVESYNC_EDITION"
	EnvAppName               = "DRIVESYNC_APP_NAME"
	EnvToken                 = "DRIVESYNC_TOKEN"
	EnvGoogleClientID        = "DRIVESYNC_GOOGLE_CLIENT_ID"
	EnvGoogleClientSecret    = "DRIVESYNC_GOOGLE_CLIENT_SECRET"
	EnvRcloneConfig          = "RCLONE_CONFIG"
	EnvGoMemLimit            = "GOMEMLIMIT"
	EnvGoGC                  = "GOGC"
	EnvNuvemStateDir         = "NUVEM_STATE_DIR"
	EnvNuvemStatusFile       = "NUVEM_STATUS_FILE"
	EnvIFCloudPublicFolderID = "IFCLOUD_PUBLIC_FOLDER_ID"
	EnvIFCloudGamesRoot      = "IFCLOUD_GAMES_ROOT"
	EnvIFCloudPlayerName     = "IFCLOUD_PLAYER_NAME"
	EnvIFCloudCatalogPath    = "IFCLOUD_CATALOG_PATH"
)

var (
	reBearerSecret = regexp.MustCompile(`(?i)(Bearer\s+)[A-Za-z0-9._\-~+/]+=*`)
	reKVSecret     = regexp.MustCompile(`(?i)((?:access_token|refresh_token|client_secret|token|password|pat|api_key)\s*[:=]\s*)([^\s&"';,]+)`)
	reKnownToken   = regexp.MustCompile(`\b(ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|AIza[0-9A-Za-z_\-]{20,})\b`)
)

// GetEnvTrimmed lê uma variável de ambiente removendo espaços nas extremidades.
func GetEnvTrimmed(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

// RedactSecrets mascara tokens, segredos OAuth e credenciais conhecidas antes de registrar logs.
func RedactSecrets(msg string) string {
	if msg == "" {
		return msg
	}
	redacted := reBearerSecret.ReplaceAllString(msg, "${1}[REDACTED]")
	redacted = reKVSecret.ReplaceAllString(redacted, "${1}[REDACTED]")
	redacted = reKnownToken.ReplaceAllString(redacted, "[REDACTED]")
	return redacted
}

// LogPrintf registra log padrão sanitizando automaticamente tokens e segredos na mensagem.
func LogPrintf(format string, args ...any) {
	log.Print(RedactSecrets(fmt.Sprintf(format, args...)))
}

// LogFatalf registra erro fatal sanitizando automaticamente tokens e segredos na mensagem.
func LogFatalf(format string, args ...any) {
	log.Fatal(RedactSecrets(fmt.Sprintf(format, args...)))
}
