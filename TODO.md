# TODO 使用规则
- 各模块标题长期保留，不要删除；以后新事项直接追加到对应标题下。
- 完成一项事项只删除对应的 `-` 行，保留模块标题。

# 响应区域

# 左侧Request树

# 请求区域


# 性能问题

# 搜索

# Apifox 对标（概念清单，不代表已排期）

定位差异：Apifox 是云端一体化协作平台（Postman + Swagger + Mock + JMeter）；api-z 是本地优先、Git 同步、重 SSE/AGUI/MCP 调试的桌面端。这里只记录能力差距，是否进入 Roadmap 需单独决策。

## A. 近期可复用现有架构

- OAuth2 / OIDC 授权码与客户端凭证、Digest / NTLM、AWS SigV4、客户端证书。

## B. 中期自动化与协议

- 测试场景：可视化步骤编排（串行/并行、等待、重试、条件、循环），不再只靠集合顺序。
- 数据驱动：CSV/JSON 数据集、每行变量、迭代报告与失败行定位。
- 测试报告：历史趋势、环境对比、失败分类；现有 JSON/JUnit 只覆盖单次运行。
- 测试步骤失败重试、超时、跳过、前置/后置清理。
- 请求前/后脚本：JS 沙箱兼容 Postman `pm.*` 子集（设置变量、签名、断言、提取、日志），需要评估运行时依赖与安全边界。
- GraphQL：schema introspection、查询编辑器、变量、响应错误定位。
- gRPC：proto/反射导入、unary/streaming、metadata；TCP/MQTT/Dubbo 按需求评估。
- 本地 Mock Server：按集合/环境启动、路径/方法匹配、状态码/延迟/模板响应。
- Mock 数据引擎：字段名/类型智能填充、faker 规则、Mock.js 兼容子集、自定义脚本。
- 网络时间线：DNS/TCP/TLS/TTFB、重定向链、HTTP/2/3 控制与连接复用信息。
- 代码生成：按语言/框架生成请求代码与模型代码，模板可配置（先 Go/JS/Python/curl）。
- 数据库节点：SQL 查询作为变量/断言数据源；驱动与 CGO 成本需评估。

## C. 生态与平台能力（需产品决策）

- 本地文档站：从集合生成 Markdown/HTML、目录搜索、只读分享；不做云端托管。
- 版本历史：接口/集合快照、diff、回滚；与 Git 同步互补而不是重复。
- 更多导入导出：Apifox、Insomnia、YApi、JMeter、RAP2 等；当前有 Postman/OpenAPI/cURL。
- AI 辅助：自然语言生成请求/断言/用例、契约完整性检查；需明确隐私与本地模型边界。
- MCP Server：把本地集合/文档暴露给 AI 工具；当前只有 MCP Client 调试。

## D. 明确不追（除非重开 Roadmap）

- 云端账号、团队权限、实时协作、评论、公开文档托管、云 Mock、云测试 runner。
- JMeter 式大规模压测；最多做轻量并发/耗时统计。
- 图形化数据库表设计器、完整低代码平台。
- 与 Apifox 格式逐字段对齐；优先 OpenAPI/Postman 等通用标准。

# WebSocket 调试

设计：`docs/websocket-design.md`。第一版限定单连接、文本收发、心跳与 snippets。

- HTTP/GraphQL 输入框复用 `ui.SnippetPicker` 待接。
- 二进制：已有摘要/base64 复制；保存 payload 文件与编辑器待补。
- 后置：自动重连、Socket.IO/STOMP、历史回看、消息过滤/清空、CLI WS runner。

# MCP Server（对外）

设计：`docs/mcp-server-design.md`。目标：AI 通过 Streamable HTTP 读取并操作 api-z，默认只读、回环绑定、Bearer token。

- mcpserver 骨架：mcp-go/server、Streamable HTTP、token、审计日志、设置页开关。
- 只读工具：get_context / list_collections / list_requests / get_request / list_exchanges / get_exchange / list_environments。
- 资源：apiz://tree、requests/{id}、responses/{exchange}、environments、openapi/{collection}、snippets。
- Execute：open_request、send_request（HTTP/SSE 摘要 + exchange）、run_collection（复用 RunReport）。
- 权限：read/execute/secrets 分离；默认脱敏 Authorization/Cookie/环境值；响应上限与并发限制。
- 不暴露：任意文件/SQL/命令、删除、Git push/pull、代理/证书/密钥。
- 第二版：write 工具、WS/MCP 发送、UI 审批（elicitation）、审计查看页。
