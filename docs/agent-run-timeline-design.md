# Agent 运行时间线设计

状态：M1（OpenAI Chat Completions / Responses / Anthropic Messages）、M2（工具结果关联、run 键、跨请求 Run 视图与历史）、M3 历史回填/usage、M4 断言/Fixture 回放与成本估算均已实现；实时/历史工具步骤级跳转已实现，集合级 run 聚合未排期。日期：2026-11-24。

## 1. 现状：AG-UI 能渲染，不等于 Agent 时间线

当前 `ui` 的 AGUI 页只消费 **AG-UI 协议事件**。`httpclient/agui.go` 的 `AguiState.Apply` 只识别 `RUN_STARTED`、`TEXT_MESSAGE_*`、`TOOL_CALL_*`、`REASONING_*`、`MESSAGES_SNAPSHOT` 等 type。`MESSAGES_SNAPSHOT` 里的 OpenAI 风格 `tool_calls` 也被支持，但它仍是一个 AG-UI 事件，不是 OpenAI 原生 chunk。

原生 provider 流目前的实际行为：

| Provider | 文本 | 思考 | 工具调用 | usage |
|---|---|---|---|---|
| AG-UI | 支持 | 支持 | 支持（含参数/结果/中断） | 事件带 `usage` 时支持 |
| OpenAI Chat Completions | 支持 `delta.content` | 支持 `reasoning_content`/`reasoning` | 支持 `delta.tool_calls[]`（并行/分片） | 支持末尾 `usage` |
| OpenAI Responses | 支持 `output_text.delta` | 支持 reasoning summary 事件 | 支持 `function_call_arguments.*` | 支持 `response.completed` |
| Anthropic Messages | 支持 `text_delta` | 支持 `thinking_delta`/`redacted_thinking` | 支持 `tool_use` / `input_json_delta`（按 index 并行） | 支持 `message_start` + `message_delta` |
| Spring AI（OpenAI 兼容） | 支持 | 支持 | 支持 | 支持 |

单请求内的思考与工具步骤已归一化。Agent 一次运行通常跨多个请求，因此还需要 M2 的 run 键与跨请求归并。

## 2. 目标与非目标

目标：

- 一次 Agent 运行（thread/run）跨多个 HTTP 请求聚合成一条时间线。
- 每个步骤可展开：模型输出、思考、工具名/入参/结果、错误、耗时、TTFT、token。
- 点击步骤能跳到对应请求/事件行/HAR。
- 历史运行可回看，不需要真实重放。
- 未知格式可手动指定，不静默误判。

非目标：

- 不做通用 APM / 分布式追踪后端；只做本地调试视图。
- 不执行客户端工具；只观察工具调用与下一请求里的工具结果。
- 不自动改写请求，不把历史运行重新发送。

## 3. 数据模型

只存索引，正文继续留在 spool/HAR：

```text
AgentRun
  ID          稳定运行键（threadId / previous_response_id / 用户指定）
  ThreadID
  Provider    agui | openai-chat | openai-responses | anthropic | mcp
  Status      running | finished | error | interrupted
  StartedAt / UpdatedAt

AgentStep
  ID
  RunID
  RequestID   对应 app.Session / HAR exchange
  Seq
  Kind        user | llm | reasoning | tool_call | tool_result | interrupt | error
  Name        模型名或工具名
  ToolCallID
  StartedAt / DurationMS / TTFTMS
  InputTokens / OutputTokens / CachedTokens
  Status
  PayloadRef  指向 requestID + 事件区间/spool 偏移，不复制全文
```

UI 行只引用 `AgentStep`，正文按需读 spool。

## 4. 流归一化（单请求内）

在 `httpclient` 增加 provider normalizer，输出与现有 `AguiMessage` 同构的步骤事件，供实时与历史共用。不要改 `ModelState` 的文本抽取语义，另起状态机。

要点：

