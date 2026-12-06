# Channel and composite routing

拥有渠道管理、定价与模型映射缓存、可见渠道/模型广场投影，以及 composite 模型路由解析。仓储与失效总线归 ports，渠道、价格和路由值归 domain。

缓存发布代次、singleflight、跨实例失效及 Stop 由 ChannelService 私有持有。全局价格回落和人民币展示通过消费方接口注入。GetGroupByIDLite 读取同一权威分组仓储，供媒体计费补全使用。

ProviderSet 保留原构造和订阅时机。独立测试可检查包内缓存；网关与计费组合测试通过仓储输入和真实缓存装填路径验证，不访问运行中缓存字段。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/routing/...`。
