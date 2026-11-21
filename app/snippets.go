package app

import (
	"crypto/rand"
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

type SnippetFile struct {
	Version  int       `json:"version"`
	Snippets []Snippet `json:"snippets"`
}

func SnippetPath(configDir string) string {
	return filepath.Join(configDir, "snippets.json")
}

// LoadSnippets returns a corrupt-file error instead of silently replacing
// user snippets with an empty list.
func LoadSnippets(path string) ([]Snippet, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var f SnippetFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	for i := range f.Snippets {
		f.Snippets[i].Tags = NormalizeSnippetTags(f.Snippets[i].Tags)
	}
	return f.Snippets, nil
}

func SaveSnippets(path string, snippets []Snippet) error {
	for i := range snippets {
		snippets[i].Tags = NormalizeSnippetTags(snippets[i].Tags)
	}
	return writeJSON(path, SnippetFile{Version: 1, Snippets: snippets})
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
