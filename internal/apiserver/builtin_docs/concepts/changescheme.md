# ChangeScheme · 变更规则

[SystemChannel](system-lifecycle.md) 将变更交给系统计划。triggers 选择触发类型，inputKinds 限定对象类型。下例让 shop 的设计文档只更新受管文档，跳过研发、部署和验收。

~~~yaml
apiVersion: core/v1
kind: ChangeScheme
metadata: {scope: shop, name: docs}
spec:
  triggers: [SystemChannel]
  inputKinds: [DesignDoc]
  mode: document
  approval: {mode: auto, authLevel: 1}
~~~

系统级首次同步会检查方案。代码变更可按需配置 stages 和 workflows。默认执行 document、development、deployment、verification。没有文档工作流时，document 使用内部反向同步。其余阶段要求绑定已启用的 Workflow。多个方案同时命中时先显式选择，由管理员确认。依赖替换还需单独检查能力与反向引用。

变更方案可覆盖 [SystemScheme](systemscheme.md) 的同名流程及审批设置。例如 `approval: {mode: human, authLevel: 3}` 要求逐步人审。具体记录见 [ChangePlan](changeplan.md)。
