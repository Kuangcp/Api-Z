# 对外 MCP Server 设计（AI 操作 api-z）

状态：第一版已实现（Read + Execute、Streamable HTTP、Bearer、工具/资源、设置页；send_request 走 UI Session）；未实现写工具、WS/MCP 发送、审计 UI。日期：2026-11-21。

目标：让 Claude Code / Cursor / 其他 MCP 客户端通过 Streamable HTTP 读取 api-z 的集合、请求、环境、响应，并触发发送/集合运行；后续再开放写操作。它不是“把 api-z 变成 API 网关”，而是把本机调试器变成一个可控的 MCP 工具提供方。

## 1. 原则

1. **默认只读**：服务启动后先只提供 list/get；发送与写操作必须显式开启。
2. **默认回环**：只绑定 `127.0.0.1`，必须 Bearer token；远程绑定需用户显式配置并二次警告。
3. **不把秘密塞进 AI 上下文**：Authorization/Cookie/环境变量默认脱敏；发送时可内部使用，但不回显。
4. **大响应不整包返回**：工具返回摘要 + `resource_uri`，由客户端按需读取；单次工具输出有上限。
5. **操作可审计**：每次工具调用记录工具名、参数摘要、耗时、结果状态；不记录 secret。
6. **复用 app 层**：读用 `Store/Tree`，发用现有 `Session`，跑集合用 `RunCollection`；MCP server 不直接碰 SQLite、不 import ui。

## 2. 能力分层

| 层级 | 工具 | 默认 |
|---|---|---|
| Read | 上下文、集合树、请求、历史、响应、环境名/键、OpenAPI | 开启 |
| Execute | 发送单个请求、运行集合、在 UI 打开请求 | 需开启 |
| Write | 新建/修改请求、集合、环境、snippets | 第二版，需开启 |
| Dangerous | 删除、Git push/pull、代理/证书修改、任意文件/SQL | 不暴露 |

第一版只做 **Read + Execute**，不做 Write。AI 可以帮用户“看 + 试”，但不能静默改数据。

## 3. 架构

```text
main.go
  ├─ ui.Root ── UI
  ├─ app.Store / app.RunCollection / app.Session
  └─ mcpserver.Server (mcp-go/server, Streamable HTTP)
        ├─ read: Store.LoadTree / GetRequest / exchanges
        └─ control: Control interface (implemented by main/ui bridge)
```

### 3.1 包边界

- 新增 `mcpserver/`：`server.go`（mcp-go server、认证、路由）、`tools_read.go`、`tools_exec.go`、`resources.go`。
- `mcpserver` 可依赖 `app`、`httpclient`、`mcp-go/server`；**不得 import `ui`**。
- `ui.Root` 通过一个接口暴露操作：

```go
type Control interface {
    ActiveContext(ctx context.Context) (ContextInfo, error)
    OpenRequest(ctx context.Context, requestID string) error
    SendRequest(ctx context.Context, requestID string, opts SendOptions) (SendResult, error)
}
```

- `main.go` 把 `ui.Root`（或其适配器）传给 `mcpserver`。接口定义在 `mcpserver`，避免反向依赖。
- 读路径可直接用 `Store`，不经过 UI；发送路径经 `Root`，这样 AI 的发送会显示在现有标签/响应区，复用 HAR、取消、SSE。

### 3.2 UI 线程规则

- `OpenRequest` / `SendRequest` 的 UI 状态变更必须 `win.Update` 投递。
- MCP 工具在独立 goroutine 中等待 `Session.Wait()`，不阻塞 UI。
- `Session` 快照/正文读取线程安全；大正文走 spool。
- 同一 request 已有运行中 Session 时返回 `busy`，不取消用户手动请求。

## 4. 传输与配置

- Transport：MCP Streamable HTTP（mcp-go `NewStreamableHTTPServer`），Endpoint 默认：
  `http://127.0.0.1:4765/mcp`
