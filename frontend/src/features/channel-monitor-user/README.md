# User Channel Monitor

本 feature 提供只读监控组件与 `/monitor/public` 共享页面；登录后的 `/monitor` 页面由 [channels-user](../channels-user/README.md) 组合这些组件。

- [data/datasources/channelMonitorUserDatasource.ts](data/datasources/channelMonitorUserDatasource.ts)：登录接口 `/channel-monitors` 与共享接口 `/channel-status-share`，含列表、详情和批量状态。
- [presentation/widgets](presentation/widgets/)：按 AI 类型（provider）聚合的状态卡片，卡片内分别展示主动探测与被动流量，各分组保留独立状态、可用率、延迟、时间线和详情。
- [presentation/composables/useChannelMonitorFormat.ts](presentation/composables/useChannelMonitorFormat.ts)：指标与时间展示。
- [channelMonitorLocale.ts](channelMonitorLocale.ts)：共享文案入口。

共享页面不是管理员数据的匿名版本；共享开关和返回内容由 [公共监控路由](../../../../backend/internal/transport/http/server/routes/channel_monitor_public.go) 及 handler 控制。`unknown`、`error`、`failed` 等状态应分别展示，不把缺失延迟当成 0ms 或健康。

提供商卡片保留整卡折叠和综合健康度排序，自动刷新不重置本地折叠状态。折叠按钮提供本地化标签和展开状态；7/15/30 天可用率继续使用各自窗口的数据。

管理员通过 `channel_monitor_timeline_points` 配置登录页及共享页卡片的时间线柱数，范围为 1–60 的整数，默认 20。旧服务端缺少该字段或本地缓存无效时使用 20；只影响显示，不改变采样、保留时间、可用率窗口或详情数据。跨 feature 复用格式化能力的稳定入口为 [index.ts](index.ts)。

## 被动监控视图策略

三项管理员设置都默认保持升级前行为，由后端 [channel_monitor_viewer_policy.go](../../../../backend/internal/application/channelmonitor/channel_monitor_viewer_policy.go) 读取：

- `channel_monitor_user_group_scope`（默认关闭）：开启后登录用户的列表、详情、批量状态和排行只包含其可用分组（分组目标，或渠道所属任一分组）的被动监控；主动监控、管理员和 `/monitor/public` 分享页不受影响。
- `channel_monitor_passive_min_samples`（默认 1）：被动窗口请求数低于该值时记为 `unknown`，不参与成功率评分。
- `channel_monitor_user_ranking_enabled`（默认关闭）：[MonitorUserRanking.vue](presentation/widgets/MonitorUserRanking.vue) 在登录详情弹窗中展示被动监控 1h/24h 前 20 名请求排行。普通用户只看到脱敏标签和自己的行，管理员始终可见并显示身份。排行只读现有 `usage_logs` 与 `ops_error_logs`，按监控和窗口缓存 60 秒，不做逐请求写库；分享页不显示排行。

从 `frontend/` 执行 `pnpm exec vitest run src/features/channel-monitor-user`，并核对后端用户/公共监控测试。新增状态需覆盖中英文及未来未知值。

登录后的渠道状态页通过 `statusWidgets.ts` 复用监控卡片、详情和概览。管理端统一通过 `index.ts` 复用格式化函数。提供商图标由 `common/widgets/icons/ProviderIcon.vue` 持有。
