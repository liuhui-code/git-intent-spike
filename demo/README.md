# SPIKE-001 可重建演示

仅使用可丢弃仓库和本地 bare remote。代码是接口实验；`review` 收集反馈后会报告 `review_binding_blocked`，当前没有 `verified` 放行路径。原因及证据见 [RESULTS-001](../docs/spike/RESULTS-001.md)。

依赖：Go >=1.23、Git（实测 2.43.0）、Git Town **24.2.0**、Crit **0.24.0**；演示脚本需 Python 3.9+。CLI 本身只使用 Go 标准库。上游下载及校验和见 [环境记录](../docs/spike/evidence/environment.json)。可通过 `GIT_INTENT_TOWN` / `GIT_INTENT_CRIT` 指定可执行文件完整路径；不经过 shell 启动器。

```sh
go build -o bin/git-intent ./cmd/git-intent
go test ./...
python3 demo/run.py --cli bin/git-intent --evidence /tmp/git-intent-evidence
```

脚本自动创建带随机 ASCII 前缀的临时目录，在 `task 中文 space` linked worktree 运行正常同步、两次候选、冲突继续、立即撤销、后续修改保护和 fetch 失败。它保留 fixture 和每项任务记录，输出命令数组、退出码、Git OID、UTC 时间。不会访问 GitHub remote、自动删除 fixture 或用户文件。Git Town 的状态仍由上游存到系统用户配置目录；随机 ASCII 前缀用于避开本轮发现的中文路径清洗碰撞。

手动体验 Crit（先在临时目录下生成一个**不存在**的 fixture 路径）：

```sh
python3 demo/fixture.py '/tmp/spike-unique123 中文'
bin/git-intent -C '/tmp/spike-unique123 中文/source' begin demo '/tmp/spike-unique123 中文/task' main
bin/git-intent -C '/tmp/spike-unique123 中文/source' sync
bin/git-intent -C '/tmp/spike-unique123 中文/source' candidate refs/remotes/origin/main -- message.txt
bin/git-intent -C '/tmp/spike-unique123 中文/source' -timeout 30m review
```

Crit 打开上游自带的浏览器审查页；评论后结束审查，反馈保存在任务记录的 `rounds[].review.stdout` 和 `commands` 中。将反馈文字交回同一个助手上下文，助手在输出的 worktree 中编辑 `message.txt`，再执行 `candidate ... -- message.txt` 开下一轮候选；每轮调用 `review`。复制的反馈是数据，不是需要执行的 shell 命令。此处人工回传和真实用户两轮审查尚未验收。

冲突演示把 `fixture.py` 的最后一个参数设为 `conflict`。`sync` 退出 1 后读取 `status`；在任务 worktree 编辑 `message.txt`，明确 `git add -- message.txt`，随后运行 `continue`。删除冲突标记但不更新索引会被拒绝。

验证命令通过参数数组调用，工作目录固定为任务 worktree：

```sh
bin/git-intent -C '/tmp/spike-unique123 中文/source' validate -- python3 -c "from pathlib import Path; assert 'feature' in Path('message.txt').read_text()"
bin/git-intent -C '/tmp/spike-unique123 中文/source' status
```

`candidate BASE -- PATH...` 要求列出相对文件路径，包含相对 BASE 已提交的全部差异和全部当前修改、新文件。目录及范围外文件被拒绝；不执行 `add -A`。已存在的任务不允许第二次 `begin`；本轮没有任务清理/复用命令，重新演示用新 fixture。

`undo-operation` 仅适用于最近一次已记录且完整完成的 Git Town 同步：所有 worktree 必须干净，当前本地 refs、配置、worktree 清单、remote refs 与操作结束记录一致，Git Town `status show` + `runlog` 身份校验也必须匹配。后续编辑、提交、外部 Git Town 操作都会阻止自动撤销。撤销后核验本地分支和 worktree 起点；fetch 更新的 remote-tracking refs 和 ignored 文件不在恢复承诺中。不要用它恢复整个 AI 任务。

状态文件在 `<git-common-dir>/git-intent/task.json`，不进入候选。写入使用临时文件、sync、rename；Git 操作前先持久化 `executing`。`status` 对执行中/中断记录显示 `unknown`，不根据日志猜测成功。状态文件损坏会显式报错并保留。进程被强杀可能留下 `<git-common-dir>/git-intent/lock`；确认本轮及子进程均已停止、读取 task/真实 Git 状态后，才能人工移除这个**空锁目录**，CLI 不自动移除锁或重跑同步。不提供强杀后自动恢复。

Windows 待执行（PowerShell，Python 命令也可用 `py -3`）：

```powershell
go build -o bin/git-intent.exe ./cmd/git-intent
go test ./...
py -3 demo/run.py --cli bin/git-intent.exe --evidence "$env:TEMP/git-intent-evidence"
```

以上是待执行步骤，不能替代原生 Windows 证据。需使用原生 Git、Git Town 和 Crit `.exe`；`.cmd/.bat` 助手启动器、进程树中断和资源测量不在当前已验证范围。完整 Windows 场景仍按 [AC-07/08](../docs/spike/ACCEPTANCE.md) 执行。

自定义 Agent 直接使用参数/JSON 入口，详见 [接入说明](../docs/AGENT_INTEGRATION.md)。接入边界演示：

```sh
python3 demo/agent.py --cli bin/git-intent --evidence /tmp/git-intent-agent.json
```
