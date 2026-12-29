# Channel and composite routing

拥有渠道管理、定价与模型映射缓存、可见渠道/模型广场投影，以及 composite 模型路由解析。仓储与失效总线归 ports，渠道、价格和路由值归 domain。

`channel_pricing_catalog.go` 为渠道定价草稿生成只读候选。按关联分组读取持久化调度配置，合并账号映射、目录快照和组合路由，按计费基准去重。当前渠道的价格限制不参与发现，以便补齐未定价的模型。

缓存发布代次、singleflight、跨实例失效及 Stop 由 ChannelService 私有持有。全局价格回落和人民币展示通过消费方接口注入。GetGroupByIDLite 读取同一权威分组仓储，供媒体计费补全使用。

渠道保存及缓存重建时由 catalog 校验视频规则。`channel_video_rules.go` 与定价共用渠道快照和失效机制，读取时按绑定分组定位活跃渠道。旧版客户端省略 `video_model_rules` 时保留原值，显式传空对象时清空。

ProviderSet 保留原构造和订阅时机。独立测试可检查包内缓存；网关与计费组合测试通过仓储输入和真实缓存装填路径验证，不访问运行中缓存字段。

组合账号归属使用 domain 的统一声明强度；精确声明优先，只有没有精确声明时才使用通配账号。`composite_pool_context.go` 保存原始候选与每次尝试的拒绝平台，`composite_pool_scheduling.go` 对齐选号、粘性与重查的能力判定。显式路由、已解析平台和 pool 的 context 生命周期见[组合分组](../../../../docs/COMPOSITE_GROUPS.md)。

验证：在 backend 执行 `go test -race -tags=unit ./internal/application/routing/...`。

`channel_model_listing.go` 提供同一份渠道与组合路由快照上的目录判断。网关按请求准备账号声明并过滤最终目录，实际调用仍执行调度和计费检查。

`channel_plaza_media.go` 从可调度账号、渠道及分组配置生成模型广场的视频条目。账号映射目标和上游目录仅在构建时使用。分组授权由 HTTP 层按请求裁剪，视频能力随分组内的具体条目返回。
