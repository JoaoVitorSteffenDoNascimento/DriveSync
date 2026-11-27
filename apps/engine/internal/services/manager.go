package services

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
)

const (
	kvExternalServicesEnc = "external_services_enc"
	kvWebhooksEnc         = "webhooks_enc_v1"
)

// Manager gerencia conectores externos multi-serviços, webhooks e descoberta rclone/LAN.
type Manager struct {
	mu         sync.Mutex
	store      *db.Store
	dataDir    string
	httpClient *http.Client
}

func NewManager(store *db.Store, dataDir string) *Manager {
	return &Manager{
		store:   store,
		dataDir: dataDir,
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (m *Manager) loadOrCreateMasterKey() ([]byte, error) {
	keyPath := filepath.Join(m.dataDir, ".vault.key")
	raw, err := os.ReadFile(keyPath)
	if err == nil && len(raw) == 32 {
		return raw, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(m.dataDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func (m *Manager) seal(plain []byte) ([]byte, error) {
	key, err := m.loadOrCreateMasterKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func (m *Manager) open(sealed []byte) ([]byte, error) {
	key, err := m.loadOrCreateMasterKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(sealed) < ns {
		return nil, errors.New("dados cifrados de serviços externos corrompidos")
	}
	return gcm.Open(nil, sealed[:ns], sealed[ns:], nil)
}

func maskHint(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return "****"
	}
	return s[:2] + "****" + s[len(s)-2:]
}

func toPublic(c config.ExternalServiceConfig) config.ExternalServicePublic {
	return config.ExternalServicePublic{
		ID:            c.ID,
		Provider:      c.Provider,
		Name:          c.Name,
		Endpoint:      c.Endpoint,
		Region:        c.Region,
		Bucket:        c.Bucket,
		Username:      c.Username,
		AccessKeyHint: maskHint(c.AccessKey),
		HasSecret:     strings.TrimSpace(c.Secret) != "",
		RemotePath:    c.RemotePath,
		Port:          c.Port,
		Enabled:       c.Enabled,
		LastTestOK:    c.LastTestOK,
		LastTestMsg:   c.LastTestMsg,
		LastTestedAt:  c.LastTestedAt,
		CreatedAt:     c.CreatedAt,
	}
}

func (m *Manager) loadAllLocked() ([]config.ExternalServiceConfig, error) {
	enc, ok, err := m.store.GetKV(kvExternalServicesEnc)
	if err != nil || !ok {
		return []config.ExternalServiceConfig{}, err
	}
	plain, err := m.open(enc)
	if err != nil {
		return nil, err
	}
	var list []config.ExternalServiceConfig
	if err := json.Unmarshal(plain, &list); err != nil {
		return nil, err
	}
	if list == nil {
		list = []config.ExternalServiceConfig{}
	}
	return list, nil
}

func (m *Manager) saveAllLocked(list []config.ExternalServiceConfig) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	enc, err := m.seal(raw)
	if err != nil {
		return err
	}
	return m.store.SetKV(kvExternalServicesEnc, enc)
}

func normalizeProvider(p string) string {
	return strings.ToLower(strings.TrimSpace(p))
}

func isSupportedProvider(p string) bool {
	switch p {
	case "gitlab", "s3", "webdav", "dropbox", "onedrive", "sftp_lan":
		return true
	default:
		return false
	}
}

// ListExternalPublic retorna todos os conectores configurados sem expor tokens ou senhas.
func (m *Manager) ListExternalPublic() ([]config.ExternalServicePublic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list, err := m.loadAllLocked()
	if err != nil {
		return nil, err
	}
	out := make([]config.ExternalServicePublic, 0, len(list))
	for _, item := range list {
		out = append(out, toPublic(item))
	}
	return out, nil
}

// UpsertExternal cria ou atualiza um conector externo cifrando as credenciais em AES-256-GCM.
func (m *Manager) UpsertExternal(in config.ExternalServiceConfig) (config.ExternalServicePublic, error) {
	in.Provider = normalizeProvider(in.Provider)
	if !isSupportedProvider(in.Provider) {
		return config.ExternalServicePublic{}, fmt.Errorf("provedor não suportado: %q (use gitlab, s3, webdav, dropbox, onedrive ou sftp_lan)", in.Provider)
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = strings.ToUpper(in.Provider)
	}
	in.Endpoint = strings.TrimSpace(in.Endpoint)
	in.Region = strings.TrimSpace(in.Region)
	in.Bucket = strings.TrimSpace(in.Bucket)
	in.Username = strings.TrimSpace(in.Username)
	in.AccessKey = strings.TrimSpace(in.AccessKey)
	in.Secret = strings.TrimSpace(in.Secret)
	in.RemotePath = strings.TrimSpace(in.RemotePath)

	m.mu.Lock()
	defer m.mu.Unlock()

	list, err := m.loadAllLocked()
	if err != nil {
		return config.ExternalServicePublic{}, err
	}

	now := time.Now().Format(time.RFC3339)
	if in.ID == "" {
		in.ID = config.NewID()
		in.CreatedAt = now
		if !in.Enabled {
			in.Enabled = true
		}
		list = append(list, in)
	} else {
		found := false
		for i, existing := range list {
			if existing.ID == in.ID {
				// Preserva credenciais anteriores se a edição não informar novo valor
				if in.Secret == "" {
					in.Secret = existing.Secret
				}
				if in.AccessKey == "" {
					in.AccessKey = existing.AccessKey
				}
				if in.CreatedAt == "" {
					in.CreatedAt = existing.CreatedAt
				}
				if in.LastTestedAt == "" {
					in.LastTestOK = existing.LastTestOK
					in.LastTestMsg = existing.LastTestMsg
					in.LastTestedAt = existing.LastTestedAt
				}
				list[i] = in
				found = true
				break
			}
		}
		if !found {
			if in.CreatedAt == "" {
				in.CreatedAt = now
			}
			list = append(list, in)
		}
	}

	if err := m.saveAllLocked(list); err != nil {
		return config.ExternalServicePublic{}, err
	}
	return toPublic(in), nil
}

// DeleteExternal remove um conector externo pelo ID.
func (m *Manager) DeleteExternal(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	list, err := m.loadAllLocked()
	if err != nil {
		return err
	}
	filtered := make([]config.ExternalServiceConfig, 0, len(list))
	for _, item := range list {
		if item.ID != id {
			filtered = append(filtered, item)
		}
	}
	return m.saveAllLocked(filtered)
}

// TestExternal executa um teste real de conectividade (HTTP/TCP) para o provedor especificado.
func (m *Manager) TestExternal(ctx context.Context, cfg config.ExternalServiceConfig) config.ExternalServiceTestResult {
	cfg.Provider = normalizeProvider(cfg.Provider)

	// Se foi passado ID sem segredo, mescla com a configuração salva
	if cfg.ID != "" {
		m.mu.Lock()
		if list, err := m.loadAllLocked(); err == nil {
			for _, ex := range list {
				if ex.ID == cfg.ID {
					if cfg.Provider == "" {
						cfg.Provider = ex.Provider
					}
					if cfg.Endpoint == "" {
						cfg.Endpoint = ex.Endpoint
					}
					if cfg.Region == "" {
						cfg.Region = ex.Region
					}
					if cfg.Bucket == "" {
						cfg.Bucket = ex.Bucket
					}
					if cfg.Username == "" {
						cfg.Username = ex.Username
					}
					if cfg.AccessKey == "" {
						cfg.AccessKey = ex.AccessKey
					}
					if cfg.Secret == "" {
						cfg.Secret = ex.Secret
					}
					if cfg.Port == 0 {
						cfg.Port = ex.Port
					}
					if cfg.RemotePath == "" {
						cfg.RemotePath = ex.RemotePath
					}
					break
				}
			}
		}
		m.mu.Unlock()
	}

	start := time.Now()
	var (
		msg   string
		items []string
		err   error
	)

	switch cfg.Provider {
	case "gitlab":
		msg, items, err = m.testGitLab(ctx, cfg)
	case "s3":
		items, err = S3ListObjectsV2(ctx, m.httpClient, cfg.Endpoint, cfg.Region, cfg.Bucket, cfg.AccessKey, cfg.Secret)
		if err == nil {
			msg = fmt.Sprintf("Bucket '%s' acessível (%d objeto(s) listado(s))", cfg.Bucket, len(items))
		}
	case "webdav":
		msg, items, err = m.testWebDAV(ctx, cfg)
	case "dropbox":
		msg, err = m.testDropbox(ctx, cfg)
	case "onedrive":
		msg, err = m.testOneDrive(ctx, cfg)
	case "sftp_lan":
		msg, err = m.testSFTPLAN(ctx, cfg)
	default:
		err = fmt.Errorf("provedor não suportado: %q", cfg.Provider)
	}

	res := config.ExternalServiceTestResult{
		OK:        err == nil,
		Provider:  cfg.Provider,
		LatencyMs: time.Since(start).Milliseconds(),
		Items:     items,
	}
	if err != nil {
		res.Message = err.Error()
	} else {
		res.Message = msg
	}

	// Atualiza status do último teste no registro salvo (se existir)
	if cfg.ID != "" {
		m.mu.Lock()
		if list, loadErr := m.loadAllLocked(); loadErr == nil {
			changed := false
			for i := range list {
				if list[i].ID == cfg.ID {
					list[i].LastTestOK = res.OK
					list[i].LastTestMsg = res.Message
					list[i].LastTestedAt = time.Now().Format(time.RFC3339)
					changed = true
					break
				}
			}
			if changed {
				_ = m.saveAllLocked(list)
			}
		}
		m.mu.Unlock()
	}

	return res
}

func (m *Manager) testGitLab(ctx context.Context, cfg config.ExternalServiceConfig) (string, []string, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	if base == "" {
		base = "https://gitlab.com"
	}
	token := strings.TrimSpace(cfg.Secret)
	if token == "" {
		return "", nil, errors.New("informe o Private Token do GitLab")
	}

	reqUser, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v4/user", nil)
	if err != nil {
		return "", nil, err
	}
	reqUser.Header.Set("PRIVATE-TOKEN", token)
	resp, err := m.httpClient.Do(reqUser)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("GitLab HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var user struct {
		Username string `json:"username"`
		Name     string `json:"name"`
	}
	if err := json.Unmarshal(body, &user); err != nil {
		return "", nil, fmt.Errorf("resposta GitLab /user inválida: %w", err)
	}

	// Lista projetos em que o usuário é membro
	var projectNames []string
	reqProj, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v4/projects?membership=true&per_page=20", nil)
	if err == nil {
		reqProj.Header.Set("PRIVATE-TOKEN", token)
		if pResp, pErr := m.httpClient.Do(reqProj); pErr == nil {
			defer pResp.Body.Close()
			if pResp.StatusCode >= 200 && pResp.StatusCode < 300 {
				var projects []struct {
					PathWithNamespace string `json:"path_with_namespace"`
					Name              string `json:"name"`
				}
				if pBody, _ := io.ReadAll(io.LimitReader(pResp.Body, 1<<20)); json.Unmarshal(pBody, &projects) == nil {
					for _, p := range projects {
						if p.PathWithNamespace != "" {
							projectNames = append(projectNames, p.PathWithNamespace)
						} else if p.Name != "" {
							projectNames = append(projectNames, p.Name)
						}
					}
				}
			}
		}
	}

	display := config.FirstNonEmpty(user.Username, user.Name, "usuário autenticado")
	return fmt.Sprintf("Conectado ao GitLab como @%s (%d projeto(s))", display, len(projectNames)), projectNames, nil
}

type webdavMultistatus struct {
	Responses []struct {
		Href string `xml:"href"`
	} `xml:"response"`
}

func (m *Manager) testWebDAV(ctx context.Context, cfg config.ExternalServiceConfig) (string, []string, error) {
	base := strings.TrimSpace(cfg.Endpoint)
	if base == "" {
		return "", nil, errors.New("informe a URL WebDAV (ex.: https://nextcloud.local/remote.php/dav/files/usuario/)")
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return "", nil, errors.New("URL WebDAV deve começar com http:// ou https://")
	}

	// 1. Tenta OPTIONS primeiro para verificar cabeçalho DAV
	optReq, err := http.NewRequestWithContext(ctx, http.MethodOptions, base, nil)
	if err != nil {
		return "", nil, err
	}
	if cfg.Username != "" || cfg.Secret != "" {
		optReq.SetBasicAuth(cfg.Username, cfg.Secret)
	}
	davCaps := ""
	if optResp, optErr := m.httpClient.Do(optReq); optErr == nil {
		davCaps = optResp.Header.Get("DAV")
		_, _ = io.Copy(io.Discard, io.LimitReader(optResp.Body, 4096))
		_ = optResp.Body.Close()
	}

	// 2. PROPFIND Depth: 1 para validar leitura e listar itens
	const propfindBody = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:displayname/><d:getcontentlength/><d:resourcetype/></d:prop></d:propfind>`
	pfReq, err := http.NewRequestWithContext(ctx, "PROPFIND", base, strings.NewReader(propfindBody))
	if err != nil {
		return "", nil, err
	}
	pfReq.Header.Set("Depth", "1")
	pfReq.Header.Set("Content-Type", "application/xml; charset=utf-8")
	if cfg.Username != "" || cfg.Secret != "" {
		pfReq.SetBasicAuth(cfg.Username, cfg.Secret)
	}
	pfResp, err := m.httpClient.Do(pfReq)
	if err != nil {
		return "", nil, err
	}
	defer pfResp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(pfResp.Body, 2<<20))
	if pfResp.StatusCode != http.StatusMultiStatus && (pfResp.StatusCode < 200 || pfResp.StatusCode >= 300) {
		return "", nil, fmt.Errorf("WebDAV PROPFIND HTTP %d", pfResp.StatusCode)
	}

	var ms webdavMultistatus
	var items []string
	if err := xml.Unmarshal(raw, &ms); err == nil {
		for _, r := range ms.Responses {
			href := strings.TrimSpace(r.Href)
			if href != "" {
				items = append(items, href)
			}
		}
	}
	extra := ""
	if davCaps != "" {
		extra = fmt.Sprintf(" [DAV %s]", davCaps)
	}
	return fmt.Sprintf("WebDAV acessível%s (%d entrada(s) em Depth:1)", extra, len(items)), items, nil
}

func (m *Manager) testDropbox(ctx context.Context, cfg config.ExternalServiceConfig) (string, error) {
	token := strings.TrimSpace(cfg.Secret)
	if token == "" {
		return "", errors.New("informe o Access Token do Dropbox")
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = "https://api.dropboxapi.com/2/users/get_current_account"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Dropbox HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var acc struct {
		Email string `json:"email"`
		Name  struct {
			DisplayName string `json:"display_name"`
		} `json:"name"`
	}
	_ = json.Unmarshal(body, &acc)
	who := config.FirstNonEmpty(acc.Email, acc.Name.DisplayName, "conta autenticada")
	return fmt.Sprintf("Conectado ao Dropbox (%s)", who), nil
}

func (m *Manager) testOneDrive(ctx context.Context, cfg config.ExternalServiceConfig) (string, error) {
	token := strings.TrimSpace(cfg.Secret)
	if token == "" {
		return "", errors.New("informe o Access Token do Microsoft OneDrive")
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = "https://graph.microsoft.com/v1.0/me/drive"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("OneDrive HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var driveInfo struct {
		DriveType string `json:"driveType"`
		Owner     struct {
			User struct {
				DisplayName string `json:"displayName"`
			} `json:"user"`
		} `json:"owner"`
	}
	_ = json.Unmarshal(body, &driveInfo)
	who := config.FirstNonEmpty(driveInfo.Owner.User.DisplayName, driveInfo.DriveType, "OneDrive")
	return fmt.Sprintf("Conectado ao OneDrive (%s)", who), nil
}

func (m *Manager) testSFTPLAN(ctx context.Context, cfg config.ExternalServiceConfig) (string, error) {
	host := strings.TrimSpace(cfg.Endpoint)
	if host == "" {
		return "", errors.New("informe o host/IP do servidor SFTP/LAN")
	}
	port := cfg.Port
	if port <= 0 || port > 65535 {
		port = 22
	}
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", fmt.Errorf("falha ao conectar TCP em %s: %w", addr, err)
	}
	defer conn.Close()

	// Tenta ler banner SSH opcional sem travar
	_ = conn.SetReadDeadline(time.Now().Add(800 * time.Millisecond))
	buf := make([]byte, 128)
	n, _ := conn.Read(buf)
	banner := strings.TrimSpace(string(buf[:n]))
	if strings.HasPrefix(banner, "SSH-") {
		return fmt.Sprintf("Servidor SFTP acessível em %s (%s)", addr, banner), nil
	}
	return fmt.Sprintf("Conexão TCP estabelecida em %s (caminho: %s)", addr, config.FirstNonEmpty(cfg.RemotePath, "/")), nil
}

// --- Webhooks ---

func (m *Manager) loadWebhooksLocked() ([]config.WebhookConfig, error) {
	enc, ok, err := m.store.GetKV(kvWebhooksEnc)
	if err != nil || !ok {
		return []config.WebhookConfig{}, err
	}
	plain, err := m.open(enc)
	if err != nil {
		return nil, err
	}
	var list []config.WebhookConfig
	if err := json.Unmarshal(plain, &list); err != nil {
		return nil, err
	}
	if list == nil {
		list = []config.WebhookConfig{}
	}
	return list, nil
}

func (m *Manager) saveWebhooksLocked(list []config.WebhookConfig) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	enc, err := m.seal(raw)
	if err != nil {
		return err
	}
	return m.store.SetKV(kvWebhooksEnc, enc)
}

func (m *Manager) ListWebhooks() ([]config.WebhookConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loadWebhooksLocked()
}

func validateHTTPURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("URL do webhook inválida (use http:// ou https://)")
	}
	return nil
}

func (m *Manager) UpsertWebhook(in config.WebhookConfig) (config.WebhookConfig, error) {
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	switch in.Provider {
	case "discord", "slack", "telegram", "custom":
	case "":
		in.Provider = "custom"
	default:
		return config.WebhookConfig{}, fmt.Errorf("provedor de webhook inválido: %q", in.Provider)
	}
	in.URL = strings.TrimSpace(in.URL)
	if err := validateHTTPURL(in.URL); err != nil {
		return config.WebhookConfig{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = "Webhook " + strings.ToUpper(in.Provider)
	}
	if in.Events == nil {
		in.Events = []string{"sync", "conflict", "error"}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	list, err := m.loadWebhooksLocked()
	if err != nil {
		return config.WebhookConfig{}, err
	}
	if in.ID == "" {
		in.ID = config.NewID()
		in.CreatedAt = time.Now().Format(time.RFC3339)
		list = append(list, in)
	} else {
		found := false
		for i, ex := range list {
			if ex.ID == in.ID {
				if in.CreatedAt == "" {
					in.CreatedAt = ex.CreatedAt
				}
				list[i] = in
				found = true
				break
			}
		}
		if !found {
			if in.CreatedAt == "" {
				in.CreatedAt = time.Now().Format(time.RFC3339)
			}
			list = append(list, in)
		}
	}
	if err := m.saveWebhooksLocked(list); err != nil {
		return config.WebhookConfig{}, err
	}
	return in, nil
}

func (m *Manager) DeleteWebhook(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	list, err := m.loadWebhooksLocked()
	if err != nil {
		return err
	}
	filtered := make([]config.WebhookConfig, 0, len(list))
	for _, item := range list {
		if item.ID != id {
			filtered = append(filtered, item)
		}
	}
	return m.saveWebhooksLocked(filtered)
}

func buildWebhookPayload(provider, chatID, eventType, title, body string) map[string]any {
	now := time.Now().UTC().Format(time.RFC3339)
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "discord":
		return map[string]any{
			"content": fmt.Sprintf("**%s**\n%s", title, body),
			"embeds": []map[string]any{
				{
					"title":       title,
					"description": body,
					"color":       3447003,
					"timestamp":   now,
					"footer":      map[string]string{"text": "DriveSync • " + eventType},
				},
			},
		}
	case "slack":
		return map[string]any{
			"text": fmt.Sprintf("*%s*\n%s", title, body),
			"blocks": []map[string]any{
				{
					"type": "section",
					"text": map[string]string{
						"type": "mrkdwn",
						"text": fmt.Sprintf("*%s*\n%s\n_`%s`_", title, body, eventType),
					},
				},
			},
		}
	case "telegram":
		payload := map[string]any{
			"text":       fmt.Sprintf("*%s*\n%s", title, body),
			"parse_mode": "Markdown",
		}
		if strings.TrimSpace(chatID) != "" {
			payload["chat_id"] = strings.TrimSpace(chatID)
		}
		return payload
	default:
		return map[string]any{
			"source":    "DriveSync",
			"event":     eventType,
			"title":     title,
			"body":      body,
			"timestamp": now,
		}
	}
}

func (m *Manager) sendWebhook(ctx context.Context, wh config.WebhookConfig, eventType, title, body string) error {
	if err := validateHTTPURL(wh.URL); err != nil {
		return err
	}
	raw, err := json.Marshal(buildWebhookPayload(wh.Provider, wh.ChatID, eventType, title, body))
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wh.URL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "DriveSync/"+config.AppVersion)
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook HTTP %d", resp.StatusCode)
	}
	return nil
}

// TestWebhook envia uma notificação de teste síncrona para o webhook fornecido (ou salvo por ID).
func (m *Manager) TestWebhook(ctx context.Context, wh config.WebhookConfig) error {
	if wh.ID != "" && strings.TrimSpace(wh.URL) == "" {
		m.mu.Lock()
		if list, err := m.loadWebhooksLocked(); err == nil {
			for _, item := range list {
				if item.ID == wh.ID {
					wh = item
					break
				}
			}
		}
		m.mu.Unlock()
	}
	return m.sendWebhook(ctx, wh, "test", "DriveSync — Teste de Webhook", "Integração de notificações ativa e funcionando.")
}

func webhookMatchesEvent(events []string, eventType string) bool {
	if len(events) == 0 {
		return true
	}
	evLower := strings.ToLower(strings.TrimSpace(eventType))
	for _, e := range events {
		norm := strings.ToLower(strings.TrimSpace(e))
		if norm == "*" || norm == "all" || norm == evLower {
			return true
		}
	}
	return false
}

// NotifyAsync dispara notificações em background para todos os webhooks habilitados que assinam eventType.
func (m *Manager) NotifyAsync(eventType, title, body string) {
	list, err := m.ListWebhooks()
	if err != nil || len(list) == 0 {
		return
	}
	for _, wh := range list {
		if !wh.Enabled || !webhookMatchesEvent(wh.Events, eventType) {
			continue
		}
		go func(target config.WebhookConfig) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			_ = m.sendWebhook(ctx, target, eventType, title, body)
		}(wh)
	}
}

// --- Rclone Auto Discovery (sem expor tokens) ---

func resolveRcloneConfPath() string {
	if override := strings.TrimSpace(os.Getenv("RCLONE_CONFIG")); override != "" {
		return override
	}
	if cfgDir, err := os.UserConfigDir(); err == nil {
		p := filepath.Join(cfgDir, "rclone", "rclone.conf")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "rclone", "rclone.conf")
	}
	return ""
}

// ParseRcloneConf lê o conteúdo de um rclone.conf e retorna apenas nome, tipo e scope (NUNCA tokens/segredos).
func ParseRcloneConf(raw string) []config.RcloneRemoteInfo {
	var (
		order   []string
		byName  = make(map[string]*config.RcloneRemoteInfo)
		current string
	)
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			name := strings.TrimSpace(line[1 : len(line)-1])
			if name == "" {
				current = ""
				continue
			}
			current = name
			if _, exists := byName[name]; !exists {
				order = append(order, name)
				byName[name] = &config.RcloneRemoteInfo{Name: name}
			}
			continue
		}
		if current == "" {
			continue
		}
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:idx]))
		v := strings.TrimSpace(line[idx+1:])
		switch k {
		case "type":
			byName[current].Type = v
		case "scope":
			byName[current].Scope = v
		}
	}
	out := make([]config.RcloneRemoteInfo, 0, len(order))
	for _, name := range order {
		info := byName[name]
		if info.Type == "" {
			info.Type = "unknown"
		}
		out = append(out, *info)
	}
	return out
}

// ListRcloneRemotes lê automaticamente o arquivo rclone.conf do usuário, listando remotes sem segredos.
func ListRcloneRemotes() ([]config.RcloneRemoteInfo, string, error) {
	confPath := resolveRcloneConfPath()
	if confPath == "" {
		return []config.RcloneRemoteInfo{}, "", nil
	}
	raw, err := os.ReadFile(confPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []config.RcloneRemoteInfo{}, confPath, nil
		}
		return []config.RcloneRemoteInfo{}, confPath, err
	}
	return ParseRcloneConf(string(raw)), confPath, nil
}

// --- LAN & Mesh VPN Detection ---

var cgnatRange = func() *net.IPNet {
	_, cidr, _ := net.ParseCIDR("100.64.0.0/10")
	return cidr
}()

// DetectNetworkInterfaces retorna interfaces IPv4 ativas da LAN e detecta Tailscale/ZeroTier automaticamente.
func DetectNetworkInterfaces() []config.NetworkInterfaceInfo {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []config.NetworkInterfaceInfo{}
	}
	var out []config.NetworkInterfaceInfo
	seenIP := make(map[string]struct{})
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		nameLower := strings.ToLower(iface.Name)
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil {
				continue
			}
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsLinkLocalMulticast() {
				continue
			}
			ipStr := ip4.String()
			if _, dup := seenIP[ipStr]; dup {
				continue
			}
			seenIP[ipStr] = struct{}{}

			kind := "lan"
			isMesh := false
			isCGNAT := cgnatRange != nil && cgnatRange.Contains(ip4)
			switch {
			case strings.Contains(nameLower, "tailscale") || (isCGNAT && (strings.HasPrefix(nameLower, "utun") || strings.HasPrefix(nameLower, "ts") || strings.Contains(nameLower, "tun"))):
				kind = "tailscale"
				isMesh = true
			case strings.HasPrefix(nameLower, "zt") || strings.Contains(nameLower, "zerotier"):
				kind = "zerotier"
				isMesh = true
			case isCGNAT:
				kind = "tailscale"
				isMesh = true
			case strings.HasPrefix(nameLower, "wg") || strings.HasPrefix(nameLower, "tun") || strings.HasPrefix(nameLower, "utun"):
				kind = "vpn"
				isMesh = true
			}

			out = append(out, config.NetworkInterfaceInfo{
				Name:   iface.Name,
				IP:     ipStr,
				Kind:   kind,
				IsMesh: isMesh,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsMesh != out[j].IsMesh {
			return !out[i].IsMesh // LAN primeiro, depois Mesh VPN
		}
		return out[i].IP < out[j].IP
	})
	return out
}

// ConnectedStatuses gera itens para o resumo de serviços no DaemonSnapshot.
func (m *Manager) ConnectedStatuses() []config.ConnectedServiceStatus {
	var out []config.ConnectedServiceStatus
	if list, err := m.ListExternalPublic(); err == nil {
		for _, svc := range list {
			cat := "cloud"
			if svc.Provider == "gitlab" {
				cat = "git"
			} else if svc.Provider == "sftp_lan" {
				cat = "network"
			}
			detail := config.FirstNonEmpty(svc.LastTestMsg, svc.Endpoint, svc.Bucket, strings.ToUpper(svc.Provider))
			out = append(out, config.ConnectedServiceStatus{
				ID:        "ext_" + svc.ID,
				Name:      svc.Name,
				Category:  cat,
				Connected: svc.Enabled && svc.LastTestOK,
				Available: true,
				Detail:    detail,
			})
		}
	}
	if remotes, _, err := ListRcloneRemotes(); err == nil && len(remotes) > 0 {
		names := make([]string, 0, len(remotes))
		for _, r := range remotes {
			names = append(names, fmt.Sprintf("%s (%s)", r.Name, r.Type))
		}
		out = append(out, config.ConnectedServiceStatus{
			ID:        "rclone_auto",
			Name:      "Rclone Remotes",
			Category:  "backup",
			Connected: true,
			Available: true,
			Detail:    fmt.Sprintf("%d remote(s): %s", len(remotes), strings.Join(names, ", ")),
		})
	}
	if webhooks, err := m.ListWebhooks(); err == nil && len(webhooks) > 0 {
		active := 0
		for _, w := range webhooks {
			if w.Enabled {
				active++
			}
		}
		out = append(out, config.ConnectedServiceStatus{
			ID:        "webhooks",
			Name:      "Webhooks (Discord/Slack/Telegram)",
			Category:  "notifications",
			Connected: active > 0,
			Available: true,
			Detail:    fmt.Sprintf("%d ativo(s) de %d configurado(s)", active, len(webhooks)),
		})
	}
	return out
}
