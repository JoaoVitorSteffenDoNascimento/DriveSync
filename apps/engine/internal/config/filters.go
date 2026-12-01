package config

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	IgnoreFileName    = ".drivesyncignore"
	maxIgnoreFileSize = 128 * 1024
)

var defaultIgnoredDirs = map[string]struct{}{
	"node_modules":          {},
	".git":                  {},
	"venv":                  {},
	".venv":                 {},
	"__pycache__":           {},
	".pytest_cache":         {},
	".mypy_cache":           {},
	".ruff_cache":           {},
	"dist":                  {},
	"build":                 {},
	"target":                {},
	".next":                 {},
	".nuxt":                 {},
	".turbo":                {},
	".parcel-cache":         {},
	".image-build":          {},
	".addon-cache":          {},
	"cache":                 {},
	"code cache":            {},
	"gpucache":              {},
	"cacheddata":            {},
	"cachedextensionvsixs":  {},
	"service worker":        {},
	ControlDirName:          {},
	".drivesync-quarentena": {},
}

var defaultIgnoredGlobs = []string{
	"*.tmp",
	"*.swp",
	"*.swo",
	"*~",
	".ds_store",
	"thumbs.db",
	"desktop.ini",
	"*.part",
	"*.crdownload",
	"*.iso",
	"*.img",
	"*.qcow2",
	"*.vdi",
	"*.vmdk",
	"*.ova",
	"*.pkg.tar.zst",
	"*.deb",
	"*.appimage",
	"*.drivesync.part",
}

var largeMediaAllowedGlobs = []string{
	"*.iso",
	"*.img",
	"*.chd",
	"*.cso",
	"*.rvz",
	"*.wbfs",
	"*.bin",
	"*.cue",
	"*.7z",
	"*.zip",
}

// ShouldIgnore verifica se um caminho relativo (com '/') deve ser ignorado pela sincronização padrão.
func ShouldIgnore(relPath string) bool {
	return ShouldIgnoreForFolder(relPath, false)
}

// ShouldIgnoreWithMatcher combina as regras padrão da pasta com as regras personalizadas de .drivesyncignore.
func ShouldIgnoreWithMatcher(relPath string, allowLargeMedia bool, custom *IgnoreMatcher) bool {
	if ShouldIgnoreForFolder(relPath, allowLargeMedia) {
		return true
	}
	if custom != nil {
		return custom.Match(relPath)
	}
	return false
}

type ignoreRule struct {
	negate   bool
	dirOnly  bool
	anchored bool
	segments []string
}

// IgnoreMatcher avalia padrões estilo .gitignore definidos em .drivesyncignore.
type IgnoreMatcher struct {
	rules  []ignoreRule
	hasNeg bool
}

// LoadFolderIgnoreRules lê e interpreta <rootDir>/.drivesyncignore (retorna nil se inexistente).
func LoadFolderIgnoreRules(rootDir string) *IgnoreMatcher {
	if strings.TrimSpace(rootDir) == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(rootDir, IgnoreFileName))
	if err != nil || len(raw) == 0 {
		return nil
	}
	if len(raw) > maxIgnoreFileSize {
		raw = raw[:maxIgnoreFileSize]
	}
	m := ParseIgnoreRules(string(raw))
	if len(m.rules) == 0 {
		return nil
	}
	return m
}

