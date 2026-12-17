# Spike 验收矩阵

> 2026-12-02 清理更新：当前代码已清理：旧 CLI/Agent 及 MCP 审批/文件选择移除。AC-01—14 保留历史判定；当前保留能力单独按 AC-18 验证，不继承旧四工具 schema 结论。


关联：[任务说明](SPIKE-001.md) · [Feature Ledger](../FEATURE_LEDGER.md) · [ADR](../adr/README.md)

**2026-11-26：已执行 macOS Go 核心测试和真实 Git Town fixture。完整结果如下；blocked 项不计通过。** 详见 [RESULTS-001](RESULTS-001.md) 和 [证据索引](evidence/README.md)。

## 执行约定

在可重建的本地 fixture 上执行；远端使用本地 bare repository，避免真实远端写入。每次运行记录项目提交、Git/Go/Git Town/Crit 版本、操作系统、架构、时间、步骤、实际结果与证据路径。使用完全独立的 fixture 或明确重建步骤，不能依赖上一个场景恰好留下的状态。

未实现用 `blocked` 并解释，实际运行不符合预期用 `fail`，符合预期用 `pass`。终端截图可补充交互体验，核心断言应保留可复查的 Git 对象、状态输出和命令结果。AI 口头确认不作为通过依据。

## 场景

