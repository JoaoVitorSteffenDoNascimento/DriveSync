package drive

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseEmbeddedFolderHTML(t *testing.T) {
	sample := `
	<div class="flip-entry" id="entry-1BLlJ89LVT4pab0h82Ys7shzgp5HAFTrn">
	  <a href="https://drive.google.com/drive/folders/1BLlJ89LVT4pab0h82Ys7shzgp5HAFTrn?usp=drive_web">
	    <div class="flip-entry-title">Biblioteca</div>
	  </a>
	</div>
	<div class="flip-entry" id="entry-1SqzDw79BPFHSb990MlZbNgxSTgoDl3pH">
	  <a href="https://drive.google.com/file/d/1SqzDw79BPFHSb990MlZbNgxSTgoDl3pH/view?usp=drive_web">
	    <div class="flip-entry-title">LEIA-ME &amp; JOGOS.txt</div>
	  </a>
	</div>`

	entries := ParseEmbeddedFolderHTML(sample)
	if len(entries) != 2 {
		t.Fatalf("esperava 2 entradas, obteve %d", len(entries))
	}
	if !entries[0].IsFolder || entries[0].Name != "Biblioteca" {
		t.Fatalf("entrada 0 inesperada: %+v", entries[0])
	}
	if entries[1].IsFolder || entries[1].Name != "LEIA-ME & JOGOS.txt" {
		t.Fatalf("entrada 1 inesperada: %+v", entries[1])
	}
}

func TestPublicDriveClientDownloadRangeAndMeta(t *testing.T) {
	payload := []byte("0123456789ABCDEF")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="demo.iso"`)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-3/%d", len(payload)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload[:4])
	}))
	defer srv.Close()

	cli := NewPublicDriveClient()
	cli.downloadBase = srv.URL

	data, total, err := cli.DownloadRange(context.Background(), "abc123", 0, 3)
	if err != nil {
		t.Fatalf("DownloadRange falhou: %v", err)
	}
	if string(data) != "0123" || total != int64(len(payload)) {
		t.Fatalf("resultado inesperado: data=%q total=%d", string(data), total)
	}

	meta, err := cli.GetFileMeta(context.Background(), "abc123")
	if err != nil {
		t.Fatalf("GetFileMeta falhou: %v", err)
	}
	if meta.Name != "demo.iso" || meta.Size != int64(len(payload)) {
		t.Fatalf("meta inesperada: %+v", meta)
	}
}
