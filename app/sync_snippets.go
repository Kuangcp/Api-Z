package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"api-z/sync"
)

const syncSnippetsDir = sync.AppDir + "/snippets"

// addSnippetFiles writes one encrypted file per snippet plus a plaintext
// index (IDs/file names only). An empty local library is not pushed, so a new
// device cannot accidentally erase snippets from the shared repository.
func (s *SyncService) addSnippetFiles(eng *sync.Engine, key []byte, files map[string][]byte) error {
	snippets, err := LoadSnippets(SnippetsDir(s.Paths.ConfigDir))
	if err != nil {
		return fmt.Errorf("读取本地 snippets 失败: %w", err)
	}
	if len(snippets) == 0 {
		// An empty local library on a fresh device must not erase the shared
		// repository. Preserve existing snippet files until a local snippet
		// is created or a pull imports them.
		dir := filepath.Join(eng.WorkTree, filepath.FromSlash(syncSnippetsDir))
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if entry.IsDir() || (!strings.HasSuffix(entry.Name(), ".enc") && !strings.HasSuffix(entry.Name(), ".json")) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				return err
			}
			files[syncSnippetsDir+"/"+entry.Name()] = data
		}
		return nil
	}
	index := SnippetIndex{Version: 1}
	for _, snippet := range snippets {
		if snippet.ID == "" {
			continue
		}
		plain, err := json.MarshalIndent(snippet, "", "  ")
		if err != nil {
			return err
		}
		file := strings.TrimSuffix(snippetFileName(snippet.ID), ".json") + ".enc"
		rel := syncSnippetsDir + "/" + file
		enc, err := s.encryptChanged(eng, rel, key, plain)
		if err != nil {
			return err
		}
		files[rel] = enc
		index.Snippets = append(index.Snippets, SnippetIndexEntry{ID: snippet.ID, File: file})
	}
	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}
	files[syncSnippetsDir+"/index.json"] = append(data, '\n')
	return nil
}

// importSnippetFiles merges remote snippets by ID, keeping the newer
// UpdatedAt. Local-only snippets are retained; deletion propagation is not
// part of the first version.
func (s *SyncService) importSnippetFiles(files map[string][]byte, key []byte) error {
	raw, ok := files[syncSnippetsDir+"/index.json"]
	if !ok {
		return nil
	}
	var index SnippetIndex
	if err := json.Unmarshal(raw, &index); err != nil {
		return fmt.Errorf("解析 snippets 索引失败: %w", err)
	}
	if len(index.Snippets) == 0 {
		return nil
	}
	localDir := SnippetsDir(s.Paths.ConfigDir)
	local, err := LoadSnippets(localDir)
	if err != nil {
		return err
	}
	byID := map[string]Snippet{}
	for _, snippet := range local {
		byID[snippet.ID] = snippet
	}
	changed := false
	for _, entry := range index.Snippets {
		if entry.ID == "" || entry.File == "" {
			continue
		}
		rel := syncSnippetsDir + "/" + filepath.Base(entry.File)
		rawSnippet, ok := files[rel]
		if !ok {
			return fmt.Errorf("同步 snippet 文件缺失: %s", entry.File)
		}
		plain, err := sync.Decrypt(key, strings.TrimSpace(string(rawSnippet)))
		if err != nil {
			return fmt.Errorf("解密 snippet %s 失败: %w", entry.ID, err)
		}
		var remote Snippet
		if err := json.Unmarshal(plain, &remote); err != nil {
			return fmt.Errorf("解析 snippet %s 失败: %w", entry.ID, err)
		}
		if remote.ID == "" {
			remote.ID = entry.ID
		}
		if current, ok := byID[remote.ID]; ok && current.UpdatedAt > remote.UpdatedAt {
			continue
		}
		byID[remote.ID] = remote
		changed = true
	}
	if !changed {
		return nil
	}
	out := make([]Snippet, 0, len(byID))
	for _, snippet := range byID {
		out = append(out, snippet)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt < out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
	})
	return SaveSnippets(localDir, out)
}
