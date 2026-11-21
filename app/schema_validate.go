package app

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type SchemaIssue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type SchemaValidation struct {
	Checked bool          `json:"checked"`
	Pass    bool          `json:"pass"`
	Issues  []SchemaIssue `json:"issues,omitempty"`
}

func OpenAPIResponseSchema(metaJSON string) (string, map[string]any) {
	var meta struct {
		OpenAPI struct {
			ResponseContentType string         `json:"responseContentType"`
			ResponseSchema      map[string]any `json:"responseSchema"`
		} `json:"openapi"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(metaJSON)), &meta) != nil {
		return "", nil
	}
	if meta.OpenAPI.ResponseSchema == nil {
		return "", nil
	}
	ct := strings.ToLower(meta.OpenAPI.ResponseContentType)
	if ct != "" && !strings.Contains(ct, "json") {
		return "", nil
	}
	return ct, meta.OpenAPI.ResponseSchema
}

func ValidateJSONSchema(schema map[string]any, body string) SchemaValidation {
	out := SchemaValidation{Checked: true}
	if schema == nil {
		out.Pass = true
		return out
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		out.Issues = append(out.Issues, SchemaIssue{Path: "$", Message: "响应不是合法 JSON: " + err.Error()})
		return out
	}
	validateSchemaValue(schema, value, "$", &out.Issues)
	out.Pass = len(out.Issues) == 0
	return out
}

func validateSchemaValue(schema map[string]any, value any, path string, issues *[]SchemaIssue) {
	if len(*issues) >= 50 {
		return
	}
	if schema == nil {
		return
	}
	if value == nil {
		if nullable, _ := schema["nullable"].(bool); nullable {
			return
		}
		types := schemaTypes(schema)
		if len(types) == 0 || containsString(types, "null") {
			return
		}
		addSchemaIssue(issues, path, "值为 null，期望 "+strings.Join(types, "/"))
		return
	}
	if enum, ok := schema["enum"].([]any); ok && len(enum) > 0 {
		if !schemaEnumContains(enum, value) {
			addSchemaIssue(issues, path, "值不在 enum 中")
		}
	}
	if all, ok := schema["allOf"].([]any); ok {
		for _, raw := range all {
			sub, _ := raw.(map[string]any)
			validateSchemaValue(sub, value, path, issues)
		}
	}
	types := schemaTypes(schema)
	if len(types) > 0 {
		matched := false
		for _, typ := range types {
			if schemaTypeMatches(typ, value) {
				matched = true
				break
			}
		}
		if !matched {
			addSchemaIssue(issues, path, fmt.Sprintf("类型不匹配：期望 %s，实际 %s", strings.Join(types, "/"), jsonValueType(value)))
			return
		}
	}
	switch v := value.(type) {
	case map[string]any:
		props, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)
		for _, raw := range required {
			name, _ := raw.(string)
			if name == "" {
				continue
			}
			if _, ok := v[name]; !ok {
				addSchemaIssue(issues, path+"."+name, "缺少必填字段")
			}
		}
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child, ok := props[k].(map[string]any)
			if !ok {
				if extra, ok := schema["additionalProperties"].(bool); ok && !extra {
					addSchemaIssue(issues, path+"."+k, "schema 未定义该字段")
				}
				continue
			}
			validateSchemaValue(child, v[k], path+"."+k, issues)
		}
	case []any:
		items, _ := schema["items"].(map[string]any)
		if items != nil {
			for i, item := range v {
				validateSchemaValue(items, item, fmt.Sprintf("%s[%d]", path, i), issues)
			}
		}
	}
}

func schemaTypes(schema map[string]any) []string {
	raw := schema["type"]
	switch v := raw.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	if schema["properties"] != nil {
		return []string{"object"}
	}
	if schema["items"] != nil {
		return []string{"array"}
	}
	return nil
}

func schemaTypeMatches(typ string, value any) bool {
	switch typ {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number":
		_, ok := value.(json.Number)
		return ok
	case "integer":
		n, ok := value.(json.Number)
		if !ok {
			return false
		}
		_, err := strconv.ParseInt(n.String(), 10, 64)
		return err == nil
	case "null":
		return value == nil
	default:
		return true
	}
}

func jsonValueType(value any) string {
	switch value.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	case json.Number:
		return "number"
	case nil:
		return "null"
	default:
		return fmt.Sprintf("%T", value)
	}
}

func schemaEnumContains(enum []any, value any) bool {
	want, _ := json.Marshal(value)
	for _, e := range enum {
		got, _ := json.Marshal(e)
		if string(got) == string(want) {
			return true
		}
	}
	return false
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func addSchemaIssue(issues *[]SchemaIssue, path, message string) {
	if len(*issues) >= 50 {
		return
	}
	*issues = append(*issues, SchemaIssue{Path: path, Message: message})
}