- **OpenAI Chat**：按 `choices[].delta.tool_calls[].index` 聚合；参数是分片 JSON，运行中只显示原始字符串，结束时才解析；`finish_reason` 结束该轮；最后一个 chunk 读 `usage`。
- **OpenAI Responses**：必须按 `type` 分派，禁止先走通用 `delta` 字符串；`response.output_item.added` 建步骤，`response.function_call_arguments.delta` 追加参数，`response.completed` 读 usage 与最终状态。
- **Anthropic**：`content_block_start` 建 text/thinking/tool_use 步骤，`content_block_delta` 按 `delta.type` 分派（`text_delta` / `thinking_delta` / `input_json_delta`），`message_delta` 读 usage。
- **AG-UI**：现有分支原样保留。
- **格式检测**：`Content-Type` + 首个事件的 JSON 形状 + URL 路径；结果存请求 `meta_json.agentFormat`，可手动覆盖为 `auto/agui/openai-chat/openai-responses/anthropic`。
- **并行工具**：按 `index`/`id` 分别聚合；不要假设单工具。
- **快照事件**：`MESSAGES_SNAPSHOT` 只在该事件到达时全量替换，不要每个 delta 重建；与流式 tool call 按 `tool_call_id` 去重。

## 5. 跨请求归并

运行键优先级：

1. AG-UI `RUN_STARTED.threadId`。
2. OpenAI Responses `previous_response_id`（链式）。
3. 请求体 `metadata.thread_id` / `conversation_id` / `session_id` / `user`。
4. 响应头或请求头 `X-Request-Id`、`traceparent`。
5. 用户配置的 header/JSONPath。
6. 兜底：单请求一个 run，并在 UI 标注“未关联”。

工具结果关联：

- OpenAI Chat：下一请求 `messages[]` 中 `role=tool` + `tool_call_id`。
- Anthropic：下一请求 `content[]` 的 `tool_result` + `tool_use_id`。
- AG-UI：`TOOL_CALL_RESULT` 或下一次 `MESSAGES_SNAPSHOT` 里的 `role=tool`。
- MCP：JSON-RPC 请求 id 关联同一会话内的结果。

M2 已实现：

- 响应结束后按 `tool_call_id` 建立内存索引；下一次 HTTP 发送前解析请求体，命中后把结果回填到原请求的工具卡片并刷新视图。索引只保存 Session 指针和 ID，正文不复制；未命中的索引按 1024 条上限淘汰。
- run 键优先级：`X-Thread-Id`/`X-Run-Id` 或请求体 `threadId`/`conversation_id`/`session_id` → AG-UI `threadId`/`runId` → Responses `previous_response_id` 链 → 无键请求不进入 Run 视图。
- 内存 run 表最多保留 64 个 run；每个请求记录状态、耗时、Token、工具序列；完成后把最终 run 键写入 `exchanges.run_id/thread_id` 与 HAR。
- 响应区「Run」视图展示请求级时间线，可打开对应请求；历史响应的 Run 视图从 SQLite 查询同一 run 的 exchange。

归并必须可见：同 run 的多个请求用一条时间线展示；无法确定时允许“拆分/合并/固定到当前 run”，不要靠时间窗口硬猜。

```mermaid
sequenceDiagram
  participant U as 用户
  participant Z as api-z
  participant L as LLM
  U->>Z: 请求 1（threadId=T1）
  Z->>L: messages
  L-->>Z: delta 文本 + tool_calls(call_1)
  Note over Z: step: llm → tool_call(call_1)
  Z->>L: 请求 2（body 含 role=tool, tool_call_id=call_1）
  Note over Z: 从请求 2 body 反推工具结果，关联 call_1
  L-->>Z: 最终文本 + usage
  Note over Z: 同一 run 的两步，按 T1/call_1 串起
```

## 6. UI

