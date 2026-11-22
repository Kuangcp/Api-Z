# WebSocket 调试设计

状态：第一版已实现（连接/文本/二进制摘要/心跳/全局 Snippets/WS 设置）；二进制保存、自动重连、历史后置。日期：2026-11-21。

目标：在现有 HTTP/SSE 调试与虚拟化响应体验上，增加长连接 WebSocket 调试，同时不把长连接状态塞进 `app.Session` 的请求/响应模型。第一版优先保证连接、收发、心跳、片段（snippet）和性能边界正确。

## 1. 范围

### 第一版做

- 单条 WebSocket 连接：`ws://` / `wss://`，自定义 Headers、Params、Auth、环境变量、Cookie jar、代理。
- 连接状态：connecting / open / closing / closed / failed，显示握手 HTTP 错误、close code/reason。
- 文本消息收发；二进制消息先只展示大小/摘要并支持保存到文件。
- 消息列表：方向、类型、时间、大小、payload；虚拟化、自动跟随、清空、点击查看完整 payload。
- 应用层心跳：可配置间隔与 payload，仅在连接 open 时定时发送，日志标记 `heartbeat`。
- WebSocket 控制帧 Ping/Pong 统计；可选周期 Ping。
- 全局 Snippets：带标签的预设文本库，WS 输入框可筛选填入；同一库可复用到后续 HTTP/GraphQL 等场景。
- 每个标签独立连接；切换 Tab / 集合不关闭其他连接；关闭标签或应用时关闭连接。
- 完整的 headless/httptest 覆盖，包含并发写、心跳、关闭和二进制。

### 第一版不做

- 自动重连、指数退避、断线期间离线队列。
- Socket.IO / STOMP / MQTT 等上层协议。
- WebSocket 历史回看/重放（先只保留当前会话日志）。
- 二进制消息编辑器、文件直传、分片消息手动组装。
- stdin/CLI 交互式 WS runner。
- 保存/同步消息日志（spool 本地 artifacts，不进 Git）。

## 2. 关键决策

| 决策 | 选择 | 理由 |
|---|---|---|
| 库 | `github.com/coder/websocket` | `DialOptions.HTTPClient` 可直接复用现有 `http.Client`（代理、Cookie jar、TLS、重定向）；context 友好；支持 compression/subprotocol；纯 Go |
| 数据模型 | 请求 `method = "WS"` | 不新增 SQLite 列；树/标签/变量/Auth/Headers 全部复用；路由点明确 |
| 会话 | 独立 `app.WSSession` | HTTP `Session` 是 request→response 单向流；WS 是长连接双向帧，强行复用会污染 SSE/HAR 逻辑 |
| 写入 | 单 writer goroutine + 有界队列 | 用户发送、心跳、关闭全部串行化，避免并发写帧 |
| 消息存储 | JSONL spool + 内存摘要 | 不在内存保留大 payload；UI 虚拟化只读摘要，点击按需读全文 |
| Snippets | 全局 `<config>/snippets/` + 标签 | 一条一个文件、`index.json` 索引；跨请求复用与 Git 同步；标签区分场景 |

## 3. 数据模型

请求 `meta_json.ws`：

```json
{
  "subprotocols": "chat, json",
  "compression": false,
  "origin": "",
  "handshakeTimeoutMs": 15000,
  "readLimitBytes": 16777216,
  "pingIntervalMs": 30000,
  "heartbeat": {
    "enabled": true,
    "intervalMs": 30000,
    "payload": "{\"type\":\"ping\"}"
  }
}
```

- 所有字段可缺省；缺省使用默认值。
- `method="WS"` 时 Body 区只读/隐藏；URL 使用 `ws://` 或 `wss://`。
- Headers 中 `Sec-WebSocket-*`、`Upgrade`、`Connection`、`Host`、`Content-Length` 由握手层接管；用户写了也不透传。

### 3.1 全局 Snippets

Snippets 不属于单个请求，存 `<config>/snippets/`，一条一个文件：

```text
<config>/snippets/
  index.json                 # {"version":1,"snippets":[{"id":"s1","file":"s1.json"}]}
  s1.json                    # {"id","name","payload","tags","createdAt","updatedAt"}
  s2.json
```

