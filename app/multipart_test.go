package app

import (
	"mime"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildSpecMultipart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(path, []byte("file-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	body := "name: demo\nupload: @" + path + "\n! off: ignored"
	spec, err := BuildSpecE("POST", "https://example.com/upload",
		"Content-Type: multipart/form-data", "", body, Auth{Type: "noauth"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ct string
	for _, h := range spec.Headers {
		if strings.EqualFold(h.Name, "Content-Type") {
			ct = h.Value
		}
	}
	mediaType, params, err := mime.ParseMediaType(ct)
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		t.Fatalf("content type = %q", ct)
	}
	if len(spec.Multipart) != 2 || len(spec.Body) != 0 {
		t.Fatalf("multipart = %#v body=%q", spec.Multipart, spec.Body)
	}
	if spec.Multipart[0].Name != "name" || spec.Multipart[0].Value != "demo" ||
		spec.Multipart[1].FilePath != path || spec.Multipart[1].Size != int64(len("file-content")) {
		t.Fatalf("parts = %#v", spec.Multipart)
	}
	curl := FormatCurl(spec)
	if !strings.Contains(curl, "-F 'name=demo'") || !strings.Contains(curl, "-F 'upload=@"+path+"'") {
		t.Fatalf("curl = %s", curl)
	}
	if strings.Contains(curl, "multipart/form-data; boundary=") {
		t.Fatalf("curl leaked generated boundary: %s", curl)
	}
	summary := MultipartSummary(spec)
	if !strings.Contains(summary, `name="name"`) || !strings.Contains(summary, `filename="hello.txt"`) ||
		!strings.Contains(summary, "[file: "+path+", 12 B]") {
		t.Fatalf("summary = %s", summary)
	}
	if raw := FormatHTTP(spec); !strings.Contains(raw, "boundary=") || !strings.Contains(raw, "hello.txt") {
		t.Fatalf("raw = %s", raw)
	}
}

func TestBuildSpecMultipartMissingFile(t *testing.T) {
	_, err := BuildSpecE("POST", "https://example.com/upload",
		"Content-Type: multipart/form-data", "", "file: @/missing/path", Auth{Type: "noauth"}, nil)
	if err == nil {
		t.Fatal("missing file did not fail")
	}
}
