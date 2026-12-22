# Application

应用层负责用例编排、业务策略和基础设施端口定义，不感知 HTTP 路由和具体数据库客户端。

| 目录 | 作用 |
| --- | --- |
| `service/` | 过渡兼容别名与跨域组合装配 |
| `accounts/` | 账号生命周期、测试、用量、巡检、定时测试与上游计费探测 |
| `admin/` | 管理端用户、账号、分组、代理和权限资源范围 |
| `announcement/` | 公告、可见性、订阅范围和阅读状态 |
| `auditlog/` | 管理面审计、脱敏、异步写入和保留期 |
| `userattrs/` | 用户属性定义、值和校验 |
| `dashboard/` | 仪表盘查询、缓存、聚合、回填与保留期 |
| `datamanagement/` | 本机数据管理 agent 协议及任务协调 |
| `supportchat/` | 客服消息保留期及余额与回执事务 |
| `modelhealth/` | 模型广场被动健康聚合和共享快照 |
| `media/` | 媒体工作区、费用预估、异步图片任务与对象存储 |
| `crssync/` | CRS 预览、导入、OAuth 刷新和代理分配协调 |
| `edgeconfig/` | Cloudflare 入口保护设置与运行快照 |
| `proxy/` | 代理管理、到期扫描和自动代理池探测 |
| `groups/` | 分组管理、容量汇总和用量日期规则 |
| `cluster/` | 节点心跳、任务租约、滚动发布与请求就绪 |
| `update/` | 版本检查、安全下载、签名和本机安装 |
| `gateway/` | HTTP/SSE/WS 网关请求、重试、会话与计费交接 |
| `catalog/` | 自定义模型配置、请求模板、属性校验和运行缓存 |
| `openaiws/` | WS 连接池、租约、状态存储与传输支持 |
| `backup/` | 数据库备份、恢复、归档与定时保留 |
| `channelmonitor/` | 渠道监控、可用率、可见范围与后台探测 |
| `content/` | 内容审核、队列、日志与通知编排 |
| `batchimage/` | 批量图片任务、冻结、结算和 worker |
| `accounttransport/` | 已加载账号的出口与 HTTP/TLS 请求上下文 |
| `clientidentity/` | 账号出站指纹、metadata 和 Codex 身份快照 |
| `routing/` | 渠道定价/映射缓存与 composite 模型路由 |
| `sessions/` | 摘要会话及有界内存缓存 |
| `background/` | 时间轮与活跃时间合并写入 |
| `tokenrefresh/` | 后台凭据刷新、节流和修复流程 |
| `upstream/` | OpenAI、Claude、Grok、Antigravity、Gemini、Vertex 与共用刷新支持 |
| `protocol/` | 跨协议转换、请求 Body 与单次 SSE 状态 |
| `subscription/` | 订阅生命周期、窗口、扣减与缓存协同 |
| `affiliate/` | 邀请返利、冻结、冲正与提现 |
| `redeem/` | 兑换码、退款扣减和原子余额调整 |
| `idempotency/` | 幂等请求、操作锁与回放 |
| `settings/` | 系统设置、校验、运行时缓存与跨实例同步 |
| `notification/` | 邮件传输、模板、退订和通知队列 |
| `identity/` | 登录、身份绑定、API Key、用户与认证缓存 |
| `ops/` | 运维指标、日志、告警、清理与报表 |
| `scheduler/` | 账号快照、默认 OpenAI 选择器、并发槽位、限流和分布式租约 |
| `errorpolicy/` | 错误透传规则和请求内匹配 |
| `billing/` | 定价、准入、在途预留、可靠用量结算和通知 |

新垂直模块优先进入 `internal/modules`；新的应用子域应建立独立子包；`service` 根目录只允许新增迁移别名文件。共享模型和端口分别进入 `internal/domain` 与 `internal/ports`。

Claude 5.5、5.6 参数策略由 `gateway/gateway_claude55_policy.go` 负责。模型目录刷新由 `accounts/upstream_model_catalog.go` 编排并复用现有账号传输，纯描述规则见 [modelcatalog](../modules/modelcatalog/README.md)。

完整迁移边界与验证证据见 [拆包审查记录](../../../docs/reviews/application-service-modularization/README.md)。
