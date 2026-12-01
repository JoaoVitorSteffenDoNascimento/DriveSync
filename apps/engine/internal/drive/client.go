package drive

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"golang.org/x/oauth2"
)

const (
	folderMimeType = "application/vnd.google-apps.folder"
	gdocPrefix     = "application/vnd.google-apps."
	uploadChunkSz  = 4 * 1024 * 1024 // 4 MiB (múltiplo de 256 KiB; equilibra throughput alto e baixo bufferbloat em Wi-Fi)
	dirCacheTTL    = 10 * time.Minute
)

type cachedDirEntry struct {
	id        string
	expiresAt time.Time
}

type GoogleDriveClient struct {
	httpClient      *http.Client
	baseTransport   *http.Transport
	streamClient    *http.Client   // transporte HTTP/2 dedicado para DownloadRange (zero Head-of-Line Blocking com uploads)
	streamTransport *http.Transport
	apiBaseURL      string
	uploadURL       string

	ensureMu        sync.Mutex
	dirMu           sync.RWMutex
	dirCache        map[string]cachedDirEntry
	freshFolders    map[string]time.Time
	freshUploaded   map[string]struct{}
	uploadLimiter   *BandwidthLimiter
	downloadLimiter *BandwidthLimiter
}

func newDriveHTTPTransport(respHeaderTimeout time.Duration) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 15 * time.Second,
	}
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			if tc, ok := conn.(*net.TCPConn); ok {
				_ = tc.SetNoDelay(true)
			}
			return conn, nil
		},
		ForceAttemptHTTP2: true,
		HTTP2: &http.HTTP2Config{
			SendPingTimeout:  10 * time.Second,
			PingTimeout:      5 * time.Second,
			WriteByteTimeout: 15 * time.Second,
		},
		MaxIdleConns:          96,
		MaxIdleConnsPerHost:   64,
		MaxConnsPerHost:       64,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: respHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		ReadBufferSize:        128 * 1024,
		WriteBufferSize:       128 * 1024,
	}
}

func NewGoogleDriveClient(ts oauth2.TokenSource) *GoogleDriveClient {
	baseTransport := newDriveHTTPTransport(20 * time.Second)
	streamTransport := newDriveHTTPTransport(12 * time.Second)
	return &GoogleDriveClient{
		httpClient: &http.Client{
			Transport: &oauth2.Transport{
				Source: ts,
				Base:   baseTransport,
			},
		},
		baseTransport: baseTransport,
		streamClient: &http.Client{
			Transport: &oauth2.Transport{
				Source: ts,
				Base:   streamTransport,
			},
		},
		streamTransport: streamTransport,
		apiBaseURL:      "https://www.googleapis.com/drive/v3",
		uploadURL:       "https://www.googleapis.com/upload/drive/v3",
		dirCache:        make(map[string]cachedDirEntry),
		uploadLimiter:   NewBandwidthLimiter(0),
		downloadLimiter: NewBandwidthLimiter(0),
	}
}

// NewGoogleDriveClientWithBase é útil para testes unitários/integração usando httptest.Server.
func NewGoogleDriveClientWithBase(httpClient *http.Client, apiBaseURL, uploadURL string) *GoogleDriveClient {
	return &GoogleDriveClient{
		httpClient:      httpClient,
		streamClient:    httpClient,
		apiBaseURL:      strings.TrimRight(apiBaseURL, "/"),
		uploadURL:       strings.TrimRight(uploadURL, "/"),
		dirCache:        make(map[string]cachedDirEntry),
		uploadLimiter:   NewBandwidthLimiter(0),
		downloadLimiter: NewBandwidthLimiter(0),
	}
}

// SetBandwidthLimits configura o throttling de upload e download em KiB/s (<= 0 = ilimitado).
func (c *GoogleDriveClient) SetBandwidthLimits(uploadKbps, downloadKbps int) {
	if c == nil {
		return
	}
	if c.uploadLimiter != nil {
		c.uploadLimiter.SetLimitKbps(uploadKbps)
	}
	if c.downloadLimiter != nil {
		c.downloadLimiter.SetLimitKbps(downloadKbps)
	}
}

func dirCacheKey(parentID, name string) string {
	return parentID + "\x00" + strings.ToLower(strings.TrimSpace(name))
}

func (c *GoogleDriveClient) getCachedDir(parentID, name string) (string, bool) {
	if c == nil {
		return "", false
	}
	k := dirCacheKey(parentID, name)
	c.dirMu.RLock()
	ent, ok := c.dirCache[k]
	c.dirMu.RUnlock()
	if !ok || time.Now().After(ent.expiresAt) {
		return "", false
	}
	return ent.id, true
}

func (c *GoogleDriveClient) putCachedDir(parentID, name, id string) {
	if c == nil || parentID == "" || name == "" || id == "" {
		return
	}
	k := dirCacheKey(parentID, name)
	c.dirMu.Lock()
	if c.dirCache == nil {
		c.dirCache = make(map[string]cachedDirEntry)
	}
	// Mantém o mapa enxuto em RAM (máx 1024 entradas)
	if len(c.dirCache) > 1024 {
		now := time.Now()
		for ek, ev := range c.dirCache {
			if now.After(ev.expiresAt) {
				delete(c.dirCache, ek)
			}
		}
		if len(c.dirCache) > 1024 {
			c.dirCache = make(map[string]cachedDirEntry)
		}
	}
	c.dirCache[k] = cachedDirEntry{id: id, expiresAt: time.Now().Add(dirCacheTTL)}
	c.dirMu.Unlock()
}

func (c *GoogleDriveClient) InvalidateDirCache() {
	if c == nil {
		return
	}
	c.dirMu.Lock()
	c.dirCache = make(map[string]cachedDirEntry)
	c.dirMu.Unlock()
}

type driveUser struct {
	DisplayName  string `json:"displayName"`
	EmailAddress string `json:"emailAddress"`
	Me           bool   `json:"me"`
}

type driveFile struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	MimeType          string            `json:"mimeType"`
	Size              string            `json:"size"`
	MD5Checksum       string            `json:"md5Checksum"`
	ModifiedTime      string            `json:"modifiedTime"`
	Trashed           bool              `json:"trashed"`
	Shared            bool              `json:"shared"`
	Parents           []string          `json:"parents"`
	Owners            []driveUser       `json:"owners"`
	LastModifyingUser *driveUser        `json:"lastModifyingUser"`
	SharingUser       *driveUser        `json:"sharingUser"`
	AppProperties     map[string]string `json:"appProperties"`
	Properties        map[string]string `json:"properties"`
	Capabilities      struct {
		CanEdit        bool `json:"canEdit"`
		CanTrash       bool `json:"canTrash"`
		CanAddChildren bool `json:"canAddChildren"`
	} `json:"capabilities"`
}