- `index.json` 只做目录与顺序索引；单个文件损坏时保留原文件并提示。
- 旧版 `<config>/snippets.json` 首次加载自动迁移到目录，旧文件不删除。
- Git 同步写 `api-z/snippets/index.json` 与 `<id>.enc`；每个 snippet 单独加密，索引只含 ID/文件名。
- 拉取按 ID + `UpdatedAt` 合并；本地为空时不会删除远端。

- 标签自由文本，保存时 trim、去重、转小写；中文标签原样保留。
- 同一份库供 WS / HTTP / GraphQL / SQL 等场景共用，标签只用于筛选，不做强类型。
- 本地目录与 Git 同步共用同一份结构；Git 仓库只多一层 `.enc`。
- snippet 只存文本；二进制后置。

## 4. 分层与流程

```text
ui -> app.WSSession -> httpclient.WSConn -> coder/websocket
```

```mermaid
flowchart LR
  UI[ui 连接/输入/消息列表] -->|Start/Send/Close| S[app.WSSession]
  S -->|writer channel| W[writer goroutine]
  W -->|Write| C[httpclient.WSConn]
  C -->|Read| R[reader goroutine]
  R -->|frame| S
  S -->|notify 33ms| UI
  H[heartbeat ticker] -->|enqueue| W
  S -->|JSONL| F[(request/id/ws/ts.jsonl)]
```

### 4.1 `httpclient.WSConn`

职责：只做协议无关的握手、帧读写、关闭和统计。

```go
type WSDialOptions struct {
    URL           string
    Headers       []Header
    Subprotocols  []string
    Origin        string
    Compression   bool
    HTTPClient    *http.Client
    HandshakeTimeout time.Duration
    ReadLimit     int64
}

type WSConn struct { ... }
func DialWS(ctx context.Context, opts WSDialOptions) (*WSConn, error)
func (c *WSConn) Read(ctx context.Context) (WSFrame, error)
func (c *WSConn) Write(ctx context.Context, typ WSFrameType, p []byte) error
func (c *WSConn) Ping(ctx context.Context, p []byte) error
func (c *WSConn) Close(code int, reason string) error
```

- 握手复用 `app.BuildSpecE("GET", ...)` 生成 URL/Headers/Auth/变量替换，但清空 body。
- `DialWS` 返回握手 HTTP 状态与最多 1KB body 用于错误展示。
- `coder/websocket` 自动回复 Pong；`OnPingReceived/OnPongReceived` 记录 RTT 与计数。
- 读帧使用 `context`；连接关闭立即中断。

### 4.2 `app.WSSession`

```go
type WSSnapshot struct {
    State      string // connecting/open/closing/closed/failed
    CloseCode  int
    CloseReason string
    SentFrames, RecvFrames int
    SentBytes, RecvBytes   int64
    LastError  string
    LogPath    string
    Version    uint64
}

func (s *WSSession) Start(ctx context.Context, handshake httpclient.WSDialOptions)
func (s *WSSession) SendText(p []byte) error
func (s *WSSession) SendPing() error
func (s *WSSession) Close(code int, reason string)
func (s *WSSession) Snapshot() WSSnapshot
func (s *WSSession) Frame(i int) WSFrameSummary
func (s *WSSession) FramePayload(i int) ([]byte, error)
```

- `Start` 在后台 goroutine 中握手；UI 只读快照。
- reader 循环写入 spool 并追加内存摘要；写锁不持盘。
- writer 循环从有界 channel 取任务，串行调用 `WSConn.Write`。
- `Close` 幂等；关闭 writer/reader、取消 context、写 close event、关闭 spool。
- `notify` 只做 `win.Update(func(){})`，节流 33ms。
- 每个请求一个 WS session，按 request id 缓存；HTTP Session 与 WS Session 分开 map。

## 5. 帧与 spool

- 路径：`<data>/request/<id>/ws/<timestamp>.jsonl`。
- 一行一帧：

```json
{"ts":1760000000123,"dir":"in","type":"text","size":42,"text":"..."}
{"ts":1760000000456,"dir":"out","type":"heartbeat","size":12,"text":"{\"type\":\"ping\"}"}
{"ts":1760000000789,"dir":"in","type":"binary","size":1024,"fileOffset":0}
```

