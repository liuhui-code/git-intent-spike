# 历史 Agent 入口已移除

2026-12-02：按用户要求删除偏离产品方向的旧 CLI/Agent 代码及演示。`git-intent agent`、任务 worktree 编排、Git Town/Crit 同步/审查、候选冻结和 JSON v1 动作协议不再提供。

当前请按 [MCP 接入说明](MCP_INTEGRATION.md) 使用当前历史与冲突面板；工具为 git_open_history、git_resolve_conflicts、git_ui_result。当前布局与原生 Git 范围以 [ADR-0009](adr/0009-native-git-history.md) 为准。

旧 AC-11 的执行记录保存在 [Agent 历史证据](spike/evidence/agent-integration/README.md)，仅描述当时版本，不表示当前入口可用。历史源码和演示可查阅 [SPIKE-001 提交](https://github.com/liuhui-code/git-intent-spike/tree/107786a427fa2f2f86ca540b7be39cd84ae8bc7b)。
