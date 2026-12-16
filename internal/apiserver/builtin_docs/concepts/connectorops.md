# ConnectorOps

ConnectorOps 描述外部工具能力的调用入口。使用方根据对象和操作名调用工具，ConnectorScheme 声明对应操作的字段和数据约定。Provider 提供外部访问所需的配置与凭据引用。

在 Workflow 中，ConnectorOps 调用和 NodeExecuteOps 节点执行各有自己的绑定。定位一次调用时，从 Run 中的实际节点配置进入相应对象，再查它声明的操作、参数和来源。

## 会话启动时导入能力

[Agent 的 startup](#/designdoc/cored-builtin/concepts%2Fagent.md) 将运行入口和附加能力分开声明。Interface 导入 invocation 和 ops，CLI ConnectorOps 导入操作名及 cli 调用方式。只把引用、通道和可用操作交给执行器，凭据与私有配置由 Provider 单独解析。启动契约对 Codex、DSH 和其他已接入的 CLI 适配器一致。

连接器请求携带 prompt、模型和可选的 startup 能力清单。会话完成需要 sessionId 和 completed 状态。业务产物从回答的 JSON 字段提取。导入操作清单不自动执行命令，也不会创建一个充当实现的空接口。
