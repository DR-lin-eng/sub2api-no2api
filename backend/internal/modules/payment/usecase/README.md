# Payment use cases

订单创建、状态迁移、Webhook 确认、履约、退款、恢复与到期清理的应用用例。支付金额规则和 provider 适配继续使用父模块及 `provider/`。

`ProviderSet` 装配配置、订单用例和到期 worker。兑换、订阅、返利和通知通过本包定义的消费方接口注入，仓储与锁使用 ports。未配置返利时仍保留原来退款冲正的空操作语义。

支付状态、审计、履约租约和退款事务的顺序保持在原实现中，单元套件可在本目录独立运行。

`payment_late_success_recovery_enabled` 默认关闭，保留原 30 分钟报价恢复窗口；全部支付 worker 升级后可显式接受经过原验签、商户与金额核对的超期成功支付。到期查询失败最多保留 pending 一小时，避免长期占用；迟到收款计入收款日。启用和回退边界见[本次同步审查](../../../../../docs/reviews/upstream-sync-20261207/README.md)。
