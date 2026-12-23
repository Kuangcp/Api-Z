package app

import "strings"

// NormalizeModelPaths trims the paths and drops empty ones and duplicates.
func NormalizeModelPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		path := strings.TrimSpace(raw)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out
}

// ModelTextExtractor builds the per-event extractor for ModelState from a
// list of JSONPaths, each using the same small subset as assertions
// ($, $.a.b, $['a'], .a[0]). Their texts are concatenated in order. No paths
// returns nil, keeping the provider heuristics.
func ModelTextExtractor(paths []string) func([]byte) string {
	clean := NormalizeModelPaths(paths)
	if len(clean) == 0 {
		return nil
	}
	return func(data []byte) string {
		var b strings.Builder
		for _, path := range clean {
			if text, ok := simpleJSONPath(string(data), path); ok {
				b.WriteString(text)
			}
		}
		return b.String()
	}
}
