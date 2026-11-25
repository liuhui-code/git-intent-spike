# 架构决策记录

ADR 记录影响实现方向的决定、理由和退出条件。这里的 **Accepted for Spike** 表示本轮实验按此执行，不表示已经实现，也不表示已证明适合生产使用。

| 编号 | 决策 | 状态 | 日期 |
| --- | --- | --- | --- |
| [ADR-0001](0001-thin-cli-composition.md) | 用薄 CLI 组合现有工具，复用现有 AI 助手 | Accepted for Spike | 2026-11-25 |
| [ADR-0002](0002-review-version-binding.md) | 审查、反馈和验证绑定具体 Git 内容版本 | Accepted for Spike | 2026-11-25 |
| [ADR-0003](0003-operation-recovery.md) | 从真实 Git 状态判断结果，限定恢复的作用范围 | Accepted for Spike | 2026-11-25 |
| [ADR-0004](0004-windows-validation.md) | Windows 原生验证，并测量完整使用链路 | Accepted for Spike | 2026-11-25 |

## 维护方式

1. 实现中发现决定不成立，先在对应 ADR 补充证据，再新增或更新决策；不要静默改变约定。
2. 功能进度记在 [Feature Ledger](../FEATURE_LEDGER.md)，实验任务和结果记在 [SPIKE-001](../spike/SPIKE-001.md)。ADR 不用来替代验收记录。
3. 调整对用户可见的行为、版本绑定方式、恢复范围或平台承诺时，需要更新相关 ADR。
4. 当前文档中的接口和数据字段是设计约定。第三方工具的实际命令、输出和平台行为，必须经过 Spike 探针后才可视为可用集成。
