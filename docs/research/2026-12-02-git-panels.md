# Git 临时面板开源代码调研

> 后续实施更新：SPIKE-003 的快速切片选择参考 SourceGit 的局部布局/历史流程，以保持 Windows 单 Go 可执行文件运行。取舍见 [ADR-0007](../adr/0007-windows-history-spike.md)。下文保留调研时优先探索 Ungit 的建议，不表示已经整体集成 Ungit。


调研日期：2026-12-02（Asia/Shanghai）。目标是由现有 AI 经 MCP 按需打开当前仓库的 Git 客户端面板，覆盖冲突合并、提交图、提交/文件/局部代码历史。

本轮核对 GitHub 仓库、固定提交源码和许可证，并用 Context7 查询编辑器组件文档。以下是源码研究与工程判断，**没有安装、运行或集成这些上游产品，也没有性能测量**；不据此宣称 Windows、MCP 回传或局部逻辑追踪已通过。

## 结论

优先验证 **Ungit 作为按需启动的浏览器 Git 客户端，由薄 MCP 适配层提供仓库定位、生命周期和用户选择回传**。它比继续自己扩写图形 Git 客户端更接近用户要求，但必须先验证关闭、无隐式写入和可限制仓库范围，不能直接包装启动命令后就宣布接入完成。

若整体适配不合适，再评估局部复用：参考 SourceGit 的提交图、文件历史与冲突块交互，使用 CodeMirror merge 承担浏览器编辑与 diff。保留当前 Go/临时页面基础不代表已决定新前端或后端技术栈。

## 候选比较