- 内存只保留 `WSFrameSummary{time,dir,type,size,preview}`，preview 上限 4KB。
- 二进制 payload 在 spool 中 base64 或独立 `.bin` sidecar；UI 只展示摘要，点击“保存 payload”读取。
- 文本单帧超过 `readLimitBytes`（默认 16MB）直接断开并报错，避免内存炸弹。
- 消息列表 `ui.List` 虚拟化；不做每帧全量 JSON 解析/高亮。
- 复制/查看完整 payload 时按 frame 索引从 spool 读取，不保留全量。

## 6. 心跳

两种心跳分开实现：

1. **协议 Ping/Pong**：`pingIntervalMs`，默认 30s；用于保活和 RTT。Coder 自动回 Pong。
2. **应用消息心跳**：`heartbeat.enabled/intervalMs/payload`，payload 非空时通过 writer 队列发送文本帧；payload 为空时没有可发送内容，退化为协议 Ping，避免发送空文本帧并触发服务端的无意义回包。

规则：

- 只在 `open` 状态运行；连接关闭立即停止 ticker。
- 与用户发送共用 writer 队列，保证发送顺序。
- 队列满时丢心跳并记录 `heartbeat dropped`，不阻塞 UI。
- 心跳帧在消息列表带 `HB` 标记，可过滤隐藏。
- 协议 Ping/Pong 控制帧不经过 `Read`，由 `WSConn.Controls()` 回调通道送入消息列表（`out ping` / `in pong`）。
- 支持 `{{var}}` 变量替换；变量缺失保留原文。
- 默认不启用应用心跳，避免向真实服务发送意外消息。

## 7. Snippets

- 全局库；WS 输入框默认筛选 `ws` 标签，用户可清空筛选看到全部。
- 筛选规则：
  - 选中多个标签时取交集（必须同时包含）。
  - 名称/payload 做大小写不敏感的子串搜索。
  - 标签栏显示每个标签的条目数；「全部」清除标签筛选。
- 每条：`id`、`name`、`payload`、`tags`、时间戳。
- UI：
  - 输入框上方 snippets 下拉：搜索框、标签 chips、条目列表；点击填入（默认替换当前内容，`Shift` 点击追加）。
  - 「保存当前为 snippet」弹窗：名称、标签（默认带入当前筛选标签）、payload 预览。
  - 管理弹窗：新增/编辑/删除/复制、批量重命名标签。
- 复用：`app.Snippets` 负责读写，`ui.SnippetPicker` 作为通用组件；WS 先接入，HTTP Body/URL/Headers 后接入。
- 第一版不做变量预览/占位符高亮；填入后沿用现有 `{{var}}` 替换。
- 写入使用临时文件 + rename；损坏 JSON 时保留原文件并提示，不静默清空。

## 8. UI

请求区：

- 方法下拉增加 `WS`；URL 自动接受 `ws/wss`，也接受 `http/https` 并转换。
- Body 页签对 WS 显示“WebSocket 不使用请求 Body”；Header/Params/Auth 照常。
- 新增「WS 设置」页签：子协议、压缩、Origin、握手超时、协议 Ping 间隔、应用心跳。
- 全局 Snippets 管理入口：设置或 snippets 弹窗内打开，WS/其他场景共用。

响应区：

```text
[插座图标] open · 00:12:34 · ↑12 ↓48 · 1.2KB · close 1000   [隐藏心跳 👁]
──────────────────────────────────────────────
↑ 10:32:01.123 T    42B  {"type":"subscribe"}
↓ 10:32:02.004 T   128B  {"ok":true}
↑ 10:32:05.000 H    12B  {"type":"ping"}
──────────────────────────────────────────────
[Text] [JSON]  Ctrl+Enter 发送          [snippets ▾] [保存片段]
```

