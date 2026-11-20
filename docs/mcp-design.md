# MCP 调试支持设计（HTTP first）

状态：设计稿；P5.1a/P5.1b（HTTP catalog、原始调用、协议日志、集合设置）与 P5.2a（参数表单）、MCP 响应消息时间线、resource templates、MRTR 摘要与通用 inputResponses 重试已实现。日期：2026-11-20。

目标：在保留现有 HTTP/SSE 调试体验的前提下，为 MCP 增加可浏览、可编辑、可回看的调试入口。第一版只做 Streamable HTTP；stdio 通过 transport 接口预留，暂不启动子进程。

## 1. 范围

### 第一版做

- 绑定一个 MCP endpoint，自动识别现代/旧版协议。
- 拉取 catalog：`tools/list`、`resources/list`、`prompts/list`。
- 在集合树中生成 `Tools` / `Resources` / `Prompts` 文件夹与请求。
- 调用 `tools/call`、`resources/read`、`prompts/get`，也可手写任意 JSON-RPC 请求。
- 参数表单 + 原始 JSON-RPC 双模式。
- 查看 SSE 通知、最终结果、原始 HTTP 响应与请求快照。
- 复用现有 HAR 历史、取消、复制响应能力。
- 每个 MCP 集合的内存协议日志，方便排查握手和 JSON-RPC 消息。

### 第一版不做

- stdio 子进程；只保留 transport 接口与配置占位。
- 2024-11-05 的旧 HTTP+SSE transport。
- OAuth / 动态客户端注册；先复用集合/请求的 Header 与 Auth。
- 2026-07-28 的 MRTR（`input_required`）交互 UI；先原样展示结果。
- `subscriptions/listen`、GET 长连接与 list_changed 自动刷新。
- MCP Apps / UI 扩展。

## 2. 协议基线

MCP 消息是 JSON-RPC 2.0。HTTP 版本需要同时面对两代协议：

| 年代 | 代表版本 | 关键行为 |
|---|---|---|
| 现代 | `2026-07-28` | 无握手、无会话；每个 JSON-RPC 请求独立 POST；`MCP-Protocol-Version`、`Mcp-Method`、`Mcp-Name` 与 `_meta` 随请求发送；`server/discover` 可选 |
| 旧版 | `2025-11-25` / `2025-06-18` | `initialize` 握手；`MCP-Session-Id` 会话；`notifications/initialized`；可选 GET SSE 流 |
| 已弃用 | `2024-11-05` | 旧 HTTP+SSE（GET 打开流，再 POST 到 endpoint）；第一版不接入 |

兼容策略：

```mermaid
flowchart TD
  A[首次连接] --> B{用户指定版本?}
  B -->|是| C[按指定版本发请求]
  B -->|auto| D[POST server/discover<br/>MCP-Protocol-Version: 2026-07-28]
  D -->|成功| E[现代无会话模式]
  D -->|UnsupportedProtocolVersion| F[从 supported 选最高版本重试]
  D -->|400 非现代错误 / 404 / 405| G[POST initialize<br/>2025-11-25]
  G -->|成功| H[旧版会话模式]
  G -->|失败| I[提示不支持/需要旧 HTTP+SSE]
```

- 版本探测结果按 endpoint 缓存在集合 meta 中，失败后可重新探测。
- 旧版会话收到 `404` 时清空 session 并重新 `initialize` 一次。
- 所有探测都在后台 goroutine，不阻塞 UI。

## 3. 分层与包

```text
main.go -> ui -> app -> mcp -> mcp-go
                  └-> app/store
```

### SDK 选型：mcp-go + 薄封装（推荐）

结论：**协议层使用 `github.com/mark3labs/mcp-go` v1.6.0，不自己重写版本协商、session、catalog 和 stdio。**

理由：

- v1.6.0 源码已包含 `2026-07-28` 的 `server/discover`、无会话 `_meta`、`Mcp-Method/Mcp-Name`，以及 `2025-11-25` 旧版 initialize/session 回退；自己实现会持续追规范。
- 提供 `tools/resources/prompts` 分页列表、typed schema、错误类型、取消、OAuth、stdio transport，后续扩展路径完整。
- MIT；要求 Go 1.25.5，当前 api-z 的 Go 1.27.3 满足。
- 提供 `GetTransport()`、`transport.SendRequest`、`WithHTTPBasicClient`、`WithHTTPHeaderFunc`、`OnNotification`，调试器需要的原始 JSON-RPC 与 HTTP 抓取可以薄封装实现。

