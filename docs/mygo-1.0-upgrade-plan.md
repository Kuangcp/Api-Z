# mygo 1.0 升级评估与落地计划

- 日期：2026-12-11
- 现状：`go.mod` 固定 `github.com/egoist/mygo v0.9.1`（`AGENTS.md`/`Roadmap.md` 里的 v0.8.3 已过期）
- 参考：`../v1`（db-g 的 `mygo-v1` 迁移分支，已迁到 `v1.0.0-beta.11`）
- 参考框架源码：`/home/kcp/Code/Go/mygo`（`v1.0.0-beta.11-32-g08918c4d`，尚无 `v1.0.0` 正式 tag）

## 1. 结论

1. **值得升级，但升级不是解决当前 SSE 卡顿的第一步。**
   实测卡顿集中在 AGUI 流式视图的每帧文本排版/绘制；0.9.1 的立即模式会每帧重建并重新排版所有可见文本，
   这是框架层无法通过配置绕过的结构性成本。
2. **1.0 正好针对这条通路**：视图只构建一次，文本节点和 Markdown 块保留，只有内容变化的绑定重新排版。
3. **但不能 1:1 机械迁移后就算完。** 当前 `aguiRows`/`ModelText`/`Markdown` 都在视图体里按版本重算；
   迁到 1.0 后这些代码只跑一次，必须改造成信号 + 稳定 key 的增量数据流，否则界面不刷新，或者用
   `DynamicOn` 整块重建，性能不会比 0.9 好。
4. **版本策略**：不要在主干直接依赖 beta。先建 `mygo-v1` 分支锁定一个 beta（当前 db-g 用 beta.11），
   完成基线与两个热路径 spike；等上游 `v1.0.0` 正式 tag 后再合并主干。若上游迟迟不发正式版，
   至少要保证 CI 固定到具体 commit，并接受 API 返工风险。

## 2. 实测：卡顿在哪里

headless `ui.Tester` 运行真实 SSE 服务，流式过程中持续调用 `tt.Frame()`，统计每帧耗时（Linux，CGO=0）。

| 场景 | 帧数 | 文本量 | mean | p50 | p90 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| Raw 流式 | 437 | 36 KB | 2.99 ms | 2.99 ms | 3.86 ms | 4.42 ms |
| AGUI 流式 | 86 | 36 KB | 15.35 ms | 15.55 ms | 18.12 ms | 18.95 ms |
| AGUI 流式 | 566 | 360 KB | 23.28 ms | 20.62 ms | 38.36 ms | 47.98 ms |
| AGUI 完成后 600 KB（现有 `TestRootAguiLargeStream`） | 12 | 600 KB | — | 1.67 ms | — | — |

关键结论：

- 卡顿不是“响应太大”本身：完成后静态 600 KB 只要 1.67 ms。
- 卡顿发生在**流式期间**：每个 notify 触发整窗重建，AGUI 列表和可见 Markdown 全部重新排版。
- CPU profile（360 KB 流式）中文本排版/绘制占大头：`text.System.LayoutFrom` 14.9%、
  `Painter.textForeground` 31% cum、`flexLayout` 20.6% cum；`api-z/ui.buildAguiRows` 5.5%
  （其中 `strings.LastIndexByte` 约 5%），Markdown 解析本身只占约 4%。
- 因此优先修的是“每帧重新 shape/layout 固定文本”和“每帧从头切 AGUI 行”，不是换语言或换渲染后端。

## 3. 为什么 1.0 能解决这一类问题

- 视图 `func()` 只执行一次；未变化的元素不重建、不重新排版。
- 文本/样式按绑定更新，`ui.List` 用稳定 key 保留行，Markdown 流式视图增量处理追加内容。
- 1.0 基准（mygo `docs/ui/performance.md`，Apple M5，3000 行）：
  单个 label 变化从 7.0 ms 降到 0.11 ms；输入从 8.0 ms 降到 6 µs。
- 对 api-z 的直接收益：流式期间只排版最后一个变化块，已完成的 Markdown 块和整个外壳保持原样。

## 4. 迁移成本（实测统计）

在 api-z 上 dry-run `mygo migrate-ui`：

```bash
cd /home/kcp/Code/Go/mygo
go run ./cmd/mygo migrate-ui /home/kcp/Code/Go/api-z
# 52 file(s) to migrate, 811 TODO(s)
```

TODO 分类：