func resolveAuthor(f driveFile) (email, name string) {
	if f.AppProperties != nil {
		if e := config.NormalizeEmail(f.AppProperties["ds_sender_email"]); e != "" {
			return e, strings.TrimSpace(f.AppProperties["ds_sender_name"])
		}
	}
	if f.LastModifyingUser != nil {
		e := config.NormalizeEmail(f.LastModifyingUser.EmailAddress)
		n := strings.TrimSpace(f.LastModifyingUser.DisplayName)
		if e != "" || n != "" {
			return e, n
		}
	}
	if len(f.Owners) > 0 {
		e := config.NormalizeEmail(f.Owners[0].EmailAddress)
		n := strings.TrimSpace(f.Owners[0].DisplayName)
		if e != "" || n != "" {
			return e, n
		}
	}
	if f.SharingUser != nil {
		return config.NormalizeEmail(f.SharingUser.EmailAddress), strings.TrimSpace(f.SharingUser.DisplayName)
	}
	return "", ""
}

func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests ||
		code == http.StatusInternalServerError ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}

func retryBackoffDelay(attempt int, resp *http.Response) time.Duration {
	if resp != nil {
		if ra := strings.TrimSpace(resp.Header.Get("Retry-After")); ra != "" {
			if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
				if secs > 15 {
					secs = 15
				}
				return time.Duration(secs) * time.Second
			}
		}
	}
	delay := 400 * time.Millisecond * time.Duration(1<<attempt)
	if delay > 6*time.Second {
		delay = 6 * time.Second
	}
	return delay
}

func (c *GoogleDriveClient) doRequestWithRetry(ctx context.Context, buildReq func() (*http.Request, error)) (*http.Response, error) {
	return c.doClientRequestWithRetry(ctx, c.httpClient, c.baseTransport, buildReq)
}

func (c *GoogleDriveClient) doStreamRequestWithRetry(ctx context.Context, buildReq func() (*http.Request, error)) (*http.Response, error) {
	cli := c.streamClient
	tr := c.streamTransport
	if cli == nil {
		cli = c.httpClient
		tr = c.baseTransport
	}
	return c.doClientRequestWithRetry(ctx, cli, tr, buildReq)
}

func (c *GoogleDriveClient) doClientRequestWithRetry(ctx context.Context, cli *http.Client, tr *http.Transport, buildReq func() (*http.Request, error)) (*http.Response, error) {
	const maxAttempts = 4
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		req, err := buildReq()
		if err != nil {
			return nil, err
		}
		resp, err := cli.Do(req)
		if err == nil && !isRetryableStatus(resp.StatusCode) {
			return resp, nil
		}
		if err != nil {
			// Fecha conexões idle/meia-abertas (ex.: troca de IP/Wi-Fi em HTTP/2) para forçar novo socket na tentativa seguinte.
			if tr != nil {
				tr.CloseIdleConnections()
			} else if cli != nil {
				cli.CloseIdleConnections()
			}
		}
		if attempt == maxAttempts-1 {
			if err != nil {
				return nil, err
			}
			return resp, nil
		}
		delay := retryBackoffDelay(attempt, resp)
		if resp != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
	return nil, lastErr
}

func (c *GoogleDriveClient) doJSON(ctx context.Context, method, rawURL string, body any, out any) error {
	var rawBody []byte
	if body != nil {
		var err error
		rawBody, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}

	resp, err := c.doRequestWithRetry(ctx, func() (*http.Request, error) {
		var bodyReader io.Reader
		if rawBody != nil {
			bodyReader = bytes.NewReader(rawBody)
		}
		req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
		if err != nil {
			return nil, err
		}
		if rawBody != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, nil
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w: %s", ErrInsufficientAccess, string(respBytes))
	}
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: %s", ErrNotFound, string(respBytes))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("drive API HTTP %d: %s", resp.StatusCode, string(respBytes))
	}
	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *GoogleDriveClient) AboutUser(ctx context.Context) (string, string, error) {
	u := fmt.Sprintf("%s/about?fields=user(emailAddress,displayName)", c.apiBaseURL)
	var resp struct {
		User driveUser `json:"user"`
	}
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &resp); err != nil {
		return "", "", err
	}
	return config.NormalizeEmail(resp.User.EmailAddress), strings.TrimSpace(resp.User.DisplayName), nil
}

func (c *GoogleDriveClient) ListFolders(ctx context.Context, parentID string, sharedWithMe bool) ([]config.RemoteFolderItem, error) {
	var qParts []string
	qParts = append(qParts, fmt.Sprintf("mimeType = '%s'", folderMimeType), "trashed = false")
	if sharedWithMe {
		qParts = append(qParts, "sharedWithMe = true")
	} else {
		pid := strings.TrimSpace(parentID)
		if pid == "" {
			pid = "root"
		}
		qParts = append(qParts, fmt.Sprintf("'%s' in parents", escapeQueryLiteral(pid)))
	}

	out := make([]config.RemoteFolderItem, 0, 64)
	pageToken := ""
	for page := 0; page < 20; page++ {
		params := url.Values{}
		params.Set("q", strings.Join(qParts, " and "))
		params.Set("pageSize", "200")
		params.Set("orderBy", "name_natural")
		params.Set("supportsAllDrives", "true")
		params.Set("includeItemsFromAllDrives", "true")
		params.Set("fields", "nextPageToken,files(id,name,shared,owners(displayName,emailAddress),capabilities(canAddChildren,canEdit))")
		if pageToken != "" {
			params.Set("pageToken", pageToken)
		}

		var resp struct {
			NextPageToken string      `json:"nextPageToken"`
			Files         []driveFile `json:"files"`
		}
		if err := c.doJSON(ctx, http.MethodGet, c.apiBaseURL+"/files?"+params.Encode(), nil, &resp); err != nil {
			return nil, err
		}

		for _, f := range resp.Files {
			var ownerEmail, ownerName string
			if len(f.Owners) > 0 {
				ownerEmail = config.NormalizeEmail(f.Owners[0].EmailAddress)
				ownerName = strings.TrimSpace(f.Owners[0].DisplayName)
			}
			out = append(out, config.RemoteFolderItem{
				ID:         f.ID,
				Name:       f.Name,
				Shared:     f.Shared || sharedWithMe,
				OwnerEmail: ownerEmail,
				OwnerName:  ownerName,
				CanWrite:   f.Capabilities.CanAddChildren || f.Capabilities.CanEdit,
			})
		}
		if resp.NextPageToken == "" {
			break
		}
		pageToken = resp.NextPageToken
	}
	return out, nil
}

func (c *GoogleDriveClient) CreateFolder(ctx context.Context, name string, parentID string) (config.RemoteFolderItem, error) {
	pid := strings.TrimSpace(parentID)
	if pid == "" {
		pid = "root"
	}
	payload := map[string]any{
		"name":     name,
		"mimeType": folderMimeType,
		"parents":  []string{pid},
	}
	var f driveFile
	u := c.apiBaseURL + "/files?supportsAllDrives=true&fields=id,name,shared,capabilities(canAddChildren,canEdit)"
	if err := c.doJSON(ctx, http.MethodPost, u, payload, &f); err != nil {
		return config.RemoteFolderItem{}, err
	}
	c.putCachedDir(pid, f.Name, f.ID)
	return config.RemoteFolderItem{
		ID:       f.ID,
		Name:     f.Name,
		Shared:   f.Shared,
		CanWrite: true,
	}, nil
}

