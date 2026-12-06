# errorpolicy

错误透传规则加载、缓存与请求内匹配。只读 matcher 契约位于 ports，规则实体位于 domain/model；上下文键使用共享领域常量。

`wire.go` 导出独立 ProviderSet；不反向依赖兼容门面。
