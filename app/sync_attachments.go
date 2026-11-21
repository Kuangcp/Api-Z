package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"api-z/sync"
)

const syncAttachmentPrefix = "attachment:"

func isMultipartRequest(headersText string) bool {
	ct := strings.ToLower(HeaderValue(ParseHeaders(headersText), "Content-Type"))
	return strings.Contains(ct, "multipart/form-data")
}

// multipartForSync replaces local file paths in a Multipart body with
// encrypted content-addressed attachment references. Request files in the
// sync repository therefore stay portable across machines.
func (s *SyncService) multipartForSync(eng *sync.Engine, key []byte, files map[string][]byte, body string) (string, error) {
	if !strings.Contains(body, "@") {
		return body, nil
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed == "" || strings.HasPrefix(trimmed, "! ") {
			continue
		}
		keyName, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		keyName = strings.TrimSpace(keyName)
		value = strings.TrimSpace(value)
		if keyName == "" || !strings.HasPrefix(value, "@") {
			continue
		}
		path := strings.TrimSpace(value[1:])
		if strings.HasPrefix(path, syncAttachmentPrefix) {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("读取 Multipart 附件 %s 失败: %w", path, err)
		}
		sum := sha256.Sum256(data)
		id := hex.EncodeToString(sum[:])
		name := safeAttachmentName(filepath.Base(path))
		rel := sync.AppDir + "/attachments/" + id + ".enc"
		if _, exists := files[rel]; !exists {
			enc, err := s.encryptChanged(eng, rel, key, data)
			if err != nil {
				return "", fmt.Errorf("加密 Multipart 附件 %s 失败: %w", path, err)
			}
			files[rel] = enc
		}
		lines[i] = keyName + ": @" + syncAttachmentPrefix + id + "/" + name
	}
	return strings.Join(lines, "\n"), nil
}

// multipartFromSync restores portable attachment references into files under
// the local attachments directory and rewrites the body to local paths.
func (s *SyncService) multipartFromSync(files map[string][]byte, key []byte, requestID, body string) (string, error) {
	if !strings.Contains(body, syncAttachmentPrefix) {
		return body, nil
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed == "" || strings.HasPrefix(trimmed, "! ") {
			continue
		}
		keyName, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		keyName = strings.TrimSpace(keyName)
		value = strings.TrimSpace(value)
		if keyName == "" || !strings.HasPrefix(value, "@"+syncAttachmentPrefix) {
			continue
		}
		ref := strings.TrimPrefix(value, "@"+syncAttachmentPrefix)
		id, name, ok := strings.Cut(ref, "/")
		if !ok || id == "" || name == "" || !validAttachmentID(id) {
			return "", fmt.Errorf("无效的同步附件引用 %q", ref)
		}
		rel := sync.AppDir + "/attachments/" + id + ".enc"
		raw, exists := files[rel]
		if !exists {
			return "", fmt.Errorf("同步附件 %s 缺失", ref)
		}
		data, err := sync.Decrypt(key, strings.TrimSpace(string(raw)))
		if err != nil {
			return "", fmt.Errorf("解密同步附件 %s 失败: %w", ref, err)
		}
		dir := filepath.Join(s.Paths.Attachments, safeAttachmentName(requestID))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		local := filepath.Join(dir, safeAttachmentName(name))
		old, readErr := os.ReadFile(local)
		if readErr != nil || string(old) != string(data) {
			if err := os.WriteFile(local, data, 0o600); err != nil {
				return "", fmt.Errorf("写入同步附件 %s 失败: %w", ref, err)
			}
		}
		lines[i] = keyName + ": @" + local
	}
	return strings.Join(lines, "\n"), nil
}

func validAttachmentID(id string) bool {
	if len(id) != 64 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func safeAttachmentName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	switch name {
	case "", ".", "..", string(filepath.Separator):
		return "file"
	}
	return name
}
