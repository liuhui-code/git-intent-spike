# 架构决策记录

ADR 记录影响实现方向的决定、理由和退出条件。这里的 **Accepted for Spike** 表示本轮实验按此执行，不表示已经实现，也不表示已证明适合生产使用。

| 编号 | 决策 | 状态 | 日期 |
| --- | --- | --- | --- |
| [ADR-0001](0001-thin-cli-composition.md) | 用薄 CLI 组合现有工具，复用现有 AI 助手 | Accepted for Spike | 2026-11-25 |
| [ADR-0002](0002-review-version-binding.md) | 审查、反馈和验证绑定具体 Git 内容版本 | Accepted for Spike | 2026-11-25 |
| [ADR-0003](0003-operation-recovery.md) | 从真实 Git 状态判断结果，限定恢复的作用范围 | Accepted for Spike | 2026-11-25 |
| [ADR-0004](0004-windows-validation.md) | Windows 原生验证，并测量完整使用链路 | Accepted for Spike | 2026-11-25 |
| [ADR-0005](0005-mcp-visual-capabilities.md) | AI 按需调用可视化 Git 能力，用户结果通过 MCP 返回 | Accepted for SPIKE-002 | 2026-12-02 |
| [ADR-0006](0006-conversational-git-panels.md) | AI 对话驱动的临时 Git 客户端面板，包含历史浏览与局部代码追踪 | Accepted for direction；有界切片见 ADR-0007 | 2026-12-02 |
| [ADR-0007](0007-windows-history-spike.md) | Windows 优先，参考 SourceGit 的轻量历史面板切片 | Accepted for SPIKE-003 | 2026-12-02 |
| [ADR-0008](0008-focused-temporary-panels.md) | AI 定位的独立临时面板、三联合并与历史行评论 | Accepted for current spike | 2026-12-03 |

| [ADR-0009](0009-native-git-history.md) | 原生 Git 历史、上下双栏与分页提交联动；不自建 Local History | Accepted for current spike | 2026-12-03 |

## 维护方式

1. 实现中发现决定不成立，先在对应 ADR 补充证据，再新增或更新决策；不要静默改变约定。
2. 功能进度记在 [Feature Ledger](../FEATURE_LEDGER.md)，实验任务和结果记在 [SPIKE-001](../spike/SPIKE-001.md)。ADR 不用来替代验收记录。
3. 调整对用户可见的行为、版本绑定方式、恢复范围或平台承诺时，需要更新相关 ADR。
4. 当前文档中的接口和数据字段是设计约定。第三方工具的实际命令、输出和平台行为，必须经过 Spike 探针后才可视为可用集成。

当前仓库定位规则见 [ADR-0010：由 Agent 按调用定位仓库](0010-agent-resolved-repository.md)（Accepted for current spike，2026-12-03），修正启动时绑定单仓库的接入限制。

[ADR-0011：复用历史页面查看本地未提交改动](0011-uncommitted-changes.md)（Accepted for current spike，2026-12-05），只读展示暂存区、工作区和未跟踪文件。
