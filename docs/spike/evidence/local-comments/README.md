# 本地逐行评论：AC-26 / FL-022

2026-12-12。根据用户反馈，为本地未提交改动增加逐行评论，复用历史页面与编辑器。已暂存、未暂存与未跟踪文本各自绑定真实本地比较身份，通过 `local_line_comments` 返回原 AI；不使用历史 `line_comments`，不伪造提交 OID，不写文件、索引、refs 或结果元数据。决策补充见 [ADR-0011](../../../adr/0011-uncommitted-changes.md)。

本轮未知项：本地行能否在服务端重新核对；同路径/行号的不同暂存区域能否分别保留；失败后草稿能否修改重试；外部变化在提交与结果读取时能否拒绝旧内容。复用现有 Git diff/内容读取接口，没有新增 Git 接口或上游依赖版本；既有探针见 [本地改动证据](../local-changes/README.md)。

旧版本缺少评论入口，新增浏览器断言在未修改二进制上失败：`local text comparisons must support line comments`；原二进制 SHA-256 为 `441e8d3f69814fc124e42b371cac92410a27e9c61e44a27ce83942cb89536dfd`。[失败记录](red.json) 记录该最小反馈信号。

还修复提交错误后的编辑状态：提交前将活动草稿转成可重新编辑的已保存评论，避免失败后 DOM 输入框仍引用已清空的 editorDraft。浏览器用超长正文故障注入触发真实服务端拒绝，随后修改并成功提交。

macOS 合成验证通过：全量 race、vet、构建与 11 项历史/本地浏览器检查、1 项冲突检查均退出 0。Windows 交叉构建单列记录，不作为原生运行证据。

- [全量 race 测试](test.json) / [输出](test.txt)。新增 [Go 回归](../../../../cmd/git-intent/local_comments_test.go) 覆盖 HTTP 失败后重试、完整身份/实际文本、区域/路径/侧、重复/数量/正文限制、历史与本地隔离、Git 元数据不变，以及提交前工作文件/索引/HEAD 改变和结果读取 stale/unknown。
- [vet](vet.json)、[macOS 构建](build.json)、[Windows 交叉构建](windows-build.json)。
- [历史、本地与评论浏览器回归](browser.json) / [实际 stdio MCP 记录](history/browser-demo.json)：保留历史分页、重命名、Git -L、差异导航与选择回传；新增已暂存/未暂存同一文件同一行、旧侧/新侧/未跟踪、跨文件草稿与编辑、拒绝后重试、明确丢弃和过期评论提交。核对 task/session、摘要、实际文本及原始 index SHA-256 不变。
- [冲突回归](conflict-browser.json) / [结果](conflicts/browser-demo.json) 保留现有三栏保存行为。

运行平台、工具版本、起始 Git OID、源码与二进制散列见 [manifest.json](manifest.json)。所有点击与评论均为临时 fixture 上的合成操作。没有真实用户/AI 客户端人工验收或性能测量；Windows 只交叉构建，不代表原生运行。

已检查评论截图：[桌面](history/screenshots/local-comments-desktop.png)、[390px 窄屏](history/screenshots/local-comments-mobile.png)。
