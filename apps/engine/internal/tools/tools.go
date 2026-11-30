package tools

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
	"github.com/brendha/drivesync/engine/internal/services"
)

const (
	kvTagsPins     = "drivesync_tags_pins"
	ignoreFileName = ".drivesyncignore"
)

var md5BufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 32*1024)
		return &b
	},
}

func computeFileMD5(absPath string) (string, error) {
	fh, err := os.Open(absPath)
	if err != nil {
		return "", err
	}
	defer fh.Close()
	h := md5.New()
	bp := md5BufPool.Get().(*[]byte)
	defer md5BufPool.Put(bp)
	if _, err := io.CopyBuffer(h, fh, *bp); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func classifyStorageCategory(ext string) string {
	switch strings.ToLower(ext) {
	case ".iso", ".chd", ".cso", ".bin", ".cue", ".rvz", ".wbfs", ".gcm", ".gcz", ".nsp", ".xci", ".pbp", ".rom":
		return "Jogos/ISOs"
	case ".mp4", ".mkv", ".avi", ".mov", ".webm", ".wmv", ".m4v", ".m2ts":
		return "Vídeos"
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".svg", ".heic", ".avif", ".raw", ".psd":
		return "Imagens"
	case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".odt", ".ods", ".txt", ".md", ".csv", ".epub":
		return "Documentos"
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".c", ".cpp", ".h", ".java", ".kt", ".cs", ".rb", ".php", ".html", ".css", ".scss", ".json", ".yaml", ".yml", ".toml", ".sql", ".sh":
		return "Código"
	case ".mp3", ".flac", ".wav", ".ogg", ".aac", ".m4a", ".opus":
		return "Áudio"
	case ".zip", ".7z", ".rar", ".tar", ".gz", ".bz2", ".xz", ".zst":
		return "Compactados"
	default:
		return "Outros"
	}
}

func shouldSkipWalkDir(name string) bool {
	return name == config.ControlDirName || name == config.QuarantineDirName || name == ".git" || name == "node_modules"
}

// SearchFiles executa busca global por nome/caminho, extensão e tamanho mínimo em todas as pastas conectadas (local + synced_files).
func SearchFiles(store *db.Store, query, ext string, minSize int64) ([]config.SearchResultItem, error) {
	folders, err := store.ListFolders()
	if err != nil {
		return nil, err
	}
	qLower := strings.ToLower(strings.TrimSpace(query))
	extNorm := strings.ToLower(strings.TrimSpace(ext))
	if extNorm != "" && !strings.HasPrefix(extNorm, ".") {
		extNorm = "." + extNorm
	}

	const maxResults = 500
	var out []config.SearchResultItem

	for _, folder := range folders {
		syncedMap, _ := store.GetSyncedFiles(folder.ID)
		seenRel := make(map[string]struct{})

		_ = filepath.WalkDir(folder.LocalPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || p == folder.LocalPath {
				return nil
			}
			if d.IsDir() {
				if shouldSkipWalkDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(d.Name(), ".drivesync.part") || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			info, iErr := d.Info()
			if iErr != nil || !info.Mode().IsRegular() {
				return nil
			}
			rel, rErr := filepath.Rel(folder.LocalPath, p)
			if rErr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			seenRel[relSlash] = struct{}{}

			fileExt := strings.ToLower(filepath.Ext(d.Name()))
			if extNorm != "" && fileExt != extNorm {
				return nil
			}
			if minSize > 0 && info.Size() < minSize {
				return nil
			}
			if qLower != "" && !strings.Contains(strings.ToLower(relSlash), qLower) && !strings.Contains(strings.ToLower(d.Name()), qLower) {
				return nil
			}

			src := "local"
			remoteID := ""
			author := ""
			if rec, ok := syncedMap[relSlash]; ok && !rec.DeletedOnRemote {
				src = "both"
				remoteID = rec.RemoteFileID
				author = rec.AuthorEmail
			}
			out = append(out, config.SearchResultItem{
				FolderID:     folder.ID,
				FolderName:   folder.Name,
				Name:         d.Name(),
				RelativePath: relSlash,
				LocalPath:    p,
				Extension:    fileExt,
				SizeBytes:    info.Size(),
				ModifiedAt:   info.ModTime().Format(time.RFC3339),
				Source:       src,
				RemoteFileID: remoteID,
				AuthorEmail:  author,
			})
			return nil
		})

		// Inclui arquivos presentes apenas em synced_files (ex.: remotos não baixados)
		for relSlash, rec := range syncedMap {
			if _, already := seenRel[relSlash]; already || rec.DeletedOnRemote {
				continue
			}
			name := path.Base(relSlash)
			fileExt := strings.ToLower(filepath.Ext(name))
			if extNorm != "" && fileExt != extNorm {
				continue
			}
			if minSize > 0 && rec.LocalSize < minSize {
				continue
			}
			if qLower != "" && !strings.Contains(strings.ToLower(relSlash), qLower) && !strings.Contains(strings.ToLower(name), qLower) {
				continue
			}
			out = append(out, config.SearchResultItem{
				FolderID:     folder.ID,
				FolderName:   folder.Name,
				Name:         name,
				RelativePath: relSlash,
				Extension:    fileExt,
				SizeBytes:    rec.LocalSize,
				ModifiedAt:   rec.RemoteModTime,
				Source:       "synced",
				RemoteFileID: rec.RemoteFileID,
				AuthorEmail:  rec.AuthorEmail,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if qLower != "" {
			iExact := strings.HasPrefix(strings.ToLower(out[i].Name), qLower)
			jExact := strings.HasPrefix(strings.ToLower(out[j].Name), qLower)
			if iExact != jExact {
				return iExact
			}
		}
		return out[i].SizeBytes > out[j].SizeBytes
	})
	if len(out) > maxResults {
		out = out[:maxResults]
	}
	if out == nil {
		out = []config.SearchResultItem{}
	}
	return out, nil
}

// FindDuplicates agrupa arquivos idênticos por tamanho + MD5 entre todas as pastas conectadas.
func FindDuplicates(store *db.Store) ([]config.DuplicateGroup, int64, error) {
	folders, err := store.ListFolders()
	if err != nil {
		return nil, 0, err
	}

	type candidate struct {
		folderID   string
		folderName string
		relPath    string
		localPath  string
		size       int64
		mtimeNs    int64
		modISO     string
		cachedMD5  string
	}
	bySize := make(map[int64][]candidate)

	for _, folder := range folders {
		syncedMap, _ := store.GetSyncedFiles(folder.ID)
		_ = filepath.WalkDir(folder.LocalPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || p == folder.LocalPath {
				return nil
			}
			if d.IsDir() {
				if shouldSkipWalkDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(d.Name(), ".drivesync.part") || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			info, iErr := d.Info()
			if iErr != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return nil
			}
			rel, rErr := filepath.Rel(folder.LocalPath, p)
			if rErr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			cached := ""
			if rec, ok := syncedMap[relSlash]; ok && rec.LocalSize == info.Size() && rec.LocalMtimeNs == info.ModTime().UnixNano() && rec.LocalMD5 != "" {
				cached = strings.ToLower(rec.LocalMD5)
			}
			bySize[info.Size()] = append(bySize[info.Size()], candidate{
				folderID:   folder.ID,
				folderName: folder.Name,
				relPath:    relSlash,
				localPath:  p,
				size:       info.Size(),
				mtimeNs:    info.ModTime().UnixNano(),
				modISO:     info.ModTime().Format(time.RFC3339),
				cachedMD5:  cached,
			})
			return nil
		})
	}

	var groups []config.DuplicateGroup
	var totalReclaimable int64

	for size, cands := range bySize {
		if len(cands) < 2 {
			continue
		}
		byHash := make(map[string][]config.DuplicateFileEntry)
		for _, c := range cands {
			hash := c.cachedMD5
			if hash == "" {
				var hErr error
				hash, hErr = computeFileMD5(c.localPath)
				if hErr != nil {
					continue
				}
			}
			byHash[hash] = append(byHash[hash], config.DuplicateFileEntry{
				FolderID:     c.folderID,
				FolderName:   c.folderName,
				RelativePath: c.relPath,
				LocalPath:    c.localPath,
				ModifiedAt:   c.modISO,
			})
		}
		for hash, files := range byHash {
			if len(files) < 2 {
				continue
			}
			reclaim := size * int64(len(files)-1)
			totalReclaimable += reclaim
			groups = append(groups, config.DuplicateGroup{
				MD5:              hash,
				SizeBytes:        size,
				Count:            len(files),
				ReclaimableBytes: reclaim,
				Files:            files,
			})
		}
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].ReclaimableBytes > groups[j].ReclaimableBytes
	})
	if groups == nil {
		groups = []config.DuplicateGroup{}
	}
	return groups, totalReclaimable, nil
}

