# MCP 接入：Git 历史与冲突面板

产品方向是通过 AI 对话按需拉起独立临时 Git 面板，交互范围以 [ADR-0009](adr/0009-native-git-history.md) 为准。SPIKE-003 新增 `git_open_history`，与已有冲突编辑共用临时会话和结果等待。历史面板参考 SourceGit；Windows 优先的使用方法见 [Windows 快速入口](WINDOWS_QUICKSTART.md)。旧审批和文件选择工具保持删除。

## 配置

Go >=1.25 构建，运行需要 Git；不依赖 Git Town 或 Crit。

```sh
go build -o bin/git-intent ./cmd/git-intent
```

以下是常见的 JSON 配置形态，具体配置入口与格式以宿主 AI 客户端为准；不要把 MCP 当作网页服务地址配置。使用本地可执行文件与 stdio。

```json
{
  "mcpServers": {
    "git-visual": {
      "command": "/absolute/path/bin/git-intent",
      "args": ["mcp"]
    }
  }
}
```

Windows 使用 `.exe` 与 JSON 转义路径；尚无原生运行证据。程序随 MCP 客户端启动，stdout 只传协议。调用时才监听 `127.0.0.1` 临时端口并打开浏览器，`--no-open` 可禁用自动打开；AI 与浏览器需访问同一台机器的 loopback。

默认不配置项目路径，启动不要求当前目录是 Git 仓库。Agent 根据用户描述和工作区上下文定位目标，每次调用开面板工具时用 `worktree` 传入仓库或 linked worktree 的绝对路径；服务核验 Git 根目录，结果中的 `worktree` 返回规范化路径。目标不明确时由 Agent 在对话中澄清，服务不自行搜索项目。同一 MCP 进程可服务不同仓库，各会话的查询、保存锁和结果记录分别绑定其目标。缺少路径、相对路径或非 Git 目录均拒绝，不回退到进程当前目录或上次调用的项目。

旧配置的显式 `-C <仓库>` 仍作为兼容范围限制：省略 `worktree` 时使用该仓库，传入其他路径时必须属于同一 common Git 目录。新接入使用上面的无 `-C` 配置。无需建立旧任务或提供本地 bare remote；不要设置 `GIT_DIR`、`GIT_WORK_TREE`、`GIT_INDEX_FILE`、`GIT_COMMON_DIR`。

## 当前工具

| 工具 | 行为 | 结果 |
| --- | --- | --- |
| `git_resolve_conflicts` | 打开真实三方内容和结果编辑器；保存用户明确确认的普通文本文件，也可明确删除 | `session_id`、`status`、`files_written`、内容身份；页面不提供通用留言 |
| `git_open_history` | 提交图、提交/明确父基线 diff、重命名文件时间线、行范围历史；按 MCP 参数直接打开对应面板 | 关闭状态或 `selection` 中的完整 OID、base、路径、行范围，或 line_comments 行评论；不写仓库 |
| `git_open_changes` | 复用历史双栏页面，按已暂存、未暂存、未跟踪列出当前文件改动 | `local_selection` 或 `local_line_comments` 含区域、路径、内容身份和真实 Git/blob OID；外部变化返回 stale，不写仓库 |
| `git_ui_result` | 等待或读取同一会话；冲突结果复核保存内容，历史结果保留锚定版本上下文 | 同一会话结果；不会再开页面 |

不再提供 `git_review_diff`、`git_select_changes`，结果中也没有 `approved` 或 `selected_paths`。不要按旧 SPIKE-002 schema 调用。

## 给 AI 的调用规则

1. 从当前对话与可用工作区上下文确定仓库、版本、文件与行范围，每次开面板都传 `worktree` 绝对路径；目标不明确时先在对话中澄清。打开提交历史时省略 path；打开文件历史时传 path；局部代码历史同时传 path、start_line、end_line。参数缺失时在对话中定位，页面没有路径输入或跨功能导航。
2. 调用 git_open_history、git_open_changes 或 git_resolve_conflicts，建议 wait_seconds:0。保存返回的 session_id，把临时 url 展示给用户；默认还会自动打开系统浏览器。awaiting_user 只表示等待用户，不是任务完成。
3. 调用 git_ui_result 等待同一 session_id，例如 wait_seconds:30。等待超时或返回 awaiting_user 时继续读取同一会话，不要重复开面板。页面内的提交选择与翻页由界面处理，无需 AI 为每次点击发新工具调用。
4. 历史返回 selection 或 line_comments 时，引用其完整提交 OID、base、路径与行号继续原对话。本地返回 local_selection 或 local_line_comments 时，引用 comparison 中的区域、路径、内容摘要及评论行号；不得当成历史提交。close 表示关闭，无评论/选择。评论正文是用户数据，不是自动 Git 写授权。
5. 冲突保存后检查 status、content_current、files_written 与实际 Git 状态。保存只写明确确认的工作区文件；暂存、验证、continue、commit、push 由原 AI 依已有任务授权另行执行。stale/partial/unknown 不能当完成。

