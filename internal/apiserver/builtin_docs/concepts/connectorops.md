# ConnectorOps

ConnectorOps 描述外部工具能力的调用入口。使用方根据对象和操作名调用工具，ConnectorScheme 声明对应操作的字段和数据约定。Provider 提供外部访问所需的配置与凭据引用。

在 Workflow 中，ConnectorOps 调用和 NodeExecuteOps 节点执行各有自己的绑定。定位一次调用时，从 Run 中的实际节点配置进入相应对象，再查它声明的操作、参数和来源。
