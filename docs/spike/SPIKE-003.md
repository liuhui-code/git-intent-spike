# SPIKE-003：Windows 优先的临时 Git 历史面板

- 开始：2026-12-02；范围：快速、可丢弃 spike，不扩展为完整 Git 客户端。
- 平台顺序：Windows x64 优先，macOS 次之；当前执行主机为 macOS，原生 Windows 证据必须单独取得。
- 保留当前冲突编辑；新增一条连续链路：MCP 打开 → 提交图 → 提交/父基线 diff → 文件重命名历史 → 选中上下文或关闭返回原 AI。

## 本轮未知项

1. 能否参考 MIT SourceGit 的待连接父轨道思路与文件历史流程，做成无需 Node/.NET 的 Go 单文件 + 本地浏览器面板？源码固定为 `197646fd4e4cdd344bc9baa21aaedfbb4de53865`，保留来源与许可证。
2. 锁定 Git 的 NUL 分隔提交、真实父关系、merge 明确父基线、重命名和中文/空格路径能否可靠读取？先运行可丢弃 fixture 接口探针。
3. 只读会话能否在脏工作区连续导航、返回完整 OID/路径/比较范围，取消/关闭不产生审批或仓库写入？
4. Windows 的 `.exe`、Git for Windows 参数、浏览器打开、中文路径、取消与退出能否原生运行？交叉编译仅证明构建。提供原生 PowerShell 验证入口与 Windows/macOS CI 定义；当前没有 Windows 宿主，不预填通过。

## 取舍

Ungit 整体复用仍保留为候选。本轮快速实现选择参考 SourceGit 的局部思路：Ungit 的完整服务含写路由、默认 fetch/stash、Node 与前端依赖，尚无满足单仓库会话/选择回传的公共契约；本轮不为此维护完整 fork。不是 Ungit 运行失败结论，仅为该时间盒的集成成本判断。

先实现提交/文件历史的可运行切片；局部逻辑以明确行范围试验，跨文件语义追踪仍不承诺。全部 Git 调用用参数数组与明确工作目录，不运行仓库 hooks 或外部 diff/textconv，不自动 fetch/stash/stage/commit。

## 验证与停止条件

记录接口探针、运行环境、命令、退出码、fixture OID、源码与二进制散列。验收沿用 AC-15/16/17，Windows 新路径另记 AC-19；平台和合成/人工证据分开。若完整上游集成或图算法扩张，保持该切片并记录 Adjust，不引入后台、模型或插件平台。

## 结果与决定

**Adjust：继续有界切片，下一步先补原生 Windows 证据。** 已实现 git_open_history，与冲突编辑共用临时会话；提交图、明确父基线/两提交差异、单文件重命名时间线、Git -L 行范围及选择回传取得 macOS 合成 fixture 与真实 stdio/浏览器证据。Go race/vet、macOS 构建和 Windows amd64 交叉构建通过，见 [运行证据](evidence/history-panel/README.md)。

按 Windows 优先提供原生 PowerShell 验证与先 Windows 后 macOS 的 CI 定义，Actions 固定源码提交。本轮没有 Windows 宿主，也未推送或触发远端 CI；Windows 原生、PowerShell 实际执行和默认浏览器自动打开均未计通过。

完整 AC-16 仍未通过：只验证 Git -L 的有界行范围，不证明跨文件重写或语义追踪。当前只显示指定 ref 可达历史，40–200 条；浅仓库/replace refs、冒号/换行路径明确拒绝。文件 follow 参照首父差异，非线性/复制场景有局限。大 patch 可能触发 8 MiB 拒绝；历史结果只在内存，不跨 MCP 进程恢复；关闭页签尽力通知，可靠退出用明确关闭/到期/断连。未测性能、资源、真实 AI 客户端人工可用性或完整写操作。

未继续扩建后台/模型/插件系统，也未把 Ungit 的成本判断写成运行失败。本轮新增依赖仅为固定的浏览器 QA devDependency；运行产物仍只需 Git。

2026-12-16 后续：面板性能/生命周期单独取得 AC-28 macOS 证据，历史大文件导航与固定到期失效分别复现和修复，见 [测量与持续运行](evidence/panel-performance/README.md)。本页早期“未测性能”描述当时结果；不把后续 macOS 证据当作 Windows 原生通过。
