# 架构与请求链路

同一个 Go 进程提供业务 API、模型网关、后台任务和嵌入前端。PostgreSQL 保存业务数据和持久结算任务，Redis 负责缓存、短期会话和并发协调。**切换下图中的请求类型**，可以比较不同凭据在哪里校验、哪一步决定费用。

<script setup>
import RequestMap from '../.vitepress/theme/components/RequestMap.vue'
</script>

<RequestMap />

## 启动时发生了什么

1. `backend/cmd/server/main.go` 处理命令行、安装状态、配置和日志。未完成安装时先进入 bootstrap。正常启动从 Wire 装配进入服务初始化。
2. Provider 将业务接口与基础设施实现绑定，`backend/internal/transport/http/server/router.go` 装配通用中间件、前端资源和路由。部署中的就绪状态看 `/ready`。
3. 浏览器从 HTML 读取公开设置，`frontend/src/main.ts` 初始化主题、Pinia、i18n 和路由。页面从所属 feature 的 datasource 经 `core/networks/client.ts` 请求业务接口。
4. 后台任务按角色和租约工作。正常退出先停止接收新流量和后台调度，处理在途 HTTP 与 WS，再完成结算及依赖清理。多节点发布还要看[滚动发布边界](/admin/cluster)。

## 跟踪一条模型请求

以 `team-chat` 映射到某个真实模型为例。想查每一步对应的源文件，先打开[网关路由](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/backend/internal/transport/http/server/routes/gateway.go)。

| 阶段 | 主要目录（相对 `backend/internal/`） | 需要保持的行为 |
| --- | --- | --- |
| 解析和准入 | `transport/http/server/middleware`、`application/identity` | Key 与用户身份、IP、分组、模型和额度各自生效 |
| 选择平台和模型 | `application/routing`、`application/catalog` | 记录公开名、映射目标和实际出站名。组合组按端点解析 |
| 获取容量 | `application/scheduler`、`application/openaiws` | 排队后复查资格，维护会话、失败账号集合与并发释放 |
| 请求上游 | `application/gateway`、`protocol`、`upstream`、`accounttransport` | 保留账号出口、转换工具和媒体字段，分别处理 JSON、SSE 和 WS |
| 用量与成本 | `application/billing`、`infrastructure/repository` | 按请求或服务端轮次标识幂等落库，提交后刷新缓存投影 |

响应尚未提交时可以在限定条件下重新选号。首个有效内容发出后，不能随意重放整个请求。SSE 已发送 HTTP 200 后仍可能出现失败事件。客户端断开时也要释放已占槽位，核对已产生的用量是否进入结算。

## 浏览器、管理接口与后台作业

浏览器使用内存中的访问令牌和由 HttpOnly Cookie 管理的刷新凭据。路由守卫控制可见性，后端每次校验实际身份、资源、功能开关和需要的敏感操作验证。管理 API Key、OAuth2 与 MCP 的作用范围见[凭据选择表](/develop/)。

订单支付、用户用量、媒体任务都有不同的完成条件。账务事务负责余额、订阅和 Key 额度等变动。使用日志另行写入，单凭日志缺失不能断定未扣款。不要用客户端请求追踪头替代服务端结算 ID。故障定位见[请求明细](/admin/usage)和[运维监控](/admin/ops)。

## 模块与源码地图

| 业务能力 | 主要模块 | 相关教程 |
| --- | --- | --- |
| 活动、客服、管理员通知 | `activitycenter`、`chat`、`adminnotify` | [活动](/admin/campaigns)、[客服](/admin/support)、[通知](/admin/monitor) |
| 价格、支付与站间数据 | `payment`、`sitemigration` | [订单](/admin/orders)、[迁移](/admin/maintenance) |
| 图片、视频、模型目录 | `chatgptimages`、`mediaprotocol`、`modelcatalog` | [模型能力](/admin/custom-models)、[媒体](/admin/providers/media) |
| 特定协议与缓存 | `typesafe`、`geminicache` | [结构化判断](/api/decisions)、[上下文缓存](/api/gemini-context) |
| 出口、质量判断与审计 | `egress`、`qualityrender`、`securityaudit` | [出口](/admin/egress)、[质量](/admin/quality)、[审计](/admin/audit) |
| 工具与客户端支持 | `managementmcp`、`codexremotecontrol`、`lenovoattribution` | [管理 MCP](/develop/mcp)、[客户端接入](/clients/codex) |

模块存在不等于开放独立的用户路由。例如质量预览由前端展示，后端模块负责规则；客户端内部支持也有独立授权条件。按[功能与目录索引](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/FEATURES.md)、[应用子包](https://github.com/DR-lin-eng/sub2api-no2api/tree/main/backend/internal/application)和[关键请求链路](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/REQUEST_LIFECYCLES.md)继续定位。
