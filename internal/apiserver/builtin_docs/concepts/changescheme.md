# ChangeScheme · 变更规则

cored 根据事件和作用域解释规则，在自身的生命周期引擎内记录 ChangePlan。一个事件同时匹配多条规则时，需要显式选定规则。以下方案只更新文档。

```yaml
apiVersion: core/v1
kind: ChangeScheme
metadata: {scope: shop, name: docs}
spec:
  triggers: [SystemChanged, ProviderUpdated, ProviderUnavailable, ProviderDependencyChanged, ProviderReplaceRequested]
  mode: document
```

需推进代码时，可移除文档模式并指定有序的 `stages`。默认顺序为 document、development、deployment、verification。规则中的 `workflows` 可覆盖运行方案的同名阶段。没有工作流绑定时，文档阶段使用反向同步。其他阶段必须绑定启用的 Workflow，变更记录保留运行编号与核对结果。

Provider 事件包含创建、更新、失效、恢复、废弃、依赖变化、请求替换、请求删除与已删除。系统文件提交也会触发系统变更。草稿、无差异写入、计划预演和同步生成的受管页面不会递归创建文件变更。
