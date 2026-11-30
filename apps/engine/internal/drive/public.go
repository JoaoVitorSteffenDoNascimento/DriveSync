package drive

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PublicEntry representa um arquivo ou pasta descoberto em uma pasta pública do Google Drive sem autenticação OAuth.
type PublicEntry struct {
	ID           string
	Name         string
	IsFolder     bool
	RelativePath string
}

// PublicDriveClient permite listar pastas públicas do Google Drive e fazer streaming HTTP Byte-Range
// sem necessidade de login OAuth ou conta Google conectada (usado pela edição plug-and-play IFCloud).
type PublicDriveClient struct {
	httpClient   *http.Client
	folderBase   string
	downloadBase string
}

// NewPublicDriveClient cria um cliente HTTP otimizado para leitura pública do Google Drive.
func NewPublicDriveClient() *PublicDriveClient {
	transport := &http.Transport{
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
		ForceAttemptHTTP2:   true,
	}
	return &PublicDriveClient{
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   45 * time.Second,
		},
		folderBase:   "https://drive.google.com/embeddedfolderview",
		downloadBase: "https://drive.usercontent.google.com/download",
	}
}

func (c *PublicDriveClient) downloadURL(fileID string) string {
	return fmt.Sprintf("%s?id=%s&export=download&confirm=t", strings.TrimRight(c.downloadBase, "/"), url.QueryEscape(fileID))
}

func (c *PublicDriveClient) folderViewURL(folderID string) string {
	return fmt.Sprintf("%s?id=%s#list", strings.TrimRight(c.folderBase, "/"), url.QueryEscape(folderID))
}

// DownloadRange baixa um intervalo [start, end] (inclusive) de um arquivo público do Google Drive.
func (c *PublicDriveClient) DownloadRange(ctx context.Context, fileID string, start, end int64) ([]byte, int64, error) {
	if strings.TrimSpace(fileID) == "" {
		return nil, 0, fmt.Errorf("fileID público vazio")
	}
	if start < 0 {
		start = 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.downloadURL(fileID), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "IFCloud/0.8 (DriveSync Public Reader)")
	if end >= start {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	} else {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", start))
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		total := parseTotalFromContentRange(resp.Header.Get("Content-Range"))
		return []byte{}, total, nil
	}
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("drive público retornou HTTP %d para %s", resp.StatusCode, fileID)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") && resp.StatusCode == http.StatusOK {
		return nil, 0, fmt.Errorf("arquivo público %s retornou página HTML (possivelmente privado ou cota excedida)", fileID)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	total := parseTotalFromContentRange(resp.Header.Get("Content-Range"))
	if total <= 0 && resp.ContentLength > 0 {
		total = resp.ContentLength
	}
	if total <= 0 {
		total = int64(len(data))
	}
	return data, total, nil
}

// GetFileMeta obtém tamanho e nome de um arquivo público do Google Drive via Range: bytes=0-0.
func (c *PublicDriveClient) GetFileMeta(ctx context.Context, fileID string) (RemoteEntry, error) {
	if strings.TrimSpace(fileID) == "" {
		return RemoteEntry{}, fmt.Errorf("fileID público vazio")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.downloadURL(fileID), nil)
	if err != nil {
		return RemoteEntry{}, err
	}
	req.Header.Set("User-Agent", "IFCloud/0.8 (DriveSync Public Reader)")
	req.Header.Set("Range", "bytes=0-0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return RemoteEntry{}, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return RemoteEntry{}, fmt.Errorf("drive público meta retornou HTTP %d para %s", resp.StatusCode, fileID)
	}

	total := parseTotalFromContentRange(resp.Header.Get("Content-Range"))
	if total <= 0 && resp.ContentLength > 0 {
		total = resp.ContentLength
	}
	name := parseFilenameFromDisposition(resp.Header.Get("Content-Disposition"))
	if name == "" {
		name = fileID
	}
	modTime := time.Now().UTC()
	if lm := resp.Header.Get("Last-Modified"); lm != "" {
		if t, parseErr := http.ParseTime(lm); parseErr == nil {
			modTime = t.UTC()
		}
	}
	return RemoteEntry{
		ID:       fileID,
		Name:     name,
		MimeType: resp.Header.Get("Content-Type"),
		Size:     total,
		ModTime:  modTime,
	}, nil
}

var (
	rePublicEntryBlock = regexp.MustCompile(`id="entry-([A-Za-z0-9_-]+)"[\s\S]*?href="([^"]+)"[\s\S]*?class="flip-entry-title">([^<]+)<`)
	reFilenameQuoted   = regexp.MustCompile(`filename="([^"]+)"`)
	reFilenameUTF8     = regexp.MustCompile(`filename\*=UTF-8''([^;\s]+)`)
)

