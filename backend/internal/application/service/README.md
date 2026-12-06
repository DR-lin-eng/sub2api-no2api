# Application compatibility facade

`service` 保留现有外部调用的类型别名、构造器转发和跨域组合装配。业务实现、私有运行状态与后台 worker 已由各 owner 拥有。

| 修改目标 | 实际 owner |
| --- | --- |
| 账号生命周期、测试、用量与巡检 | [accounts](../accounts/README.md) |
| 管理端用户、账号、分组和代理 | [admin](../admin/README.md) |
| 媒体工作区、异步图片任务与存储 | [media](../media/README.md) |
| 仪表盘、聚合和历史回填 | [dashboard](../dashboard/README.md) |
| 审计、公告与用户属性 | [auditlog](../auditlog/README.md)、[announcement](../announcement/README.md)、[userattrs](../userattrs/README.md) |
| 客服维护与余额回执 | [supportchat](../supportchat/README.md) |
| CRS 导入与刷新 | [crssync](../crssync/README.md) |
| 模型广场健康快照 | [modelhealth](../modelhealth/README.md) |
| 入口保护设置 | [edgeconfig](../edgeconfig/README.md) |
| 本机数据管理 agent | [datamanagement](../datamanagement/README.md) |
| 请求转发、会话和逐轮结算交接 | [gateway](../gateway/README.md) |
| WS 连接池、租约与读写 | [openaiws](../openaiws/README.md) |
| 账号快照、选择器、并发与限流 | [scheduler](../scheduler/README.md) |
| 价格、余额、预留与可靠扣费 | [billing](../billing/README.md) |
| 登录、API Key、用户与 OAuth | [identity](../identity/README.md) |
| 设置与运行快照 | [settings](../settings/README.md) |
| 平台凭据、额度与刷新 | [upstream](../upstream/README.md) 和 [tokenrefresh](../tokenrefresh/README.md) |
| 出口与身份 | [accounttransport](../accounttransport/README.md) 和 [clientidentity](../clientidentity/README.md) |
| 自定义模型配置和模板 | [catalog](../catalog/README.md) |
| 支付、回调、退款和履约 | [payment/usecase](../../modules/payment/usecase/README.md) |
| 活动奖励和兑换膨胀接入 | [activitycenter/usecase](../../modules/activitycenter/usecase/README.md) |
| 代理管理、到期和健康探测 | [proxy](../proxy/README.md) |
| 分组管理和容量汇总 | [groups](../groups/README.md) |
| 集群心跳、租约和滚动发布 | [cluster](../cluster/README.md) |
| 本机版本检查、下载与安装 | [update](../update/README.md) |
| 更多已迁出的子域 | [应用层索引](../README.md) |

`wire.go` 组合各 owner 的 ProviderSet，并绑定跨域消费接口。特殊跨域启动顺序仍在组合装配中保持；不要通过别名绕过私有状态或复制缓存、计数器和后台 worker。

根目录不新增生产业务文件。新增独立业务进入相应应用子包或 `internal/modules`。兼容别名按领域分组；现有 transport/repository 可继续使用相同公共类型，后续独立机械迁移再移除别名。

在 `backend/` 运行 `make check-service-arch` 检查生产文件水位线、新增实现和反向依赖；`make check-layout` 继续检查已有超长文件清单。1200 行是检查阈值，拆分应跟随职责与状态生命周期。

完整范围、剩余边界与验证见 [拆包审查记录](../../../../docs/reviews/application-service-modularization/README.md)。