func driveFileToFolderMeta(f driveFile) FolderMeta {
	var ownerEmail, ownerName string
	if len(f.Owners) > 0 {
		ownerEmail = config.NormalizeEmail(f.Owners[0].EmailAddress)
		ownerName = strings.TrimSpace(f.Owners[0].DisplayName)
	}
	kind := config.FolderKindMaster
	var joinCode string
	if f.Properties != nil {
		if k := config.FolderKind(f.Properties["ds_folder_kind"]); k == config.FolderKindPersonal || k == config.FolderKindMaster {
			kind = k
		}
		joinCode = strings.TrimSpace(f.Properties["ds_join_code"])
	}
	return FolderMeta{
		ID:         f.ID,
		Name:       f.Name,
		Kind:       kind,
		JoinCode:   joinCode,
		OwnerEmail: ownerEmail,
		OwnerName:  ownerName,
		CanWrite:   f.Capabilities.CanAddChildren || f.Capabilities.CanEdit,
	}
}

func (c *GoogleDriveClient) GetFolderMeta(ctx context.Context, folderID string) (FolderMeta, error) {
	u := fmt.Sprintf("%s/files/%s?supportsAllDrives=true&fields=id,name,mimeType,trashed,owners(displayName,emailAddress),properties,capabilities(canAddChildren,canEdit)",
		c.apiBaseURL, url.PathEscape(strings.TrimSpace(folderID)))
	var f driveFile
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &f); err != nil {
		return FolderMeta{}, err
	}
	if f.Trashed {
		return FolderMeta{}, errors.New("essa pasta foi movida para a lixeira do Google Drive")
	}
	if f.MimeType != "" && f.MimeType != folderMimeType {
		return FolderMeta{}, errors.New("o código ou link informado não aponta para uma pasta do Google Drive")
	}
	return driveFileToFolderMeta(f), nil
}

func (c *GoogleDriveClient) EnsureFolderKindMetadata(ctx context.Context, folderID string, kind config.FolderKind, folderName string) error {
	u := fmt.Sprintf("%s/files/%s?supportsAllDrives=true", c.apiBaseURL, url.PathEscape(folderID))
	props := map[string]string{
		"ds_folder_kind": string(kind),
	}
	if len(folderName) <= 100 && folderName != "" {
		props["ds_folder_name"] = folderName
	}
	return c.doJSON(ctx, http.MethodPatch, u, map[string]any{"properties": props}, nil)
}

func (c *GoogleDriveClient) SetFolderInviteMetadata(ctx context.Context, folderID string, shortCode string, kind config.FolderKind, folderName string) error {
	u := fmt.Sprintf("%s/files/%s?supportsAllDrives=true", c.apiBaseURL, url.PathEscape(folderID))
	props := map[string]string{
		"ds_join_code":   strings.ToUpper(strings.TrimSpace(shortCode)),
		"ds_folder_kind": string(kind),
	}
	if len(folderName) <= 100 && folderName != "" {
		props["ds_folder_name"] = folderName
	}
	return c.doJSON(ctx, http.MethodPatch, u, map[string]any{"properties": props}, nil)
}

func (c *GoogleDriveClient) FindFolderByJoinCode(ctx context.Context, shortCode string) (FolderMeta, bool, error) {
	code := strings.ToUpper(strings.TrimSpace(shortCode))
	if code == "" {
		return FolderMeta{}, false, nil
	}
	params := url.Values{}
	params.Set("q", fmt.Sprintf("mimeType = '%s' and trashed = false and properties has { key='ds_join_code' and value='%s' }",
		folderMimeType, escapeQueryLiteral(code)))
	params.Set("pageSize", "5")
	params.Set("supportsAllDrives", "true")
	params.Set("includeItemsFromAllDrives", "true")
	params.Set("fields", "files(id,name,mimeType,trashed,owners(displayName,emailAddress),properties,capabilities(canAddChildren,canEdit))")

	var resp struct {
		Files []driveFile `json:"files"`
	}
	if err := c.doJSON(ctx, http.MethodGet, c.apiBaseURL+"/files?"+params.Encode(), nil, &resp); err != nil {
		return FolderMeta{}, false, err
	}
	if len(resp.Files) == 0 {
		return FolderMeta{}, false, nil
	}
	return driveFileToFolderMeta(resp.Files[0]), true, nil
}

func (c *GoogleDriveClient) ShareFolder(ctx context.Context, folderID string, in config.SharePermissionInput) error {
	role := strings.TrimSpace(in.Role)
	if role != "writer" {
		role = "reader"
	}
	accessType := strings.TrimSpace(in.AccessType)
	if accessType != "anyone" {
		accessType = "user"
	}

	payload := map[string]any{
		"type": accessType,
		"role": role,
	}
	q := url.Values{}
	q.Set("supportsAllDrives", "true")

	if accessType == "user" {
		email := config.NormalizeEmail(in.Email)
		if email == "" {
			return errors.New("informe o e-mail da pessoa para compartilhar")
		}
		payload["emailAddress"] = email
		q.Set("sendNotificationEmail", "false")
	}

	u := fmt.Sprintf("%s/files/%s/permissions?%s", c.apiBaseURL, url.PathEscape(folderID), q.Encode())
	return c.doJSON(ctx, http.MethodPost, u, payload, nil)
}

func (c *GoogleDriveClient) findChildFolder(ctx context.Context, parentID, name string) (string, bool, error) {
	if cachedID, ok := c.getCachedDir(parentID, name); ok {
		return cachedID, true, nil
	}
	id, ok, err := c.findChildItem(ctx, parentID, name, true)
	if err == nil && ok && id != "" {
		c.putCachedDir(parentID, name, id)
	}
	return id, ok, err
}

// findChildItem procura um filho direto por nome usando filtro indexado `name = '...'` O(1) no Google Drive
// (evita varreduras O(N²) paginadas de milhares de arquivos a cada upload em bibliotecas de jogos).
func (c *GoogleDriveClient) findChildItem(ctx context.Context, parentID, name string, wantFolder bool) (string, bool, error) {
	op := "!="
	if wantFolder {
		op = "="
	}
	query := fmt.Sprintf("'%s' in parents and name = '%s' and mimeType %s '%s' and trashed = false",
		escapeQueryLiteral(parentID), escapeQueryLiteral(name), op, folderMimeType)

	params := url.Values{}
	params.Set("q", query)
	params.Set("pageSize", "10")
	params.Set("supportsAllDrives", "true")
	params.Set("includeItemsFromAllDrives", "true")
	params.Set("fields", "files(id,name)")

	var resp struct {
		Files []driveFile `json:"files"`
	}
	if err := c.doJSON(ctx, http.MethodGet, c.apiBaseURL+"/files?"+params.Encode(), nil, &resp); err != nil {
		return "", false, err
	}
	for _, f := range resp.Files {
		if f.Name == name {
			return f.ID, true, nil
		}
	}
	for _, f := range resp.Files {
		if strings.EqualFold(f.Name, name) {
			return f.ID, true, nil
		}
	}
	return "", false, nil
}