// AnalyzeStorage calcula uso de disco por pasta, por categoria de mídia e lista o Top 20 maiores arquivos.
func AnalyzeStorage(store *db.Store) (config.StorageAnalysis, error) {
	folders, err := store.ListFolders()
	if err != nil {
		return config.StorageAnalysis{}, err
	}

	res := config.StorageAnalysis{
		ByFolder:     make([]config.StorageFolderStat, 0, len(folders)),
		ByCategory:   []config.StorageCategoryStat{},
		LargestFiles: []config.StorageLargeFile{},
	}
	catMap := make(map[string]*config.StorageCategoryStat)
	var allFiles []config.StorageLargeFile

	for _, folder := range folders {
		fStat := config.StorageFolderStat{
			FolderID:   folder.ID,
			FolderName: folder.Name,
			LocalPath:  folder.LocalPath,
		}
		_ = filepath.WalkDir(folder.LocalPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || p == folder.LocalPath {
				return nil
			}
			if d.IsDir() {
				if shouldSkipWalkDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(d.Name(), ".drivesync.part") || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			info, iErr := d.Info()
			if iErr != nil || !info.Mode().IsRegular() {
				return nil
			}
			rel, rErr := filepath.Rel(folder.LocalPath, p)
			if rErr != nil {
				return nil
			}
			sz := info.Size()
			cat := classifyStorageCategory(filepath.Ext(d.Name()))

			fStat.FileCount++
			fStat.TotalBytes += sz
			res.TotalFiles++
			res.TotalBytes += sz

			cs, ok := catMap[cat]
			if !ok {
				cs = &config.StorageCategoryStat{Category: cat}
				catMap[cat] = cs
			}
			cs.FileCount++
			cs.TotalBytes += sz

			allFiles = append(allFiles, config.StorageLargeFile{
				FolderID:     folder.ID,
				FolderName:   folder.Name,
				RelativePath: filepath.ToSlash(rel),
				LocalPath:    p,
				Category:     cat,
				SizeBytes:    sz,
				ModifiedAt:   info.ModTime().Format(time.RFC3339),
			})
			return nil
		})
		res.ByFolder = append(res.ByFolder, fStat)
	}

	for _, cs := range catMap {
		res.ByCategory = append(res.ByCategory, *cs)
	}
	sort.Slice(res.ByFolder, func(i, j int) bool { return res.ByFolder[i].TotalBytes > res.ByFolder[j].TotalBytes })
	sort.Slice(res.ByCategory, func(i, j int) bool { return res.ByCategory[i].TotalBytes > res.ByCategory[j].TotalBytes })
	sort.Slice(allFiles, func(i, j int) bool { return allFiles[i].SizeBytes > allFiles[j].SizeBytes })
	if len(allFiles) > 20 {
		allFiles = allFiles[:20]
	}
	res.LargestFiles = allFiles
	return res, nil
}

