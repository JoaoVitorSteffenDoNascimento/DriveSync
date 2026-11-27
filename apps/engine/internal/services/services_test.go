package services

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
)

func newTestServicesManager(t *testing.T) (*Manager, *db.Store) {
	t.Helper()
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "services.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewManager(store, tmp), store
}

func TestExternalServicesPersistenceAndNoSecretLeak(t *testing.T) {
	mgr, _ := newTestServicesManager(t)

	pub, err := mgr.UpsertExternal(config.ExternalServiceConfig{
		Provider:  "s3",
		Name:      "Meu R2",
		Endpoint:  "https://example.r2.cloudflarestorage.com",
		Region:    "auto",
		Bucket:    "jogos-backup",
		AccessKey: "AKIA1234567890",
		Secret:    "super-segredo-ultra-confidencial",
		Enabled:   true,
	})
	if err != nil {
		t.Fatalf("UpsertExternal: %v", err)
	}
	if !pub.HasSecret {
		t.Fatal("esperava HasSecret=true")
	}
	if strings.Contains(pub.AccessKeyHint, "123456") {
		t.Fatalf("AccessKeyHint não deveria expor o meio da chave: %q", pub.AccessKeyHint)
	}

	rawPub, _ := json.Marshal(pub)
	if strings.Contains(string(rawPub), "super-segredo-ultra-confidencial") {
		t.Fatal("ExternalServicePublic vazou o segredo!")
	}

	// Atualização sem enviar novo segredo deve preservar o segredo salvo
	pub2, err := mgr.UpsertExternal(config.ExternalServiceConfig{
		ID:       pub.ID,
		Provider: "s3",
		Name:     "Meu R2 Renomeado",
		Endpoint: pub.Endpoint,
		Region:   pub.Region,
		Bucket:   pub.Bucket,
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("UpsertExternal update: %v", err)
	}
	if !pub2.HasSecret || pub2.Name != "Meu R2 Renomeado" {
		t.Fatalf("esperava preservar segredo e atualizar nome: %+v", pub2)
	}

	list, err := mgr.ListExternalPublic()
	if err != nil || len(list) != 1 {
		t.Fatalf("esperava 1 serviço listado, obtido %d (err=%v)", len(list), err)
	}

	if err := mgr.DeleteExternal(pub.ID); err != nil {
		t.Fatalf("DeleteExternal: %v", err)
	}
	listAfter, _ := mgr.ListExternalPublic()
	if len(listAfter) != 0 {
		t.Fatalf("esperava 0 serviços após delete, obtido %d", len(listAfter))
	}
}

func TestGitLabConnector(t *testing.T) {
	mgr, _ := newTestServicesManager(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "glpat-valid-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v4/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"username": "brendha", "name": "Brendha"})
		case "/api/v4/projects":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"path_with_namespace": "brendha/drivesync", "name": "drivesync"},
				{"path_with_namespace": "equipe/portal", "name": "portal"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	res := mgr.TestExternal(context.Background(), config.ExternalServiceConfig{
		Provider: "gitlab",
		Endpoint: ts.URL,
		Secret:   "glpat-valid-token",
	})
	if !res.OK {
		t.Fatalf("esperava teste GitLab OK, erro: %s", res.Message)
	}
	if !strings.Contains(res.Message, "@brendha") || len(res.Items) != 2 {
		t.Fatalf("resposta GitLab inesperada: %+v", res)
	}
}

func TestS3SigV4ListObjectsV2(t *testing.T) {
	mgr, _ := newTestServicesManager(t)

	var gotAuth, gotAmzDate, gotPayloadHash, gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAmzDate = r.Header.Get("X-Amz-Date")
		gotPayloadHash = r.Header.Get("X-Amz-Content-Sha256")
		gotQuery = r.URL.RawQuery

		if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/") {
			http.Error(w, "bad sigv4", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Name>ps2-isos</Name>
  <KeyCount>2</KeyCount>
  <Contents><Key>games/gtasa.iso</Key><Size>4200000000</Size></Contents>
  <Contents><Key>saves/memcard.ps2</Key><Size>8388608</Size></Contents>
</ListBucketResult>`))
	}))
	defer ts.Close()

	res := mgr.TestExternal(context.Background(), config.ExternalServiceConfig{
		Provider:  "s3",
		Endpoint:  ts.URL,
		Region:    "us-east-1",
		Bucket:    "ps2-isos",
		AccessKey: "AKIAEXAMPLE",
		Secret:    "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	})
	if !res.OK {
		t.Fatalf("esperava teste S3 OK, erro: %s", res.Message)
	}
	if gotAmzDate == "" || gotPayloadHash != emptyPayloadSHA256 || !strings.Contains(gotQuery, "list-type=2") {
		t.Fatalf("headers/query SigV4 incorretos: date=%q hash=%q query=%q", gotAmzDate, gotPayloadHash, gotQuery)
	}
	if len(res.Items) != 2 || res.Items[0] != "games/gtasa.iso" {
		t.Fatalf("objetos S3 inesperados: %+v", res.Items)
	}
}

func TestWebDAVPropfindConnector(t *testing.T) {
	mgr, _ := newTestServicesManager(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "admin" || p != "secret123" {
			http.Error(w, "auth required", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("DAV", "1, 2")
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Method == "PROPFIND" {
			if r.Header.Get("Depth") != "1" {
				http.Error(w, "expected depth 1", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?>
<d:multistatus xmlns:d="DAV:">
  <d:response><d:href>/dav/</d:href></d:response>
  <d:response><d:href>/dav/ps2/god-of-war.iso</d:href></d:response>
</d:multistatus>`))
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))
	defer ts.Close()

	res := mgr.TestExternal(context.Background(), config.ExternalServiceConfig{
		Provider: "webdav",
		Endpoint: ts.URL + "/dav/",
		Username: "admin",
		Secret:   "secret123",
	})
	if !res.OK {
		t.Fatalf("esperava teste WebDAV OK, erro: %s", res.Message)
	}
	if len(res.Items) != 2 || !strings.Contains(res.Message, "DAV 1, 2") {
		t.Fatalf("resultado WebDAV inesperado: %+v", res)
	}
}

