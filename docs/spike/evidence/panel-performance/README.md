# AC-28：启动慢与使用后失效（2026-12-16）

本轮消除的未知项：导航等待发生在 MCP、Git/HTTP 还是浏览器；后续失效是否是主线程停顿、连接丢失、后端停止响应或资源持续增长。使用可丢弃仓库，分别复现；没有读取业务仓库或私人会话。

## 环境与测量口径

- macOS 26.6.2 / Darwin 25.6.0，Intel Core i7-9750H 2.60 GHz，x64。
- Go 1.27.4，Git 2.43.0，Node v26.3.0，锁定 Playwright 1.61.0 / Chromium 149.0.7827.55 headless，1440×1000。
- 基线源码 `cfb58c04c3262bbafc07e19ca0660d0893b04379`；修复为该提交上的工作区补丁，见 [源码 SHA-256](source-sha256.json)。MCP SDK 仍锁定 v1.9.0，无运行依赖升级。
- 修复前二进制 SHA-256 `fbefddf497a43cf734e02321a1dbb546c6c01fb50ebe93fbc440d7e13093c234`；性能/长跑二进制 `d5ac3ba561cd8cf1a220102d14f98477b68c8059eec85e2138a69ddf3587a2d3`。最终二进制 `9ce6e895df8f55d77efa4d857c17772e40120a3e9463610e7c3b0cdeaf7e20bb` 仅改两处断连提示，避免把响应丢失误报为尚未保存/提交；没有改变生命周期、读取、渲染或保存逻辑。[精确文字差异](message-only-delta.patch)、[长跑源码散列](longrun-source-sha256.json)、[最终版故障回归](message-validation.json) 与 [最终构建信息](build-info.txt) 分别记录。最终程序的历史/冲突浏览器回归重新通过。
- 一次 `git_open_history` / `git_open_changes(wait_seconds:0)` 单独计 MCP 打开时间。随后从 `page.goto` 前开始，直到比较已读完、操作启用、真实点击“下一处差异”且计数变为第 2 处，定义导航到可交互。不是只测 HTML 返回或 loading 消失。浏览器进程启动、MCP 握手和构建不计入该导航值。
- 两个文本文件、两次提交；大文件 100,000 行历史或 18,000 行本地改动，在第 12 行、中间及接近末尾各改一处。具体 fixture OID、命令参数/退出码和时间见各 JSON。三次前后顺序运行，计时后采集 GC 数据；操作系统缓存未清空，未模拟冷盘。普通长跑/系统后台负载仍可能影响数字，不当作跨机器保证。
- 记录 request timing、100ms 主线程心跳、PerformanceObserver longtask、Chromium Performance metrics；`Nodes` 包括尚未回收的脱离节点，不能直接当活跃 DOM 或泄漏。长跑每 12 轮在交互计时后强制 GC 观察保留堆/节点；诊断数组限制 100 条。
- 后端读数为 `ps -o pid=,rss=,%cpu= -p <Go PID>`，RSS 单位 KiB，仅该 Go 进程，不含瞬时 Git 子进程。浏览器读数为 renderer JS 堆/节点，不含 Chromium/GPU 的全部原生内存。没有测 AI 宿主进程或整机峰值。

## 启动复现与定位

100,000 行历史的三次顺序对照：

| 项目 | 修复前 | 修复后 |
| --- | --- | --- |
| MCP 开面板 | 99.64 / 115.57 / 101.47 ms | 100.65 / 107.65 / 101.48 ms |
| 导航到可交互 | 15435.75 / 15084.39 / 15657.09 ms | 615.60 / 556.37 / 531.44 ms |
| 导航中位数 | 15435.75 ms | 556.37 ms |

原始读数：[修复前](before-history-100000.json)、[修复后](after-history-100000.json)。中位数降低约 96.4%。没有用减少差异处数来取得提速：三处变化仍可导航，内容/基线/评论身份回归另见下文。

