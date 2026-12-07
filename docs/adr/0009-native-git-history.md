# ADR-0009：优先复用 Git 原生历史，Show History 采用上下布局

- 状态：Accepted for current spike
- 日期：2026-12-03

用户要求参考 IDEA Show History：上方两栏比较内容，下方分页提交列表，选中一行联动比较，并展示提交信息。此决策替代 ADR-0008 中局部历史连续拼接 diff 的布局；AI 定位、独立临时页面与行评论约束继续有效。合并三栏不变。

提交图、指定文件历史与指定代码范围共用页面，按 AI 提供的参数定位。选中提交默认比较首父；merge 的其他父需明确选择。分页与内容都以打开时解析的完整 Git OID 为锚，不随 HEAD 改动漂移。列表默认每页 20 条，可指定 1–100 条；内部 offset 上限 10000，单次查询仍受时间与输出体积边界约束。文件回溯按既有单文件 --follow/首父重命名识别，非线性重写限制不变。

用户澄清“优先复用 Git，没有 Local History 就不要自行实现”。Git log 已包含本地未 push 的提交；reflog 记录本地引用变化，不是任意未提交编辑的自动快照。本轮删除曾开始但未完成验收的自建文件快照模块及工具，不添加自动采样、缓存、私有版本库或隐式 stash。也不把 reflog 重新命名为 IDEA Local History。需要新的原生 Git 面板时以具体请求定义范围。

数据读取复用 git log/show/diff；代码只承担分页、关联具体比较及 MCP 回传。评论绑定真实 OID/base/path/side/line/text。结果不表示当前工作区被批准或可自动执行写操作。

原生能力依据：[Git reflog](https://git-scm.com/docs/git-reflog)、[Git stash](https://git-scm.com/docs/git-stash)。界面与证据见 [UI-003](../design/UI-003.md)。Windows 优先与原生/交叉构建证据分级保持不变。

2026-12-05：双栏比较增加相同代码展开/折叠、差异聚焦与上下导航，见 [UI-004](../design/UI-004.md)。这只改变展示，不改变比较身份、Git 数据或 MCP 回传语义。
