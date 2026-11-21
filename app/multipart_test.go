package app

import (
	"io"
	"mime"
	"mime/multipart"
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
	reader := multipart.NewReader(strings.NewReader(string(spec.Body)), params["boundary"])
	fields := map[string]string{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(part)
		fields[part.FormName()] = string(data)
		if part.FileName() != "" && part.FileName() != "hello.txt" {
			t.Fatalf("filename = %q", part.FileName())
		}
	}
	if fields["name"] != "demo" || fields["upload"] != "file-content" || fields["off"] != "" {
		t.Fatalf("fields = %#v", fields)
	}
	curl := FormatCurl(spec)
	if !strings.Contains(curl, "-F 'name=demo'") || !strings.Contains(curl, "-F 'upload=@"+path+"'") {
		t.Fatalf("curl = %s", curl)
	}
	if strings.Contains(curl, "multipart/form-data; boundary=") {
		t.Fatalf("curl leaked generated boundary: %s", curl)
	}
}

func TestBuildSpecMultipartMissingFile(t *testing.T) {
	_, err := BuildSpecE("POST", "https://example.com/upload",
		"Content-Type: multipart/form-data", "", "file: @/missing/path", Auth{Type: "noauth"}, nil)
	if err == nil {
		t.Fatal("missing file did not fail")
	}
}
