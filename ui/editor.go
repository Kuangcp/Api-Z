package ui

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"api-z/app"
	"api-z/httpclient"
)

// gutterDigits is the least digits body editors reserve for line numbers:
// the text is the focus, so the gutter stays narrow.
const gutterDigits = 2

type Editor struct {
	root *Root

	ID           string
	CollectionID string
	FolderID     string
	UpdatedAt    int64
	Name         string
	Method       string
	URL          string
	Headers      string
	Params       string
	Body         string
	MetaJSON     string
	Auth         app.Auth
	authVisible  map[string]bool

	// Virtual marks a catalog leaf opened from an MCP folder. It is never
	// written back to SQLite; the folder binding owns the configuration.
	Virtual bool
	McpItem app.MCPItem

	Dirty  bool
	ReqTab int

	Assertions        []app.Assertion
	AssertionResults  []app.AssertionResult
	Extractions       []app.Extraction
	ExtractionResults []app.ExtractionResult
	SchemaResult      app.SchemaValidation
	assertionSource   string
	Cases             []app.RequestCase
	bodySchemaMode    bool
	bodySchemaFields  []bodySchemaField
	bodySchemaSource  string
	bodySchemaErr     string

	wsSess          *app.WSSession
	wsSettings      app.WSSettings
	wsInput         string
	wsErr           string
	wsList          ui.ListState
	wsSelected      int
	wsPayload       string
	wsPayloadBin    bool
	wsPayloadEd     *editor.State
	wsSplit         float32
	wsHideHeartbeat bool
	wsHScroll       ui.ScrollState
	wsIdx           []int
	wsIdxLen        int
	wsIdxFirst      int
	wsSnippetOpen   bool
	wsSnippetQuery  string
	wsSnippetTags   []string
	wsHistoryOpen   bool
	wsHistory       []app.WSHistoryEntry
	wsHistoryErr    string
	wsHistoryClear  bool

	bodyEd   *editor.State
	bodyVer  uint64
	bodyKind int

	paramsKV      kvState
	headersKV     kvState
	formKV        kvState
	multipartKV   kvState
	mcpArgsMode   int
	mcpForm       mcpFormState
	mcpViewMode   int
	mcpMsgs       []mcpMessage
	mcpSeenEvents int
	mcpJSONSource string
	mcpMsgSel     int
	mcpMsgEd      *editor.State
	mcpMsgList    ui.ListState
	mcpMsgSplit   float32

	StreamMode   int
	viewSniffed  bool
	viewPicked   bool
	ResponseWrap bool
	respPanX     float32
	RespTab      int
	RawList      ui.ListState
	ModelList    ui.ListState
	AguiList     ui.ListState
	RunList      ui.ListState
	runCache     runTimelineCache
	RequestList  ui.ListState
	md           markdown.Options

	SelectedEvent    int
	EventSplit       float32
	eventIdx         int
	eventEd          *editor.State
	agui             httpclient.AguiSnapshot
	aguiVer          uint64
	aguiRows         []aguiRow
	aguiSpans        []aguiMsgSpan
	aguiFocus        string
	aguiFocusPending bool
	modelVer         uint64
	modelLines       []string
	modelMarkdown    bool
	modelMdRows      []string
	modelMdVer       uint64

	jsonOpen              bool
	jsonSource            string
	jsonAutoSource        string
	jsonEd                *editor.State
	jsonTreeMode          int
	jsonTreeSource        string
	jsonTreeRoot          *jsonTreeNode
	jsonTreeRows          []jsonTreeRow
	jsonTreeList          ui.ListState
	jsonTreeExpanded      map[string]bool
	jsonTreeTruncated     bool
	jsonTreeLoading       bool
	jsonTreeLoadingSource string
	jsonTreeError         string

	binImage        ui.ImageSource
	binImageSource  string
	binImageLoading bool
	binImageLoadSrc string
	binImageErr     string

	autoOpen  bool
	autoField string
	autoStart int
	autoEnd   int

	saveMu  sync.Mutex
	saveGen uint64

	hist                 *app.HARResponse
	histLines            []string
	histList             ui.ListState
	histJSON             bool
	histJSONEd           *editor.State
	histStreamMode       int
	histModelLines       []string
	histModelMarkdown    bool
	histModelMdRows      []string
	histModelList        ui.ListState
	histUsage            httpclient.TokenUsage
	histModel            string
	histAguiRows         []aguiRow
	histAguiList         ui.ListState
	histRunID            string
	histRunRows          []app.Exchange
	histRunSteps         map[string][]app.AgentRunStep
	histRunList          ui.ListState
	histAguiFocusPending bool
	histEvents           []httpclient.SSEEvent
	histLineEvent        []int
	histSelectedEvent    int
	histEventIdx         int
	histEventEd          *editor.State
	histEventSplit       float32
}

