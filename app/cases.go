package app

import (
	"encoding/json"
	"strings"
)

// RequestCase is a saved variant of a request. Cases live in the request
// meta JSON so they stay local-first and travel with Git sync.
type RequestCase struct {
	Name        string `json:"name"`
	Method      string `json:"method"`
	URL         string `json:"url"`
	HeadersText string `json:"headersText"`
	ParamsText  string `json:"paramsText"`
	BodyText    string `json:"bodyText"`
	Auth        *Auth  `json:"auth,omitempty"`
}

func ParseCases(metaJSON string) []RequestCase {
	var meta struct {
		Cases []RequestCase `json:"cases"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	return meta.Cases
}

func MergeCases(metaJSON string, cases []RequestCase) string {
	meta := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	if meta == nil {
		meta = map[string]json.RawMessage{}
	}
	if len(cases) == 0 {
		delete(meta, "cases")
	} else {
		raw, _ := json.Marshal(cases)
		meta["cases"] = raw
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return metaJSON
	}
	return string(out)
}