| 类别 | 数量 |
|---|---:|
| 样式方法变成一次性属性（`became an attribute`） | 185 |
| 视图体 `if` 只执行一次 | 146 |
| 控件要改成信号（`takes a signal`） | 143 |
| 处理器改了视图只读一次的字段 | 71 |
| 已删除 API（`is gone`） | 67 |
| `Changed()` 轮询 | 56 |
| `Clicked()` | 15 |
| 视图体 `for` | 22 |
| 视图体 `switch` | 7 |

对比 db-g：30.8k 非测试行、80 个文件、1016 个 TODO；api-z 13.4k 非测试行、52 个文件、811 个 TODO。
绝对量约为 db-g 的 2/3，主要原因不是状态更简单，而是 UI 文件和测试更少（153 个测试 vs 678 个）。
**按 db-g 实际 40–55 人日折算，api-z 单人约 15–25 人日（推断，含测试与回归）。**

## 5. 从 db-g 迁移里抄什么

| 参考 | 用途 |
|---|---|
| `v1/upgrade.md` | 迁移完成报告、切片划分、门禁与遗留问题清单 |
| `v1/docs/design/2026-12-07-mygo-1.0-upgrade-assessment-design.md` | 升级评估模板：现状规模、成本分类、风险、工作量 |
| `v1/docs/superpowers/specs/2026-12-07-mygo-1.0-migration-design.md` | 目标架构：三层状态、视图生命周期、列表/表格/异步/弹窗方案 |
| `v1/docs/superpowers/plans/2026-12-07-mygo-1.0-migration-plan.md` | 可执行切片（S1–S9）与每片验收 |
| `v1/docs/design/2026-12-08-mygo-1.0-migration-summary.md` | 迁移中暴露的 1.0 语义坑 |
| `v1/ui/signalbridge.go` / `dialogflags.go` | 普通字段 ↔ 信号桥、弹窗 bool ↔ 持久打开信号 |
| `v1/ui/tester_compat_test.go` 的 `gate1` | 每个 Tester 构造时检查 `Untracked()/OwnedWrites()/StoreWrites()/StaticEffects()` 全空 |
| `v1/Makefile` 的 `ci` / `perf` | `gofmt` + `go vet` + `mygo vet` + test + 性能门禁 |

必须照抄的教训：

- `ui.Dynamic`/`DynamicOn` 只包小区域；包整窗或整编辑器会重建元素、丢焦点。
- 编辑器、弹窗、Toast、滚动位置在 1.0 都有生命周期；不能依赖“下一帧重新读字段”。
- 后台 goroutine 不能直接写信号，统一 `c.Post`/`win.Update` 回主线程。
- 测试要加运行时门禁，否则视图体里的信号写入不会报错，只表现为“偶发不刷新”。
- `mygo vet` 是必跑门禁，不是可选项。

## 6. 落地计划

### P0：先修 0.9 的流式热路径（1–2 天，独立可做）

目标：不换框架先把 AGUI 流式帧预算压到 16 ms 以下，并建立可比基线。

1. **增量 AGUI 行**：`aguiRows` 按消息/块追加，只更新最后一个未完成块，不再每个 notify 调
   `buildAguiRows` 全量切分；已完成块缓存文本与行索引。
2. **避免重复切分**：`splitText` 只处理新增尾巴；保留每块的起止偏移。
3. **流式 Markdown 降级**：未完成块限制重排范围（按更小块渲染），或流式期间用纯文本、完成后一次
   Markdown；优先保证交互不卡。
4. **notify 合并**：保持 33 ms 节流；同一帧内多个事件只投递一次。
5. **实测**：用 `MYGO_FRAME_STATS=1` 跑真实窗口；补一个“流式期间帧耗时”基准，记录 p50/p90/p99。

验收：360 KB AGUI 流式 p90 < 16 ms（先从当前 38 ms 降下来），Raw 不退化。

**P0 已落地（2026-12-11）**：

- 流式 AGUI 改为增量行：只重切最后一个未完成块，已完成块保持原样；非文本消息原地更新字段。
- 块大小从 8 KB 降到 1 KB；关闭 `Stream` 的逐词 reveal/fade（`AtOnce`、`Fade: -1`），避免持续动画帧。
- 新增 `TestRefreshAguiRowsAppendsTail` 与 `TestRootAguiStreamingFrames`（p90 门禁 16 ms）。

| 360 KB AGUI 流式 | mean | p50 | p90 | p99 |
|---|---:|---:|---:|---:|
| 修改前 | 23.28 ms | 20.62 ms | 38.36 ms | 47.98 ms |
| 修改后 | 5.94 ms | 6.04 ms | 7.73 ms | 8.84 ms |