func parseTotalFromContentRange(hdr string) int64 {
	idx := strings.LastIndex(hdr, "/")
	if idx < 0 || idx+1 >= len(hdr) {
		return 0
	}
	raw := strings.TrimSpace(hdr[idx+1:])
	if raw == "*" {
		return 0
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func parseFilenameFromDisposition(hdr string) string {
	if m := reFilenameUTF8.FindStringSubmatch(hdr); len(m) == 2 {
		if decoded, err := url.QueryUnescape(m[1]); err == nil && decoded != "" {
			return decoded
		}
	}
	if m := reFilenameQuoted.FindStringSubmatch(hdr); len(m) == 2 {
		return m[1]
	}
	return ""
}

// ParseEmbeddedFolderHTML extrai entradas (arquivos e subpastas) do HTML de embeddedfolderview do Google Drive.
func ParseEmbeddedFolderHTML(body string) []PublicEntry {
	matches := rePublicEntryBlock.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]PublicEntry, 0, len(matches))
	seen := make(map[string]struct{}, len(matches))
	for _, m := range matches {
		if len(m) < 4 {
			continue
		}
		id := strings.TrimSpace(m[1])
		href := strings.TrimSpace(m[2])
		name := strings.TrimSpace(html.UnescapeString(m[3]))
		if id == "" || name == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		isFolder := strings.Contains(href, "/drive/folders/") || strings.Contains(href, "folderview")
		out = append(out, PublicEntry{
			ID:       id,
			Name:     name,
			IsFolder: isFolder,
		})
	}
	return out
}

// ListPublicFolder lista os filhos diretos de uma pasta pública do Google Drive (com retry para 429/5xx).
func (c *PublicDriveClient) ListPublicFolder(ctx context.Context, folderID string) ([]PublicEntry, error) {
	if strings.TrimSpace(folderID) == "" {
		return nil, fmt.Errorf("folderID público vazio")
	}
	var lastErr error
	backoffs := []time.Duration{0, 700 * time.Millisecond, 1800 * time.Millisecond, 3500 * time.Millisecond}
	for attempt, wait := range backoffs {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.folderViewURL(folderID), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) IFCloud/0.8")
		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			resp.Body.Close()
			lastErr = fmt.Errorf("pasta pública %s retornou HTTP %d", folderID, resp.StatusCode)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("pasta pública %s retornou HTTP %d", folderID, resp.StatusCode)
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		return ParseEmbeddedFolderHTML(string(raw)), nil
	}
	return nil, lastErr
}

// ListPublicFolderRecursive percorre recursivamente uma pasta pública do Google Drive e retorna todos os arquivos.
// Se onFile não for nil, é chamado incrementalmente assim que cada arquivo é descoberto.
func (c *PublicDriveClient) ListPublicFolderRecursive(ctx context.Context, rootFolderID string, maxDepth int, onFile func(PublicEntry)) ([]PublicEntry, error) {
	if maxDepth <= 0 {
		maxDepth = 12
	}
	type task struct {
		folderID string
		prefix   string
		depth    int
	}

	var (
		mu          sync.Mutex
		files       []PublicEntry
		seenPaths   = make(map[string]struct{})
		seenFolders = map[string]struct{}{rootFolderID: {}}
		firstErr    error
	)

	queue := []task{{folderID: rootFolderID, prefix: "", depth: 0}}
	for len(queue) > 0 {
		if ctx.Err() != nil {
			return files, ctx.Err()
		}
		batch := queue
		queue = nil

		var (
			wg        sync.WaitGroup
			sem       = make(chan struct{}, 5)
			nextQueue []task
		)
		for _, t := range batch {
			wg.Add(1)
			sem <- struct{}{}
			go func(cur task) {
				defer wg.Done()
				defer func() { <-sem }()

				entries, err := c.ListPublicFolder(ctx, cur.folderID)
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}

				for _, e := range entries {
					cleanName := strings.TrimSpace(e.Name)
					if cleanName == "" || cleanName == ".drivesync" || strings.HasPrefix(cleanName, ".") {
						continue
					}
					rel := cleanName
					if cur.prefix != "" {
						rel = path.Join(cur.prefix, cleanName)
					}
					if e.IsFolder {
						if cur.depth < maxDepth {
							mu.Lock()
							if _, visited := seenFolders[e.ID]; !visited {
								seenFolders[e.ID] = struct{}{}
								nextQueue = append(nextQueue, task{
									folderID: e.ID,
									prefix:   rel,
									depth:    cur.depth + 1,
								})
							}
							mu.Unlock()
						}
						continue
					}

					var emit *PublicEntry
					mu.Lock()
					if _, exists := seenPaths[rel]; !exists {
						seenPaths[rel] = struct{}{}
						e.RelativePath = rel
						files = append(files, e)
						cp := e
						emit = &cp
					}
					mu.Unlock()
					if emit != nil && onFile != nil {
						onFile(*emit)
					}
				}
			}(t)
		}
		wg.Wait()
		queue = nextQueue
	}

	if len(files) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return files, nil
}
