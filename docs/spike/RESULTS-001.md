# SPIKE-001 结果：Adjust

2026-11-26。本轮交付了可运行的 Go CLI、可重建的本地 fixture、核心测试和运行证据。**本地 Git 状态核验与 Git Town 组合可行；完整的 Crit 人工审查闭环及原生 Windows 尚未成立，因此不进入 MVP。**

本轮会话从约 15:59（Asia/Shanghai）开始，至 16:52 收尾，约 53 分钟墙钟时间，包含依赖下载、磁盘不足处理、编译和接口等待。没有独立计量有效开发时间；未耗尽 8 小时时间盒，按明确接口阻塞提前收束。精确运行时间见证据中的 UTC 时间。没有把未执行项补记为成功。

## 交付和已成立的机制

- [CLI](../../cmd/git-intent/)：`begin`、`sync`、`continue`、`candidate`、`review`、`validate`、`status`、`undo-operation`。只使用 Go 标准库，以参数数组和明确 cwd 启动进程。限制为一个活动任务、可丢弃仓库、绝对本地 bare origin，不支持真实远端发布。
- [演示](../../demo/README.md)：从零创建正常/冲突场景，固定依赖为 Git Town 24.2.0、Crit 0.24.0；实测 Git 2.43.0、Go 1.27.4、Codex CLI 0.172.0、macOS x86_64。详见 [环境](evidence/environment.json)。
- [核心测试](evidence/go-test.txt)：`go test -p 1 -v ./...` 退出 0。覆盖脏起点保留、单活动任务/锁、文件/仅索引/untracked/候选 ref/基线 ref 变化、隐藏索引标志、范围外暂存拒绝、新文件与 ignored、参数边界、验证失败/修改内容/超时、依赖缺失及损坏记录。核心测试提供的 completed-operation 记录是测试前提，不作为上游集成证据。
- [真实演示 run-3](evidence/run-3/demo.json)：7 项通过；[run-2](evidence/run-2/demo.json) 在独立新 fixture 重复了其中 6 项。正常同步、冲突继续均比较了本地 remote 的前后 refs；没有产生推送。冲突文本被编辑但索引未更新时，`continue` 被拒绝。
- 候选记录独立的 task/round、start commit、review base/candidate commit/tree、candidate ref 和路径范围。修订产生新轮次，旧验证不会被复制。验证前后重新读取 Git；不存在只靠退出 0 进入 `verified` 的路径。
- 立即 undo 恢复记录范围内的本地 branches/worktrees，ignored 内容保留；后续编辑、新候选提交、外部 Git Town 操作都会在调用 undo 前拒绝。Git Town 状态身份由公开 `status show` + `runlog` 输出 SHA256 生成，和任务 ID、operation record ID 分开保存。它是固定版本适配，不是上游通用 UUID。

## 阻塞与被收缩的范围

**Crit 固定范围初始化失败。** 锁定的 v0.24.0 能启动 daemon 和登记会话，但 `review --range <完整 base OID>..<完整 candidate OID> --no-open --output ...` 的 `/api/session` 在最终约 90 秒轮询内持续返回 HTTP 503 `Initializing...`。已分别尝试路径规范化、明确禁用 loopback 代理、将客户端输出写文件；未消除停滞。探针随后终止自己创建的客户端，记录 `approved: false` 和关闭输出。[最终探针](evidence/probe-crit.json)。根因未确定，不能声称是某个上游缺陷。启动时的就绪失败和清理阶段的客户端退出 0 分别记录，后者不算审查通过。

一次手动诊断中，符号范围 `main..HEAD` 的 `/api/session` 返回了 base/head 与 diff 文件列表；synthetic `/api/finish` 返回批准，并使客户端退出。这只是接口诊断，没有真实人工审查，也没有证明固定 OID 调用和正式反馈链路。未把它算作 AC 通过。

**批准仍缺完成时范围绑定。** 固定源码的 `/api/finish`、`/api/review-cycle` 返回批准、评论和继续命令；`/api/focus` 可切换范围。完成输出未包含本轮要求的不可混淆 base/head 身份。因此只保存启动 OID，再接收批准行，仍不足以证明批准对应那份差异。这一结论来自代码检查；原计划的“切换范围后完成”运行实验由于初始化停滞未执行。见 [ADR-0002 补充](../adr/0002-review-version-binding.md)。当前 `review` 即使进程完成也只能收集反馈并报告 `review_binding_blocked`；没有 `verified` 放行路径，不把 hooks 当门禁。