| 项目 | 已核对的相关能力 | 形态 / 许可证 | 与本项目的关系 |
| --- | --- | --- | --- |
| [Ungit](https://github.com/FredrikNoren/ungit) | 浏览器提交图、提交 diff、仓库 Git 操作、冲突与外部 mergetool 接线 | Node.js + Knockout 浏览器前端；[MIT](https://github.com/FredrikNoren/ungit/blob/b1df1a168b9208766342070ebd42782036dfd18d/LICENSE.md) | 最接近整体复用；需补 MCP 与仓库边界/会话回传 |
| [SourceGit](https://github.com/sourcegit-org/sourcegit) | 提交图、文件历史、blame、版本比较、内置双方与结果的冲突块界面 | C# / Avalonia 桌面；[MIT](https://github.com/sourcegit-org/sourcegit/blob/197646fd4e4cdd344bc9baa21aaedfbb4de53865/LICENSE) | 功能与导航参考优先；桌面控件不能直接嵌进浏览器 |
| [Lazygit](https://github.com/jesseduffield/lazygit) | 提交图、路径过滤历史、冲突标记/块处理、集成场景 | Go TUI；[MIT](https://github.com/jesseduffield/lazygit/blob/a47487d3df729620b5bb907eae350ceea6317f65/LICENSE) | Git 数据处理与边界测试参考；TUI 渲染和控制器依赖较多 |
| [Gittyup](https://github.com/Murmele/Gittyup) | 历史导航、提交列表、diff/blame/文件列表联动 | C++ / Qt + libgit2；[MIT](https://github.com/Murmele/Gittyup/blob/06f13db73dc78a6b72670a5b7966d4272e2da5a7/LICENSE.md) | 参考传统 Git 客户端交互；引入完整桌面栈的成本较高 |
| [CodeMirror merge](https://codemirror.net/docs/ref/#merge) | 可编辑双栏 diff、统一 diff、块接受/拒绝、同步布局 | 浏览器组件；[MIT](https://github.com/codemirror/merge/blob/3bc269331394691dcce9784ba8c93b318d15535f/LICENSE) | 适合局部复用；不提供 Git 读取、提交图或完整三方合并语义 |
| [VS Code Git Graph](https://github.com/mhutchie/vscode-git-graph) | 提交图、提交详情、两提交比较、图内 Git 操作 | VS Code 扩展；[自定义限制许可证](https://github.com/mhutchie/vscode-git-graph/blob/d7f43f429a9e024e896bac9fc65fdc530935c812/LICENSE) | 排除直接代码复用；禁止分发衍生作品，不能当 MIT 开源组件 |

MIT 是所核对仓库主体许可证；引入具体文件、依赖或发行包前仍需核对其第三方许可清单，并保留版权与来源。本轮没有复制第三方源码。

## 具体源码入口与适配成本

### Ungit：先验证整体复用

- [图模型与分页](https://github.com/FredrikNoren/ungit/blob/b1df1a168b9208766342070ebd42782036dfd18d/components/graph/graph.js)：节点、refs、边及增量加载已在浏览器运行模型中组织。
- [提交 diff 组件](https://github.com/FredrikNoren/ungit/blob/b1df1a168b9208766342070ebd42782036dfd18d/components/commitdiff/commitdiff.js)、[Git API](https://github.com/FredrikNoren/ungit/blob/b1df1a168b9208766342070ebd42782036dfd18d/source/git-api.js)：已有图到提交内容的链路；API 接受仓库路径，包含多种写操作。
- [启动器](https://github.com/FredrikNoren/ungit/blob/b1df1a168b9208766342070ebd42782036dfd18d/bin/ungit)、[服务](https://github.com/FredrikNoren/ungit/blob/b1df1a168b9208766342070ebd42782036dfd18d/source/server.js)：可定位仓库打开浏览器，有空闲退出逻辑；启动器和子进程的真正退出范围需运行核验。
- [默认配置](https://github.com/FredrikNoren/ungit/blob/b1df1a168b9208766342070ebd42782036dfd18d/source/config.js)：loopback 绑定，已有 port、forcedLaunchPath、autoShutdownTimeout 等设置；autoFetch 和 autoStashAndPop 默认开启。接入必须显式关闭这些隐式动作，核对有效配置及脏工作区保持。
- [mergetool 说明](https://github.com/FredrikNoren/ungit/blob/b1df1a168b9208766342070ebd42782036dfd18d/MERGETOOL.md)：有外部合并工具接线和标记解决操作；这不能证明具备所需的 base/ours/theirs 可编辑三方浏览器面板。

工程判断：forcedLaunchPath 只负责导航，不能据此认为服务被限制在一个仓库。仓库 allowlist、写动作约束、用户关闭/选中上下文回传均需要专门探针。它不是现成的 MCP 面板组件；不能把其私有 HTTP API 当稳定公共 SDK 承诺。

### SourceGit：面板完整度与交互参考

旧地址 sourcegit-scm/sourcegit 已迁移为 **sourcegit-org/sourcegit**，本次按新地址固定源码。

- [CommitGraph 模型](https://github.com/sourcegit-org/sourcegit/blob/197646fd4e4cdd344bc9baa21aaedfbb4de53865/src/Models/CommitGraph.cs)：根据真实父提交组织轨道与连接，并支持高亮策略；模型中使用 Avalonia 的坐标/画笔类型，需分离或重写才能进浏览器。
- [QueryFileHistory](https://github.com/sourcegit-org/sourcegit/blob/197646fd4e4cdd344bc9baa21aaedfbb4de53865/src/Commands/QueryFileHistory.cs)：文件历史使用 follow 与 name-status，包含重命名/复制状态解析；固定上限 10000。可借鉴数据关系，分页/截断与特殊路径要重新验证。
- [MergeConflictEditor 状态](https://github.com/sourcegit-org/sourcegit/blob/197646fd4e4cdd344bc9baa21aaedfbb4de53865/src/ViewModels/MergeConflictEditor.cs)、[界面](https://github.com/sourcegit-org/sourcegit/blob/197646fd4e4cdd344bc9baa21aaedfbb4de53865/src/Views/MergeConflictEditor.axaml)：双方与结果联动、冲突块采用和未解决检查；rebase 的两侧身份也有明确区分。
- [Blame](https://github.com/sourcegit-org/sourcegit/blob/197646fd4e4cdd344bc9baa21aaedfbb4de53865/src/Commands/Blame.cs)：可作为来源定位参考，blame 本身不是某段代码的全部演变史。

工程判断：作为整体桌面产品需要另一套 UI 生命周期；作为代码来源，MIT 主体具备复用前提，但移植与依赖审计仍有成本。不照搬其命令字符串拼接，本项目保持参数数组调用。

### Lazygit：Go 数据处理与失败场景参考

- [提交加载器](https://github.com/jesseduffield/lazygit/blob/a47487d3df729620b5bb907eae350ceea6317f65/pkg/commands/git_commands/commit_loader.go)：提交与 parent 数据、路径过滤和 follow。
- [提交图](https://github.com/jesseduffield/lazygit/blob/a47487d3df729620b5bb907eae350ceea6317f65/pkg/gui/presentation/graph/graph.go)：轨道计算与终端符号渲染混合；不是可直接导入的浏览器图组件。
- [冲突标记解析](https://github.com/jesseduffield/lazygit/blob/a47487d3df729620b5bb907eae350ceea6317f65/pkg/gui/mergeconflicts/find_conflicts.go)：覆盖 diff3 ancestor、可变 conflict-marker-size 等细节。
- [冲突集成场景](https://github.com/jesseduffield/lazygit/blob/a47487d3df729620b5bb907eae350ceea6317f65/pkg/integration/tests/conflicts)：外部解决、非文本冲突、无末尾换行、不自动暂存等可借鉴测试场景。

工程判断：适合研究 Git 边界和测试；直接整包引入会携带其模型、样式、GUI 上下文等依赖，不因同为 Go 就视作轻量库。

### Gittyup：传统客户端导航参考

[CommitList](https://github.com/Murmele/Gittyup/blob/06f13db73dc78a6b72670a5b7966d4272e2da5a7/src/ui/CommitList.cpp) 与 [History](https://github.com/Murmele/Gittyup/blob/06f13db73dc78a6b72670a5b7966d4272e2da5a7/src/ui/History.cpp) 展示选择提交、历史前进后退及 diff/blame/文件列表联动。[构建说明](https://github.com/Murmele/Gittyup/blob/06f13db73dc78a6b72670a5b7966d4272e2da5a7/README.md) 涉及 Qt 与 libgit2 等依赖。适合参考面板行为；没有证据说明直接拉起桌面进程就能返回 MCP 用户上下文。

### CodeMirror merge：编辑组件而非 Git 客户端

[MergeView 源码](https://github.com/codemirror/merge/blob/3bc269331394691dcce9784ba8c93b318d15535f/src/mergeview.ts) 提供 a/b 双编辑器与块回退控件；[官方文档](https://codemirror.net/docs/ref/#merge)经 Context7 核对了统一 diff 与块接受/拒绝。这些控件操作编辑器内容，不表示 Git 暂存、冲突解决完成或用户批准。

GitHub 镜像 [README](https://github.com/codemirror/merge/blob/3bc269331394691dcce9784ba8c93b318d15535f/README.md) 明确标注已迁往 [新上游](https://code.haverbeke.berlin/codemirror/merge)。本次镜像 package.json 为 6.12.1，**不宣称是最新版本**；新上游在本次 Web 工具不可达。采用前应从实际发行源固定版本并重查许可证。三方来源、冲突区匹配、结果保存与 MCP 回传仍由适配代码承担。

### VS Code Git Graph：许可证排除

[LICENSE](https://github.com/mhutchie/vscode-git-graph/blob/d7f43f429a9e024e896bac9fc65fdc530935c812/LICENSE) 明确不授予分发、转许可或销售衍生作品的权限；GitHub 元数据也未识别为标准 MIT。因此不作为可分发代码来源，不因界面相似就复制其图布局实现。可以描述其公开功能作为产品比较。

## 局部逻辑历史仍有未知项

文件历史、blame 与提交图分别回答“哪些提交改过文件”“当前行来源”“提交父子关系”，不能直接替代用户说的“这段逻辑如何演变”。本轮所读源码没有证明任意跨文件重构的语义追踪。

后续先以确定提交、路径、行范围为输入，验证行范围历史与重命名/移动/重写的边界；AI 的函数定位和语义解释单独标注。保留截断与无法追踪信息，展示可复查的 OID 与差异。

## 下一轮只消除的未知项

1. 用可丢弃脏工作区运行固定版本 Ungit：关闭隐式 fetch/stash，按需启动、仓库定位、退出与子进程清理能否成立？
2. 能否把 API 限在配置仓库，并返回用户选中的提交/文件/比较范围和明确关闭结果？若必须大量修改上游，记录实际改动量，再决定缩减到局部复用。
3. 提交图 → 提交详情/diff → 文件历史能否在一个页面内导航？冲突三方面板能否保留或接入，避免额外常驻客户端？
4. 再考虑 CodeMirror 与 SourceGit 局部移植。任何新依赖、接口和 Windows 承诺均需自己的运行证据。

这些是建议的探针，不是已实现工具或对现有依赖的变更。

## 本次读取的固定提交

| 仓库 | 源码快照 |
| --- | --- |
| FredrikNoren/ungit | [b1df1a168b9208766342070ebd42782036dfd18d](https://github.com/FredrikNoren/ungit/commit/b1df1a168b9208766342070ebd42782036dfd18d) |
| sourcegit-org/sourcegit | [197646fd4e4cdd344bc9baa21aaedfbb4de53865](https://github.com/sourcegit-org/sourcegit/commit/197646fd4e4cdd344bc9baa21aaedfbb4de53865) |
| jesseduffield/lazygit | [a47487d3df729620b5bb907eae350ceea6317f65](https://github.com/jesseduffield/lazygit/commit/a47487d3df729620b5bb907eae350ceea6317f65) |
| Murmele/Gittyup | [06f13db73dc78a6b72670a5b7966d4272e2da5a7](https://github.com/Murmele/Gittyup/commit/06f13db73dc78a6b72670a5b7966d4272e2da5a7) |
| codemirror/merge | [3bc269331394691dcce9784ba8c93b318d15535f](https://github.com/codemirror/merge/commit/3bc269331394691dcce9784ba8c93b318d15535f) |
| mhutchie/vscode-git-graph | [d7f43f429a9e024e896bac9fc65fdc530935c812](https://github.com/mhutchie/vscode-git-graph/commit/d7f43f429a9e024e896bac9fc65fdc530935c812) |

快照来自调研时各仓库默认分支提交读取，不代表正式 release；CodeMirror 特别按已迁移的 GitHub 镜像处理。Context7 的 Ungit 查询返回 Unity 等不相关结果，未使用；Git 面板能力和许可证以以上上游源码为依据。