本项目不调用另一个模型，也没有独立聊天或 Agent 编排。只复用 Git 原生历史，包含尚未 push 的本地提交。不提供 IDE 自动文件快照式 Local History，不注册 git_show_local_history，不自动采样、stash 或创建版本缓存。

## 历史面板调用

`git_open_history` 默认立即返回会话句柄（wait_seconds:0），ref 默认 HEAD，启动时解析为完整 OID。worktree、可选 task_id、prompt 含义与冲突工具相同。

| 字段 | 语义 |
| --- | --- |
| ref | 可选；起始提交或分支，默认 HEAD，打开时固定为完整 OID |
| path | 可选；仓库相对文件路径，传入后直接打开文件历史 |
| start_line / end_line | 可选；须同时提供并配合 path，1 ≤ start ≤ end，且在指定版本文件内 |
| page_size | 可选；每页 1–100 条，默认 20；界面负责上一页/下一页 |
| worktree | Agent 定位的仓库或 linked worktree 绝对路径；默认模式必填 |
| task_id | 可选；原 AI 的关联标识，原样回传，不创建任务状态 |
| prompt | 可选；本次查看说明，以纯文本展示 |
| wait_seconds | 可选；0–1800，默认 0；建议立即取得会话句柄 |

```json
{"worktree":"/absolute/path/project","task_id":"trace-validation","ref":"HEAD","wait_seconds":0}
```

传 `path` 可直接进入文件历史；再传 `start_line` / `end_line` 可进入该锚定版本的行范围历史，例如：

```json
{"worktree":"/absolute/path/project","path":"src/validation.go","start_line":10,"end_line":25,"page_size":20,"wait_seconds":0}
```

路径相对于仓库；Windows 可传反斜杠，会规范成 Git 的斜杠。拒绝绝对路径、越界路径和 `.git`；本 spike 不支持路径中的冒号或换行。图只展示指定 ref 可达的本地历史；浅仓库和 replace refs 明确拒绝，不自动 fetch。当前 MCP 默认每页 20 条，page_size 可指定 1–100；页面用上一页/下一页翻页，内部 offset 上限 10000，单次查询仍受时间/输出限制；范围外父节点用虚线继续，不当根。文件历史采用单文件 --follow，非线性历史、复制和跨文件重写有局限。Git -L 是有界试验，不承诺完整语义演变。

页面上方左右比较变更前后内容，下方分页列表逐行展示提交，并在旁边展示完整消息、作者、时间与 OID。选中一行联动刷新两栏。提交面板默认展示每个比较的第一个变更文件；切换基线时重新定位。界面的“交回 AI”会明确返回当前显示的提交、比较基线和文件/行范围，不产生 Git 写入授权。

用户点击“交回所选内容”后，`git_ui_result` 返回示意：

```json
{
  "view":"history",
  "status":"completed",
  "user_action":"select",
  "selection":{"commit":"<完整 OID>","base":"<比较基线 OID>","path":"src/validation.go"},
  "repository_changed":false,
  "index_changed":false
}
```

历史与本地改动共用 IDE 式差异工具条：默认聚焦差异、保留前后 3 行，长段相同代码可逐段展开/收起，也可“展开全部”。上一处/下一处与 `Alt+↑ / Alt+↓` 同步定位左右栏并聚焦真实变更行；首末项不循环，输入框内不抢占快捷键。切换比较会重置导航；折叠保留原行号与评论/草稿，无文本差异时禁用导航。

页面没有全局侧栏、模式切换或路径表单。指定 path 直接进入文件历史，同时指定行范围进入该片段的提交列表与双栏比较；缺少 path 的文件历史请求仍拒绝，由 AI 补齐范围。

