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

## 按交付单元派发

新建同步计划会固定各阶段绑定的工作流、引用版本和文档摘要。在选中的 SystemScheme 的 `spec.delivery` 声明单元和验收项。多个单元可以使用同一仓库标识。仓库名须为固定的小写逻辑名，写入范围是仓库相对目录或文件，`.` 表示整个仓库。示例中身份认证和订单使用不同的验收归属。

```yaml
delivery:
  units:
    - name: identity
      repo: shop/platform
      writePaths: [internal/identity/]
      acceptanceRefs: [AUTH-01]
    - name: orders
      repo: shop/platform
      writePaths: [internal/orders/]
      acceptanceRefs: [ORDER-01]
  acceptance:
    AUTH-01:
      owner: identity
      level: contract
      evidence: [session-roundtrip]
    ORDER-01:
      owner: orders
      level: integration
      evidence: [settlement-observed]
      participants: [orders, ledger]
```

`level` 支持 `unit`、`contract`、`integration`。每个验收项只有一个 owner。联调另列参与方。每方需要独立回执、内容摘要和同一事务关联号。

发起同步前可以在「系统操作与变更预览」核对目录、验收项、操作、方案版本和输入摘要。确认后，开发、部署、复验分别获得本单元的范围。运行中的变更列在当前计划的待处理差异中，后续计划按新版本执行。同一仓库的占用持续到该单元完成复验；冲突的计划显示正在等待的持有方。旧计划可按自己的历史版本回读。

执行器接入与复验格式见[交付执行器](delivery-worker.md)。
