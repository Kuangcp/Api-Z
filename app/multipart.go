package app

import (
	"bytes"
	"fmt"
	"mime"
	"mime/multipart"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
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

func buildMultipartBody(body string) ([]byte, string, []string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	var curlArgs []string
	for _, part := range parseMultipartParts(body) {
		if part.filePath != "" {
			data, err := os.ReadFile(part.filePath)
			if err != nil {
				return nil, "", nil, fmt.Errorf("读取 multipart 文件 %s: %w", part.filePath, err)
			}
			name := filepath.Base(part.filePath)
			ct := mime.TypeByExtension(filepath.Ext(name))
			if ct == "" {
				ct = "application/octet-stream"
			}
			h := make(textproto.MIMEHeader)
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, part.key, name))
			h.Set("Content-Type", ct)
			w, err := writer.CreatePart(h)
			if err != nil {
				return nil, "", nil, err
			}
			if _, err := w.Write(data); err != nil {
				return nil, "", nil, err
			}
			curlArgs = append(curlArgs, part.key+"=@"+part.filePath)
			continue
		}
		if err := writer.WriteField(part.key, part.value); err != nil {
			return nil, "", nil, err
		}
		curlArgs = append(curlArgs, part.key+"="+part.value)
	}
	if err := writer.Close(); err != nil {
		return nil, "", nil, err
	}
	return buf.Bytes(), writer.FormDataContentType(), curlArgs, nil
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