[最初独立调查的 100,000 行样本](initial-history-100000.json)：HTML/API 为毫秒级；两个 `browse` 合计约 0.58–0.98 秒；`renderDiff` 同步执行约 9.4–12.2 秒。先创建所有相同行 DOM，再读 `scrollTop` 触发布局，随后才隐藏相同行。最初一次 CDP Nodes 为 1,200,175；长任务阻断心跳。18,000 行同样可见 1.65 秒渲染长任务，并非外部脚本/CDN 下载。

修复：相同折叠段保留为数据，按需生成节点；大段展开每批 500 行让出主线程，离开比较后停止旧批次；先完成折叠再读取滚动位置；无评论时不做对齐扫描。历史首次详情一次返回变更列表和第一文件，不再先生成全部文件 patch、再重复读第一文件；快速导航取消旧 fetch，超时有上限。沿用 Git 参数数组、原比较 OID、路径限制与服务端内容核验。

18,000 行本地未提交改动，在相同脚本下顺序复测：

| 项目 | 修复前 | 修复后 |
| --- | --- | --- |
| MCP 开面板 | 269.02 / 257.14 / 250.23 ms | 243.51 / 254.75 / 251.43 ms |
| 导航到可交互 | 2614.85 / 2547.67 / 2609.14 ms | 513.37 / 380.46 / 367.29 ms |
| 导航中位数 | 2609.14 ms | 380.46 ms |

原始读数：[本地改动修复前](before-local.json)、[修复后](after-local.json)。本地比较原有的打开/读取/提交时核验均保留，没有通过删除内容核验取得提速。

## 后续失效的现场分类

[修复前持续运行](before-continuous.json) 在不断交互/切文件时仍于约 900 秒失效（最后采样 `elapsed_s:899.9036`；会话建立比长跑起点早数秒）：

- HTTP：`fetch failed`，浏览器请求记录为 `net::ERR_CONNECTION_REFUSED`。
- MCP：`expired`，不是 `awaiting_user` 或假完成。
- 主线程：仍能求值，`performance.now():912784.3`、心跳 7094 次；不是此时的主线程卡死。
- Go PID 34274 仍在，RSS 18572 KiB、CPU 0.0%；其余正常 HTTP API 读数通常为 1–3ms。没有观察到后端死锁。
- 原因：固定 15 分钟 timer 到期后关闭会话监听器，正在使用也不续期；旧页面没有主动检测或清楚提示，保留着可点击但失效的界面。与大文件渲染长任务分别成立。

修复为空闲 15 分钟期限，仅可见页面的点击、键盘或滚轮活动续期；状态轮询与 MCP result 读取不续期。共享轻量 status/activity 路由不执行 Git、不传源文件；状态每 10 秒检查，响应上限 5 秒，过期时间也触发核验。断连/服务未响应/到期保留本页草稿并禁用提交；连接恢复后仍需用户明确提交。到期不可复活，MCP 断开仍收尾，不增加持久版本缓存。

## 持续运行结果

[最终长跑原始读数](after-continuous.json) 使用 `--seconds 960`，连续 172 轮“差异前后跳转 → small.ts → large.ts”，每轮后等待 5 秒；末次成功交互起点 958.61 秒，循环达到配置期限后正常退出 0。所有 HTTP 200，所有 MCP 结果为 awaiting_user，浏览器每轮操作均成功，主线程心跳持续到 9671 次，完整轮次交互耗时中位数约 589.80ms。跨过原来 15 分钟的失效点；只读指纹和原始 index SHA-256 不变。

| 进程/指标 | 观测 |
| --- | --- |
| Chromium GC 后 Nodes | 全部 528 |
| Chromium GC 后 JSEventListeners / Documents | 全部 107 / 1 |
| Chromium GC 后 JSHeapUsedSize，首/末 GC | 5,401,596 → 5,644,600 bytes（约 5.40 → 5.64 MB） |
| Go PID 51140 RSS 范围 | 19,188–21,048 KiB |
| 最后一次 HTTP API 延迟 | 1.91ms |

