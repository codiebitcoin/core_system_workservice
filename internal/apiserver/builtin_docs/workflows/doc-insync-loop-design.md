# doc-insync-loop

这是内置的文档消化与同步开发工作流（发行面 `builtin-optional`，出厂默认 `enabled: false`），监听设计文档入库事件（`DocApplied`）并在需要代码跟进时切入开发闭环。

## 相位与职责

- `Idle → doc-apply → dev-flow → report-archive`
- 接收 `DocApplied` 入口事件后核对文档变更与实现偏差，确认需要代码同步时转交开发流程。
- 归档同步结果并回写状态；出厂默认关闭，由安装方在 Scheme 中显式启用。
