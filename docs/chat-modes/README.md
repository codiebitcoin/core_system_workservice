# ChatMode 配置

每个 ChatMode 对象声明一个自己的 `designRef`。对象写入时校验文档可读性与唯一性。每个模式可追加规则和参考资料。用户可在会话的「模式设计」里查看当前作用域生效的字段和设计正文。

```yaml
apiVersion: core/v1
kind: ChatMode
metadata:
  name: chat-mode-doc-edit
  scope: global
spec:
  mode: doc-edit
  enable: true
  route: prompt
  capabilities:
    doc-edit: true
  designRef: DesignDoc/cored-builtin/chat-modes/doc-edit.md
  refRules:
    - DesignDoc/cored-builtin/concepts/rule.md
  refDocs:
    - DesignDoc/cored-builtin/concepts/workflow.md
  tools: [document.edit, workflow-authoring, context.find]
  workflows: []
  prompt: 先读目标正文与规则。保留用户未要求修改的定义，确认预览后保存。
```

`designRef` 指向一个已登记的设计文档。`refRules` 接受 `Rule/<scope>/<name>` 或设计文档引用，`refDocs` 接受 `Doc/<scope>/<name>` 或设计文档引用。模式处理会加载引用的正文和版本。

`tools` 填宿主已接线的工具。`context.find` 提供资料查询，`document.edit` 提供对象编辑入口，`workflow-authoring` 提供工作流草稿与预检，`task.submit` 对接任务事件，`credential.input` 对接运行中的凭据输入。相应操作同时遵循能力和主体权限。

`workflows` 使用 `Workflow/<scope>/<name>` 全路径。工作流创建用此列表检查可引用的子流程，任务提交通道使用其中的 `Workflow/global/default-task`。任务入口还要求 Scheme 已登记 `ChatTaskSubmitted` 并关联对应执行定义。旧对象缺少字段时继承上层或内置默认值。可用 `tools: []` 或 `workflows: []` 清除继承的列表。