type aguiRow struct {
	kind  httpclient.AguiKind
	msg   httpclient.AguiMessage
	text  string
	role  string
	first bool
	last  bool
}

// aguiMsgSpan records the rows one message owns in Editor.aguiRows, so a
// growing stream only re-splits its tail instead of the whole reply.
type aguiMsgSpan struct {
	key     aguiMsgKey
	start   int
	count   int
	textLen int
}

type aguiMsgKey struct {
	kind httpclient.AguiKind
	id   string
	role string
}

func NewEditor(root *Root, req app.Request) *Editor {
	ed := &Editor{
		root:              root,
		ID:                req.ID,
		CollectionID:      req.CollectionID,
		FolderID:          req.FolderID,
		UpdatedAt:         req.UpdatedAt,
		Name:              req.Name,
		Method:            req.Method,
		URL:               req.URL,
		Headers:           req.HeadersText,
		Params:            req.ParamsText,
		Body:              req.BodyText,
		MetaJSON:          req.MetaJSON,
		Auth:              app.ParseAuth(req.MetaJSON),
		Assertions:        app.ParseAssertions(req.MetaJSON),
		Extractions:       app.ParseExtractions(req.MetaJSON),
		Cases:             app.ParseCases(req.MetaJSON),
		wsSettings:        app.ParseWSSettings(req.MetaJSON),
		authVisible:       map[string]bool{},
		md:                markdown.Options{Reveal: &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1}},
		SelectedEvent:     -1,
		EventSplit:        70,
		eventIdx:          -1,
		mcpMsgSel:         -1,
		mcpMsgSplit:       65,
		histSelectedEvent: -1,
		wsSelected:        -1,
		wsSplit:           70,
		wsSnippetTags:     []string{"ws"},
		histEventIdx:      -1,
		histEventSplit:    70,
	}
	ed.paramsKV.Mode = 1
	ed.headersKV.Mode = 1
	ed.formKV.Mode = 1
	ed.formKV.Form = true
	ed.multipartKV.Mode = 1
	ed.multipartKV.Multipart = true
	ed.bodyKind = inferBodyKind(ed.Headers)
	ed.resetBodyEditor()
	ed.migrateParamsToURL()
	return ed
}

func (ed *Editor) resetBodyEditor() {
	buf := editor.NewBuffer(ed.Body)
	buf.SetLanguage(editor.LanguageFor("body.json"))
	ed.bodyEd = &editor.State{Buffer: buf, GutterDigits: gutterDigits}
	ed.bodyEd.OnCompletion = ed.completeBody
	ed.bodyVer = buf.Version()
}

func (ed *Editor) bodyState() *editor.State {
	if ed.bodyEd == nil {
		ed.resetBodyEditor()
	}
	return ed.bodyEd
}

func (ed *Editor) syncBody() {
	if ed.bodySchemaMode {
		return
	}
	kind := inferBodyKind(ed.Headers)
	if ed.bodyEd != nil && kind != bodyForm && kind != bodyMultipart {
		ed.Body = ed.bodyEd.Buffer.String()
	}
}

// ensureBodyKind carries the latest text between the raw editor and the form
// table when Content-Type is changed from the Headers tab.
func (ed *Editor) ensureBodyKind(kind int) {
	if kind == ed.bodyKind {
		return
	}
	if ed.bodyKind != bodyForm && ed.bodyKind != bodyMultipart && ed.bodyEd != nil {
		ed.Body = ed.bodyEd.Buffer.String()
	}
	ed.formKV.Source = ""
	ed.multipartKV.Source = ""
	if kind != bodyForm && kind != bodyMultipart {
		ed.resetBodyEditor()
	}
	ed.bodyKind = kind
}

