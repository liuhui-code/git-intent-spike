# 本地未提交改动：AC-24 / FL-020

2026-12-05。按 [ADR-0011](../../../adr/0011-uncommitted-changes.md) 新增只读 `git_open_changes`，复用同一 history.html 页面、双栏 patch 渲染和临时 MCP 会话；下方列表改为已暂存/未暂存/未跟踪文件。没有新前端、嵌套模型、自动采样、Git 对象或持久 Local History。

[原生接口探针](probe.json) 记录本机 Git 2.43.0 的实际 argv、退出码、时间、NUL 分隔输出、首次提交前 staged 行为、no-index 差异的退出码 1，以及原始索引 SHA-256 前后相同。依据为 [Git diff](https://git-scm.com/docs/git-diff)、[Git 全局可选锁](https://git-scm.com/docs/git)；Context7 获取官方文档后运行 fixture 探针，没有更改上游依赖版本。

[manifest.json](manifest.json) 记录 Go/Git/Node/Playwright 版本、系统、源码与最终二进制散列。base HEAD 仅是本轮未提交修改的起点，不是实现版本。平台为 macOS x86_64；Windows x64 只交叉构建，原生运行没有证据。

命令、平台、开始/结束时间与退出码分别记录：

- [全量 race 测试](test.json) / [原始输出](test.txt)：`go test -race ./... -count=1 -v`，退出 0。
- [静态检查](vet.json)：`go vet ./...`，退出 0。
- [macOS 构建](build.json)、[Windows 交叉构建](windows-build.json)：退出 0，后者明确设置 GOOS/GOARCH/CGO_ENABLED。
- [历史与本地改动浏览器命令](browser.json) / [原始结果](history/browser-demo.json)：真实 stdio MCP + 固定 Playwright 1.61.0/Chromium。
- [冲突浏览器命令](conflict-browser.json) / [原始结果](conflicts/browser-demo.json)：验证既有三栏编辑/保存回传与索引保持不变。

[Go fixture](../../../../cmd/git-intent/local_changes_test.go) 的关键断言：

- 同一个文件 staged 为 HEAD→索引，unstaged 为索引→工作字节；重命名保留旧路径与相同内容；删除保留两侧存在性；未跟踪空文件、二进制说明及 ignore 排除。
- 干净仓库、无首次提交的 staged/unstaged 仓库、中文/空格路径、字面 `[literal]` 文件筛选；没有伪造 Git 提交。
- 假 snapshot、假区域、越界路径、历史 selection/行评论注入、符号链接、超限文件均拒绝；冲突状态提示使用冲突工具。可以限定普通文件来避开范围外的大文件。
- 同状态且等长的工作文件编辑、索引变动、HEAD 变化、增加未跟踪文件使旧浏览失效；交回选择时服务端重建真实内容身份，不接受客户端伪造 SHA-256。结果读取再次核验，内容改变返回 stale，Git 不可读返回 unknown。
- 浏览/关闭前后逐文件核对整个 fixture 的 `.git` 内容摘要，包括原始 index、refs、objects 与其他元数据；没有创建结果记录。原 stdio 测试同时覆盖四工具发现和真实 `git_open_changes` 调用；旧历史/冲突/跨仓库回归仍通过。

浏览器检查覆盖同一文件 staged/unstaged 切换、未跟踪空文件、上下布局、390px 无整页水平溢出、实际 local_selection 身份回传、原始 index SHA-256 保持不变、外部编辑失效和干净仓库空状态。历史分页、行评论、重命名与 Git -L 回归继续通过。本地比较只查看与交回上下文，本轮不添加未提交行评论或写操作。

截图已检查：[桌面](history/screenshots/changes-desktop.png)、[窄屏](history/screenshots/changes-mobile.png)。Go race/vet 之后仅收敛了页面详情的显示文案；最终两平台重新构建，并对最终 macOS 二进制重新完成两组浏览器回归，散列见 manifest。内容身份完整保留在协议结果中，页面展示文件与比较范围。

所有操作均为可丢弃 fixture 与合成点击，不是人工 AI 客户端、审美、Windows 原生或性能验收。当前最多 200 个比较项、单侧文件 1 MiB、累计工作文件 8 MiB；符号链接/子模块/隐藏索引标记明确拒绝，二进制不渲染文本。临时 diff 文件用后删除，会话结束后只保留短期内存结果，不可跨 MCP 进程恢复。
