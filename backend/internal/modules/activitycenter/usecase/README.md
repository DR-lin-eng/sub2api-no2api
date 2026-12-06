# Activity Center Use Cases

拥有活动奖励发放、提交后缓存失效和兑换余额膨胀的应用层接入。`activity_center_rewards.go` 保留原金额校验、订阅延长、事务内发放与提交后副作用顺序；领域和参与事务由父模块及 repository 继续拥有。

订阅、计费缓存、兑换 resolver 注册和活动开关通过本包的消费接口接入原实例。`wire.go` 提供 ProviderSet，旧入口由 `application/service` 别名兼容。

从 `backend/` 执行 `go test -race -tags=unit ./internal/modules/activitycenter/...`；事务、并发和幂等结果还需运行 repository 的活动中心集成测试。