依赖策略：`go.mod` 固定 `v1.6.0`，不跟随 `/v2` 主版本；升级前跑 mcp-go conformance、我们的 mock server 与 UI 回归，避免协议行为在调试器里静默变化。

不直接使用高层 Client 的全部行为，原因是它会隐藏部分 wire 细节：

- 高层 `CallTool/ListTools` 返回 typed 结果，不直接给出每帧 JSON-RPC 和 HTTP 状态/头。
- 需要任意 JSON-RPC 请求时，通过 `client.GetTransport().SendRequest` 发送 `transport.JSONRPCRequest`，由我们的适配层补现代 `_meta`/Header。
- 用自定义 `http.Client`（`WithHTTPBasicClient`）包一层 RoundTripper，tee 请求/响应到 spool，保留 HTTP status、headers 和原始 SSE；再用 transport wrapper 记录 JSON-RPC 帧。
- 所有 mcp-go 类型在 `mcp/` 边界转换为 api-z 自己的 `Portable`/catalog 结构，不进入 SQLite/UI。

`mcp/` 叶层是薄适配器，不依赖 UI/SQLite：

- `mcp/client.go`：封装 mcp-go Client；Initialize、catalog、typed call。
- `mcp/raw.go`：任意 JSON-RPC 请求；补现代 `_meta`/Header；生成实际 wire 请求快照。
- `mcp/capture.go`：transport/wire 日志、RoundTripper tee、spool 与协议日志。
- `mcp/stdio.go`：后续直接接 mcp-go stdio transport；第一版不启用。

`app/` 负责持久化与业务编排：

- `app/mcp_config.go`：集合/请求 meta 的读写。
- `app/mcp_session.go`：每个 MCP 集合一个会话缓存、协议日志、重连。
- `app/mcp_catalog.go`：catalog 转集合树、刷新/upsert、schema 快照。
- `app/mcp_call.go`：工具调用的 streaming 状态与 HAR 对接。

`ui/` 只读 app 的快照：

- `ui/mcp_dialog.go`：新建/绑定 MCP server。
- `ui/mcp_catalog.go`：刷新目录、树节点生成、状态提示。
- `ui/mcp_editor.go`：MCP 请求编辑与参数表单。
- `ui/mcp_response.go`：JSON-RPC 消息视图、协议日志。

不再自造 transport 协议接口：mcp-go 的 `client/transport.Interface` 就是边界。我们只加日志/抓取装饰器；stdio 后续直接使用 `transport.NewStdio`，上层 catalog/call 代码不感知传输差异。

## 4. 数据模型

不新增 SQLite 表，先复用 `collections.meta_json` 与 `requests.meta_json`，避免迁移成本。

集合 meta：

```json
{
  "mcp": {
    "endpoint": "https://example.com/mcp",
    "transport": "http",
    "protocol": "auto",
    "resolvedVersion": "2025-11-25",
    "serverInfo": {"name": "ExampleServer", "version": "1.0.0"},
    "capabilities": {"tools": {}, "resources": {}},
    "refreshedAt": 1790000000000
  }
}
```

请求 meta：

```json
{
  "mcp": {
    "kind": "tool",
    "syncKey": "tool:get_weather",
    "method": "tools/call",
    "name": "get_weather",
    "uri": "",
    "schema": {"type": "object", "properties": {}},
    "mode": "form"
  }
}
```

- MCP 请求的 `method` 存为 `MCP`，URL 存 endpoint 便于树/历史展示；实际 HTTP 方法固定 POST。
- `body_text` 存完整 JSON-RPC 请求模板，参数表单只改 `params.arguments` / `params`。
- ID 默认自动生成；若 body 自带 `id` 则使用用户值。实际注入后的请求写入 Request/HAR 快照。
- 会话 ID 是瞬态值，只保存在内存，不落盘。
- catalog 同步使用确定性 request ID：`hash(collectionID + kind + method + name/uri)`；刷新保留本地 body/headers/auth，按 syncKey upsert，已移除项标记 stale，不静默删除。
- schema 直接存请求 meta，便于离线打开参数表单；后续若过大再迁移到缓存表。

