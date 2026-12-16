# Scheme

Scheme 定义 cored 识别的对象类型、字段和事件，以及运行时默认策略。对象 YAML 通过 `apiVersion`、`kind`、`metadata` 和 `spec` 对应到 Scheme 中的定义。Workflow 的节点配置和对象编辑器里的字段模板都可以沿着这一关系查看。

[出厂 Scheme 快照](#/designdoc/cored-builtin/configuration%2Fdefault-scheme.md)是构建时内置的完整声明。[实例 Scheme](#/obj/Scheme/builtin/default)展示当前实例中的对象声明。排查行为时，以当前实例配置和单次 Run 留下的执行快照为准。