// --- Quarentena (.DriveSync-Quarentena) ---

func resolveStrictSubpath(baseDir, relSlash string) (string, error) {
	if !config.IsSafeRelativePath(relSlash) {
		return "", errors.New("caminho relativo inválido ou bloqueado por segurança")
	}
	baseAbs, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(filepath.Join(baseAbs, filepath.FromSlash(relSlash)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(baseAbs, targetAbs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("tentativa de acesso fora do diretório permitido (path traversal bloqueado)")
	}
	return targetAbs, nil
}

func extractOriginalFromQuarantineRel(qRel string) string {
	parts := strings.SplitN(qRel, "/", 2)
	if len(parts) == 2 && len(parts[0]) == 10 && parts[0][4] == '-' && parts[0][7] == '-' {
		return parts[1]
	}
	return qRel
}

func ListQuarantine(store *db.Store) ([]config.QuarantineItem, error) {
	folders, err := store.ListFolders()
	if err != nil {
		return nil, err
	}
	var out []config.QuarantineItem
	for _, folder := range folders {
		qRoot := filepath.Join(folder.LocalPath, config.QuarantineDirName)
		if st, err := os.Stat(qRoot); err != nil || !st.IsDir() {
			continue
		}
		_ = filepath.WalkDir(qRoot, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			info, iErr := d.Info()
			if iErr != nil || !info.Mode().IsRegular() {
				return nil
			}
			rel, rErr := filepath.Rel(qRoot, p)
			if rErr != nil {
				return nil
			}
			qRel := filepath.ToSlash(rel)
			origRel := extractOriginalFromQuarantineRel(qRel)
			out = append(out, config.QuarantineItem{
				ID:                folder.ID + ":" + qRel,
				FolderID:          folder.ID,
				FolderName:        folder.Name,
				OriginalRelPath:   origRel,
				QuarantineRelPath: qRel,
				FileName:          d.Name(),
				SizeBytes:         info.Size(),
				QuarantinedAt:     info.ModTime().Format(time.RFC3339),
			})
			return nil
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].QuarantinedAt > out[j].QuarantinedAt
	})
	if out == nil {
		out = []config.QuarantineItem{}
	}
	return out, nil
}

func RestoreQuarantine(store *db.Store, folderID, quarantineRelPath string) (string, error) {
	folder, err := store.GetFolder(folderID)
	if err != nil {
		return "", errors.New("pasta não encontrada")
	}
	qRoot := filepath.Join(folder.LocalPath, config.QuarantineDirName)
	srcAbs, err := resolveStrictSubpath(qRoot, filepath.ToSlash(strings.TrimSpace(quarantineRelPath)))
	if err != nil {
		return "", err
	}
	st, err := os.Stat(srcAbs)
	if err != nil || st.IsDir() {
		return "", errors.New("arquivo não encontrado na quarentena")
	}

	origRel := extractOriginalFromQuarantineRel(filepath.ToSlash(strings.TrimSpace(quarantineRelPath)))
	dstAbs, err := resolveStrictSubpath(folder.LocalPath, origRel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return "", err
	}
	// Evita sobrescrever arquivo atual se já existir outro no destino
	if _, statErr := os.Stat(dstAbs); statErr == nil {
		ext := filepath.Ext(dstAbs)
		base := strings.TrimSuffix(dstAbs, ext)
		dstAbs = fmt.Sprintf("%s.restaurado-%s%s", base, time.Now().Format("20060102-150405"), ext)
	}
	if err := os.Rename(srcAbs, dstAbs); err != nil {
		return "", err
	}
	restoredRel, _ := filepath.Rel(folder.LocalPath, dstAbs)
	return filepath.ToSlash(restoredRel), nil
}

func PurgeQuarantine(store *db.Store, folderID, quarantineRelPath string) (int, int64, error) {
	if folderID != "" && strings.TrimSpace(quarantineRelPath) != "" {
		folder, err := store.GetFolder(folderID)
		if err != nil {
			return 0, 0, errors.New("pasta não encontrada")
		}
		qRoot := filepath.Join(folder.LocalPath, config.QuarantineDirName)
		targetAbs, err := resolveStrictSubpath(qRoot, filepath.ToSlash(strings.TrimSpace(quarantineRelPath)))
		if err != nil {
			return 0, 0, err
		}
		info, err := os.Stat(targetAbs)
		if err != nil {
			return 0, 0, err
		}
		if err := os.Remove(targetAbs); err != nil {
			return 0, 0, err
		}
		return 1, info.Size(), nil
	}

	var targets []config.SyncFolderConfig
	if folderID != "" {
		f, err := store.GetFolder(folderID)
		if err != nil {
			return 0, 0, errors.New("pasta não encontrada")
		}
		targets = []config.SyncFolderConfig{f}
	} else {
		var err error
		targets, err = store.ListFolders()
		if err != nil {
			return 0, 0, err
		}
	}

	removed := 0
	var freed int64
	for _, f := range targets {
		qRoot := filepath.Join(f.LocalPath, config.QuarantineDirName)
		if st, err := os.Stat(qRoot); err != nil || !st.IsDir() {
			continue
		}
		_ = filepath.WalkDir(qRoot, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if info, iErr := d.Info(); iErr == nil {
				freed += info.Size()
				removed++
			}
			return nil
		})
		_ = os.RemoveAll(qRoot)
	}
	return removed, freed, nil
}