| ID / 关联功能 | 准备与操作 | 通过条件 | 当前结果 / 证据 |
| --- | --- | --- | --- |
| **AC-01 正常闭环**；FL-001、002、003、005、008 | 从干净 fixture 创建任务；本地 remote 的主分支已有无冲突新提交；执行同步；冻结候选；在 Crit 评论；AI 修订并再次审查；执行规定验证；活动任务期间尝试启动第二个任务 | 任务、分支、任务起点、实际审查基线、两轮候选与评论可关联；审查显示真实变更；最终状态由 Git 后置条件、对应版本的审查及验证共同得出；本地 remote refs 未因工作流被推送改变；第二个活动任务被拒绝 | **blocked**：任务、两轮候选、验证和 no-push 已跑；Crit 固定范围初始化未完成，缺真实人工评论/批准闭环。[演示](evidence/run-3/demo.json)、[Crit](evidence/probe-crit.json) |
| **AC-02 冲突与继续**；FL-002、003、005、008 | 主分支与任务分支修改同一小文件的同一处，触发可预期冲突；AI 编辑解决结果；执行继续；冻结得到的候选提交并由用户审查 | 冲突时准确报告未合并路径并暂停；解决后索引无未合并项，内容满足 fixture 的业务断言；继续动作、候选提交与正式审查可追溯；`--no-push` 约束仍成立 | **blocked**：真实冲突、索引暂停、解决后 continue、业务断言及 no-push 通过；正式人工审查未完成。[冲突证据](evidence/run-3/conflict-continue-no-push-task.json) |
| **AC-03 审查及验证过期**；FL-003、004、005、008 | 完成一次候选审查和验证后，分别改变候选文件、仅修改索引、增加范围外未跟踪文件、移动 candidate ref、改变 review base；逐个使用独立 fixture 重复检查 | 每种相关变化均被检测；不得沿用旧的审查/验证宣布新状态“已核验”；报告变化原因；修订成新候选后重新关联审查和验证；仅 task ID 相同不能绕过检查 | **blocked**：文件、仅索引、untracked、candidate ref、base ref 与隐藏索引标志的过期检测通过；未取得真实审查后过期证据。[测试](evidence/go-test.txt) |
| **AC-04 有限撤销与后续修改保护**；FL-006、008 | A：在独立 fixture 中，执行一项可撤销的 Git Town 操作后立即撤销，期间不再生成审查修订提交；B：另一 fixture 在该操作后增加用户的未提交修改，再请求撤销；C：操作后已形成新的候选提交，或操作记录/引用状态已不匹配时请求撤销 | A 核验本次支持范围内的分支/引用与文件状态；B、C 在破坏性动作前停止并保留现场；报告准确说明撤销范围，不宣称恢复整个任务或任意 AI 文件改动 | **pass（macOS fixture）**：立即撤销恢复本地分支/worktree；后续脏文件、新候选提交、外部 Git Town 操作身份变化均拒绝覆盖。[演示](evidence/run-3/demo.json) |
| **AC-05 脏工作区**；FL-001、008 | 分别准备已暂存修改、未暂存修改、未跟踪文件；尝试开始任务 | 每种情况均指出阻塞路径并退出；调用前后文件内容、索引与 refs 保持不变；没有自动 stash/reset/clean；不给出“已隔离成功”的虚假结果 | **pass（macOS）**：staged/unstaged/untracked 三种脏起点均拒绝；refs、index、文件保留。[TestDirtyBeginPreservesState](evidence/go-test.txt) |
| **AC-06 失败、中断与重试**；FL-002、005、006、008 | 分别模拟依赖缺失、子进程非零退出、fetch 失败、Crit 不可读/返回异常、只有完成事件而缺少明确批准、验证失败、Git 命令进行时中断；在失败后读取状态并重试 | 明确区分失败、未知及等待用户处理；不凭日志中的成功文字宣称完成；fetch 失败不得报告远端已同步；缺少明确批准不得报告已批准；重试先重新核验，不重复产生已完成操作；原始退出码和可定位原因可查；状态写入中断不能让损坏记录变成成功 | **blocked**：依赖缺失、fetch 失败、验证非零/修改内容、验证进程超时、损坏记录已测；缺 Git 操作中断、完整 Crit 异常/明确批准与进程树证据。[测试](evidence/go-test.txt)、[fetch](evidence/run-3/fetch-failure-no-success-task.json) |
| **AC-07 Windows 原生运行**；FL-007、008 | 在真实 Windows x64 环境，分别使用普通路径和包含中文、空格的路径；执行正常闭环、冲突继续、版本失效、独立操作撤销及一次中断；记录终端、安装方式和依赖版本 | `.exe` 与必要 `.cmd/.bat` 调用行为正确；命令参数与路径无截断/转义误用；实际子进程退出状态正确传播；提交 Windows 原生输出证据；交叉编译产物本身不算通过 | **blocked**：本轮只有 macOS x86_64；无原生 Windows 主机/输出。[环境](evidence/environment.json) |
| **AC-08 资源测量**；FL-007、008 | 在已注明配置的 Windows 环境，测量空闲基线、首次启动、等待审查、再次审查及退出后状态；至少重复三次，记录原始读数 | 标明 Windows 版本、CPU/RAM、浏览器是否已启动、工具版本、仓库文件/提交规模和测量方法；分别列 CLI、Git、Git Town、Crit、浏览器和 AI 助手的进程/进程树读数；报告持续进程、峰值/采样限制及总观察值；没有把二进制大小当 RAM | **blocked**：没有 Windows 进程资源采样，未声明内存或启动耗时结论。[结果](RESULTS-001.md) |
| **AC-09 可重复演示与产物**；FL-008 | 依文档从零重建 fixture；另一轮重新执行核心正常及冲突场景；按交付清单检查仓库 | 不依赖作者本机隐含配置或真实远端权限；提供可复现步骤、实际操作步数和等待点、证据索引、失败/未知项及 Go/Adjust/No-go 结论；账本状态与证据一致 | **pass（本轮收缩范围）**：fresh fixture 两轮重复正常/冲突/恢复核心路径；代码、文档、证据、操作数和 Adjust 结论齐备。完整人工/Windows 闭环不计通过。[演示](../../demo/README.md)、[run-2](evidence/run-2/demo.json)、[run-3](evidence/run-3/demo.json) |
| **AC-10 新文件与忽略文件边界**；FL-001、004、008 | 在任务过程中新增一个纳入任务范围的文件、一个未声明的新文件和一个忽略文件；检查候选生成、审查、验证和恢复行为 | 纳入范围的新文件出现在候选树和审查中；未声明新文件被明确报告并阻止使用不完整候选继续；忽略文件不自动入库、不自动删除，fixture 中内容保持；记录所选范围，避免 `git status` 摘要被误当完整快照 | **blocked**：新文件入候选树、范围外文件拒绝、ignored 保留、仅索引越界拒绝均通过；Crit 新文件正式审查未完成。[测试](evidence/go-test.txt)、[ignored 恢复](evidence/run-3/undo-immediate-task.json) |

## Agent 接入补充验收

