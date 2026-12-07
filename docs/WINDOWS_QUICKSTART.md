# Windows 优先：快速运行 SPIKE-003

运行需要 Git for Windows 与系统浏览器；构建需要 Go >=1.25。程序本身不需要 Node、.NET、Git Town 或 Crit。

当前 macOS 主机已生成 `bin/git-intent-windows-amd64.exe`，属于交叉编译产物，尚未在 Windows 原生执行。可将其复制为 Windows 上的 `C:\Tools\git-intent.exe`，或在 Windows 仓库根目录构建：

```powershell
go build -o bin/git-intent.exe ./cmd/git-intent
.\bin\git-intent.exe --help
```

在支持 stdio MCP 的 AI 客户端配置（按实际路径替换）：

```json
{
  "mcpServers": {
    "git-visual": {
      "command": "C:\\Tools\\git-intent.exe",
      "args": ["mcp"]
    }
  }
}
```

配置只指定程序位置，项目路径由 Agent 根据对话定位，并在每次开面板时通过 `worktree` 传入，例如 `{"worktree":"D:\\项目\\my-repository","wait_seconds":0}`。同一 MCP 进程可以打开不同仓库的独立面板。

然后直接对原 AI 说：

- “打开这个分支的提交图，我想看最近的演变。”
- “打开 src/validation.go 的文件历史。”
- “追一下 src/validation.go 第 10 到 25 行的修改历史。”
- “看看当前项目本地还没提交的改动。”
- “打开这次 merge 的三方冲突面板，我来合并。”

AI 使用 `git_open_history`、`git_open_changes` 或 `git_resolve_conflicts`；浏览器页面按需启动。AI 先指定提交、文件或代码范围，页面上方左右比较变更前后内容，下方分页展示提交，并显示完整提交信息；点击提交联动刷新，merge 可明确选择另一父基线。支持行评论，最后提交评论、交回所选内容或明确关闭，结果回到原 AI。不提供全局导航或自建 Local History。完整参数见 [MCP 接入](MCP_INTEGRATION.md)。

未提交改动复用历史双栏比较页面，下方按文件列出已暂存、未暂存、未跟踪项，返回 local_selection；外部改动后需重新打开。这一功能同样没有原生 Windows 运行证据。

默认打开系统浏览器。宿主不在同一台电脑时，loopback 页面无法直接访问；本轮不提供远程转发。初次调用建议 wait_seconds:0，再通过 git_ui_result 等待同一 session_id。

## 原生 Windows 验证

在 Windows PowerShell 5.1 或 PowerShell 7，从仓库根目录运行（脚本本身尚无原生运行证据）：

```powershell
.\scripts\verify-spike.ps1 -Evidence output/windows-native
```

完整检查另需 Node/npm，会用 demo/package-lock.json 安装固定 Playwright 1.61.0 和 Chromium，仅用于测试。脚本构建 `.exe`，执行 Go 测试/vet，再通过真实 stdio + Chromium 跑历史与冲突 fixture，保存命令、退出码、Git OID、截图和源码/二进制散列。fixture 使用中文/空格路径与脏工作区，不访问业务远端、不推送。

只做 Go/Git 检查可跳过浏览器：

```powershell
.\scripts\verify-spike.ps1 -SkipBrowser -Evidence output/windows-go-only
```

自动回归使用 --no-open，不能替代在交互式 Windows 桌面验证默认浏览器自动拉起。取得实际输出前，Windows 原生、PowerShell 脚本和自动拉起都保持待验证。

[原生 CI 定义](../.github/workflows/native-spike.yml) 先运行 Windows job，再运行 macOS；Actions 固定到具体源码提交。源码已推送 GitHub；CI 定义本身不算运行证据，执行状态与结果以 [Actions 记录](https://github.com/liuhui-code/git-intent-spike/actions) 为准。此文档仍不据此宣称 Windows 原生验证通过。

## macOS 次级入口

```sh
go build -o bin/git-intent ./cmd/git-intent
```

同一 MCP 配置换成 macOS 的二进制绝对路径即可，仓库路径仍由 Agent 按调用传入。当前有 macOS x86_64 合成 fixture/浏览器运行证据；Apple Silicon 原生运行仍未取得证据。此 spike 不宣称生产可用或完成跨平台验收。