## 5. UI 设计

### 新建/绑定

- 集合设置增加「MCP」区块：endpoint、transport（HTTP；stdio 置灰显示“后续支持”）、协议（自动/固定）、刷新目录。
- 新建集合菜单增加「MCP Server…」，一次创建集合并写入 meta。
- 集合右键菜单增加「刷新 MCP 目录」，与「刷新 OpenAPI」并列。

### 树

生成三个文件夹：

```text
MCP Demo
  Tools
    get_weather
  Resources
    config.json
  Prompts
    summarize
```

- 请求名使用工具/资源/提示词名称；method 显示 `MCP`，使用独立颜色。
- 刷新只 upsert，保留本地参数、Header、Auth 和排序。
- `list_changed` 通知第一版只记录日志，不自动刷新。

### 请求编辑

MCP 请求隐藏 URL/Params 的普通 HTTP 语义，改为：

- 顶部：MCP badge、catalog 名称、endpoint、协议版本、会话状态、发送按钮。
- Tabs：
  - `参数`：根据 `inputSchema` 生成表单；支持 string/number/integer/boolean/enum/object/array、required、description；复杂字段用 JSON 文本。
  - `JSON`：完整 JSON-RPC envelope，现有 editor，支持变量与格式化。
  - `Headers`：用户额外 Header；MCP 必需 Header 由 transport 注入。
  - `Auth`：复用 inherit/noauth/bearer/basic/apikey。
- 参数表单与 JSON 双向绑定：表单写入 body 的 `params.arguments`，JSON 编辑后重新生成表单。

### 响应

- 默认新增 `MCP` 视图：按时间排列 request / notification / result / error 卡片，展示 method、id、摘要与展开 JSON。
- `Raw` 保留原始 SSE/HTTP；`Headers`/`Request` 复用现有实现。
- MCP 不显示 Model/AGUI 切换。
- 协议日志按钮打开当前集合的日志面板：握手、catalog、每次 JSON-RPC 的请求/响应、HTTP 状态、耗时、错误；支持复制单条。

## 6. HTTP 行为

每次 JSON-RPC：

```http
POST /mcp HTTP/1.1
Content-Type: application/json
Accept: application/json, text/event-stream
MCP-Protocol-Version: 2026-07-28
Mcp-Method: tools/call
Mcp-Name: get_weather

{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{...}}
```

- 现代版本：在 `params._meta` 写入 protocolVersion/clientInfo/clientCapabilities；`Mcp-Name` 需要 Base64 sentinel 编码时按规范处理。
- 旧版版本：`initialize` 捕获 `MCP-Session-Id`；随后每个 POST 带 `MCP-Session-Id` 与 `MCP-Protocol-Version`；初始化完成后发送 `notifications/initialized`。
- 通知请求：202 无响应体，不创建历史。
- 请求响应：`application/json` 单消息；`text/event-stream` 逐条解析 SSE，通知先展示，最终 response 结束流。
- 取消：现代直接关闭该 POST 的流；旧版按规范发送 `notifications/cancelled`，同时关闭本地流。已收到的部分响应仍可进历史（复用现有取消保存逻辑）。
- 错误：401/403 认证、400 版本/Header 错误、404 session 过期、405 不支持 transport；分别给出可操作提示。
- 不持久化 cookie/session 到磁盘；退出时旧版尽量发 DELETE 结束会话。

## 7. Catalog 与调用

刷新流程：

1. 建立/复用 MCP 会话。
2. 按 capability 调用 `tools/list`、`resources/list`、`resources/templates/list`、`prompts/list`，处理 cursor 分页。
3. 转换为 Portable 树并 merge 到集合：tags/folders 固定为 Tools/Resources/Prompts。
4. tools 保存 inputSchema；resources 保存 uri/mimeType；prompts 保存 arguments schema。
5. 生成默认 body：`tools/call` 的 `arguments` 用 schema 示例；resources 用 uri；prompts 用空 arguments。
6. 失败不影响已有目录，状态栏显示失败原因。

