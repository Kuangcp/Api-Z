package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// ResponseModelPath is one Model view extraction: a JSONPath plus an
// optional remark naming what it picks out.
type ResponseModelPath struct {
	Name string `json:"name,omitempty"`
	Path string `json:"path"`
}

// UnmarshalJSON also reads the plain-string form written before names.
func (m *ResponseModelPath) UnmarshalJSON(data []byte) error {
	var path string
	if json.Unmarshal(data, &path) == nil {
		m.Path = path
		m.Name = ""
		return nil
	}
	type plain ResponseModelPath
	return json.Unmarshal(data, (*plain)(m))
}

// ResponsePrefs controls how the response pane reads SSE payloads.
// ModelPaths are the JSONPath extractions the Model view concatenates for
// each event; empty means automatic OpenAI/Anthropic heuristics.
type ResponsePrefs struct {
	ModelPaths []ResponseModelPath `json:"modelPaths"`
}

func ResponsePrefsPath(configDir string) string {
	return filepath.Join(configDir, "response.json")
}

// Paths lists the configured JSONPaths in order, without names.
func (p ResponsePrefs) Paths() []string {
	out := make([]string, 0, len(p.ModelPaths))
	for _, entry := range p.ModelPaths {
		out = append(out, entry.Path)
	}
	return out
}

// NormalizeResponsePrefs trims names and paths, drops empty paths and
// duplicates.
func NormalizeResponsePrefs(p ResponsePrefs) ResponsePrefs {
	seen := make(map[string]bool, len(p.ModelPaths))
	out := ResponsePrefs{}
	for _, entry := range p.ModelPaths {
		entry.Name = strings.TrimSpace(entry.Name)
		entry.Path = strings.TrimSpace(entry.Path)
		if entry.Path == "" || seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		out.ModelPaths = append(out.ModelPaths, entry)
	}
	return out
}

func LoadResponsePrefs(path string) ResponsePrefs {
	data, err := os.ReadFile(path)
	if err != nil {
		return ResponsePrefs{}
	}
	var raw struct {
		ModelPaths []ResponseModelPath `json:"modelPaths"`
		// ModelPath is the single-path form from before multiple paths.
		ModelPath string `json:"modelPath"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return ResponsePrefs{}
	}
	if p := strings.TrimSpace(raw.ModelPath); p != "" {
		raw.ModelPaths = append([]ResponseModelPath{{Path: p}}, raw.ModelPaths...)
	}
	return NormalizeResponsePrefs(ResponsePrefs{ModelPaths: raw.ModelPaths})
}

func SaveResponsePrefs(path string, p ResponsePrefs) error {
	return writeJSON(path, NormalizeResponsePrefs(p))
}
