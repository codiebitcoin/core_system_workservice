# SystemScheme · 系统运行方案

在系统的 ServiceDesc 中设置 `spec.schemeRef` 选择运行方案。依赖关系从已提交的声明反向索引，含直接和间接引用。停用的依赖不参与迁移。多个运行方案存在不同的工作流绑定时需选择具体方案。

```yaml
apiVersion: core/v1
kind: SystemScheme
metadata: {scope: shop, name: production}
spec:
  approval: {mode: auto, authLevel: 1}
  dependencies:
    - capabilityRef: Capability/global/log-query
      providerRef: Provider/global/elk
      level: must
      protocol: http
      version: v1
      operations: [query]
  workflows:
    development: Workflow/shop/develop
    deployment: Workflow/shop/deploy
    verification: Workflow/shop/verify
```

工作流引用须对应已登记且启用的工作流。未绑定的执行阶段会等待配置。可在 `spec.evidence` 中登记目标版本 `desired`、代码提交 `commit` 和部署提交 `deployed`。同步根据这三项描述差异，缺失时保持待验证。提交相同仍需要运行验收。
