# Capability · 能力

Capability 是 Core 的原生概念，描述调用方需要的契约。Provider 说明由谁履行契约，SystemScheme 记录某个系统如何绑定它。更换实现前，要先核对版本、协议和操作是否匹配。

```yaml
apiVersion: core/v1
kind: Capability
metadata: {scope: global, name: log-query}
spec:
  protocol: http
  version: v1
  operations: [query, aggregate]
```

在对应 Provider 的 `spec.capabilityRefs` 中添加 `Capability/global/log-query`。仅注册同名能力不能证明 ELK 查询语义与 ClickHouse 兼容，还需验证索引字段、时间范围、聚合和数据完整性。凭据由秘密库管理。

在「系统 → 概念与依赖」中选择注册概念查看字段和关系，切换到「系统与方案」可按类型查找实际引用方。