func (ed *Editor) snapshotRequest() (app.Request, uint64) {
	ed.syncBody()
	meta := app.MergeAuth(ed.MetaJSON, ed.Auth)
	meta = app.MergeAssertions(meta, ed.Assertions)
	meta = app.MergeExtractions(meta, ed.Extractions)
	meta = app.MergeCases(meta, ed.Cases)
	if ed.isWS() {
		meta = app.MergeWSSettings(meta, ed.wsSettings)
	}
	req := app.Request{
		ID:          ed.ID,
		Name:        ed.Name,
		Method:      ed.Method,
		URL:         ed.URL,
		HeadersText: ed.Headers,
		ParamsText:  ed.Params,
		BodyText:    ed.Body,
		MetaJSON:    meta,
	}
	ed.saveMu.Lock()
	ed.saveGen++
	gen := ed.saveGen
	ed.saveMu.Unlock()
	return req, gen
}

// writeSnapshot writes req unless a newer snapshot has replaced it. Older
// background autosaves therefore never overwrite newer manual saves.
func (ed *Editor) writeSnapshot(req app.Request, gen uint64) error {
	ed.saveMu.Lock()
	defer ed.saveMu.Unlock()
	if gen != ed.saveGen {
		return nil
	}
	updated, err := ed.root.store.SaveRequestVersion(req)
	if err == nil {
		ed.UpdatedAt = updated
	}
	return err
}

func (ed *Editor) reloadRequest(req app.Request) {
	ed.CollectionID = req.CollectionID
	ed.FolderID = req.FolderID
	ed.UpdatedAt = req.UpdatedAt
	ed.Name = req.Name
	ed.Method = req.Method
	ed.URL = req.URL
	ed.Headers = req.HeadersText
	ed.Params = req.ParamsText
	ed.Body = req.BodyText
	ed.MetaJSON = req.MetaJSON
	ed.Auth = app.ParseAuth(req.MetaJSON)
	ed.Assertions = app.ParseAssertions(req.MetaJSON)
	ed.Extractions = app.ParseExtractions(req.MetaJSON)
	ed.Cases = app.ParseCases(req.MetaJSON)
	ed.wsSettings = app.ParseWSSettings(req.MetaJSON)
	ed.bodyKind = inferBodyKind(ed.Headers)
	ed.bodySchemaMode = false
	ed.bodySchemaFields = nil
	ed.bodySchemaSource = ""
	ed.formKV.Source = ""
	ed.multipartKV.Source = ""
	ed.headersKV.Source = ""
	ed.paramsKV.Source = ""
	ed.resetBodyEditor()
	ed.AssertionResults = nil
	ed.ExtractionResults = nil
	ed.SchemaResult = app.SchemaValidation{}
	ed.assertionSource = ""
	ed.Dirty = false
}

func (ed *Editor) Save() error {
	if ed.Virtual {
		return nil
	}
	req, gen := ed.snapshotRequest()
	if err := ed.writeSnapshot(req, gen); err != nil {
		return err
	}
	ed.MetaJSON = req.MetaJSON
	ed.Dirty = false
	return nil
}

// saveNow writes pending edits synchronously for explicit save points.
func (ed *Editor) saveNow() error {
	if ed.Virtual || !ed.Dirty {
		return nil
	}
	req, gen := ed.snapshotRequest()
	if err := ed.writeSnapshot(req, gen); err != nil {
		return err
	}
	ed.MetaJSON = req.MetaJSON
	ed.Dirty = false
	return nil
}

