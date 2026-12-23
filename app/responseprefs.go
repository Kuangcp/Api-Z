package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ResponsePrefs controls how the response pane reads SSE payloads.
// ModelPaths are the JSONPath extractions the Model view concatenates for
// each event; empty means automatic OpenAI/Anthropic heuristics.
type ResponsePrefs struct {
	ModelPaths []string `json:"modelPaths"`
}

func ResponsePrefsPath(configDir string) string {
	return filepath.Join(configDir, "response.json")
}

// NormalizeResponsePrefs trims the paths, drops empty ones and duplicates.
func NormalizeResponsePrefs(p ResponsePrefs) ResponsePrefs {
	seen := make(map[string]bool, len(p.ModelPaths))
	out := ResponsePrefs{}
	for _, raw := range p.ModelPaths {
		path := strings.TrimSpace(raw)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		out.ModelPaths = append(out.ModelPaths, path)
	}
	return out
}

func LoadResponsePrefs(path string) ResponsePrefs {
	data, err := os.ReadFile(path)
	if err != nil {
		return ResponsePrefs{}
	}
	var raw struct {
		ModelPaths []string `json:"modelPaths"`
		// ModelPath is the single-path form from before multiple paths.
		ModelPath string `json:"modelPath"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return ResponsePrefs{}
	}
	if p := strings.TrimSpace(raw.ModelPath); p != "" {
		raw.ModelPaths = append([]string{p}, raw.ModelPaths...)
	}
	return NormalizeResponsePrefs(ResponsePrefs{ModelPaths: raw.ModelPaths})
}

func SaveResponsePrefs(path string, p ResponsePrefs) error {
	return writeJSON(path, NormalizeResponsePrefs(p))
}
