# 按功能查找

在下面输入控制台菜单名、功能或页面路径，就能找到对应教程。例如 `/admin/account-quality`、`订阅` 或 `图生视频`。只需填写路径，勿粘贴含凭据的回调链接。查请求方法、参数和返回值请看[网关端点总览](/api/)。

<script setup>
import DirectorySearch from '../.vitepress/theme/components/DirectorySearch.vue'
</script>

<DirectorySearch />

## 初次访问与登录

| 在站点做什么 | 控制台入口 |
| --- | --- |
| [首次安装与连通性测试](/admin/install) | `/setup` |
| [首页、登录条款与自定义内容](/admin/features) | `/`、`/home`、`/legal/:documentId` |
| [注册、邮箱验证、邀请码](/guide/account) | `/register`、`/email-verify` |
| [登录与找回密码](/guide/account#无法登录或资料不符) | `/login`、`/forgot-password`、`/reset-password` |
| [第三方登录与邮箱补全](/admin/identity#providers) | `/auth/callback`、`/auth/oauth/callback`、`/auth/linuxdo/callback`、`/auth/wechat/callback`、`/auth/dingtalk/callback`、`/auth/dingtalk/email-completion`、`/auth/oidc/callback` |
| [个人资料、身份绑定、TOTP 和 Passkey](/guide/account#protection) | `/profile` |
| [OAuth2 应用授权](/develop/oauth2) | `/oauth/authorize` |
| [管理 MCP 接入、授权与撤销](/develop/mcp) | `/settings/mcp`、`/oauth/mcp/authorize` |

## 用户控制台

| 我要做什么 | 控制台入口 |
| --- | --- |
| [仪表盘看余额、冻结和用量趋势](/guide/usage) | `/dashboard` |
| [模型广场比价、选择分组](/guide/models) | `/model-plaza` |
| [查可用渠道和支持模型](/guide/models#从渠道反查模型) | `/available-channels` |
| [查渠道状态、分享视图与公开质量看板](/guide/models#怎么读状态页) | `/monitor`、`/monitor/public`、`/monitor/quality/public` |
| [创建 API 密钥、设置限额和后备分组](/guide/keys) | `/keys` |
| [只查询一把 Key 的用量](/guide/usage#lookup) | `/key-usage` |
| [使用记录、费用和导出](/guide/usage#核对一笔费用) | `/usage` |
| [媒体工坊生图、对话与文档分析](/guide/studio) | `/media-studio` |
| [图生视频、参考视频、图床与直链](/guide/studio#links) | 媒体工坊 → 视频 · file.sang.pub |
| [批量生图与打包下载](/guide/batch) | `/batch-image`、`/docs/batch-image` |
| [充值、买套餐和续费](/guide/orders) | `/purchase` |
| [付款、微信授权与返回结果](/guide/orders#关掉付款页后怎么办) | `/payment/qrcode`、`/payment/result`、`/payment/stripe`、`/payment/airwallex`、`/payment/stripe-popup`、`/auth/wechat/payment/callback` |
| [我的订单、支付恢复和退款](/guide/orders#关掉付款页后怎么办) | `/orders` |
| [兑换码与我的订阅](/guide/subscriptions) | `/redeem`、`/subscriptions` |
| [活动中心、抽奖、签到和记录](/guide/rewards) | `/activity-center`、`/activity-center/:id`、`/activity-center/records` |
| [邀请返利、转入余额](/guide/rewards#invite) | `/affiliate` |
| [查看公告、联系在线客服](/guide/support) | 顶栏铃铛、`/support` |
| [使用自定义菜单页面](/develop/embed) | `/custom/:id` |

## 管理与运营

| 管理任务 | 控制台入口 |
| --- | --- |
| [仪表盘与全站使用记录](/admin/usage) | `/admin`、`/admin/dashboard`、`/admin/usage` |
| [系统设置与页签速查](#settings) | `/admin/settings` |
| [用户管理、角色和专属分组](/admin/access) | `/admin/users` |
| [订阅管理、额度、延期和重置](/admin/quotas) | `/admin/subscriptions` |
| [分组管理与可用模型](/admin/groups) | `/admin/groups` |
| [组合分组路由与预览](/admin/composite) | 分组管理 → 路由 |
| [上游账号、模型同步和代理绑定](/admin/accounts) | `/admin/accounts` |
| [账号导入、批量编辑、定时测试](/admin/account-operations) | 账号管理 → 更多操作 |
| [按厂商配置上游凭据](/admin/providers/) | 添加账号 → 选择厂商 |
| [渠道管理、模型映射与价格](/admin/channels) | `/admin/channels`、`/admin/channels/pricing` |
| [自定义模型配置、能力和请求模板](/admin/custom-models) | `/admin/custom-model-config` |
| [公告管理与投放条件](/admin/campaigns) | `/admin/announcements` |
| [新建和编辑活动、发放奖励](/admin/campaigns#activity) | `/admin/activity-center/campaigns`、`/admin/activity-center/campaigns/new`、`/admin/activity-center/campaigns/:id/edit` |
| [客服收件箱、通知与转账](/admin/support) | `/admin/support` |
| [卡密、邀请码和注册优惠码](/admin/codes) | `/admin/redeem`、`/admin/promo-codes` |
| [商务概览和支付看板](/admin/orders) | `/admin/commerce`、`/admin/orders/dashboard` |
| [订单管理、退款与套餐](/admin/orders#plans) | `/admin/orders`、`/admin/orders/plans` |
| [返利规则、专属用户与看板](/admin/affiliates) | `/admin/affiliates`、`/admin/affiliates/settings`、`/admin/affiliates/dashboard` |
| [邀请记录、返利记录与提取记录](/admin/affiliates#records) | `/admin/affiliates/invites`、`/admin/affiliates/rebates`、`/admin/affiliates/transfers` |

## 巡检、运维与审计

| 排查目标 | 控制台入口 |
| --- | --- |
| [运维监控 Ops、告警、错误和系统日志](/admin/ops) | `/admin/ops` |
| [账号巡检、健康和额度分布](/admin/inspection) | `/admin/account-inspection` |
| [账号质量监控与降智分组](/admin/quality) | `/admin/account-quality` |
| [State 可视化诊断](/admin/quality#state) | `/admin/state-diagnostics` |
| [IP 管理、代理与 IPv6 出口](/admin/egress) | `/admin/proxies`、`/admin/egress` |
| [渠道监控与消息推送](/admin/monitor) | `/admin/channels/monitor` |
| [风控中心、内容审核与入口拒绝](/admin/risk) | `/admin/risk-control`、`/admin/security-audit/ingress` |
| [提示词审计与操作日志](/admin/audit) | `/admin/prompt-audit`、`/admin/audit-logs` |
| [多机部署、节点与发布](/admin/cluster) | `/admin/multi-instance` |
| [Redis、数据库连接与结算队列](/admin/capacity) | 部署配置与 Ops API |
| [备份、恢复与站点迁移](/admin/maintenance) | 系统设置 → 数据备份、`/admin/site-migration` |

## 系统设置的十二个页签 {#settings}

在 `/admin/settings` 使用 **搜索设置项** 可以直达下列配置。独立保存的卡片需要点击卡片内的按钮。

| 页签与教程 | 在这里找 |
| --- | --- |
| [通用设置](/admin/settings) | 站点、端点、Logo、首页、菜单、静态加速 |
| [登录条款](/admin/features#agreement) | 协议文档、更新时间、弹窗和复选框 |
| [功能开关](/admin/features) | 渠道、模型广场、媒体工坊、客服、活动、风控 |
| [安全与认证](/admin/identity) | 注册、认证机器人防护、登录身份源、管理员 Key、OAuth2 |
| [用户默认值](/admin/quotas) | 余额、并发、RPM、订阅和平台限额 |
| [权限组](/admin/access#staff) | 客服和员工角色 |
| [网关服务](/admin/scheduling) | 调度、冷却、转发、计价和流超时 |
| [性能设置](/admin/scheduling#performance) | 流模式性能优化 |
| [支付设置](/admin/payments) | 收款实例、充值阶梯和回调 |
| [邮件设置](/admin/settings#先测试邮件-再开放注册) | SMTP、邮件模板、订阅与余额通知 |
| [管理员通知](/admin/monitor#管理员通知) | 小时报告、异常恢复、欠费提醒 |
| [数据备份](/admin/maintenance) | S3、计划、恢复和图片存储 |

## 页面打不开时

本站根路径 `/` 跳转首页。后台的 `/admin`、`/admin/channels`、`/admin/affiliates` 分别转到管理仪表盘、渠道管理和返利看板。实际落点还取决于角色。没有匹配的路径进入 404 页面。

确认访问的是业务站点。路径中的 `:id` 由列表自动生成，登录、支付和授权回调应从原业务流程打开。简易模式、Backend 模式、站点开关、员工权限和用户分组都会影响实际显示。遇到 API 报错，请先看[错误处理](/guide/errors)和[管理员排障](/admin/troubleshooting)。
