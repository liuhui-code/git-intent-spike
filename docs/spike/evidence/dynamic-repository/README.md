# 按调用指定仓库：AC-23 / FL-019

2026-12-03，macOS x86_64 可丢弃 fixture 与真实 stdio/HTTP 验证通过。Windows x64 只交叉构建，没有原生运行证据。设计见 [ADR-0010](../../../adr/0010-agent-resolved-repository.md)。本轮只调整仓库定位与会话关联，Git 与 MCP SDK 接口沿用既有实现，没有新增依赖。

[环境、依赖版本、源码和二进制散列](manifest.json) 标识本轮实际运行内容；base HEAD 仅是未提交修改的起点，不是实现版本。Go 1.27.4、Git 2.43.0、MCP Go SDK v1.9.0。

运行命令、时间、平台和退出码：

- [全量 race 测试命令](test.json) / [原始输出](test.txt)：`go test -race ./... -count=1 -v`，退出 0。
- [静态检查](vet.json)：`go vet ./...`，退出 0。
- [macOS 构建](build.json)：`go build -o bin/git-intent ./cmd/git-intent`，退出 0。
- [Windows 交叉构建](windows-build.json)：`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o bin/git-intent-windows-amd64.exe ./cmd/git-intent`，退出 0。

关键断言由 [仓库隔离 fixture 测试](../../../../cmd/git-intent/repository_scope_test.go) 和 [真实 stdio 测试](../../../../cmd/git-intent/mcp_test.go) 提供，测试输出包含必要 fixture Git OID：

- `TestMCPRealStdioHandshake`：从非 Git 临时目录启动，不传 `-C`，完成握手与三工具发现；同一进程按调用打开两个独立仓库的历史，以及明确目标仓库的冲突面板。
- `TestDynamicRepositoryRequiresExplicitPath`：历史与冲突入口均拒绝缺失路径、相对路径、非 Git 目录及不存在目录，不建立会话。
- `TestDynamicHistorySessionsKeepTheirRepository`：同一 manager 同时打开 A、B 与 linked worktree 后，通过各自真实 HTTP browse 继续读取内容，确认没有串库；结果保留各自路径与 OID；文件、索引、refs 与 Git 元数据保持不变。
- `TestDynamicConflictSaveUsesSessionRepositoryAndLock`：A 的保存锁拒绝 A 的打开与保存；B 保存成功且不改变 A 或 B 索引；释放 A 锁后保存 A，不改变 B。各自文件内容、结果复核与记录路径保持独立。
- 既有 `TestVisualScopeAndListenerLifecycle` 继续证明显式旧 `-C` 范围拒绝外部仓库，并覆盖监听器收尾。其他版本失效、冲突保存保护、评论、分页及生命周期回归一并通过。

默认接入与浏览器演示脚本已改为无 `-C` 启动，继续复用工具的 `worktree` 参数。两个演示脚本通过 Node 语法检查；本轮未执行浏览器自动化，也未修改页面资源。此证据不代表人工 AI 客户端使用、Windows 原生运行或性能验收。
