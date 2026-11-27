package config

import (
	"path"
	"path/filepath"
	"strings"
)

var defaultIgnoredDirs = map[string]struct{}{
	"node_modules":        {},
	".git":                {},
	"venv":                {},
	".venv":               {},
	"__pycache__":         {},
	".pytest_cache":       {},
	".mypy_cache":         {},
	".ruff_cache":         {},
	"dist":                {},
	"build":               {},
	"target":              {},
	".next":               {},
	".nuxt":               {},
	".turbo":              {},
	".parcel-cache":       {},
	".image-build":        {},
	".addon-cache":        {},
	"cache":               {},
	"code cache":          {},
	"gpucache":            {},
	"cacheddata":          {},
	"cachedextensionvsixs": {},
	"service worker":               {},
	ControlDirName:                 {},
	".drivesync-quarentena":        {},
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
