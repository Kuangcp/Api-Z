# Java 后端 / AI Agent 视角的功能提案

状态：提案，未排期。日期：2026-11-24。

判断依据：当前 api-z 已覆盖单请求 HTTP/SSE/AG-UI 调试、MCP Streamable HTTP、WS 第一版、断言/CLI、OpenAPI 与环境。缺口集中在两侧：

1. **Java 后端日常链路**：企业内网接口普遍要 OAuth2/签名/时间戳，现在只有 bearer/basic/apikey/HS256 JWT，拿不到 token 或算不出签名时工具直接不可用。
2. **AI Agent 日常链路**：Agent 一次运行 = 多轮 LLM + 工具调用 + 流式增量。现在是“按请求”看，缺少按 `thread/run` 聚合的运行视图、token 用量、可复现的流录制。

## P0（不做则日常用不起来）

| 能力 | 痛点 | 方案 | 落点 |
|---|---|---|---|
| OAuth2 / OIDC | Keycloak、Spring Security 资源服务器、内部网关；手工粘 token 每小时一次 | 先做 `client_credentials`，再做 authorization_code + PKCE（回环监听）；token 按 credential 缓存并自动刷新；凭证只在 `<config>/oauth.json`，不进 `meta_json`/环境文件 | `app/models.go` Auth 新类型、`app/env.go` `BuildSpecE`、`httpclient` 共享 Client |
| 动态变量 + 声明式签名 | HMAC-SHA256、`timestamp`、`nonce`、base64、UUID 是内网接口标配；现在只能手填 | `{{$timestamp}}`、`{{$uuid}}`、`{{$randomInt}}`、`{{$sha256}}`、`{{$hmacSHA256}}`、`{{$base64}}`，加“引用上一请求响应字段”；求值在变量替换阶段，单请求内稳定 | `app/env.go` 的占位符展开、`app/curl.go` 导出时同步 |
| MCP stdio + 旧 HTTP+SSE | Spring AI / 本地 MCP server 大量只支持 stdio；旧 SSE transport 仍在线 | mcp-go 已有 transport，按文件夹配置 command/args/env；子进程生命周期、stderr 进协议日志；旧 SSE 走 GET 流 + POST | `mcp/session.go`、`app/mcp.go`、文件夹设置页 |
| Agent 运行时间线 | 一次 Agent 运行拆成 5–20 个请求，逐 Tab 看无法还原“模型→工具→模型” | 按 AG-UI `threadId/runId`、OpenAI `response.id`、Anthropic request id、可配置 header/JSONPath 聚合；时间线展示每步耗时、TTFT、工具入参/结果、错误与重试 | `httpclient/agui.go` 已有 ID 捕获；`app.Session` 增 trace 索引；`ui` 虚拟列表 |

## P1（明显提升效率）

- **Token 用量与成本**：解析 OpenAI/Anthropic/Spring AI 的 `usage`，按环境配置单价估算；时间线汇总 prompt/completion/total、每步成本。当前完全没有 usage 解析。
- **SSE 录制回放与续传**：把 spool 中的流存为 fixture，本地 replay server 按原时序重发（测试模式零延迟）；发送侧支持 `Last-Event-ID` 断线续传，验证 Agent 长任务的恢复语义。
- **断言扩展**：工具调用序列、`finish_reason`、token 预算、TTFT/总时长上限；`api-z run` 与 JUnit 复用，给 Agent 行为上 CI。
- **响应对比**：dev/test/prod 或两次运行并排 diff，JSON 可忽略路径（`id`、`timestamp`）；后端联调高频。
- **链路头注入**：W3C `traceparent`、B3、`X-Request-Id` 预设，响应侧提取 trace id 并可配跳转模板（Jaeger/Tempo）；Java 微服务排查刚需。
- **STOMP over WebSocket**：Spring Messaging 现场协议；在现有 WS 上加帧编解码与 SUBSCRIBE/SEND 快捷操作，优先级高于 GraphQL。
- **Java 代码导出**：`java.net.http.HttpClient`、Spring `RestClient`/`WebClient`、OkHttp；输入必须是已展开变量与 Auth 的 `httpclient.Spec`。

## P2（按项目需要）

- gRPC（reflection + unary/streaming）、GraphQL（introspection + 查询编辑）。
- A2A：agent card 发现、`message/send`、task 流式更新。
- 本地 Mock/Replay Server：按集合或 fixture 启动，支持延迟/状态码/模板。
- OpenAPI 请求侧校验：发送前检查必填、类型、枚举；响应侧已有 JSON Schema。

## 不做

- 完整 Postman `pm.*` JS 沙箱：运行时依赖 + 安全边界成本高于收益；先用声明式签名覆盖。
- 云端协作、团队权限、云 Mock、JMeter 式压测；与本地优先定位冲突。
