# ADR-0001：用薄 CLI 组合现有工具

- 状态：Accepted for Spike
- 日期：2026-11-25
- 范围：SPIKE-001

## 背景

目标使用方式是：用户向已有 AI 助手表达 Git 意图，助手执行，用户只在需要时查看真实 diff、评论和处理结果。用户关心 Windows、轻量、低内存和方便审查；再造完整 Git GUI 会扩大首轮成本，也不能直接证明这条交互路径是否成立。

现有三个项目分别提供可以复用的能力：Crit 的审查与评论界面、Git Town 的分支工作流，以及 aicp 从 Git 状态核验代理执行结果的做法。[Crit 集成文档](https://github.com/tomasz-tomczyk/crit/blob/main/integrations/README.md)、[Git Town 命令文档](https://www.git-town.com/commands/sync) 和 [aicp 仓库](https://github.com/weskao/aicp) 是这些判断的原始来源。

## 决策

采用 Go 实现一个薄 CLI，暂名 `git-intent`。优先使用标准库，通过明确的可执行文件路径和参数数组调用安装好的 Git、Git Town 与 Crit。首轮只验证一个端到端任务，不建立通用插件系统。

| 部分 | 本项目承担的责任 | 复用方式 |
| --- | --- | --- |
| 现有 AI 助手 | 理解用户意图、执行步骤、编辑冲突结果、根据评论修改 | 用户继续使用现有助手；不另开一套常驻代理平台 |
| 薄 CLI | 任务记录、前置检查、工具调用、版本关联、结果核验 | 本项目新增代码 |
| Git Town | 同步分支、冲突解决后的继续、其操作范围内的撤销 | 调用 CLI；固定版本与配置后验证 |
| Crit | 展示实际 diff、收集行评论、呈现下一轮修改 | 调用公开接口；按需打开本地审查界面 |
| aicp | 参考如何区分代理叙述与 Git 实际结果 | 阅读和借鉴机制；首轮不引入其运行时依赖 |

首轮运行在可丢弃的演示仓库，远端用本地 bare repository 模拟。每个仓库同时只允许一个活动任务。任务在独立分支及关联 worktree 中执行；开始前要求源工作区干净，并拒绝未完成的 merge/rebase 等状态。检测到用户已有修改时，报告具体情况并退出，不自动 stash、reset 或 clean。

worktree 用于分离工作文件、HEAD 和索引。它共享仓库对象、部分引用和配置，不能提供进程或权限隔离；Git Town 的配置、运行记录和恢复行为也必须实际验证。[Git worktree 文档](https://git-scm.com/docs/git-worktree) 说明了这种共享结构。

同步示例使用文档已列出的 `git town sync --no-push --non-interactive`。`--no-push` 不代表离线；同步仍可 fetch。实现时要记录版本及有效配置，并通过演示远端的前后引用核验没有产生意外远端修改。配置缺失应给出可操作的错误，不让后台命令无限等待交互。[Git Town sync](https://www.git-town.com/commands/sync)、[交互偏好](https://www.git-town.com/preferences/interactive)。

## 比较过的方案

| 方案 | 取舍 |
| --- | --- |
| 从零构建 GUI/TUI、冲突编辑器和代理 | 可以完全定制，但无法在短时间内验证复用工具的价值；不选作本轮路径 |
| 把三个项目源码合并成新产品 | 接口耦合和维护面大，版本升级困难；首轮采用进程边界组合 |
| 仅写提示词，让 AI 直接运行任意 Git 命令 | 能快速演示，但任务记录、审查版本和结果核验缺少程序保证；可作为对照组 |
| 要求改用另一套版本控制系统 | 增加迁移和学习成本；本轮保持普通 Git 仓库兼容 |

## 影响

新增代码主要集中在确定性的编排和状态判断。安装时仍需要 Git、Git Town、Crit 和已有 AI 助手，不能把“薄 CLI”描述为整个使用链路只有一个进程或零依赖。Crit 打开的本地服务与浏览器会占用额外资源，须按 ADR-0004 测量。

首轮不实现任意 Git 命令的自然语言路由，不自动发布到真实远端。需要先证明同步、冲突、审查反馈和结果核验能够可靠闭环。第三方实际调用参数、输出格式和中断语义，记录在接口探针结果中；本文不假定尚未验证的 API 已存在。

## 如何验证

- 固定依赖版本，保存可重复的环境检查结果及实际命令帮助输出。
- 在本地 fixture 完成正常同步和一次真实冲突；外部助手修改冲突内容后，工作流可以继续。
- 从同一任务打开 Crit，读取评论，修改后进入新审查轮次，并保留对应版本信息。
- 直接检查 Git 引用、索引和工作区，确认操作范围；任何步骤失败，都不能仅凭助手的完成说明进入成功状态。
- 对照“只用助手运行 Git”的流程，记录额外步骤与审查收益，作为是否值得继续的证据。

## 何时重访

若 Git Town 在选定版本中不能可靠作用于任务 worktree，或 Crit 不能展示固定候选版本并导出可关联反馈，应先缩小集成方式或替换适配器。若薄层承担大量 Git 工作流逻辑，重新评估继续组合是否比直接封装 Git 更简单。

## 原始参考

- [Crit](https://github.com/tomasz-tomczyk/crit) / [集成方式](https://github.com/tomasz-tomczyk/crit/blob/main/integrations/README.md)
- [Git Town](https://github.com/git-town/git-town) / [sync](https://www.git-town.com/commands/sync)
- [aicp](https://github.com/weskao/aicp)
- [git-worktree](https://git-scm.com/docs/git-worktree)

## 2026-11-26 探针补充

Go 薄层及本地 Git Town 工作流已实现。实际 `continue` 不支持 `--non-interactive`；调用无参数的 `continue`，使用已探明的非交互环境，并检查原操作身份及 remote refs。父分支通过公开 `set-parent PARENT --non-interactive` 设置。见 [探针](../spike/evidence/probe-town-conflict.json) 和 [结果](../spike/RESULTS-001.md)。未自行实现 Git Town 的同步算法。

## 自定义 Agent 参数接入补充

新增 `git-intent agent [-C REPO] ACTION [ARG...]`，复用原有动作一次，再做只读观察，输出协议 v1 的单个 JSON 响应。Agent 在原上下文中自行决定下一步、编辑文件和读取反馈；接入层不调用模型、不启动嵌套 Agent、不重复失败的写操作。原有普通 CLI 输出保持兼容。协议和宿主接线见 [Agent 说明](../AGENT_INTEGRATION.md)，验收见 [AC-11](../spike/ACCEPTANCE.md)。