代价：1 KB 分块会更频繁地截断长 Markdown 块（代码围栏、长段落），流式期间观感不如整段渲染；
这是 0.9 立即模式下换取帧预算的取舍，1.0 迁移后用保留式 Markdown 视图替代。

**layout 优化（2026-12-12）**：

- 单行 Raw/Model/历史行改为按面板宽度 + `respPanX` 动态截断，不再固定 4096 字符；
  fast scrollbar drag 的 40 行全量重排从 ~125 ms 降到 ~20 ms（headless，900×700，2000 行）。
- AGUI 工具卡参数/思考 `MaxLines(8)`、结果/UI 内容 `MaxLines(12)`，避免一张卡按 32 KB 整段布局；
  原始事件面板仍保留完整 payload。

**0.11.1 补充优化（2026-12-12）**：

- `AgentRun.Version` + `Editor.runCache`：Run 时间线按版本缓存 run 副本、汇总与行，缓存命中 0 alloc/帧；
  500 请求/3000 行的 run 不再每帧复制、排序。
- 后台标签降频：`Root.syncSessionNotify` 让活动 Tab 的 HTTP/WS 会话保持 33 ms，
  其余会话 250 ms；切换标签时自动切换，完成/响应头等关键状态仍用 `notifyNow` 立即刷新。
- 新增 `TestAgentRunsVersionChanges`、`TestRunTimelineCache*`、`TestNotifyInterval*`、`TestSyncSessionNotifyUsesActiveTab`。


### P1：1.0 分支 spike（2–4 天）

1. 从 `main` 建 `mygo-v1`，锁定 `v1.0.0-beta.11`（或届时最新 beta 的具体 commit）。
2. 只迁移 `ui/root.go` + `ui/response.go` 两个文件，跑通外壳 + 一个 AGUI 响应。
3. 确认三件事：
   - `ui.List` + 稳定 key + `markdown.Stream(signal)` 能让已完成块不重排；
   - 会话 notify 能通过信号/`c.Post` 驱动局部更新；
   - headless 测试门禁（`Untracked` 等）可接入。
4. 用 P0 的基准对比 0.9 与 1.0，决定继续投入还是等正式版。

验收：360 KB AGUI 流式 p90 ≤ 8 ms、mean ≤ 4 ms；外壳零重建；测试可跑。

### P2：按切片迁移（10–18 人日，推断）

| 切片 | 内容 | 重点 |
|---|---|---|
| S1 | 外壳、标题栏、状态栏、Toast、所有 `Dialog` | 视图只建一次；弹窗改打开信号 |
| S2 | 左侧树、集合 Tab、搜索、拖拽/移动 | `Store` + `Set` + 稳定 key；可见行 memo |
| S3 | 请求 Tab、编辑器、URL/Headers/Params/Body | `editor.State` + `OnChange`；字段信号；脏状态只在边界保存 |
| S4 | 响应 Raw/Model/AGUI、历史、事件抽屉、JSON 树 | 热路径；`List`/`For`、增量行、Markdown 保留 |
| S5 | WS、MCP、Snippets、断言、用例、运行时间线 | 各自状态信号化；避免整块 `Dynamic` |
| S6 | 设置、环境、主题、快捷键、Cookie、代理 | 表单信号 + 保存时写回 prefs |
| S7 | 测试迁移、门禁、性能、文档 | `mygo vet`、Tester gate、帧预算、Roadmap |

### P3：收尾与合并

- 删除 `win.Update` 每帧刷新路径和临时桥接代码；`ui/` 仍是唯一 import mygo 的包。
- CI 增加：`gofmt -l`、`go vet`、`go tool mygo vet`、`make test`、迁移后的帧预算测试。
- 更新 `AGENTS.md`/`Roadmap.md` 的 mygo 版本与已知限制。
- 只有 `v1.0.0` 正式 tag 或团队明确接受 beta 风险时，才把 `mygo-v1` 合入主干。

## 7. 风险

- **上游未发正式版**：beta.11 之后 32 个提交仍在改 UI/性能；迁移期间可能返工。
- **机械迁移的假完成**：811 个 TODO 中 146 个 `if`、22 个 `for` 不处理会导致界面“能编译但不刷新”。
- **性能退化**：把热路径包进 `DynamicOn(version)` 会退化成 0.9 的重建模型；必须按行/按块绑定。
- **测试语义变化**：153 个 UI 测试大量依赖直接改字段后下一帧生效；迁移后需要改成写信号/`Post`。
- **编辑器/焦点**：元素重建会丢焦点和滚动位置；编辑器区域优先保留，不要用粗粒度 `Dynamic` 包。
