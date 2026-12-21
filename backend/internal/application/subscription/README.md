# Subscription

负责订阅分配、续期、扣减、配额窗口、缓存失效、批量操作和维护队列。时间规则与订阅值对象在 domain，存储契约在 ports。

`BillingCacheInvalidator` 仅暴露订阅失效与订阅缓存广播。兑换中的订阅扣减归回 `ReduceOrCancelSubscription`，保留行锁、到期计算、状态/备注写入和缓存失效顺序。支付通过 `FindSubscriptionByUserAndGroup` 与 `AssignOrExtendSubscriptionWithCachePolicy` 继续使用原事务上下文。

默认构造器保持原来的系统时钟；`NewSubscriptionServiceWithClock` 为确定性时钟提供明确入口。测试不再修改其他包中的服务私有字段。独立测试套件保留原 service 测试的 UTC 初始化。

`ProviderSet` 提供主服务和到期 worker。`subscription_expiry_service.go` 保留原锁、提醒和 SMTP 判定，通知通过 `SubscriptionExpiryNotifier` 接入同一邮件服务。

验证：`go test -race -tags=unit ./internal/application/subscription/...`。

`ProgressForSubscription` 消费已按用户筛选和窗口归一化的订阅快照。预加载的分组可直接用于进度和译名，单条详情仍通过用户归属查询。窗口重置和账务写入保持独立。
