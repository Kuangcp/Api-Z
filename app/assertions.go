package app

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

type Assertion struct {
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"` // status/header/body/jsonpath/duration
	Path    string `json:"path,omitempty"`
	Op      string `json:"op"` // eq/ne/contains/not_contains/exists/matches/gt/lt
	Value   string `json:"value,omitempty"`
}

type AssertionResult struct {
	Assertion
	Pass    bool
	Actual  string
	Error   string
	Snippet string
}

func ParseAssertions(metaJSON string) []Assertion {
	var meta struct {
		Assertions []Assertion `json:"assertions"`
	}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	return meta.Assertions
}

func MergeAssertions(metaJSON string, assertions []Assertion) string {
	meta := map[string]json.RawMessage{}
	_ = json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta)
	if meta == nil {
		meta = map[string]json.RawMessage{}
	}
	if len(assertions) == 0 {
		delete(meta, "assertions")
	} else {
		raw, _ := json.Marshal(assertions)
		meta["assertions"] = raw
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return metaJSON
	}
	return string(out)
}

func EvaluateAssertions(assertions []Assertion, status int, headers []string, body string, durationMS int64) []AssertionResult {
	headerText := strings.Join(headers, "\n")
	out := make([]AssertionResult, 0, len(assertions))
	for _, a := range assertions {
		if !a.Enabled {
			continue
		}
		result := AssertionResult{Assertion: a}
		actual, found := assertionActual(a, status, headerText, body, durationMS)
		snippetSource := body
		if strings.EqualFold(a.Source, "header") {
			snippetSource = headerText
		}
		result.Actual = actual
		if !found && a.Op != "exists" {
			result.Error = "目标不存在"
			result.Snippet = assertionFailureSnippet(a, snippetSource, "")
			out = append(out, result)
			continue
		}
		pass, err := compareAssertion(a, actual, found)
		if err != nil {
			result.Error = err.Error()
		} else {
			result.Pass = pass
		}
		if result.Error != "" || !result.Pass {
			result.Snippet = assertionFailureSnippet(a, snippetSource, actual)
		}
		out = append(out, result)
	}
	return out
}

func assertionActual(a Assertion, status int, headers, body string, durationMS int64) (string, bool) {
	switch strings.ToLower(a.Source) {
	case "status":
		return strconv.Itoa(status), true
	case "duration":
		return strconv.FormatInt(durationMS, 10), true
	case "header":
		for _, line := range strings.Split(headers, "\n") {
			name, value, ok := strings.Cut(line, ":")
			if ok && strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(a.Path)) {
				return strings.TrimSpace(value), true
			}
		}
		return "", false
	case "body":
		return body, true
	case "jsonpath":
		value, found := simpleJSONPath(body, a.Path)
		return value, found
	default:
		return "", false
	}
}

// assertionFailureSnippet returns a bounded response fragment around the
// matched value. JSONPath/body values are located by their serialized form;
// escaped strings or missing targets fall back to the body prefix.
func assertionFailureSnippet(a Assertion, body, actual string) string {
	const radius = 90
	source := strings.ToLower(strings.TrimSpace(a.Source))
	if source == "header" {
		for _, line := range strings.Split(body, "\n") {
			if strings.Contains(strings.ToLower(line), strings.ToLower(strings.TrimSpace(a.Path))) {
				return truncateUTF8(strings.TrimSpace(line), 240)
			}
		}
		return ""
	}
	if source != "body" && source != "jsonpath" {
		return ""
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	idx := 0
	if actual != "" {
		if found := strings.Index(body, actual); found >= 0 {
			idx = found
		}
	}
	start := idx - radius
	if start < 0 {
		start = 0
	}
	end := idx + len(actual) + radius
	if end > len(body) {
		end = len(body)
	}
	for start > 0 && start < len(body) && body[start]&0xc0 == 0x80 {
		start--
	}
	for end < len(body) && body[end]&0xc0 == 0x80 {
		end--
	}
	snippet := body[start:end]
	snippet = strings.ToValidUTF8(snippet, "\uFFFD")
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(body) {
		snippet += "…"
	}
	return truncateUTF8(snippet, 280)
}

func truncateUTF8(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && s[cut]&0xc0 == 0x80 {
		cut--
	}
	return s[:cut] + "…"
}

func compareAssertion(a Assertion, actual string, found bool) (bool, error) {
	switch strings.ToLower(a.Op) {
	case "exists":
		return found, nil
	case "eq":
		return actual == a.Value, nil
	case "ne":
		return actual != a.Value, nil
	case "contains":
		return strings.Contains(actual, a.Value), nil
	case "not_contains":
		return !strings.Contains(actual, a.Value), nil
	case "matches":
		re, err := regexp.Compile(a.Value)
		if err != nil {
			return false, err
		}
		return re.MatchString(actual), nil
	case "gt", "lt":
		left, err := strconv.ParseFloat(actual, 64)
		if err != nil {
			return false, err
		}
		right, err := strconv.ParseFloat(a.Value, 64)
		if err != nil {
			return false, err
		}
		if strings.ToLower(a.Op) == "gt" {
			return left > right, nil
		}
		return left < right, nil
	default:
		return false, nil
	}
}

// simpleJSONPath supports a deliberately small JSONPath subset:
// $, $.a.b, $['a'], and arrays accessed as .a[0]. It avoids adding a dependency
// while covering common assertion paths.
func simpleJSONPath(body, path string) (string, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return body, true
	}
	if !strings.HasPrefix(path, "$") {
		return "", false
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var value any
	if dec.Decode(&value) != nil {
		return "", false
	}
	tokens, ok := jsonPathTokens(path[1:])
	if !ok {
		return "", false
	}
	for _, tok := range tokens {
		switch {
		case tok.key != "":
			obj, ok := value.(map[string]any)
			if !ok {
				return "", false
			}
			value, ok = obj[tok.key]
			if !ok {
				return "", false
			}
		default:
			arr, ok := value.([]any)
			if !ok || tok.index < 0 || tok.index >= len(arr) {
				return "", false
			}
			value = arr[tok.index]
		}
	}
	switch x := value.(type) {
	case nil:
		return "null", true
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		return strconv.FormatBool(x), true
	default:
		b, _ := json.Marshal(x)
		return string(b), true
	}
}

type jsonPathToken struct {
	key   string
	index int
}

func jsonPathTokens(rest string) ([]jsonPathToken, bool) {
	var tokens []jsonPathToken
	for len(rest) > 0 {
		switch rest[0] {
		case '.':
			rest = rest[1:]
			end := strings.IndexAny(rest, ".[")
			if end < 0 {
				end = len(rest)
			}
			if end == 0 {
				return nil, false
			}
			tokens = append(tokens, jsonPathToken{key: rest[:end]})
			rest = rest[end:]
		case '[':
			end := strings.IndexByte(rest, ']')
			if end < 0 {
				return nil, false
			}
			inner := strings.TrimSpace(rest[1:end])
			if strings.HasPrefix(inner, "'") && strings.HasSuffix(inner, "'") && len(inner) >= 2 {
				tokens = append(tokens, jsonPathToken{key: inner[1 : len(inner)-1]})
			} else {
				n, err := strconv.Atoi(inner)
				if err != nil {
					return nil, false
				}
				tokens = append(tokens, jsonPathToken{index: n})
			}
			rest = rest[end+1:]
		default:
			return nil, false
		}
	}
	return tokens, true
}
