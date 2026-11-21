package ui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

type bodySchemaField struct {
	Key      string
	Type     string
	Required bool
	Enum     []string
	Value    string
	Bool     bool
	Raw      string
}

func (ed *Editor) openAPIBodySchema() (string, map[string]any) {
	var meta struct {
		OpenAPI struct {
			BodyContentType string         `json:"bodyContentType"`
			BodySchema      map[string]any `json:"bodySchema"`
		} `json:"openapi"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(ed.MetaJSON)), &meta) != nil {
		return "", nil
	}
	if meta.OpenAPI.BodySchema == nil || !strings.Contains(strings.ToLower(meta.OpenAPI.BodyContentType), "json") {
		return "", nil
	}
	return meta.OpenAPI.BodyContentType, meta.OpenAPI.BodySchema
}

func (ed *Editor) toggleBodySchemaForm() {
	ed.bodySchemaMode = !ed.bodySchemaMode
	if ed.bodySchemaMode {
		ed.rebuildBodySchemaFields()
	} else {
		ed.resetBodyEditor()
	}
}

func (ed *Editor) rebuildBodySchemaFields() {
	_, schema := ed.openAPIBodySchema()
	ed.bodySchemaFields = nil
	ed.bodySchemaErr = ""
	if schema == nil {
		return
	}
	var body map[string]any
	if strings.HasPrefix(strings.TrimSpace(ed.Body), "{") {
		_ = json.Unmarshal([]byte(ed.Body), &body)
	}
	props, _ := schema["properties"].(map[string]any)
	required := map[string]bool{}
	req, _ := schema["required"].([]any)
	for _, raw := range req {
		if s, ok := raw.(string); ok {
			required[s] = true
		}
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		prop, _ := props[key].(map[string]any)
		if prop == nil {
			continue
		}
		typ := strings.TrimSpace(fmt.Sprint(prop["type"]))
		if typ == "<nil>" || typ == "" {
			if prop["properties"] != nil {
				typ = "object"
			} else if prop["items"] != nil {
				typ = "array"
			} else {
				typ = "string"
			}
		}
		f := bodySchemaField{Key: key, Type: typ, Required: required[key]}
		if enum, ok := prop["enum"].([]any); ok {
			for _, e := range enum {
				f.Enum = append(f.Enum, fmt.Sprint(e))
			}
		}
		value := body[key]
		switch typ {
		case "boolean":
			b, _ := value.(bool)
			f.Bool = b
		case "object", "array":
			if value != nil {
				raw, _ := json.Marshal(value)
				f.Raw = string(raw)
			}
		default:
			if value != nil {
				f.Value = fmt.Sprint(value)
			}
		}
		ed.bodySchemaFields = append(ed.bodySchemaFields, f)
	}
	ed.bodySchemaSource = ed.Body
}

func (ed *Editor) bodySchemaForm(c *ui.Context, schema map[string]any) {
	t := c.Theme()
	if ed.bodySchemaSource != ed.Body {
		ed.rebuildBodySchemaFields()
	}
	ui.Row(c).Padding(4, 8).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "由 OpenAPI schema 生成；对象/数组字段填 JSON。").
			FontSize(10.5).TextColor(t.TextMuted).Grow(1)
		if ui.Button(c, "从正文重建").Clicked() {
			ed.rebuildBodySchemaFields()
		}
	})
	if ed.bodySchemaErr != "" {
		ui.Text(c, ed.bodySchemaErr).FontSize(11).TextColor(t.Danger).Padding(2, 8)
	}
	ui.Scroll(c).Grow(1).Children(func() {
		for i := range ed.bodySchemaFields {
			f := &ed.bodySchemaFields[i]
			label := f.Key
			if f.Required {
				label += " *"
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(2, 8).Children(func() {
				ui.Text(c, label).Font("monospace").FontSize(11.5).Width(180)
				ui.Text(c, f.Type).FontSize(10.5).TextColor(t.TextMuted).Width(64)
				changed := false
				switch {
				case len(f.Enum) > 0:
					val := f.Value
					if ui.Select(c, &val, f.Enum).Label(label).Grow(1).Changed() {
						f.Value = val
						changed = true
					}
				case f.Type == "boolean":
					changed = ui.Checkbox(c, &f.Bool, "").Label(label + " 值").Changed()
				case f.Type == "object" || f.Type == "array":
					changed = ui.TextInput(c, &f.Raw).Label(label + " JSON").Font("monospace").Grow(1).Changed()
				default:
					changed = ui.TextInput(c, &f.Value).Label(label).Grow(1).Changed()
				}
				if changed {
					ed.writeSchemaBody()
				}
			})
		}
		if len(ed.bodySchemaFields) == 0 {
			ui.Text(c, "schema 没有可编辑的顶层属性。").Padding(12).TextColor(t.TextMuted)
		}
	})
}

func (ed *Editor) writeSchemaBody() {
	out := map[string]any{}
	for _, f := range ed.bodySchemaFields {
		switch f.Type {
		case "boolean":
			out[f.Key] = f.Bool
		case "integer":
			if strings.TrimSpace(f.Value) == "" {
				continue
			}
			n, err := strconv.ParseInt(strings.TrimSpace(f.Value), 10, 64)
			if err != nil {
				ed.bodySchemaErr = f.Key + " 需要整数"
				return
			}
			out[f.Key] = n
		case "number":
			if strings.TrimSpace(f.Value) == "" {
				continue
			}
			n, err := strconv.ParseFloat(strings.TrimSpace(f.Value), 64)
			if err != nil {
				ed.bodySchemaErr = f.Key + " 需要数字"
				return
			}
			out[f.Key] = n
		case "object", "array":
			if strings.TrimSpace(f.Raw) == "" {
				continue
			}
			var v any
			if err := json.Unmarshal([]byte(f.Raw), &v); err != nil {
				ed.bodySchemaErr = f.Key + " JSON 无效: " + err.Error()
				return
			}
			out[f.Key] = v
		default:
			out[f.Key] = f.Value
		}
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		ed.bodySchemaErr = err.Error()
		return
	}
	ed.bodySchemaErr = ""
	ed.Body = string(b)
	ed.bodySchemaSource = ed.Body
	ed.Dirty = true
}
