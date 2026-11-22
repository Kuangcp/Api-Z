package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/egoist/mygo/ui"

	"api-z/app"
)

const maxJSONTreeRows = 50_000

type jsonTreeNode struct {
	key      string
	path     string
	depth    int
	kind     string
	summary  string
	children []*jsonTreeNode
}

type jsonTreeRow struct {
	node  *jsonTreeNode
	depth int
	open  bool
}

func buildJSONTree(data []byte) (*jsonTreeNode, bool, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, false, err
	}
	truncated := false
	count := 0
	var build func(key, path string, depth int, v any) *jsonTreeNode
	build = func(key, path string, depth int, v any) *jsonTreeNode {
		count++
		node := &jsonTreeNode{key: key, path: path, depth: depth}
		switch x := v.(type) {
		case map[string]any:
			node.kind = "object"
			node.summary = fmt.Sprintf("{%d}", len(x))
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if count >= maxJSONTreeRows {
					truncated = true
					break
				}
				node.children = append(node.children, build(k, path+"/"+k, depth+1, x[k]))
			}
		case []any:
			node.kind = "array"
			node.summary = fmt.Sprintf("[%d]", len(x))
			for i, item := range x {
				if count >= maxJSONTreeRows {
					truncated = true
					break
				}
				node.children = append(node.children, build(fmt.Sprintf("%d", i), fmt.Sprintf("%s[%d]", path, i), depth+1, item))
			}
		case string:
			node.kind = "string"
			node.summary = strconvQuote(x)
		case json.Number:
			node.kind = "number"
			node.summary = x.String()
		case bool:
			node.kind = "boolean"
			if x {
				node.summary = "true"
			} else {
				node.summary = "false"
			}
		case nil:
			node.kind = "null"
			node.summary = "null"
		default:
			node.kind = "value"
			b, _ := json.Marshal(x)
			node.summary = string(b)
		}
		return node
	}
	root := build("", "", 0, value)
	return root, truncated, nil
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (ed *Editor) ensureJSONTree() {
	source := ed.jsonSource
	if ed.jsonTreeSource == source && (ed.jsonTreeRoot != nil || ed.jsonTreeError != "") {
		return
	}
	if ed.jsonEd == nil {
		return
	}
	if ed.jsonTreeLoading && ed.jsonTreeLoadingSource == source {
		return
	}
	text := ed.jsonEd.Buffer.String()
	ed.jsonTreeLoading = true
	ed.jsonTreeLoadingSource = source
	ed.jsonTreeError = ""
	if ed.root == nil || ed.root.win == nil {
		ed.finishJSONTree(source, text)
		return
	}
	win := ed.root.win
	id := ed.ID
	app.SafeGo("ui", func() {
		root, truncated, err := buildJSONTree([]byte(text))
		win.Update(func() {
			if ed.root.editorByID(id) == nil || ed.jsonSource != source {
				return
			}
			ed.jsonTreeLoading = false
			ed.jsonTreeLoadingSource = ""
			if err != nil {
				ed.jsonTreeError = err.Error()
				ed.jsonTreeRoot = nil
				ed.jsonTreeRows = nil
				ed.jsonTreeSource = source
				return
			}
			ed.applyJSONTree(root, truncated, source)
		})
	})
}

func (ed *Editor) finishJSONTree(source, text string) {
	root, truncated, err := buildJSONTree([]byte(text))
	ed.jsonTreeLoading = false
	ed.jsonTreeLoadingSource = ""
	if err != nil {
		ed.jsonTreeError = err.Error()
		ed.jsonTreeRoot = nil
		ed.jsonTreeRows = nil
		ed.jsonTreeSource = source
		return
	}
	ed.applyJSONTree(root, truncated, source)
}

func (ed *Editor) applyJSONTree(root *jsonTreeNode, truncated bool, source string) {
	ed.jsonTreeRoot = root
	ed.jsonTreeSource = source
	ed.jsonTreeTruncated = truncated
	ed.jsonTreeExpanded = map[string]bool{"": true}
	ed.rebuildJSONTreeRows()
}