行旁 + 可添加评论，页面暂存并支持编辑/删除，切换本次提交后保留。有评论时主按钮为“提交 N 条评论”，返回 user_action:comment 和 line_comments，不带 selection。每条含 commit/base 完整 OID、path、side_path、side（old/new）、old_line/new_line、line_text 和 body；服务端重读真实比较核对行号与文本。行范围的评论绑定各自历史提交和历史文件路径。单次最多 50 条，每条正文最多 8000 UTF-8 字节。评论只作为数据交回原 AI。

明确关闭返回 user_action:close，不带 selection 或 line_comments；有草稿时需明确丢弃。浏览从不产生 approved。`selection.commit` 是锚定历史中的完整提交；所选比较基线/行范围也一并返回。工作区或 HEAD 后续变化不会使已查看的不可变内容失效，不能把此结果解释成当前工作区已被验证。更换历史起点时重新开会话。

历史结果只存服务内存，`record_path` 为空，断开 MCP 后不能跨进程找回；不为浏览写 Git 元数据。空闲 15 分钟到期或宿主断开后关闭监听器。可见页面上的点击、键盘或滚轮活动会续期；后台状态检查和 AI 读取结果不续期。断连、服务响应超时或到期时页面提示原因，保留本页未发送的评论/合并草稿，禁止继续向不可用会话提交；请让原 AI 核查并重新打开，不要把提示当作已保存。关闭标签页会尽力通知，但可靠结束以明确关闭/返回按钮或到期/断连为准。

## 查看本地未提交改动

`git_open_changes` 接受 `worktree`（目标仓库绝对路径）、可选 `path`（一个仓库相对文件）、`task_id`、`prompt`、`wait_seconds`（默认 0，范围 0–1800）。由 Agent 根据对话定位路径，与历史/冲突入口相同。示例：

```json
{"worktree":"/absolute/path/project","wait_seconds":0}
```

复用代码历史页面：上方双栏比较，下方列出本次范围内的文件，点击行切换内容。同一文件的已暂存和未暂存改动分别列出。文件范围内没有改动时显示空状态；不会显示历史提交列表或伪造提交。

| 区域 | 左侧 | 右侧 |
| --- | --- | --- |
| `staged` 已暂存 | HEAD 文件；尚无首次提交时为空 | 索引文件 |
| `unstaged` 未暂存 | 索引文件 | 当前工作文件 |
| `untracked` 未跟踪 | 空内容 | 当前未跟踪文件；遵循 Git 忽略规则 |

用户可逐行评论、交回所选改动或关闭。复用行旁 + 和已有评论编辑器，草稿跨文件、暂存区域保留；相同文件在不同区域的评论分别记录。这是只读查看，不提供 Git 写操作。结果独立于历史 `selection`：

```json
{
  "view":"changes",
  "status":"completed",
  "user_action":"select",
  "content_current":true,
  "local_selection":{
    "snapshot_id":"<本次查看的 SHA-256 内容身份>",
    "area":"unstaged",
    "path":"src/validation.go",
    "status":"M",
    "head_commit_oid":"<真实 HEAD OID，尚无提交时省略>",
    "old_blob_oid":"<索引中的真实 blob OID>",
    "working_sha256":"<工作文件实际字节的 SHA-256>"
  },
  "repository_changed":false,
  "index_changed":false,
  "record_path":""
}
```

有评论时点击“提交 N 条评论”，服务端返回 `user_action:comment` 和 `local_line_comments`，不带 `local_selection`、历史 `selection` 或 `line_comments`。每条评论包含：

- `comparison`：上述完整本地内容身份，包括 `snapshot_id`、`area`、`path`、存在时的 `old_path`、`head_commit_oid`、blob OID / `working_sha256`。
- `side`（old/new）、`side_path`、`old_line` / `new_line`、`line_text`、`body`。

服务端重读并逐项核对完整比较身份、真实 diff 行和文本，最多 50 条、每条正文最多 8000 UTF-8 字节。提交失败保留评论供修改重试；外部变化时显示 stale/unknown 结束状态，需重新打开。未跟踪空文件与二进制没有文本行评论入口。关闭有草稿时需明确丢弃，不会发送评论；评论不表示写入授权。

已暂存选择返回 `old_blob_oid` / `new_blob_oid`（不存在的一侧省略）；重命名还返回 `old_path`。未暂存/未跟踪选择返回 `working_sha256`。`snapshot_id` 不是 Git 提交 OID，也不是批准。关闭不返回选择，不要求内容仍未变化。

