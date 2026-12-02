# UI-001：Git 历史工作台修订证据

2026-12-03（Asia/Shanghai）。本机 macOS x86_64、Playwright 1.61.0 / Chromium；使用自造 fixture、真实 stdio MCP 与合成操作，没有模型、业务仓库或远端写入。

## 范围与结果

依据 [设计记录](../../../design/UI-001.md) 实现浅色工作台：左侧上下文/导航，上方提交表格，下方文件列表和 diff；统一列对齐、间距与焦点，缩短显式 OID/路径，增加旧新行号和统计，范围/留言按需展开。

- AC-20：历史、两个父基线/两提交比较、重命名前路径、代码范围、选择/关闭回传全部通过；文件/索引/refs 保持，未恢复审批或旧编排。
- 验证图节点与行中心误差小于 1px，diff 删除行旧行号/新增行新行号正确；以 ---/+++ 开头的真实代码不误当 Git 文件头。
- 键盘 Enter 展开原生 details、运行范围后收起、留言展开及结果回传通过；桌面 1440px 和窄屏 390px 无整页横向溢出、页面脚本异常。
- 已查看最终截图：表格按整行显示，窄屏底栏不遮住代码，重复 Git 路径/index 头降噪。截图为 fixture，不能当人工审美验收或完整可访问性审计。
- Go 回归、macOS 构建与包含新 UI 的 Windows amd64 交叉构建通过。没有原生 Windows 视觉/运行证据。

## 产物

| 文件 | 内容 |
| --- | --- |
| [checks.json](checks.json) | 最终命令、cwd、UTC 起止、环境覆盖与退出码 |
| [go-test.txt](go-test.txt) | 现有 Go 回归 |
| [history-browser.txt](history-browser.txt)、[browser-demo.json](browser-demo.json) | 浏览器检查与真实 Git/MCP/OID 事件，URL 凭据已删去 |
| [桌面新版](screenshots/history-desktop.png)、[窄屏新版](screenshots/history-mobile.png) | 最终截图，已查看 |
| [旧桌面](../history-panel/screenshots/history-desktop.png) | 修订前的合成 fixture 截图；提交身份/日期不同，不是同一会话 |
| [history-accessibility.txt](history-accessibility.txt) | 代码范围视图可访问性树 |
| [environment.json](environment.json)、[manifest.json](manifest.json) | 环境与源码/二进制 SHA256，基准 HEAD 不是未提交实现身份 |
| [首次失败](initial-baseline-failure.txt)、[首次浏览器事件](initial-browser-demo.json) | 首次切换基线仍保留旧比较文件，出现空 diff；退出 1，修复后重新运行通过 |

历史面板之外的冲突页没有做视觉修改。Git/MCP 后端接口保持现有契约；默认首个文件与基线切换的前端定位行为已更新说明。原生 Windows、用户体验与审美认可、系统字体差异、完整可访问性审计继续待验。