func TestSFTPLANTCPDial(t *testing.T) {
	mgr, _ := newTestServicesManager(t)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			_, _ = conn.Write([]byte("SSH-2.0-OpenSSH_9.6\r\n"))
			_ = conn.Close()
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	res := mgr.TestExternal(context.Background(), config.ExternalServiceConfig{
		Provider: "sftp_lan",
		Endpoint: host,
		Port:     port,
	})
	if !res.OK || !strings.Contains(res.Message, "SSH-2.0-OpenSSH") {
		t.Fatalf("esperava banner SSH detectado, obtido: %+v", res)
	}
}

func TestWebhooksDiscordAndCustom(t *testing.T) {
	mgr, _ := newTestServicesManager(t)

	var received []map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		received = append(received, m)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	whDiscord, err := mgr.UpsertWebhook(config.WebhookConfig{
		Name:     "Discord Dev",
		Provider: "discord",
		URL:      ts.URL + "/discord",
		Events:   []string{"sync"},
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("UpsertWebhook discord: %v", err)
	}
	if err := mgr.TestWebhook(context.Background(), whDiscord); err != nil {
		t.Fatalf("TestWebhook discord: %v", err)
	}

	whCustom, err := mgr.UpsertWebhook(config.WebhookConfig{
		Name:     "Custom Hook",
		Provider: "custom",
		URL:      ts.URL + "/custom",
		Events:   []string{"*"},
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("UpsertWebhook custom: %v", err)
	}
	if err := mgr.TestWebhook(context.Background(), whCustom); err != nil {
		t.Fatalf("TestWebhook custom: %v", err)
	}

	if len(received) != 2 {
		t.Fatalf("esperava 2 payloads recebidos, obtido %d", len(received))
	}
	if _, hasEmbeds := received[0]["embeds"]; !hasEmbeds {
		t.Fatalf("payload Discord deveria ter 'embeds': %+v", received[0])
	}
	if received[1]["source"] != "DriveSync" {
		t.Fatalf("payload Custom deveria ter source=DriveSync: %+v", received[1])
	}
}

func TestParseRcloneConfNoTokenLeak(t *testing.T) {
	raw := `
# rclone config
[gdrive]
type = drive
scope = drive
client_id = secret-client
token = {"access_token":"TOP_SECRET_TOKEN","refresh_token":"ALSO_SECRET"}

[meu-r2]
type = s3
provider = Cloudflare
secret_access_key = SUPER_SECRET_R2
`
	remotes := ParseRcloneConf(raw)
	if len(remotes) != 2 {
		t.Fatalf("esperava 2 remotes, obtido %d", len(remotes))
	}
	if remotes[0].Name != "gdrive" || remotes[0].Type != "drive" || remotes[0].Scope != "drive" {
		t.Fatalf("remote 0 inesperado: %+v", remotes[0])
	}
	if remotes[1].Name != "meu-r2" || remotes[1].Type != "s3" {
		t.Fatalf("remote 1 inesperado: %+v", remotes[1])
	}
	b, _ := json.Marshal(remotes)
	if strings.Contains(string(b), "TOP_SECRET_TOKEN") || strings.Contains(string(b), "SUPER_SECRET_R2") {
		t.Fatal("ParseRcloneConf vazou segredo do rclone.conf!")
	}
}
