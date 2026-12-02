# UI-003：Git 原生历史，上下双栏与分页提交联动

2026-12-03；FL-018 / AC-22。macOS x86_64 合成 fixture、真实 stdio MCP 与 Chromium 验证通过；Windows 只交叉构建，没有原生运行证据。设计与边界见 [UI-003](../../../design/UI-003.md) 和 [ADR-0009](../../../adr/0009-native-git-history.md)。

[manifest.json](manifest.json) 记录真实环境、源码及二进制 SHA-256。源码仍未提交，base HEAD 不是本轮实现版本。Go 1.27.4、Git 2.43.0、Node 26.3.0；QA 使用既有 Playwright 1.61.0/Chromium，没有新增产品依赖。

[运行命令与退出码](checks/checks.json)：完整 go test -race、vet、macOS 构建、Windows amd64 交叉构建退出 0。最后仅调整模板显示范围/图形，随后重新构建两平台并对最终 macOS 二进制完成以下浏览器验证，散列一致。

- [历史浏览器记录](history/browser-demo.json)：四组通过。上方双栏同一水平位置、提交列表位于下方、完整提交信息；翻页选中与 merge 第二父比较；评论跨页保留、双栏后续行保持对齐；文件分页跨纯重命名时内容相同且保留旧路径；范围分页逐条展示真实比较及真实 OID/路径评论；草稿明确丢弃、监听器收尾。文件、索引、refs 指纹前后相同。
- [冲突浏览器记录](merge/browser-demo.json)：三栏编辑、采用/确认/保存与 MCP 结果回传仍通过，索引未变；工具列表仍只有历史、冲突和结果读取三个入口。
- Go 回归 `TestHistoryPaginationKeepsRenameAndRangeIdentity`：graph/file/range 每页一条逐页与完整查询比对，无重复/遗漏；末页/空页与非法 offset；范围行评论逐条重读真实比较；纯重命名的左右 blob 相同，不生成虚假新增行。既有内容失效、生命周期、进程边界回归一并通过。
- [取舍与旧断言调整](changes-and-limits.json)：删除未完成的自建 Local History 模块、采样、缓存、身份字段和工具；没有用 reflog 冒充 IDE 文件编辑快照，也未增加隐式 stash。

截图已检查：[历史桌面](history/screenshots/history-desktop.png)、[历史窄屏](history/screenshots/history-mobile.png)、[代码范围双栏](history/screenshots/range-desktop.png)、[范围窄屏](history/screenshots/range-mobile.png)。提交说明和代码使用文本节点显示。窄屏保留左右比较，各栏内部滚动，无整页水平溢出。

均为可丢弃仓库和合成点击，不是人工审美验收。未覆盖真实 AI 客户端人工使用、完整可访问性、Windows 原生桌面和大仓库性能。文件历史分页需从原始锚点走过前缀以保留重命名关系，尚未优化；受 30 秒 HTTP 查询超时和现有 Git 输出大小限制。Git -L 的非线性/跨文件重写限制继续保留。
