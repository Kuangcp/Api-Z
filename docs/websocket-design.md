# WebSocket 调试设计

状态：设计稿；未实现。日期：2026-11-21。

目标：在现有 HTTP/SSE 调试与虚拟化响应体验上，增加长连接 WebSocket 调试，同时不把长连接状态塞进 `app.Session` 的请求/响应模型。第一版优先保证连接、收发、心跳、片段（snippet）和性能边界正确。

## 1. 范围

### 第一版做

- 单条 WebSocket 连接：`ws://` / `wss://`，自定义 Headers、Params、Auth、环境变量、Cookie jar、代理。
- 连接状态：connecting / open / closing / closed / failed，显示握手 HTTP 错误、close code/reason。
- 文本消息收发；二进制消息先只展示大小/摘要并支持保存到文件。
- 消息列表：方向、类型、时间、大小、payload；虚拟化、自动跟随、清空、点击查看完整 payload。
- 应用层心跳：可配置间隔与 payload，仅在连接 open 时定时发送，日志标记 `heartbeat`。
- WebSocket 控制帧 Ping/Pong 统计；可选周期 Ping。
- Snippets：每个请求保存多条预设文本，点击填入输入框；支持保存当前输入、编辑、删除。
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
| Snippets | 请求 `meta_json.ws.snippets` | 随请求落盘/Git 同步，零迁移；第一版不做全局库 |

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
  },
  "snippets": [
    {"id": "s1", "name": "auth", "payload": "{\"type\":\"auth\",\"token\":\"{{token}}\"}"},
    {"id": "s2", "name": "subscribe", "payload": "{\"type\":\"subscribe\",\"room\":\"dev\"}"}
  ]
}
```

- 所有字段可缺省；缺省使用默认值。
- `method="WS"` 时 Body 区只读/隐藏；URL 使用 `ws://` 或 `wss://`。
- Headers 中 `Sec-WebSocket-*`、`Upgrade`、`Connection`、`Host`、`Content-Length` 由握手层接管；用户写了也不透传。
- `snippet` 只存文本；二进制后置。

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
2. **应用消息心跳**：`heartbeat.enabled/intervalMs/payload`，通过 writer 队列发送文本帧。

规则：

- 只在 `open` 状态运行；连接关闭立即停止 ticker。
- 与用户发送共用 writer 队列，保证发送顺序。
- 队列满时丢心跳并记录 `heartbeat dropped`，不阻塞 UI。
- 心跳帧在消息列表带 `HB` 标记，可过滤隐藏。
- 支持 `{{var}}` 变量替换；变量缺失保留原文。
- 默认不启用应用心跳，避免向真实服务发送意外消息。

## 7. Snippets

- 存 `meta_json.ws.snippets`；每个请求独立，复制请求会带走。
- 每条：`id`、`name`、`payload`（文本）。
- UI：
  - 输入框上方下拉选择 snippet；点击填入（默认替换当前内容，`Shift` 点击追加）。
  - 「保存当前为 snippet」弹出名称输入；名称默认取首行/时间。
  - snippet 管理：重命名、编辑 payload、删除、复制。
- 第一版不做变量预览/占位符高亮；发送时沿用现有 `{{var}}` 替换。
- 后续可升级为全局 snippet 库（从其他请求引用），不改变当前存储格式。

## 8. UI

请求区：

- 方法下拉增加 `WS`；URL 自动接受 `ws/wss`，也接受 `http/https` 并转换。
- Body 页签对 WS 显示“WebSocket 不使用请求 Body”；Header/Params/Auth 照常。
- 新增「WS 设置」页签：子协议、压缩、Origin、握手超时、协议 Ping 间隔、应用心跳、snippets 管理。

响应区：

```text
[连接] [断开]  open · 00:12:34 · ↑12 ↓48 · 1.2KB · close 1000
[全部] [发送] [接收] [心跳] [文本] [二进制]    [清空] [跟随]
──────────────────────────────────────────────
10:32:01.123 ↑ text      42B  {"type":"subscribe"}
10:32:02.004 ↓ text     128B  {"ok":true}
10:32:05.000 ↑ heartbeat 12B  {"type":"ping"}
──────────────────────────────────────────────
[Text] [JSON]  Ctrl+Enter 发送          [snippets ▾] [保存片段]
```

- 连接中/关闭原因/错误必须可见；失败时展示握手状态码和响应片段。
- 发送框使用现有 editor；JSON 格式化复用。
- 连接按标签保留；关闭标签关闭连接；应用退出关闭全部。
- 长消息详情用可拖动面板，初始只显示 preview。

## 9. 测试

- `TestWSDialEcho`：httptest + `websocket.Accept`，握手、文本 echo、关闭码。
- `TestWSHeadersAuthCookies`：自定义 Header、Bearer/API Key、Cookie、Subprotocol。
- `TestWSBinaryAndLimit`：二进制帧、超限断开、保存 payload。
- `TestWSHeartbeat`：短间隔心跳计数/内容；关闭后停止；队列满丢弃。
- `TestWSCloseOnce`：重复 Close、取消请求、reader/writer 退出。
- `TestWSSpoolAndFrames`：JSONL 行数、摘要 preview 上限、按索引读全文。
- `TestWSSnippets`：meta round-trip、保存/应用/删除。
- `TestWSConnectionUI`（ui.Tester）：连接状态、消息列表、输入发送、snippet 填入、关闭。
- 性能：1 万帧/10MB 文本，UI 只布局可见行；不重复解析全量。

## 10. 实施顺序

1. `httpclient/ws.go` + 依赖 + 协议测试。
2. `app/ws_settings.go`、`app/ws_session.go` + spool/heartbeat 测试。
3. `ui` 连接/断开/消息列表/发送框，`method=WS` 路由。
4. WS 设置页与 snippets。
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
| SQLite/meta 膨胀 | snippets 只存文本；日志只进本地 artifacts |