func (ed *Editor) requestPane(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		ed.requestHeader(c)
		tabs := []string{"Body", "Params", "Headers", "Auth", "断言", "用例"}
		if ed.isWS() {
			tabs = append(tabs, "WS")
		}
		if ed.ReqTab >= len(tabs) {
			ed.ReqTab = 0
		}
		compactTabs(c, &ed.ReqTab, tabs...)
		switch ed.ReqTab {
		case 0:
			if _, ok := app.MCPRequestInfo(ed.MetaJSON); ok {
				ed.mcpArgsPane(c)
				break
			}
			if ed.isWS() {
				ui.Text(c, "WebSocket 不使用请求 Body；在右侧输入框发送文本消息。").
					Padding(12).TextColor(c.Theme().TextMuted)
				break
			}
			ed.bodyToolbar(c)
			kind := inferBodyKind(ed.Headers)
			ed.ensureBodyKind(kind)
			if kind == bodyJSON {
				if _, schema := ed.openAPIBodySchema(); schema != nil && ed.bodySchemaMode {
					ed.bodySchemaForm(c, schema)
					break
				}
			}
			if kind == bodyForm {
				ed.root.kvEditor(c, ed, "body",
					"每行 Key / Value；发送时按 application/x-www-form-urlencoded 编码。",
					&ed.Body, &ed.formKV)
				break
			}
			if kind == bodyMultipart {
				ed.root.kvEditor(c, ed, "body",
					"每行 Key / Value；Value 以 @ 开头表示本地文件；发送为 multipart/form-data。",
					&ed.Body, &ed.multipartKV)
				break
			}
			st := ed.bodyState()
			st.Font = ed.root.bodyEditorFont()
			noBody := kind == bodyNone
			st.ReadOnly = noBody
			view := editor.View(c, st).Grow(1).FillWidth()
			view.Disabled(noBody)
			if st.Buffer.Version() != ed.bodyVer {
				ed.Dirty = true
				ed.bodyVer = st.Buffer.Version()
			}
		case 1:
			ed.paramsEditor(c)
		case 2:
			ed.root.kvEditor(c, ed, "headers", "每行 Name: Value；`! ` 前缀只编辑不发送。", &ed.Headers, &ed.headersKV)
		case 3:
			ed.authPane(c)
		case 4:
			ed.assertionsPane(c)
		case 5:
			ed.casesPane(c)
		case 6:
			ed.wsSettingsPane(c)
		}
	})
}

func (ed *Editor) requestHeader(c *ui.Context) {
	t := c.Theme()
	sess := ed.root.session(ed.ID)
	running := sess.Running()
	methods := []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "MCP", "WS"}
	ui.Row(c).Height(paneHeaderHeight).Padding(0, 8).Gap(6).AlignItems(ui.Center).Children(func() {
		// Method, URL and send share one box: a single border around the
		// field, with the method as its left segment and the action flush
		// against the right edge.
		inner := float32(controlHeight - 2)
		field := ui.Row(c).Height(controlHeight).Grow(1).Background(t.Surface).
			Border(1, t.Border).Radius(t.Space(1.5)).Clip().AlignItems(ui.Center)
		var trigger, url ui.Element
		field.Children(func() {
			methodSel := ui.SelectBase(c, &ed.Method)
			trigger = methodSel.Trigger
			trigger.Label("方法").Height(inner).Padding(0, 3).Radius(0).
				Justify(ui.Start).AlignItems(ui.Center)
			if trigger.Hovered() {
				trigger.Background(t.SurfaceHover)
			}
			trigger.Children(func() {
				ui.Text(c, ed.Method).FontSize(12).Bold().TextColor(methodColor(c, ed.Method))
			})
			methodSel.Popup(func(panel ui.Element) {
				panel.Padding(4).Background(t.Surface).Border(1, t.Border).Radius(6)
				for _, m := range methods {
					item := methodSel.Item(m).Padding(3, 8).Radius(4)
					if item.Highlighted() {
						item.Background(t.Accent.Alpha(0.14))
					}
					item.Children(func() {
						ui.Text(c, m).FontSize(12).TextColor(methodColor(c, m))
					})
				}
			})
			if trigger.Changed() {
				ed.Dirty = true
				ed.root.updateTreeRequestMethod(ed.ID, ed.Method)
			}
			ui.Box(c).Width(1).Height(14).Background(t.Border)
			url = ed.root.urlInput(c, &ed.URL).Height(inner)
			urlChanged := url.Changed()
			if urlChanged {
				ed.Dirty = true
			}
			ed.root.varAutocomplete(c, ed, "url", url, &ed.URL, urlChanged)
			if url.Submitted() {
				ed.send()
			}
			if !running {
				action := iconAction(c, iconSend, "发送", t.Accent, t.AccentHover).Height(inner)
				if action.Clicked() {
					ed.send()
				}
			} else {
				action := iconAction(c, iconStop, "停止请求", t.Danger,
					t.Danger.Mix(t.Text, 0.25)).Height(inner)
				if action.Clicked() {
					sess.Cancel()
				}
			}
		})
		switch {
		case url.Focused() || trigger.Focused():
			field.BorderColor(t.Accent)
		case field.Hovered():
			field.BorderColor(t.Border.Mix(t.Text, 0.25))
		}
	})
}