// --- .drivesyncignore por pasta ---

func GetIgnoreRules(store *db.Store, folderID string) (string, error) {
	folder, err := store.GetFolder(folderID)
	if err != nil {
		return "", errors.New("pasta não encontrada")
	}
	p := filepath.Join(folder.LocalPath, ignoreFileName)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(raw), nil
}

func SaveIgnoreRules(store *db.Store, folderID, content string) error {
	folder, err := store.GetFolder(folderID)
	if err != nil {
		return errors.New("pasta não encontrada")
	}
	if len(content) > 128*1024 {
		return errors.New("arquivo .drivesyncignore excede o limite de 128 KiB")
	}
	if strings.ContainsRune(content, '\x00') {
		return errors.New("conteúdo inválido em .drivesyncignore")
	}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	p := filepath.Join(folder.LocalPath, ignoreFileName)
	return os.WriteFile(p, []byte(normalized), 0o644)
}

// --- Verificação de Integridade MD5 ---

func VerifyFolderIntegrity(store *db.Store, folderID string) (config.FolderVerifyResult, error) {
	folder, err := store.GetFolder(folderID)
	if err != nil {
		return config.FolderVerifyResult{}, errors.New("pasta não encontrada")
	}
	syncedMap, err := store.GetSyncedFiles(folder.ID)
	if err != nil {
		return config.FolderVerifyResult{}, err
	}

	res := config.FolderVerifyResult{
		FolderID:   folder.ID,
		FolderName: folder.Name,
		Issues:     []config.FolderVerifyFileIssue{},
		VerifiedAt: time.Now().Format(time.RFC3339),
	}

	checkedPaths := make(map[string]struct{}, len(syncedMap))
	for relSlash, rec := range syncedMap {
		if rec.DeletedOnRemote || rec.IgnoredLocalDelete {
			continue
		}
		checkedPaths[relSlash] = struct{}{}
		res.CheckedCount++

		absPath, pErr := resolveStrictSubpath(folder.LocalPath, relSlash)
		if pErr != nil {
			res.CorruptedCount++
			res.Issues = append(res.Issues, config.FolderVerifyFileIssue{
				RelativePath: relSlash,
				Status:       "corrupted",
				Detail:       pErr.Error(),
			})
			continue
		}
		info, sErr := os.Stat(absPath)
		if sErr != nil {
			res.MissingCount++
			res.Issues = append(res.Issues, config.FolderVerifyFileIssue{
				RelativePath: relSlash,
				Status:       "missing",
				ExpectedMD5:  config.FirstNonEmpty(rec.LocalMD5, rec.RemoteMD5),
				Detail:       "arquivo registrado no índice não existe no disco local",
			})
			continue
		}
		actualMD5, hErr := computeFileMD5(absPath)
		if hErr != nil {
			res.CorruptedCount++
			res.Issues = append(res.Issues, config.FolderVerifyFileIssue{
				RelativePath: relSlash,
				Status:       "corrupted",
				Detail:       "erro ao ler arquivo para MD5: " + hErr.Error(),
			})
			continue
		}
		expectedMD5 := strings.ToLower(config.FirstNonEmpty(rec.LocalMD5, rec.RemoteMD5))
		if expectedMD5 == "" || strings.EqualFold(actualMD5, expectedMD5) {
			res.OKCount++
			continue
		}

		// Se tamanho e mtime são idênticos ao registrado mas o hash diverge -> possível corrupção silenciosa!
		if rec.LocalSize == info.Size() && rec.LocalMtimeNs == info.ModTime().UnixNano() {
			res.CorruptedCount++
			res.Issues = append(res.Issues, config.FolderVerifyFileIssue{
				RelativePath: relSlash,
				Status:       "corrupted",
				ExpectedMD5:  expectedMD5,
				ActualMD5:    actualMD5,
				Detail:       "MD5 divergente mesmo com tamanho e data inalterados (possível corrupção)",
			})
		} else {
			res.ModifiedCount++
			res.Issues = append(res.Issues, config.FolderVerifyFileIssue{
				RelativePath: relSlash,
				Status:       "modified",
				ExpectedMD5:  expectedMD5,
				ActualMD5:    actualMD5,
				Detail:       "arquivo modificado localmente desde a última sincronização",
			})
		}
	}

	// Detecta arquivos locais ainda não rastreados em synced_files
	_ = filepath.WalkDir(folder.LocalPath, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || p == folder.LocalPath {
			return nil
		}
		rel, rErr := filepath.Rel(folder.LocalPath, p)
		if rErr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if config.ShouldIgnore(relSlash) || d.Name() == ignoreFileName {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if _, tracked := checkedPaths[relSlash]; !tracked {
			res.UntrackedCount++
		}
		return nil
	})

	sort.Slice(res.Issues, func(i, j int) bool {
		return res.Issues[i].RelativePath < res.Issues[j].RelativePath
	})
	return res, nil
}