**AC-11 / FL-009**：通过真实编译产物的 `agent` 入口，以参数数组运行正常同步、冲突继续、候选冻结、验证通过/非零及版本过期；每次 stdout 恰好一个 JSON 对象，包括退出 1/2；协议退出码与进程一致。测试脏起点保留、损坏记录、锁定/中断、旧验证失效及反馈文本不可冒充批准。提供 Agent 可读的接线/状态处理说明。验收范围是 macOS 上的参数与 JSON 契约，不包含真实自定义模型推理、Crit 人工批准或 Windows 运行。

当前：**pass（macOS 参数/JSON 契约）**。完整 Go 测试退出 0；最终编译产物的正常/真实冲突两条流程通过，源码与二进制 SHA256 已记录。见 [测试](evidence/agent-integration/go-test.txt)、[演示](evidence/agent-integration/demo.json)、[说明](../AGENT_INTEGRATION.md)。既有 AC-01—AC-10 的结果和阻塞不因此改变。

## MCP 可视化验收（SPIKE-002）

下列验收仅指 macOS 可丢弃 fixture 上的协议、Git 后置条件和自动点击闭环。用户可用性、真实 AI 客户端接入、Windows 与性能没有计入通过；AC-01—AC-11 的原判定保留。

| ID / 关联功能 | 场景与通过条件 | 当前结果 / 证据 |
| --- | --- | --- |
| AC-12 / FL-010 | 官方 SDK 经 stdio 完成初始化、schema 和工具发现；仅暴露三个视觉能力及结果等待工具。等待中的调用在浏览器提交后收到相同 session/task 的人类结果；pending 不算批准；工具错误可识别 | **pass（macOS 合成）**：[协议测试](evidence/mcp-visual/go-test.txt)、[真实 stdio + Chromium](evidence/mcp-visual/browser-demo.json) |
| AC-13 / FL-010 | 真 merge/rebase 索引 stage 1/2/3；文本编辑保存，修改/删除冲突可明确删除；不暂存/继续/提交；保存前原内容有备份；外部文件/索引/引用/未跟踪变化使旧决定失效；二进制、非法路径不写入 | **pass（macOS fixture）**：[Go 测试](evidence/mcp-visual/go-test.txt)、[浏览器冲突回传](evidence/mcp-visual/browser-demo.json)。不声称多文件事务或全部 Git 冲突类型支持；部分写入状态已实现，磁盘故障注入尚未覆盖 |
| AC-14 / FL-010 | diff 审查意见/明确批准/要求修改和中文空格路径选择回传；保持索引；批准后外部变化失效；取消/到期/MCP 退出收尾；鉴权/Origin 拒绝；结束后 HTTP 停止；320px 页面不横向溢出 | **pass（macOS 合成）**：[测试](evidence/mcp-visual/go-test.txt)、[浏览器与截图](evidence/mcp-visual/README.md)。没有真实用户/模型结论 |

## Git 历史面板规划验收（ADR-0006）

以下已由 SPIKE-003 执行有界切片验证；macOS 与 Windows、行范围试验与完整语义追踪分别记录，不改写旧证据。

| ID / 关联功能 | 场景与通过条件 | 当前结果 / 证据 |
| --- | --- | --- |
| AC-15 / FL-011 | 在包含分叉、merge、重命名和未提交修改的 fixture 打开提交图；核对 OID/父关系，点选提交进入详情及按明确父基线展示的 diff，再进入文件历史与版本比较。分页的范围/截断可见，未加载的父节点不误标为根；重命名来源和识别限制可见 | **pass（macOS 有界 fixture）**；merge/两父基线、根提交、分页、中文路径、重命名与同页浏览已跑，浅仓库/replace refs 明确拒绝。[SPIKE-003](evidence/history-panel/README.md) |
| AC-16 / FL-012 | 以确定提交、路径及行范围打开局部代码历史；用已知修改和无关修改核对结果，展示对应提交与片段差异；包含移动/重写等无法可靠追踪的场景并报告局限，不能用整文件历史冒充逻辑追踪 | **部分 implemented**；Git -L 探针/行范围 diff/返回范围已跑，未覆盖跨文件重写/语义无法追踪验收，不将完整 AC-16 计通过。[证据](evidence/history-panel/README.md) |
| AC-17 / FL-013 | 用户通过 AI 主动开只读面板，页面内连续导航；脏工作区可浏览，操作前后文件/索引/refs 不变；关闭/取消和明确选中的提交/路径/范围经真实 MCP 返回原 AI，不产生批准。刷新不继承审批；关闭/到期/断连收尾并明确会话结果 | **pass（macOS 合成协议/浏览器）**；真实 stdio、同页导航、只读前后、返回完整上下文/关闭、鉴权/Origin、到期/监听器收尾已跑；真实 AI 客户端人工使用另行记录。[证据](evidence/history-panel/README.md) |

