package app

import (
	"encoding/json"
	"strings"
)

// ModelExtractPath is the per-request JSONPath used by the Model view.
func ModelExtractPath(metaJSON string) string {
	var meta struct {
		ModelPath string `json:"modelPath"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	return strings.TrimSpace(meta.ModelPath)
}

func MergeModelExtractPath(metaJSON, path string) string {
	meta := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	if meta == nil {
		meta = map[string]json.RawMessage{}
	}
	path = strings.TrimSpace(path)
	if path == "" {
		delete(meta, "modelPath")
	} else {
		raw, _ := json.Marshal(path)
		meta["modelPath"] = raw
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return metaJSON
	}
	return string(out)
}

// ModelTextExtractor builds the per-event extractor for ModelState. The path
// uses the same small JSONPath subset as assertions ($, $.a.b, $['a'], .a[0]).
func ModelTextExtractor(path string) func([]byte) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	return func(data []byte) string {
		text, ok := simpleJSONPath(string(data), path)
		if !ok {
			return ""
		}
		return text
	}
}