func (c *GoogleDriveClient) EnsurePath(ctx context.Context, rootFolderID string, relDir string) (string, error) {
	clean := strings.Trim(path.Clean(filepath.ToSlash(relDir)), "/")
	if clean == "" || clean == "." {
		return rootFolderID, nil
	}
	// Fast-path sem lock global se todos os segmentos já estão no dirCache (O(profundidade) em memória)
	segs := strings.Split(clean, "/")
	fastID := rootFolderID
	allCached := true
	for _, seg := range segs {
		if seg == "" || seg == "." {
			continue
		}
		if cachedID, ok := c.getCachedDir(fastID, seg); ok {
			fastID = cachedID
		} else {
			allCached = false
			break
		}
	}
	if allCached {
		return fastID, nil
	}

	// Slow-path serializado por ensureMu: impede que 10 workers concorrentes criem pastas duplicadas no Drive
	c.ensureMu.Lock()
	defer c.ensureMu.Unlock()

	currID := rootFolderID
	for _, seg := range segs {
		if seg == "" || seg == "." {
			continue
		}
		foundID, ok, err := c.findChildFolder(ctx, currID, seg)
		if err != nil {
			return "", err
		}
		if ok {
			currID = foundID
			continue
		}
		created, err := c.CreateFolder(ctx, seg, currID)
		if err != nil {
			return "", err
		}
		c.putCachedDir(currID, seg, created.ID)
		c.markFreshFolder(created.ID)
		currID = created.ID
	}
	return currID, nil
}

func (c *GoogleDriveClient) listChildren(ctx context.Context, parentID string) ([]driveFile, error) {
	var all []driveFile
	pageToken := ""
	for {
		params := url.Values{}
		params.Set("q", fmt.Sprintf("'%s' in parents and trashed = false", escapeQueryLiteral(parentID)))
		params.Set("pageSize", "1000")
		params.Set("supportsAllDrives", "true")
		params.Set("includeItemsFromAllDrives", "true")
		params.Set("fields", "nextPageToken,files(id,name,mimeType,size,md5Checksum,modifiedTime,trashed,parents,owners(displayName,emailAddress,me),lastModifyingUser(displayName,emailAddress,me),sharingUser(displayName,emailAddress,me),appProperties,capabilities(canEdit,canTrash,canAddChildren))")
		if pageToken != "" {
			params.Set("pageToken", pageToken)
		}
		var resp struct {
			NextPageToken string      `json:"nextPageToken"`
			Files         []driveFile `json:"files"`
		}
		if err := c.doJSON(ctx, http.MethodGet, c.apiBaseURL+"/files?"+params.Encode(), nil, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Files...)
		if resp.NextPageToken == "" {
			break
		}
		pageToken = resp.NextPageToken
	}
	return all, nil
}

func (c *GoogleDriveClient) ListTree(ctx context.Context, rootFolderID string) ([]RemoteEntry, bool, error) {
	rootMetaURL := fmt.Sprintf("%s/files/%s?supportsAllDrives=true&fields=id,name,capabilities(canAddChildren,canEdit)", c.apiBaseURL, url.PathEscape(rootFolderID))
	var rootMeta driveFile
	if err := c.doJSON(ctx, http.MethodGet, rootMetaURL, nil, &rootMeta); err != nil {
		return nil, false, err
	}
	rootCanWrite := rootMeta.Capabilities.CanAddChildren || rootMeta.Capabilities.CanEdit

	type queueNode struct {
		id     string
		prefix string
	}

	const maxWorkers = 6
	var (
		mu       sync.Mutex
		visited  = map[string]bool{rootFolderID: true}
		entries  []RemoteEntry
		firstErr error
		wg       sync.WaitGroup
		sem      = make(chan struct{}, maxWorkers)
	)

	walkCtx, cancelWalk := context.WithCancel(ctx)
	defer cancelWalk()

	var visit func(node queueNode)
	visit = func(node queueNode) {
		defer wg.Done()
		select {
		case sem <- struct{}{}:
		case <-walkCtx.Done():
			return
		}
		children, err := c.listChildren(walkCtx, node.id)
		<-sem

		if err != nil {
			mu.Lock()
			if firstErr == nil {
				firstErr = err
				cancelWalk()
			}
			mu.Unlock()
			return
		}

		var localEntries []RemoteEntry
		var nextNodes []queueNode

		for _, ch := range children {
			if ch.Name == config.ControlDirName || ch.Name == config.QuarantineDirName {
				continue
			}
			// Segurança: bloqueia nomes maliciosos com path traversal vindos de pastas compartilhadas
			if !config.IsSafeRemoteSegment(ch.Name) {
				continue
			}
			relPath := ch.Name
			if node.prefix != "" {
				relPath = node.prefix + "/" + ch.Name
			}
			if !config.IsSafeRelativePath(relPath) {
				continue
			}

			if ch.MimeType == folderMimeType {
				c.putCachedDir(node.id, ch.Name, ch.ID)
				nextNodes = append(nextNodes, queueNode{id: ch.ID, prefix: relPath})
				continue
			}
			// Pula Google Docs nativos sem tamanho binário exportado (equivalente a --drive-skip-gdocs)
			if strings.HasPrefix(ch.MimeType, gdocPrefix) {
				continue
			}

			sz, _ := strconv.ParseInt(ch.Size, 10, 64)
			modT, _ := time.Parse(time.RFC3339Nano, ch.ModifiedTime)
			authorEmail, authorName := resolveAuthor(ch)

			localEntries = append(localEntries, RemoteEntry{
				ID:           ch.ID,
				Name:         ch.Name,
				RelativePath: relPath,
				ParentID:     node.id,
				MimeType:     ch.MimeType,
				IsDir:        false,
				Size:         sz,
				MD5:          strings.ToLower(ch.MD5Checksum),
				ModTime:      modT,
				AuthorEmail:  authorEmail,
				AuthorName:   authorName,
				CanEdit:      ch.Capabilities.CanEdit,
				CanTrash:     ch.Capabilities.CanTrash,
			})
		}

		var toSpawn []queueNode
		mu.Lock()
		if len(localEntries) > 0 {
			entries = append(entries, localEntries...)
		}
		for _, nxt := range nextNodes {
			if !visited[nxt.id] {
				visited[nxt.id] = true
				toSpawn = append(toSpawn, nxt)
			}
		}
		mu.Unlock()

		for _, nxt := range toSpawn {
			if walkCtx.Err() != nil {
				return
			}
			wg.Add(1)
			go visit(nxt)
		}
	}

	wg.Add(1)
	go visit(queueNode{id: rootFolderID, prefix: ""})
	wg.Wait()

	if firstErr != nil {
		return nil, rootCanWrite, firstErr
	}

	deduped := make([]RemoteEntry, 0, len(entries))
	indexByRel := make(map[string]int, len(entries))
	for _, entry := range entries {
		if idx, exists := indexByRel[entry.RelativePath]; exists {
			if entry.ModTime.After(deduped[idx].ModTime) {
				deduped[idx] = entry
			}
			continue
		}
		indexByRel[entry.RelativePath] = len(deduped)
		deduped = append(deduped, entry)
	}

	return deduped, rootCanWrite, nil
}

