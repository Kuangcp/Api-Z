package ui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"api-z/app"
)

type mcpFormField struct {
	Name        string
	Description string
	Required    bool
	Kind        string // string, number, integer, boolean, enum, json
	Enum        []string
	Value       string
	Bool        bool
	Present     bool
}

type mcpFormState struct {
	Source string
	Fields []mcpFormField
	Err    string
}

// mcpEnumUnset is the select option that removes an optional enum argument.
const mcpEnumUnset = "（不设置）"

func (ed *Editor) mcpArgsPane(c *ui.Context) {
	t := c.Theme()
	ed.syncBody()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Segmented(c, &ed.mcpArgsMode, "参数", "JSON").Label("MCP 请求编辑模式")
		ui.Spacer(c)
		if ed.mcpArgsMode == 1 {
			if iconButtonPlain(c, iconFormat, "格式化 JSON").
				Disabled(strings.TrimSpace(ed.bodyState().Buffer.String()) == "").Clicked() {
				if formatted, ok := prettyJSON(ed.bodyState().Buffer.String()); ok {
					ed.Body = formatted
					ed.resetBodyEditor()
					ed.Dirty = true
				}
			}
		}
	})
	if ed.mcpArgsMode == 0 {
		ed.mcpFormEditor(c, t)
		return
	}
	st := ed.bodyState()
	st.Font = ed.root.bodyEditorFont()
	view := editor.View(c, st).Grow(1).FillWidth()
	_ = view
	if st.Buffer.Version() != ed.bodyVer {
		ed.Dirty = true
		ed.bodyVer = st.Buffer.Version()
	}
}

func (ed *Editor) mcpFormEditor(c *ui.Context, t *ui.Theme) {
	ed.ensureMCPForm()
	// Keep one error line in the tree on every frame. Inserting/removing the
	// line shifts the following elements and drops keyboard focus from the
	// field being edited (e.g. while typing "[" into an array argument).
	ui.Row(c).Height(20).Children(func() {
		ui.Text(c, ed.mcpForm.Err).FontSize(11.5).TextColor(t.Danger).SingleLine()
	})
	if len(ed.mcpForm.Fields) == 0 {
		ui.Text(c, "该 MCP 请求没有声明的参数，可直接切换到 JSON 编辑。").
			FontSize(12).TextColor(t.TextMuted).Padding(8)
		if ui.Button(c, "切换到 JSON").Clicked() {
			ed.mcpArgsMode = 1
		}
		return
	}
	ui.Scroll(c).Grow(1).Children(func() {
		for i := range ed.mcpForm.Fields {
			field := &ed.mcpForm.Fields[i]
			ui.Column(c).Gap(2).Padding(2, 4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					label := field.Name
					if field.Required {
						label += " *"
					}
					ui.Text(c, label).Width(150).Font("monospace").FontSize(12).
						TextColor(t.Text).SingleLine()
					switch field.Kind {
					case "enum":
						options := field.Enum
						if !field.Required {
							if field.Value == "" {
								field.Value = mcpEnumUnset
							}
							options = append([]string{mcpEnumUnset}, field.Enum...)
						}
						if ui.Select(c, &field.Value, options).Label(field.Name).Grow(1).Changed() {
							ed.applyMCPForm()
						}
					case "boolean":
						if ui.Checkbox(c, &field.Bool, "").Label(field.Name).Changed() {
							ed.applyMCPForm()
						}
					case "json":
						if ui.TextArea(c, &field.Value).Label(field.Name).Font("monospace").Height(70).Grow(1).Changed() {
							ed.applyMCPForm()
						}
					default:
						if ui.TextInput(c, &field.Value).Label(field.Name).Grow(1).Changed() {
							ed.applyMCPForm()
						}
					}
				})
				if field.Description != "" {
					ui.Text(c, field.Description).FontSize(10.5).TextColor(t.TextMuted).PaddingStart(156)
				}
			})
		}
	})
}

func (ed *Editor) ensureMCPForm() {
	if ed.mcpForm.Source == ed.Body {
		return
	}
	info, ok := app.MCPRequestInfo(ed.MetaJSON)
	if !ok {
		ed.mcpForm = mcpFormState{Source: ed.Body, Err: "当前请求不是 MCP 请求"}
		return
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(ed.Body)), &doc); err != nil {
		ed.mcpForm = mcpFormState{Source: ed.Body, Err: "JSON-RPC body 不是合法 JSON: " + err.Error()}
		return
	}
	params, _ := doc["params"].(map[string]any)
	args, _ := params["arguments"].(map[string]any)
	fields, err := mcpFields(info, args)
	if err != nil {
		ed.mcpForm = mcpFormState{Source: ed.Body, Err: err.Error()}
		return
	}
	ed.mcpForm = mcpFormState{Source: ed.Body, Fields: fields}
}

