# Workflow

Workflow 声明触发条件、阶段、节点与状态转换。节点可以调用执行器、Agent 或子流程。分支由节点结果与 Workflow 的转换规则决定。审批条件在流程声明中配置，Run 记录审批决定及其来源。

Workflow 是定义，Run 是一次执行。排查 Run 时，先看触发事件和分支决定，再查看节点输入、输出、会话和验证证据。配置层可在 Workflow 对象编辑器查看或更新。

工作流可以通过 `spec.designRef` 关联自己的设计文档。现有工作流也可以通过 `workflow-design/<scope>/<name>.md` 关联说明。在[内置方案与版本](#/builtins)可以分别修改工作流和说明，查看变更并还原。

## Agent 节点双引用

节点保留流程编排、输入传递、agentRef 和 agentWorkRef。执行配置见 [Agent](#/designdoc/cored-builtin/concepts%2Fagent.md)，工作定义和两个流程复用一份工作的示例见 [WorkScheme](#/designdoc/cored-builtin/concepts%2Fworkscheme.md)。流程级 imports 会传给支持方案的 Agent 节点。可在流程、工作定义或节点上导入 [MemoryScheme](#/designdoc/cored-builtin/concepts%2Fmemoryscheme.md) 与 [RuleScheme](#/designdoc/cored-builtin/concepts%2Frulescheme.md)。

在 Workflow 管理的详情页展开「执行方案与工作方案」。在 Workflow 导入记忆方案，在节点选择 Agent、工作方案和附加规则。原有节点迁移前须先将提示词、业务资料、工具、产物和执行配置分别保存至对应的工作方案及 Agent。核实新方案后勾选迁移并预检，检查差异再提交。
