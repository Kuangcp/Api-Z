package app

import "strings"

// ModelTextExtractor builds the per-event extractor for ModelState from a
// list of JSONPaths, each using the same small subset as assertions
// ($, $.a.b, $['a'], .a[0]). Their texts are concatenated in order. No paths
// returns nil, keeping the provider heuristics.
func ModelTextExtractor(paths []string) func([]byte) string {
	clean := NormalizeResponsePrefs(ResponsePrefs{ModelPaths: paths}).ModelPaths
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
