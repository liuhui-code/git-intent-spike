# 参考来源与复用边界

SPIKE-003 已参考 SourceGit 固定提交实现简化图布局/文件历史流程，具体改写与 MIT 许可证见 [NOTICE](../third_party/sourcegit/NOTICE.md)。

当前面板产品的源码调研见 **[2026-12-02 Git 面板开源调研](research/2026-12-02-git-panels.md)**：核对 Ungit、SourceGit、Lazygit、Gittyup、CodeMirror merge 与许可证不适合复用的 VS Code Git Graph。下文保留旧方案研究；对应 CLI/Agent 与审批/文件选择代码已删除，不表示当前依赖或产品承诺。


调研日期：**2026-11-25（Asia/Shanghai）**。本页区分“上游文档已证实的能力”和“本项目尚待运行验证的集成”。记录版本用于复现调研，并不表示本仓库已经安装、集成或测试这些工具。

## 1. 三个主要参考项目

| 项目 | 本次查到的最新正式发布 | 发布时间（UTC） | 发布标签对应 commit | 本项目采用的部分 |
| --- | --- | --- | --- | --- |
| [Crit](https://github.com/tomasz-tomczyk/crit) | [v0.24.0](https://github.com/tomasz-tomczyk/crit/releases/tag/v0.24.0) | 2026-11-20 12:47:20 | `f28f95bea6aa3a37e1a05ca0293a35a474ce93a3` | 通过独立 CLI 复用浏览器 diff、行级评论和多轮审查；不重写审查前端 |
| [Git Town](https://github.com/git-town/git-town) | [v24.2.0](https://github.com/git-town/git-town/releases/tag/v24.2.0) | 2026-11-17 13:57:21 | `dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70` | 通过独立 CLI 复用分支同步、冲突后继续、操作级撤销 |
| [aicp](https://github.com/weskao/aicp) | [v0.22.5](https://github.com/weskao/aicp/releases/tag/v0.22.5) | 2026-10-29 11:48:20 | `2edfb44505633b65800e8b8e1e8d4238dd23fc02` | 借鉴执行后读取真实 Git 状态的机制；首轮不作为运行依赖 |

发布元数据来自各仓库的 GitHub Releases；commit 通过 GitHub 的 `commits/<tag>` 接口核对。下文尽量使用 commit 固定链接，避免默认分支变化影响依据。实施时仍须核对下载产物校验和、实际版本输出和命令帮助，并将结果写入 Spike 证据。

### R-01：Crit——把审查集中在具体内容上

**依据：**[固定版本 README](https://github.com/tomasz-tomczyk/crit/blob/f28f95bea6aa3a37e1a05ca0293a35a474ce93a3/README.md)、[Agent 集成说明](https://github.com/tomasz-tomczyk/crit/blob/f28f95bea6aa3a37e1a05ca0293a35a474ce93a3/integrations/README.md)、[Command hooks](https://github.com/tomasz-tomczyk/crit/blob/f28f95bea6aa3a37e1a05ca0293a35a474ce93a3/docs/agent-hooks.md)。

上游提供本地浏览器审查、行和范围评论、多轮 diff，以及让现有 Agent 读取反馈后修改的集成路径。Windows 发布物包含 amd64 和 arm64 可执行文件。它以单个二进制分发，但审查会启动本地服务，并使用浏览器；“单二进制”不能作为低内存或零后台进程的证据。

本项目让 Crit 承担需要人查看的 diff 与反馈交互，保留现有 AI 助手的工作上下文。具体采用哪个会话命令、哪个反馈字段，以及如何稳定展示固定 `base → candidate`，由 Spike 第一阶段运行探针确定。首轮只使用本地审查，不把公开分享、远端 PR 评论同步作为闭环依赖。

**关键限制：**Crit 的 finish hooks 可以收到审查结果，但上游明确写明 hook 报错或超时不阻止 finish。因此，hook 最多用于通知和采集，不能独自承担本项目的结果放行条件。薄 CLI 必须复核审查绑定的内容版本；旧候选的批准不能用于新候选。这个约束只能覆盖经本 CLI 执行的动作，不能阻止用户或外部 Agent 直接调用 Git。

### R-02：Git Town——复用有状态的 Git 流程

**依据：**固定版本的 [sync](https://github.com/git-town/git-town/blob/dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70/website/src/commands/sync.md)、[continue](https://github.com/git-town/git-town/blob/dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70/website/src/commands/continue.md)、[undo](https://github.com/git-town/git-town/blob/dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70/website/src/commands/undo.md)、[runlog](https://github.com/git-town/git-town/blob/dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70/website/src/commands/runlog.md)、[非交互模式](https://github.com/git-town/git-town/blob/dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70/website/src/preferences/interactive.md)。

Git Town 负责已定义的分支工作流。冲突由 AI 或用户解决后，可以使用 `continue` 恢复暂停的流程；`--non-interactive` 适合命令编排，缺少必要输入时仍可能返回错误。它不提供自然语言理解或通用语义冲突解决。

`sync` 可能推送分支，因此 Spike 必须明确使用 `--no-push`，并在可丢弃的演示仓库中验证远端引用保持不变。`--no-push` 仍允许 fetch，不等于离线执行。第一阶段也应验证同步策略、父分支设置及当前 worktree 下的运行状态，避免依赖用户全局配置。

`undo` 面向 Git Town 命令，不能被包装成“撤销 AI 整个任务”。`runlog` 文档记录了操作前后本地和远端分支 SHA，并明确提到撤销不完整时的人工恢复用途。本项目只演示限定前提下的一次操作撤销，撤销后重新读取 Git 状态；发现后续用户修改时，不直接覆盖。

Windows 安装与发布物依据：[安装说明](https://github.com/git-town/git-town/blob/dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70/website/src/install.md)、[v24.2.0 发布附件](https://github.com/git-town/git-town/releases/tag/v24.2.0)。安装文档中的某些下载示例可能指向旧版本；实际实施使用上表版本的发布附件，不复制旧示例 URL。

### R-03：aicp——结果来自 Git，而不是 Agent 的成功叙述

**依据：**[固定版本 README](https://github.com/weskao/aicp/blob/2edfb44505633b65800e8b8e1e8d4238dd23fc02/README.md)、[源码目录](https://github.com/weskao/aicp/tree/2edfb44505633b65800e8b8e1e8d4238dd23fc02/src/aicp)。

aicp 将提交、推送交给已有 AI CLI，随后读取 Git 的提交、ahead/behind 等状态来生成结果。它特别区分 fetch 失败与真正同步成功，避免把陈旧远端跟踪引用当作新鲜证据。这是本项目采用的核心方法：进程退出码与 AI 文本只是一部分观察，最终结论需要可重读的 Git 证据。

首轮不引入 aicp 的整个运行器、多 Agent 回退链、技能安装或推送流程。它的 `--undo` 也不作为本项目的恢复模型：该功能只针对可确认尚未推送的最近提交执行 soft reset，并不恢复任意文件。上游的 Windows 启动器处理值得实现阶段阅读，但不能替代本项目对路径、进程终止和参数传递的原生 Windows 验收。

## 2. Git 官方语义依据

| 参考 | 用于本项目的判断 | 对应设计 |
| --- | --- | --- |
| [git-worktree](https://git-scm.com/docs/git-worktree) | 工作树有各自的 HEAD、index 和文件，但共享仓库中的对象与部分引用等状态；因此隔离工作树不是安全沙箱 | [ADR-0001](adr/0001-thin-cli-composition.md) |
| [git-status](https://git-scm.com/docs/git-status) | 使用机器可读格式，并明确检查未跟踪文件；状态列表本身不是完整内容快照 | [ADR-0002](adr/0002-review-version-binding.md) |
| [git-update-ref](https://git-scm.com/docs/git-update-ref) | 更新引用时可以要求旧 OID 匹配；这不能让外部进程、工作区和远端成为一个原子事务 | [ADR-0002](adr/0002-review-version-binding.md) |
| [git-reflog](https://git-scm.com/docs/git-reflog) | reflog 记录引用变动，不是任意未提交文件的备份 | [ADR-0003](adr/0003-operation-recovery.md) |
| [git-revert](https://git-scm.com/docs/git-revert) | 通过新提交反转已有提交属于另一类恢复动作；首轮不自动将其混入操作级 undo | [ADR-0003](adr/0003-operation-recovery.md) |

上述 Git 文档链接随官方更新；执行证据必须记录实际 Git 版本及使用的参数。候选 commit/tree OID 绑定、脏工作区拒绝策略和成功判据是本项目的工程决策，并非这些上游工具共同提供的现成协议。

## 3. 许可与来源标注

本次核对的三个发布版本均包含 MIT 许可：

- [Crit LICENSE](https://github.com/tomasz-tomczyk/crit/blob/f28f95bea6aa3a37e1a05ca0293a35a474ce93a3/LICENSE)：Tomasz Tomczyk。
- [Git Town LICENSE](https://github.com/git-town/git-town/blob/dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70/LICENSE)：Git Town creators。
- [aicp LICENSE](https://github.com/weskao/aicp/blob/2edfb44505633b65800e8b8e1e8d4238dd23fc02/LICENSE)：Wes Kao。

当前仓库以原创规划文档描述集成方案，没有复制或内嵌上述项目源码。第一轮优先调用独立安装的上游二进制；aicp 只作为机制参考。如果后续复制源码、分发上游二进制或包含其重要片段，应保留对应版权和许可文本，记录文件与版本来源。项目自身的 LICENSE 不替代第三方许可；也不代表上游项目为本项目背书。

## 4. 待验证清单

这些项目已有相关能力，不代表完整组合可用。以下是原始待验证清单；2026-11-26 已完成部分 macOS 探针，实际状态以 [RESULTS-001](spike/RESULTS-001.md) 为准：

- Crit 固定候选内容、会话 ID、评论读取与批准状态的实际接口，及 Windows 下的进程生命周期。
- Git Town 在任务 worktree 中的配置和运行状态位置、非交互失败路径、冲突后继续及限定操作的撤销效果。
- 审查后工作区、候选或基线变化时，薄 CLI 能否准确拒绝旧审查和旧验证结果。
- 未跟踪文件、忽略文件、中文与空格路径、进程中断的处理。
- CLI、Git、Git Town、Crit 服务、浏览器与 AI 助手的实际资源开销；文件下载大小不能代替内存测量。

执行入口：[SPIKE-001](spike/SPIKE-001.md)；验收场景：[ACCEPTANCE](spike/ACCEPTANCE.md)；状态记录：[Feature Ledger](FEATURE_LEDGER.md)。

## SPIKE-002 运行依赖补充（2026-12-02）

可视化 MCP 使用 [官方 Go SDK v1.9.0](https://github.com/modelcontextprotocol/go-sdk/tree/v1.9.0)（MIT）；依赖版本与校验和在仓库 `go.mod` / `go.sum`，实际 stdio、工具 schema 和结构化结果接口由测试及 [MCP 证据](spike/evidence/mcp-visual/README.md) 核验。临时界面是本项目原创 HTML/CSS/JS，不复制第三方界面代码。Playwright 1.61.0（Apache-2.0）仅用于本地浏览器 QA，不嵌入产物或作为 MCP 运行依赖。旧三项目的调研结论保留原日期，不代表本轮重新核查其最新版本。

## 同类产品调研：AI 修改后的代码可视化（2026-12-02）

用户确认的场景：AI 修改代码后打开窗口，用户比较修改前后、浏览文件并反馈给原 AI。现有 `git_review_diff` 已覆盖统一 diff、文件导航和文件级反馈；接线示例见 [MCP 接入说明](MCP_INTEGRATION.md#场景ai-改完代码打开窗口给用户看)。不把实时跟随、左右分栏或行级批注记为现有功能。

本次依据为上游仓库 README、公开集成文档及许可证；Plannotator/difit 另用 Context7 查询官方仓库文档。Crit 的 Context7 检索未匹配到相关项目，改查官方仓库。下面是文档核查，不是安装试用或兼容性验收；主分支文档会变动，未据此升级任何依赖。未统计星数，不用热度替代功能证据。

| 产品 | 与当前需求相关的能力 | 用户反馈如何返回 AI | MCP 与复用判断 | 许可证依据 |
| --- | --- | --- | --- | --- |
| [Diffo](https://github.com/DiffoHQ/diffo) | 本地未提交改动/分支/PR；行内提问与修改请求；Agent 修改后 diff 更新并标记已读内容变化 | 已有 Agent 通过 CLI/poll 接收评论，回答和修复回到同一页面；核心本身不调用模型 | **交互体验最接近**；文档主入口为 Skill/CLI，不能直接声称已有通用 MCP 服务。可参考行内线程、Question/Change 区分、修订标记 | [Apache-2.0 core](https://github.com/DiffoHQ/diffo/blob/main/LICENSE)；README 区分未来 hosted team tier |
| [Plannotator](https://github.com/backnotprop/plannotator) | 本地/PR diff、文件树、split/unified、行级注释；另有计划/HTML 审阅和 Inbox | standalone code review 收集意见并经 stdout 返回当前 Agent；Inbox 让回复返回发起会话 | **MCP 接入优先研究对象**；已明确提供 `plannotator inbox mcp`，但 Inbox MCP 与单次 code review 是不同入口，不能把两者视为相同工具契约 | [MIT 或 Apache-2.0 二选一](https://github.com/backnotprop/plannotator#license) |
| [Crit](https://github.com/tomasz-tomczyk/crit) | 本地 Git diff、行评论、多轮审查，另支持文档和运行页面 | 既有 Agent 启动 CLI、等待审查、读取反馈，再修改 | **轻量实现候选**；Go 单二进制，README 提供 Windows 下载；主路径为 CLI/Agent 集成，本次未确认通用 MCP 服务 | [MIT](https://github.com/tomasz-tomczyk/crit/blob/main/LICENSE) |
| [difit](https://github.com/yoshiko-pg/difit) | GitHub 风格本地 diff、行/范围评论、工作区/暂存/提交/PR、现有页面的变动提示 | 评论可在进程退出时输出 stdout；运行中可用 comment get/add/resolve 交换，不必只靠复制粘贴 | **diff 展示和评论接口候选**；主路径为 CLI/Skill，本次未确认通用 MCP 服务。接入前需探测新文件纳入时的 index 影响，不能默认只读 | [MIT](https://github.com/yoshiko-pg/difit/blob/main/LICENSE) |
| [self-review](https://github.com/e0ipso/self-review) | 本地桌面代码审查、评论和建议、计划批注 | 将反馈写为结构化 XML，供 Agent 读取 | 更适合作为桌面体验参考；文档定位 Linux/macOS，不据此推断 Windows 支持或直接 MCP 回传 | [MIT](https://github.com/e0ipso/self-review/blob/main/LICENSE) |

关键来源补充：[Diffo 的 Agent loop](https://github.com/DiffoHQ/diffo#how-it-works)、[Plannotator code review](https://github.com/backnotprop/plannotator/blob/main/apps/marketing/src/content/docs/commands/code-review.md)、[Plannotator Inbox](https://github.com/backnotprop/plannotator#plannotator-inbox)、[difit Agent 协议](https://github.com/yoshiko-pg/difit/blob/main/skills/difit/SKILL.md)。difit 的官方 Skill 明确说明评论退出回传、运行中评论接口和变动后刷新提示；不能将其概括为“只能手动复制评论”。

另发现 [DiffDeck](https://github.com/GuenoleK/DiffDeck)：公开 README 有 MCP 的 `wait_for_conversation_message` / `add_conversation_reply`，现有 Agent 接收用户消息并回帖，本地 API + Web 两部分，偏审查发现/批准队列。**本次仓库页面未找到明确许可证，不列入已确认可复用的开源候选**；只记录架构参考，不复制代码。

### 对本项目的判断

已经存在与此需求高度相似的产品，尤其 Diffo 的同会话审阅闭环和 Plannotator 的审阅/MCP 能力。本项目的普通“改后给人看”窗口并非独有功能。上述“优先研究”是依据文档作出的选择，尚不是集成或替换决定。

当前采用最小改动：让 Agent 在普通编码任务结束后调用已有 `git_review_diff`，保留同一 task_id 与内容绑定；不新增一个同义 MCP 工具或另一套页面。独立任务 worktree/明确提交范围用于避免把已有用户改动误归给 AI；不能用当前 HEAD 自动推断任务起点。

下一次需要增强窗口时，先为 Plannotator/Diffo/difit 做可丢弃 fixture 探针，再决定复用或保留现有界面。探针需覆盖：未提交/新文件/已暂存内容展示，原 Agent 收到含文件与行号的反馈，内容变动使旧批准失效，取消/超时/退出后收尾，是否意外改变 index/refs，以及 Windows 中文空格路径的原生运行。对 Plannotator 还需核实 Inbox MCP 能否直接承载指定 diff 的反馈；对 Diffo 需核实 poll 的事件确认与重复交付语义。

Diffo README 说明有默认匿名使用事件和可关闭选项；Plannotator 有可选 AI/分享能力。若复用，应只启用本项目需要的人机交互范围，保持既有 Agent 负责推理。上述文档没有证明所有 Git 冲突类型的三方编辑、工作区写回与本项目 MCP 契约可直接组合，不能把代码审阅产品等同于已验收的冲突解决后端。

早期 Crit v0.24.0 固定 OID 审查范围绑定失败仍见 [SPIKE-001 结果](spike/RESULTS-001.md)；这只反映当时的特定集成探针，不代表 Crit 无法查看普通本地 diff，也不证明当前上游已修复该阻塞。