// --- Tags & Pins ---

func ListTags(store *db.Store, folderID string) ([]config.TagPinItem, error) {
	raw, ok, err := store.GetKV(kvTagsPins)
	if err != nil || !ok {
		return []config.TagPinItem{}, err
	}
	var all []config.TagPinItem
	if err := json.Unmarshal(raw, &all); err != nil {
		return []config.TagPinItem{}, err
	}
	if folderID == "" {
		if all == nil {
			all = []config.TagPinItem{}
		}
		return all, nil
	}
	filtered := make([]config.TagPinItem, 0, len(all))
	for _, it := range all {
		if it.FolderID == folderID {
			filtered = append(filtered, it)
		}
	}
	return filtered, nil
}

func UpsertTag(store *db.Store, item config.TagPinItem) (config.TagPinItem, error) {
	item.FolderID = strings.TrimSpace(item.FolderID)
	item.RelativePath = filepath.ToSlash(strings.TrimSpace(item.RelativePath))
	item.Tag = strings.TrimSpace(item.Tag)
	if item.FolderID == "" {
		return config.TagPinItem{}, errors.New("folderId é obrigatório")
	}
	if item.Tag == "" && !item.Pinned {
		return config.TagPinItem{}, errors.New("informe uma tag ou marque pinned=true")
	}

	all, err := ListTags(store, "")
	if err != nil {
		return config.TagPinItem{}, err
	}
	item.UpdatedAt = time.Now().Format(time.RFC3339)

	updated := false
	for i, ex := range all {
		if (item.ID != "" && ex.ID == item.ID) ||
			(item.ID == "" && ex.FolderID == item.FolderID && ex.RelativePath == item.RelativePath && strings.EqualFold(ex.Tag, item.Tag)) {
			item.ID = ex.ID
			all[i] = item
			updated = true
			break
		}
	}
	if !updated {
		if item.ID == "" {
			item.ID = config.NewID()
		}
		all = append(all, item)
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return config.TagPinItem{}, err
	}
	if err := store.SetKV(kvTagsPins, raw); err != nil {
		return config.TagPinItem{}, err
	}
	return item, nil
}