func mcpFields(info app.MCPRequestConfig, args map[string]any) ([]mcpFormField, error) {
	var fields []mcpFormField
	if info.Kind == "prompt" {
		for _, a := range info.Arguments {
			_, present := args[a.Name]
			fields = append(fields, mcpFormField{
				Name: a.Name, Description: a.Description, Required: a.Required,
				Kind: "string", Value: argumentString(args[a.Name]), Present: present,
			})
		}
		return fields, nil
	}
	if len(info.Schema) == 0 {
		return fields, nil
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(info.Schema, &schema); err != nil {
		return nil, fmt.Errorf("MCP inputSchema 解析失败: %w", err)
	}
	required := map[string]bool{}
	for _, name := range schema.Required {
		required[name] = true
	}
	names := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var prop struct {
			Type        any    `json:"type"`
			Description string `json:"description"`
			Enum        []any  `json:"enum"`
			Items       any    `json:"items"`
			Properties  any    `json:"properties"`
		}
		if err := json.Unmarshal(schema.Properties[name], &prop); err != nil {
			continue
		}
		typ := ""
		switch v := prop.Type.(type) {
		case string:
			typ = v
		case []any:
			if len(v) > 0 {
				typ, _ = v[0].(string)
			}
		}
		kind := "string"
		switch typ {
		case "integer":
			kind = "integer"
		case "number":
			kind = "number"
		case "boolean":
			kind = "boolean"
		case "object", "array":
			kind = "json"
		default:
			if len(prop.Enum) > 0 {
				kind = "enum"
			}
		}
		_, present := args[name]
		f := mcpFormField{Name: name, Description: prop.Description, Required: required[name],
			Kind: kind, Value: argumentString(args[name]), Present: present}
		if kind == "enum" {
			for _, v := range prop.Enum {
				f.Enum = append(f.Enum, fmt.Sprint(v))
			}
			// Optional enums must stay unselected; only required ones get a
			// default so a call is still valid without touching the form.
			if f.Required && f.Value == "" && len(f.Enum) > 0 {
				f.Value = f.Enum[0]
			}
		}
		if kind == "boolean" {
			f.Bool = argumentBool(args[name])
		}
		fields = append(fields, f)
	}
	return fields, nil
}

func argumentString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

func argumentBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func (ed *Editor) applyMCPForm() {
	var doc map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(ed.Body)), &doc); err != nil {
		ed.mcpForm.Err = "JSON-RPC body 不是合法 JSON: " + err.Error()
		return
	}
	params, _ := doc["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
		doc["params"] = params
	}
	args, _ := params["arguments"].(map[string]any)
	if args == nil {
		args = map[string]any{}
		params["arguments"] = args
	}
	for _, f := range ed.mcpForm.Fields {
		switch f.Kind {
		case "boolean":
			if f.Required || f.Present || f.Bool {
				args[f.Name] = f.Bool
			} else {
				delete(args, f.Name)
			}
		case "number":
			if strings.TrimSpace(f.Value) == "" {
				delete(args, f.Name)
				continue
			}
			n, err := strconv.ParseFloat(strings.TrimSpace(f.Value), 64)
			if err != nil {
				ed.mcpForm.Err = f.Name + " 不是合法数字"
				return
			}
			args[f.Name] = n
		case "integer":
			if strings.TrimSpace(f.Value) == "" {
				delete(args, f.Name)
				continue
			}
			n, err := strconv.ParseInt(strings.TrimSpace(f.Value), 10, 64)
			if err != nil {
				ed.mcpForm.Err = f.Name + " 不是合法整数"
				return
			}
			args[f.Name] = n
		case "enum":
			if f.Value == mcpEnumUnset || strings.TrimSpace(f.Value) == "" {
				delete(args, f.Name)
				continue
			}
			args[f.Name] = f.Value
		case "json":
			if strings.TrimSpace(f.Value) == "" {
				delete(args, f.Name)
				continue
			}
			var value any
			if err := json.Unmarshal([]byte(f.Value), &value); err != nil {
				ed.mcpForm.Err = f.Name + " 不是合法 JSON"
				return
			}
			args[f.Name] = value
		default:
			if f.Required || f.Present || f.Value != "" {
				args[f.Name] = f.Value
			} else {
				delete(args, f.Name)
			}
		}
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		ed.mcpForm.Err = err.Error()
		return
	}
	ed.Body = string(raw)
	ed.resetBodyEditor()
	ed.mcpForm.Source = ed.Body
	ed.mcpForm.Err = ""
	ed.Dirty = true
}
