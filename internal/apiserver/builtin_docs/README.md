# cored 内置文档

这些文档随 cored 二进制发布。新实例无需连接设计仓即可打开，文档库统一标记为只读。

- [概念目录](#/designdoc/cored-builtin/concepts%2FREADME.md)涵盖对象、运行、事件、执行、Agent 和规则。
- [默认 Scheme](#/designdoc/cored-builtin/configuration%2Fdefault-scheme.md)展示本构建实际内置的完整 YAML。
- [内置 Workflow](#/designdoc?q=workflows%2F)介绍标准版发出的各条工作流及其使用条件。

实例可在自己的设计仓维护业务文档，在对象上填写 `spec.designRef`。同一 Workflow 在各个 scope 的说明可分别放在 `workflow-design/<scope>/<name>.md`。