func (c *GoogleDriveClient) DownloadFile(ctx context.Context, fileID string, destPath string, expectedSize int64, progress ProgressFunc) (string, error) {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return "", err
	}

	u := fmt.Sprintf("%s/files/%s?alt=media&supportsAllDrives=true", c.apiBaseURL, url.PathEscape(fileID))
	resp, err := c.doRequestWithRetry(ctx, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("download HTTP %d: %s", resp.StatusCode, string(b))
	}

	partPath := destPath + ".drivesync.part"
	fh, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err
	}
	cleanupPart := true
	defer func() {
		_ = fh.Close()
		if cleanupPart {
			_ = os.Remove(partPath)
		}
	}()

	hasher := md5.New()
	total := expectedSize
	if total <= 0 && resp.ContentLength > 0 {
		total = resp.ContentLength
	}

	bufSz := 256 * 1024
	if c.downloadLimiter != nil && c.downloadLimiter.Active() {
		bufSz = throttleSliceBytes
	}
	buf := make([]byte, bufSz)
	var written int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if c.downloadLimiter != nil {
				if wErr := c.downloadLimiter.WaitN(ctx, n); wErr != nil {
					return "", wErr
				}
			}
			if _, err := fh.Write(buf[:n]); err != nil {
				return "", err
			}
			_, _ = hasher.Write(buf[:n])
			written += int64(n)
			if progress != nil {
				progress(written, total)
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return "", readErr
		}
	}

	if err := fh.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(partPath, destPath); err != nil {
		return "", err
	}
	cleanupPart = false
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// GetFileMeta obtém metadados básicos de um arquivo remoto (nome, tamanho, mimeType, modTime).
func (c *GoogleDriveClient) GetFileMeta(ctx context.Context, fileID string) (RemoteEntry, error) {
	u := fmt.Sprintf("%s/files/%s?supportsAllDrives=true&fields=id,name,mimeType,size,md5Checksum,modifiedTime,parents,capabilities(canEdit,canTrash)",
		c.apiBaseURL, url.PathEscape(strings.TrimSpace(fileID)))
	var f driveFile
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &f); err != nil {
		return RemoteEntry{}, err
	}
	return driveFileToEntry(f), nil
}

// DownloadRange baixa apenas o intervalo [start, end] (inclusive) via HTTP Range da Google Drive API v3.
// Retorna os bytes lidos e o tamanho total conhecido do arquivo (ou -1 se não informado).
func (c *GoogleDriveClient) DownloadRange(ctx context.Context, fileID string, start, end int64) ([]byte, int64, error) {
	if start < 0 || end < start {
		return nil, 0, fmt.Errorf("intervalo de bytes inválido: %d-%d", start, end)
	}
	u := fmt.Sprintf("%s/files/%s?alt=media&supportsAllDrives=true", c.apiBaseURL, url.PathEscape(strings.TrimSpace(fileID)))
	rangeHeader := fmt.Sprintf("bytes=%d-%d", start, end)
	resp, err := c.doStreamRequestWithRetry(ctx, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Range", rangeHeader)
		return req, nil
	})
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, 0, ErrNotFound
	}
	if resp.StatusCode == http.StatusForbidden {
		return nil, 0, ErrInsufficientAccess
	}
	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, 0, fmt.Errorf("range download HTTP %d: %s", resp.StatusCode, string(b))
	}

	maxExpected := (end - start) + 1
	if maxExpected > 16<<20 {
		maxExpected = 16 << 20 // guarda contra respostas anômalas (suporta spans coalescidos até 16 MiB)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxExpected+1))
	if err != nil {
		return nil, 0, err
	}
	if int64(len(data)) > maxExpected {
		data = data[:maxExpected]
	}

	var totalSize int64 = -1
	if cr := strings.TrimSpace(resp.Header.Get("Content-Range")); cr != "" {
		// Formato: "bytes 0-1048575/4294967296"
		if slash := strings.LastIndex(cr, "/"); slash > 0 && slash+1 < len(cr) {
			if sz, parseErr := strconv.ParseInt(strings.TrimSpace(cr[slash+1:]), 10, 64); parseErr == nil {
				totalSize = sz
			}
		}
	}
	if totalSize < 0 && resp.StatusCode == http.StatusOK && resp.ContentLength >= 0 {
		totalSize = resp.ContentLength
	}
	return data, totalSize, nil
}

func (c *GoogleDriveClient) markFreshFolder(folderID string) {
	if folderID == "" {
		return
	}
	c.dirMu.Lock()
	if c.freshFolders == nil {
		c.freshFolders = make(map[string]time.Time)
	}
	if len(c.freshFolders) > 4096 {
		c.freshFolders = make(map[string]time.Time)
		c.freshUploaded = nil
	}
	c.freshFolders[folderID] = time.Now().Add(dirCacheTTL)
	c.dirMu.Unlock()
}

// skipLookupForFreshFolder retorna true quando a pasta foi recém-criada por nós nesta sessão
// e este nome de arquivo ainda não foi enviado para ela, poupando 50% das requisições HTTP de upload.
func (c *GoogleDriveClient) skipLookupForFreshFolder(parentID, name string) bool {
	if parentID == "" || name == "" {
		return false
	}
	now := time.Now()
	c.dirMu.Lock()
	defer c.dirMu.Unlock()
	exp, ok := c.freshFolders[parentID]
	if !ok || now.After(exp) {
		return false
	}
	if c.freshUploaded == nil {
		c.freshUploaded = make(map[string]struct{}, 256)
	}
	key := parentID + "/" + strings.ToLower(name)
	if _, seen := c.freshUploaded[key]; seen {
		return false
	}
	c.freshUploaded[key] = struct{}{}
	return true
}