调用：

- 从请求 meta 读取 method/name/uri，校验 body JSON-RPC 与 catalog 名称一致；用户完全手写 raw 模式则跳过校验。
- 自动补 `jsonrpc:"2.0"` 与缺失的 `id`；实际发送内容写入 Request/HAR。
- 工具结果中的文本/结构化 content 在 MCP 视图格式化；二进制/资源内容先按 Raw 展示，保存文件后续再做。

## 8. stdio 预留

第一版不执行进程，只把接口和 UI 位置留好：

- transport 枚举包含 `stdio`，设置页显示但禁用，并提示“后续支持”。
- 未来直接接 mcp-go `transport.NewStdio`（newline framing 由库处理），补 command/args/env/cwd、stderr ring buffer、进程退出/重启、超时。
- stdio 的 server-to-client request（sampling/roots/elicitation）与 MRTR 需要在同一 transport 层处理，不能塞进 HTTP UI。
- 进程生命周期跟 MCP 会话走，不与单个 Request Tab 绑定。
- 不把 stderr 当错误；单独展示日志。

## 9. 安全与性能

- 协议日志默认只在内存，最多 1000 条；如落盘使用 `0600`，Authorization/Cookie 不入日志。
- 请求/响应大 body 继续走 spool；MCP 视图分页/虚拟化，不整体复制。
- catalog 刷新在后台 goroutine；UI 只接收快照。
- schema 表单只布局可见字段；大型 object/array 用 JSON 编辑器。
- version 探测与 catalog 刷新不可并发重复执行；同一集合使用单飞（single-flight）。
- 旧版 GET 流第一版不打开，避免长连接资源与 UI 复杂度；需要 server 主动请求时明确提示暂不支持。

## 10. 实施阶段

### P5.1 HTTP 基础闭环

- mcp-go Client + StreamableHTTP 适配、wire 抓取与协议日志。
- 集合绑定、同步/异步版本探测、旧版 initialize + session（由 mcp-go 协商）。
- tools/resources/prompts 拉取与树生成。
- 原始 JSON-RPC 请求调用，复用 Session/HAR。
- 协议日志、错误提示、取消。
- 验收：对至少一个旧版 Streamable HTTP server 完成 catalog + tools/call；会话过期可重连。

### P5.2 现代协议与表单

- `server/discover` 现代无会话模式、`_meta`、Mcp-Method/Mcp-Name、Base64 编码。
- inputSchema 参数表单与 JSON 双向绑定。
- `resources/templates/list`、prompt arguments。
- 2026-07-28 MRTR 结果原样展示；后续再做交互。
- 验收：现代 server 无会话调用；参数表单修改后发送内容正确。

### P5.3 扩展

- stdio transport + stderr 面板。
- 旧 HTTP+SSE transport。
- GET/subscriptions/listen 与 list_changed 自动刷新。
- OAuth 认证、MCP Apps/UI、sampling/elicitation/roots。
- 协议日志持久化与导出。

## 11. 测试

- JSON-RPC：id、notification、错误、批处理不支持。
- 版本：现代 discover、UnsupportedProtocolVersion fallback、旧版 initialize/session、404 重连。
- HTTP：通知 202、JSON 响应、SSE 通知+最终响应、取消、401/400/404/405。
- Catalog：分页、确定性 ID、重复刷新、保留本地参数、已移除项。
- UI：导入 MCP server、目录树、参数表单、JSON 切换、调用、MCP 响应视图、历史。
- 性能：大型 catalog/参数 schema 不每帧重建；1000 条协议日志不阻塞 UI。
- stdio 预留：transport 接口编译期测试；第一版不启动进程。

## 12. 需要确认的产品选择

1. MCP 是否固定按集合绑定服务器（本设计推荐），还是允许单个 Request 独立指定 endpoint。
2. 第一版是否必须支持 2025-11-25 旧版握手；本设计推荐支持，否则大量现有 server 不可用。
3. 参数表单的优先级：先完成 raw JSON 调用闭环，再上 schema 表单。
4. 协议日志是否需要落盘；本设计第一版仅内存，历史仍以 HAR 为准。
