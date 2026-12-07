# 协作与实现约定

本仓库当前有可运行 spike。开始实现时，先读 `README.md`、`docs/PRODUCT_INTENT.md`、`docs/spike/SPIKE-003.md`、`docs/FEATURE_LEDGER.md` 和相关 ADR，尤其是 ADR-0006/0007；历史 MCP 实验见 SPIKE-002，旧 CLI 实验见 SPIKE-001。

## 实现顺序

1. 核实锁定的上游版本，运行任务文档要求的接口探针。
2. 写明本轮要消除的未知项，再添加足够完成这一验证的代码。
3. 优先调用上游公开接口；新增适配层承载面板所需 Git 数据、会话生命周期、具体版本关联与结果回传。
4. 以可丢弃 fixture 演示成功和失败路径，随后取得原生 Windows 证据。
5. 用证据更新 Feature Ledger；到达时间盒后记录继续、缩减或停止的决定。

## 设计约束

- 现有 AI 助手负责推理与修改；本项目不自行增加嵌套 Agent 编排平台。
- 调用方 task ID、面板 session ID 与 Git 内容身份分别记录，不能互相替代；不创建旧 CLI 的任务编排状态。
- 比较基线与所查看版本分别命名；写入绑定具体内容，外部变化必须重新核验。纯浏览不引入审批门槛。
- Git 子进程使用参数数组和明确工作目录；不得直接把模型输出拼接成 shell 命令执行。
- 初始工作区不满足范围条件时保留内容并报告；不要自动 stash、reset、clean 来掩盖问题。
- 每种恢复操作说明覆盖范围与前提。不能宣称恢复整个 AI 任务或未记录的修改。
- 不引入没有使用者的通用接口、插件系统、常驻服务或新前端。重复出现的实际需求再驱动抽象。
- 已有用户授权应被准确继承；不要为每个可逆步骤重复请求确认。

## 证据与文档

- `planned`、`implemented`、`verified` 要区分；只有与验收 ID 对应的运行证据支持 `verified`。
- 记录真实版本、操作系统、命令参数、退出码、必要 Git OID 和时间。敏感值不进入公开仓库。
- 性能报告写明测量方法、进程范围和原始读数；交叉编译成功不等于 Windows 运行成功。
- 接口探针推翻 ADR 时记录新证据与替代决策，不静默扩大任务范围。
- 测试优先覆盖版本失效、冲突继续、状态未知、恢复保护和进程边界，不为低风险文字编辑增加测试套件。

## 公开仓库边界

只提交项目自身内容与可公开的演示证据。真实业务仓库、凭据、私人对话及第三方代码均不默认复制进来。引用或复用上游代码时保留其许可证和具体来源。

## 自定义 Agent 调用入口

旧 CLI/Agent、Git Town/Crit 工作流与候选冻结代码已删除，不再指导 Agent 调用。历史说明见 [docs/AGENT_INTEGRATION.md](docs/AGENT_INTEGRATION.md)。外部 AI 统一通过当前 MCP 面板接入，在 unknown/锁定状态停止写入并核查。

## MCP 可视化入口

当前产品入口为 `git-intent mcp`，不预先绑定项目；Agent 根据用户描述和工作区上下文定位仓库，每次开面板通过 `worktree` 传入绝对路径，目标含糊时在对话中澄清。显式 `-C <仓库>` 仅保留旧配置的仓库范围限制，见 ADR-0010。接入规则见 [docs/MCP_INTEGRATION.md](docs/MCP_INTEGRATION.md)。目前提供 `git_open_history`、`git_open_changes`、`git_resolve_conflicts` 和 `git_ui_result`，结果返回原 AI，不嵌套调用模型。旧 review/selection 工具及 approved/selected_paths 字段保持删除；history 的 selection 返回明确提交/基线/路径/行范围，不能当批准。冲突保存只写明确确认的工作区文件，不能自动暂存/continue/commit/push；stale/partial/unknown 不可当作完成。

产品方向以 [ADR-0006](docs/adr/0006-conversational-git-panels.md) 为准。SPIKE-003 按 [ADR-0007](docs/adr/0007-windows-history-spike.md) 参考 MIT SourceGit 实现有界的提交图/差异/文件历史与 Git -L 试验；来源保留在 third_party/sourcegit。纯浏览不需要批准或干净工作区，不写 Git 元数据，关闭不代表授权；页面内连续导航。Windows 优先、macOS 次之，原生 Windows 与交叉构建证据必须区分。新增写操作单独定义与验收。

当前交互形态以 [ADR-0008](docs/adr/0008-focused-temporary-panels.md) 为准：AI 定位后打开独立临时面板，不添加全局导航或路径表单。合并左当前/中结果/右传入；代码范围历史突出 diff。历史行评论必须经服务端重新核对完整比较身份与实际行文本后回传，不是批准。

当前历史页面以 [ADR-0009](docs/adr/0009-native-git-history.md) 为准：上方左右比较，下方分页提交列表与提交详情；只复用 Git 原生历史，不自建 Local History、自动快照采样或版本缓存。不要把 reflog 当作未提交文件编辑快照。

本地未提交改动按 [ADR-0011](docs/adr/0011-uncommitted-changes.md) 复用历史页面，分别显示 HEAD→索引、索引→工作文件和未跟踪文件。只读；结果使用 local_selection 与内容摘要，不伪造提交 OID，不复活旧选择/审批工具。外部变化标 stale，无法核验标 unknown；不自建 Local History。
