package app

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"api-z/httpclient"
)

type multipartPart struct {
	key      string
	value    string
	filePath string
}

func parseMultipartParts(body string) []multipartPart {
	var parts []multipartPart
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "! ") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			continue
		}
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "@") && len(value) > 1 {
			parts = append(parts, multipartPart{key: key, filePath: strings.TrimSpace(value[1:])})
		} else {
			parts = append(parts, multipartPart{key: key, value: value})
		}
	}
	return parts
}

func buildMultipartSpec(body string) ([]httpclient.MultipartField, string, []string, error) {
	var fields []httpclient.MultipartField
	var curlArgs []string
	for _, part := range parseMultipartParts(body) {
		if part.filePath != "" {
			info, err := os.Stat(part.filePath)
			if err != nil {
				return nil, "", nil, fmt.Errorf("读取 multipart 文件 %s: %w", part.filePath, err)
			}
			if info.IsDir() {
				return nil, "", nil, fmt.Errorf("multipart 文件是目录: %s", part.filePath)
			}
			name := filepath.Base(part.filePath)
			ct := mime.TypeByExtension(filepath.Ext(name))
			if ct == "" {
				ct = "application/octet-stream"
			}
			fields = append(fields, httpclient.MultipartField{
				Name: part.key, FilePath: part.filePath, FileName: name,
				ContentType: ct, Size: info.Size(),
			})
			curlArgs = append(curlArgs, part.key+"=@"+part.filePath)
			continue
		}
		fields = append(fields, httpclient.MultipartField{Name: part.key, Value: part.value, Size: int64(len(part.value))})
		curlArgs = append(curlArgs, part.key+"="+part.value)
	}
	return fields, multipartBoundary(), curlArgs, nil
}

func multipartBoundary() string {
	var b [18]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "----ApiZBoundary"
	}
	return "----ApiZ" + hex.EncodeToString(b[:])
}

// MultipartSummary renders a readable, non-binary snapshot of multipart
// parts for the Request tab and HAR history. File contents stay on disk.
func MultipartSummary(spec httpclient.Spec) string {
	boundary := spec.MultipartBoundary
	if boundary == "" {
		boundary = "----ApiZMultipart"
	}
	var b strings.Builder
	for _, part := range spec.Multipart {
		b.WriteString("--")
		b.WriteString(boundary)
		b.WriteByte('\n')
		if part.FilePath == "" {
			fmt.Fprintf(&b, "Content-Disposition: form-data; name=%q\n\n", part.Name)
			b.WriteString(part.Value)
			b.WriteString("\n")
			continue
		}
		name := part.FileName
		if name == "" {
			name = filepath.Base(part.FilePath)
		}
		fmt.Fprintf(&b, "Content-Disposition: form-data; name=%q; filename=%q\n", part.Name, name)
		ct := part.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		fmt.Fprintf(&b, "Content-Type: %s\n\n[file: %s, %s]\n", ct, part.FilePath, FormatBytes(part.Size))
	}
	b.WriteString("--")
	b.WriteString(boundary)
	b.WriteString("--\n")
	return b.String()
}

func replaceHeader(headers []Header, name, value string) []Header {
	out := headers[:0]
	replaced := false
	for _, h := range headers {
		if strings.EqualFold(h.Name, name) {
			if !replaced {
				out = append(out, Header{Name: name, Value: value})
				replaced = true
			}
			continue
		}
		out = append(out, h)
	}
	if !replaced {
		out = append(out, Header{Name: name, Value: value})
	}
	return out
}