## 清理后的冲突面板验收

**AC-18 / FL-014：pass（macOS 合成 fixture 契约）。** 仅发现冲突编辑和结果等待两个 MCP 工具；旧 review/select 面板和审批动作拒绝；源码不含 CLI/Agent 编排。真实 stdio + 浏览器采用提案、确认并保存，只写工作区，索引/HEAD 不变，原 task/session 收到结果。保留 merge/rebase、修改/删除、二进制/非法路径、外部修改、取消/到期/监听器关闭测试；race、vet、构建与冲突浏览器回归通过。[运行记录](evidence/panel-cleanup/README.md)。不覆盖历史面板、真实人工/AI 客户端、Windows 或性能。

## Windows 优先验收（SPIKE-003）

**AC-19 / FL-015：implemented，Windows 原生 blocked。** 要求在真实 Windows x64 运行 PowerShell 验证脚本：普通/中文/空格路径、真实 exe stdio MCP、提交/文件/行历史和冲突回传、未授权/越界拒绝、取消/退出与文件/索引/refs 保持；交互式桌面另验证默认浏览器打开。记录系统、Git/Go/Node 版本、二进制与源码散列、命令、退出码、OID 与截图。当前只有 Windows amd64 交叉构建和未执行的原生脚本/CI；macOS 已跑不能代替本项。[入口](../WINDOWS_QUICKSTART.md)、[证据](evidence/history-panel/README.md)。

## 历史面板视觉修订验收

**AC-20 / FL-016：pass（macOS Chromium 合成布局/交互）。** 在桌面与 390px 窄屏完成图→父基线/两提交比较→重命名文件历史→代码范围→回传/关闭，保持文件/索引/refs。核对图节点居中、旧新行号与以 ---/+++ 开头的真实代码行、基线切换选择、键盘展开范围和留言；截图检查不遮挡代码，无整页横向溢出、无页面异常。用户审美认可、完整可访问性审计与 Windows 原生视觉不计通过。[证据](evidence/ui-001/README.md)。

## 关键断言的实现提示

实现时应优先验证可观察后置条件，而不是复刻实现逻辑。下列是需证明的性质，不是已实现的测试函数或 API。

### 内容与审查

- 获取真实 commit/tree OID，保留明确的 base 与 candidate；任务起点与实际 review base 分别记录。验证完整对象标识，不使用短 SHA、分支名或任务名替代内容身份。
- 检测候选提交之外的 index、tracked working tree 和 untracked 变化；仅 `HEAD` 没变不足以证明内容没变。
- 在审查启动、结果接收和报告“已核验”前核对关联。若运行期间内容发生变化，必须使当前轮结果过期；这不承诺阻止外部进程并发修改。
- 候选更新后，旧评论可以保留作参考；旧批准和旧验证结果不能自动转移到新候选。

### Git 操作与恢复

- 使用机器可读输出识别未合并索引项和工作区状态，避免解析本地化的人类输出。保留退出码，明确命令未运行、运行失败、状态不明的区别。
- 在 local bare remote 上检查 refs，确认正常路径和 `continue` 路径都没有产生未经任务约定的推送。
- 撤销前比较记录的操作和当前状态；撤销后重新核验支持范围。部分失败应报告部分失败，不补一条笼统的成功提示。
- 故障注入仅在 disposable fixture 进行。未知状态优先停止写入、展示事实和可执行下一步，不自动尝试具有更大破坏范围的命令。

### Windows 与资源

- 参数通过子进程参数数组传递；实际覆盖中文、空格、引号等命令边界。是否需要特殊处理 Windows 脚本启动器由所选工具的实际形态决定。
- Working Set、Private Bytes 等指标含义不同；选定指标后写清定义。浏览器多进程及已有会话会影响归因；无法精确归因时应报告方法局限，不把剩余内存算成零。
- 退出 `git-intent` 不代表 Crit、浏览器或 AI 助手已退出；记录谁继续运行以及为什么。首轮要求真实数据和可复现方法，不预设虚假的资源达标数字。