func DeleteTag(store *db.Store, id string) error {
	all, err := ListTags(store, "")
	if err != nil {
		return err
	}
	filtered := make([]config.TagPinItem, 0, len(all))
	for _, it := range all {
		if it.ID != id {
			filtered = append(filtered, it)
		}
	}
	raw, err := json.Marshal(filtered)
	if err != nil {
		return err
	}
	return store.SetKV(kvTagsPins, raw)
}

// --- Export / Import de Backup Seguro (SEM segredos/tokens) ---

func ExportConfigBackup(store *db.Store, webhooks []config.WebhookConfig) (config.ConfigBackupPayload, error) {
	settings, err := store.GetSettings()
	if err != nil {
		return config.ConfigBackupPayload{}, err
	}
	// Segurança: nunca exporta PIN nem segredos
	settings.StreamPin = ""

	folders, err := store.ListFolders()
	if err != nil {
		return config.ConfigBackupPayload{}, err
	}
	if folders == nil {
		folders = []config.SyncFolderConfig{}
	}
	tags, _ := ListTags(store, "")
	if webhooks == nil {
		webhooks = []config.WebhookConfig{}
	}
	return config.ConfigBackupPayload{
		Version:    config.AppVersion,
		ExportedAt: time.Now().Format(time.RFC3339),
		Settings:   settings,
		Folders:    folders,
		Webhooks:   webhooks,
		Tags:       tags,
	}, nil
}

