# UI-002：独立临时面板与行评论

2026-12-03；对应 FL-017 / AC-21。macOS x86_64 合成 Git fixture + 真实 stdio MCP + Chromium 验证通过；没有人工审美验收或 Windows 原生证据。设计见 [UI-002](../../../design/UI-002.md)，决策见 [ADR-0008](../../../adr/0008-focused-temporary-panels.md)。

源码未提交，以 [manifest.json](manifest.json) 中的内容 SHA-256 标识；基准 HEAD 107786a427fa2f2f86ca540b7be39cd84ae8bc7b 不是本轮实现提交。Go 1.27.4、Git 2.43.0、Node 26.3.0，QA 使用 Playwright 1.61.0 及其 Chromium；不新增产品运行依赖。

[checks.json](checks.json) 记录实际命令、退出码、输出与先前失败。Go race 全量测试、vet、macOS 构建与 Windows amd64 交叉构建退出 0；后者不代表 Windows 运行成功。

- [历史 MCP/浏览器记录](history/browser-demo.json)：四组验证通过。提交图局部浏览/第二父基线与评论保留；AI 指定路径直接打开文件历史及重命名旧路径；范围历史以 diff 为主、评论编辑与真实历史 OID/路径回传；草稿明确丢弃、只读文件/索引/refs 指纹不变与监听器关闭。记录含时间、Git 命令参数、退出码、OID 和二进制散列。
- [合并 MCP/浏览器记录](merge/browser-demo.json)：真实冲突，三栏几何关系为同一水平位置，顺序左当前/中结果/右传入；无侧栏与通用留言；采用合成提案后明确确认保存，结果回到同一 task/session，工作区内容正确且索引未变。320px 不发生整页水平溢出。
- 服务端回归：真实 diff 的旧/新行通过，伪造行文本、行号、侧别、移动别名/缺失基线、路径越界、错误侧路径、重复与超限正文拒绝；范围评论逐行重读原始比较核验，保留重命名前路径。
- [旧入口失败记录](file-history-before.json)：空路径点击“文件历史”复现 `file history requires a path`。最终界面移除跨功能侧栏，MCP 传 path 直接打开。没有添加文件选择器。

截图已逐张检查：

- [合并桌面](merge/screenshots/conflicts-desktop.png) · [合并窄屏](merge/screenshots/conflicts-mobile.png)
- [提交历史](history/screenshots/history-desktop.png) · [窄屏](history/screenshots/history-mobile.png)
- [局部代码历史与行评论](history/screenshots/range-desktop.png) · [窄屏](history/screenshots/range-mobile.png)

所有交互均为可丢弃 fixture 合成操作，无模型调用，无业务仓库内容或远端写入。尚未覆盖真实 AI 客户端的人工作业、完整可访问性审计、Windows 原生桌面及大仓库性能；不由本证据声明通过。历史行评论只在页面/服务内存暂存；MCP 断开后不能跨进程找回。
