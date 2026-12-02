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

冲突脚本创建中文/空格路径的临时 linked worktree、真实 merge 冲突，通过 stdio MCP 采用合成提案、确认和保存，再核对文件、索引及同一 task/session 返回结果。当前发现三个工具；核对桌面三栏同一水平位置，也检查 320px 无水平溢出与浏览器无脚本异常。

history.mjs 创建分叉、merge、重命名和未提交修改，验证上下双栏布局、分页提交联动与完整提交信息、两个父基线比较、跨页重命名历史、逐提交 Git -L 行范围、行评论跨页保留/编辑及真实历史身份回传、草稿丢弃与关闭收尾、390px 布局以及只读前后文件/索引/refs 不变。

不调用模型，不读取业务仓库，不推送，不把合成操作当人工验收。运行记录中的 URL 凭据会被删去。fixture 留在系统临时目录，按日志位置检查后自行清理。

证据：[SPIKE-003](../docs/spike/evidence/history-panel/README.md)；[旧双工具清理](../docs/spike/evidence/panel-cleanup/README.md)；[旧四工具版本](../docs/spike/evidence/mcp-visual/README.md)。
