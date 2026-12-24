# Api-Z Roadmap

更新：2026-11-12
定位：对标 [api-x](../Kotlin/api-x)（Kotlin + Compose Desktop）的本地优先 API 调试客户端，技术栈 Go + [mygo](https://github.com/egoist/mygo)。
参考实现：`../db-g`（Go + mygo 数据库客户端）的分层、持久化、快捷键、headless 测试与性能约束。

## 1. 为什么做

api-x 在 **600K+ SSE / AGUI 流式响应** 上已经触到 Compose 的结构性上限：

| 证据 | 问题 |
|---|---|
| `ResponsePanel.kt:109-128` | 每次响应变化都 `responseLines.toList()` + `buildString` 全量拼接 |
| `ResponsePanel.kt:157-171` | AGUI 每 1s 从全部行重新 `extractAguiEvents` + `buildAguiRunState` |
| `ResponsePanel.kt:139-153` | Model 提取每次从头扫描全部行 |
| `ResponseBodyView.kt:460,535` | 每行 `LayoutCoordinates` 常驻，长连接泄漏 |
| `TODO.md` | 「AGUI 渲染时阻塞 UI，顶栏按钮直接无响应」「SSE 响应性能问题」 |
| `opt-v2.md` | 线程安全、无界增长、God Composable |

Go + mygo 的价值不是“语言更快”，而是让正确的数据通路更容易实现：

- 单文件、无 JVM/Skiko 基线（db-g 25MB；api-x 应用镜像 154MB、Deb 66MB）。
- 每请求 goroutine + `context` 取消，天然支持多请求并行与状态隔离。
- mygo 的列表、表格、编辑器、Markdown 都只布局可见行（百万行列表 14.5µs/帧；50KB Markdown 整帧 1.3ms）。
- headless `ui.Tester` 让 UI 回归可自动验证（api-x 目前几乎没有 UI 测试）。

**硬约束：不照搬“全量字符串 + 每帧全量重算”。** 换语言不会自动解决 600K 问题。

## 2. 已确认的决策

| 决策点 | 结论 |
|---|---|
| api-x 数据 | **只读识别 + 一次性迁移**；api-x 原目录不动，可回退 |
| MVP 范围 | **HTTP + 集合/环境 + SSE/AGUI 垂直切片**；MCP 下一阶段 |
| mygo 版本 | 固定 **v0.8.3**；需要时向上游提 PR |
| 界面语言 | 中文；不做 i18n |
| 打包 | `go build` 单文件；发布由 `v*` 标签触发 GitHub Actions，产出 Linux/Windows 安装包与签名更新清单（见 `docs/release.md`） |
| 数据源 | HTTP / SSE / MCP / WebSocket（文本、心跳、Snippets；二进制/重连后置） |

## 3. 非目标（本 Roadmap 内）

- 与 api-x 同时读写同一份 SQLite（会冲突）。
- 1:1 像素级复刻 Compose 界面。
- 工作流/压测/脚本引擎/云同步/GUI 表设计器。
- 在 MVP 内做 i18n、多窗口（自动更新已由 mygo updater 落地，不再列为非目标）。

## 4. 架构

```text
main.go ──> ui ──> app ──> httpclient
        └──> _ internal/...
```

| 包 | 职责 | 允许依赖 |
|---|---|---|
| `httpclient/` | 协议无关执行器：请求规格、流式读取、SSE 解析、AGUI 事件状态机、HAR | 标准库 + `golang.org/x/net` |
| `app/` | 纯逻辑与落盘：数据目录、SQLite、迁移、环境变量、认证、历史、日志 | `httpclient` |
| `ui/` | mygo 视图层（唯一 import mygo 的层）：树、编辑器、响应区、设置 | `app`、`httpclient`、mygo |
| `internal/` | 生成器/一次性工具，不是运行时代码 | 标准库 |

Import 方向是硬约束：`ui` 不写 SQL，`app` 不 import mygo，`httpclient` 不碰 UI 状态。

### 请求状态机

每个请求一个 `Session`（不是每个 UI 一个）：

```text
idle -> running -> streaming -> done
                    |-> cancelled
                    |-> failed
                    |-> timeout
```

`Session` 持有：`context.CancelFunc`、原始响应 spool、行索引、SSE 事件环、AGUI/Model 派生状态、状态码/耗时/字节数。
UI 每帧只读 `Session.Snapshot()`，后台 goroutine 只写 `Session`。

### 流式数据通路

```mermaid
flowchart LR
  A[UI 发送] --> B[Session goroutine]
  B --> C[net/http 流]
  C --> D[bufio 行解析]
  D --> E[(raw spool / HAR)]
  D --> F[增量 SSE 事件 O(delta)]
  F --> G[AGUI/Model 状态]
  G --> H[不可变快照]
  E --> I[行索引]
  H --> J[UI 每帧只读]
  I --> J
  J --> K[ui.List / editor 只建可见行]
```

要点：

1. 原始字节先落 spool，显示按行窗口读取；`[]string` 只作为有上限的索引缓存。
2. SSE 每行只解析一次；AGUI 状态 O(delta) 更新，不再定时全量重算。
3. 不在 UI 线程做 JSON 解析、字符串拼接、Markdown 解析。
4. `Session` 版本号用 atomic；UI 只在版本变化时重绘需要重绘的部分。

### 性能预算（验收目标）

| 指标 | 目标 |
|---|---|
| 冷启动到可交互 | < 300ms |
| 空闲 RSS（Linux） | < 150MB |
| 600KB / 1 万 AGUI 事件，流式 p95 帧 | < 16ms |
| 单 600KB 响应额外内存 | < 10MB |
| 10k 行响应滚动 | 不分配整帧文本布局 |
| 536 请求树展开/过滤 | < 50ms |

## 5. 数据模型与迁移

api-z 使用自己的数据目录与 SQLite（WAL）：

```text
<data>/api-z/
  api-z.db              # collections / folders / requests / schema_meta / history
  environments.json     # 与 api-x 同构
  request/<id>/response/*.har
  logs/YYYY-MM/...
<config>/api-z/
  settings.json         # 窗口、布局、超时、上次环境
```

### 迁移规则

1. 启动时若 api-z DB 不存在，尝试识别 api-x 数据目录（XDG/APPDATA/Application Support，支持 `debugHome`）。
2. 以 **只读 URI** 打开 `collections.db`；复制 collections / folders / requests（保持 id、sort_order、meta_json）。
3. 复制 `environments.json`；复制 `request/` 下的 response artifacts。
4. 写入 `schema_meta(migrated_from, migrated_at, api_x_version)`。
5. 迁移失败不阻塞启动：记录日志，api-z 以空库启动；可重试。
6. 永不写 api-x 目录；不删除源数据。

### 请求字段

沿用 api-x 语义：

| 字段 | 含义 |
|---|---|
| `method`, `url` | 原始方法/URL（含 `{{var}}`） |
| `headers_text` | 一行 `Name: Value`；`! ` 前缀表示不发送 |
| `params_text` | 一行 `key: value`，发送时编码并拼到 URL |
| `body_text` | 原始正文 |
| `meta_json` | `auth`（PostmanAuth 子集）、`openapi`、`color` |

发送顺序：环境替换 → Params 合并 → Auth 解析 → Header 过滤 → Body 编码 → 执行。

## 6. 阶段

### P0 骨架（已完成）

- Go module、固定 mygo v0.8.3、分层目录。
- 数据目录/日志/设置、SQLite schema、api-x 只读迁移。
- headless 测试骨架；`Makefile`；`go build/vet/test`、`mygo vet`、`gofmt`。

验收：`go test ./...` 通过；迁移测试用临时 api-x fixture；`-migrate` 命令可对真实数据只读演练。

### P1 单请求闭环（已完成；JSON 折叠树/响应搜索待补）

- 集合/文件夹/请求树（虚拟化、展开状态、键盘上下）。
- 请求编辑器：方法、URL、Params（表格与 URL query 双向绑定）、Headers（文本/表格、启用开关、增删行）、Body（类型选择、JSON 格式化）、Auth（类型/位置/继承提示）。
- 发送/取消/超时；状态码、耗时、字节数；多请求并行。
- 原始响应虚拟化、行复制、自动跟随末尾。
- HAR 落盘；历史列表（最近 10 次）。
- 环境切换与 `{{var}}` 替换；Auth 继承。

验收：真实 api-x 数据迁移后，任选请求完成「打开 → 发送 → 看响应 → 保存 → 重启恢复」。

### P2 集合/环境/多标签（已完成）

- 集合/文件夹/请求 CRUD、拖拽排序、重命名、复制、删除。
- 集合 Tab 切换：仅渲染当前集合的树；Tab 超出侧栏宽度时按最近使用保留、其余折叠进下拉菜单。
- 请求/响应左右分栏（可拖动比例）；Params URL 双向表格、Headers 表格化编辑。
- 多标签、最近请求浮窗（Ctrl+Tab，最多 20 个，可连续切换）、全局搜索（Ctrl+K）。
- 环境管理器（多环境、tag 分组）、变量自动补全。
- 主题（浅/深/跟随系统）、界面字体与缩放（90–125%）、快捷键可改。
- Postman v2.1 导入/导出。

### P3 流式与 AI（已完成）

- SSE 增量解析、事件计数、TTFT/TPOT（HAR `_apiX.tpotText`）。
- Raw / Model / AGUI 三视图；AGUI 文本、工具调用、推理、中断卡片。
- 多请求并行时各自保留流状态；树节点运行中 Spinner。
- AG-UI 自定义 `interrupt UI`、`MESSAGES_SNAPSHOT` 文本/工具/结果还原。
- 600K/万事件基准与帧预算验证。

### P4 互操作

- [x] OpenAPI 导入/刷新/导出 3.1（`METHOD + normalized path` 合并，保留本地编辑，不删除已移除接口）。
- [x] HAR 导入为集合（浏览器 HAR 的请求/Header/postData）。
- [x] cURL 导入（常见 flags、ANSI-C 引号、续行、Basic/Cookie/UA/Referer、`-G`）。
- [x] curl 导出 / Raw HTTP 代码片段。
- [x] 常用按钮图标化 + Z 应用图标。
- api-x HAR 历史读取。

### P5 MCP

设计：`docs/mcp-design.md`（HTTP first，stdio 预留；协议层采用 mcp-go v1.6.0 + 薄封装）。

- [x] P5.1a HTTP 闭环：mcp-go 握手/版本协商、catalog 树、原始 JSON-RPC 调用、MCP cURL。
- [x] P5.1b MCP 协议日志、集合设置编辑、刷新失败丢弃会话。
- [x] P5.1c 新建 MCP 集合填 Bearer Token（写入集合 Auth）；401 刷新失败提示到「集合设置 → 认证」。
- [x] P5.1d MCP 绑定下沉到文件夹：catalog 渲染为内存虚拟叶子，不写 Request；MCP 文件夹禁止新增/拖入/拖出。
- [x] P5.2a inputSchema 参数表单：string/number/integer/boolean/enum/object/array，参数与 JSON 双向同步。
- [x] P5.2b MCP 响应消息时间线：通知/结果/错误 JSON 查看与 Raw 切换。
- [x] P5.2c resource templates 与 MRTR `input_required` 摘要展示。
- [x] P5.2d MRTR 通用 inputResponses 编辑与重试。
- [ ] P5.2e elicitation 表单化、更完整 schema。
- [ ] P5.3 扩展：stdio、旧 HTTP+SSE、GET/listen、OAuth、MRTR 交互。

### P6 api-x 对齐 backlog（非 MCP / 自动化）

第一批（已完成）：
- 响应 Body / Headers / Request 三页签。
- 请求实际发送快照（变量/Params/Auth/body 编码后）。
- 二进制响应文件名推导、保存到文件、用系统程序打开。
- 编辑不在输入时自动落盘；发送、切换 Request/Tab、关闭标签或应用时保存。

第二批（响应检索）：
- JSON 折叠树：层级路径折叠、默认展开策略、内联摘要、全部展开/收起、5 万行上限。
- 响应搜索：`Ctrl+F`、计数、循环跳转、高亮、JSON 命中自动展开、搜索时暂停自动滚底。
- [x] SSE data 行本地时间戳、事件行高亮、JSON 事件底部详情面板与复制。
- [x] 断言失败片段：JSONPath 命中值附近响应片段、Header 片段，CLI/JUnit 同步输出。
- [x] 请求用例：同一 Request 保存多组方法/URL/Header/Params/Body/Auth。
- [x] OpenAPI JSON requestBody schema 表单编辑（导入时保留 schema）。
- [x] OpenAPI JSON 响应 schema 自动校验：类型/必填/数组项/额外字段，接入断言、CLI、JUnit。
- [x] Auth：Cookie、Bearer/Basic/API Key/HS256 JWT 生成；仅 Cookie 类型启用全局 Cookie jar。
- [x] 响应搜索（`Ctrl+F` Raw/历史正文跳转）与 JSON 折叠树（文本/树切换、全部展开/收起、5 万节点上限）。

第三批（请求语义与网络）：
- [x] Body `表单` 使用 Key/Value 表格，发送时按 `application/x-www-form-urlencoded` 编码为 wire body。
- [x] Multipart：文本/文件 part、文件选择器、MIME 猜测、cURL `-F` 导入/导出、大文件流式上传与进度、Postman formdata 双向。
- 网络设置：读取首字节/完整请求超时、Cookie 管理（Auth 选择 Cookie 时才携带/保存，含持久化与清除入口，已完成）；连接超时、HTTP/1.1/2、SOCKS 代理、bypass CIDR 待补；HTTP/HTTPS 代理与简单 no_proxy 已完成。
- 自定义 SSE 文本提取路径。
- 集合/文件夹设置：Auth、OpenAPI 地址/根地址编辑（已完成）；颜色与继承待补。

第四批（交互与恢复）：
- 全局搜索已覆盖 Params/Body；`↑`/`↓` 选择候选、`Enter` 打开（鼠标点击保留）；待补 Headers、多关键词、位置展示。空查询显示最近 50 个 Request（已完成 MRU 持久化）。
- 响应历史自动载入最新 HAR、「最新」项、清空响应/日志；HAR 记录请求快照与右侧页签。
- Tab 关闭：标签自带关闭图标，标签/空白处右键「关闭其他」（运行中的请求拒绝关闭）；待补关闭全部、单行/多行布局；最近请求浮层（最多 30，Tab/Shift+Tab）。
- 树：双击重命名、工具栏新建/重命名/删除、集合拖拽排序、展开状态持久化。
- 环境管理器拖拽排序（待补）、选择器 prod/test/local 语义色（已完成，支持手动覆盖）。
- 快捷键补齐：`Ctrl+B`、`Ctrl+F`、`Esc`。
- Headers 常见键补全；Go 代码导出。

第五批（主题与稳定性）：
- 16 槽自定义主题、内置主题集、主题管理/另存/导入导出、语法色。
- 请求/响应独立字号（已完成，另支持请求树独立字体/字号）。
- ErrorBoundary 崩溃兜底页。
- （不搬）api-x 的响应全内存/截断、禁止重定向、方法限制、无 API Key query 注入、压测。

### P7 按需

- [x] 断言 CLI runner（`api-z run`，JSON/JUnit 报告、环境/单请求筛选、退出码、响应变量提取）。
- [x] WebSocket 调试第一版：连接/文本收发/二进制摘要/心跳/snippets/标签筛选。
- [ ] WebSocket 后置：二进制保存、自动重连、历史回看、CLI。
- [x] P8 对外 MCP Server 第一版（Read + Execute；Streamable HTTP、Bearer、权限、工具/资源，见 `docs/mcp-server-design.md`）。
- [ ] P8 后续：写工具、WS/MCP 发送、elicitation 审批、审计 UI。
- 工作流/变量提取、压测。

## 7. 风险与对策

| 风险 | 对策 |
|---|---|
| mygo pre-1.0 API 变动 | 固定 v0.8.3；UI 层隔离；锁定 go.sum |
| 自绘 UI 工作量大 | 复用 db-g 的 sidebar/tabs/settings/keymap 结构；先垂直切片 |
| 中英文输入法/CJK | MVP 首周在目标平台实测；字体走 mygo 主题 |
| Linux GTK3/OpenGL | 与 db-g 相同；Windows D3D11 路径不依赖 GTK |
| JSON 键序/精度 | 原始响应保留 bytes；JSON 树用 token 流保序 |
| 迁移破坏数据 | 只读源库；迁移写 api-z 自己的库；失败回退空库 |
| 功能面膨胀 | 每阶段有明确验收；MCP/工作流/压测后置 |

## 8. 工程约定

- `CGO_ENABLED=0`；`go test -p 1 ./...`；`go tool mygo vet .`；`gofmt -l .` 为空。
- 构建 UI 只在主线程；后台结果用 `win.Update` 回投。
- 长活必须带 `context.WithTimeout`；取消要能立即中断读流。
- 日志脱敏：URL 的 query、Authorization、Cookie、密码不入日志。
- 测试不碰真实配置：数据目录注入 `t.TempDir()`。
- 提交信息中文，前缀 `feat: / fix: / ui: / docs: / chore:`；一次提交一件事。

## 9. 验证命令

```bash
make build
make test          # 跳过 *Perf / *FrameBudget 的功能测试
make vet           # go vet + go tool mygo vet .
gofmt -l .         # 必须为空

# 性能基准（Linux，taskset 绑 4 核）：报告写 <config>/perf 与 <config>/perf-ui
make perf          # 无头：AGUI 单帧/流式、10k 事件、树刷新、保存、标签切换
make perf-ui       # 真实窗口：600KB AGUI 渲染的帧时分与分配
make perf-diff A=旧.json B=新.json ARGS=-c

# 只读演练迁移真实 api-x 数据到临时目录
go run . -migrate -api-x-home ~/.local/share/api-x -data-dir /tmp/api-z-smoke
```

## 9.1 性能基线（2026-12，Linux / AMD 3700X / GOMAXPROCS=4）

`make perf` 三轮中位数（p50）：AGUI 600KB 单帧 0.83ms、AGUI 流式帧 4.4ms（p90 6.8ms）、SSE 10k 事件解析 26.3ms、树行刷新 5.5µs、请求保存 66µs、标签切换 0.94µs（只测内存 Tab 模型，关闭 recent/session 写盘）。`make perf-ui` 真实窗口 600KB AGUI：frame p50 1.7ms、p90/p95 1.8–1.9ms。
噪声处理：同代码连续两次 `make perf` diff 为 0 显著项；`perf-diff` 用 `spreadPct`（无头为多轮、perf-ui 为 5 段窗口）自适应噪声带，p50 带封顶 15%，分配带封顶 20%，p95/p99 为 20%/25% 且绝对下限 1ms；只有超出噪声带才计为显著变化，`ARGS=-c,-f` 可作 CI 门禁。

## 10. 当前状态

- [x] 方向、架构、性能预算、迁移策略确认
- [x] P0 骨架（Go module、mygo v0.8.3、SQLite、日志、迁移、headless 测试）
- [x] P1 单请求闭环（HTTP、集合树、编辑器、环境/Auth、HAR、历史、多标签）
- [ ] P1 补：JSON 折叠树、响应搜索
- [x] P6 第一批补：响应 Headers/Request 页签、实际请求快照、二进制保存/打开、显式保存点
- [x] P2 第一批：集合/文件夹/请求 CRUD、重命名、复制、上下移动、级联删除、Ctrl+Tab、Ctrl+K
- [x] P2 第二批：Postman v2.1 导入/导出
- [x] P2 第三批：环境管理器（tag 分组）、变量自动补全、集合 Tab 切换
- [x] P2 第四批：主题、界面字体与缩放、快捷键设置
- [x] P2 第五批：无边框窗口与自绘标题栏、配色方案/圆角、窗口位置大小恢复、上次 Request 恢复
- [x] P3 核心：SSE 增量、Raw/Model/AGUI、工具/推理/中断卡片、600KB/万事件验证
- [x] P3 补：TPOT、树节点运行中标记、AG-UI 自定义 UI 组件、MESSAGES_SNAPSHOT
- [x] P3 补：Agent 时间线 M1（OpenAI Chat Completions / Responses 原生 SSE 文本、思考、并行工具调用；Model 不再混入工具参数）
- [x] P3 补：Agent 时间线 M2（跨请求工具结果关联：OpenAI Chat/Responses、Anthropic、AG-UI 请求体回填工具卡片）
- [x] P3 补：Agent 时间线 M3（tool call/result 持久化与历史回填；OpenAI Chat/Responses/Anthropic usage 展示；CLI/MCP 结果带 token）
- [x] P3 补：Agent 时间线 M4（工具序列/工具数/Token/运行状态断言；SSE Fixture 录制与回放）
- [x] P3 补：Agent 时间线 M2 补（run 键推导、跨请求 Run 视图、HAR/exchanges 持久化与历史 Run）
- [x] P3 补：Anthropic Messages 原生流归一化（thinking / redacted_thinking / tool_use / input_json_delta）
- [x] P3 补：按模型 Token 单价估算成本（设置页、实时/历史/Run、CLI/MCP 报告）
- [x] P3 补：Run 视图工具步骤级跳转（实时/历史：打开目标请求或历史响应、切到 AGUI、滚动并高亮工具卡片）
- [x] P4 OpenAPI、curl/代码片段、api-x HAR 历史读取
- [ ] P5 MCP（SSE / streamable HTTP / stdio）
- [x] P6 第一批：响应三页签/请求快照/二进制保存打开/显式保存点
- [x] P6 第二批（部分）：SSE 事件 JSON 面板可拖动高度；Headers 页签同时展示请求/响应头并写入 HAR
- [x] P6 第三批（部分）：集合/文件夹 Auth 与 OpenAPI 绑定设置
- [x] P6 第二批（部分）：SSE Raw 时间戳与事件 JSON 详情；历史 SSE 同样支持 Raw/Model/AGUI 与事件面板
- [x] P6 第四批（部分）：环境选择器语义色与手动颜色配置
- [x] P6 第五批（部分）：请求日志、goroutine/UI panic 兜底与堆栈记录
- [x] P6 第五批（部分）：请求树与请求/响应 Body 独立字体/字号
- [x] 响应断言：状态码/Header/Body/JSONPath/耗时，eq/ne/contains/regex/gt/lt/exists
- [x] P6 互操作：Git 同步（共享仓库 api-z/ 目录、明文集合结构 + 加密设置/每请求文件 + 加密环境、Multipart 附件加密同步、clone/pull/merge/push、密文复用）
- [x] UI 修复：主题切换每帧重设、URL 变量强调色高亮、编辑器 Tab 方法/名称间距
- [x] WebSocket 第一版与全局 Snippets（见 `docs/websocket-design.md`）
- [x] 请求刷新优化：保存/发送只更新树行，结构变化才全量 reload；干净标签按 updated_at 重载
- [x] MCP Server：对外暴露集合/请求/响应/发送能力（Read + Execute 第一版）
- [x] 发布流水线：GitHub Actions CI + `v*` 标签构建 Linux/Windows 安装包、签名更新清单与 `install.sh`；应用内置 mygo 原生更新窗口，设置「关于」页可手动检查更新

### 已实测

| 场景 | 结果 |
|---|---|
| 10,000 个 SSE 事件（Session 状态机） | 81ms |
| 600KB AGUI 单帧（headless） | p50 1.37ms / max 1.84ms |
| 真实 api-x 数据迁移 | 3 集合 / 59 文件夹 / 536 请求 / 100 artifacts / 94 exchanges |
| 请求闭环 | `ui.Tester` 打开 → 发送 → 200 → JSON → 历史 → 返回实时 |
| 请求保存（SQLite，增量刷新） | 67µs/op |
| 已有 Tab 切换（120 tabs） | 52µs/op |
| 请求树行刷新（2000 requests） | 7ns/op |