// ParseIgnoreRules interpreta o conteúdo textual de um .drivesyncignore.
func ParseIgnoreRules(raw string) *IgnoreMatcher {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	rules := make([]ignoreRule, 0, len(lines))
	hasNeg := false
	for _, line := range lines {
		pat := strings.TrimSpace(line)
		if pat == "" || strings.HasPrefix(pat, "#") {
			continue
		}
		negate := false
		if strings.HasPrefix(pat, "!") {
			negate = true
			pat = strings.TrimSpace(strings.TrimPrefix(pat, "!"))
			if pat == "" {
				continue
			}
		}
		pat = strings.ReplaceAll(pat, `\`, "/")
		pat = strings.TrimPrefix(pat, "./")
		dirOnly := strings.HasSuffix(pat, "/")
		pat = strings.TrimRight(pat, "/")
		anchored := strings.HasPrefix(pat, "/")
		pat = strings.TrimLeft(pat, "/")
		if pat == "" {
			continue
		}
		segs := strings.Split(pat, "/")
		cleanSegs := make([]string, 0, len(segs))
		for _, s := range segs {
			if s != "" && s != "." {
				cleanSegs = append(cleanSegs, strings.ToLower(s))
			}
		}
		if len(cleanSegs) == 0 {
			continue
		}
		if len(cleanSegs) > 1 {
			anchored = true
		}
		if negate {
			hasNeg = true
		}
		rules = append(rules, ignoreRule{
			negate:   negate,
			dirOnly:  dirOnly,
			anchored: anchored,
			segments: cleanSegs,
		})
	}
	return &IgnoreMatcher{rules: rules, hasNeg: hasNeg}
}

// HasNegations indica se existem regras de exceção (!) que exigem percorrer subpastas ignoradas.
func (m *IgnoreMatcher) HasNegations() bool {
	return m != nil && m.hasNeg
}

// Match retorna true se o caminho relativo deve ser ignorado pelo .drivesyncignore.
func (m *IgnoreMatcher) Match(relPath string) bool {
	if m == nil || len(m.rules) == 0 {
		return false
	}
	slash := filepath.ToSlash(strings.TrimSpace(relPath))
	slash = strings.TrimPrefix(slash, "./")
	slash = strings.Trim(slash, "/")
	if slash == "" || slash == "." {
		return false
	}
	partsRaw := strings.Split(slash, "/")
	parts := make([]string, 0, len(partsRaw))
	for _, p := range partsRaw {
		if p != "" && p != "." {
			parts = append(parts, strings.ToLower(p))
		}
	}
	if len(parts) == 0 {
		return false
	}

	ignored := false
	for _, r := range m.rules {
		if matchIgnoreRule(r, parts) {
			ignored = !r.negate
		}
	}
	return ignored
}

func matchIgnoreRule(r ignoreRule, parts []string) bool {
	if !r.anchored && len(r.segments) == 1 {
		seg := r.segments[0]
		for _, p := range parts {
			if matched, err := path.Match(seg, p); err == nil && matched {
				return true
			}
		}
		return false
	}
	if r.dirOnly {
		for k := 1; k <= len(parts); k++ {
			if matchIgnoreSegments(r.segments, parts[:k]) {
				return true
			}
		}
		return false
	}
	return matchIgnoreSegments(r.segments, parts)
}

func matchIgnoreSegments(pat, pathParts []string) bool {
	if len(pat) == 0 {
		return len(pathParts) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(pathParts); i++ {
			if matchIgnoreSegments(pat[1:], pathParts[i:]) {
				return true
			}
		}
		return false
	}
	if len(pathParts) == 0 {
		return false
	}
	matched, err := path.Match(pat[0], pathParts[0])
	if err != nil || !matched {
		return false
	}
	return matchIgnoreSegments(pat[1:], pathParts[1:])
}

// ShouldIgnoreForFolder verifica se um caminho relativo deve ser ignorado respeitando o modo da pasta.
// Quando allowLargeMedia=true, permite extensões de imagens/arquivos de biblioteca grande (*.iso, *.img,
// *.chd, *.cso, *.rvz, *.wbfs, *.bin, *.cue, *.7z, *.zip), mas continua ignorando diretórios de sistema/build
// (node_modules, .git, .drivesync, etc.) e arquivos temporários (*.tmp, *.part, *.drivesync.part, etc.).
func ShouldIgnoreForFolder(relPath string, allowLargeMedia bool) bool {
	slash := filepath.ToSlash(strings.TrimSpace(relPath))
	slash = strings.TrimPrefix(slash, "./")
	slash = strings.TrimPrefix(slash, "/")
	if slash == "" || slash == "." {
		return false
	}

	parts := strings.Split(slash, "/")
	for _, segment := range parts {
		lower := strings.ToLower(segment)
		if _, ok := defaultIgnoredDirs[lower]; ok {
			return true
		}
		if strings.HasPrefix(lower, ".trash-") {
			return true
		}
	}

	base := strings.ToLower(parts[len(parts)-1])
	if allowLargeMedia {
		for _, g := range largeMediaAllowedGlobs {
			if matched, err := path.Match(g, base); err == nil && matched {
				return false
			}
		}
	}

	for _, g := range defaultIgnoredGlobs {
		if matched, err := path.Match(g, base); err == nil && matched {
			return true
		}
	}
	return false
}

// IsSafeRemoteSegment valida um nome individual de arquivo/pasta vindo do Google Drive
// para impedir path traversal (ex.: "..", "/", "\", byte nulo).
func IsSafeRemoteSegment(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`+"\x00") {
		return false
	}
	return true
}

var windowsReservedNames = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

// ValidateCrossPlatformSegment valida um segmento de nome para compatibilidade segura
// entre Linux, Windows (NTFS) e macOS (APFS), rejeitando caracteres proibidos e nomes reservados.
func ValidateCrossPlatformSegment(name string) error {
	if !IsSafeRemoteSegment(name) {
		return fmt.Errorf("segmento inseguro: %q", name)
	}
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune(`<>:"|?*`, r) {
			return fmt.Errorf("caractere inválido para Windows no segmento %q", name)
		}
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return fmt.Errorf("segmento não pode terminar com ponto ou espaço: %q", name)
	}
	stem := name
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	if _, reserved := windowsReservedNames[strings.ToUpper(stem)]; reserved {
		return fmt.Errorf("nome reservado do Windows: %q", name)
	}
	return nil
}

// IsSafeRelativePath valida um caminho relativo com '/' garantindo que não escapa da pasta raiz.
func IsSafeRelativePath(rel string) bool {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) || strings.ContainsRune(rel, '\x00') {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if !IsSafeRemoteSegment(seg) {
			return false
		}
	}
	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return false
	}
	return true
}