- 配置存 `<config>/mcp-server.json`：
```json
{
  "enabled": false,
  "listen": "127.0.0.1:4765",
  "token": "随机 32 字节 base64url",
  "permissions": {"read": true, "execute": false, "write": false, "secrets": false},
  "limits": {"maxBodyBytes": 1048576, "maxConcurrentSends": 4, "requestTimeoutMs": 120000}
}
```
- 设置页「MCP Server」：
  - 开关、监听地址、端口、Endpoint 复制
  - token 生成/复制/轮换
  - Read / Execute / Secrets 权限
  - 调用日志入口
- 启动失败（端口占用/权限）显示错误，不影响主应用。
- 认证：`Authorization: Bearer <token>`；不匹配返回 401，不泄露 token。
- CORS 默认关闭；若未来浏览器客户端需要，单独白名单。
- 关闭应用或关闭开关时停止 HTTP server，并取消所有在途 MCP 工具。

## 5. 工具

工具名统一 `apiz_` 前缀；参数 JSON Schema；返回 `structuredContent` + 文本 JSON 兜底。

### 5.1 Read

| 工具 | 参数 | 返回 |
|---|---|---|
| `apiz_get_context` | 无 | 当前集合/请求/标签、运行中请求、环境名、WS 连接状态 |
| `apiz_list_collections` | 无 | collection id/name/folder 数/request 数 |
| `apiz_list_requests` | `collection_id?`, `folder_id?`, `query?`, `limit=50`, `offset=0` | id/name/method/url/folder；不返回 body |
| `apiz_get_request` | `request_id`, `include_body=false`, `include_secrets=false` | method/url/params/headers/auth 摘要；Body 默认只给长度/类型/摘要 |
| `apiz_list_exchanges` | `request_id`, `limit=20` | exchange id/time/status/duration/size/isSSE |
| `apiz_get_exchange` | `exchange_id`, `include_body=false`, `max_bytes` | 状态/头/正文摘要；正文需显式开启，超限截断 |
| `apiz_list_environments` | `include_values=false` | name/id/tag/变量键；默认不含值 |
| `apiz_get_openapi` | `collection_id` | 由本地请求导出的 OpenAPI 3.1 |
| `apiz_list_snippets` | `query?`, `tags?` | 名称/标签/payload 摘要（可关闭） |

- `apiz_get_context` 是 AI 的入口：先读上下文，再决定 list/get。
- 所有列表有 `limit` 上限（如 200）和 offset；不允许无界全量。
- `include_secrets` 还受 server `permissions.secrets` 限制；两者同时为真才返回完整 Header/Auth/环境值。
- `include_body` 独立控制请求/响应正文；默认只返回长度、Content-Type、前 200 字节摘要或省略。
- URL 返回前按现有 `RedactURL` 脱敏 query 中的敏感键，除非 secrets 开启。

### 5.2 Execute

| 工具 | 参数 | 返回 |
|---|---|---|
| `apiz_open_request` | `request_id` | 是否打开/激活，所属集合 |
| `apiz_send_request` | `request_id`, `environment?`, `timeout_ms?`, `response_mode=summary`, `max_bytes?` | status/duration/size/ttft/events/断言/extraction/正文摘要 |
| `apiz_run_collection` | `collection_id/name`, `environment?`, `request_filter?`, `max_requests?` | RunReport 摘要（passed/failed/skipped、耗时、失败原因） |

`apiz_send_request` 细节：

- 复用现有请求（含 Auth、Header、Params、环境替换、Cookie、代理），不在工具里重新拼请求。
- 支持 HTTP / SSE；SSE 等完成或超时，返回事件数、TTFT、正文摘要。
- `response_mode`：
  - `summary`：状态/时长/大小 + 前 4KB 正文
  - `body`：最多 `max_bytes`（硬上限 1MB），并给 resource URI
  - `none`：仅元数据
- 结果包含 `exchange_id` / `resource_uri`；未开启 `save_history` 时也可以只存在本次内存。
- 拒绝 `method=MCP`/WS（第一版），返回明确错误；后续单独工具。
- 工具超时与请求超时分离：工具超时返回 `timeout`，可带已收到的 partial 摘要；不静默取消用户请求。

