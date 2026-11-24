package app

import (
	"encoding/json"
	"strings"
)

type Extraction struct {
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"` // status/header/body/jsonpath/duration
	Path    string `json:"path,omitempty"`
	Name    string `json:"name"`
}

type ExtractionResult struct {
	Extraction
	Value string
	Found bool
	Error string
}

func ParseExtractions(metaJSON string) []Extraction {
	var meta struct {
		Extractions []Extraction `json:"extractions"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	return meta.Extractions
}

func MergeExtractions(metaJSON string, extractions []Extraction) string {
	meta := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	if meta == nil {
		meta = map[string]json.RawMessage{}
	}
	if len(extractions) == 0 {
		delete(meta, "extractions")
	} else {
		raw, _ := json.Marshal(extractions)
		meta["extractions"] = raw
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return metaJSON
	}
	return string(out)
}

func EvaluateExtractions(extractions []Extraction, status int, headers []string, body string, durationMS int64) []ExtractionResult {
	out := make([]ExtractionResult, 0, len(extractions))
	for _, e := range extractions {
		if !e.Enabled || strings.TrimSpace(e.Name) == "" {
			continue
		}
		result := ExtractionResult{Extraction: e}
		actual, found := assertionActual(Assertion{Source: e.Source, Path: e.Path}, status,
			strings.Join(headers, "\n"), body, durationMS, AgentMetrics{})
		result.Value = actual
		result.Found = found
		if !found {
			result.Error = "目标不存在"
		}
		out = append(out, result)
	}
	return out
}
