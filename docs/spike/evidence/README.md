# SPIKE-001 证据索引

2026-11-26，macOS x86_64。仅项目自有可丢弃 fixture 和本地 bare remote，无业务代码或凭据。

| 证据 | 内容与边界 |
| --- | --- |
| [PLAN-001](PLAN-001.md) | 编码前声明的未知项、环境和范围 |
| [environment.json](environment.json) | 实际版本、系统、下载校验和、项目基准提交 |
| [manifest.json](manifest.json) | 本轮未提交实现的文件 SHA256、二进制 SHA256；避免把基准提交误作实现版本 |
| [go-test.json](go-test.json)、[go-test.txt](go-test.txt) | 最终 Go 命令、时间、退出码和各测试输出 |
| [probe-town-normal.json](probe-town-normal.json) | 错误父分支配置的初次失败；不是同步成功 |
| [probe-town-configured.json](probe-town-configured.json) | 公开 set-parent、正常 sync、remote refs、status show/runlog |
| [probe-town-conflict.json](probe-town-conflict.json) | 真实冲突、索引、continue、remote refs 和操作状态 |
| [run-1](run-1/demo.json) | 初次实际 CLI 演示；前 5 项通过，fetch 故障注入/状态断言失败，后续已修正 |
| [run-2](run-2/demo.json) | 独立 fixture 六项通过 |
| [run-3](run-3/demo.json) | 最终构建七项通过，新增外部 Git Town 操作身份变化保护 |
| [probe-crit-initial-failure](probe-crit-initial-failure.json) | 第一版就绪超时，缺少诊断输出 |
| [probe-crit-attempt-2](probe-crit-attempt-2.json) | 路径规范化、记录客户端清理；仍未就绪 |
| [probe-crit-short-timeout](probe-crit-short-timeout.json) | 禁用 loopback 代理并记录 HTTP 503；短等待仍失败 |
| [probe-crit-long-timeout](probe-crit-long-timeout.json) | 延长就绪等待后仍未初始化 |
| [probe-crit.json](probe-crit.json) | 最终将输出改存文件，仍 503；清理输出不算审查通过 |

`run-*/*-task.json` 为对应 fixture 的完整任务记录，包含本工具生成的 argv/cwd/UTC/退出码、起点与候选 OID、操作前后快照。`demo.json` 的 CLI stdout 是为减少重复而提取的观察字段，另保留 raw stdout SHA256；不声称该摘要是完整原始 stdout。完整 task 记录可用于复查具体子命令结果。

所有 Crit 探针均标明 synthetic；最终失败发生在评论/完成实验之前，没有真实人工批准。未运行 Windows 或资源测量。状态与后续实验见 [RESULTS-001](../RESULTS-001.md)。

后续 Agent 接入的 AC-11 证据单独保存在 [agent-integration](agent-integration/README.md)，含独立源码/二进制 manifest，不覆盖本页上一轮的历史证据。

SPIKE-002 的可视化 MCP 证据独立保存在 [mcp-visual](mcp-visual/README.md)，不改写 SPIKE-001 的验证结果。

SPIKE-003 的历史面板、Windows 交叉构建和原生待验证边界见 [history-panel](history-panel/README.md)。

当前独立临时面板、三联合并与行评论见 [UI-002](ui-002/README.md)，关联 FL-017 / AC-21；修正 UI-001 的工作台导航形态，旧记录保留。

当前 Git 原生历史上下双栏、分页和提交信息见 [UI-003](ui-003/README.md)，关联 FL-018 / AC-22。用户要求取消自建 Local History；UI-002 的三联合并与其他历史证据保留。
