# NodeExecuteOps

NodeExecuteOps 声明可供 Workflow 节点调用的执行操作。对象中的 `spec.ops` 列出可执行的操作名，`spec.implementation` 指向实现，节点在自己的 Workflow 声明中选择对象和操作。

执行入口的文档应描述接受的输入、各输出及其来源。比如 Inspect 可以分别输出原始 Event 引用、当前观测和执行计划，让使用者在 Run 中区分触发事实、执行时的状态和拟采取的动作。
