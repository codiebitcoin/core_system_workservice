# Rule规则 · 可导入规则

[规则设计](#/agent-design?tab=rule) 使用对象 `RuleScheme`（`spec.type: rule`，旧对象省略 `type` 同样兼容；人话标题「Rule规则」），把多份说明和机器可检查的约束保存为一个版本化对象。只需要解释背景时，在工作方案的 refRules 直接引用文档。需要复用限制时，通过 imports 导入规则方案，两者可以同时使用。

```yaml
apiVersion: core/v1
kind: RuleScheme
metadata: {scope: cored, name: review}
spec:
  type: rule
  refRules: [DesignDoc/cored-builtin/concepts/rule.md]
  includeDocumentDiffs: true
  documentDiffRefs: [DesignDoc/design/planning.md]
  requiredInputs: [trigger]
  requiredOutputs: [result, findings]
  deniedTools: [publish]
```

1. 解析 Workflow、节点及 WorkScheme 的 imports。拒绝不存在、越域或类型错误的引用。相同方案只加载一次。
2. 将规则文档并入工作引用。规则的输入和输出要求取并集。任意规则禁止的工具都不能作为工作所需工具，启动导入中的同名操作也会移除。声明限制不能授予系统权限。
3. 分发前检查 trigger 等输入是否实际存在，缺失时不调用模型。返回后检查指定产物。result 表示连接器会话回执，其他字段来自最后一条结构化回答。
4. Chat 可以导入仅含规则文档或工具限制的方案。包含 Worker 输入输出约束的规则不能用于 Chat。

工具筛选作用于交给适配器的能力清单。独立 CLI 的系统权限仍由运行环境、角色和连接器控制。

Workflow Agent 默认收到 WorkScheme.refDocs 所列 DesignDoc 和 Doc 的逐行变更。比较同一路径或对象的上一版和本次读取的版本，连接器请求的 work.documentDiffs 包含前后版本、状态和 unified diff。需要单独附上其他文档的差异时，将引用加入 documentDiffRefs。多个方案的清单合并去重，显式指定的差异优先分配篇幅。新文档与空文档比较。历史缺失标记 unavailable。差异正文按文档及任务限额截断，truncated 表示差异正文仅部分提供。refDocs 原文仍在同包 references 内，额外引用可按标注的文档版本回查。导入的任一 RuleScheme 设置 includeDocumentDiffs 为 false 即关闭历史差异。
