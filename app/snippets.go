package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Snippet struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Payload   string   `json:"payload"`
	Tags      []string `json:"tags,omitempty"`
	CreatedAt int64    `json:"createdAt"`
	UpdatedAt int64    `json:"updatedAt"`
}

type SnippetIndexEntry struct {
	ID   string `json:"id"`
	File string `json:"file"`
}

type SnippetIndex struct {
	Version  int                 `json:"version"`
	Snippets []SnippetIndexEntry `json:"snippets"`
}

func SnippetsDir(configDir string) string {
	return filepath.Join(configDir, "snippets")
}

func snippetIndexPath(dir string) string { return filepath.Join(dir, "index.json") }

// LoadSnippets reads the index first and then one file per snippet. It also
// migrates the old single snippets.json without deleting it.
func LoadSnippets(dir string) ([]Snippet, error) {
	indexPath := snippetIndexPath(dir)
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		legacy := filepath.Join(filepath.Dir(dir), "snippets.json")
		if data, lerr := os.ReadFile(legacy); lerr == nil {
			var f SnippetFile
			if json.Unmarshal(data, &f) == nil && len(f.Snippets) > 0 {
				if err := SaveSnippets(dir, f.Snippets); err != nil {
					return nil, err
				}
				return f.Snippets, nil
			}
		}
		return nil, nil
	}
	b, err := os.ReadFile(indexPath)
	if err != nil {
		return nil, err
	}
	var index SnippetIndex
	if err := json.Unmarshal(b, &index); err != nil {
		return nil, err
	}
	out := make([]Snippet, 0, len(index.Snippets))
	for _, entry := range index.Snippets {
		if entry.ID == "" || entry.File == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.Base(entry.File)))
		if err != nil {
			return nil, err
		}
		var s Snippet
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, err
		}
		if s.ID == "" {
			s.ID = entry.ID
		}
		s.Tags = NormalizeSnippetTags(s.Tags)
		out = append(out, s)
	}
	return out, nil
}

// SaveSnippets rewrites one file per snippet and then index.json. Files that
// are no longer indexed are removed; index.json is written last so a partial
// write never points at missing files.
func SaveSnippets(dir string, snippets []Snippet) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	index := SnippetIndex{Version: 1}
	seen := map[string]bool{}
	for i := range snippets {
		s := &snippets[i]
		s.Name = strings.TrimSpace(s.Name)
		s.Tags = NormalizeSnippetTags(s.Tags)
		if s.ID == "" {
			s.ID = NewSnippetID()
		}
		file := snippetFileName(s.ID)
		seen[file] = true
		index.Snippets = append(index.Snippets, SnippetIndexEntry{ID: s.ID, File: file})
		if err := writeJSON(filepath.Join(dir, file), s); err != nil {
			return err
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "index.json" || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if !seen[entry.Name()] {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
	return writeJSON(snippetIndexPath(dir), index)
}

func snippetFileName(id string) string {
	safe := true
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			safe = false
			break
		}
	}
	if safe && id != "" {
		return id + ".json"
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8]) + ".json"
}

func NewSnippetID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func NormalizeSnippetTags(tags []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, raw := range tags {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

func FilterSnippets(snippets []Snippet, query string, tags []string) []Snippet {
	query = strings.ToLower(strings.TrimSpace(query))
	want := NormalizeSnippetTags(tags)
	var out []Snippet
	for _, s := range snippets {
		if query != "" && !strings.Contains(strings.ToLower(s.Name), query) &&
			!strings.Contains(strings.ToLower(s.Payload), query) {
			continue
		}
		if !snippetHasAllTags(s, want) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func snippetHasAllTags(s Snippet, tags []string) bool {
	if len(tags) == 0 {
		return true
	}
	have := map[string]bool{}
	for _, tag := range s.Tags {
		have[strings.ToLower(tag)] = true
	}
	for _, tag := range tags {
		if !have[tag] {
			return false
		}
	}
	return true
}

func SnippetTagCounts(snippets []Snippet) map[string]int {
	counts := map[string]int{}
	for _, s := range snippets {
		for _, tag := range s.Tags {
			counts[tag]++
		}
	}
	return counts
}

// SnippetFile is retained for migrating the former single-file format.
type SnippetFile struct {
	Version  int       `json:"version"`
	Snippets []Snippet `json:"snippets"`
}