func (c *GoogleDriveClient) UploadFile(
	ctx context.Context,
	localPath string,
	remoteName string,
	parentID string,
	existingFileID string,
	senderEmail string,
	senderName string,
	deviceID string,
	maxBytes int64,
	progress ProgressFunc,
) (RemoteEntry, error) {
	if maxBytes <= 0 {
		maxBytes = config.MaxUploadBytes
	} else if maxBytes > config.LargeLibraryMaxUploadBytes {
		maxBytes = config.LargeLibraryMaxUploadBytes
	}

	fh, err := os.Open(localPath)
	if err != nil {
		return RemoteEntry{}, err
	}
	defer fh.Close()

	st, err := fh.Stat()
	if err != nil {
		return RemoteEntry{}, err
	}
	size := st.Size()
	if size > maxBytes {
		return RemoteEntry{}, fmt.Errorf("%w (%d bytes > %d bytes)", ErrExceedsMaxUpload, size, maxBytes)
	}

	if existingFileID == "" && !c.skipLookupForFreshFolder(parentID, remoteName) {
		if foundID, ok, err := c.findChildItem(ctx, parentID, remoteName, false); err == nil && ok {
			// Se um arquivo com o mesmo nome acabou de surgir na nuvem (outro usuário/dispositivo),
			// só reutiliza para arquivos internos de controle (senderEmail == ""); para arquivos de usuário,
			// sinaliza ErrRemoteAlreadyExists para o syncer preservar ambas as versões sem sobrescrever!
			if senderEmail != "" || deviceID != "" {
				return RemoteEntry{ID: foundID, Name: remoteName, ParentID: parentID}, ErrRemoteAlreadyExists
			}
			existingFileID = foundID
		}
	}

	meta := map[string]any{
		"name": remoteName,
		"appProperties": map[string]string{
			"ds_sender_email": config.NormalizeEmail(senderEmail),
			"ds_sender_name":  senderName,
			"ds_device_id":    deviceID,
		},
	}
	if existingFileID == "" {
		meta["parents"] = []string{parentID}
	}

	if size <= 4*1024*1024 {
		return c.uploadMultipart(ctx, fh, size, meta, existingFileID, progress)
	}
	return c.uploadResumable(ctx, fh, size, meta, existingFileID, maxBytes, progress)
}

func (c *GoogleDriveClient) uploadMultipart(
	ctx context.Context,
	fh *os.File,
	size int64,
	meta map[string]any,
	existingFileID string,
	progress ProgressFunc,
) (RemoteEntry, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	metaHeader := make(textproto.MIMEHeader)
	metaHeader.Set("Content-Type", "application/json; charset=UTF-8")
	part1, err := mw.CreatePart(metaHeader)
	if err != nil {
		return RemoteEntry{}, err
	}
	if err := json.NewEncoder(part1).Encode(meta); err != nil {
		return RemoteEntry{}, err
	}

	mediaHeader := make(textproto.MIMEHeader)
	mediaHeader.Set("Content-Type", "application/octet-stream")
	part2, err := mw.CreatePart(mediaHeader)
	if err != nil {
		return RemoteEntry{}, err
	}
	if _, err := io.Copy(part2, fh); err != nil {
		return RemoteEntry{}, err
	}
	if err := mw.Close(); err != nil {
		return RemoteEntry{}, err
	}

	method := http.MethodPost
	u := c.uploadURL + "/files?uploadType=multipart&supportsAllDrives=true&fields=id,name,mimeType,size,md5Checksum,modifiedTime,parents,owners,lastModifyingUser,appProperties"
	if existingFileID != "" {
		method = http.MethodPatch
		u = fmt.Sprintf("%s/files/%s?uploadType=multipart&supportsAllDrives=true&fields=id,name,mimeType,size,md5Checksum,modifiedTime,parents,owners,lastModifyingUser,appProperties", c.uploadURL, url.PathEscape(existingFileID))
	}

	bodyBytes := body.Bytes()
	contentType := "multipart/related; boundary=" + mw.Boundary()
	resp, err := c.doRequestWithRetry(ctx, func() (*http.Request, error) {
		var bodyReader io.Reader = bytes.NewReader(bodyBytes)
		if c.uploadLimiter != nil && c.uploadLimiter.Active() {
			bodyReader = newThrottledReader(ctx, bodyReader, c.uploadLimiter)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, bodyReader)
		if err != nil {
			return nil, err
		}
		req.ContentLength = int64(len(bodyBytes))
		req.Header.Set("Content-Type", contentType)
		return req, nil
	})
	if err != nil {
		return RemoteEntry{}, err
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusForbidden {
		return RemoteEntry{}, fmt.Errorf("%w: %s", ErrInsufficientAccess, string(respBytes))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return RemoteEntry{}, fmt.Errorf("upload multipart HTTP %d: %s", resp.StatusCode, string(respBytes))
	}

	var f driveFile
	if err := json.Unmarshal(respBytes, &f); err != nil {
		return RemoteEntry{}, err
	}
	if progress != nil {
		progress(size, size)
	}
	return driveFileToEntry(f), nil
}

func (c *GoogleDriveClient) uploadResumable(
	ctx context.Context,
	fh *os.File,
	size int64,
	meta map[string]any,
	existingFileID string,
	maxBytes int64,
	progress ProgressFunc,
) (RemoteEntry, error) {
	metaRaw, err := json.Marshal(meta)
	if err != nil {
		return RemoteEntry{}, err
	}

	method := http.MethodPost
	initURL := c.uploadURL + "/files?uploadType=resumable&supportsAllDrives=true&fields=id,name,mimeType,size,md5Checksum,modifiedTime,parents,owners,lastModifyingUser,appProperties"
	if existingFileID != "" {
		method = http.MethodPatch
		initURL = fmt.Sprintf("%s/files/%s?uploadType=resumable&supportsAllDrives=true&fields=id,name,mimeType,size,md5Checksum,modifiedTime,parents,owners,lastModifyingUser,appProperties", c.uploadURL, url.PathEscape(existingFileID))
	}

	initResp, err := c.doRequestWithRetry(ctx, func() (*http.Request, error) {
		initReq, err := http.NewRequestWithContext(ctx, method, initURL, bytes.NewReader(metaRaw))
		if err != nil {
			return nil, err
		}
		initReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
		initReq.Header.Set("X-Upload-Content-Type", "application/octet-stream")
		initReq.Header.Set("X-Upload-Content-Length", strconv.FormatInt(size, 10))
		return initReq, nil
	})
	if err != nil {
		return RemoteEntry{}, err
	}
	_ = initResp.Body.Close()
	if initResp.StatusCode == http.StatusForbidden {
		return RemoteEntry{}, ErrInsufficientAccess
	}
	if initResp.StatusCode < 200 || initResp.StatusCode >= 300 {
		return RemoteEntry{}, fmt.Errorf("iniciar upload resumível HTTP %d", initResp.StatusCode)
	}
	sessionURI := initResp.Header.Get("Location")
	if sessionURI == "" {
		return RemoteEntry{}, errors.New("Google Drive não retornou Location de sessão resumível")
	}

	bufSize := uploadChunkSz
	if size > 0 && size < int64(bufSize) {
		bufSize = int(size)
	}
	buf := make([]byte, bufSize)
	var offset int64
	for offset < size {
		if offset > maxBytes {
			return RemoteEntry{}, ErrExceedsMaxUpload
		}
		toRead := bufSize
		if rem := size - offset; rem < int64(toRead) {
			toRead = int(rem)
		}
		n, readErr := io.ReadFull(fh, buf[:toRead])
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			return RemoteEntry{}, readErr
		}
		if offset+int64(n) > maxBytes {
			return RemoteEntry{}, ErrExceedsMaxUpload
		}

		end := offset + int64(n) - 1
		contentRange := fmt.Sprintf("bytes %d-%d/%d", offset, end, size)
		chunkSlice := buf[:n]
		chunkResp, err := c.doRequestWithRetry(ctx, func() (*http.Request, error) {
			var chunkReader io.Reader = bytes.NewReader(chunkSlice)
			if c.uploadLimiter != nil && c.uploadLimiter.Active() {
				chunkReader = newThrottledReader(ctx, chunkReader, c.uploadLimiter)
			}
			chunkReq, err := http.NewRequestWithContext(ctx, http.MethodPut, sessionURI, chunkReader)
			if err != nil {
				return nil, err
			}
			chunkReq.ContentLength = int64(n)
			chunkReq.Header.Set("Content-Type", "application/octet-stream")
			chunkReq.Header.Set("Content-Range", contentRange)
			return chunkReq, nil
		})
		if err != nil {
			return RemoteEntry{}, err
		}
		respBytes, _ := io.ReadAll(chunkResp.Body)
		_ = chunkResp.Body.Close()

		offset += int64(n)
		if progress != nil {
			progress(offset, size)
		}

		if chunkResp.StatusCode == 308 {
			continue
		}
		if chunkResp.StatusCode >= 200 && chunkResp.StatusCode < 300 {
			var f driveFile
			if err := json.Unmarshal(respBytes, &f); err != nil {
				return RemoteEntry{}, err
			}
			return driveFileToEntry(f), nil
		}
		return RemoteEntry{}, fmt.Errorf("chunk upload HTTP %d: %s", chunkResp.StatusCode, string(respBytes))
	}

	return RemoteEntry{}, errors.New("upload resumível terminou sem resposta final do servidor")
}