- 响应区新增 **Run** 视图（SSE 且识别为 Agent 流时可用），与 Raw/Model/AGUI 并列；默认仍停在用户上次选择。
- 左侧步骤列表用 `ui.List` 虚拟化；右侧详情显示该步请求摘要、Header、Body、原始事件 JSON，并提供“跳到请求 / 跳到 Raw 行 / 复制”。
- 步骤行：图标 + 名称 + 状态 + 耗时 + token；工具步骤显示参数摘要，展开看完整结果。
- 运行中自动跟随当前步骤；用户滚动后暂停跟随，显示“回到最新”。
- 顶部显示 run 状态、模型、总耗时、总 token/成本、请求数、错误数。
- 同一请求内也保留 AGUI 现有卡片；Run 视图是跨请求的更高层，不替换 AGUI。

## 7. 性能约束

- 归一化 O(delta)，每行只解析一次；禁止每帧重放事件。
- 步骤列表只存标量和引用，不复制正文；详情按需读 spool。
- 单篇长文本仍走 8KB 分块；Run 视图不做全量 markdown 布局。
- 10k 事件预算沿用 16ms 帧目标；新增解析必须补 `TestSessionManyEvents` 类回归。

## 8. 持久化

- 实时索引放内存（最多 1024 个未匹配 tool call），只存 Session 指针与 ID。
- 新增 `agent_tool_calls(request_id, tool_call_id, result, source_request_id, created_at, resolved_at)`，随 request 级联删除；响应结束时写入未匹配调用，关联结果时 upsert 结果。重启后内存索引为空，可按 `tool_call_id` 从该表继续匹配。
- `exchanges` 增量增加 `run_id`、`thread_id` 列与索引（幂等迁移）；HAR `_apiX` 同步保存 runId/threadId。历史 Run 视图用 `run_id` 查询 exchange，不复制响应正文。
- 历史步骤与 usage 在打开 HAR 时从事件重放重建，不新增全量副本；再把该 request 的已持久化工具结果应用到工具卡片。
- 历史 Run 视图与实时共用 normalizer，避免两套解析。
- 关闭/取消的请求保留已产生的步骤与错误节点。
- 新增 `agent_run_steps(exchange_id, request_id, tool_call_id, tool_name, seq)`，保存每个响应的工具步骤；历史 Run 视图按 exchange 聚合并跳转到对应响应的 AGUI 工具卡片。

## 9. 分阶段

1. **M1 单请求时间线**：OpenAI Chat / Responses / Anthropic 归一化已完成；Run 视图显示当前请求的步骤；Model 不再混入工具参数。
2. **M2 跨请求归并**：tool_call_id 关联、run 键、实时/历史请求级时间线、打开请求/历史与工具步骤级跳转已实现。
3. **M3 历史与指标**：tool call/result 持久化、历史回填、usage 与按模型单价成本估算已实现；运行汇总待补。
4. **M4 可验证性**：单流 Agent 断言（工具序列/工具数/Token/运行状态）、SSE Fixture 录制与回放已实现；集合级 run 聚合断言与时间线 JSON 导出待补。

### M4 实现

- 断言新增 source：`tool_sequence`（名称按 ` -> ` 连接）、`tool_count`、`tokens`（Path 为 `total/prompt/completion/cached/reasoning`）、`run_status`。UI 与 `api-z run` 共用 `AgentMetrics`；后者从响应 body 重放 SSE 得到。
- Fixture 存 `<data>/fixtures/<requestID>-<毫秒>.json`：状态、Header、Content-Type、SSE 事件及相对时序；回放复用 `Session.start`，不发网络请求，HAR/历史/断言/usage 与实时一致。
- 菜单仅对完成的 SSE 响应开放录制；MCP 请求不显示 Fixture 菜单。

## 10. 验收

- 表驱动 fixture：四类 provider 的文本/思考/并行工具/分片参数/错误/usage。
- 关联测试：请求 A 发 `call_1`，请求 B body 带 `tool_call_id=call_1`，Run 视图出现一条工具结果边。
- 历史：只读 HAR 打开后能重建同一时间线。
- 性能：10k 事件不超预算；600KB 文本仍分块。
- UI：`ui.NewTester` 覆盖步骤渲染、跳转、暂停跟随、未知格式提示。
