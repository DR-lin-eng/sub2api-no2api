# 多机部署与多实例滚动发布

部署第二个节点前先决定采用站内滚动发布，还是由外部编排器更换镜像。两种路径都需要共享业务数据库和 Redis、保留每个逻辑节点的身份，并用 `/ready` 控制流量。

<ol class="steps">
  <li><strong>负载均衡</strong><br>仅转给就绪副本</li>
  <li><strong>节点 A 与 B</strong><br>各自保留本机数据卷</li>
  <li><strong>共享状态</strong><br>同一 PostgreSQL 和 Redis</li>
  <li><strong>定时任务</strong><br>可用 Worker 竞争任务租约</li>
</ol>

## 配置第二个节点

1. 先完成一次[隔离恢复演练](/admin/maintenance)，记下当前版本、镜像摘要、节点名和卷。两个独立的单机 Compose 栈默认有各自数据库和 Redis。要组成集群，必须让应用实际连接到同一套服务和逻辑库。
2. 统一站点的 JWT、TOTP 加密、支付恢复签名等配置。数据库已持久化的 JWT 和 TOTP 密钥优先。发现不一致警告时查配置来源，避免改写数据库来消除警告。
3. 每台机器使用**独立的本地持久卷**。原机换容器沿用该机的卷。新增节点不要直接复制含相同 `.cluster-node-id` 的目录。如果显式设置 `DEPLOYMENT_NODE_ID`，每台都要唯一。
4. 以下为 Compose 中一个节点的 `.env` 片段。另一个节点把 `NODE_NAME` 改为 `api-02`。共享依赖和密钥需在原有部署中单独配置，片段无法替代完整的 Compose 文件。

```dotenv
DEPLOYMENT_MODE=multi_instance
DEPLOYMENT_NODE_ID_FILE=/app/data/.cluster-node-id
NODE_NAME=api-01
WORKER_ENABLED=auto
DEPLOYMENT_HEARTBEAT_INTERVAL_SECONDS=30
DEPLOYMENT_STALE_AFTER_SECONDS=90
DEPLOYMENT_TASK_LEASE_SECONDS=60
```

`WORKER_ENABLED=auto` 或 `true` 参与定时任务租约，`false` 仍提供完整 API 和前端。至少保留一个可执行后台任务的节点。修改环境变量后按原编排方式逐节点重建并验证。账号级 IPv6 地址池目前只支持 Linux 单实例。

## 从页面判断是否接入成功

<DocShot name="cluster" width="1455" height="967" caption="多机部署示例包含一个在线节点和一个已停止的历史节点。检查心跳、角色、连接池、版本和任务，不能把节点卡片总数当成在线数。" />

在 `/admin/multi-instance` 检查每台机器的逻辑节点、当前版本和心跳。重启同一台时进程标识会变，逻辑节点应保持不变。节点名称可编辑。CPU、内存与连接池取最近一次心跳快照，空值可能来自旧版本或采样失败。

在每台应用宿主机本地执行，替换端口。`/health` 确认进程存活；负载均衡按 `/ready` 的 200 和 `ready=true` 接流量。排空中两者都可能返回 503。

```bash
curl -fsSi http://127.0.0.1:8080/health
curl -fsS http://127.0.0.1:8080/ready
```

分别验收会话刷新、旧 Key、一次 JSON、一次 SSE、WS 重连、计费和后台租约。客服实时广播有节点边界。服务端视频读取暂存仅在当前进程，上传、推理和删除需落在同一实例。Redis 与 PostgreSQL 的连接池容量按**全部节点之和**评估。

## 站内滚动发布

1. 核对目标版本与数据库兼容性，确认其余节点能承接损失一台的流量。页面的最新版本选项在创建计划时解析为一个确定版本。同一时刻只执行一个计划。
2. 按顺序观察安装、重启、验证。当前流程一次处理一个目标，**重启前不会自动等所有在途请求完成**。长连接或媒体任务需要提前安排流量和维护窗口。
3. 失败会暂停计划，先检查下载校验、可写目录、重启策略、依赖和就绪原因，再重试失败节点。安装、重启或验证正在进行时不能直接取消。
4. 全部目标验证后仍需管理员**确认**候选版本。确认前核对原有用户调用与结算。确认后不匹配锁定版本的节点可能 `/ready` 返回 503。

站内更新改变运行容器的可写层，不会修改 Compose 的镜像引用。下一次重建前同步核对镜像版本。多实例模式不能使用旧的单机更新、回退或重启入口。若需回退，先停止新功能写入，确认迁移与新订单兼容，再按集群发布流程处理，避免直接恢复旧镜像造成节点全部不就绪。

## 单实例的进程蓝绿切换

Linux、macOS 或 FreeBSD 单实例可选 `SERVER_GRACEFUL_RELOAD_ENABLED=true`，首次启用需正常重启，并预留两代工作进程的内存和连接数。确认启用监督进程、Redis 正常且服务单元支持后，才能在已校验二进制更新时用 `systemctl reload sub2api`。新进程就绪后才排空旧进程，对照 `X-Sub2API-Boot-ID` 检查切换。容器镜像升级仍需重建。详见[多机部署说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/deploy/MULTI_INSTANCE.md)与[进程切换](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/deploy/README.md#进程蓝绿切换)。
