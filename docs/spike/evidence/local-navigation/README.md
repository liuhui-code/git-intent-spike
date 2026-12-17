# AC-29：未提交改动切文件回归（2026-12-17）

## 复现、构建与页面身份

本轮未知项：单次点击是否落在首个读取尚未完成时；取消在途 HTTP/Git 是否结束整个会话；旧渲染/旧响应/旧 finally 是否影响最新选择和加载状态。使用独立 `git-intent mcp --no-open`、可丢弃仓库及 headed Chromium；没有修改当前客户端配置，也没有重启其他服务。

每个 fixture 含 3 个各 18,000 行的普通文件，提交后分别修改 3 行；未暂存。通过 stdio MCP `git_open_changes` 开页，读取服务 PID/进程路径、二进制 SHA-256、Go build info；导航返回的原始 HTML 必须与指定源码中 HTML + graph JS + lifecycle JS 的完整组装字节 SHA-256 一致，否则测试立即失败。每次点击使用 Playwright `mouse.move/down/up`，不是调用 DOM click/业务函数；事件记录包含 `pointerdown/mousedown/mouseup/click` 和 `isTrusted:true`。

| 版本 | 实际二进制 SHA-256 | 实际页面 SHA-256 |
| --- | --- | --- |
| 前版 cfb58c04c3262bbafc07e19ca0660d0893b04379 | 3130685a9bae7df6daf2fb538d2e2765c66026f1a29feb1affb5a4044142060c | c352d145f53a9ed951c662eee12222d1a0a35713b296c87d4f1d333285da55db |
| 790d19f0c10348ab092d7bea56f79174480aa0ee | e50951bfe5ccf4a651be4e676fc5e331d32f94d7268c04deabd6de3983d50e23 | 2f06dd38bb2478f7b8f20013eb73c9d5f80c344506d6d57a17891510898481fe |
| 本轮修复工作区构建，base 790d19f | 8667c856c0652b589d83940222563b2f71a7e4f6ebd2b250e0e3402c6487f67a | d3c7ca2aa08ee0f3b7eeac4563064bbc927d68f2d82be242e935bcf0fdeb8abe |

前版由 `git archive cfb58c0` 导出到 `/private/tmp/git-intent-pre-790d19f` 并以相同 Go 工具链构建；archive 构建无 Git 工作区，不伪造嵌入的 VCS revision。790d19f 二进制含明确 revision 和 `vcs.modified=false`；修复版为 `vcs.modified=true`，生产源码与测试 SHA 见 [source-sha256.json](source-sha256.json)。每份 JSON 记录自己的 PID/进程路径、fixture OID、命令/退出码与时间，URL token 未记录。

环境：macOS 26.6.2 / Darwin 25.6.0、x64，Go 1.27.4、Git 2.43.0、Node v26.3.0、Playwright 1.61.0 / Chromium 149.0.7827.55，1440×1000。构建使用 `/private/tmp/asd-v2-default-tools-20261213/toolchain/go/bin/go`、`GOCACHE=/private/tmp/git-intent-go-cache`，依赖未升级。

## 对照结果

| 场景 | 前版 cfb58c0 | 790d19f | 修复版 |
| --- | --- | --- | --- |
| 首个文件完成后依次切换 | 9 次通过 | 9 次通过 | 30 次通过 |
| 普通条件下首屏列表出现后点第二文件 | 通过 | 本次样本通过 | 通过 |
| 快速连续切换 | 12 次通过 | unknown，最后文件 8s 内不可用 | 30 次通过 |
| 首次读取期间单次切换，慢 Git | 通过 | unknown，Failed to fetch | 通过 |
| 慢 Git + 40 次快速切换 | 未测 | 未测 | 通过，最终文件正确、awaiting_user |
| 新请求挂起时取消旧展开任务 | 未测 | 旧 DOM 继续 26074→28074 | 旧 DOM 停止增长；新文件完成后正常展示 |

数据：[前版普通切换](cfb58c0-normal.json)、[790d19f 普通/快速切换](790d19f-normal.json)、[前版慢首次读取](cfb58c0-early-slow.json)、[790d19f 单次点击失败](790d19f-early-slow.json)、[修复普通切换](fixed-normal.json)、[修复慢首次读取](fixed-early-slow.json)、[修复慢 Git 快速切换](fixed-rapid-slow.json)、[旧展开未取消](790d19f-obsolete-render.json)、[修复展开取消](fixed-render-cancel.json)。慢 Git 在独立 MCP 子进程的 PATH 中加入临时 POSIX wrapper，每次 Git 延迟 80ms 后 `exec /usr/bin/git "$@"`，不改真实 Git、仓库或客户端。该慢 Git fixture 仅在 macOS 运行，脚本在 Windows 明确拒绝此选项。

