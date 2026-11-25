# Feature Ledger

本账本把产品意图、实现工作和验收证据关联起来。建档日期：2026-11-25。

实施跟踪：[SPIKE-001 / Issue #1](https://github.com/liuhui-code/git-intent-spike/issues/1)。

**当前处于规划阶段。以下功能均未实现、未验收；文档完成不代表功能完成。** 首轮仅验证 [SPIKE-001](spike/SPIKE-001.md) 的闭环，不据此承诺生产可用性。

## 状态与证据规则

- `planned`：范围已定义，尚未开始实现。
- `in_progress`：正在实现，仍不得宣称可用。
- `implemented`：已有实现，但对应验收证据尚未齐备。
- `verified`：对应验收项已通过，链接到可复现的执行记录。
- `blocked`：存在明确阻塞，记录原因、影响和下一步。
- `deferred`：有意移出本轮，说明重新考虑的条件。

每次状态变化必须同时更新证据栏。证据至少包含代码版本、工具版本、运行环境、执行步骤和实际结果；失败记录也应保留。命令退出成功、AI 的自然语言总结和交叉编译成功，分别不能替代 Git 后置条件、人工审查和 Windows 原生运行证据。

## 首轮功能

| ID | 功能与用户收益 | 首轮边界 | 优先级 | 状态 | 验收 | 决策 | 证据 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| FL-001 | 任务记录与隔离：用户能看清本次操作属于哪个任务、从哪里开始 | 稳定 task ID；分别记录任务起点与审查基线；单仓库一次一个活动任务；在可丢弃演示仓库中使用独立任务 worktree/分支；起点不干净时停止并解释 | Must | planned | AC-01、AC-05、AC-10 | ADR-0001、ADR-0002 | not run |
| FL-002 | Git Town 流程：既有 AI 助手通过明确命令执行同步，并在冲突解决后继续 | 仅 `sync --no-push`、冲突暂停与 `continue`；探针确认非交互配置及继续后的禁止推送约束；不自动发布远端分支 | Must | planned | AC-01、AC-02、AC-06 | ADR-0001、ADR-0003 | not run |
| FL-003 | Crit 审查反馈：用户看到实际 diff，评论能返回同一任务的 AI 助手 | 复用 Crit 的现有界面；至少两轮审查；保存会话与轮次对应关系；不创建第二套审查界面 | Must | planned | AC-01、AC-02、AC-03 | ADR-0001、ADR-0002 | not run |
| FL-004 | 候选版本与过期检测：用户的审查决定对应确定内容 | 记录 base/candidate commit OID 与 tree OID；审查和验证均绑定该版本；内容或基线变化后标记过期并重新审查/验证 | Must | planned | AC-03、AC-10 | ADR-0002 | not run |
| FL-005 | 真实 Git 状态核验：结果报告能证明操作确实完成 | 读 Git 状态、分支/提交和未合并索引项；记录命令结果与验证结果；未完成、失败、未知和可进入下一步分别呈现 | Must | planned | AC-01、AC-02、AC-03、AC-06 | ADR-0001、ADR-0002 | not run |
| FL-006 | 有限恢复：用户知道哪些操作可以撤销以及撤销的实际结果 | 仅演示已记录的一次 Git Town 操作级撤销；先核验状态；出现后续用户修改或状态不匹配时停止，保留现场 | Must | planned | AC-04、AC-06 | ADR-0003 | not run |
| FL-007 | Windows 运行与资源测量：判断是否符合轻量、易启动的使用需求 | 原生 Windows x64 实际运行；中文与空格路径；按进程记录 CLI、Git、Crit、浏览器及 AI 助手的资源，不预填性能结论 | Must | planned | AC-07、AC-08 | ADR-0004 | not run |
| FL-008 | 可重复演示与证据：他人能复现结论，后续能判断继续或放弃 | 可丢弃本地 fixture、场景脚本、执行记录、演示说明、结论与缺口清单；不依赖私有业务代码或真实远端写入 | Must | planned | AC-01—AC-10 | ADR-0001—ADR-0004 | not run |

`Must` 表示形成可用性结论所需的验证范围，不表示 8 小时内保证全部完成。时间盒结束时，未通过项必须如实保留；不能把部分演示通过改写为全项通过。

## 有意延后

| 能力 | 状态 | 延后原因 | 重新考虑条件 |
| --- | --- | --- | --- |
| 多 AI 供应商适配、内置对话和模型路由 | deferred | 首轮可由用户已有 AI 助手驱动，尚未证明需要新的执行平台 | 单一助手闭环通过，并出现具体适配需求 |
| MCP 服务和常驻后台 | deferred | CLI 足以验证本轮价值；额外协议和生命周期会增加工作量 | 已验证有调用方不能可靠使用 CLI |
| 自研完整 Git GUI、TUI 或三方合并编辑器 | deferred | 首轮关注操作与审查衔接，复用 Crit 和既有编辑器 | 证据表明复用界面是主要阻碍 |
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
