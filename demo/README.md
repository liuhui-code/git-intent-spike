# Git 历史与冲突面板演示

当前提供只读历史面板与冲突面板。旧 Git Town/Crit CLI 与 Agent 演示脚本保持删除，历史运行记录见 [SPIKE-001](../docs/spike/RESULTS-001.md)。Windows 原生入口见 [快速说明](../docs/WINDOWS_QUICKSTART.md)。

```sh
go build -o bin/git-intent ./cmd/git-intent
go test -race ./...
go vet ./...
node demo/mcp-visual.mjs --cli bin/git-intent --evidence /tmp/git-panel-evidence --playwright-module /absolute/path/playwright/index.mjs
node demo/history.mjs --cli bin/git-intent --evidence /tmp/git-history-evidence --playwright-module /absolute/path/playwright/index.mjs
```

浏览器回归另需 Node、Playwright 和对应 Chromium。QA 依赖固定在本目录 package-lock.json，使用 npm ci --prefix demo 和 npm --prefix demo run install-browser 安装；传 --playwright-module demo/node_modules/playwright/index.mjs。

冲突脚本创建中文/空格路径的临时 linked worktree、真实 merge 冲突，通过 stdio MCP 采用合成提案、确认和保存，再核对文件、索引及同一 task/session 返回结果。当前发现四个工具；核对桌面三栏同一水平位置，也检查 320px 无水平溢出与浏览器无脚本异常。

history.mjs 创建分叉、merge、重命名和未提交修改，验证上下双栏布局、分页提交联动与完整提交信息、两个父基线比较、跨页重命名历史、逐提交 Git -L 行范围、行评论跨页保留/编辑及真实历史身份回传、草稿丢弃与关闭收尾、390px 布局以及只读前后文件/索引/refs 不变。

history.mjs 另验证 `git_open_changes` 复用同一页面：已暂存/未暂存同文件切换、未跟踪空文件、桌面与窄屏布局、local_selection 回传、工作文件外部变化拒绝旧比较及干净仓库空状态；核对原始 index SHA-256 不变。

另以独立多处差异 fixture 检查 IDE 式相同代码展开/收起、聚焦/展开全部、差异计数、上下跳转及快捷键焦点、评论输入保护与草稿保留、比较切换重置、纯新增/删除的正确焦点侧及只读 Git 结果。

不调用模型，不读取业务仓库，不推送，不把合成操作当人工验收。运行记录中的 URL 凭据会被删去。fixture 留在系统临时目录，按日志位置检查后自行清理。

证据：[SPIKE-003](../docs/spike/evidence/history-panel/README.md)；[旧双工具清理](../docs/spike/evidence/panel-cleanup/README.md)；[旧四工具版本](../docs/spike/evidence/mcp-visual/README.md)。

本地评论回归另覆盖已暂存/未暂存同文件同一行、未跟踪文本、左右侧评论、切换时保存草稿、编辑后提交、明确丢弃和外部修改后拒绝旧评论；通过真实 stdio MCP 读取 `local_line_comments` 并核对内容身份与索引不变。

`panel-performance.mjs` 使用一次真实“下一处差异”点击定义导航到可交互，另计 MCP 打开耗时，采集 HTTP timing、主线程心跳/长任务、Chromium DOM/JS 堆和后端 Go 进程读数。`--seconds 960` 持续导航超过原固定 15 分钟期限；`--regressions yes` 注入断网、响应延迟和过期状态，核对草稿与重连。诊断缓冲有界，每 12 轮在计时后强制 GC 观察保留资源；不把 GC 前的节点数增长直接当作泄漏。长跑当前用于历史模式；`--view changes` 可单独测量本地改动首屏，文件仍受 1 MiB 上限。

```sh
node demo/panel-performance.mjs --cli bin/git-intent --evidence output/playwright/performance --seconds 960 --regressions yes
node demo/panel-performance.mjs --cli bin/git-intent --evidence output/playwright/large-history --lines 100000
node demo/panel-performance.mjs --cli bin/git-intent --evidence output/playwright/local-performance --view changes
```

默认 18,000 行、3 处稀疏变化、3 次导航；通过 `demo/node_modules` 中锁定的 Playwright 运行。Windows 没有 `ps` 时后端读数为空，应另用系统工具采集；跨平台构建不能替代当地性能测量。冲突演示另覆盖断连时合并草稿保留及显式恢复保存。[AC-28 证据](../docs/spike/evidence/panel-performance/README.md)。

`local-navigation.mjs` 专门检查未提交改动切文件：真实 mouse.move/down/up（事件 isTrusted），默认 30 次依次切换、30 次快速切换、旧响应延迟、最新请求加载状态、旧展开取消和活动续期。通过 `--source` 提供被测二进制对应源码，返回页面的完整组装 SHA 不符会立即失败；同时记录服务 PID/进程路径、二进制 SHA 和 Go build info。`--git-delay-ms 80` 仅在独立 MCP 子进程为真实 Git 读取增加延迟（POSIX fixture，不支持 Windows），`--only` 可限定一个场景。[AC-29 对照证据](../docs/spike/evidence/local-navigation/README.md)。

```sh
node demo/local-navigation.mjs --cli bin/git-intent --source . --evidence output/playwright/local-switch --headed yes
node demo/local-navigation.mjs --cli bin/git-intent --source . --evidence output/playwright/local-switch-slow --git-delay-ms 80 --only rapid-switch --cycles 40 --headed yes
```