截图：[单次切换后失败](before.png)、[相同条件下修复后](after.png)。普通逐次点击在加载完成后没有复现；可重复触发点是旧读取尚未结束时再次选择，而非所有点击必定失败。

## 原因与修复

790d19f 的 `browseSignal()` 会取消旧 fetch，HTTP request context 随之取消。在 `checkLocal` 的 Git 读取期间发生取消时，原实现把 `context canceled` 当作无法核验内容，调用 `s.end("unknown", ...)`，导致整个会话终止并关闭监听器。浏览器心跳仍在；快速点击现场的 MCP 明确返回 unknown，消息包含 `ls-files ... exit -1: context canceled`。后续请求出现 409 或连接拒绝，文件无法继续切换。这是本轮复现的会话失效路径。

上次验证有覆盖历史页长跑和本地逐次切换，但漏掉了本地页面在途请求取消的交错；AC-28 的历史持续运行结果不能替代此验收。

- `checkLocal` 在读取前与读取后核对 `ctx.Err()`；取消/请求期限只使该次读取失败，不推断仓库 stale/unknown、不结束会话、不接受内容。新的正常请求仍完整重读并核验；真实外部编辑继续 stale，真实无法读取继续 unknown。
- 新导航开始就递增渲染代次并取消旧 fold frame，不等新文件 HTTP 返回；旧批次在代次检查时退出。
- 历史分页也使用请求编号所有权；旧请求的错误/finally 不影响新请求。local/detail 既有请求编号保护继续保留，没有删除取消逻辑或全量内容核验。

## 针对性与保留回归

- [最新请求加载状态](fixed-loading.json)：真实点击 B 后立即 C，挂起 C 的响应；旧 B 已取消后仍显示正在读取，提交仍禁用，C 返回后才可交互。
- [旧响应晚到](fixed-late-response.json)：B 从真实后端读取完成后延迟 700ms，期间真实点击 C；C 稳定保持最终选择。
- [真实活动续期](fixed-normal.json)：真实点击后等待 10.5s，MCP expires_at 比先前增加超过 5s，仍 awaiting_user。被动检查不续期、旧 timer 不过期已续期会话由 Go 测试保留。本轮没有重复上一轮 16 分钟长跑。
- [取消/期限、真实 stale/unknown、续期测试](targeted.txt)：取消或截止的读取返回原 context 错误，后续读取成功；之后真实外部修改仍 stale。全部通过。
- [全套 race](race.txt)：退出 0，64.935s；[vet](vet.txt) 退出 0；[历史/本地评论浏览器回归](history-browser.json) 11 项通过，保留身份、草稿、分页与只读指纹检查。
- [Windows amd64 交叉构建](windows-build.txt) 退出 0。没有 Windows 原生宿主，本轮没有 Windows 原生鼠标或性能证据。

| 首屏导航到真实可交互，三次 | 本轮读数 | 中位数 | 上轮 790d19f 记录中位数 |
| --- | --- | --- | --- |
| 本地改动 18,000 行 | 451.44 / 325.49 / 357.95 ms | 357.95 ms | 380.46 ms |
| 历史 100,000 行 | 632.00 / 547.18 / 457.15 ms | 547.18 ms | 556.37 ms |

[本地首屏](performance-local.json)、[历史首屏与连接/草稿保护](performance-history.json)。沿用上轮“读完比较、按钮可用、点击下一处差异并显示第 2/3 处”的测量，排除进程启动/构建，未清空 OS 缓存，有其他 QA 进程负载；不把小幅差异解读为新的性能提升。工作文件、原始 index 和 refs 指纹全部保持不变。

## 复现命令

```sh
go build -o bin/git-intent ./cmd/git-intent
node demo/local-navigation.mjs --cli bin/git-intent --source . --evidence output/playwright/local-navigation --headed yes
node demo/local-navigation.mjs --cli bin/git-intent --source . --evidence output/playwright/slow-first --git-delay-ms 80 --only switch-during-initial-load --headed yes
node demo/local-navigation.mjs --cli bin/git-intent --source . --evidence output/playwright/slow-rapid --git-delay-ms 80 --only rapid-switch --cycles 40 --headed yes
go test -race -count=1 ./...
go vet ./...
```

QA 依赖仍为 demo/package-lock.json。读取旧版本 HTML 时，`--source` 必须指向该版本源码；不能拿当前源码声明旧页面身份。负对照可加 `--expect-broken yes`。默认回归包含 30 次依次切换、30 次快速切换、旧响应延迟、加载所有权、旧展开取消及真实活动续期；API 取消和鼠标事件均经过实际浏览器和后端。测试不调用模型，也不产生 Git 写操作。前次 DeepSeek 源码外发被自动审批拒绝；本轮本机完成，未应用委派补丁。

决定：Continue。AC-29 在上述 macOS 合成环境通过；本轮修复在途读取取消的语义边界，不扩大面板/模型/后台范围。