func (ed *Editor) authPane(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(10).Gap(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "认证类型").Width(140).TextColor(t.TextMuted)
			option := authTypeOption(ed.Auth.Type)
			if ui.Select(c, &option, authTypeOptions).Width(180).Changed() {
				ed.Auth.Type = authTypeFromOption(option)
				ed.Dirty = true
			}
		})
		switch ed.Auth.Type {
		case "inherit":
			eff := ed.root.tree.EffectiveAuth(ed.ID)
			label := authTypeLabel(eff.Type)
			if eff.Type == "" || eff.Type == "inherit" {
				ui.Text(c, "父级未配置认证，发送时不会附加认证头。").
					FontSize(12).TextColor(t.TextMuted)
			} else {
				ui.Text(c, "继承自集合 / 文件夹："+label).FontSize(12).TextColor(t.TextMuted)
				ui.Text(c, "发送时自动注入；切换到其他类型可覆盖。").
					FontSize(11).TextColor(t.TextMuted)
			}
		case "noauth", "noAuth":
			ui.Text(c, "不附加认证头，也不会继承父级认证，不发送 Cookie。").TextColor(t.TextMuted)
		case "cookie":
			ui.Text(c, "发送时使用 Cookie 管理中匹配目标域名的已保存 Cookie；不附加认证头。").
				FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, "未选择 Cookie 的请求不会自动携带或保存 Cookie。").
				FontSize(11).TextColor(t.TextMuted)
		case "bearer":
			ed.authField(c, "Token", "token", &ed.Auth.Bearer, true)
			ui.Text(c, "发送时附加 Authorization: Bearer <token>。").
				FontSize(11).TextColor(t.TextMuted)
		case "basic":
			ed.authField(c, "用户名", "username", &ed.Auth.Basic, false)
			ed.authField(c, "密码", "password", &ed.Auth.Basic, true)
			ui.Text(c, "发送时附加 Authorization: Basic base64(username:password)。").
				FontSize(11).TextColor(t.TextMuted)
		case "jwt":
			ed.authField(c, "Secret", "secret", &ed.Auth.JWT, true)
			ed.authField(c, "Issuer", "iss", &ed.Auth.JWT, false)
			ed.authField(c, "Subject", "sub", &ed.Auth.JWT, false)
			ed.authField(c, "Audience", "aud", &ed.Auth.JWT, false)
			ed.authField(c, "有效期（秒）", "expires", &ed.Auth.JWT, false)
			ed.authField(c, "附加 Claims JSON", "claims", &ed.Auth.JWT, false)
			ui.Text(c, "发送时生成 HS256 JWT 并附加 Authorization: Bearer <token>。").
				FontSize(11).TextColor(t.TextMuted)
		case "apikey":
			ed.authField(c, "Key", "key", &ed.Auth.APIKey, false)
			ed.authField(c, "Value", "value", &ed.Auth.APIKey, true)
			in := authValue(ed.Auth.APIKey, "in")
			if in == "" {
				in = "header"
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "添加到").Width(140).TextColor(t.TextMuted)
				if ui.Select(c, &in, []string{"header", "query"}).Label("API Key 位置").Width(160).Changed() {
					setAuthValue(&ed.Auth.APIKey, "in", in)
					ed.Dirty = true
				}
			})
			ui.Text(c, "header 写入请求头；query 追加到 URL 查询参数。").
				FontSize(11).TextColor(t.TextMuted)
		}
	})
}

func (ed *Editor) authField(c *ui.Context, label, key string, list *[]app.AuthProperty, secret bool) {
	t := c.Theme()
	val := authValue(*list, key)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(140).TextColor(t.TextMuted)
		input := ui.TextInput(c, &val).Grow(1)
		if secret {
			shown := ed.authVisible[key]
			if !shown {
				input = input.Password()
			}
			eyeLabel := "显示 " + label
			eyeIcon := iconEye
			if shown {
				eyeLabel = "隐藏 " + label
				eyeIcon = iconEyeOff
			}
			if iconButtonPlain(c, eyeIcon, eyeLabel).Clicked() {
				ed.authVisible[key] = !shown
			}
			copyBtn := iconButtonPlain(c, iconCopy, "复制 "+label).Disabled(val == "")
			if copyBtn.Clicked() {
				c.WriteClipboard(val)
				c.Toast("已复制 " + label)
			}
		}
		if input.Changed() {
			setAuthValue(list, key, val)
			ed.Dirty = true
		}
	})
}

func authTypeLabel(typ string) string {
	switch typ {
	case "bearer":
		return "Bearer Token"
	case "basic":
		return "Basic Auth"
	case "apikey":
		return "API Key"
	case "jwt":
		return "JWT"
	case "cookie":
		return "Cookie"
	case "noauth", "noAuth":
		return "noAuth"
	default:
		return "Inherit"
	}
}

