# 清理后冲突面板：AC-18 / FL-014

2026-12-02，macOS x86_64；代码未提交，以 manifest 散列标识。只用合成 Git fixture 与浏览器操作，不调用模型，不访问业务仓库，不推送。

- 已删除旧 CLI/Agent、Git Town/Crit 适配、任务/候选状态与相关测试/演示；仅保留冲突面板依赖的 Git/进程/保存锁辅助代码。
- 删除 git_review_diff、git_select_changes、审批/文件选择页面与 approved/selected_paths 等字段；工具发现只含 git_resolve_conflicts、git_ui_result。测试拒绝旧面板和审批动作。
- Go race 回归通过：真实 merge/rebase、修改/删除、二进制/路径保护、外部修改保留、索引/范围外文件变化、取消、到期和监听器收尾；包含真实 stdio 子进程。vet 与构建通过。
- 实际编译产物经 stdio + Chromium：采用合成提案、确认保存，工作区内容正确，索引保持原样，原 task/session 收到结果；脚本也检查双工具列表、320px 无横向溢出和浏览器无脚本异常。已查看桌面截图；截图留在本机临时产物目录，不作为人工验收。
- --help 成功；旧 agent/begin 命令退出 1，未进入仓库动作。

[命令与退出码](checks.json)、[环境](environment.json)、[源码/二进制身份](manifest.json)、[真实 MCP/浏览器事件](browser-demo.json)、[页面可访问性树](conflict-accessibility.txt)。checks 中明确区分终端工具已观察的结果与本文件生成时执行的命令；没有补造运行起止时间。

保留两项环境失败：sandbox 内测试不允许 loopback bind，放开本机监听后通过；初次浏览器包缺少匹配浏览器，换用上一轮已安装的匹配 Playwright 后通过。未安装新依赖。

浏览器临时产物：/private/tmp/git-intent-panel-cleanup-browser。复现命令见 [演示说明](../../../../demo/README.md)；历史四工具证据见 [旧 SPIKE-002](../mcp-visual/README.md)。

这些证据仅覆盖清理后保留的 macOS fixture 契约。历史面板未实现，真实 AI 客户端/用户可用性、Windows、资源测量和多文件 I/O 故障注入均未验证。
