# errorpolicy

错误透传规则加载、缓存与请求内匹配。只读 matcher 契约位于 ports，规则实体位于 domain/model；上下文键使用共享领域常量。

`wire.go` 导出独立 ProviderSet；不反向依赖兼容门面。

预留关键词 `composite_no_available_accounts` 仅匹配组合分组的本地选号失败。缓存加载时预先标记，普通上游错误不会使用此类规则。详见[组合分组](../../../../docs/COMPOSITE_GROUPS.md#account-selection-errors)。
