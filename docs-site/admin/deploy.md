# Docker 部署与升级

下面使用仓库的 `deploy/docker-compose.local.yml`。它自动初始化应用、PostgreSQL 和 Redis，应用数据与数据库使用本地目录。已有站点请直接看[升级前检查](#upgrade)，不要覆盖已有的 `.env`。

<ol class="steps">
  <li><strong>浏览器与 SDK</strong><br>访问本站 HTTPS 域名</li>
  <li><strong>反向代理</strong><br>转发页面、接口与流</li>
  <li><strong>Sub2API</strong><br>容器内监听 8080</li>
  <li><strong>站内服务</strong><br>PostgreSQL 与 Redis</li>
</ol>

使用二进制、Web 安装向导或 Apple container 时先看[安装方式选择](/admin/install)。生产站点可按[反代配置](/admin/proxy)、[资源预算](/admin/capacity)和[多节点要求](/admin/cluster)安排上线。

## 准备全新目录

在已安装 Docker 和 Compose 插件的服务器上，进入准备存放项目的父目录。以下命令只用于首次部署。若已有项目副本，直接进入它的 `deploy/`。

```bash
git clone https://github.com/DR-lin-eng/sub2api-no2api.git
cd sub2api-no2api/deploy
docker compose version
mkdir -p data postgres_data
test -f .env || cp .env.example .env
chmod 600 .env
```

用编辑器打开 `.env`。先填写下表中的字段，再启动。示例采用同一主机上的反向代理。若代理也在容器中，改为使用两者可达的容器网络与服务名。

| 字段 | 初次部署建议 |
| --- | --- |
| `RUN_MODE` | 本手册使用 `standard`。简易模式下部分分组和商业化能力不同 |
| `BIND_HOST`、`SERVER_PORT` | 同机代理可用 `127.0.0.1`、`8080`，只把反代入口开放给用户 |
| `POSTGRES_PASSWORD` | 替换示例口令，首次建库前确定。已有数据库改环境变量不会自动轮换库内密码 |
| `REDIS_PASSWORD` | 配置独立口令，核对应用与 Redis 使用相同值 |
| `ADMIN_EMAIL`、`ADMIN_PASSWORD` | 初始管理员邮箱与密码。留空的字段可能由首次初始化生成并打印到日志 |
| `JWT_SECRET` | 持久保存，避免重启更换后现有会话失效 |
| `TOTP_ENCRYPTION_KEY` | 单独生成并备份，后续节点和恢复环境要能解密已有配置 |
| `PAYMENT_RESUME_SIGNING_KEY` | 支付恢复使用独立值，同一站点各节点保持一致 |

可以在受控终端执行 `openssl rand -hex 32`，每次为一个密钥生成新值。请将结果放入受保护的配置和备份，不要把 `.env`、含密码的启动日志或展开后的 Compose 配置发到群里。

## 启动与检查

以下命令均在 **仓库的 `deploy/` 目录** 执行。先检查语法，再启动。初次拉镜像和迁移数据库可能需要一些时间。

```bash
docker compose -f docker-compose.local.yml config --quiet
docker compose -f docker-compose.local.yml up -d
docker compose -f docker-compose.local.yml ps
curl -fsS http://127.0.0.1:8080/health
curl -fsS http://127.0.0.1:8080/ready
```

如果改了宿主端口，替换上述 `8080`。等应用就绪后，先登录管理员账号，再完成[站点设置](/admin/settings)。此模板启用自动初始化，通常无需再次填写网页安装向导。

| 现象 | 检查 |
| --- | --- |
| 启动前提示缺少数据库密码 | 确认文件名是 `.env`，并检查执行目录 |
| 应用反复重启 | 在服务器本机查看 `docker compose -f docker-compose.local.yml logs --tail 80 sub2api`，检查数据目录权限和数据库连接 |
| 健康检查通过但未就绪 | 查看数据库、Redis 的健康状态、启动日志和迁移进度 |
| 设置管理员变量后密码没有改变 | 自动创建只针对初始化。使用已有站点的账号恢复流程 |

## 接入域名和代理

把用户域名的 HTTPS 请求转发给应用，保留站点主机名，传递实际来源与协议。信任范围只覆盖你控制的代理。对模型 SSE 关闭代理响应缓冲，给长请求留出读超时。使用 WebSocket 的客户端还要验证协议升级。

分别从域名访问登录页、`/ready`，然后做一次[JSON 和流式验收](/admin/start)。只有首页能打开时，继续查 `/api/v1/`、`/v1/`、`/v1beta/` 和客户端实际请求的别名路径是否被代理或缓存规则误处理。

## 升级前检查 {#upgrade}

1. 记录当前镜像版本和摘要、Compose 文件、持久化目录和密钥。完成[数据库备份与恢复演练](/admin/maintenance)，核对新版本迁移说明。
2. 当前示例文件默认跟踪 `latest`。生产部署可把应用的 `image` 固定在已核实的发布版本。先确认目标版本，再只更新应用，数据库大版本升级单独规划。
3. 在 `deploy/` 执行下列命令。单应用节点重建期间会短暂中断，先安排维护窗口。

```bash
docker compose -f docker-compose.local.yml pull sub2api
docker compose -f docker-compose.local.yml up -d --no-deps sub2api
docker compose -f docker-compose.local.yml ps
curl -fsS http://127.0.0.1:8080/ready
```

登录、旧 Key、流式与非流式请求、用量和在途任务逐项通过后再开启新能力。回退前确认旧版本能读取迁移后的数据，保留变更后订单和用量。不要把删除卷或直接覆盖生产数据库当作版本回退。

更多部署参数见[部署目录](https://github.com/DR-lin-eng/sub2api-no2api/tree/main/deploy)和[多实例说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/deploy/MULTI_INSTANCE.md)。