func authValue(list []app.AuthProperty, key string) string {
	for _, p := range list {
		if p.Key == key {
			return p.Value
		}
	}
	return ""
}

func setAuthValue(list *[]app.AuthProperty, key, value string) {
	for i := range *list {
		if (*list)[i].Key == key {
			(*list)[i].Value = value
			return
		}
	}
	*list = append(*list, app.AuthProperty{Key: key, Value: value, Type: "string"})
}

func (ed *Editor) buildSpec() httpclient.Spec {
	spec, _ := ed.buildSpecE()
	return spec
}

func (ed *Editor) buildSpecE() (httpclient.Spec, error) {
	ed.syncBody()
	auth := ed.Auth
	if strings.EqualFold(auth.Type, "inherit") || auth.Type == "" {
		auth = ed.root.tree.EffectiveAuth(ed.ID)
	}
	body := ed.Body
	if inferBodyKind(ed.Headers) == bodyNone {
		body = ""
	}
	spec, err := app.BuildSpecE(ed.Method, ed.URL, ed.Headers, ed.Params, body, auth, ed.root.env.Map())
	if err != nil {
		return httpclient.Spec{}, err
	}
	readMS, totalMS := ed.root.requestTimeoutsMS()
	spec.ReadTimeout = time.Duration(readMS) * time.Millisecond
	spec.RequestTimeout = time.Duration(totalMS) * time.Millisecond
	spec.ModelPaths = ed.root.modelExtractPaths()
	ed.resetMCPResponse()
	return spec, nil
}

func (ed *Editor) send() {
	if ed.root == nil || ed.root.store == nil {
		return
	}
	if err := ed.Save(); err != nil {
		ed.root.err = err.Error()
		return
	}
	ed.root.refreshRequestRow(ed)
	if ed.isWS() {
		if ed.wsSess != nil && ed.wsSess.Snapshot().State == app.WSStateOpen && strings.TrimSpace(ed.wsInput) != "" {
			ed.sendWSText()
		} else {
			ed.connectWS()
		}
		return
	}
	if info, ok := ed.mcpInfo(); ok {
		ed.sendMCP(info)
		return
	}
	spec, err := ed.buildSpecE()
	if err != nil {
		ed.root.err = err.Error()
		return
	}
	ed.root.err = ""
	ed.resetResponseState()
	ed.root.touchMRU(ed.ID)
	if ed.root.agentRuns != nil {
		// A resumed Agent request carries tool output for a call seen in an
		// earlier response; attach it before this request starts.
		ed.root.agentRuns.ApplyToolResults(spec.Body, ed.ID)
	}
	sess := ed.root.session(ed.ID)
	sess.SetRunHint(app.MergeRunHints(app.RunHintFromMeta(ed.MetaJSON), app.RunHintFromSpec(spec)))
	sess.Start(spec)
	ed.root.status = "请求中: " + ed.Method + " " + app.RedactURL(spec.URL)
}

func (ed *Editor) resetResponseState() {
	ed.viewSniffed = false
	ed.viewPicked = false
	ed.SelectedEvent = -1
	ed.eventIdx = -1
	ed.eventEd = nil
	ed.jsonAutoSource = ""
	ed.RawList.FollowEnd = true
	ed.ModelList.FollowEnd = true
	ed.AguiList.FollowEnd = true
	ed.aguiFocus = ""
	ed.aguiFocusPending = false
	ed.AssertionResults = nil
	ed.ExtractionResults = nil
	ed.SchemaResult = app.SchemaValidation{}
	ed.assertionSource = ""
}

// replayFixture drives a recorded response through the normal Session state
// machine, so SSE parsing, AGUI, usage and assertions behave exactly as live.
func (ed *Editor) replayFixture(fx app.Fixture) {
	if ed.root == nil || ed.root.store == nil {
		return
	}
	if err := ed.Save(); err != nil {
		ed.root.err = err.Error()
		return
	}
	spec, err := ed.buildSpecE()
	if err != nil {
		ed.root.err = err.Error()
		return
	}
	ed.root.err = ""
	ed.resetResponseState()
	if ed.root.agentRuns != nil {
		ed.root.agentRuns.ApplyToolResults(spec.Body, ed.ID)
	}
	sess := ed.root.session(ed.ID)
	sess.SetRunHint(app.MergeRunHints(app.RunHintFromMeta(ed.MetaJSON), app.RunHintFromSpec(spec)))
	sess.StartFixture(spec, fx)
	ed.root.status = "回放 Fixture: " + fx.Name
}

