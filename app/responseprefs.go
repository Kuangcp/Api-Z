package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ResponsePrefs controls how the response pane reads SSE payloads.
// ModelPath is the JSONPath the Model view uses; empty means automatic
// OpenAI/Anthropic heuristics.
type ResponsePrefs struct {
	ModelPath string `json:"modelPath"`
}

func ResponsePrefsPath(configDir string) string {
	return filepath.Join(configDir, "response.json")
}

func NormalizeResponsePrefs(p ResponsePrefs) ResponsePrefs {
	p.ModelPath = strings.TrimSpace(p.ModelPath)
	return p
}

func LoadResponsePrefs(path string) ResponsePrefs {
	var p ResponsePrefs
	data, err := os.ReadFile(path)
	if err != nil {
		return ResponsePrefs{}
	}
	if json.Unmarshal(data, &p) != nil {
		return ResponsePrefs{}
	}
	return NormalizeResponsePrefs(p)
}

func SaveResponsePrefs(path string, p ResponsePrefs) error {
	return writeJSON(path, NormalizeResponsePrefs(p))
}
