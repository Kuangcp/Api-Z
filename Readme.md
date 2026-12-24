# Api-Z

Go + [mygo](https://github.com/egoist/mygo) 的本地优先 API 调试客户端，替代 [api-x](https://github.com/Kuangcp/api-x)（Kotlin + Compose Desktop）。

面向 Spring Boot / Spring AI / AgentScope / MCP 调试：HTTP、SSE、AG-UI 流式响应、集合/环境、认证继承、HAR 历史。
设计与阶段见 [`Roadmap.md`](Roadmap.md)。

## 截图

<p align="center">
  <a href="docs/snapshots/Snipaste_2026-11-19_00-31-42.png">
    <img src="docs/snapshots/Snipaste_2026-11-19_00-31-42.png"
         alt="Api-Z 主界面：左侧集合树与请求编辑，右侧 JSON 响应" width="100%">
  </a>
</p>

<table>
  <tr>
    <td width="25%" valign="top">
      <a href="docs/snapshots/Snipaste_2026-11-19_00-41-54.png">
        <img src="docs/snapshots/Snipaste_2026-11-19_00-41-54.png"
             alt="Api-Z SSE 流式响应：Model 视图与事件统计" width="100%">
      </a>
    </td>
    <!-- 每行 4 列；补截图时把新的 <td> 放在这一行里。 -->
    <td width="25%"></td>
    <td width="25%"></td>
    <td width="25%"></td>
  </tr>
</table>

## 为什么

api-x 在 600K+ SSE / AGUI 响应上受 Compose 的全量文本重建限制。Api-Z 把数据通路改成：

- 每请求 goroutine + `context` 取消，多请求状态隔离。
- SSE 每行只解析一次，AG-UI 状态 O(delta) 更新。
- 原始字节落盘，列表按行虚拟化；AGUI 文本按块渲染，不再整篇布局。
- 单二进制、无 JVM/Skiko 基线。

实测（headless，Linux）：

| 场景 | 结果 |
|---|---|
| 10,000 个 SSE 事件解析 | 81ms |
| 600KB AGUI 文本，单帧渲染 | 中位 1.37ms / 最大 1.84ms |
| 536 个真实请求迁移 | 3 集合 / 59 文件夹 / 536 请求 / 100 artifacts |

## 构建与运行

```bash
make build      # CGO_ENABLED=0 go build -trimpath -o api-z .
make run
make test
make vet        # go vet + go tool mygo vet .
make ci         # gofmt + vet + test（与 GitHub Actions 同一入口）
make perf       # 无头性能基准（预算断言，报告写 <config>/perf/）
make perf-ui    # 真实窗口帧渲染压测（报告写 <config>/perf-ui/）
make perf-diff A=旧.json B=新.json   # 并排对比两份报告
```

性能基准由 `metrics` 报告 + `ui/perf_*_test.go` 门槛组成：`make test` 跳过 `*Perf`/`*FrameBudget`，只有 `make perf`（`API_Z_PERF=1`）执行并因超预算返回非零；`-perf-ui -perf-duration 15s` 用真实窗口渲染 600KB AGUI 响应。`perf-diff` 默认把 p50 ±5%（按多轮/分段抖动自适应，封顶 15%）、p95 ±20%、p99 ±25%、分配 ±5%（封顶 20%）视为噪声；`ARGS=-c,-f` 时显著变慢会退出非零，适合作为门禁。

发布由 `v*` 标签触发 GitHub Actions，构建 Linux/Windows 安装包与签名更新清单；
步骤、密钥与产物说明见 [`docs/release.md`](docs/release.md)。

只读演练迁移 api-x 数据：

```bash
go run . -migrate \
  -api-x-home ~/.local/share/api-x \
  -data-dir /tmp/api-z-smoke \
  -config-dir /tmp/api-z-smoke-config
```

数据目录：Linux `~/.local/share/api-z`，Windows `%APPDATA%\api-z`，macOS `~/Library/Application Support/api-z`。
可用 `-data-dir` / `-config-dir` 或 `API_Z_DATA_DIR` / `API_Z_CONFIG_DIR` 覆盖。

## 功能（当前）

- 集合 / 文件夹 / 请求树：集合以左侧 Tab 切换，超出宽度时保留最近使用的几个、其余收进下拉菜单；顶部应用图标 + 集合 Tab 条右侧（「更多集合」旁）的侧栏切换图标，可隐藏/显示整个左侧树（隐藏后右侧占满窗口、顶栏出现显示按钮）；搜索、展开、键盘/鼠标选择；新建集合/文件夹/请求、重命名、复制请求、上移/下移、移动到文件夹（跨集合/层级）、拖拽排序/拖入文件夹、级联删除（二次确认）。
- 请求编辑（左）/ 响应（右）左右分栏；请求可保存多组用例（方法/URL/Header/Params/Body/Auth），一键应用；编辑内容不在输入时自动落盘；发送、切换 Request/Tab、关闭标签或应用时保存。发送按钮为图标，无独立保存/代码按钮。方法（窄幅无边框下拉）、URL（`{{变量}}` 强调色文字/底纹高亮）、Params 表格与地址栏 URL 双向绑定（URL query 自动解析、启用开关、增删行；禁用行存 `params_text` 不发送）、Headers 文本/表格切换（启用开关、增删行、`! ` 禁用）、Body（JSON/表单/Multipart/XML/无类型；表单为 Key/Value 表格，发送时按 `application/x-www-form-urlencoded` 编码；Multipart 表格的 Value 以 `@` 开头选择本地文件，cURL `-F` 可导入导出；无 Body 时保留正文但禁用编辑且不随请求发送、JSON 格式化、高亮编辑器）、Auth（inherit/noAuth/bearer/basic/apikey/jwt/cookie，API Key 位置选择与继承提示；Token、密码、API Key 支持显示明文、一键复制）。
- 环境变量 `{{name}}` 替换、环境切换（标题栏 `标签 | 环境名`，标签→环境两级级联菜单，支持无环境/管理环境）、集合/文件夹/请求级 Auth 继承；支持 Cookie、Bearer、Basic、API Key、HS256 JWT 生成。
- 环境语义色：按名称自动标记 local/dev 蓝、test/staging 绿、prod/生产 红；环境管理器可选手动颜色或自定义 `#rrggbb`，选择器文案跟随。
- 环境管理器：多环境、tag 分组、变量增删改、设为当前；保存后立即用于替换。
- 变量补全：URL/Headers 输入 `{{` 弹出当前环境变量，Body 编辑器用 completion 菜单；插入 `{{key}}` 并保留光标。
- Cookie 管理（全局共享，持久化到 `cookies.json`；设置→请求可查看/新增/编辑/删除/保存；仅 Auth 选择 Cookie 时按目标域名自动携带并保存会话 Cookie）；Multipart 上传显示进度；发送 / 取消 / 120s 超时；状态码、耗时、大小、TTFT、TPOT、SSE 事件数；请求树显示运行中 Spinner；编辑不在输入时自动落盘；发送、切换 Request/Tab、关闭标签或应用时保存。
- 响应：Body / Headers / Request 三页签（Headers 同时展示请求头与响应头，并随 HAR 历史保存；两段表格可拖拽选中/全选/Ctrl+C 复制，段标题旁复制按钮整段复制为 `Name: value` 行，请求/响应头各自独立选区）；Raw（虚拟化、自动跟随末尾；SSE 事件行显示小号 `HH:mm:ss.SSS` 时间戳与 payload（不显示 `data:` 协议前缀），事件间空行不占显示行；响应完成后保持跟随末尾，`Ctrl+F` 在响应区右上角打开浮动搜索条（命中计数、Enter 下一个 / Shift+Enter 上一个、↑/↓ 与关闭图标、Esc 退出），搜索跟随当前视图：Raw 搜原始行、Model 搜提取文本、AGUI 搜卡片内容（实时与历史），命中的行/卡片高亮（当前命中更重；AGUI 工具卡片命中加边框）；点击事件高亮并在底部弹出可拖动高度的详情抽屉（复制/关闭为图标；JSON 事件格式化展示，非 JSON 显示原始 payload））、Model（自动识别 OpenAI Chat/Completions、Responses API、Anthropic Messages 的文本 delta 与顶层 `content`，不混入工具参数/思考事件；设置 → 响应 → SSE 的多个 JSONPath 提取路径（每条可加备注名，同一事件按顺序拼接）对全部请求与历史 Model 生效；Alt+Z 或状态栏右侧折行图标（强调色=开、灰色=关）切换自动折行）、AG-UI / Agent（AG-UI 文本/工具调用/推理/中断卡片、interrupt 自定义 UI、MESSAGES_SNAPSHOT 完整还原；兼容 OpenAI Chat Completions、Responses 与 Anthropic Messages 原生 SSE 的文本、思考与并行工具调用分片；后续请求 body 中的 `tool_call_id`/`tool_use_id` 工具结果会回填到原请求的工具卡片，并持久化到 SQLite，历史回看重开仍能看到；响应工具栏显示 Token 输入/输出/总计，悬停可看缓存命中与推理 token）、视图自动选择（SSE 按前 5 个事件的格式自动切到 Raw/Model/AGUI；用户先手动切换则保留用户选择）、Model Markdown 渲染（SSE Model 视图点高亮的 Markdown 图标切换，1KB 分块，历史 Model 同样支持；Model 视图下工具栏复制按钮复制提取后的文本而非原始事件）、JSON 美化（Content-Type 为 JSON 时默认自动打开，每个响应只自动展开一次，手动关闭后不再弹；响应断言在完成后自动评估（状态码/Header/Body/JSONPath/耗时，以及 Agent 工具序列/工具数/Token/运行状态），工具栏显示通过数，Body 下方「断言」页查看详情；支持文本/折叠树切换、后台解析、展开/收起全部与 5 万节点上限；Shift+滚轮可横向平铺查看 Raw/Model/Request/JSON 树长内容）；Request 展示实际发送快照并支持复制；二进制响应可推导文件名、保存到文件或用系统程序打开；图片响应（`image/*`）在按钮下方直接渲染预览（最大 720 DIP，超过 64 MB 不解码）。
- Run 时间线：按 `X-Thread-Id`/`X-Run-Id`、请求体 `threadId`/`conversation_id`/`session_id`、AG-UI `threadId` 与 OpenAI Responses `previous_response_id` 分组；SSE 响应区新增「Run」视图，按请求顺序展示状态、耗时、Token 与工具序列；每个工具步骤可跳转到对应请求的 AGUI 工具卡片并高亮/滚动定位，请求行可一键打开；run 键写入 HAR 与 `exchanges`，历史响应也可查看该 run 的请求级时间线；工具的步骤级跳转在实时与历史 Run 视图中都可用。
- 成本估算：设置「成本」页按模型配置每 100 万 token 的输入/输出/缓存单价，保存到 `<config>/pricing.json`；实时响应、历史、Run 视图以及 `api-z run` JSON/JUnit/MCP 结果都会显示估算成本，悬停可看输入/缓存/输出拆分。模型名先精确匹配，再按最长前缀匹配。
- Fixture 回放：响应工具栏 Fixture 菜单把已完成的 SSE 响应按事件相对时序保存到 `<data>/fixtures/`，并可从最近列表回放；回放复用 Session/SSE/AGUI/usage/断言链路，不发真实请求，HAR 与历史照常写入。
- WebSocket 调试：方法选 `WS`，支持 `ws://`/`wss://`、子协议、压缩、Origin、环境/Auth/Cookie/代理；连接后按标签独立保持，消息时间线虚拟化并支持横向滚动（Shift+滚轮或底部滚动条）对照长 JSON 内容，支持多行文本发送（1–6 行自动增高）、应用心跳与协议 Ping/Pong；工具栏用插座图标连接/断开，并可一键隐藏心跳与 Ping/Pong 帧；异常断开时在连接图标左侧显示关闭码，悬停查看原因；选中消息后文本 JSON 自动格式化高亮；输入框右侧历史按钮按当前 Request 保存最近 100 条发送内容，双击填入，支持单条删除与两次确认清空；全局片段（Snippets）按标签筛选填入。
- 对外 MCP Server（第一版）：设置→MCP Server 开启，Streamable HTTP + Bearer token，默认只读；AI 可读上下文/集合/请求/历史/环境元数据，开启 execute 后可发送 HTTP/SSE 请求、运行集合、打开请求；响应正文、Header、Auth、环境值需 secrets 权限；默认回环绑定。
- 多标签，每个标签独立的编辑与流式响应状态；标签自带关闭图标，标签或空白处右键可「关闭其他」（运行中的请求保留）；切换 Tab 时左侧树自动切到对应集合并定位 Request；`Ctrl+Tab` 打开最近请求浮窗（最多 20 个），按住 Ctrl 可连续 `Ctrl+Tab` / `Shift+Ctrl+Tab` 切换，松开 Ctrl、Enter 或点击打开；`Ctrl+K` 全局搜索请求名 / URL / 方法 / Params / Body（空查询默认展示最近使用的 50 个 Request；`↑`/`↓` 选择候选，`Enter` 打开，鼠标点击同样可用）。
- 启动恢复上次打开的 Request：自动展开所属集合/文件夹路径并在左侧树滚动定位；请求不存在则显示空白态。同时恢复主窗口位置/大小/最大化。
- 无边框窗口 + 自绘顶栏（左侧集合栏通顶，右侧顶栏含应用图标、环境级联切换、命令面板入口、cURL 导入/设置与红绿灯窗口控制；整条可拖动/双击最大化），窗口底色随主题，整窗 1px 主题浅色边框，圆角跟随主题设置（透明无边框窗口原生裁剪内容，最大化/全屏时恢复直角）。
- 设置：请求超时（首字节读超时 + 完整请求超时，支持长 AI SSE）、网络代理（跟随系统/直连/HTTP(S) 手动代理与 no_proxy）、主题（跟随系统/浅色/深色 + 默认/海洋/森林/暖阳/石板/午夜/薰衣草/樱花/薄荷/高对比配色 + 自定义浅深配色与方案强调色 + 圆角 + 预设/自定义强调色）、界面字体与 90–125% 缩放（系统字体可搜索下拉、也支持手填字体名）、左侧请求树独立字体/字号、URL 地址栏独立字体/字号、请求与响应 Body 独立字体/字号、WebSocket 消息独立字体/字号（默认 13）、GPU/CPU 渲染切换（关闭 GPU 重启生效，规避部分 Linux/X11 驱动黑屏闪烁）、快捷键可改键（录制、冲突替换、恢复默认），落盘 `theme.json` / `keymap.json`。
- 图标：设置/新建集合/导入/清空/环境管理等使用 Lucide 图标按钮；应用图标为 `assets/icon.svg` 生成的 Z 图标（256/512 PNG）。
- 默认快捷键：`Ctrl+Enter` 发送、`Ctrl+S` 保存、`Ctrl+F` 响应搜索、`Ctrl+K` 搜索、`Ctrl+Tab` 最近切换、`Ctrl+N` 新建请求、鼠标中键 从剪贴板导入 cURL、`Ctrl+W` 关闭标签、`Ctrl+D` 删除树中选中的请求（需树行有焦点）、`Ctrl+,` 设置。
- CLI：`api-z run` 复用设置中的代理配置；`api-z run --collection <名称/ID> [--request <名称/ID>] [--env <环境>] [--json report.json] [--junit report.xml]`，执行集合请求、断言与变量提取并返回 CI 退出码。
- 日志：每次请求记录方法、脱敏 URL、状态、耗时、字节数、SSE 事件数；协程/UI panic 带堆栈写入日志，UI 渲染异常显示兜底提示而非直接退出。
- HAR 落盘与最近 10 次历史回看，历史菜单首项可清空当前请求的全部历史（二次确认，连同 HAR 缓存删除）；支持导入浏览器 HAR 为集合（方法、URL、Header、postData；文件 part 降级为文本）；已收到响应头后手动取消的请求也会保存部分响应与事件，HAR 标记 `cancelled`，历史 SSE 同样支持 Raw/Model/AGUI 切换、事件行高亮与可调高度 JSON 详情。
- api-x 只读识别 + 一次性迁移（SQLite、environments.json、response artifacts）。
- 导入：Postman Collection v2.1、OpenAPI、HAR、cURL、MCP；导出：Postman Collection v2.1、OpenAPI 3.1、cURL。Postman v2.1 导入/导出：嵌套文件夹、根请求、auth、禁用 Header、raw/urlencoded/formdata body、query/params、集合变量与描述；保留 `_api_x_id` 便于回导。
- cURL 导入/导出：标题栏 cURL 图标或集合/文件夹/Request 右键「解析 cURL」直接读取剪贴板最新命令并创建请求（Request 右键建在其下方；选中 Request 时插到该 Request 下方；选中文件夹则建在其下；否则建在当前集合根）；手动粘贴对话框仍保留；支持 `-X/-H/-d/-u/-b/-A/-e/-G/-F/--form/--form-string/--json`、`$'...'` 与续行。导入创建的请求默认 Auth=`noAuth`，避免继承集合/文件夹认证并与 cURL 自带 `Authorization` 头重复。请求树右键提供「复制 cURL」「复制 HTTP」，MCP 目录项右键同样可「复制 cURL」；已打开编辑器时使用当前未保存内容，均已应用环境变量、Params 与 Auth。
- Git 同步：设置「同步」页配置仓库/分支/SSH 私钥；集合结构（名称/目录/Request ID 与名称）以明文 `collection.json` 写入共享仓库，集合设置与每个 Request 内容分别加密（`settings.enc`、`requests/<id>.enc`），Multipart 附件按内容哈希加密为 `attachments/<sha256>.enc`，环境加密，全局 Snippets 一文件一条并加密（`snippets/index.json` + `snippets/<id>.enc`）；未变化文件复用原密文，克隆/拉取/合并后导入、提交先合并再推送。仓库根目录 README 不由本应用生成或修改，可与 db-g 共用同一仓库。
- OpenAPI 导入/刷新/导出：`tags` → 文件夹、path/operation → 请求，支持 servers/环境变量 root、query/header 参数、JSON/multipart 示例；刷新按请求 ID / `METHOD + normalized path` / operationId 合并，保留本地 URL/Headers/Params/Body/Auth，路径参数填了具体值也不会新增副本；复制请求或跨集合移动会解除 OpenAPI 绑定；不删除服务端已移除的接口；集合右键可导出 OpenAPI 3.1（方法、路径、query/header 参数、常见 body、tag、有效 Auth）；导入的 JSON 请求体保留 schema，可在 Body 区切换「Schema 表单」编辑。
- MCP 调试（HTTP）：在集合内新建文件夹并绑定 Streamable HTTP 地址（可填 Bearer 令牌，写入文件夹 Auth），自动握手/版本协商并把 Tools/Resources/Prompts（含 templates）以内存虚拟叶子渲染在该文件夹下；叶子不生成 Request 记录、只存在于内存（重启后需重新刷新），不可拖拽/重命名/删除，MCP 文件夹也不接受新增请求或拖入；也支持手动新建 Request、把 method 设为 `MCP`、填写 endpoint 与 JSON-RPC body；工具/提示词支持 inputSchema 参数表单并与 JSON body 双向同步；响应提供 MCP 消息时间线（通知/结果/错误/需要输入，可查看 JSON）与 Raw 切换，`input_required` 可直接编辑 inputResponses/requestState 并重试；可编辑原始 JSON-RPC，发送复用现有 HTTP/SSE Session、HAR、取消与历史；文件夹设置可修改 endpoint/协议；文件夹右键可刷新 MCP 目录并查看 JSON-RPC 协议日志；启用现代 `2026-07-28` 无会话协议并兼容 `2025-11-25` 旧版会话。
- 集合/文件夹右键「设置…」：配置 Auth（inherit/noAuth/bearer/basic/apikey/jwt/cookie，密文字段带显示/复制图标）与集合级 OpenAPI 地址/root 来源（servers 主域名或 `{{env}}` 环境变量），留空地址可解绑；文件夹另有 MCP 与「说明」页，说明文字悬浮文件夹时以 tooltip 展示。
- 安装与更新：Release 提供 Linux 归档（含 `install.sh`，装到 `~/.local/api-z.app`）、Deb/RPM 与 Windows 安装包；应用内置 mygo 签名自动更新，设置「关于」页可查看版本并手动检查更新，`-version` 输出发布标签注入的版本。

## 数据兼容

- 迁移只读打开 api-x 的 `collections.db`，不修改源目录。
- api-z 使用自己的 `api-z.db`（WAL）与 `request/<id>/response/*.har`。
- `environments.json` 与 api-x 同构；请求 `meta_json` 的 `auth` 语义保持一致。
- 迁移幂等：已有 `migrated_from` 时跳过；目标库非空时拒绝覆盖。

## 分层

```text
main.go -> ui -> app -> httpclient
```

- `httpclient/`：请求规格、`net/http` 执行器、SSE 解析、AG-UI 状态机、JSON delta 提取。
- `app/`：路径/日志、SQLite、迁移、环境/auth/URL、Session（spool + 行索引 + HAR）。
- `ui/`：mygo 视图层；请求编辑器、虚拟化响应列表、AG-UI 分块渲染、历史。

## 已知限制

- 原始超长行（>4096 字节）只显示截断，复制仍为全文。
- 暂无：SOCKS 代理、MCP stdio/旧 HTTP+SSE/OAuth、工作流/压测、OpenAPI 请求体表单编辑；Multipart 文件通过流式 part 上传；Request/HAR 显示 parts 摘要而不是二进制；Multipart 附件随 Git 同步加密传输并落到本机附件目录。
- AG-UI 的 `MESSAGES_SNAPSHOT` 只做基础还原；复杂 UI 组件（如自定义 interrupt UI）尚未渲染。
- WebSocket 二进制消息只显示摘要/复制 base64，暂不支持二进制编辑与保存文件；暂无自动重连、历史回看与 CLI WS runner。
- MCP Server 第一版不开放写操作；`send_request` 走 UI Session（可在标签/响应区看到），WS/MCP 请求暂不支持；`run_collection` 仍为 headless。
- 全局 Snippets 存本地 `<config>/snippets/`（`index.json` + 一条一个 JSON 文件），并通过 Git 同步加密到 `api-z/snippets/`；跨设备按 `UpdatedAt` 合并。管理入口在设置「Snippets」页，WS 发送栏也可打开。
- 历史回看只读 HAR，不支持重新执行。
- Run 分组依赖显式 thread/run 标识（Header、请求体或 AG-UI/Responses 响应）；无标识的请求不进入 Run 视图。历史 Run 的步骤跳转只定位到响应中的 AGUI 工具卡片，不定位 Raw SSE 事件行。
- OpenAI Responses 的 `previous_response_id` 链在应用重启后无法继续沿用内存映射，会从新 run 开始；历史 Run 视图仍可按已落盘的 `run_id` 查看。
- 成本估算依赖用户配置的模型价格；未配置模型不显示成本。Anthropic 缓存写入按普通输入计价，缓存读取使用缓存单价；仅解析 SSE usage，非流式 JSON 响应暂不估算。