func driveFileToEntry(f driveFile) RemoteEntry {
	sz, _ := strconv.ParseInt(f.Size, 10, 64)
	modT, _ := time.Parse(time.RFC3339Nano, f.ModifiedTime)
	authorEmail, authorName := resolveAuthor(f)
	var parentID string
	if len(f.Parents) > 0 {
		parentID = f.Parents[0]
	}
	return RemoteEntry{
		ID:           f.ID,
		Name:         f.Name,
		ParentID:     parentID,
		MimeType:     f.MimeType,
		Size:         sz,
		MD5:          strings.ToLower(f.MD5Checksum),
		ModTime:      modT,
		AuthorEmail:  authorEmail,
		AuthorName:   authorName,
		CanEdit:      f.Capabilities.CanEdit,
		CanTrash:     f.Capabilities.CanTrash,
	}
}

func (c *GoogleDriveClient) TrashFile(ctx context.Context, fileID string) error {
	u := fmt.Sprintf("%s/files/%s?supportsAllDrives=true", c.apiBaseURL, url.PathEscape(fileID))
	return c.doJSON(ctx, http.MethodPatch, u, map[string]bool{"trashed": true}, nil)
}

func (c *GoogleDriveClient) WriteControlJSON(ctx context.Context, rootFolderID string, fileName string, payload []byte) error {
	return c.WriteControlSubJSON(ctx, rootFolderID, "devices", fileName, payload)
}

func (c *GoogleDriveClient) WriteControlSubJSON(ctx context.Context, rootFolderID string, subDir string, fileName string, payload []byte) error {
	cleanSub := strings.Trim(path.Clean(filepath.ToSlash(subDir)), "/")
	if cleanSub == "" || cleanSub == "." || strings.Contains(cleanSub, "..") {
		return errors.New("subdiretório de controle inválido")
	}
	if !config.IsSafeRemoteSegment(fileName) {
		return errors.New("nome de arquivo de controle inválido")
	}
	targetFolderID, err := c.EnsurePath(ctx, rootFolderID, config.ControlDirName+"/"+cleanSub)
	if err != nil {
		return err
	}
	return c.upsertJSONInParent(ctx, targetFolderID, fileName, payload)
}

func (c *GoogleDriveClient) WriteFolderProfileJSON(ctx context.Context, rootFolderID string, payload []byte) error {
	ctrlFolderID, err := c.EnsurePath(ctx, rootFolderID, config.ControlDirName)
	if err != nil {
		return err
	}
	return c.upsertJSONInParent(ctx, ctrlFolderID, "folder-config.json", payload)
}

func (c *GoogleDriveClient) upsertJSONInParent(ctx context.Context, parentID string, fileName string, payload []byte) error {
	params := url.Values{}
	params.Set("q", fmt.Sprintf("'%s' in parents and name = '%s' and trashed = false",
		escapeQueryLiteral(parentID), escapeQueryLiteral(fileName)))
	params.Set("pageSize", "1")
	params.Set("supportsAllDrives", "true")
	params.Set("includeItemsFromAllDrives", "true")
	params.Set("fields", "files(id)")

	var listResp struct {
		Files []driveFile `json:"files"`
	}
	if err := c.doJSON(ctx, http.MethodGet, c.apiBaseURL+"/files?"+params.Encode(), nil, &listResp); err != nil {
		return err
	}

	tmp, err := os.CreateTemp("", "ds-ctrl-*.json")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return err
	}
	_ = tmp.Close()

	existingID := ""
	if len(listResp.Files) > 0 {
		existingID = listResp.Files[0].ID
	}
	_, err = c.UploadFile(ctx, tmpPath, fileName, parentID, existingID, "", "", "", config.MaxUploadBytes, nil)
	return err
}

func (c *GoogleDriveClient) downloadSmallControlFile(ctx context.Context, fileID string) ([]byte, bool) {
	u := fmt.Sprintf("%s/files/%s?alt=media&supportsAllDrives=true", c.apiBaseURL, url.PathEscape(fileID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, false
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false
	}
	b, readErr := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if readErr != nil {
		return nil, false
	}
	return b, true
}

func (c *GoogleDriveClient) ListControlJSONs(ctx context.Context, rootFolderID string) (map[string][]byte, error) {
	return c.ListControlSubJSONs(ctx, rootFolderID, "devices")
}

func (c *GoogleDriveClient) ListControlSubJSONs(ctx context.Context, rootFolderID string, subDir string) (map[string][]byte, error) {
	cleanSub := strings.Trim(path.Clean(filepath.ToSlash(subDir)), "/")
	if cleanSub == "" || cleanSub == "." || strings.Contains(cleanSub, "..") {
		return nil, nil
	}
	currID, ok, err := c.findChildFolder(ctx, rootFolderID, config.ControlDirName)
	if err != nil || !ok {
		return nil, err
	}
	for _, seg := range strings.Split(cleanSub, "/") {
		if seg == "" || seg == "." {
			continue
		}
		nextID, found, fErr := c.findChildFolder(ctx, currID, seg)
		if fErr != nil || !found {
			return nil, fErr
		}
		currID = nextID
	}
	children, err := c.listChildren(ctx, currID)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(children))
	var outMu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)

	for _, ch := range children {
		if !strings.HasSuffix(ch.Name, ".json") || !config.IsSafeRemoteSegment(ch.Name) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(file driveFile) {
			defer wg.Done()
			defer func() { <-sem }()
			if b, ok := c.downloadSmallControlFile(ctx, file.ID); ok {
				outMu.Lock()
				out[file.Name] = b
				outMu.Unlock()
			}
		}(ch)
	}
	wg.Wait()
	return out, nil
}

