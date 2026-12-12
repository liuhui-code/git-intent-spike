# Git Intent Spike

通过 AI 对话操作的 Git 客户端：用户用自然语言下达指令，AI 通过 MCP 按需拉起当前项目的临时 Git 面板，查看历史、未提交改动、比较差异或处理合并冲突，在同一段对话中继续任务。

AI 根据对话确定仓库、提交、文件或代码范围，通过 MCP 打开本次需要的独立临时面板。合并采用三联编辑；历史面板采用上方左右比较、下方分页提交列表与提交信息，选中提交联动刷新。不提供全局导航、跨功能切页或路径表单，见 [ADR-0009](docs/adr/0009-native-git-history.md)。

**SPIKE-003 已实现可运行切片：三方冲突编辑 + 提交图、提交/父基线差异、文件重命名历史、有界代码行历史。** 用户可查看本次范围内的提交与差异，添加行评论，再把评论或选中上下文交回原 AI。参考 SourceGit 的 MIT 父轨道布局与文件历史流程，具体来源和许可证见 [NOTICE](third_party/sourcegit/NOTICE.md)。

**平台顺序：Windows x64 优先，macOS 次之。** Windows `.exe` 已交叉构建，提供 [Windows 使用/验证入口](docs/WINDOWS_QUICKSTART.md) 和先 Windows 后 macOS 的 [原生 CI](.github/workflows/native-spike.yml)。当前只有 macOS 原生 fixture/浏览器证据，Windows 原生与自动开浏览器仍待验证；不把交叉编译叫运行成功。

旧 Git Town/Crit 编排、候选冻结和审批代码保持删除；没有内置模型、常驻后台或 Node/.NET 运行时依赖。源码取舍和验收见 [SPIKE-003](docs/spike/SPIKE-003.md)、[ADR-0007](docs/adr/0007-windows-history-spike.md)。
## 当前怎么用

构建需要 Go >=1.25 和 Git，运行不依赖 Git Town 或 Crit：

```sh
go build -o bin/git-intent ./cmd/git-intent
```

在支持 stdio MCP 的 AI 客户端添加配置，替换程序绝对路径。下面是常见的 JSON 配置形态；具体配置入口与格式以 AI 客户端为准。Windows 示例见 [快速接入](docs/WINDOWS_QUICKSTART.md)，完整参数与 AI 调用顺序见 [MCP 接入](docs/MCP_INTEGRATION.md)：

```json
{
  "mcpServers": {
    "git-visual": {
      "command": "/absolute/path/bin/git-intent",
      "args": ["mcp"]
    }
  }
}
```

配置不绑定项目。Agent 根据用户描述与工作区上下文定位仓库，每次开面板通过 `worktree` 传入仓库或 linked worktree 的绝对路径；目标不明确时由 Agent 在对话中澄清。

对 AI 说“打开这个分支的提交图”，调用 `git_open_history`；说“看 src/validation.go 的历史”时传 `path`，加 `start_line` / `end_line` 可试验局部代码行历史，`page_size` 控制每页条数（默认 20，1–100）。只复用 Git 原生历史（包含尚未 push 的本地提交），不自建 IDE 式 Local History，也不提供 `git_show_local_history` 工具。每种调用直接打开对应面板；页面只保留本次内容的局部选择、行评论和关闭/返回操作；`git_ui_result` 把结果送回原会话。浏览不需要批准，支持脏工作区，不写文件/索引/refs。

对 AI 说“看看本地还没提交的改动”，调用 `git_open_changes`，传入 `worktree`，也可通过 `path` 限定文件。复用历史页面的上方双栏比较、下方文件列表，分别展示已暂存、未暂存和未跟踪文件。支持逐行评论并跨文件/暂存区域保留草稿；评论通过 `local_line_comments` 回传，选择通过 `local_selection` 返回真实比较身份；外部编辑、暂存或 HEAD 变化后需重新打开。只读查看，不创建 Local History。

双栏比较支持 IDE 式“聚焦差异 / 展开全部”、逐段展开或收起相同代码，以及上一处/下一处跳转（`Alt+↑ / Alt+↓`）。默认保留差异前后 3 行；折叠不改变原始行号或评论。

对 AI 说“打开这个 merge 的冲突面板，我来合并”，调用 `git_resolve_conflicts`。用户比较真实 index stage 1/2/3、编辑并确认文件；仅保存明确确认的工作区文件，不自动暂存或继续 merge/rebase。冲突保存前仍核验内容；只支持普通文本。

页面按需监听本机 loopback，明确关闭/到期/断连后收尾。远程 Agent 的跨机器页面访问、跨文件语义追踪、完整 Git 写操作仍不在本轮范围。
参数和生命周期见 [MCP 接入](docs/MCP_INTEGRATION.md)。`agent`、`begin`、`sync`、`candidate`、`review` 等旧命令已移除，旧 MCP `git_review_diff` / `git_select_changes` 也不再注册。

## 验证与文档

```sh
go test -race ./...
go vet ./...
```

[浏览器演示](demo/README.md) 只使用可丢弃 fixture 和合成操作，不调用模型、不访问业务仓库。当前上下布局与原生 Git 分页见 [UI-003 证据](docs/spike/evidence/ui-003/README.md)；此前三联合并与行评论见 [UI-002 证据](docs/spike/evidence/ui-002/README.md)；先前历史切片见 [历史面板证据](docs/spike/evidence/history-panel/README.md)；[清理证据](docs/spike/evidence/panel-cleanup/README.md) 仅描述当时的双工具版本。真实用户/AI 客户端可用性、Windows 与性能证据仍待补。

- [产品立意](docs/PRODUCT_INTENT.md) · [当前方向 ADR-0006](docs/adr/0006-conversational-git-panels.md)
- [功能账本](docs/FEATURE_LEDGER.md) · [验收矩阵](docs/spike/ACCEPTANCE.md)
- [历史 SPIKE-001 结果](docs/spike/RESULTS-001.md) · [历史 SPIKE-002](docs/spike/SPIKE-002.md)
- [参考来源](docs/REFERENCES.md) · [协作约定](AGENTS.md)

本仓库原创内容使用 [MIT License](LICENSE)。上游保留各自版权与许可证。SourceGit 的简化布局改写保留 [MIT 许可证与来源](third_party/sourcegit/NOTICE.md)。
