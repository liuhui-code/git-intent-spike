# SPIKE-003：历史面板与平台证据

2026-12-02，macOS x86_64。仅自造可丢弃 fixture、真实 Git/MCP 和合成浏览器操作；未调用模型、未读业务仓库、未推送。源码未提交，以 manifest 散列标识，不能用 baseline HEAD 代替实现身份。

## 已取得的证据

- AC-15：锚定提交的真实父关系图、前 40–200 条/截断边界、merge 的两个明确父基线、两提交比较、根提交、单文件重命名时间线与历史路径。浅仓库和 replace refs 拒绝，避免把缺失/替代父节点当普通根。
- AC-17：真实 stdio MCP 开面板、页面内导航、选中完整 OID/base/路径/行范围返回原 task/session；明确关闭无 selection/approval；未提交内容、索引和 refs 保持。只读结果在内存，不创建 Git 元数据记录。
- AC-16 仅部分：Git -L 的有界行范围与回传已跑；跨文件重写/语义无法追踪场景未完成，不宣称完整验收通过。
- 既有冲突面板：三方内容、采用提案、确认并保存工作区，保持索引/HEAD，结果回到同一会话。原 merge/rebase、外部修改、路径/二进制保护、取消/到期等回归保留。
- Go race、vet、macOS 构建与真实浏览器回归通过。浏览器四组历史检查、一组冲突检查，含桌面/窄屏、页面脚本无异常。已查看截图，合成点击不代表人工验收。

## 平台边界

**Windows x64 优先交付，原生未验证。** 已生成 Windows amd64 PE `.exe`；交叉构建 exit 0 仅证明编译。原生 PowerShell 脚本和先 Windows 后 macOS 的 CI 定义已提供；无 Windows 宿主，没有推送或触发 CI，脚本实际执行、默认浏览器自动打开、Windows 中文路径/取消与资源测量均不计通过。当前 macOS 浏览器脚本使用 --no-open，也不能替代系统默认浏览器自动打开验收。

macOS 证据为本机 x86_64，不能替代 Apple Silicon 原生运行。未测性能或资源，不从测试时长/二进制体积推断产品效率。

## 产物

| 文件 | 说明 |
| --- | --- |
| [interface-probe.json](interface-probe.json) | 编码前 Git 2.43.0 fixture 命令、退出码、NUL 输出及行范围探针 |
| [checks.json](checks.json) | 最终真实命令、环境覆盖、起止 UTC、退出码和输出文件；含 Windows 交叉构建 |
| [go-test.txt](go-test.txt)、[go-vet.txt](go-vet.txt) | 最终 race 回归与静态检查 |
| [build-macos.txt](build-macos.txt)、[build-windows.txt](build-windows.txt) | 构建输出，空内容配合 checks.json exit 0 解读 |
| [history-browser.txt](history-browser.txt)、[history-browser.json](history-browser.json) | 历史浏览器结果与真实 Git/MCP 事件、OID；凭据已删去 |
| [conflict-browser.txt](conflict-browser.txt)、[conflict-browser.json](conflict-browser.json) | 最终冲突面板回归与事件 |
| [environment.json](environment.json)、[manifest.json](manifest.json) | 系统/工具/运行与未运行范围；源码、脚本、QA 锁文件和二进制 SHA256 |
| [桌面历史](screenshots/history-desktop.png)、[窄屏历史](screenshots/history-mobile.png) | 父关系图、明确基线、中文路径 diff；不是 Windows 截图 |
| [history-accessibility.txt](history-accessibility.txt) | 代码范围历史与当前上下文的可访问性树 |

来源与改写见 [SourceGit NOTICE](../../../../third_party/sourcegit/NOTICE.md)，上游 MIT 许可证完整保留。Context7 没有 SDK v1.9.0 索引，返回当前文档；SDK 实际接口以本仓库固定依赖和真实运行为依据。没有对上游产品运行效果作推断。

## 当前限制与下一步

只显示指定 ref 可达的本地历史；文件 follow 按首父差异回溯，非线性/复制/跨文件重写不完整。冒号/换行路径不支持；大 patch 可触发 8 MiB 拒绝；逐提交重命名查询还没有性能测量。历史会话 15 分钟，到期/断连后不能跨进程找回。页签关闭尽力通知，可靠结束用明确关闭/到期/断连。

下一步先按 [Windows 快速入口](../../../WINDOWS_QUICKSTART.md) 在原生 Windows 执行并收回证据，再决定扩展面板。复现脚本见 [demo](../../../../demo/README.md)；范围与 Adjust 决定见 [SPIKE-003](../../SPIKE-003.md)。
