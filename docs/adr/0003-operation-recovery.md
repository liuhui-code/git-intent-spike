# ADR-0003：从真实状态判断结果，并限定恢复范围

- 状态：Accepted for Spike
- 日期：2026-11-25
- 范围：SPIKE-001

## 背景

AI 说明“同步完成”“冲突已解决”只表达其判断。子进程退出码也不覆盖所有业务后置条件。结果需要回到实际 Git 引用、索引、工作区及验证记录确认。aicp 用 Git 的实际提交与远端状态检查代理执行结果，为这个原则提供了可读的实践参考；本轮借鉴机制，不照搬其 commit/push 工作流。[aicp](https://github.com/weskao/aicp)。

“撤销”也需要指明范围。Git Town 的 `undo` 针对最近一个完整执行的 Git Town 命令；`continue` 则用于恢复冲突中暂停的命令。两者不能等同于恢复整个 AI 任务内的任意文件操作。[undo](https://www.git-town.com/commands/undo)、[continue](https://www.git-town.com/commands/continue)。

## 决策

每个受管操作保存前置状态、执行结果及后置状态。至少记录操作类型、任务 ID、相关分支前后 OID、命令退出码、冲突状态和证据路径；可用时保存 Git Town runlog 的定位信息。具体输出格式与定位方式须在固定版本上验证。[Git Town runlog](https://www.git-town.com/commands/runlog)。

结果状态明确区分：

| 状态 | 含义 |
| --- | --- |
| 成功 | 命令完成且该操作要求的后置条件得到验证 |
| 等待处理 | 例如确有冲突、等待审查，保留可继续的状态 |
| 失败 | 证据确认命令或后置条件失败 |
| 未知 | 进程中断、读取失败或证据不足，尚不能确认结果 |

未读取到状态不能当作“没有变化”；fetch 失败不能当作“与远端一致”。正常摘要应说明已经验证的范围。例如本轮只验证本地同步结果，就不能将它写成已经推送成功。

冲突处理允许助手或用户编辑最终结果，不把 ours/theirs/both 按钮选择当作完整冲突解决能力。继续前读取实际未合并索引项，并在继续后核验结果与验证命令；仅扫描冲突标记文本不足以证明 Git 索引已解决，也不能证明合并语义正确。

## 恢复的具体约定

首轮仅演示 **撤销本工具记录的最近一次完整 Git Town 操作**。调用前必须证明：

- 当前目标仓库与 worktree 对应原任务；待撤销操作确实仍是 Git Town 可撤销的那个操作。
- 当前相关引用与工作区符合所记录的操作后状态。
- 操作之后没有需要保留的用户修改，也没有混入另一项受管操作。
- 本轮使用的本地演示远端没有出现需要另行解释的变动。

任一前提无法证明，就停止自动恢复，保留现状和证据，给出具体人工处理建议。不要为了让恢复成功而执行 `reset --hard` 或 `clean`。撤销执行之后仍需核验相关引用和工作区；失败或部分恢复必须如实报告，不能根据“命令已经调用”显示恢复成功。

正在冲突中暂停的命令不归入“最近完整操作的撤销”。首轮只保证识别状态并提供已验证的继续路径；中断/放弃的第三方语义需要单独探针，未验证前不承诺一键恢复。

| 机制 | 本轮允许的含义 | 不能据此承诺 |
| --- | --- | --- |
| 候选提交 | 固定该轮 Git 跟踪内容，便于比较和重新定位 | 备份所有 untracked/ignored 文件或外部状态 |
| Git Town undo | 恢复被确认的最近完整 Git Town 操作所覆盖的状态 | 撤销任意 AI 编辑或整段任务 |
| Git reflog | 帮助定位引用曾指向的提交 | 备份尚未进入 Git 对象的文件内容 |
| 操作日志 | 提供执行与核验的证据 | 自动使多个外部命令成为事务 |

Git reflog 记录引用更新；stash 对 untracked/ignored 的覆盖取决于选项，且会改变工作区。这些机制的边界以 Git 文档为准，首轮不会默默组合它们实现“万能撤销”。[git-reflog](https://git-scm.com/docs/git-reflog)、[git-stash](https://git-scm.com/docs/git-stash)。

## 比较过的方案

| 方案 | 取舍 |
| --- | --- |
| 相信 AI 最终说明 | 集成便宜，但不能区分误报、部分完成和未知状态；不选 |
| 只检查退出码 | 必须保留，但不够表达 Git 结果及审查版本；作为证据之一 |
| 每步自动 stash/reset 实现统一撤销 | 会混淆未跟踪内容、后续用户修改和远端状态；超出本轮范围 |
| 操作级日志与明确前后条件 | 恢复覆盖较窄，但能够解释和验证；本轮采用 |

## 影响

用户会看到少数需要人工处理的“未知”或“不能安全自动撤销”状态。原型的价值在于准确展示发生了什么、能继续什么以及证据在哪里，而不是把所有失败包装成成功。

外部程序可能自行修改共享状态。单活动任务降低混淆，不能消除所有外部并发；超出前后条件的情况应停止进一步修改。

## 如何验证

- 正常同步后撤销，比较相关分支 OID 和工作区，验证恢复范围与报告一致。
- 同步后添加用户修改，再请求撤销；工具拒绝自动恢复且文件保持原样。
- 人为让子进程失败或终止，检查结果为失败/未知，并可重新读取真实状态。
- 保留未合并索引项但删除冲突文本标记，工具仍应识别未解决状态。
- 模拟 fetch 失败，摘要不得显示远端已经同步。
- 若选定 Git Town 版本无法可靠定位可撤销操作，将恢复功能记为受阻，附证据，不用未验证命令补齐演示。

## 何时重访

进入真实远端发布、多任务并发或需要恢复用户未提交内容时，需要新的恢复设计与独立验收。已经发布的历史、外部服务副作用和任意磁盘写入不在本 ADR 的承诺中。

## 原始参考

- [aicp](https://github.com/weskao/aicp)
- [Git Town undo](https://www.git-town.com/commands/undo) / [continue](https://www.git-town.com/commands/continue) / [runlog](https://www.git-town.com/commands/runlog)
- [git-ls-files](https://git-scm.com/docs/git-ls-files)
- [git-reflog](https://git-scm.com/docs/git-reflog) / [git-stash](https://git-scm.com/docs/git-stash)

## 2026-11-26 实测边界

`status show` 与 `runlog` 在 linked worktree 下可读。本轮使用二者完整输出的 SHA256 作为固定版本的 **Git Town 状态身份**，独立于 task ID 与本地 operation record ID；它不是上游承诺的通用 operation UUID。撤销前比较该身份，以及本地 heads、worktree 清单、local config、remote refs；同时检查所有 worktree 干净。立即撤销和后续文件/提交/外部 Git Town 操作保护已通过 [AC-04](../spike/ACCEPTANCE.md)。

另发现 Git Town 的 `SanitizePath` 会清洗非 ASCII 字符：`/private/tmp/git-intent-probe 正常/task` 和 `/private/tmp/git-intent-probe 冲突/task` 指向相同状态目录 `private-tmp-git-intent-probe-task`。本轮演示改为随机 ASCII 前缀，保存身份后仍检测外部操作漂移；这不证明全局状态目录无碰撞，进入真实工作区前必须补测/解决。来源：[固定目录算法](https://github.com/git-town/git-town/blob/dfc1fb6b8583cc4d0df7e1ef785ac1bc9540bd70/internal/config/configdomain/user_config_dir.go)、[正常](../spike/evidence/probe-town-configured.json)、[冲突](../spike/evidence/probe-town-conflict.json)。