**Git Town 状态目录存在路径清洗碰撞。** 两个只在中文部分不同的 fixture 路径实际定位到相同 runstate/runlog 目录。见 [正常](evidence/probe-town-configured.json) 与 [冲突](evidence/probe-town-conflict.json) 的路径，以及 [ADR-0003](../adr/0003-operation-recovery.md)。最终 fixture 使用随机 ASCII 前缀；包装层比较操作身份以发现漂移。进入真实工作区前仍需要解决/验证这种全局状态冲突。

**Windows 和资源未测。** 没有原生 Windows 主机、完整浏览器人工审查、`.cmd/.bat` 助手入口或进程树中断证据，也没有 CLI/Git/Git Town/Crit/浏览器/助手的 Windows 资源读数。AC-07/08 保持 blocked；不以 macOS 或编译推断 Windows 可用。

## 体验与操作数

run-3 共记录 49 条顶层子进程调用，包括 fixture 外的验收读数和故障注入；Git Town 内部子进程不在此数中。正常两轮候选场景有 10 次 CLI 调用，其中 2 次是故意验证第二个 begin/重复 sync 被拒绝；第一轮从 begin 到验证需 begin → sync → candidate → validate 四次 CLI 调用。冲突场景额外编辑、明确暂存、continue；未暂存的 continue 是故意的失败检查。

这些是机器演示步骤，不是已测用户操作成本。完整 Crit 评论 → 同一助手修订 → 再审查没有完成，人工复制反馈的实际次数、看到 diff 的等待、浏览器退出体验和相对“直接用助手 + Git”的收益均未知。没有据此宣称更轻量或更方便。

## 失败记录和限制

[run-1](evidence/run-1/demo.json) 的前 5 项通过；最初的 upload-pack 故障注入同时破坏了 `ls-remote`，在真正 sync 前被拒绝，旧实现仍显示 ready。已加入失败原因持久化和回归测试，并改用只让 fetch 失败的 fetchspec，最终 run-2/3 通过。Crit 初期短就绪超时、延长超时及输出文件尝试均保留在证据索引中。

依赖下载曾停滞；Go 首次编译因磁盘不足失败。仅清理本轮重复下载/临时上游源码，校验官方 SHA256 后精简解包工具链，以 `-p 1` 完成标准 Go 测试。没有删除用户其他文件。此环境故障不计作产品资源测量。

状态文件采用临时文件、sync、rename，操作前记录 executing；不承诺磁盘断电事务。强杀可留下锁，需人工核实进程已停止和真实 Git 状态；不自动清锁或重复同步。SIGINT/超时仅终止直接子进程，整个子进程树（尤其 Windows）仍未验证。外部并发 Git 写入不具有全局隔离。普通输入保留，未自动 stash/reset/clean。

## 下一轮最小实验

1. 只诊断 Crit 固定完整 OID 范围初始化；保存成功时的 session focus 和实际文件内容。若符号范围与固定范围有差异，最小化复现后再决定适配或更换版本。
2. 在初始化问题解决后，运行两轮真实人工评论；取得完成时的 base/head、session/round 和明确批准的关联证据。若公开接口无法满足，评估一个范围明确的显式批准快照；先更新 ADR，再实现。
3. 补测 Git Town 状态目录碰撞和 Git 操作中断；在 Windows x64 的中文/空格路径运行同一 fixture，并按进程至少采样三次资源。

本轮每项 AC 已在 [验收矩阵](ACCEPTANCE.md) 判为 pass 或 blocked。**决策为 Adjust，保持薄 CLI 方向，不增加前端、后台或 Agent 平台。**

## 后续补充：自定义 Agent 接入

按用户后续要求新增 `git-intent agent` 参数入口和 [Agent 操作说明](../AGENT_INTEGRATION.md)。统一 JSON 覆盖成功、冲突、失败和未知状态，输出实际冲突路径、当前候选、验证记录、反馈和下一步提示。复用原有动作一次，不调用模型或新增编排平台。

[AC-11](ACCEPTANCE.md) 在 macOS 上的参数/JSON 契约已通过，含 8 项 Agent 接口测试、原有回归及真实正常/冲突两条流程。记录见 [独立证据](evidence/agent-integration/README.md)。这是调用契约验证；完整模型执行、Crit 人工批准绑定和 Windows 阻塞没有因此消除，整体结论仍为 Adjust。
