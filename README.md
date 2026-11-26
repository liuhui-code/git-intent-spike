# Git Intent Spike

让现有 AI 助手操作 Git，让人方便地审查变更，让程序从真实 Git 状态核验结果。

**当前阶段：已有可运行 Go spike；macOS 上的同步、冲突继续、候选核验与有限撤销已取得证据。Crit 固定范围初始化与批准绑定仍受阻；Windows 和资源测量未验证。结论：Adjust。**

实施任务：[SPIKE-001 / GitHub Issue #1](https://github.com/liuhui-code/git-intent-spike/issues/1)。

这是一个面向 Windows 的轻量 Git 工作流实验。它尝试把 [Crit](https://github.com/tomasz-tomczyk/crit) 的审查体验、[Git Town](https://github.com/git-town/git-town) 的工作流能力，以及 [aicp](https://github.com/weskao/aicp) 从 Git 状态核验结果的做法，组成一个可重复验证的小闭环。

## 要解决的问题

开发者希望表达“同步主线，处理冲突，把需要我看的地方交给我”，随后直接审查具体差异。今天，执行操作、寻找变更、把评论交还 AI、确认审查的是哪个版本、判断是否真正完成，往往需要在多个工具之间手动衔接。

本项目检验一个具体假设：**一个小型 CLI 加按需打开的审查页面，能否减少这些衔接步骤，同时保留可核验的版本、状态和恢复边界？**

项目立意和取舍见 [PRODUCT_INTENT](docs/PRODUCT_INTENT.md)。

## 第一条体验闭环

1. 用户在已有 AI 助手中发出 Git 任务，例如同步主线并处理一个冲突。
2. `git-intent` 创建任务记录和独立任务 worktree，记录起点；已有 AI 助手调用受支持的操作。
3. Git Town 完成同步，遇到冲突时由 AI 修改并通过 Git Town 继续。首轮在可丢弃的演示仓库中运行，显式禁止该同步流程推送。
4. 程序固定候选提交，交给 Crit 展示真实差异；用户留下行级评论，AI 修改后形成下一轮候选版本。
5. 程序重新检查候选版本、评论、验证记录和 Git 状态，输出短报告：改了什么、审查了哪个版本、验证了什么、哪些仍待处理。
6. 在单独场景演示 Git Town 操作级撤销，说明它能恢复的状态；遇到后续用户修改时停止覆盖。

以上完整人工审查闭环仍未通过。已实现命令及可重建 fixture 见 [演示说明](demo/README.md)，本轮结果见 [RESULTS-001](docs/spike/RESULTS-001.md)。当前 CLI 不会把任务标记为 `verified`，也不提供正式下载包。

## 运行 Spike

需要 Go >=1.23、Git、Git Town 24.2.0；打开审查另需 Crit 0.24.0，演示脚本需 Python 3.9+。仅在本地 bare remote 的可丢弃 fixture 使用。

```sh
go build -o bin/git-intent ./cmd/git-intent
go test ./...
python3 demo/run.py --cli bin/git-intent --evidence /tmp/git-intent-evidence
```

`begin`、`sync`、`continue`、`candidate`、`review`、`validate`、`status`、`undo-operation` 的参数与恢复边界见 [demo/README.md](demo/README.md)。

## 接入自己的 Agent

给 Agent 提供 [接入说明](docs/AGENT_INTEGRATION.md)，并将 `git-intent agent -C <fixture仓库> <动作> [参数...]` 注册为它的命令工具。成功、冲突和失败均返回统一 JSON；Agent 根据状态自行编辑任务 worktree 和继续，用户只提供任务与审查决定。

```sh
bin/git-intent agent -C /absolute/path/fixture/source status
```

接入层复用现有保护；当前仍只支持本地 fixture，Crit/Windows 的阻塞保持不变。

## 组件分工

| 组件 | 在 Spike 中的职责 | 集成方式 |
| --- | --- | --- |
| 已有 AI 助手 | 理解意图、提出操作、解决冲突、响应评论 | 首轮只验证一个实际使用的助手；不创建嵌套 Agent 平台 |
| Git Town | 分支同步、冲突后继续、操作级撤销 | 调用其 CLI，探针确认 worktree 与恢复语义 |
| Crit | 差异展示、行级评论、多轮审查 | 复用其本地浏览器界面和公开接口 |
| 新增 `git-intent` | 任务记录、版本绑定、状态核验、短报告 | Go 薄 CLI，先用少量明确命令；接口在探针后确定 |
| aicp | 提供“核验 Git 事实”的设计参考 | 阅读并注明来源；首轮不作为运行依赖 |

来源版本、许可证和不能直接假设的能力见 [REFERENCES](docs/REFERENCES.md)。

## 文档入口

| 文档 | 回答的问题 |
| --- | --- |
| [项目立意](docs/PRODUCT_INTENT.md) | 为谁解决什么问题；如何判断是否值得继续 |
| [参考来源](docs/REFERENCES.md) | 借鉴了谁、具体借鉴什么、哪些能力待验证 |
| [ADR 索引](docs/adr/README.md) | 为什么这样划分职责、绑定版本和限制恢复范围 |
| [Feature Ledger](docs/FEATURE_LEDGER.md) | 每个功能的优先级、状态、验收与证据 |
| [SPIKE-001](docs/spike/SPIKE-001.md) | 下一步可直接执行的任务、顺序、时间盒和交付物 |
| [验收矩阵](docs/spike/ACCEPTANCE.md) | 正常、冲突、版本失效、中断、恢复和 Windows 场景 |
| [协作约定](AGENTS.md) | 人和 AI 修改本仓库时共同遵守的实现原则 |

## Spike 的完成标准

首轮以 **8 小时有效开发时间**为时间盒。目标是取得正常闭环与关键失败场景的证据，并作出继续、缩减或停止的决定。4–8 小时是当前开发估算；包含原生 Windows 实际试用，预计可能需要 1–2 个开发日。它们是范围估算，不是已经完成的验证或交付承诺。

重点检查：

- 审查和测试记录是否对应同一份实际候选内容；修改后旧结论是否明确失效。
- 用户是否能在真实 diff 上评论，并让同一个助手正确执行下一轮修改。
- 冲突、工具失败和中断时，是否保留可解释的任务状态，避免把未知结果报告成成功。
- Git Town 的恢复机制能否在选定 worktree 工作流中可靠定位；后续修改是否得到保留。
- Windows 中文与空格路径、进程调用是否实际运行成功；资源占用是否按进程分别实测。

完整判定以验收矩阵为准。只有取得对应证据，Feature Ledger 才能从 `planned` 更新为 `verified`。

## 许可证

本仓库原创内容使用 [MIT License](LICENSE)。上游项目保留其各自版权与许可证；记录参考来源不表示获得上游背书。
