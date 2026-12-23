package app

import "strings"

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