func ImportConfigBackup(
	store *db.Store,
	payload config.ConfigBackupPayload,
	upsertWebhook func(config.WebhookConfig) (config.WebhookConfig, error),
) (map[string]int, error) {
	curr, _ := store.GetSettings()
	st := payload.Settings
	if st.DeviceID == "" {
		st.DeviceID = curr.DeviceID
	}
	if st.DeviceName == "" {
		st.DeviceName = curr.DeviceName
	}
	// Preserva PIN atual caso não venha no backup
	if st.StreamPin == "" {
		st.StreamPin = curr.StreamPin
	}
	if err := store.SaveSettings(st); err != nil {
		return nil, err
	}

	importedFolders := 0
	for _, f := range payload.Folders {
		if strings.TrimSpace(f.Name) == "" || strings.TrimSpace(f.LocalPath) == "" {
			continue
		}
		if f.ID == "" {
			f.ID = config.NewID()
		}
		if err := store.UpsertFolder(f); err == nil {
			importedFolders++
		}
	}

	importedWebhooks := 0
	if upsertWebhook != nil {
		for _, wh := range payload.Webhooks {
			if strings.TrimSpace(wh.URL) == "" {
				continue
			}
			if _, err := upsertWebhook(wh); err == nil {
				importedWebhooks++
			}
		}
	}

	importedTags := 0
	for _, tag := range payload.Tags {
		if _, err := UpsertTag(store, tag); err == nil {
			importedTags++
		}
	}

	return map[string]int{
		"folders":  importedFolders,
		"webhooks": importedWebhooks,
		"tags":     importedTags,
	}, nil
}

// --- Diagnóstico, Compactação SQLite, Quiet Hours e Perfil de Memória ---

func readProcessRSSBytes() uint64 {
	if runtime.GOOS != "linux" {
		return 0
	}
	raw, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) < 2 {
		return 0
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return pages * uint64(os.Getpagesize())
}

