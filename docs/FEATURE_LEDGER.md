# Feature Ledger

本账本把产品意图、实现工作和验收证据关联起来。建档日期：2026-11-25。

实施跟踪：[SPIKE-001 / Issue #1](https://github.com/liuhui-code/git-intent-spike/issues/1)。

**2026-11-26：Go spike 已实现并取得部分 macOS 证据；完整 Crit 人工审查和原生 Windows 仍受阻，结论为 Adjust。** 首轮仅验证 [SPIKE-001](spike/SPIKE-001.md) 的闭环，不据此承诺生产可用性。

**2026-12-02：产品入口修订为 AI 调用可视化 MCP 能力，见 SPIKE-002 和 ADR-0005；旧实验结果不变。**

**同日方向再次校正：AI 对话驱动的临时 Git 客户端面板，包含主动浏览与历史探索，见 ADR-0006。历史面板尚未实现，旧有审批/选择证据不覆盖新增能力。**

**后续清理：SPIKE-001 CLI/Agent 编排和 SPIKE-002 审批/文件选择代码已删除。仅保留冲突编辑、MCP 会话与所需 Git/进程辅助代码；清理时以 FL-014 / AC-18 为准；当前 SPIKE-003 新增历史面板，见 FL-011/012/013/015。下面历史表格的状态描述当时版本，不表示当前提供这些入口。**

## 状态与证据规则

- `planned`：范围已定义，尚未开始实现。
- `in_progress`：正在实现，仍不得宣称可用。
- `implemented`：已有实现，但对应验收证据尚未齐备。
- `verified`：对应验收项已通过，链接到可复现的执行记录。
- `blocked`：存在明确阻塞，记录原因、影响和下一步。
- `deferred`：有意移出本轮，说明重新考虑的条件。
- `removed`：代码和入口已删除；历史证据保留，不代表当前可用。

每次状态变化必须同时更新证据栏。证据至少包含代码版本、工具版本、运行环境、执行步骤和实际结果；失败记录也应保留。命令退出成功、AI 的自然语言总结和交叉编译成功，分别不能替代 Git 后置条件、人工审查和 Windows 原生运行证据。

## SPIKE-001 历史功能（代码已删除）

| ID | 功能与用户收益 | 首轮边界 | 优先级 | 状态 | 验收 | 决策 | 证据 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| FL-001 | 任务记录与隔离：用户能看清本次操作属于哪个任务、从哪里开始 | 稳定 task ID；分别记录任务起点与审查基线；单仓库一次一个活动任务；在可丢弃演示仓库中使用独立任务 worktree/分支；起点不干净时停止并解释 | Must | implemented | AC-01、AC-05、AC-10 | ADR-0001、ADR-0002 | [核心测试](spike/evidence/go-test.txt)、[真实演示](spike/evidence/run-3/demo.json)；AC-05 pass，其余关联项尚不完整 |
| FL-002 | Git Town 流程：既有 AI 助手通过明确命令执行同步，并在冲突解决后继续 | 仅 `sync --no-push`、冲突暂停与 `continue`；探针确认非交互配置及继续后的禁止推送约束；不自动发布远端分支 | Must | implemented | AC-01、AC-02、AC-06 | ADR-0001、ADR-0003 | [正常/冲突/失败](spike/evidence/run-3/demo.json)；no-push 与 continue 已跑，AC-06 尚缺 Git 操作中断 |
| FL-003 | Crit 审查反馈：用户看到实际 diff，评论能返回同一任务的 AI 助手 | 复用 Crit 的现有界面；至少两轮审查；保存会话与轮次对应关系；不创建第二套审查界面 | Must | blocked | AC-01、AC-02、AC-03 | ADR-0001、ADR-0002 | [Crit 探针](spike/evidence/probe-crit.json)、[结果](spike/RESULTS-001.md)；固定 OID 范围未完成初始化，未做人工两轮审查 |
| FL-004 | 候选版本与过期检测：用户的审查决定对应确定内容 | 记录 base/candidate commit OID 与 tree OID；审查和验证均绑定该版本；内容或基线变化后标记过期并重新审查/验证 | Must | blocked | AC-03、AC-10 | ADR-0002 | [过期检测测试](spike/evidence/go-test.txt)；本地内容核验已实现；Crit 完成时范围绑定未证明，不能标 verified |
| FL-005 | 真实 Git 状态核验：结果报告能证明操作确实完成 | 读 Git 状态、分支/提交和未合并索引项；记录命令结果与验证结果；未完成、失败、未知和可进入下一步分别呈现 | Must | implemented | AC-01、AC-02、AC-03、AC-06 | ADR-0001、ADR-0002 | [核心测试](spike/evidence/go-test.txt)、[真实演示](spike/evidence/run-3/demo.json)；没有 verified 放行路径 |
| FL-006 | 有限恢复：用户知道哪些操作可以撤销以及撤销的实际结果 | 仅演示已记录的一次 Git Town 操作级撤销；先核验状态；出现后续用户修改或状态不匹配时停止，保留现场 | Must | implemented | AC-04、AC-06 | ADR-0003 | [撤销及保护](spike/evidence/run-3/demo.json)；AC-04 pass，AC-06 中断恢复尚缺 |
| FL-007 | Windows 运行与资源测量：判断是否符合轻量、易启动的使用需求 | 原生 Windows x64 实际运行；中文与空格路径；按进程记录 CLI、Git、Crit、浏览器及 AI 助手的资源，不预填性能结论 | Must | blocked | AC-07、AC-08 | ADR-0004 | [环境](spike/evidence/environment.json)；仅 macOS，AC-07/08 blocked |
| FL-008 | 可重复演示与证据：他人能复现结论，后续能判断继续或放弃 | 可丢弃本地 fixture、场景脚本、执行记录、演示说明、结论与缺口清单；不依赖私有业务代码或真实远端写入 | Must | implemented | AC-01—AC-10 | ADR-0001—ADR-0004 | [演示](../demo/README.md)、[结果](spike/RESULTS-001.md)、[证据索引](spike/evidence/README.md)；完整人工/Windows 复现尚缺 |

`Must` 表示形成可用性结论所需的验证范围，不表示 8 小时内保证全部完成。时间盒结束时，未通过项必须如实保留；不能把部分演示通过改写为全项通过。

## Agent 接入补充

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-009 | 旧参数/JSON Agent 入口；当前不再提供 | removed | 历史 AC-11 | [移除说明](AGENT_INTEGRATION.md)、[历史证据](spike/evidence/agent-integration/README.md) |

## 可视化 MCP 补充

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-010 | 历史四工具 MCP 契约；审批/选择及关联字段已删除，保留部分另见 FL-014 | removed（旧整体契约） | 历史 AC-12、AC-13、AC-14 | [历史运行证据](spike/evidence/mcp-visual/README.md)，不覆盖当前工具列表/schema |
| FL-014 | 清理后仅提供冲突编辑/会话结果；拒绝旧面板和审批动作；无 CLI/Agent 编排；真实保存保留索引/HEAD，结果返回原上下文 | verified（macOS 合成 fixture 契约） | AC-18 | [清理后证据](spike/evidence/panel-cleanup/README.md)；不包含真实用户/AI 客户端、Windows 或性能 |

## Git 客户端面板方向（ADR-0006）

| ID | 功能与边界 | 状态 | 验收 | 证据 / 下一步 |
| --- | --- | --- | --- | --- |
| FL-011 | 锚定提交图 → 提交/父基线或两提交 diff → 单文件重命名时间线；同页导航，前 40–200 条、明确截断；浅仓库/replace refs 拒绝 | verified（macOS 有界 fixture 契约）；Windows implemented 待原生验证 | AC-15 | [SPIKE-003 证据](spike/evidence/history-panel/README.md)、[来源](../third_party/sourcegit/NOTICE.md) |
| FL-012 | 确定版本/路径/行范围的 Git -L 有界历史；不承诺语义、非线性和跨文件重写的完整追踪 | implemented（macOS 行范围试验通过）；完整 AC-16 未齐备 | AC-16 部分 | [探针与测试](spike/evidence/history-panel/README.md)；尚无重写边界及人工语义追踪验收 |
| FL-013 | 主动开只读面板、同页导航、关闭/选中上下文回到原 AI；脏工作区可读，不写文件/索引/refs/结果元数据；生命周期复用 | verified（macOS 合成 fixture 契约） | AC-17 | [真实 MCP + 浏览器](spike/evidence/history-panel/README.md)；不包含真实 AI 客户端人工可用性 |
| FL-015 | Windows x64 优先：Go 单文件 exe、中文/空格路径 fixture、原生 PowerShell/CI 入口；macOS 次级验证 | implemented；Windows 原生 blocked（当前无宿主，未触发 CI） | AC-19 | [Windows 入口](WINDOWS_QUICKSTART.md)、[交叉构建证据](spike/evidence/history-panel/README.md)；不把交叉编译计作原生通过 |

## 历史面板视觉修订

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-016 | 浅色桌面工作台、提交列对齐、文件列表/diff 分区、旧新行号与统计、折叠范围/留言、基线切换重选变更文件；无 Git 写操作或新运行依赖 | verified（macOS Chromium 合成交互/布局）；Windows 仅重新交叉构建 | AC-20 | [设计原则](design/UI-001.md)、[UI-001 证据](spike/evidence/ui-001/README.md)；没有人工审美验收或 Windows 原生证据 |

## 有意延后

| 能力 | 状态 | 延后原因 | 重新考虑条件 |
| --- | --- | --- | --- |
| 多 AI 供应商适配、内置对话和模型路由 | deferred | 首轮可由用户已有 AI 助手驱动，尚未证明需要新的执行平台 | 单一助手闭环通过，并出现具体适配需求 |
| 独立常驻后台、远程页面转发 | deferred | stdio MCP 随宿主启动，页面按需临时监听已满足本轮交互 | 出现需要跨机器交互的实际调用方 |
| 工作区/暂存区完整操作、分支写操作、hunk 暂存和目录/重命名冲突编辑 | deferred | 属于面板产品的后续扩展；先完成冲突与历史浏览主场景，新增文件/hunk 操作需要独立语义 | 为具体场景定义操作语义和验收；历史浏览不再被整体延后 |
| 自动 push、PR 发布、共享历史改写 | deferred | 本轮使用本地可丢弃 fixture，先验证本地闭环 | 本地版本约束与失败恢复通过，且另行定义远端语义 |
| 任意任务一键撤销、恢复所有未提交文件 | deferred | Git Town 操作撤销不提供这个保证 | 有完整快照范围、并发修改策略及故障恢复设计 |
| 大仓库优化、跨平台完整支持矩阵 | deferred | 尚无基础测量 | Windows 小型演示通过并获得真实瓶颈数据 |

## 关联文档

- [项目立意](PRODUCT_INTENT.md)
- [参考来源](REFERENCES.md)
- [ADR 索引](adr/README.md)
- [SPIKE-001 任务](spike/SPIKE-001.md)
- [验收矩阵](spike/ACCEPTANCE.md)

ADR： [0001](adr/0001-thin-cli-composition.md) · [0002](adr/0002-review-version-binding.md) · [0003](adr/0003-operation-recovery.md) · [0004](adr/0004-windows-validation.md)

当前交互决策：[ADR-0006](adr/0006-conversational-git-panels.md) / [ADR-0007](adr/0007-windows-history-spike.md)。

## 临时面板形态修正（2026-12-03）

ADR-0008 收缩 UI-001 工作台形态。FL-016 / AC-20 是当时版本的历史证据；当前界面以本项为准。

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-017 | AI 定位后分别打开提交/文件/代码范围面板；移除全局导航/路径表单/通用留言；三联合并；历史行评论绑定真实 OID/base/path/side/line/text 并回传；草稿明确丢弃 | verified（macOS fixture、真实 MCP 与 Chromium 合成交互）；Windows 仅交叉构建 | AC-21 | [ADR-0008](adr/0008-focused-temporary-panels.md)、[UI-002 证据](spike/evidence/ui-002/README.md)；无人工审美或 Windows 原生验收 |

## Git 原生历史页面（2026-12-03）

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-018 | 上方左右比较、下方分页提交表与完整提交信息；选中提交联动；图/文件/范围共用；跨页重命名与评论身份保留；删除自建 Local History | verified（macOS fixture/MCP/Chromium）；Windows 仅交叉构建 | AC-22 | [ADR-0009](adr/0009-native-git-history.md)、[UI-003 证据](spike/evidence/ui-003/README.md)；覆盖 UI-002 的历史页面布局，不覆盖人工/Windows 原生验收 |

## Agent 按调用定位仓库（2026-12-03）

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-019 | MCP 默认不绑定项目；Agent 每次传 worktree 绝对路径；同进程多仓库会话的查询、保存锁和结果隔离；无目标拒绝而不隐式使用 cwd；旧显式 -C 范围限制保留 | verified（macOS fixture、真实 stdio/HTTP）；Windows 仅交叉构建 | AC-23 | [ADR-0010](adr/0010-agent-resolved-repository.md)、[运行证据](spike/evidence/dynamic-repository/README.md) |

## 本地未提交改动（2026-12-05）

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-020 | git_open_changes 复用历史双栏页面和文件列表，区分已暂存/未暂存/未跟踪；空/删除/重命名/初始仓库；内容摘要与 local_selection，外部变化失效；只读无 Local History | verified（macOS fixture/stdio/Chromium）；Windows 仅交叉构建 | AC-24 | [ADR-0011](adr/0011-uncommitted-changes.md)、[本轮证据](spike/evidence/local-changes/README.md) |

## 差异聚焦与导航（2026-12-05）

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-021 | 历史/未提交比较共用 IDE 式差异聚焦；相同代码前后 3 行与逐段/全部展开收起；上一处/下一处、计数与 Alt+↑/↓ 同步两栏焦点；评论/草稿、行号及回传身份保持 | verified（macOS fixture/stdio/Chromium）；Windows 仅交叉构建 | AC-25 | [UI-004](design/UI-004.md)、[运行证据](spike/evidence/diff-navigation/README.md) |

## 本地逐行评论（2026-12-12）

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-022 | 已暂存/未暂存/未跟踪文本逐行评论；草稿跨文件/区域保留；独立 local_line_comments 绑定真实比较身份与侧/行/文本；提交失败可编辑重试；提交及结果读取复核 stale/unknown；关闭明确丢弃，只读 | verified（macOS fixture/stdio/Chromium）；Windows 仅交叉构建 | AC-26 | [ADR-0011 补充](adr/0011-uncommitted-changes.md)、[本地评论证据](spike/evidence/local-comments/README.md)；无真实 AI 客户端人工或 Windows 原生验收 |

## 暗色面板（2026-12-13）

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-023 | 历史/本地改动/评论与冲突面板统一石墨灰暗色；差异、选择、焦点、禁用、提示与原生输入框同步配色；保留现有布局与操作 | verified（macOS fixture/stdio/Chromium）；Windows 仅交叉构建 | AC-27 | [UI-005](design/UI-005.md)、[暗色证据](spike/evidence/dark-theme/README.md)；无 Windows 原生或人工可访问性验收 |

## 面板性能与持续交互（2026-12-16）

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-024 | 折叠相同行按需生成、分批展开与过时导航取消；首次详情一次读取；活动续期、空闲到期；断连/超时提示与本页草稿保留；只读内容身份与保存前核验保持 | verified（macOS fixture/Chromium 性能与 16 分钟持续交互）；Windows 仅交叉构建 | AC-28 | [测量与现场证据](spike/evidence/panel-performance/README.md) |

## 未提交面板切文件回归（2026-12-17）

| ID | 功能与边界 | 状态 | 验收 | 证据 |
| --- | --- | --- | --- | --- |
| FL-025 | 导航取消/超时只终止当次读取，保留会话供后续完整核验；真实内容变化/读取失败仍 stale/unknown；立即停止旧渲染，最新请求持有加载状态 | verified（macOS 独立 MCP/headed Chromium 真实鼠标）；Windows 仅交叉构建 | AC-29 | [前版/790d19f/修复版对照](spike/evidence/local-navigation/README.md)；AC-28 的历史长跑未覆盖本地在途取消，本项补齐 |
