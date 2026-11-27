package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/brendha/drivesync/engine/internal/config"
)

func TestGoogleDriveClientListTreeAuthorAndUploadLimit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/drive/v3/files/root-master", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":   "root-master",
			"name": "Master",
			"capabilities": map[string]bool{
				"canAddChildren": true,
				"canEdit":        true,
			},
		})
	})
	mux.HandleFunc("/drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"files": []map[string]any{
				{
					"id":           "f1",
					"name":         "contrato.pdf",
					"mimeType":     "application/pdf",
					"size":         "123",
					"md5Checksum":  "abc",
					"modifiedTime": "2026-11-17T10:00:00Z",
					"lastModifyingUser": map[string]any{
						"emailAddress": "Joao@Gmail.com",
						"displayName":  "João Silva",
					},
				},
				{
					"id":           "ctrl-dir",
					"name":         config.ControlDirName,
					"mimeType":     folderMimeType,
					"modifiedTime": "2026-11-17T10:00:00Z",
				},
			},
		})
	})
	mux.HandleFunc("/upload/drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           "uploaded-1",
			"name":         "small.txt",
			"size":         "2",
			"modifiedTime": "2026-11-17T10:05:00Z",
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cli := NewGoogleDriveClientWithBase(srv.Client(), srv.URL+"/drive/v3", srv.URL+"/upload/drive/v3")
	entries, canWrite, err := cli.ListTree(context.Background(), "root-master")
	if err != nil {
		t.Fatalf("ListTree error: %v", err)
	}
	if !canWrite {
		t.Fatal("esperava canWrite=true")
	}
	if len(entries) != 1 || entries[0].AuthorEmail != "joao@gmail.com" || entries[0].AuthorName != "João Silva" {
		t.Fatalf("entradas inesperadas: %+v", entries)
	}

	tmp := t.TempDir()
	small := filepath.Join(tmp, "small.txt")
	if err := os.WriteFile(small, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	up, err := cli.UploadFile(context.Background(), small, "small.txt", "root-master", "", "brendha@gmail.com", "Brendha", "dev-1", config.MaxUploadBytes, nil)
	if err != nil || up.ID != "uploaded-1" {
		t.Fatalf("upload pequeno falhou: err=%v up=%+v", err, up)
	}

	// Arquivo acima do limite configurado deve falhar com ErrExceedsMaxUpload
	big := filepath.Join(tmp, "big.bin")
	if err := os.WriteFile(big, []byte(strings.Repeat("a", 256)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = cli.UploadFile(context.Background(), big, "big.bin", "root-master", "", "brendha@gmail.com", "Brendha", "dev-1", 100, nil)
	if !errors.Is(err, ErrExceedsMaxUpload) {
		t.Fatalf("esperava ErrExceedsMaxUpload, obtido %v", err)
	}
}

func TestFolderInviteAndJoinCodeDiscovery(t *testing.T) {
	var patchedCode string
	var createdPerm map[string]any

	mux := http.NewServeMux()
	mux.HandleFunc("/drive/v3/files/folder-123", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			var body struct {
				Properties map[string]string `json:"properties"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			patchedCode = body.Properties["ds_join_code"]
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "folder-123"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":       "folder-123",
			"name":     "Master Time",
			"mimeType": folderMimeType,
			"owners":   []map[string]string{{"emailAddress": "brendha@gmail.com", "displayName": "Brendha"}},
			"properties": map[string]string{
				"ds_join_code":   "DS-4829-KP7M",
				"ds_folder_kind": "master",
			},
			"capabilities": map[string]bool{"canAddChildren": true, "canEdit": true},
		})
	})
	mux.HandleFunc("/drive/v3/files/folder-123/permissions", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&createdPerm)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "perm-1"})
	})
	mux.HandleFunc("/drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"files": []map[string]any{
				{
					"id":       "folder-123",
					"name":     "Master Time",
					"mimeType": folderMimeType,
					"owners":   []map[string]string{{"emailAddress": "brendha@gmail.com", "displayName": "Brendha"}},
					"properties": map[string]string{
						"ds_join_code":   "DS-4829-KP7M",
						"ds_folder_kind": "master",
					},
					"capabilities": map[string]bool{"canAddChildren": false, "canEdit": false},
				},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cli := NewGoogleDriveClientWithBase(srv.Client(), srv.URL+"/drive/v3", srv.URL+"/upload/drive/v3")
	if err := cli.SetFolderInviteMetadata(context.Background(), "folder-123", "DS-4829-KP7M", config.FolderKindMaster, "Master Time"); err != nil {
		t.Fatalf("SetFolderInviteMetadata erro: %v", err)
	}
	if patchedCode != "DS-4829-KP7M" {
		t.Fatalf("patchedCode inesperado: %q", patchedCode)
	}

	found, ok, err := cli.FindFolderByJoinCode(context.Background(), "ds-4829-kp7m")
	if err != nil || !ok || found.ID != "folder-123" || found.Kind != config.FolderKindMaster {
		t.Fatalf("FindFolderByJoinCode falhou: ok=%v err=%v found=%+v", ok, err, found)
	}

	meta, err := cli.GetFolderMeta(context.Background(), "folder-123")
	if err != nil || meta.JoinCode != "DS-4829-KP7M" || !meta.CanWrite {
		t.Fatalf("GetFolderMeta falhou: err=%v meta=%+v", err, meta)
	}

	if err := cli.ShareFolder(context.Background(), "folder-123", config.SharePermissionInput{
		AccessType: "user",
		Role:       "reader",
		Email:      "Joao@Gmail.com",
	}); err != nil {
		t.Fatalf("ShareFolder erro: %v", err)
	}
	if createdPerm["emailAddress"] != "joao@gmail.com" || createdPerm["role"] != "reader" {
		t.Fatalf("permissão inesperada: %+v", createdPerm)
	}

	discovered, err := cli.DiscoverDriveSyncFolders(context.Background())
	if err != nil {
		t.Fatalf("DiscoverDriveSyncFolders erro: %v", err)
	}
	if len(discovered) == 0 || discovered[0].RemoteFolderID != "folder-123" {
		t.Fatalf("esperava descobrir folder-123 pela propriedade ds_folder_kind, obtido %+v", discovered)
	}
}

func TestGoogleDriveClientRetryAndListFoldersPagination(t *testing.T) {
	attempts := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limit"}`))
			return
		}
		if r.URL.Query().Get("pageToken") == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"nextPageToken": "page-2",
				"files": []map[string]any{
					{"id": "dir-1", "name": "Pasta 1", "mimeType": folderMimeType},
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"files": []map[string]any{
				{"id": "dir-2", "name": "Pasta 2", "mimeType": folderMimeType},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cli := NewGoogleDriveClientWithBase(srv.Client(), srv.URL+"/drive/v3", srv.URL+"/upload/drive/v3")
	folders, err := cli.ListFolders(context.Background(), "root", false)
	if err != nil {
		t.Fatalf("ListFolders erro após retry/paginação: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("esperava 3 requisições (1x 429 + 2 páginas), obtido %d", attempts)
	}
	if len(folders) != 2 || folders[0].ID != "dir-1" || folders[1].ID != "dir-2" {
		t.Fatalf("pastas paginadas inesperadas: %+v", folders)
	}
}

func TestParallelListTreeDirCacheAndChangesDelta(t *testing.T) {
	var listQueries atomic.Int64
	changesCalls := 0

	mux := http.NewServeMux()
	mux.HandleFunc("/drive/v3/files/root-gamer", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           "root-gamer",
			"name":         "Jogos",
			"capabilities": map[string]bool{"canAddChildren": true, "canEdit": true},
		})
	})
	mux.HandleFunc("/drive/v3/files", func(w http.ResponseWriter, r *http.Request) {
		listQueries.Add(1)
		q := r.URL.Query().Get("q")
		switch {
		case strings.Contains(q, "'root-gamer' in parents"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"files": []map[string]any{
					{"id": "dir-saves", "name": "Saves", "mimeType": folderMimeType},
					{"id": "dir-bib", "name": "Biblioteca", "mimeType": folderMimeType},
				},
			})
		case strings.Contains(q, "'dir-saves' in parents"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"files": []map[string]any{
					{"id": "f-save1", "name": "joao.sav", "mimeType": "application/octet-stream", "size": "512", "modifiedTime": "2026-11-27T10:00:00Z"},
				},
			})
		case strings.Contains(q, "'dir-bib' in parents"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"files": []map[string]any{
					{"id": "f-game1", "name": "supertuxkart.iso", "mimeType": "application/octet-stream", "size": "4096", "modifiedTime": "2026-11-27T10:00:00Z"},
				},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []map[string]any{}})
		}
	})
	mux.HandleFunc("/drive/v3/changes/startPageToken", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"startPageToken": "tok-100"})
	})
	mux.HandleFunc("/drive/v3/changes", func(w http.ResponseWriter, r *http.Request) {
		changesCalls++
		if changesCalls == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"newStartPageToken": "tok-101",
				"changes":           []map[string]any{},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"newStartPageToken": "tok-102",
			"changes":           []map[string]any{{"fileId": "f-save1"}},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cli := NewGoogleDriveClientWithBase(srv.Client(), srv.URL+"/drive/v3", srv.URL+"/upload/drive/v3")

	// 1) ListTree paralelo deve coletar ambos os arquivos e popular o dirCache
	entries, canWrite, err := cli.ListTree(context.Background(), "root-gamer")
	if err != nil || !canWrite || len(entries) != 2 {
		t.Fatalf("ListTree paralelo falhou: err=%v canWrite=%v entries=%+v", err, canWrite, entries)
	}

	// 2) EnsurePath para "Saves" deve acertar o dirCache sem nenhuma chamada HTTP extra!
	beforeQueries := listQueries.Load()
	gotID, err := cli.EnsurePath(context.Background(), "root-gamer", "Saves")
	if err != nil || gotID != "dir-saves" {
		t.Fatalf("EnsurePath cacheado falhou: id=%q err=%v", gotID, err)
	}
	if listQueries.Load() != beforeQueries {
		t.Fatalf("esperava 0 chamadas HTTP extras com dirCache quente, houve %d", listQueries.Load()-beforeQueries)
	}

	// 3) Delta check via Changes API (sem mudanças -> false; com mudança -> true)
	tok, err := cli.GetStartPageToken(context.Background())
	if err != nil || tok != "tok-100" {
		t.Fatalf("GetStartPageToken inesperado: tok=%q err=%v", tok, err)
	}
	changed, nextTok, err := cli.HasChanges(context.Background(), tok)
	if err != nil || changed || nextTok != "tok-101" {
		t.Fatalf("esperava changed=false next=tok-101, obtido changed=%v next=%q err=%v", changed, nextTok, err)
	}
	changed2, nextTok2, err := cli.HasChanges(context.Background(), nextTok)
	if err != nil || !changed2 || nextTok2 != "tok-102" {
		t.Fatalf("esperava changed=true next=tok-102, obtido changed=%v next=%q err=%v", changed2, nextTok2, err)
	}
}
