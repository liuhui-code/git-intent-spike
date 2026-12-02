# Agent 接入验证 / AC-11

> 2026-12-02 清理更新：旧 CLI/Agent 入口和 demo/agent.py 已删除。本目录记录历史版本，下面命令不再适用于当前源码；历史实现可从 [SPIKE-001 提交](https://github.com/liuhui-code/git-intent-spike/tree/107786a427fa2f2f86ca540b7be39cd84ae8bc7b) 查看。当前入口见 [MCP 接入](../../../MCP_INTEGRATION.md)。


**结果：AC-11 pass（macOS 参数/JSON 契约）。** 完整 Go 测试含 8 项 Agent 接口测试通过，最终构建及真实正常/冲突两条接入演示通过。

本轮只补参数调用与 JSON 适配层，回答三个问题：非零退出能否保留结构化状态；Agent 能否定位冲突路径及当前候选；未知/锁定/内容过期能否阻止旧验证被误报为通过。

实现入口：`git-intent agent [-C REPO] [-timeout DURATION] ACTION [ARG...]`。原有动作执行一次，接入层不调模型、不重复执行写操作；后续只做最多 5 秒的只读观察。接口说明见 [AGENT_INTEGRATION](../../../AGENT_INTEGRATION.md)。

证据：

- [go-test.json](go-test.json) / [go-test.txt](go-test.txt)：完整 Go 测试（包括原有回归），真实命令、UTC 时间和退出码；Agent 测试覆盖 JSON 唯一性、参数错误、无任务/脏起点、损坏记录、真实 Git 索引冲突、当前验证标志、未知/锁、超时、参数原样传递及反馈不充当批准。
- [build.json](build.json)：最终二进制构建命令及退出码。
- [demo.json](demo.json)：真实二进制的正常/冲突两项参数调用流程；保存 cwd/argv/退出码/完整响应/时间及二进制 SHA256。文件修改由 fixture 脚本执行，不算真实模型推理验收。
- [manifest.json](manifest.json)：本轮源文件与构建产物 SHA256、工具版本及环境。根目录上一轮 manifest 保留历史版本，不覆盖。

运行：

```sh
go test ./...
go build -o bin/git-intent ./cmd/git-intent
python3 demo/agent.py --cli bin/git-intent --evidence /tmp/git-intent-agent.json
```

Git Town 仍需向系统用户配置目录写自己的状态；本轮仅使用随机路径下的本地 bare remote 和自有 fixture。没有复制业务仓库或配置外部模型。没有自动 push、stash/reset/clean，没有新前端或常驻服务。Crit 人工批准绑定、原生 Windows 和完整子进程树中断继续保持未验证。