// GetStartPageToken obtém o token inicial da Google Drive Changes API v3 para delta-sync leve.
func (c *GoogleDriveClient) GetStartPageToken(ctx context.Context) (string, error) {
	u := c.apiBaseURL + "/changes/startPageToken?supportsAllDrives=true"
	var resp struct {
		StartPageToken string `json:"startPageToken"`
	}
	if err := c.doJSON(ctx, http.MethodGet, u, nil, &resp); err != nil {
		return "", err
	}
	return strings.TrimSpace(resp.StartPageToken), nil
}

// HasChanges consulta a Google Drive Changes API v3 com pageSize=1 (~80 ms) para detectar se houve
// qualquer alteração remota desde pageToken, evitando ListTree completo quando nada mudou na nuvem.
func (c *GoogleDriveClient) HasChanges(ctx context.Context, pageToken string) (bool, string, error) {
	token := strings.TrimSpace(pageToken)
	if token == "" {
		nextTok, err := c.GetStartPageToken(ctx)
		if err != nil {
			return true, "", err
		}
		return true, nextTok, nil
	}

	changed := false
	curr := token
	for page := 0; page < 5; page++ {
		params := url.Values{}
		params.Set("pageToken", curr)
		params.Set("pageSize", "100")
		params.Set("includeItemsFromAllDrives", "true")
		params.Set("supportsAllDrives", "true")
		params.Set("fields", "nextPageToken,newStartPageToken,changes(fileId)")

		var resp struct {
			NextPageToken     string `json:"nextPageToken"`
			NewStartPageToken string `json:"newStartPageToken"`
			Changes           []struct {
				FileID string `json:"fileId"`
			} `json:"changes"`
		}
		if err := c.doJSON(ctx, http.MethodGet, c.apiBaseURL+"/changes?"+params.Encode(), nil, &resp); err != nil {
			return true, "", err
		}
		if len(resp.Changes) > 0 {
			changed = true
		}
		if resp.NewStartPageToken != "" {
			return changed, strings.TrimSpace(resp.NewStartPageToken), nil
		}
		if resp.NextPageToken == "" {
			return changed, curr, nil
		}
		curr = resp.NextPageToken
	}
	return changed, curr, nil
}

func (c *GoogleDriveClient) DiscoverDriveSyncFolders(ctx context.Context) ([]config.DiscoveredRemoteFolder, error) {
	queries := []string{
		fmt.Sprintf("name = '%s' and mimeType = '%s' and trashed = false", escapeQueryLiteral(config.ControlDirName), folderMimeType),
		fmt.Sprintf("mimeType = '%s' and trashed = false and properties has { key='ds_folder_kind' and value='master' }", folderMimeType),
		fmt.Sprintf("mimeType = '%s' and trashed = false and properties has { key='ds_folder_kind' and value='personal' }", folderMimeType),
	}

	rootIDs := make(map[string]struct{})
	for i, q := range queries {
		params := url.Values{}
		params.Set("q", q)
		params.Set("pageSize", "100")
		params.Set("supportsAllDrives", "true")
		params.Set("includeItemsFromAllDrives", "true")
		params.Set("fields", "files(id,parents)")
		var resp struct {
			Files []driveFile `json:"files"`
		}
		if err := c.doJSON(ctx, http.MethodGet, c.apiBaseURL+"/files?"+params.Encode(), nil, &resp); err != nil {
			continue
		}
		for _, f := range resp.Files {
			if i == 0 {
				for _, p := range f.Parents {
					if p != "" {
						rootIDs[p] = struct{}{}
					}
				}
			} else if f.ID != "" {
				rootIDs[f.ID] = struct{}{}
			}
		}
	}

	out := make([]config.DiscoveredRemoteFolder, 0, len(rootIDs))
	for rootID := range rootIDs {
		meta, err := c.GetFolderMeta(ctx, rootID)
		if err != nil {
			continue
		}
		item := config.DiscoveredRemoteFolder{
			RemoteFolderID:   meta.ID,
			RemoteFolderName: meta.Name,
			Kind:             meta.Kind,
			ShortCode:        meta.JoinCode,
			OwnerEmail:       meta.OwnerEmail,
			OwnerName:        meta.OwnerName,
			CanWrite:         meta.CanWrite,
			OnRemoteDelete:   config.RemoteDeleteKeepLocal,
			OnLocalDelete:    config.LocalDeleteIgnore,
			Direction:        config.DirectionBidirectional,
		}
		if !meta.CanWrite {
			item.Direction = config.DirectionReceiveOnly
		}

		if ctrlID, ok, _ := c.findChildFolder(ctx, rootID, config.ControlDirName); ok {
			if children, listErr := c.listChildren(ctx, ctrlID); listErr == nil {
				for _, ch := range children {
					if ch.Name == "folder-config.json" {
						if b, ok := c.downloadSmallControlFile(ctx, ch.ID); ok {
							var prof config.DiscoveredRemoteFolder
							if json.Unmarshal(b, &prof) == nil {
								if prof.Kind != "" {
									item.Kind = prof.Kind
								}
								if prof.RemoteFolderName != "" {
									item.RemoteFolderName = prof.RemoteFolderName
								}
								if prof.ShortCode != "" && item.ShortCode == "" {
									item.ShortCode = prof.ShortCode
								}
								if prof.OnRemoteDelete != "" {
									item.OnRemoteDelete = prof.OnRemoteDelete
								}
								if prof.OnLocalDelete != "" {
									item.OnLocalDelete = prof.OnLocalDelete
								}
								if prof.SenderPolicy != nil {
									item.SenderPolicy = prof.SenderPolicy
								}
							}
						}
					}
				}
			}
		}

		if rawDevs, _ := c.ListControlJSONs(ctx, rootID); len(rawDevs) > 0 {
			seenNames := make(map[string]struct{})
			for _, b := range rawDevs {
				var dev config.DeviceRegistration
				if json.Unmarshal(b, &dev) == nil && dev.DeviceID != "" {
					item.Devices = append(item.Devices, dev)
					if dev.DeviceName != "" {
						seenNames[dev.DeviceName] = struct{}{}
					}
				}
			}
			for name := range seenNames {
				item.DeviceNames = append(item.DeviceNames, name)
			}
			sort.Strings(item.DeviceNames)
		}
		if item.DeviceNames == nil {
			item.DeviceNames = []string{}
		}
		out = append(out, item)
	}

	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].RemoteFolderName) < strings.ToLower(out[j].RemoteFolderName)
	})
	return out, nil
}

func escapeQueryLiteral(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return s
}
