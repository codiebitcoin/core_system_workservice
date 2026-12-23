# DNS 维护授权

根 Scheme 的 `spec.runtime.maintenanceRules.dns` 控制 DNS 写入。将 `mode` 设为 `user-only` 可关闭自动写入。使用 `scoped-edit` 时，只有具名作用域中的指定工作流可通过绑定的 CLI 连接器执行 `upsert-dns-record`。工作流和连接器声明相同的 Provider。记录名精确匹配，星号代表 DNS 通配记录本身。请求包含 `name`、`type: A`、`content` 和 `proxied: false` 四项。

```yaml
maintenanceRules:
  dns:
    mode: scoped-edit
    scopes:
      test-site:
        mode: scoped-edit
        workflow: publish-test
        connector: dns-cli
        provider: test-zone
        record: "*.dev.example.com"
        addressFrom: provider.config.address
```

移除某个作用域的授权，或将该作用域的 mode 改为 `user-only`，会在下一次操作前生效。其他作用域、删除记录、代理模式和目标地址变更均保留人工处理。记录地址从已登记 Provider 的 `spec.config.address` 读取。凭据通过连接器的 Secret 引用提供。
