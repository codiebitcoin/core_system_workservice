# DocApply · 一次写入的只读凭据

系统变更统一使用 SystemChannel。文档写入的 ref 形如 `DocApply/global/evt-SystemChannel-…`。事件的 involved 保存原始对象，例如 `DesignDoc/team/systems/shop/docs/checkout.md`。作用域用于访问控制，系统归属由文档路径或对象声明决定。

DocApply 直接从同一条事件归档读取，包含目标、动作、版本键与时间。它不保存第二份正文。可从事件详情打开 ref，或者访问 `GET /v1/objects/DocApply/{scope}/{eventId}`。要看正文历史，请打开原对象的版本记录。

[系统状态](system-lifecycle.md)决定是否生成 [变更计划](changeplan.md)。事件已归档只能证明写入发生。判断是否执行、谁批准、是否验证通过，请查看对应计划和运行记录。未登记系统的设计文档可以单独评审。
