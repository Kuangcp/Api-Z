package httpclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type uploadHandler struct {
	done     chan struct{}
	written  int64
	total    int64
	fileName string
	fileSize int64
	field    string
}

func (h *uploadHandler) OnHeaders(status int, header http.Header, contentType string, isSSE bool) {}
func (h *uploadHandler) OnChunk(p []byte)                                                         {}
func (h *uploadHandler) OnDone(err error)                                                         { close(h.done) }
func (h *uploadHandler) OnUploadProgress(written, total int64) {
	h.written = written
	h.total = total
}

func TestMultipartStreamsFileAndReportsProgress(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.bin")
	data := make([]byte, 1<<20)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		file, header, err := r.FormFile("file")
		if err == nil {
			n, _ := io.Copy(io.Discard, file)
			_ = file.Close()
			w.Header().Set("X-File-Size", filepath.Base(header.Filename)+":"+itoa(n))
		}
		w.Header().Set("X-Field", r.FormValue("name"))
		w.WriteHeader(200)
	}))
	defer srv.Close()

	h := &uploadHandler{done: make(chan struct{})}
	client := NewClient()
	client.Execute(context.Background(), Spec{
		Method: "POST", URL: srv.URL,
		Multipart: []MultipartField{
			{Name: "name", Value: "demo", Size: 4},
			{Name: "file", FilePath: path, FileName: "big.bin", ContentType: "application/octet-stream", Size: int64(len(data))},
		},
	}, h)
	select {
	case <-h.done:
	case <-time.After(3 * time.Second):
		t.Fatal("upload timed out")
	}
	if h.written != h.total || h.total < int64(len(data)) {
		t.Fatalf("progress = %d/%d", h.written, h.total)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