func (ed *Editor) rebuildJSONTreeRows() {
	ed.jsonTreeRows = ed.jsonTreeRows[:0]
	if ed.jsonTreeRoot == nil {
		return
	}
	var walk func(n *jsonTreeNode)
	walk = func(n *jsonTreeNode) {
		if len(ed.jsonTreeRows) >= maxJSONTreeRows {
			ed.jsonTreeTruncated = true
			return
		}
		open := len(n.children) > 0 && ed.jsonTreeExpanded[n.path]
		ed.jsonTreeRows = append(ed.jsonTreeRows, jsonTreeRow{node: n, depth: n.depth, open: open})
		if open {
			for _, child := range n.children {
				walk(child)
			}
		}
	}
	walk(ed.jsonTreeRoot)
}

func (ed *Editor) jsonTreeView(c *ui.Context, sess *app.Session, snap app.SessionSnapshot) {
	t := c.Theme()
	ed.ensureJSONTree()
	if ed.jsonTreeLoading {
		ui.Text(c, "正在解析 JSON 树…").Padding(12).TextColor(t.TextMuted)
		return
	}
	if ed.jsonTreeError != "" {
		ui.Text(c, "JSON 解析失败: "+ed.jsonTreeError).Padding(12).TextColor(t.Danger)
		return
	}
	if ed.jsonTreeRoot == nil {
		ui.Text(c, "JSON 解析失败，无法显示树。").Padding(12).TextColor(t.Danger)
		return
	}
	ui.Row(c).Padding(4, 8).Gap(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, fmt.Sprintf("%d 行", len(ed.jsonTreeRows))).FontSize(10.5).TextColor(t.TextMuted)
		if ed.jsonTreeTruncated {
			ui.Text(c, fmt.Sprintf("已截断到 %d 节点", maxJSONTreeRows)).FontSize(10.5).TextColor(t.Warning)
		}
		ui.Spacer(c)
		if ui.Button(c, "展开全部").Clicked() {
			ed.expandAllJSONTree(true)
		}
		if ui.Button(c, "收起全部").Clicked() {
			ed.expandAllJSONTree(false)
		}
	})
	ui.List(c, &ed.jsonTreeList, len(ed.jsonTreeRows), func(i int) {
		row := ed.jsonTreeRows[i]
		node := row.node
		btn := ui.ButtonBase(c).Label(node.key).Justify(ui.Start).Padding(1, 4).Radius(3)
		if btn.Hovered() {
			btn.Background(t.SurfaceHover)
		}
		btn.Children(func() {
			panResponseRow(c, ed.respPanX, func() {
				ui.Box(c).Width(float32(node.depth) * 14)
				if len(node.children) > 0 {
					icon := iconChevronRight
					if row.open {
						icon = iconChevronDown
					}
					ui.Icon(c, icon).FontSize(11).TextColor(t.TextMuted).Width(14)
				} else {
					ui.Box(c).Width(14)
				}
				if node.key == "" {
					ui.Text(c, "root").Font("monospace").FontSize(11.5).TextColor(t.TextMuted)
				} else {
					ui.Text(c, clipLine(node.key, 120)).Font("monospace").FontSize(11.5).TextColor(t.Accent)
					ui.Text(c, ": ").Font("monospace").FontSize(11.5).TextColor(t.TextMuted)
				}
				ui.Text(c, clipLine(node.summary, 600)).Font("monospace").FontSize(11.5).
					TextColor(jsonTreeValueColor(t, node.kind)).SingleLine()
			})
		})
		if btn.Clicked() && len(node.children) > 0 {
			ed.jsonTreeExpanded[node.path] = !ed.jsonTreeExpanded[node.path]
			ed.rebuildJSONTreeRows()
		}
	}).Grow(1).Padding(6, 8).HandleInput(func(ev ui.InputEvent) bool { return shiftWheelPan(ev, &ed.respPanX) })
	_ = sess
	_ = snap
}

func (ed *Editor) expandAllJSONTree(open bool) {
	if ed.jsonTreeRoot == nil {
		return
	}
	if open {
		var walk func(n *jsonTreeNode)
		walk = func(n *jsonTreeNode) {
			if len(n.children) > 0 {
				ed.jsonTreeExpanded[n.path] = true
				for _, child := range n.children {
					walk(child)
				}
			}
		}
		walk(ed.jsonTreeRoot)
	} else {
		ed.jsonTreeExpanded = map[string]bool{"": true}
	}
	ed.rebuildJSONTreeRows()
}

func jsonTreeValueColor(t *ui.Theme, kind string) ui.Color {
	switch kind {
	case "string":
		return t.Success
	case "number", "boolean":
		return t.Warning
	case "null":
		return t.TextMuted
	default:
		return t.TextMuted
	}
}