## 建议证据记录结构

```text
scenario: AC-xx
result: pass | fail | blocked
project_commit: <实际提交>
environment: <操作系统、架构、终端、机器配置>
tool_versions: <实际执行得到的版本>
fixture: <创建步骤或脚本与输入>
steps: <实际执行动作>
observed: <实际结果，不只写“符合预期”>
git_state: <相关对象、refs、状态或保存位置>
artifacts: <日志、测量、截图的仓库相对路径>
limitations: <未覆盖内容与已知限制>
```

上面是记录模板，不是已有执行结果。实施阶段的证据存入 `docs/spike/evidence/` 后，回填本矩阵；不要创建带有占位成功值的报告。

## AC-21：AI 定位的独立临时面板与行评论

pass（macOS 合成 fixture/MCP/Chromium）；Windows 原生未验证。提交、文件及局部范围由 MCP 参数分别直接打开，无全局侧栏、模式切换、路径表单或通用留言。合并桌面左当前/中可编辑结果/右传入同屏，共同祖先按需查看，确认保存只写明确文件且不暂存。范围历史直接展示主要 diff。行评论绑定完整比较身份与行文本，服务端重新核验；评论编辑、跨局部查看保留及回到原 AI 已跑通；关闭有草稿需明确丢弃。只读路径核对文件/索引/refs 不变，窄屏无整页横向溢出。旧空路径侧栏错误先复现再移除入口。[证据](evidence/ui-002/README.md)。

## AC-22：原生 Git 历史的双栏比较与分页提交联动

pass（macOS fixture/MCP/Chromium），Windows 原生未验证。上方两栏分别展示父/所选提交内容，下方多行提交列表支持分页，选中提交与明确 merge 父基线联动；完整消息、作者、时间、OID、父提交及路径可见。文件翻页保留重命名历史；纯重命名不产生虚假新增行；Git -L 每页对应真实提交与片段。评论跨页保留且双栏后续行对齐，原 MCP 回传保留 OID/base/path/side/line/text；文件/索引/refs 不变。没有自建 Local History、采样缓存或新增工具。[证据](evidence/ui-003/README.md)。

## AC-23 / FL-019：由 Agent 按调用指定仓库

验收范围：不指定 `-C`，从非 Git 目录启动并完成真实 stdio 握手；同一进程按 `worktree` 打开两个独立仓库与 linked worktree，已有面板继续读取自己的内容与完整 OID；缺失/相对/非 Git/不存在路径均拒绝且不创建会话。冲突 A 的锁拒绝 A 的打开/保存，同时 B 可保存；A/B 保存与结果复核各留在自己的仓库，索引不变。纯历史浏览不写文件、索引、refs 或 Git 元数据。旧显式 `-C` 仍拒绝其他仓库。

pass（macOS 合成 fixture、真实 stdio/HTTP）。结果见 [动态仓库证据](evidence/dynamic-repository/README.md)；Windows 原生与真实 AI 客户端人工使用单独计，不由 macOS fixture 或 Windows 交叉编译推定。

## AC-24 / FL-020：复用历史页面查看本地未提交改动

通过条件：真实 stdio 发现并调用 git_open_changes；Agent 逐次传仓库路径，可限定文件；双栏分别展示 HEAD→索引、索引→工作文件、空内容→未跟踪文件，切换文件联动。覆盖同一文件同时已暂存与未暂存、删除、重命名、空文件、二进制说明、干净仓库、尚无首次提交与中文/空格路径。工作文件（包括状态不变的等长编辑）、索引和 HEAD 变化后拒绝旧比较；结果读取重新核验。伪造路径/区域/内容身份、越界文件、符号链接、超限内容或冲突状态明确拒绝。原始文件、Git index、refs、objects 与其他 Git 元数据保持不变；不产生批准、持久快照或假历史提交；历史/冲突回归通过。

pass（macOS 合成 fixture/stdio/Chromium），结果见 [本地改动证据](evidence/local-changes/README.md)；macOS fixture/浏览器、Windows 交叉构建与原生 Windows 分开计证据。