func (ed *Editor) focusRunStep(toolCallID string) {
	ed.RespTab = 0
	ed.StreamMode = 2
	ed.viewPicked = true
	ed.aguiFocus = toolCallID
	ed.aguiFocusPending = true
}

func (ed *Editor) saveResponseFixture(sess *app.Session) (app.Fixture, error) {
	fx := app.BuildFixture(ed.ID, ed.Name, sess)
	return fx, app.SaveFixture(ed.root.paths, fx)
}

func (ed *Editor) bodyToolbar(c *ui.Context) {
	t := c.Theme()
	kind := inferBodyKind(ed.Headers)
	options := []string{"无 Body", "JSON", "表单", "Multipart", "XML"}
	cur := options[kind]
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 6).BorderWidth(0, 0, 1, 0).
		BorderColor(t.Border).Children(func() {
		ui.Text(c, "类型").FontSize(11).TextColor(t.TextMuted)
		kindSel := ui.SelectBase(c, &cur)
		kindSel.Trigger.Label("Body 类型").Padding(2, 6).Radius(4)
		if kindSel.Trigger.Hovered() {
			kindSel.Trigger.Background(t.SurfaceHover)
		}
		kindSel.Trigger.Children(func() {
			ui.Text(c, cur).FontSize(12).TextColor(t.Text)
			ui.Box(c).Width(4)
			ui.Text(c, "▾").FontSize(9).TextColor(t.TextMuted)
		})
		kindSel.Popup(func(panel ui.Element) {
			panel.Padding(4).Background(t.Surface).Border(1, t.Border).Radius(6)
			for _, option := range options {
				item := kindSel.Item(option).Padding(3, 8).Radius(4)
				if item.Highlighted() {
					item.Background(t.Accent.Alpha(0.14))
				}
				item.Children(func() { ui.Text(c, option).FontSize(12) })
			}
		})
		if kindSel.Trigger.Changed() {
			ed.Headers = setBodyContentType(ed.Headers, cur)
			ed.headersKV.Source = ""
			ed.Dirty = true
		}
		ui.Spacer(c)
		if kind == bodyJSON {
			if _, schema := ed.openAPIBodySchema(); schema != nil {
				label := "Schema 表单"
				if ed.bodySchemaMode {
					label = "JSON 文本"
				}
				if ui.Button(c, label).Clicked() {
					ed.toggleBodySchemaForm()
				}
			}
		}
		if kind == 1 {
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
}

const (
	bodyNone = iota
	bodyJSON
	bodyForm
	bodyMultipart
	bodyXML
)

func inferBodyKind(headers string) int {
	for _, line := range strings.Split(headers, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "! ") {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), "Content-Type") {
			continue
		}
		ct := strings.ToLower(strings.TrimSpace(value))
		switch {
		case strings.Contains(ct, "json"):
			return bodyJSON
		case strings.Contains(ct, "x-www-form-urlencoded"):
			return bodyForm
		case strings.Contains(ct, "multipart/form-data"):
			return bodyMultipart
		case strings.Contains(ct, "xml"):
			return bodyXML
		}
	}
	return bodyNone
}

func setBodyContentType(headers, label string) string {
	var ct string
	switch label {
	case "JSON":
		ct = "application/json"
	case "表单":
		ct = "application/x-www-form-urlencoded"
	case "Multipart":
		ct = "multipart/form-data"
	case "XML":
		ct = "application/xml"
	}
	var lines []string
	for _, line := range strings.Split(headers, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		name, _, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(trimmed, "! ")), ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), "Content-Type") &&
			!strings.HasPrefix(trimmed, "! ") {
			continue
		}
		lines = append(lines, line)
	}
	if ct != "" {
		lines = append(lines, "Content-Type: "+ct)
	}
	return strings.Join(lines, "\n")
}

func prettyJSON(text string) (string, bool) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(text), "", "  "); err != nil {
		return text, false
	}
	return buf.String(), true
}

func (ed *Editor) isWS() bool {
	return strings.EqualFold(strings.TrimSpace(ed.Method), "WS")
}

func (ed *Editor) closeWS() {
	if ed.wsSess != nil {
		ed.wsSess.Close(1000, "closed")
	}
}