- 连接中/关闭原因/错误必须可见；失败时展示握手状态码和响应片段。异常断开时在连接图标左侧显示关闭码（如 1006；无 close frame 的网络中断按 1006 处理）或以「连接错误」代替，悬停 tooltip 展示 close reason 与具体错误。
- 连接状态显示「拔掉插头」图标用于断开；断开状态显示「插头」图标用于重连。工具栏眼睛按钮可隐藏/展示应用心跳与协议 Ping/Pong 帧；服务端以文本 `pong` 回应心跳的帧同样按心跳响应处理，一并显隐。
- 发送框使用多行 TextArea（1–6 行自动增高，超出滚动），Ctrl+Enter 发送；Snippets 与发送历史图标在输入框右侧同一行，发送按钮在其下方单独一行；JSON 格式化复用。
- 消息列表行使用统一 2400px 画布并按共享横向偏移平移，底部独立横向滚动条驱动所有行；List 保持视口宽度，因此竖向滚动条仍在右侧可见，纵向仍用 `ui.List` 虚拟化。
- 消息列表支持 Shift+滚轮横向滚动，与底部滚动条共享偏移；时间列宽度随字号自适应并单行显示，不会换行撑高行。
- 消息行字体与字号可在设置→字体「WebSocket 消息」独立配置，落盘 `theme.json`；默认内容 13，时间/类型比内容小 1，方向图标比内容大 2。
- 选中消息后，文本 payload 若为合法 JSON 则在底部预览区用只读高亮编辑器格式化展示；普通文本与二进制 base64 仍按纯文本显示。预览右上角提供复制与关闭图标，关闭后消息列表恢复全高。
- 发送历史按 Request 存入 SQLite `ws_history`，保留最近 100 条；相同内容去重并置顶。输入框右侧历史图标打开弹窗，双击条目填入输入框；每条可单独删除，「清空」需二次确认。
- 连接按标签保留；关闭标签关闭连接；应用退出关闭全部。
- 长消息详情用可拖动面板，初始只显示 preview。

## 9. 测试

- `TestWSDialEcho`：httptest + `websocket.Accept`，握手、文本 echo、关闭码。
- `TestWSHeadersAuthCookies`：自定义 Header、Bearer/API Key、Cookie、Subprotocol。
- `TestWSBinaryAndLimit`：二进制帧、超限断开、保存 payload。
- `TestWSHeartbeat`：短间隔心跳计数/内容；关闭后停止；队列满丢弃。
- `TestWSCloseOnce`：重复 Close、取消请求、reader/writer 退出。
- `TestWSSpoolAndFrames`：JSONL 行数、摘要 preview 上限、按索引读全文。
- `TestSnippetsStore`：目录/index round-trip、损坏文件保护、标签规范化、旧文件迁移。
- `TestSyncSnippets`：push 加密、pull 还原、索引/单文件布局。
- `TestSnippetsLegacyMigration`：旧 `snippets.json` 迁移到目录，旧文件保留。
- `TestSyncSnippets`：每 snippet 加密、index 文件、跨设备 pull、UpdatedAt 合并。
- `TestWSConnectSendAndSnippetsUI`（ui.Tester）：连接、消息、Ctrl+Enter、snippet 弹层。
- `TestSnippetManagerUI`：全局 Snippets 管理弹窗保存/落盘。
- 性能：1 万帧/10MB 文本，UI 只布局可见行；不重复解析全量。

## 10. 实施顺序

1. `httpclient/ws.go` + 依赖 + 协议测试。
2. `app/ws_settings.go`、`app/ws_session.go` + spool/heartbeat 测试。
3. `ui` 连接/断开/消息列表/发送框，`method=WS` 路由。
4. WS 设置页 + 全局 snippets（store/filter/picker）。
5. 二进制保存、压缩、子协议、历史/过滤增强。
6. 自动重连、Socket.IO 等按需求另开设计。

## 11. 风险

| 风险 | 对策 |
|---|---|
| 长连接泄漏 | 每请求一个 session；关闭标签/应用/连接失败都 cancel + close；测试 goroutine 退出 |
| 高吞吐阻塞 UI | spool + 摘要 + 33ms 节流 + 虚拟化；payload 按需读 |
| 心跳误发真实服务 | 默认关闭应用心跳；设置页明确提示；日志标记 |
| 代理/Cookie/TLS 不一致 | WS 握手复用现有 `http.Client`，不另建 transport |
| 大 frame 内存 | 默认 16MB read limit；超限断连并报告 |
| snippets 文件膨胀 | 只存文本；编辑器限制单条大小；保存前校验 JSON |