`apiz_run_collection` 直接用 `app.RunCollection`，不打开大量 UI 标签；报告可写入 `--json` 临时文件或返回摘要。默认最多运行 200 个请求，必须显式提高。

### 5.3 Resources

| URI | 内容 |
|---|---|
| `apiz://tree` | 集合/文件夹/请求索引（不含 body） |
| `apiz://requests/{id}` | 请求定义（按 secrets 策略脱敏） |
| `apiz://responses/{exchangeId}` | 响应正文/头，受大小限制 |
| `apiz://environments` | 环境名/变量键（默认无值） |
| `apiz://openapi/{collectionId}` | OpenAPI 3.1 文档 |
| `apiz://snippets` | snippets 索引（payload 摘要） |

Resource 适合客户端主动拉取；工具返回 `resource_uri` 而不是塞大正文。

### 5.4 Prompts（可选）

- `apiz_debug_request`：给定 request_id，读取请求/最近响应并给出排查步骤。
- `apiz_generate_cases`：基于请求/响应 schema 生成测试用例建议（只建议，不落盘）。
- Prompt 不直接执行发送；需模型再调用工具。

## 6. 不暴露的能力

- 任意文件读写、命令执行、SQL 查询。
- 代理/证书/同步密钥/token 读取。
- Git push/pull、删除集合/请求、批量修改。
- 跨工作区/多用户权限（本地单用户）。
- 无限流/无界响应。

Write 能力第二版再设计，至少需要：
- `permissions.write=true`
- 每次写工具带 `confirm=true`
- UI 显示“AI 正在修改…”并可取消
- 写前快照/审计；删除单独二次确认。

## 7. 并发与限制

- 最多 4 个并发发送/集合运行；超出排队或 `busy`。
- 同一 request 同时只允许一个 MCP 发送；用户手动运行中返回 `busy`。
- 工具级超时默认 120s；集合运行默认 10min，可配置。
- 响应正文硬上限 1MB；SSE 只返回摘要 + 事件数，不返回全流。
- 所有工具调用写审计日志：`<data>/logs/mcp-server/YYYY-MM.log`，参数只记录 ID/名称/长度，不记录 secret。

## 8. 生命周期

1. 应用启动读取 `mcp-server.json`；`enabled=false` 不监听。
2. 用户在设置页开启，后台绑定端口并生成/复用 token。
3. AI 客户端配置 Endpoint + Bearer token。
4. UI 标题栏/设置页显示 MCP Server 状态与端口。
5. 关闭应用/关闭开关：停止 server、取消在途工具、关闭 MCP session。
6. 端口冲突：保留配置，显示错误，允许改端口重启。

## 9. 实施顺序

1. `mcpserver/` 骨架：mcp-go server、token、Streamable HTTP、鉴权、日志、设置页开关。
2. 只读工具：context/list/get/exchanges/environments；资源 URI。
3. 发送工具：通过 `ui.Root` Control 发送单请求；结果摘要 + exchange。
4. 集合运行：复用 `app.RunCollection`。
5. OpenAPI/snippets 资源、审计 UI。
6. 第二版：write 工具、WS/MCP 发送、MCP elicitation 审批。

## 10. 测试

- `TestMCPServerAuth`：无/错 token 401，正确 token initialize。
- `TestMCPServerReadTools`：tree/list/get，脱敏与 limit。
- `TestMCPServerSendRequest`：httptest 目标，发送、状态/正文摘要、HAR/exchange。
- `TestMCPServerBusyRequest`：同一请求运行中返回 busy，不取消。
- `TestMCPServerPermissions`：read/execute/secrets 开关生效。
- `TestMCPServerRunCollection`：复用报告与失败统计。
- `TestMCPServerResource`：resources/list/read、大小截断。
- UI 测试：设置页开关、token、Endpoint 复制。
