# SPIKE-002：可视化 MCP 运行证据

> 2026-12-02 清理更新：本目录保留清理前四工具版本证据。审批/文件选择和旧 CLI/Agent 代码已删除；下面旧重建说明不能在当前版本复现四工具场景。当前脚本仅回归冲突面板，见 [清理后证据](../panel-cleanup/README.md)。


2026-12-02，macOS x86_64。只使用项目自造的可丢弃 Git fixture、合成提案和自动浏览器点击；没有调用模型、读取业务代码或操作真实远端。用户/AI 客户端可用性、Windows 原生运行与资源测量未验证。

| 产物 | 说明 |
| --- | --- |
| [environment.json](environment.json) | 实际 Go/Git/Node/SDK/系统版本、基准 HEAD、最终二进制 SHA256 |
| [manifest.json](manifest.json) | 当前未提交实现、文档、演示脚本与证据的内容散列；基准 HEAD 不是本轮实现版本 |
| [checks.json](checks.json) | 构建、race 全回归、vet、浏览器脚本的实际参数、时间、cwd、退出码 |
| [initial-race-failure.txt](initial-race-failure.txt)、[initial-race-checks.json](initial-race-checks.json) | 首次 race 检查发现超时计时器初始化竞争；失败保留，修复后重新执行，不计成功 |
| [go-test.txt](go-test.txt) | 旧 CLI/Agent 回归及 AC-12—14 测试，包含真实 stdio 子进程 |
| [go-vet.txt](go-vet.txt) | 静态检查输出；为空表示命令无诊断，退出码以 checks.json 为准 |
| [browser-demo.json](browser-demo.json) | 最终可执行文件经真实 stdio + Chromium 的命令/结果/OID；URL 访问凭据已删去 |
| [browser-run.txt](browser-run.txt) | 浏览器脚本结束状态 |
| [conflict-accessibility.txt](conflict-accessibility.txt)、[review-accessibility.txt](review-accessibility.txt) | 页面可访问性树文本 |
| [桌面冲突](screenshots/conflicts-desktop.png)、[320px 冲突](screenshots/conflicts-mobile.png) | 三方内容、编辑结果和明确确认；已查看截图 |
| [差异审查](screenshots/review-desktop.png)、[文件选择](screenshots/selection-desktop.png) | 返回文件意见和精确路径的界面；已查看截图 |

## 验证范围

- AC-12：只发现 `git_resolve_conflicts`、`git_review_diff`、`git_select_changes`、`git_ui_result`；打开会话、等待、浏览器提交、人类结果回到原 task/session；协议错误没有污染 stdout。
- AC-13：merge stage 1/2/3 原始内容（保留末尾换行）、rebase 两侧语义、修改/删除、保存工作文件、原内容备份、索引/HEAD 不被 UI 推进。旧快照拒绝覆盖外部修改，非法路径与二进制不写入；索引/引用/范围外未跟踪内容参与过期判断。
- AC-14：文件评论/要求修改、明确批准及批准过期、Unicode/空格文件选择、取消、TTL 到期、MCP 退出与 HTTP 关闭、鉴权/Origin、无脚本注入、320px 无水平溢出。

合成浏览器脚本没有假称自己是 AI 或真实人工。它只证明接线和交互后置条件；截图也不代表真实使用者已认可体验。多文件保存中途 I/O 故障尚未注入，不把 `partial` 的实现当作恢复已全面验收。跨文件原子性、外部进程并发的全局隔离不在保证内。

首次 race 运行在短 TTL 测试中发现 `s.timer` 初始化与到期回调之间未同步；已将初始化置于会话互斥锁内，与回调读取遵循相同锁约定。最终结果以 `checks.json` 和 `go-test.txt` 为准。

## 重建

从仓库根目录：

```sh
go build -o bin/git-intent ./cmd/git-intent
go test -race -count=1 -p 1 -v ./...
go vet ./...
node demo/mcp-visual.mjs --cli bin/git-intent --evidence /tmp/git-visual-evidence --playwright-module /absolute/path/playwright/index.mjs
```

程序运行只需 Git；构建需 Go >=1.25。浏览器 QA 另需 Node 与已安装浏览器的 Playwright，实测 1.61.0；路径参数指向其 `index.mjs`。脚本在系统 temp 创建 linked worktree fixture，不写真实远端。等待中的 URL 含一次性凭据，不应公开；持久化结果和本演示日志均不保留该凭据。
