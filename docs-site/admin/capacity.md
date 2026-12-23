# 数据库、Redis 与结算队列

当用户看到长时间「待结算」、页面间歇报错或并发排队时，先保留时间窗、节点、负载和请求标识。数据库连接、Redis 键空间、账务积压分别观察，避免只提高所有池的上限。

<DocShot name="ops" width="1429" height="968" caption="先从运维监控查看 CPU、内存、数据库、Redis 与后台任务。访问本页前记录异常时间，使用同一个窗口做前后对照。" />

## 用 Compose 检查真实运行值

以下为 **deploy/** 下使用 `docker-compose.local.yml` 的只读示例。使用其他 Compose 文件时换成原部署文件。日志可能含敏感数据，外发前脱敏。

```bash
docker compose -f docker-compose.local.yml ps
docker compose -f docker-compose.local.yml exec -T redis redis-cli INFO memory
docker compose -f docker-compose.local.yml exec -T redis redis-cli INFO clients
docker compose -f docker-compose.local.yml exec -T redis redis-cli INFO stats
docker compose -f docker-compose.local.yml exec -T postgres sh -c \
  'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SHOW max_connections"'
```

在 **多机部署** 查每台的 PostgreSQL、Redis 活跃、空闲和最大连接。以实际生效的配置为准。文件、环境变量、服务端上限和后续覆盖可能不同。

| 要看的值 | 说明 | 如何排查 |
| --- | --- | --- |
| `DATABASE_MAX_OPEN_CONNS` | 单个实例的最大打开连接 | 各副本合计后，为迁移、备份、运维和蓝绿重叠留余量 |
| `DATABASE_MAX_IDLE_CONNS` | 可保留的空闲连接 | 同时看连接创建频率、数据库等待与超时 |
| `REDIS_POOL_SIZE`、`REDIS_MIN_IDLE_CONNS` | 应用到 Redis 的连接池与最少空闲数 | 最少空闲数不能超过池大小。调低上限时同步核对两项 |
| `REDIS_MAXCLIENTS` | Redis 服务可接收的连接上限 | 对照 `connected_clients`、`rejected_connections` 的变化与所有实例总量 |
| `REDIS_MAXMEMORY`、`REDIS_MEM_LIMIT` | 键空间限制和容器总限制 | 前者需低于后者，给连接缓冲、碎片和进程本身留空间 |

例如 3 个节点各允许 50 条 PostgreSQL 连接，潜在合计 150 条，还没有算其他客户端。数据库上限只有 100 时，不能指望扩容应用就能解决等待。先区分慢查询、锁等待与连接池本身不足。

## Redis 内存紧张时

默认 Compose 示例为容器 2g、键空间 1536mb，连接池 1024、最少空闲 10。不要按每分钟请求数直接推算同时连接数。关注 `used_memory`、`maxmemory`、`evicted_keys` 和容器 RSS 的变化。出现持续淘汰时，核对会话、限流、调度和待结算展示是否受影响。

普通用量结算有 PostgreSQL 持久任务。Redis 还承载短期授权、粘性与实时语音待处理状态等。不能假定所有键都可无损清空。尤其启用 [Live](/api/voice) 或多节点时，先确定 Redis 的持久化、备份和停机策略。默认 Compose 中 Redis 关闭 RDB 定时保存和 AOF，要按实际业务要求调整。详见[Redis 参数说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/deploy/REDIS_TUNING.md)。

## 区分账务积压与清理积压 {#queue}

<ol class="steps">
  <li><strong>接收用量</strong><br>保存持久任务</li>
  <li><strong>结算</strong><br>核对幂等与权益变动</li>
  <li><strong>清理投影</strong><br>更新缓存和待结算显示</li>
  <li><strong>复核</strong><br>对比任务年龄、错误和明细</li>
</ol>

在受控终端使用有 `admin.ops.read` 且允许这些接口的[管理 Key](/admin/)，查询聚合快照。示例不执行重试或回放。

```bash
curl -fsS 'https://api.example.com/api/v1/admin/ops/usage-billing/summary' \
  -H "x-api-key: $ADMIN_API_KEY"
```

- `unsettled_count`、`oldest_unsettled_age_seconds` 同时持续增长时，检查消费者、数据库连接等待、可执行时间和错误分类。比较多个采样点，不能只看单个峰值。
- `cleanup_pending_count` 增长但未结算很少时，优先确认数据库已结算的账目和 Redis 清理过程，勿重复扣费。
- `reconcile_required_count`、`dead_letter_count` 有值时，保留请求、任务和错误类别。用同一前缀下的 `GET /jobs` 或 `GET /dead-letters`，结合 `page`、`page_size`、`q` 分页核对。`node` 内是当前节点统计。
- 修复依赖后确认积压和最老任务年龄下降，抽查原业务流水、用户余额、Key 额度和日志。手动重试与死信回放属于有审计的写操作，需具体任务、处置原因和授权，不能作为自动健康检查。

数据库、Redis 或池上限变更前，保留原配置，避免在仍有在途任务时同时重建全部依赖。小批变更后核对 `/ready`、登录、JSON、SSE、[集群任务租约](/admin/cluster)与结算趋势。