## AC-25 / FL-021：IDE 式差异展开、聚焦与上下导航

在真实 MCP/浏览器 fixture 中，对有三处非连续变更和长相同段的比较验证：默认折叠且保留前后 3 行；逐段展开/收起同步两栏，全部展开/重新聚焦可逆；按钮和 Alt+↑/↓ 更新计数、高亮、滚动位置和真实变更行焦点，首末项禁用且不循环。评论输入框不触发导航；折叠/导航保留草稿、评论、后续行对齐和真实回传行号/文本。切换文件/提交重置当前差异。无文本差异禁用导航；纯删除聚焦旧侧、纯新增聚焦新侧。历史、代码范围和未提交页面共用实现，窄屏无整页水平溢出；文件/索引/refs 保持不变。

pass（macOS 合成 fixture/stdio/Chromium），结果见 [差异导航证据](evidence/diff-navigation/README.md)；macOS 合成交互、Windows 交叉构建与原生 Windows 分开记录。

## AC-26 / FL-022：本地未提交改动逐行评论

已暂存、未暂存、未跟踪文本可添加左右侧行评论，跨文件/区域保留草稿并编辑；同文件同一行不同区域不混淆。提交经服务端核对完整本地比较身份及实际行文本后，通过同一 MCP task/session 的 local_line_comments 回传；不冒充历史提交或批准，不写文件/索引/refs/结果元数据。伪造身份/文本、重复、超限和错误动作拒绝；关闭明确丢弃。工作文件/索引/HEAD 外部变化在提交与结果读取时拒绝为 stale，无法核验为 unknown。

运行证据见 [本地评论](evidence/local-comments/README.md)；macOS 合成 fixture/stdio/Chromium、Windows 交叉构建和 Windows 原生分别记录。

## AC-27 / FL-023：暗色 Git 面板

历史、代码范围、本地改动/行评论与冲突页默认暗色；内容区、表单、提示、加载/结束状态无遗留白底；新增/删除、选中/禁用与键盘焦点保持可辨认。桌面与窄屏布局、既有评论回传和冲突保存保持可用。

pass（macOS 合成 fixture/stdio/Chromium）；[运行记录、对比度计算与截图](evidence/dark-theme/README.md)。Windows 只有交叉构建，未取得原生或人工可访问性验收。

## AC-28 / FL-024：面板启动性能与持续响应

分别复现大文件导航慢与使用后失效，记录 MCP 打开和导航到首个真实可用操作的耗时；用 HTTP、MCP、主线程心跳/长任务、DOM/JS 堆及后端进程读数区分原因。折叠内容不生成隐藏的大量节点；大段展开让出主线程并在切换文件后停止；导航取消过时请求。活动面板跨过原 15 分钟期限仍可交互，空闲/被动轮询不无限续期。断连、响应超时、到期不丢当前页草稿、不隐含保存或提交；恢复连接后仍需明确提交。历史、本地改动、评论身份及冲突保存回归通过，只读路径不修改工作文件、索引或 refs。

pass（macOS 合成 fixture/真实 MCP/Chromium）：100,000 行历史导航中位数 15.44s → 0.56s，本地改动 2.61s → 0.38s；修复前约 900s 到期失效，修复后配置 960s、172 轮全部成功，回收后节点/监听器稳定。长跑与最终版仅两处提示文字差异，最终版另做浏览器回归。结果见 [性能与持续运行证据](evidence/panel-performance/README.md)；仅 macOS fixture/Chromium，Windows 原生另行记录。

## AC-29 / FL-025：未提交改动真实鼠标切文件

对照 cfb58c0 与 790d19f，核对服务 PID/二进制与组装页面身份；真实鼠标逐次/首次加载中/快速切换，慢 Git 下复现取消引起 unknown。修复后取消/期限不结束会话，后续读取仍核验真实内容；旧渲染立即停止、旧响应不覆盖最新文件、旧 finally 不清除新加载状态。保留外部变化 stale/unknown、只读指纹、首屏性能及活动续期回归。

pass（macOS 合成仓库、独立 MCP、headed Chromium）。[完整对照与运行证据](evidence/local-navigation/README.md)；Windows 仅交叉构建。本轮真实活动续期与被动不续期测试通过，没有重复 16 分钟长跑。
