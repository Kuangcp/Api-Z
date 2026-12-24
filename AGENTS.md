# api-z 开发约定（AGENTS.md）

本文件对后续所有 agent/开发者生效。与 `Readme.md`、`Roadmap.md` 冲突时，**功能范围看 Roadmap，性能与工程约束看这里**。

api-z 是 [api-x](../Kotlin/api-x)（Kotlin + Compose Desktop）的替代品：Go + [mygo](https://github.com/egoist/mygo) 的本地优先 API 调试客户端，重点解决 600K+ SSE / AG-UI 流式响应的渲染与状态管理问题。

## 技术栈（不要随意改动）

- Go **1.27.3**（`go.mod` 的 `go` 指令）；`CGO_ENABLED=0`。
- mygo **v0.8.3**（固定 tag，不用伪版本；升级需先跑性能与 UI 回归）。
- `modernc.org/sqlite`（纯 Go，无 CGO）。
- `github.com/andybalholm/brotli`（响应解压）。
- `github.com/coder/websocket` v1.8.14（WebSocket 客户端，复用 `http.Client` 的代理/Cookie/TLS）。
- `github.com/mark3labs/mcp-go` **v1.6.0**（MCP 协议/HTTP transport；固定 tag，升级需跑 conformance 与 MCP 回归）。
- mygo 工具：`go tool mygo vet .`（已写入 `go.mod` 的 `tool` 指令）。

```bash
make build     # CGO_ENABLED=0 go build -trimpath -o api-z .
make test      # 跳过 *Perf / *FrameBudget 的功能测试
make vet       # go vet ./... + go tool mygo vet .
make perf      # 无头性能基准（taskset 4 核、3 轮，报告写 <config>/perf/）
make perf-ui   # 真实窗口帧渲染压测，报告写 <config>/perf-ui/
gofmt -l .     # 必须为空
```

**提交前必须全过。** 性能基准只在 `make perf` / `make perf-ui` 下运行；`API_Z_PERF=1` 启用无头基准，`API_Z_PERF_OUT` 指定报告路径，`make perf-diff A=旧.json B=新.json` 并排对比。

性能对比的噪声带：p50 ±5%（按报告里 `spreadPct` 的多轮/分段抖动自适应放宽，封顶 15%）、p95 ±20%、p99 ±25%、分配 ±5%（按 `allocSpreadPct` 自适应，封顶 20%）；绝对下限 p50 0.2µs、p95/p99 1ms。perf-ui 单次长跑没有轮次，用 5 段窗口的 p50/分配均值给出同名字段。带内变化只展示不标记、不计入显著项。`ARGS=-c` 只给显著项着色，`ARGS=-c,-f` 有显著变慢时退出非零（CI 门禁）。预算断言仍是硬上限（如 AGUI 帧 p50 ≤ 16ms），与 diff 噪声带互不替代。 修改 UI 后再加跑 `go test ./ui`；修改 Session/SSE 后再加跑 `CGO_ENABLED=1 go test -race ./app ./httpclient`。

## 分层与 import 方向（硬约束）

```text
main.go ──> ui ──> app ──> mcp ──> mcp-go
                  └──────> httpclient
```

| 包 | 职责 | 允许依赖 |
|---|---|---|
| `httpclient/` | 协议无关：请求规格、`net/http` 流式读取、SSE 解析、AG-UI 状态机、JSON delta 提取、压缩 | 标准库 + `brotli` |
| `mcp/` | MCP 协议适配：mcp-go 客户端会话、Streamable HTTP catalog、版本/session 信息 | `mark3labs/mcp-go` |
| `app/` | 纯逻辑与落盘：路径/日志、SQLite、api-x 迁移、环境/Auth/URL、Session、HAR、MCP 编排 | `httpclient`、`mcp` |
| `ui/` | mygo 视图层（唯一 import mygo 的地方）：集合树、请求编辑器、响应区、历史 | `app`、`httpclient`、mygo |
| `main.go` | 装配、flag、迁移、窗口 | 全部 |

- `ui/` 不写 SQL，`app/` 不 import mygo，`httpclient/` 不碰 UI 状态。
- 新增能力优先加在叶层；不要让 `httpclient` 反向依赖 `app`。

## 性能硬约束（★ 必读）

api-z 的存在理由就是这条链路。**不要退回全量字符串 + 每帧全量重算。**

1. **原始响应不整体驻留**：`app.Session` 写 spool 文件（`request/<id>/response/<ts>.raw`），内存只保留有上限的行列表（`maxDisplayLines`）。复制全文走 spool/`CopyText`。
2. **SSE 每行只解析一次**：`SSEParser.Line` → `AguiState.Apply` / `ModelState.Apply`，复杂度 O(delta)。禁止定时从全部行重建 AG-UI 状态。
3. **UI 只读快照**：`Session.Snapshot()` 返回标量；行通过 `Session.Line(i)` 按需读取。不要每帧 `CopyText()`。
4. **AG-UI 文本必须分块**：`ui/response.go` 按 1KB 分块（`aguiChunkSize`/`splitText`），流式只重切尾部，`ui.List` 只布局可见块。**禁止对 600KB 单篇直接 `markdown.View`**，Pango shaping 会阻塞数秒。
5. **超长行只显示截断**：单行 Raw/Model/历史行按面板宽度与横向 pan 动态截断（`responseLineClip`），不要固定 4096 字符；`ui.Text(...).SingleLine()` 不能直接吃 600KB 单行。AGUI 工具卡参数/思考 `MaxLines(8)`、结果/UI 内容 `MaxLines(12)`，原始事件面板保留完整 payload。
6. **列表虚拟化**：响应原始行、AG-UI 行、树都用 `ui.List`；不要构建全量 `[]Element`。
7. **WebSocket 不攒全量 payload**：`WSSession` 写 `request/<id>/ws/*.jsonl`，内存只留每帧摘要/preview；消息列表必须 `ui.List`，完整 payload 按需读 spool。
8. **帧预算 16ms**（600KB / 1 万事件）。当前实测：10k 事件解析 81ms，600KB AGUI 完成态 p50 ~1.6ms，360KB 流式 p90 ~8ms。回退超过预算的改动必须解释并补测。
9. 大响应/大 JSON 的解析、格式化、HAR 写入都在后台 goroutine；UI 只投递 `win.Update`。

## WebSocket

- WS 请求用 `method="WS"`，URL 为 `ws://`/`wss://`；不要走 HTTP `Session`/HAR。
- `httpclient.WSConn` 只做握手、帧、Ping、Close；`app.WSSession` 管状态、单 writer 队列、reader、心跳、spool 与 notify。
- 每个打开的标签独立连接；关闭标签/应用必须 `closeWS()`；切换标签不关闭其他连接。
- 发送、心跳、关闭都串行走 writer 队列；`SendText` 只入队，不在 UI 线程写 socket。
- 完整消息按 frame 索引读 spool，不在内存保留全量文本/二进制。
- 全局 Snippets 存 `<config>/snippets/index.json` + 一条一个 `<id>.json`；Git 同步写 `api-z/snippets/index.json` + `<id>.enc`，按 `UpdatedAt` 合并，本地为空时不删除远端。标签自由文本；筛选为多标签交集 + 名称/payload 搜索。
- WS/Snippets 测试：`TestWebSocketEchoAndHeaders`、`TestWSSessionEchoAndHeartbeat`、`TestWSConnectSendAndSnippetsUI`、`TestSnippetManagerUI`、`TestSnippetsStoreAndFilter`、`TestSnippetsLegacyMigration`、`TestSyncSnippets`。

## 并发与 Session

- **一个请求一个 `app.Session`**（按 request id 缓存），不是每个 UI 一个。
- `Session` 的字段由自己 `mu` 保护；请求 goroutine 写，UI 线程读。
- `Session.SetNotify` 的回调只做 `win.Update(func(){})`；不要在回调里读 Session 字段。
- 不要在持有 `Session.mu` 时做磁盘 IO（HAR 写入在 `OnDone` 解锁后做）。
- UI 构建只在主线程；长活（发送、迁移、读 HAR）必须离开 UI 线程。
- 取消/超时要能中断流：`context` → `http.Client.Do` 返回；`OnDone` 必须只执行一次。取消前已收到响应头（status > 0）的请求仍写 HAR/exchange，保存部分响应与事件并在 HAR 标记 `cancelled`；未收到响应的取消不落历史。
- 后台标签降频：`Root.syncSessionNotify` 负责把活动请求的 HTTP/WS 会话设为 `NotifyIntervalActive`（33ms），其余设为 `NotifyIntervalBackground`（250ms）；新增流式会话必须在这里接入，关键状态变化继续用 `notifyNow` 立即刷新。
- 多请求并行是设计目标；切换 Tab 不能取消其他请求。

## 数据与迁移（★ 必读）

数据目录（XDG / APPDATA / Application Support）：

```text
<data>/api-z/
  api-z.db              # collections / folders / requests / exchanges / schema_meta
  environments.json     # 与 api-x 同构
  request/<id>/response/*.har
  attachments/<requestID>/<file>  # 同步拉取落地的 Multipart 附件
  logs/YYYY-MM/...
```

- 路径统一走 `app.DefaultPaths()` / `app.PathsAt()`；测试用 `t.TempDir()`。
- **api-x 迁移只读**：`app.MigrateFromApiX` 先把 `collections.db`（及 `-wal`）复制到临时目录，再以 `mode=ro` 打开。**禁止直接打开源库**——SQLite 会创建 `-shm/-wal`，破坏“原目录不动”的承诺。
- 迁移幂等：`schema_meta.migrated_from` 存在则跳过；目标库非空返回 `ErrDestinationNotEmpty`。
- 源数据永不删除、永不修改；测试必须断言源库 hash 不变且无 sidecar。
- 请求 `meta_json` 的 `auth` 语义与 api-x 一致（`inherit`/`noauth`/`bearer`/`basic`/`apikey`），并扩展 `jwt`（HS256，本地生成，不获取 OIDC 元数据）。
- 新增持久化字段：先判断“删实体是否一起消失、是否按它查询”；结构化字段进 SQLite，瞬态进内存。

## HTTP 语义

- `headers_text`：一行 `Name: Value`；`! ` 前缀表示只编辑不发送。
- `params_text`：一行 `key: value`；发送时编码并拼到 URL（空格为 `+`，与 api-x 一致）。
- 环境替换：`{{name}}`，最多 32 轮（支持值里再含变量）；未知变量保留原文。
- 环境颜色：`Environment.Color` 持久化在 environments.json；空值由 `app.EnvironmentColorHint` 按名称/tag 推断（prod 红、test 绿、local/dev 蓝），UI 用 `envTextColor` 映射到主题色。环境管理器颜色只改 draft，按「保存环境」落盘。
- Auth 继承：request → 父 folder → collection，第一个非 `inherit` 生效（`app.Tree.EffectiveAuth`）。
- HTTP Client 使用共享 Cookie jar，关闭应用时持久化到 `<config>/cookies.json`，设置→请求可查看/新增/编辑/删除/保存；代理配置持久化到 `<config>/proxy.json`，`httpclient.Client.SetProxyConfig` 用 atomic 状态，设置后对后续请求生效，支持 system/off/manual HTTP(S) 与简单 no_proxy，不支持 SOCKS；不要自行拼接 Cookie 头，除非用户显式填写。传输层禁止 header：`Content-Length`/`Transfer-Encoding`/`Connection`/`Upgrade`/`Expect`；`Host` 单独设置。
- 超时：`request.json` 配 `readTimeoutMs`（等待响应头/首字节）与 `totalTimeoutMs`（完整交换）；`Editor.buildSpec` 注入 `Spec.ReadTimeout/RequestTimeout`，Session 首字节计时器取消未响应请求。默认均 120s，范围 1s–24h。
- SSE 检测：`Content-Type: text/event-stream`，或首个 `data:`/`event:` 行；不用整包 JSON 解析来判断。
- 解压：gzip / deflate / br；Go 自动 gzip 时看 `resp.Uncompressed`。
- 代理：`http.ProxyFromEnvironment`；SOCKS/UI 代理尚未做。

## UI 约定

- 界面文案一律中文；不做 i18n。
- 颜色一律取 `c.Theme()`；禁止硬编码颜色（方法色除外，集中 `methodColor`：MCP 紫、WS 青，按 `Theme().Dark` 取浅/深两档）。
- 主题跟随系统；不要自行 SetTheme 覆盖桌面偏好。
- 请求/响应默认左右 `ui.SplitPercent`（`Root.requestPercent`）；请求区在左、响应区在右。
- Body 用 mygo `ui/editor`；`Multipart` 用 `ui/kv_editor.go` 的 Key/Value 表格，Value 以 `@` 开头表示本地文件，发送走 `app.BuildSpecE` 生成 `Spec.Multipart` 与 boundary，`httpclient` 通过 io.Pipe 流式上传并用 `UploadProgressHandler` 上报进度；cURL 导出用 `Spec.CurlBody` 的 `-F`；Request/HAR 用 `app.MultipartSummary` 展示 part 摘要，不读取文件内容；`无 Body` 时编辑器只读并 `.Disabled(true)`，正文保留但 `buildSpec` 不发送 body（JSON 高亮、行号、查找）。顶部「类型」选择会 upsert/remove Content-Type；JSON 提供格式化按钮。`表单` 用 `ui/kv_editor.go` 的 Key/Value 表格（无启用开关），文本模式存 URL-encoded body，发送前由 `app.NormalizeFormBody` 统一编码，避免把未编码值直接发出。Params 表格直接解析/写回 `ed.URL` 的 query（`app.ParseURLQuery` / `app.SetURLQuery`），地址栏始终保留完整 URL；禁用行只写入 `params_text`，发送时忽略。Headers 仍用文本/表格双模式：表格行带启用开关、增删与 `! ` 禁用语义，文本仍是唯一持久化格式。
- 响应区三段：Raw / Model / AGUI；非 SSE 且 JSON 时提供 JSON 美化（只读 editor）。焦点不在文本输入/编辑器时，`Alt+Z` 或状态栏右侧折行图标切换 `Editor.ResponseWrap`（图标强调色=开、灰色=关），Raw/Model/历史 Model 按该状态 Wrap；Model 默认用 `ModelState` 启发式识别 OpenAI Chat/Completions、Responses、Anthropic 与顶层 `content`；自定义提取路径是全局设置 `<config>/response.json`（设置 → 响应 → SSE，每条可带备注名，多条按顺序拼接），经 `Spec.ModelPaths` 交给 `Session`，用 `app.ModelTextExtractor`（小型 JSONPath subset）增量提取，禁止在 View 里每帧重放全部事件；SSE 流结束后保留 `FollowEnd`，避免末尾行被挡住；JSON/Markdown 图标按钮在可用时高亮（`iconToggleButton`），SSE Model 视图可切换 Markdown 渲染（mygo `ui/markdown`，1KB 分块，历史 Model 同样支持；分块走 `splitMarkdown`：表格与围栏代码块不跨块，超长时分别按行切分并重复表头 / 围栏标记）。`Ctrl+F` 在响应区右上角打开浮动搜索条（命中 当前/总数、Enter 下一个 / Shift+Enter 上一个、↑/↓ 按钮、Esc 或关闭图标退出，结果保留到手动关闭），搜索跟随当前视图（Raw 搜原始行、Model 搜提取文本、AGUI 搜卡片文本，Run 按 Raw），命中行/卡片高亮（当前命中强调色更重、其余淡色；AGUI 工具卡片命中时加强调色边框），跳到对应行/卡片；响应区「复制」在 SSE Model 视图复制提取后的 Model 文本（实时与历史），其余情况复制原始正文；请求用例存 `meta_json.cases`（方法/URL/Header/Params/Body/Auth），UI 在请求区「用例」页；响应断言存 `meta_json.assertions`，变量提取存 `meta_json.extractions`；响应完成后自动评估并在工具栏/「断言」页展示，JSONPath 只用 `app` 内的小型 subset，不引入新依赖；JSON 响应提供文本/折叠树切换，树用 `ui.List` 虚拟化并按 5 万节点截断；树解析在后台 goroutine 完成，UI 只接收结果；TODO.md 的模块标题长期保留，完成事项只删对应条目行。
- SSE 的 Raw 在 payload 前显示小一号的 `HH:mm:ss.SSS`，不显示 `data:` 协议前缀；事件分隔空行仍写入 spool/HAR，但不加入显示行或历史 Raw 列表；`Session` 维护 `lineEvent`/`sseEvents` 映射，点击事件行选中整组行并在底部弹出详情抽屉（高度由 `SplitVerticalPercent`/`Editor.EventSplit` 可拖动）：JSON 事件用只读高亮编辑器，非 JSON 显示原始 payload；头部与 WS 一致，用 `iconCopy`/`iconX` 图标复制与关闭，不要退回文字按钮。
- 请求编辑顶部使用发送图标，不提供独立「保存」「代码」按钮；手动保存只保留快捷键，代码导出从请求右键菜单进入。请求头的方法/URL/发送共用一条 30px 高的边框：方法是无边框左段、URL 用 `TextInputBase`（左右 2px，字体走 `urlFont`）、发送/停止是右侧贴边的无底色图标动作（强调色/危险色描线，仅 hover 显示底色）并由容器 `Clip` 裁圆角，焦点时整框边框取强调色；不要拆回三个独立控件。**不要恢复输入防抖自动保存**：编辑只在发送、切换 Request/Tab、关闭标签、关闭应用、OpenAPI 刷新前显式保存；`Editor.Dirty` 只用于提示与这些边界保存。
- JSON 响应（`app.IsJSONContentType`、非 SSE/二进制、已完成）在 `Editor.maybeAutoOpenJSON` 中每个 spool 自动打开一次；用户手动关闭后同响应不再自动打开。
- 响应区固定 Body / Headers / Request 三页签；Headers 同时渲染请求头与响应头，HAR `entry.request.headers`/`_apiX.requestHeadersFullText` 必须保存实际发送头。Request 读取 `Session.Spec()` 并用 `app.FormatHTTP` 展示实际发送内容，HAR 历史读取 request 快照，不要重新拼编辑器原文。
- 二进制响应用 `Snap.FileName`（Content-Disposition/URL/Content-Type 推导），保存/打开走 `ui/binary.go`，复制文件用 `app.CopyFile`。
- 原始行用等宽字体、`SingleLine`、`clipLine`；AGUI 文本用分块 markdown。
- 历史回看只读 HAR；不要假装支持重放。历史 SSE 在 `openHistory` 时解析出 `histEvents/histLineEvent/histModelLines/histAguiRows`，交互与实时 Raw 一致（视图切换、事件高亮、可调高度 JSON 面板）。
- 代码导出（cURL / Raw HTTP）走 `app/curl.go` 的 `FormatCurl` / `FormatHTTP`，输入必须是发送时的 `httpclient.Spec`（已替换环境、合并 Params、注入 Auth），不要拼编辑器原始文本。
- Git 同步走 `app/syncservice.go` + `sync/`：共享仓库只写 `api-z/`，根 README 不生成/不修改。格式 v2：`collections/<id>/collection.json` 明文保存集合名/多级目录/Request ID+名称；`settings.enc` 加密集合/目录 meta（Auth、OpenAPI 等）；`requests/<id>.enc` 每请求一个加密文件；Multipart 文件按内容哈希加密为 `attachments/<sha256>.enc`，请求体存 `@attachment:<sha>/<name>`，拉取时解密到本地 `attachments/<requestID>/` 并改写为本地路径；`env/environments.enc` 加密环境。未变化明文必须复用已有密文；不支持旧版单集合 `.enc`。
- HAR 导入走 `app/har_import.go`：解析 `log.entries` 为 `PortableCollection`，跳过传输层 Header，multipart 文件 part 因 HAR 不含本地路径降级为文本；UI 入口在导入菜单。
- Postman 导入/导出走 `app/postman.go` 的 `PortableCollection`；不要直接改 JSON 或复制 api-x 字段逻辑。formdata 与 Multipart body 双向映射。导入生成新 id，导出保留 `_api_x_id` 供回导/合并；禁用 Header/query 用 `! ` 前缀；auth 为空/inherit 时导出省略。
- 请求右键菜单只保留复制请求/复制 cURL/移动到文件夹/删除；打开用单击，重命名用双击请求行；复制 cURL 走 `app.BuildSpec` + `FormatCurl`，不要另写一套变量/Auth 解析。请求已打开时优先用 `Editor.buildSpec`，确保未保存的 URL/Header/Body/Auth 也进入命令。
- cURL 解析走 `app/curl.go`（sh tokenizer、ANSI-C 引号、常见 flags；`-F/--form` 生成 Multipart body）；UI 在 `ui/curl.go`。标题栏 cURL 图标与树右键「解析 cURL」都直接读取剪贴板最新内容，目标是显式 collection/folder/request 或当前选中的 collection/folder；Request 右键用 `curlTargetForNode` 返回 afterID 插到该请求下方；标题栏入口若选中 Request，则用 `nextSiblingID` + `MoveNodeBefore` 插到该请求下方；无选中时落到当前集合根。cURL 解析失败只用 `c.Toast` 浮动提示，不再写底栏 `r.err`，避免重复。`-F/--form` 已支持，导出时使用 `-F`。
- 图标用 Lucide 描线，集中放在 `ui/icons.go`，通过 `iconButton` / `iconButtonPlain` / `iconMenuButton` 使用；图标按钮必须有 `Label`（读屏）和 `Tooltip`，禁止手写零散 SVG。
- 应用图标源文件 `assets/icon.svg`，`tools/genicon.sh` 用 rsvg-convert 生成 `icon-128/256/512.png`；`main.go` 嵌入 256 图标。不要手改 PNG。
- OpenAPI 解析/合并/导出走 `app/openapi.go` + `app/openapi_store.go` + `app/openapi_export.go`：tag→folder、确定性 ID、`METHOD normalizePath` syncKey。刷新只 upsert，不删除；保留本地 URL/Headers/Params/Body/Auth，只更新 name/method/meta/folder/sort。导出生成 OpenAPI 3.1，保留方法/路径/query/header/body/auth，生成重复 path+method 时用后缀避免覆盖。导入时把 JSON requestBody schema 解析进 `meta_json.openapi.bodySchema/bodyContentType`，Body 区可切换 schema 表单；表单字段修改后写回正文。响应 schema 存 `openapi.responseSchema/responseContentType`，响应完成后由 `app.ValidateJSONSchema` 校验类型/必填/数组项/额外字段，结果进入断言页、CLI 与 JUnit。文件夹 ID 不得跨集合复用。
- MCP 客户端固定使用 `github.com/mark3labs/mcp-go` v1.6.0（协议/版本协商/session/catalog 交给库）；`mcp/session.go` 是边界适配，mcp-go 类型不得进入 SQLite/UI。**MCP 绑定在文件夹**：folder meta 的 `mcp` 存 endpoint/transport/protocol/resolvedVersion/serverInfo/capabilities/refreshedAt，集合 meta 不再存 `mcp`。创建集合内的 MCP 文件夹可填 Bearer 令牌，写进 folder Auth（`app.MergeAuth`）；刷新 401 时提示到「文件夹设置 → 认证」。catalog 只存 `Root.mcpCatalogs[folderID]`（内存），不生成 requests/folders 记录；树用 `rowMCPItem` 渲染虚拟叶子（id 由 folder+syncKey 哈希），点击打开 `Editor.Virtual`（`Save`/`saveEditor`/MRU/session.json 全部跳过），发送仍走 `app.BuildMCPRequestSpec` 注入协议/会话头与 `_meta`，HAR/exchanges 按虚拟 id 记录。MCP 文件夹禁止新增请求、解析 cURL、拖入或作为移动目标；叶子不可拖拽/重命名/删除，右键可「复制 cURL」「复制 JSON-RPC」；删除/解绑文件夹时 `pruneMCPState`/`forgetMCPFolder` 清目录与会话。手动 Request 仍可设 `method=MCP` + endpoint + JSON-RPC body（空 body 报“请求体为空”并给出示例）。
- 请求树滚轮在 `treeWheelScroll` 中按 4 行走（Precise 触控板保留原生像素滚动）；`visibleRows` 必须走 `rowsSignature` 缓存，禁止每帧全量扫描所有 Request/重新排序；修改内存中的请求字段（如方法）后调用 `invalidateTreeRows`。请求名方法列固定 4 字符宽。
- 树/列表选中、hover、空态要有明确视觉；破坏性操作必须二次确认（`ui/tree_actions.go` 的删除弹窗）。
- 窗口为无边框自绘标题栏（`Root.titleBar`，38 DIP）：左侧应用图标 + Api-Z，右侧环境级联菜单/设置与窗口按钮；整条 `DragWindow`。窗口底色用 `WindowBackgroundColor(themePrefs)`，圆角半径用 `WindowCornerRadius`。macOS/Windows 由 mygo 原生裁剪；Linux 无原生支持，`main.go` 以 `Transparent: WindowRoundsInView()` 创建窗口，`Root.View` 用 `WindowContentRadius` + `c.Root().ClipInset` 裁剪根节点，最大化/全屏时不裁剪（`WindowContentRadius` 返回 0）。
- 环境切换走 `ui/env_menu.go`：按钮显示 `标签 | 环境名`，弹出两级菜单（左标签、右环境），不要退回平铺 `ui.Select`；无环境和“管理环境…”放在左列底部；不再在标题栏重复放环境管理图标。
- 主窗口用 `StateKey: "main"` + `windowStateStore` 恢复位置/大小/最大化；`session.json` 只存 `lastRequest`，`recent.json` 存最近 Request 的 MRU（最多 50）；打开/切换/关闭 Tab 后调用 `rememberActiveRequest`，缺失时保持空白态。
- 启动恢复/全局搜索/Tab 切换时必须调用 `focusRequest`/`revealRequestInTree` 展开并滚动；从左侧树单击打开 Request 不得设置 `Root.reveal`，也不能因已有 Tab 的 openRequest 分支而滚动。
- 树 CRUD 走 `app/store_crud.go`；UI 动作/弹窗在 `ui/tree_actions.go`，不要直接拼 SQL。
- 请求保存不要 `reloadTree()`：`app.Store.SaveRequestVersion` 返回 `updated_at`，`Root.refreshRequestRow` 原地更新树行并失效 rows cache。只有增删/移动/导入/同步/刷新等结构变化才全量 reload。
- `reloadTree()` 会 `reconcileEditors()`：干净、无活动流的标签按 `updated_at` 从 DB 重载；Dirty 或正在运行的请求保留内存。
- 集合/文件夹设置走 `ui/node_settings.go` + `Store.UpdateNodeMeta`：Auth 用 `app.MergeAuth`，OpenAPI 绑定用 `app.SetCollectionOpenAPI`（保留 auth/color 等其它 meta）；设置弹窗不要直接改数据库。
- 设置弹窗（`ui/settings.go`）仍是内嵌 `ui.Modal`，不另开窗口；右下角关闭复用标题栏红灯 `trafficLightButton`（红点，悬停显示叉、提示「关闭设置」）。
- 集合/文件夹 Auth 的密文字段统一用 `(*Root).authFieldInput`（眼睛 + 复制图标），不要各写一套；文件夹 meta 的 `description` 由设置「说明」页写入（`app.SetFolderDescription`），树中文件夹行通过 `Tooltip` 展示，别渲染成额外行。
- 左侧集合 Tab 由 `ui/collection_tabs.go` 管理：`Root.activeCollection` / `colMRU`，树只渲染当前集合；Tab 放不下时保留最近使用项，其余进「更多集合」下拉。新增集合/导入/OpenAPI 刷新/打开其他集合的请求后必须调用 `activateCollection`。
- 切换编辑器 Tab（点击/Ctrl+Tab/关闭后激活相邻 Tab）前先保存当前 Editor，并调用 `Root.focusRequest`：切集合、选中 Request、展开并滚动树。
- 请求 Tab 自带关闭图标；标签右键与标签条空白处右键提供「关闭其他」。运行中的请求（HTTP `Session.Running()` 或 WS 连接中/打开/关闭中，见 `editorHasActiveStream`）拒绝关闭，`closeTabAt` 返回 false 时用 `c.Toast` 提示；批量关闭走 `closeOtherTabs` 保留运行中的标签，且关闭动作延迟到标签条构建结束后执行，避免边遍历 `r.tabs` 边修改。
- 多标签最近切换用 `Root.mru`：`Ctrl+Tab` 打开最近请求浮窗（最多 20 个），连续 Ctrl+Tab/Shift+Ctrl+Tab 移动选择，松开 Ctrl、Enter/点击打开；`recentOverlay` 与全局搜索复用 `requestResultRow`；全局搜索用 `Ctrl+K`，匹配请求名/URL/方法/Params/Body；空查询显示 `Root.mru` 中的最近请求，队列上限 50、持久化到 `<config>/recent.json`，打开/发送请求都会 `touchMRU`；从搜索结果打开请求后必须调用 `revealRequestInTree`。
- URL 输入用 `ui/url_input.go` 在 `{{var}}` 下绘制主题强调色底纹并用强调色重绘变量文字；仅在文本未超出输入框时绘制，光标位于变量内时跳过该变量，避免横向滚动/光标遮挡。
- 主题：MyGo 每帧都会把 Context 主题重置为桌面默认，`applyTheme` 必须每帧 `SetTheme`，不能用 themeKey 跳过；themeKey 只用于 SetZoom 与原生窗口底色。配色方案在 `ui/theme_schemes.go`（default/ocean/forest/warm/slate/midnight/lavender/sakura/mint/contrast/custom），custom 用 `theme.json` 的 `customLight`/`customDark` 覆盖；未显式选强调色时由 `schemeAccentFor` 取方案建议色，显式 `accent` 优先。
- 变量补全：URL/Headers 用 `ui.Popover` + `Element.TextSelection/SetTextSelection`；Body 用 `editor.OnCompletion`。插入格式统一 `{{key}}`，不要在每个输入框里各写一套。
- 字体：`theme.json` 的 `treeFont/treeFontSize` 只作用于左侧请求树；`bodyFont/bodyFontSize` 作用于请求 Body 编辑器、响应 Raw/Model、JSON/事件编辑器；`urlFont/urlFontSize` 只作用于请求区 URL 地址栏；空字体/0 字号走默认。设置里的字体输入统一走 `ui/settings.go` 的 `fontPicker`：`ui.ComboboxBase` + `ui.FontFamilies()`（结果缓存一次），点击箭头或输入时弹出可搜索的系统字体列表，等宽字体优先并标注「等宽」，但仍允许直接输入任意字体名；字体页「预览」固定在最上方。
- 主题/字体/缩放/GPU 渲染/快捷键：持久化到 `<config>/theme.json` / `keymap.json`；关闭 GPU 时 `main` 在首帧前设 `MYGO_GPU=0`，重启生效；`theme.json` 含 `mode`/`accent`/`font`/`scale`/`scheme`/`radius`/`customLight`/`customDark`（百分比），字体用 draft 字段避免逐键 trim，缩放走 `Context.SetZoom`；动作表在 `ui/keymap.go`，不要在 View 里散写 `c.Shortcut`；树行焦点用 `Root.treeFocusID`，删除快捷键仅在焦点行与选中请求一致且未聚焦文本输入时生效。录制用 `detectChord`（`Context.KeyDown` + `Modifiers`），冲突时删除旧绑定。
- 不要用缓存跳过 `SetTheme`：MyGo 每帧重置主题，`applyTheme` 每帧重设；`themeKey` 只控制 SetZoom 和窗口底色。强调色必须是 `#rrggbb`。
- 环境管理器编辑的是 `Root.envDraft` 深拷贝，按「保存环境」才 `Clean()` 落盘；不要在视图里直接改 `Root.env`。
- 树节点移动走 `Store.MoveNodeTo`（请求/文件夹，跨集合/层级）；拖拽插入走 `Store.MoveNodeBefore`。文件夹移动必须同步子树的 `collection_id`，并阻止移入自身/子树。UI 在 `ui/move.go` / `ui/tree_drag.go`。
- 拖拽目标规则：文件夹/请求可拖入集合根或文件夹；文件夹之间可上下排序，请求之间可上下排序；文件夹不能与请求混排（树显示文件夹在前）。
- 新增组件先看 db-g 的 `ui/` 实现（sidebar/tabs/result/settings），保持交互一致。

## 测试

- **能用 `ui.NewTester` 就别开真窗口**：
  ```go
  tt := ui.NewTester(root.View, 1200, 800)
  tt.Frame()
  tt.HasText("200 OK")
  tt.Click("发送")
  ```
- UI 测试不碰真实配置：`app.PathsAt(t.TempDir(), t.TempDir())`。
- HTTP/SSE 测试用 `httptest`；AG-UI 断言消息、工具调用、中断、事件计数。
- 性能回归（`make perf`，带预算断言）：`TestRootAguiLargeFramePerf`（600KB AGUI 单帧 p50 ≤ 16ms，200 帧采样以压住频率波动）、`TestRootAguiStreamingFramesPerf`（流式 frame p90 ≤ 16ms）、`TestSessionManyEventsPerf`（10k 事件）、`TestRequestRefreshRowPerf` / `TestRequestSavePerf` / `TestTabSwitchPerf`（切换只测内存 Tab 模型，主动关闭 recent/session 落盘）。报告在 `<config>/perf/`，`make perf-ui` 写 `<config>/perf-ui/`。
- 树刷新/性能：`TestSaveEditorRefreshesTreeRow`、`TestReloadTreeReconcilesCleanEditor`、`TestRequestRefreshRowPerf`、`TestRequestSavePerf`、`TestTabSwitchPerf`、`TestOpenAPIRefreshUpdatesCleanEditorAndAddsEndpoint`。
- 树 CRUD：`TestStoreTreeCRUD`（级联/复制/排序）与 `TestTreeCreateRenameDelete`（真实 UI 流程）。
- HAR：`TestParseHARCollection`、`TestHARImportUI`。
- Postman：`TestPostmanImportExport`（字段/auth/禁用项/回导）与 `TestPostmanImportExportUI`（文件导入/导出）。
- 环境：`TestEnvironmentManager`（新增/变量/保存）与 `TestEnvironmentManagerDeleteActive`（删除当前环境）。
- 移动：`TestStoreMoveNodeTo`（跨集合/子树更新/环检测）、`TestStoreMoveNodeBefore`（插入排序）、`TestMoveRequestToFolderUI` / `TestMoveFolderHidesSubtreeUI` / `TestDragRequestIntoFolderUI`。
- URL 输入用 `ui/url_input.go` 在 `{{var}}` 下绘制主题强调色底纹并用强调色重绘变量文字；仅在文本未超出输入框时绘制，光标位于变量内时跳过该变量，避免横向滚动/光标遮挡。
- 主题：MyGo 每帧都会把 Context 主题重置为桌面默认，`applyTheme` 必须每帧 `SetTheme`，不能用 themeKey 跳过；themeKey 只用于 SetZoom 与原生窗口底色。配色方案在 `ui/theme_schemes.go`（default/ocean/forest/warm/slate/midnight/lavender/sakura/mint/contrast/custom），custom 用 `theme.json` 的 `customLight`/`customDark` 覆盖；未显式选强调色时由 `schemeAccentFor` 取方案建议色，显式 `accent` 优先。
- 变量补全：`TestFindVarPrefixInsert`（前后缀/光标）、`TestVariableAutocompleteUI` / `TestVariableAutocompleteTextArea`（弹出/点击插入）、`TestVariableAutocompleteBodyEditor`（编辑器 completion）。
- 请求用例：`TestRequestCasesRoundTrip`、`TestEditorCasesSaveAndApply`、`TestRequestCasesUI`。
- Cookie：`TestClientCookieJar`、`TestCookieManagerUI`。
- 代理：`TestManualProxyRoutesRequest`、`TestProxyNoProxyBypass`、`TestSetProxyConfigValidation`、`TestProxySettingsUI`、`TestProxyPrefsRoundTrip`。
- 设置：`TestChordParseFormat`、`TestResolveTheme`、`TestSettingsThemeAndKeymap`、`TestThemeResetsToSystem`。
- OpenAPI：`TestParseOpenAPI`、`TestNormalizeOpenAPIPath`、`TestMergeOpenAPIPreservesLocalEdits`、`TestRefreshOpenAPICollection`、`TestOpenAPIExportBasic`、`TestOpenAPIImportAndRefreshUI`、`TestOpenAPIImportDialog`、`TestOpenAPIExportUI`、`TestOpenAPIRequestBodySchemaStored`、`TestOpenAPIBodySchemaFormUI`。
- Schema：`TestValidateJSONSchema`、`TestRunCollectionResponseSchema`。
- cURL：`TestParseCurlBasic`、`TestParseCurlAnsiCAndContinuation`、`TestParseCurlAuthCookieGet`、`TestParseCurlJSONMode`、`TestParseCurlErrors`、`TestCurlImportUI`、`TestCurlDialog`。
- JSON 树：`TestJSONTreeResponseView`、`TestBuildJSONTreeTruncationLimit`。
- 断言：`TestEvaluateAssertions`、`TestResponseAssertionsUI`。
- CLI runner：`TestRunCollectionAssertions`；`api-z run` 输出 JSON/JUnit，失败返回非零退出码；MCP 请求暂跳过。
- MCP Server：`TestMCPAuthAndReadTools`、`TestMCPSendRequest`、`TestMCPPermissionDenied`、`TestMCPServerSettingsUI`、`TestMCPSendRequestUsesUITab`。
- MCP Client：`TestSessionCatalogHTTP`（mcp-go mock server）、`TestMergeMCPCatalog`、`TestBuildMCPRequestSpec`、`TestMCPFormTypes`、`TestParseMCPMessage`、`TestMCPImportCatalogAndCall`、`TestManualMCPRequest`、`TestMCPLegacySessionCallAndCurl`、`TestCollectionMCPBindingSettings`。
- 修 bug 先写失败测试再改；不要用“看起来对”代替验证。
- 测试不要依赖用户真实数据目录、网络或当前时间。

## 日志与脱敏

- `app.LogInfo/LogWarn/LogError(tag, msg, kv...)`；tag：`startup` `migrate` `har` `conn` `exec` `panic`。
- URL 入日志前用 `app.RedactURL`；`Authorization`/`Cookie`/密码永不入日志。
- 日志写入失败不能影响调用方。每个请求在 `Session.Start` / `OnDone` 记录 method、`RedactURL` 后的 URL、status、duration、bytes、SSE events；panic 用 `app.LogPanic` 记录堆栈。
- 崩溃兜底：后台 goroutine 用 `app.SafeGo(tag, fn)`；请求 goroutine 捕获 panic 后调用 `finishPanic`；UI View/启动回调 panic 记录到日志并显示兜底提示，不要静默吞异常。

## 提交与文档

- 提交信息中文，Conventional Commits：`feat: / fix: / perf: / ui: / docs: / chore:`；一次提交只做一件事。
- 版本号只有一个来源：`version/version.go` 的 `buildVersion`，构建时用 `-ldflags "-X api-z/version.buildVersion=<tag>"` 注入（Makefile 取 `tools/version.sh`，发布 CI 取标签）。`-version`、设置「关于」、HAR creator、MCP 客户端 `clientInfo` 与对外 MCP Server 都读 `version.String()`；禁止在别处写死版本字符串或再用 `api-z/app.buildVersion`。
- **不要提交**：编译产物 `api-z`、`.idea/`、日志、`*.db`/`*.db-shm`/`*.db-wal`、`request/` 运行时 artifacts、HAR/spool 测试输出。
- 完成一个阶段同步 `Readme.md` 功能清单与 `Roadmap.md` 状态/实测数字。
- 设计/计划放 `Roadmap.md` 或 `docs/`；不要只写在聊天里。

## 当前已知限制（不要当成已实现）

- 代理 UI、Multipart 大文件同步（当前整文件读入内存）。
- JSON 树：`TestJSONTreeResponseView`、`TestBuildJSONTreeTruncationLimit`。
- 断言：`TestEvaluateAssertions`、`TestResponseAssertionsUI`。
- CLI runner：`TestRunCollectionAssertions`；`api-z run` 输出 JSON/JUnit，失败返回非零退出码；MCP 请求暂跳过。
- MCP Client：已支持 Streamable HTTP 的 mcp-go catalog（Tools/Resources/Prompts）与原始 JSON-RPC 调用；参数表单、协议日志、集合设置编辑、stdio、旧 HTTP+SSE、OAuth、MRTR 仍待补。
- MCP Server（对外）：`mcpserver/` + `ui/mcp_server.go`；配置 `<config>/mcp-server.json`，默认关闭、只绑回环、Bearer token；Read/Execute/Secrets 权限；`send_request` 通过 ui.Root 的 Control 回调复用现有 Session（可见响应），headless mcpserver 测试走 `app.RunOne`；`open_request` 走 UI；不开放写/文件/SQL/命令。
- WebSocket 第一版已支持文本/二进制摘要/心跳/Snippets；二进制保存、自动重连、历史、CLI 仍待补。
- 工作流/断言/变量提取、压测。
- 历史回看只读，不能重新执行或对比。

## 新增功能检查表

- [ ] 数据：是否需要迁移/SQLite 字段？是否只读源数据？
- [ ] 性能：是否引入全量字符串、每帧重算、超大单行/单篇布局？
- [ ] 并发：后台结果是否回投 UI 线程？Session 锁内是否做 IO？
- [ ] UI：颜色是否取主题？空态/只读原因是否可见？
- [ ] 测试：是否有 headless/httptest 覆盖？是否使用临时目录？
- [ ] 文档：`Readme.md`/`Roadmap.md` 是否同步？
- [ ] 全过：`make test && make vet && gofmt -l .`