未观察到节点/监听器累积、后端停滞或本轮范围内的显著保留堆增长；不能由此排除更长时间或 Chromium 原生/GPU 资源问题。保留堆有少量预热增长，不把瞬时 GC 前读数当泄漏。长跑状态机/渲染使用上述 d5ac… 版本，最终 9ce6… 仅差两处提示文字，已经精确核对散列差异并重跑浏览器回归。后处理断言和测量范围见 [verification.json](verification.json)；当前复现脚本也加入跨 900 秒、HTTP/MCP/操作成功及 GC 后资源界限断言。

## 针对性验证

- [逐项测试](targeted-tests.txt)：活动续期；状态读取不续期；鉴权/Origin 拒绝；旧 timer 尊重新期限；晚到 activity 不复活 expired；首次详情保留完整变更列表、明确路径；历史/冲突空闲到期与监听器关闭。
- [全套 race](go-test-race.txt)、[vet](go-vet.txt)：退出码 0，实际参数见 [checks.json](checks.json)。首次在受限 sandbox 运行时 loopback bind 被操作系统拒绝，随后允许本机监听重跑通过，不把环境拒绝算代码失败。
- [历史 Chromium 回归](history-browser.json)：11 项，覆盖分页、父基线、重命名、Git -L、历史/本地评论身份与草稿、stale、差异导航/折叠、空状态、只读文件/原始 index/refs。
- [冲突 Chromium 回归](conflict-browser.json)：2 项，覆盖断网时保留已确认合并草稿、禁止保存、恢复后显式保存，只写工作文件，不暂存。
- [大文件三处差异核对](large-identity.json) 另实际断言 100,000 行仍为 3 处差异；故障注入覆盖大段展开后快速换文件、离线/重连、状态响应超过 5 秒、expired 状态时保留评论且不自动提交。延迟/expired 注入是浏览器路由模拟；真实空闲 timer 和关闭由 Go 测试与修复前 15 分钟现场分别覆盖，不冒充真实后端死锁。
- [Windows amd64 交叉构建](windows-build.txt) 退出码 0；当前没有 Windows 宿主，未取得 Windows 原生性能或运行证据。

## 复现

```sh
go build -o bin/git-intent ./cmd/git-intent
go test -race -count=1 ./...
go vet ./...
node demo/panel-performance.mjs --cli bin/git-intent --evidence output/playwright/performance --seconds 960 --regressions yes
node demo/panel-performance.mjs --cli bin/git-intent --evidence output/playwright/history-100000 --lines 100000
node demo/panel-performance.mjs --cli bin/git-intent --evidence output/playwright/local --view changes
node demo/history.mjs --cli bin/git-intent --evidence output/playwright/history-regression
node demo/mcp-visual.mjs --cli bin/git-intent --evidence output/playwright/conflict-regression
```

QA 浏览器依赖使用 `demo/package-lock.json`。本机 Go 不在 PATH，实际使用 `/private/tmp/asd-v2-default-tools-20261213/toolchain/go/bin/go`，`GOCACHE=/private/tmp/git-intent-go-cache`；源码/测试未依赖该绝对路径。交叉构建为 `GOOS=windows GOARCH=amd64 go build`。构建输出中一次只读 module stat cache 写入警告未导致非零退出，保留原日志。

已尝试两项 DeepSeek 只读调查，均被自动审批以源码外发授权不足拒绝，没有返回/应用 worker 补丁。后续实现、审查、测量与测试均由 Codex 本机完成。

结论：Continue，AC-28 在上述 macOS 合成 fixture/Chromium 范围通过。两个问题分别取得复现、局部修复、前后测量与持续运行证据；不扩建后台或版本缓存。Windows 仍仅交叉构建，原生验证留待相应宿主。原始用户现场未提供，因此不声称排除了其他仓库/浏览器的所有失效原因。已更新本地 bin/git-intent；现有 MCP 进程仍加载旧程序，重启 MCP 后新开面板才使用修复版。