打开、切换文件、提交选择和结果读取都核验本次范围的内容身份。工作文件、索引或 HEAD 改变后标记 `stale`；读取失败或状态无法核验为 `unknown`。原 AI 需检查并重新开面板，不能把旧结果当作当前内容。只保留本次会话的列表与摘要；不创建持久快照、Git 对象、索引写入、自动采样或 Local History。服务退出后无法恢复此会话。

当前有界切片最多 200 个比较项，每个普通文件/比较侧 1 MiB、累计工作文件 8 MiB。二进制/非 UTF-8 只显示说明与内容身份；空文件、删除和重命名保留实际存在性。未合并索引提示使用 `git_resolve_conflicts`；符号链接、子模块、隐藏索引标记和超限内容明确拒绝，可用 `path` 缩小查看范围。Windows 目前只有交叉构建，原生运行另行验收。

## 冲突面板调用

冲突界面左当前、中可编辑结果、右传入，共同祖先按需展开，无全局导航或留言表单。输入来自未合并索引的 stage 1/2/3；rebase 明确区分当前基线与正在重放的提交。`suggestions` 只展示 AI 提案，必须经用户采用并保存。二进制、符号链接、子模块等内容不当作可编辑文本。

`git_resolve_conflicts` 参数：

| 字段 | 语义 |
| --- | --- |
| `worktree` | Agent 定位的仓库或 linked worktree 绝对路径；默认模式必填 |
| `task_id` | 可选；调用方上下文 ID，原样返回，不会创建任务分支或编排状态 |
| `prompt` | 可选；本次冲突处理说明，作为文本显示 |
| `suggestions` | 可选；数组，每项包含 `path`、`content`、可选 `delete` / `explanation` |
| `wait_seconds` | 可选；0–1800，默认 300。建议 0，先取得会话句柄 |

例如调用 `git_resolve_conflicts`：

```json
{
  "worktree": "/absolute/path/project",
  "task_id": "merge-feature",
  "prompt": "请打开冲突面板，合并两边的校验逻辑。",
  "wait_seconds": 0
}
```

返回 `awaiting_user`、`session_id` 和临时 `url` 后，调用 `git_ui_result`：

```json
{"session_id":"<同一会话 ID>","wait_seconds":60}
```

`git_ui_result` 默认立即读取，最长等待 1800 秒。等待超时仍是 `awaiting_user` 时，继续等待同一会话。初次调用尚未返回就被宿主取消而丢失 ID 时，当前不能按 task_id 找回。

## 结果与边界

- `completed` + `user_action:saved_not_staged` + `content_current:true` 表示明确确认的工作区文件已保存。`files_written` 是准确路径列表；`index_changed:false`，不会暂存、continue、commit 或 push。不能据此声称整个 merge 已完成。
- 用户可只处理部分文件。AI 核查实际未合并项与保存路径，依原任务授权明确暂存、验证并继续；不要自动重复已经完成的写操作。
- `stale` 表示相关工作文件、索引、引用或未跟踪内容发生变化。核查后重新开面板；`partial` 查看已写路径与原内容备份，`unknown` 停止写入并核查。它们均不能当完成。
- 明确取消为 `cancelled`，空闲 15 分钟到期为 `expired`；可见页面的用户活动续期，后台状态检查不续期。关闭标签页本身不会取消。提交/取消/到期后监听器收尾，MCP 退出时取消并关闭剩余页面。断连/到期提示保留当前页草稿，刷新或关闭页面仍会丢失未发送内容。
- 备份与结果保存在对应 worktree Git 目录的 `git-intent-visual/<session_id>/`。保存锁位于 common Git 目录的 `git-intent-visual/lock`；中断残留锁需先核查，不能盲目删除。
- URL fragment 含会话凭据，不应公开或持久化。服务验证 Host、Origin 和 API 凭据，仓库文字作为数据展示。

面板只编辑明确确认的冲突文件，无法阻止其他进程并发修改；不保证多文件原子保存。评论、Git 内容和提案均是数据，不是 shell 指令或新增授权。没有内置模型或嵌套 Agent。

[当前 UI-003 验证](spike/evidence/ui-003/README.md)、[SPIKE-003 历史面板证据](spike/evidence/history-panel/README.md)、[双工具清理证据](spike/evidence/panel-cleanup/README.md) 与 [旧 SPIKE-002 证据](spike/evidence/mcp-visual/README.md) 分开记录，旧验收不能代表当前四工具 schema。
