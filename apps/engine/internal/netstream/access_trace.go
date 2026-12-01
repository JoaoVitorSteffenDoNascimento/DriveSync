package netstream

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	accessTraceWindow   = 120 * time.Second
	accessTraceMaxFiles = 250
)

type gameAccessTraceFile struct {
	FolderID  string   `json:"folderId"`
	GameDir   string   `json:"gameDir"`
	UpdatedAt string   `json:"updatedAt"`
	Files     []string `json:"files"` // caminhos relativos a partir de GameDir na ordem exata de boot/loading
}

type activeGameTrace struct {
	folderID    string
	gameDir     string // ex.: "Biblioteca/PC/Hollow Knight Silksong"
	prefix      string // ex.: "Biblioteca/PC/Hollow Knight Silksong/"
	tracePath   string
	expiresAt   time.Time
	seen        map[string]bool
	files       []string
	dirty       bool
	lastFlushed time.Time
}

type accessTraceManager struct {
	mu        sync.Mutex
	persistMu sync.Mutex
	baseDir   string
	active    *activeGameTrace
}

func newAccessTraceManager(dataDir string) *accessTraceManager {
	return &accessTraceManager{
		baseDir: filepath.Join(dataDir, "cloud-traces"),
	}
}

func (m *accessTraceManager) tracePathFor(folderID, gameDir string) string {
	cleanDir := strings.Trim(path.Clean("/"+filepath.ToSlash(gameDir)), "/")
	sum := sha256.Sum256([]byte(folderID + "|" + cleanDir))
	return filepath.Join(m.baseDir, hex.EncodeToString(sum[:8])+".json")
}

// StartSession inicia a gravação passiva dos arquivos lidos nos primeiros 120s de um jogo 100% nuvem.
func (m *accessTraceManager) StartSession(folderID, gameDir string) {
	if m == nil || folderID == "" || gameDir == "" {
		return
	}
	cleanDir := strings.Trim(path.Clean("/"+filepath.ToSlash(gameDir)), "/")
	if cleanDir == "" || cleanDir == "." {
		return
	}
	tp := m.tracePathFor(folderID, cleanDir)

	m.mu.Lock()
	// Salva eventual trace anterior sujo antes de iniciar nova sessão
	if m.active != nil && m.active.dirty {
		prev := m.snapshotLocked(m.active)
		prevPath := m.active.tracePath
		go m.persistGameTrace(prevPath, prev)
	}
	m.active = &activeGameTrace{
		folderID:    folderID,
		gameDir:     cleanDir,
		prefix:      cleanDir + "/",
		tracePath:   tp,
		expiresAt:   time.Now().Add(accessTraceWindow),
		seen:        make(map[string]bool, 64),
		files:       make([]string, 0, 64),
		lastFlushed: time.Now(),
	}
	m.mu.Unlock()
}

// RecordAccess registra um arquivo servido via /dav/ durante a janela de boot/loading do jogo ativo.
func (m *accessTraceManager) RecordAccess(folderID, cleanRelPath string) {
	if m == nil || folderID == "" || cleanRelPath == "" {
		return
	}
	now := time.Now()

	m.mu.Lock()
	act := m.active
	if act == nil || act.folderID != folderID {
		m.mu.Unlock()
		return
	}
	if now.After(act.expiresAt) || len(act.files) >= accessTraceMaxFiles {
		if act.dirty {
			act.dirty = false
			snap := m.snapshotLocked(act)
			tp := act.tracePath
			m.active = nil
			m.mu.Unlock()
			go m.persistGameTrace(tp, snap)
			return
		}
		m.active = nil
		m.mu.Unlock()
		return
	}
	if !strings.HasPrefix(cleanRelPath, act.prefix) {
		m.mu.Unlock()
		return
	}
	subRel := strings.TrimPrefix(cleanRelPath, act.prefix)
	if subRel == "" || strings.HasSuffix(strings.ToLower(subRel), ".exe") || act.seen[subRel] {
		m.mu.Unlock()
		return
	}
	act.seen[subRel] = true
	act.files = append(act.files, subRel)
	act.dirty = true

	shouldFlush := len(act.files) == 15 || len(act.files) == 50 || now.Sub(act.lastFlushed) >= 12*time.Second
	if shouldFlush {
		act.dirty = false
		act.lastFlushed = now
		snap := m.snapshotLocked(act)
		tp := act.tracePath
		m.mu.Unlock()
		go m.persistGameTrace(tp, snap)
		return
	}
	m.mu.Unlock()
}

// Flush força a persistência imediata do trace ativo (útil em shutdown e testes).
func (m *accessTraceManager) Flush() {
	if m == nil {
		return
	}
	m.mu.Lock()
	act := m.active
	if act == nil || !act.dirty {
		m.mu.Unlock()
		return
	}
	act.dirty = false
	snap := m.snapshotLocked(act)
	tp := act.tracePath
	m.mu.Unlock()
	m.persistGameTrace(tp, snap)
}

func (m *accessTraceManager) snapshotLocked(act *activeGameTrace) gameAccessTraceFile {
	cp := make([]string, len(act.files))
	copy(cp, act.files)
	return gameAccessTraceFile{
		FolderID:  act.folderID,
		GameDir:   act.gameDir,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		Files:     cp,
	}
}

// persistGameTrace serializa gravações e faz merge com traces anteriores para que uma
// sessão curta (ex.: abrir só o menu) nunca apague o aprendizado completo de uma sessão longa.
func (m *accessTraceManager) persistGameTrace(tracePath string, data gameAccessTraceFile) {
	if tracePath == "" || len(data.Files) == 0 {
		return
	}
	m.persistMu.Lock()
	defer m.persistMu.Unlock()

	if prevRaw, err := os.ReadFile(tracePath); err == nil {
		var prev gameAccessTraceFile
		if json.Unmarshal(prevRaw, &prev) == nil && len(prev.Files) > 0 {
			seen := make(map[string]struct{}, len(data.Files)+len(prev.Files))
			merged := make([]string, 0, accessTraceMaxFiles)
			for _, f := range data.Files {
				if _, ok := seen[f]; !ok && len(merged) < accessTraceMaxFiles {
					seen[f] = struct{}{}
					merged = append(merged, f)
				}
			}
			for _, f := range prev.Files {
				if _, ok := seen[f]; !ok && len(merged) < accessTraceMaxFiles {
					seen[f] = struct{}{}
					merged = append(merged, f)
				}
			}
			data.Files = merged
		}
	}

	if err := os.MkdirAll(filepath.Dir(tracePath), 0o700); err != nil {
		return
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	tmp := tracePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, tracePath)
}

// LoadLearnedFiles retorna a lista ordenada de caminhos relativos aprendidos nas sessões anteriores do jogo.
func (m *accessTraceManager) LoadLearnedFiles(folderID, gameDir string) []string {
	if m == nil || folderID == "" || gameDir == "" {
		return nil
	}
	raw, err := os.ReadFile(m.tracePathFor(folderID, gameDir))
	if err != nil {
		return nil
	}
	var tf gameAccessTraceFile
	if err := json.Unmarshal(raw, &tf); err != nil {
		return nil
	}
	return tf.Files
}