func sqliteTotalSizeBytes(dbPath string) int64 {
	if dbPath == "" {
		return 0
	}
	var total int64
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		if st, err := os.Stat(p); err == nil {
			total += st.Size()
		}
	}
	return total
}

func parseHHMM(raw string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// IsQuietHoursActive verifica se o horário atual está dentro do intervalo QuietHoursStart..QuietHoursEnd.
func IsQuietHoursActive(settings config.AppSettings, now time.Time) bool {
	startMin, ok1 := parseHHMM(settings.QuietHoursStart)
	endMin, ok2 := parseHHMM(settings.QuietHoursEnd)
	if !ok1 || !ok2 || startMin == endMin {
		return false
	}
	cur := now.Hour()*60 + now.Minute()
	if startMin < endMin {
		return cur >= startMin && cur < endMin
	}
	// Janela cruza a meia-noite (ex.: 23:00 -> 07:00)
	return cur >= startMin || cur < endMin
}

func NormalizeMemoryProfile(profile string) string {
	switch strings.ToLower(strings.TrimSpace(profile)) {
	case "balanced":
		return "balanced"
	case "performance":
		return "performance"
	default:
		return "ultra_light"
	}
}

// ApplyMemoryProfile ajusta debug.SetMemoryLimit e debug.SetGCPercent conforme o perfil escolhido.
func ApplyMemoryProfile(profile string) string {
	norm := NormalizeMemoryProfile(profile)
	switch norm {
	case "balanced":
		debug.SetMemoryLimit(384 << 20)
		debug.SetGCPercent(100)
	case "performance":
		debug.SetMemoryLimit(768 << 20)
		debug.SetGCPercent(120)
	default:
		debug.SetMemoryLimit(112 << 20)
		debug.SetGCPercent(60)
	}
	debug.FreeOSMemory()
	return norm
}

func CompactDatabase(store *db.Store, dbPath string) (beforeBytes int64, afterBytes int64, err error) {
	beforeBytes = sqliteTotalSizeBytes(dbPath)
	if err = store.Compact(); err != nil {
		return beforeBytes, beforeBytes, err
	}
	afterBytes = sqliteTotalSizeBytes(dbPath)
	return beforeBytes, afterBytes, nil
}

func CollectDiagnostics(
	store *db.Store,
	dbPath string,
	streamStatus config.StreamStatus,
	startTime time.Time,
	settings config.AppSettings,
) config.DiagnosticsReport {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	foldersCount := 0
	if folders, err := store.ListFolders(); err == nil {
		foldersCount = len(folders)
	}
	if startTime.IsZero() {
		startTime = time.Now()
	}

	return config.DiagnosticsReport{
		Version:          config.AppVersion,
		OS:               runtime.GOOS,
		Arch:             runtime.GOARCH,
		GoVersion:        runtime.Version(),
		UptimeSeconds:    int64(time.Since(startTime).Seconds()),
		StartedAt:        startTime.Format(time.RFC3339),
		MemoryProfile:    NormalizeMemoryProfile(settings.MemoryProfile),
		GameMode:         settings.GameMode,
		QuietHoursActive: IsQuietHoursActive(settings, time.Now()),
		HeapAllocBytes:   ms.HeapAlloc,
		HeapSysBytes:     ms.HeapSys,
		TotalAllocBytes:  ms.TotalAlloc,
		RSSBytes:         readProcessRSSBytes(),
		NumGoroutines:    runtime.NumGoroutine(),
		NumCPU:           runtime.NumCPU(),
		SQLitePath:       dbPath,
		SQLiteBytes:      sqliteTotalSizeBytes(dbPath),
		StreamCacheBytes: streamStatus.CacheBytes,
		StreamRunning:    streamStatus.Running,
		FoldersCount:     foldersCount,
		LANInterfaces:    services.DetectNetworkInterfaces(),
	}
}
