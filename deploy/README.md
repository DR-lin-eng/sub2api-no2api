# Sub2API Deployment Files

This directory contains files for deploying Sub2API on Linux servers and Apple-silicon Macs.

## Deployment Methods

| Method | Best For | Setup Wizard |
|--------|----------|--------------|
| **Docker Compose** | Quick setup, all-in-one | Not needed (auto-setup) |
| **Apple container** | Native local stack on macOS 26 | Not needed (auto-setup) |
| **Binary Install** | Production servers, systemd | Web-based wizard |

## Files

| File | Description |
|------|-------------|
| `docker-compose.yml` | Docker Compose configuration (named volumes) |
| `docker-compose.local.yml` | Docker Compose configuration (local directories, easy migration) |
| `docker-compose.ipv6-egress.yml` | Linux override for account-scoped IPv6 egress |
| `ipv6-egress-host.sh` | Host route and forwarding preflight for the IPv6 pool |
| `docker-compose.ipv6-egress-he.yml` | Container-only Hurricane Electric 6in4 sidecar override |
| `Dockerfile.ipv6-egress-sidecar` | Minimal image for the HE network sidecar |
| `he-ipv6-tunnel.sh` | Idempotent 6in4 tunnel lifecycle used inside the sidecar |
| `ipv6-egress-sidecar.sh` | Frontend control queue and container-network route agent |
| `ipv6-egress-env.sh` | Non-evaluating allowlist parser for IPv6 control files |
| `docker-deploy.sh` | **One-click Docker deployment script (recommended)** |
| `apple-container.sh` | Native Apple `container` lifecycle script |
| `APPLE_CONTAINER.md` | Apple `container` deployment and operations guide |
| `.env.example` | Container environment variables template |
| `DOCKER.md` | Docker Hub documentation |
| `REDIS_TUNING.md` | Redis memory sizing and 50k+ RPM preset |
| `MULTI_INSTANCE.md` | Multi-instance secrets, workers, admin metrics reference, WebSocket, and capacity guidance |
| `install.sh` | One-click binary installation script |
| `install-datamanagementd.sh` | datamanagementd 一键安装脚本 |
| `sub2api.service` | Systemd service unit file |
| `sub2api-datamanagementd.service` | datamanagementd systemd service unit file |
| `DATAMANAGEMENTD_CN.md` | datamanagementd 部署与联动说明（中文） |
| `config.example.yaml` | Example configuration file |
| `EDGE_SECURITY.md` | Reverse proxy, CDN/WAF, trusted proxy, and ingress hardening guide |
| `account-quality-renderer/` | Optional legacy private SVG/HTML preview renderer for the public account-quality dashboard; quality verdicts use embedded HTML/SVG code matching |
| `../docs/FRONTEND_CORS_DEPLOYMENT_CN.md` | 二开前端同源部署、精确 CORS、iframe/sandbox 与发布验收指南 |

---

## Apple container Deployment

Apple-silicon Macs running macOS 26 can run the complete Sub2API, PostgreSQL, and Redis stack with Apple `container` 1.1.0 or newer:

```bash
./apple-container.sh init
./apple-container.sh up
./apple-container.sh status
./apple-container.sh logs app -f
```

The script uses Apple named volumes, starts dependencies in order, and performs live readiness checks. It does not provide a continuous restart supervisor; run `./apple-container.sh up` after a host reboot. Docker Compose remains the recommended production deployment path.

See [APPLE_CONTAINER.md](./APPLE_CONTAINER.md) for configuration, upgrades, persistence, networking behavior, and limitations.

---

## 进程蓝绿切换

Linux、macOS 和 FreeBSD 单实例可设置 `SERVER_GRACEFUL_RELOAD_ENABLED=true`（或 `server.graceful_reload_enabled: true`），首次启用需正常重启服务。默认关闭。多实例继续沿用原有滚动升级和协调机制。`SUB2API_NO_SUPERVISOR=1` 可以强制单进程启动。

- 先确认 Redis 可用，给两个工作进程预留内存和数据库连接。启用后用户与 API Key 并发使用共享槽位。新一代会跳过对旧进程槽位的启动清理。普通启动保留原有清理，若有外部编排管理重叠进程可配置 `GATEWAY_SCHEDULING_SKIP_STARTUP_SLOT_CLEANUP=true`。
- 使用内置更新，或在同一文件系统内原子替换已校验的可执行文件。对启用了监督进程的主 PID 发送 `SIGUSR2` 或 `SIGHUP`，使用新版服务单元也可执行 `systemctl reload sub2api`。单进程会忽略这两个信号。更换容器镜像仍需由编排工具重建容器。
- 新进程就绪等待时间由 `SUB2API_WORKER_READY_TIMEOUT_SECONDS` 控制，默认 300 秒。检查 `/ready` 和 `/health` 的 `X-Sub2API-Boot-ID`。新进程未就绪时旧进程继续处理请求。旧进程的排空上限默认 600 秒，由 `SERVER_GRACEFUL_RELOAD_TIMEOUT_SECONDS` 控制。内存会话及未持久化的上传不会搬到新进程。
- 正常停服前等待 `SERVER_SHUTDOWN_DRAIN_SECONDS`（默认 0 秒），再按 `SERVER_SHUTDOWN_TIMEOUT_SECONDS` 排空（默认 5 秒）。服务管理器的停止宽限需覆盖等待、排空和清理。第二次停止信号会强制结束等待。修改监听、监督开关或回退到不支持握手的旧版时，预留正常重启窗口。

涉及 8K 定价的混跑顺序见[同库升级与回退](../docs/reviews/upstream-sync-20261221-followup/README.md#同库升级与回退)。

## 前端静态资源加速

管理端的前端加速默认关闭。两个文档站均可同时托管应用文件，主站保留内嵌资源。额外静态来源由 `SERVER_FRONTEND_ASSET_ORIGINS` 指定，本地哈希下载可通过 `SERVER_LOCAL_ASSET_KIB_PER_SECOND` 和 `SERVER_LOCAL_ASSET_MAX_INFLIGHT` 设置单实例预算。参见[发布和验收指南](../docs/FRONTEND_STATIC_ACCELERATION_PLAN.md)。

## 多域名密码重置

在管理端「安全与认证」启用邮箱验证及密码重置后，可填写默认前端地址与备用地址，每行一个。仅填由本站控制并能处理重置请求的完整 HTTP(S) 地址，生产环境使用 HTTPS。允许子路径，同源的多个条目按顺序取第一个。只匹配浏览器 Origin 的协议、主机和端口。缺少或不匹配时使用默认地址。

部署默认列表可使用 `server.frontend_url_allowlist` 或逗号分隔的 `SERVER_FRONTEND_URL_ALLOWLIST`。显式空环境变量覆盖 YAML。数据库中已保存的列表优先，保存空列表会停用全部备用地址。此项不改变跨域访问、静态资源、OAuth 或其他邮件的配置。混跑期间旧节点仍使用默认地址，应保留默认站点可用。

## 应用运行时防护

[RASP](../docs/RASP.md) 默认仅观察。通过 `SECURITY_RASP_MODE` 或 `security.rasp.mode` 选择 `audit`、`block` 或 `off`，重启应用生效。Compose 更改环境变量后需重建应用容器。运维监控设置显示当前实例模式和规则计数。

## Docker Deployment (Recommended)

### Method 1: One-Click Deployment (Recommended)

Use the automated preparation script for the easiest setup:

```bash
# Download and run the preparation script
curl -fsSL https://raw.githubusercontent.com/DR-lin-eng/sub2api-no2api/main/deploy/docker-deploy.sh -o docker-deploy.sh && chmod 700 docker-deploy.sh
# Review the downloaded preparation script before running it.
bash ./docker-deploy.sh

# Or download first, then run
curl -fsSL --proto '=https' --tlsv1.2 https://raw.githubusercontent.com/DR-lin-eng/sub2api-no2api/main/deploy/docker-deploy.sh -o docker-deploy.sh
chmod +x docker-deploy.sh
./docker-deploy.sh
```

**What the script does:**
- Downloads `docker-compose.local.yml` and `.env.example`
- Automatically generates secure secrets (JWT_SECRET, TOTP_ENCRYPTION_KEY, POSTGRES_PASSWORD)
- Generates a random admin login email (ADMIN_EMAIL)
- Creates `.env` file with generated secrets
- Creates necessary persistent data directories (data/, postgres_data/)
- **Displays generated credentials** (POSTGRES_PASSWORD, JWT_SECRET, etc.)

**After running the script:**
```bash
# Start services
docker compose -f docker-compose.local.yml up -d

# View logs
docker compose -f docker-compose.local.yml logs -f sub2api

# If admin email/password were auto-generated, find them in logs:
docker compose -f docker-compose.local.yml logs sub2api | grep "Generated admin"

# Access Web UI
# http://localhost:8080
```

### Method 2: Manual Deployment

If you prefer manual control:

```bash
# Clone repository
git clone https://github.com/DR-lin-eng/sub2api-no2api.git sub2api
cd sub2api/deploy

# Configure environment
cp .env.example .env
chmod 600 .env
nano .env  # Set POSTGRES_PASSWORD and other required variables

# Generate secure secrets (recommended)
JWT_SECRET=$(openssl rand -hex 32)
TOTP_ENCRYPTION_KEY=$(openssl rand -hex 32)
echo "JWT_SECRET=${JWT_SECRET}" >> .env
echo "TOTP_ENCRYPTION_KEY=${TOTP_ENCRYPTION_KEY}" >> .env

# Create data directories
mkdir -p data postgres_data

# Start all services using local directory version
docker compose -f docker-compose.local.yml up -d

# View logs (check for auto-generated admin email/password)
docker compose -f docker-compose.local.yml logs -f sub2api

# Access Web UI
# http://localhost:8080
```

### Deployment Version Comparison

| Version | Data Storage | Migration | Best For |
|---------|-------------|-----------|----------|
| **docker-compose.local.yml** | Local directories (./data, ./postgres_data); Redis is volatile | ✅ Easy (tar persistent directories) | Production, need frequent backups/migration |
| **docker-compose.yml** | Named volumes (/var/lib/docker/volumes/) | ⚠️ Requires docker commands | Simple setup, don't need migration |

**Recommendation:** Use `docker-compose.local.yml` (deployed by `docker-deploy.sh`) for easier data management and migration.

### How Auto-Setup Works

When using Docker Compose with `AUTO_SETUP=true`:

1. On first run, the system automatically:
   - Connects to PostgreSQL and Redis
   - Applies database migrations (SQL files in `backend/migrations/*.sql`) and records them in `schema_migrations`
   - Persists a cluster-wide JWT secret in PostgreSQL (if not provided)
   - Creates admin account (random login email/password if omitted; supplied passwords must be 8-72 bytes)
   - Writes the local config.yaml and installation marker

   Concurrent replicas serialize this first-install sequence with a PostgreSQL
   advisory lock. Once the database installation marker exists, later replicas
   adopt it and only materialize their local files.

2. No manual Setup Wizard needed - just configure `.env` and start

3. If `ADMIN_EMAIL` or `ADMIN_PASSWORD` is not set, check logs for the generated credentials:
   ```bash
   docker compose logs sub2api | grep "Generated admin"
   ```

### Startup and Database Recovery

Sub2API applies database migrations during startup. PostgreSQL can remain in a
recovery/startup phase briefly after a host or Docker daemon restart. The
application retries transient PostgreSQL startup and connection-class errors
with bounded exponential backoff, then continues automatically when the
database is ready. Authentication errors, migration checksum mismatches, SQL
errors, and other permanent configuration or data failures still fail fast.

The Compose example also verifies PostgreSQL readiness with both `pg_isready`
and a simple SQL query. Dependency health ordering helps on a fresh start, but
application retry is still required when Docker restores existing containers.

### PostgreSQL query execution

The application defaults to pgx cache_describe. It caches parameter and result
types. A direct PostgreSQL connection or session pool can opt in to
cache_statement with DATABASE_QUERY_EXEC_MODE. Startup migrations and
background jobs that take session advisory locks require a direct connection
or session pooling. Transaction-pool query and COPY tests are documented in the
[pgx upgrade review](../docs/reviews/pgx-v5-20261203/README.md).

### Database Migration Notes (PostgreSQL)

- Migrations are applied in lexicographic order (e.g. `001_...sql`, `002_...sql`).
- `schema_migrations` tracks applied migrations (filename + checksum).
- Migrations are forward-only; rollback requires a DB backup restore or a manual compensating SQL script.

**Verify `users.allowed_groups` → `user_allowed_groups` backfill**

During the incremental GORM→Ent migration, `users.allowed_groups` (legacy `BIGINT[]`) is being replaced by a normalized join table `user_allowed_groups(user_id, group_id)`.

Run this query to compare the legacy data vs the join table:

```sql
WITH old_pairs AS (
  SELECT DISTINCT u.id AS user_id, x.group_id
  FROM users u
  CROSS JOIN LATERAL unnest(u.allowed_groups) AS x(group_id)
  WHERE u.allowed_groups IS NOT NULL
)
SELECT
  (SELECT COUNT(*) FROM old_pairs)           AS old_pair_count,
  (SELECT COUNT(*) FROM user_allowed_groups) AS new_pair_count;
```

### datamanagementd（数据管理）联动

如需启用管理后台“数据管理”功能，请额外部署宿主机 `datamanagementd`：

- 主进程固定探测 `/tmp/sub2api-datamanagement.sock`
- Docker 场景下需把宿主机 Socket 挂载到容器内同路径
- 详细步骤见：`deploy/DATAMANAGEMENTD_CN.md`

### Commands

For **local directory version** (docker-compose.local.yml):

```bash
# Start services
docker compose -f docker-compose.local.yml up -d

# Stop services
docker compose -f docker-compose.local.yml down

# View logs
docker compose -f docker-compose.local.yml logs -f sub2api

# Restart Sub2API only
docker compose -f docker-compose.local.yml restart sub2api

# Update to latest version
docker compose -f docker-compose.local.yml pull
docker compose -f docker-compose.local.yml up -d

# Remove all data (caution!)
docker compose -f docker-compose.local.yml down
rm -rf data/ postgres_data/
```

For **named volumes version** (docker-compose.yml):

```bash
# Start services
docker compose up -d

# Stop services
docker compose down

# View logs
docker compose logs -f sub2api

# Restart Sub2API only
docker compose restart sub2api

# Update to latest version
docker compose pull
docker compose up -d

# Remove all data (caution!)
docker compose down -v
```

### Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `POSTGRES_PASSWORD` | **Yes** | - | PostgreSQL password |
| `JWT_SECRET` | **Recommended** | *(auto-generated)* | JWT secret (fixed for persistent sessions) |
| `TOTP_ENCRYPTION_KEY` | **Recommended** | *(auto-generated)* | TOTP encryption key (fixed for persistent 2FA) |
| `SERVER_PORT` | No | `8080` | Server port |
| `SECURITY_RASP_MODE` | No | `audit` | Runtime protection mode. Use `audit` to observe, `block` to enforce or `off` to disable RASP. |
| `GATEWAY_CODEX_SIMULATION_PROBE_CONCURRENCY` | No | `64` | Maximum concurrent automatic probe attempts per process across HTTP and WebSocket. Accepts 1–128. Zero restores the default. Restart to apply. |
| `GATEWAY_OPENAI_CODEX_SUBSCRIPTION_BILLING` | No | `false` | Ignore default tier echoes and waive Astra model long-context surcharges for OpenAI OAuth and setup-token accounts. Enable after all nodes upgrade. |
| `GATEWAY_OPENAI_GPT63_STRICT_REASONING` | No | `false` | Reject GPT-6.3 Astra requests with none or minimal reasoning. Check older clients before enabling. |
| `ADMIN_EMAIL` | No | *(auto-generated)* | Random admin login email on first install |
| `ADMIN_PASSWORD` | No | *(auto-generated)* | Admin password (8-72 bytes) |
| `TZ` | No | `Asia/Shanghai` | Timezone |
| `GATEWAY_OPENAI_REQUEST_TIMEZONE` | No | `Asia/Singapore` | Gateway-wide IANA timezone sent in OpenAI request context |
| `GATEWAY_UPSTREAM_TCP_DEAD_PEER_ENABLED` | No | `false` | Opt-in TCP keepalive probes and Linux `TCP_USER_TIMEOUT` for gateway upstream dialers (idle/interval/count via `GATEWAY_UPSTREAM_TCP_DEAD_PEER_*`, defaults 15/5/3) |
| `GATEWAY_ANTHROPIC_FABLE_WINDOW_EARLY_RECOVERY` | No | `false` | Opt-in early removal of the Anthropic Fable 7d_oi model limit once observed utilization recovers; uses compare-and-delete on the stored limit |
| `DEPLOYMENT_MODE` | No | `standalone` | Set `multi_instance` on every load-balanced replica. |
| `DEPLOYMENT_NODE_ID` | No | *(generated)* | Optional fixed logical node identity. |
| `DEPLOYMENT_NODE_ID_FILE` | No | `/app/data/.cluster-node-id` | Node-local persistent identity file; never share it between replicas. |
| `NODE_NAME` | No | hostname | Initial display name; it can later be changed in the multi-instance admin page. |
| `UPDATE_GITHUB_TOKEN` | No | *(empty)* | Token for `api.github.com` release checks only; asset downloads remain anonymous. |
| `GEMINI_OAUTH_CLIENT_ID` | No | *(builtin)* | Google OAuth client ID (Gemini OAuth). Leave empty to use the built-in Gemini CLI client. |
| `GEMINI_OAUTH_CLIENT_SECRET` | No | *(builtin)* | Google OAuth client secret (Gemini OAuth). Leave empty to use the built-in Gemini CLI client. |
| `GEMINI_OAUTH_SCOPES` | No | *(default)* | OAuth scopes (Gemini OAuth) |
| `GEMINI_QUOTA_POLICY` | No | *(empty)* | JSON overrides for Gemini local quota simulation (Code Assist only). |
| `IPV6_EGRESS_ALLOCATION_SECRET` | When enabled | *(empty)* | Stable 32+ character deterministic allocation secret. |
| `IPV6_EGRESS_POOL_CIDR` | Host setup | *(empty)* | Provider-routed global prefix passed to `ipv6-egress-host.sh`. |
| `IPV6_EGRESS_CONTAINER_IP` | No | `fd42:5355:4232::10` | Fixed Docker ULA next hop for the routed account pool. |
| `IPV6_EGRESS_CONTAINER_NAME` | No | `sub2api` | Running application container whose network namespace receives the pool local route. |
| `IPV6_EGRESS_CONTROL_AGENT_STALE_SECONDS` | No | `15` | Frontend sidecar heartbeat timeout. |
| `IPV6_EGRESS_CONTROL_POLL_SECONDS` | No | `2` | Sidecar control-queue polling interval. |
| `IPV6_EGRESS_CONTROL_VOLUME` | No | `sub2api-ipv6-egress-control` | Shared desired-state/status volume. |
| `HE_TUNNEL_INTERFACE` | No | `he-sub2api` | SIT interface name inside the shared application network namespace. |

See `.env.example` for all available options.

### 简易模式分组隔离

当 `RUN_MODE=simple` 时，可在 Compose 的 `.env` 内设置 `SIMPLE_MODE_GROUP_ISOLATION=true`，或在 YAML 中设置 `simple_mode.group_isolation: true`。已分组 API Key 使用实际路由分组内的可用账号，未分组 Key 使用未分组账号。空组会返回无可用账号。

开关默认关闭，可按原配置滚动升级。多实例共用 Redis 时，先升级所有网关和调度工作节点，再用相同配置重启这些节点。启用或回退开关时，应将上一次配置的节点从服务和调度任务中摘除，待重启后的调度快照或候选索引重建完成后接回流量。

### Account-scoped IPv6 egress (Linux only)

This mode requires a prefix routed to the Docker host by the provider or by a
Hurricane Electric Tunnel Broker tunnel. A single IPv6 address, an ordinary
SLAAC address, or an IPv6 proxy endpoint is not sufficient. Use `standalone`
deployment mode; multi-instance routing is intentionally rejected until
node-owned prefixes and account affinity exist.

Use exactly one network override:

- `docker-compose.ipv6-egress.yml` for a provider prefix already routed to the host.
- `docker-compose.ipv6-egress-he.yml` for a container-only HE 6in4 tunnel.

#### Native routed prefix

1. Set these values in `.env`:

   ```dotenv
   DEPLOYMENT_MODE=standalone
   IPV6_EGRESS_ALLOCATION_SECRET=<output of openssl rand -hex 32>
   IPV6_EGRESS_POOL_CIDR=<globally routed prefix, for example 2001:db8:100::/64>
   ```

2. Create the stack and its stable IPv6 Docker network:

   ```bash
   docker compose \
     -f docker-compose.local.yml \
     -f docker-compose.ipv6-egress.yml \
     up -d
   ```

3. Route the provider prefix to the application's fixed ULA next hop and add
   the pool as a local route in that container network namespace, then verify
   forwarding and container capabilities. The host needs `iproute2`, `sysctl`,
   `ping`, Docker, and `util-linux` (`nsenter`). Pass `.env` as the second
   argument; the parser imports only host IPv6 keys and never evaluates the
   file or loads application/database secrets:

   ```bash
   sudo ./ipv6-egress-host.sh apply .env
   sudo ./ipv6-egress-host.sh check .env
   ```

4. Enable **System Settings -> Feature Switches -> IPv6 Egress**. This is the
   persisted runtime switch; Compose only supplies the allocation secret and
   sidecar capability.
   Then open **Admin -> IPv6 Egress**. Use **Detect routed prefix** to prefill a
   locally observed routed CIDR (review it before saving), verify an account with
   **Probe exit**, and only then mark the pool as default. The
   default action stays unavailable when the Linux runtime, allocation secret,
   or feature switch is not ready.

The Docker network ULA is only a next hop. Account source addresses are kept in
PostgreSQL and bound per socket with `IPV6_FREEBIND`; the main application has
no `NET_ADMIN`. The host script also installs `local <pool> dev lo` inside the
application network namespace so response packets reach those free-bound
sockets. The host must restore both routes after Docker recreates the container
or bridge, or after a reboot. Persist `net.ipv6.conf.all.forwarding=1` through
the host's normal sysctl management.

#### Container-only Hurricane Electric sidecar

Create a regular tunnel at [Hurricane Electric Tunnel Broker](https://tunnelbroker.net/),
then start the application with the HE override:

```bash
docker compose \
  -f docker-compose.local.yml \
  -f docker-compose.ipv6-egress-he.yml \
  up -d --build
```

Enable **System Settings -> Feature Switches -> IPv6 Egress**, then
open **Admin -> IPv6 Egress -> HE Tunnel** to save and apply the tunnel. The
main application remains unprivileged. A separate sidecar joins the
application's network namespace and is the only container with `NET_ADMIN` and
`NET_RAW`; it does not use host networking, the host PID namespace, the Docker
socket, or host filesystem mounts.

The feature switch controls account routing and the HE sidecar as one runtime
switch. Turning it off makes explicit IPv6 routes fail closed, returns inherited
accounts to direct routing, and queues sidecar tunnel removal.

Copy the four distinct values from the HE tunnel detail page:

| HE field | Frontend field | Purpose |
| --- | --- | --- |
| Server IPv4 Address | HE Server IPv4 | Remote 6in4 endpoint |
| Client IPv6 Address | HE Client IPv6 /64 | Tunnel interface address |
| Server IPv6 Address | HE Server IPv6 | IPv6 default-route gateway |
| Routed /64 | HE Routed /64 or /48 | Account source-address pool |

The detect button deliberately excludes the Tunnel `/64`; use the separate
Routed `/64` shown by HE (or a locally installed route for that prefix) for the
account pool.

The frontend can also configure HE dynamic endpoint updates using the tunnel
ID, account username, and tunnel **update key**. The key is stored only in the
shared control volume and is never returned by the API.

6in4 still requires the Docker host's public IPv4 path and upstream firewall to
carry IP protocol 41. Ordinary TCP/UDP port forwarding and CGNAT cannot provide
that transport. The sidecar uses the container IPv4 as its local endpoint and
keeps protocol 41 traffic active through Docker NAT; if the host or provider
drops protocol 41, the frontend check fails closed with the sidecar error.

IPv6 mode is fail closed. Missing AAAA records, an unavailable prefix, a bind
failure, or a route failure returns an upstream error and never falls back to
the server IPv4. Existing `proxy_id` accounts continue using their external
proxy. Disable the administrator IPv6 switch (or remove this Compose override)
to roll inherited accounts back to direct routing; explicit `ipv6_pool` accounts
remain fail closed until their mode is changed.

Run the local source-address integration check with:

```bash
./tests/ipv6-egress-docker.sh
./tests/he-ipv6-tunnel-docker.sh
./tests/ipv6-egress-sidecar-docker.sh
```

The sidecar test builds a real SIT tunnel between containers, keeps the main
application container free of network capabilities, and verifies two
free-bound account source addresses through the routed prefix.

> **Note:** The `docker-deploy.sh` script automatically generates `JWT_SECRET`, `TOTP_ENCRYPTION_KEY`, and `POSTGRES_PASSWORD` for you.

For load-balanced replicas, follow [MULTI_INSTANCE.md](./MULTI_INSTANCE.md).

### Easy Migration (Local Directory Version)

When using `docker-compose.local.yml`, all data is stored in local directories, making migration simple:

```bash
# On source server: Stop services and create archive
cd /path/to/deployment
docker compose -f docker-compose.local.yml down
cd ..
tar czf sub2api-complete.tar.gz deployment/

# Transfer to new server
scp sub2api-complete.tar.gz user@new-server:/path/to/destination/

# On new server: Extract and start
tar xzf sub2api-complete.tar.gz
cd deployment/
docker compose -f docker-compose.local.yml up -d
```

Your entire deployment (configuration + data) is migrated!

---

## Gemini OAuth Configuration

Sub2API supports three methods to connect to Gemini:

### Method 1: Code Assist OAuth (Recommended for GCP Users)

**No configuration needed** - always uses the built-in Gemini CLI OAuth client (public).

1. Leave `GEMINI_OAUTH_CLIENT_ID` and `GEMINI_OAUTH_CLIENT_SECRET` empty
2. In the Admin UI, create a Gemini OAuth account and select **"Code Assist"** type
3. Complete the OAuth flow in your browser

> Note: Even if you configure `GEMINI_OAUTH_CLIENT_ID` / `GEMINI_OAUTH_CLIENT_SECRET` for AI Studio OAuth,
> Code Assist OAuth will still use the built-in Gemini CLI client.

**Requirements:**
- Google account with access to Google Cloud Platform
- A GCP project (auto-detected or manually specified)

**How to get Project ID (if auto-detection fails):**
1. Go to [Google Cloud Console](https://console.cloud.google.com/)
2. Click the project dropdown at the top of the page
3. Copy the Project ID (not the project name) from the list
4. Common formats: `my-project-123456` or `cloud-ai-companion-xxxxx`

### Method 2: AI Studio OAuth (For Regular Google Accounts)

Requires your own OAuth client credentials.

**Step 1: Create OAuth Client in Google Cloud Console**

1. Go to [Google Cloud Console - Credentials](https://console.cloud.google.com/apis/credentials)
2. Create a new project or select an existing one
3. **Enable the Generative Language API:**
   - Go to "APIs & Services" → "Library"
   - Search for "Generative Language API"
   - Click "Enable"
4. **Configure OAuth Consent Screen** (if not done):
   - Go to "APIs & Services" → "OAuth consent screen"
   - Choose "External" user type
   - Fill in app name, user support email, developer contact
   - Add scopes: `https://www.googleapis.com/auth/generative-language.retriever` (and optionally `https://www.googleapis.com/auth/cloud-platform`)
   - Add test users (your Google account email)
5. **Create OAuth 2.0 credentials:**
   - Go to "APIs & Services" → "Credentials"
   - Click "Create Credentials" → "OAuth client ID"
   - Application type: **Web application** (or **Desktop app**)
   - Name: e.g., "Sub2API Gemini"
   - Authorized redirect URIs: Add `http://localhost:1455/auth/callback`
6. Copy the **Client ID** and **Client Secret**
7. **⚠️ Publish to Production (IMPORTANT):**
   - Go to "APIs & Services" → "OAuth consent screen"
   - Click "PUBLISH APP" to move from Testing to Production
   - **Testing mode limitations:**
     - Only manually added test users can authenticate (max 100 users)
     - Refresh tokens expire after 7 days
     - Users must be re-added periodically
   - **Production mode:** Any Google user can authenticate, tokens don't expire
   - Note: For sensitive scopes, Google may require verification (demo video, privacy policy)

**Step 2: Configure Environment Variables**

```bash
GEMINI_OAUTH_CLIENT_ID=your-client-id.apps.googleusercontent.com
GEMINI_OAUTH_CLIENT_SECRET=GOCSPX-your-client-secret

# 可选：如需使用 Gemini CLI 内置 OAuth Client（Code Assist / Google One）
# 安全说明：本仓库不会内置该 client_secret，请在运行环境通过环境变量注入。
# GEMINI_CLI_OAUTH_CLIENT_SECRET=GOCSPX-your-built-in-secret
```

**Step 3: Create Account in Admin UI**

1. Create a Gemini OAuth account and select **"AI Studio"** type
2. Complete the OAuth flow
   - After consent, your browser will be redirected to `http://localhost:1455/auth/callback?code=...&state=...`
   - Copy the full callback URL (recommended) or just the `code` and paste it back into the Admin UI

### Method 3: API Key (Simplest)

1. Go to [Google AI Studio](https://aistudio.google.com/app/apikey)
2. Click "Create API key"
3. In Admin UI, create a Gemini **API Key** account
4. Paste your API key (starts with `AIza...`)

### Comparison Table

| Feature | Code Assist OAuth | AI Studio OAuth | API Key |
|---------|-------------------|-----------------|---------|
| Setup Complexity | Easy (no config) | Medium (OAuth client) | Easy |
| GCP Project Required | Yes | No | No |
| Custom OAuth Client | No (built-in) | Yes (required) | N/A |
| Rate Limits | GCP quota | Standard | Standard |
| Best For | GCP developers | Regular users needing OAuth | Quick testing |

---

## Binary Installation

For production servers using systemd.

### One-Line Installation

```bash
curl -fsSL https://raw.githubusercontent.com/DR-lin-eng/sub2api-no2api/main/deploy/install.sh -o sub2api-install.sh && chmod 700 sub2api-install.sh
# Review the downloaded installer before granting root access.
sudo bash ./sub2api-install.sh
```

### Manual Installation

1. Download the latest release from [GitHub Releases](https://github.com/DR-lin-eng/sub2api-no2api/releases)
2. Extract and copy the binary to `/opt/sub2api/`
3. Copy `sub2api.service` to `/etc/systemd/system/`
4. Run:
   ```bash
   sudo systemctl daemon-reload
   sudo systemctl enable sub2api
   sudo systemctl start sub2api
   ```
5. Open the Setup Wizard in your browser to complete configuration

### Commands

```bash
# Install
sudo ./install.sh

# Upgrade
sudo ./install.sh upgrade

# Uninstall
sudo ./install.sh uninstall
```

### Service Management

```bash
# Start the service
sudo systemctl start sub2api

# Stop the service
sudo systemctl stop sub2api

# Restart the service
sudo systemctl restart sub2api

# Check status
sudo systemctl status sub2api

# View logs
sudo journalctl -u sub2api -f

# Enable auto-start on boot
sudo systemctl enable sub2api
```

### Configuration

#### Server Address and Port

During installation, you will be prompted to configure the server listen address and port. These settings are stored in the systemd service file as environment variables.

To change after installation:

1. Edit the systemd service:
   ```bash
   sudo systemctl edit sub2api
   ```

2. Add or modify:
   ```ini
   [Service]
   Environment=SERVER_HOST=0.0.0.0
   Environment=SERVER_PORT=3000
   ```

3. Reload and restart:
   ```bash
   sudo systemctl daemon-reload
   sudo systemctl restart sub2api
   ```

#### Gemini OAuth Configuration

If you need to use AI Studio OAuth for Gemini accounts, add the OAuth client credentials to the systemd service file:

1. Edit the service file:
   ```bash
   sudo nano /etc/systemd/system/sub2api.service
   ```

2. Add your OAuth credentials in the `[Service]` section (after the existing `Environment=` lines):
   ```ini
   Environment=GEMINI_OAUTH_CLIENT_ID=your-client-id.apps.googleusercontent.com
   Environment=GEMINI_OAUTH_CLIENT_SECRET=GOCSPX-your-client-secret
   ```

   如需使用“内置 Gemini CLI OAuth Client”（Code Assist / Google One），还需要注入：
   ```ini
   Environment=GEMINI_CLI_OAUTH_CLIENT_SECRET=GOCSPX-your-built-in-secret
   ```

3. Reload and restart:
   ```bash
   sudo systemctl daemon-reload
   sudo systemctl restart sub2api
   ```

> **Note:** Code Assist OAuth does not require any configuration - it uses the built-in Gemini CLI client.
> See the [Gemini OAuth Configuration](#gemini-oauth-configuration) section above for detailed setup instructions.

#### Application Configuration

The main config file is at `/etc/sub2api/config.yaml` (created by Setup Wizard).

### Prerequisites

- Linux server (Ubuntu 20.04+, Debian 11+, CentOS 8+, etc.)
- PostgreSQL 14+
- Redis 6+
- systemd

### Directory Structure

```
/opt/sub2api/
├── sub2api              # Main binary
├── sub2api.backup       # Backup (after upgrade)
└── data/                # Runtime data

/etc/sub2api/
└── config.yaml          # Configuration file
```

---

## Troubleshooting

### Docker

For **local directory version**:

```bash
# Check container status
docker compose -f docker-compose.local.yml ps

# View detailed logs
docker compose -f docker-compose.local.yml logs --tail=100 sub2api

# Check database connection
docker compose -f docker-compose.local.yml exec postgres pg_isready

# Check Redis connection
docker compose -f docker-compose.local.yml exec redis redis-cli ping

# Restart all services
docker compose -f docker-compose.local.yml restart

# Check data directories
ls -la data/ postgres_data/
```

For **named volumes version**:

```bash
# Check container status
docker compose ps

# View detailed logs
docker compose logs --tail=100 sub2api

# Check database connection
docker compose exec postgres pg_isready

# Check Redis connection
docker compose exec redis redis-cli ping

# Restart all services
docker compose restart
```

### Binary Install

```bash
# Check service status
sudo systemctl status sub2api

# View recent logs
sudo journalctl -u sub2api -n 50

# Check config file
sudo cat /etc/sub2api/config.yaml

# Check PostgreSQL
sudo systemctl status postgresql

# Check Redis
sudo systemctl status redis
```

### Common Issues

1. **Port already in use**: Change `SERVER_PORT` in `.env` or systemd config
2. **Database connection failed**: Check PostgreSQL is running and credentials are correct
3. **Redis connection failed**: Check Redis is running and password is correct
4. **Permission denied**: Ensure proper file ownership for binary install

---

## TLS Fingerprint Configuration

Sub2API supports opt-in, account-scoped TLS fingerprint simulation for Claude Code and OpenAI/Codex OAuth upstreams.

> **💡 Tip:** Visit **[tls.sub2api.org](https://tls.sub2api.org/)** to get TLS fingerprint information for different devices and browsers.

### Default Behavior

- Built-in Claude profile simulates the Node.js/Claude Code transport
- Built-in OpenAI profile follows the Codex Rustls aws-lc-rs provider parameters
- JA3 Hash: `1a28e69016765d92e3b381168d68922c`
- JA4: `t13d5911h1_a33745022dd6_1f22a2ca17c4`
- Unbound OpenAI/Codex accounts receive a stable pseudo-random wire variant per account ID;
  repeated requests and WebSocket reconnects for one account reuse the same variant. An explicit
  profile binding remains the base family but still derives a distinct OpenAI OAuth account variant.
  The persisted JWT secret HMAC-scopes variant seeds and is never sent in ClientHello.

### Configuration

```yaml
gateway:
  tls_fingerprint:
    enabled: true  # Global switch
    profiles:
      # Simple profile (uses default cipher suites)
      profile_1:
        name: "Profile 1"

      # Profile with custom cipher suites (use compact array format)
      profile_2:
        name: "Profile 2"
        cipher_suites: [4866, 4867, 4865, 49199, 49195, 49200, 49196]
        curves: [29, 23, 24]
        point_formats: 0

      # Another custom profile
      profile_3:
        name: "Profile 3"
        cipher_suites: [4865, 4866, 4867, 49199, 49200]
        curves: [29, 23, 24, 25]
```

### Profile Fields

| Field | Type | Description |
|-------|------|-------------|
| `name` | string | Display name (required) |
| `cipher_suites` | []uint16 | Cipher suites in decimal. Empty = default |
| `curves` | []uint16 | Elliptic curves in decimal. Empty = default |
| `point_formats` | []uint16 | EC point formats. Empty = default |

### Common Values Reference

**Cipher Suites (TLS 1.3):** `4865` (AES_128_GCM), `4866` (AES_256_GCM), `4867` (CHACHA20)

**Cipher Suites (TLS 1.2):** `49195`, `49196`, `49199`, `49200` (ECDHE variants)

**Curves:** `29` (X25519), `23` (P-256), `24` (P-384), `25` (P-521)

OpenAI/Codex's built-in profile describes `h2` and `http/1.1` ALPN. The HTTP upstream uTLS
adapter uses an HTTP/1.1-only copy because Go's standard HTTP/2 adapter requires a concrete
`*tls.Conn`, while uTLS returns `*utls.UConn`; WebSocket upgrades use the same HTTP/1.1 copy.
Rustls randomizes ClientHello extension order per handshake, so this feature guarantees stable
provider parameters and account isolation, not a byte-identical cross-platform JA3 hash.

### Claude CLI 兼容版本

`SUB2API_CLAUDE_CLI_VERSION` 可选，默认空值保留内置版本；只接受不低于内置 pin 的稳定三段版本。进程启动时解析一次，修改或移除后重新创建应用容器。数据库和账号配置格式保持不变。

## OAuth Images 主控模型

OAuth Images 请求通过 Responses 文本主控调用 `image_generation`；默认主控为 `gpt-5.6-luna`。`SUB2API_IMAGES_MAIN_MODEL` 可覆盖主控，图片工具内的 Flare、Sunburst 等模型保持所选值，已提供文本主控的 Responses 请求保持原值。

Compose 用户修改 `.env` 后，在部署目录执行 `docker compose up -d sub2api`，使容器重新创建并加载环境变量。已有 Compose 文件也需加入该变量的 environment 转发；四个当前 Compose 示例均已接线。二进制部署在服务环境中设置该变量并重启进程。

显式账号映射或分组白名单需按需加入新图片模型；升级不会自动扩大这些权限。默认图片模型仍为 `gpt-image-2`。本批未新增数据库迁移，价格覆盖继续按现有分组、渠道和价格目录优先级处理。

### Gemini 同账号重试

`gateway.max_same_account_retries_gemini`（环境变量 `GATEWAY_MAX_SAME_ACCOUNT_RETRIES_GEMINI`）控制原生 Gemini、Claude 和 Chat 兼容转发的同账号重试次数，不包含首次请求。默认 4、范围 0–10；0 立即进入既有换号/错误处理。签名历史降级最多两次，独立于瞬时重试预算；滚动升级期间保持默认值，全部节点升级后再调整。

管理 MCP 默认关闭；设置 `MCP_PUBLIC_URL` 前先阅读 [启用与升级回退说明](../docs/MANAGEMENT_MCP.md)。

源码构建的 Vue/词表类型图使用 4 GiB Node build heap，构建环境需为 Go、Node 和系统保留足够内存。
可用 `docker build --build-arg NODE_BUILD_OPTIONS=--max-old-space-size=4096 .` 显式设置；该参数仅用于前端编译。

两个已部署站点之间的搬迁和选择性合并可从管理后台「站点迁移」或容器内 `/app/sub2api migrate` 发起。网页迁移到私网时，在发起站设置 `SITE_MIGRATION_PRIVATE_PEERS` 指定对方的完整来源（含协议和端口），见[双站迁移手册](../docs/SITE_MIGRATION.md)。

### 2026-12-07 同步的启用顺序

`GATEWAY_COMPOSITE_ACCOUNT_POOLS_ENABLED` 与 `PAYMENT_LATE_SUCCESS_RECOVERY_ENABLED` 默认 `false`；全部网关、支付 worker 升级后再启用。`GATEWAY_UPSTREAM_GZIP_REQUEST_HOSTS` 默认空值，仅填写确认接受 gzip JSON 的主机名（支持 `*.example.com`）；账号级 `extra.codex_request_compression_enabled` 复用本站默认开启的 Codex zstd 与原有编码恢复规则。当前四份应用 Compose 示例转发这三个启动变量，修改 `.env` 后需重建应用容器。

新增迁移仅放宽平台约束并并发增加索引；创建 Ollama Cloud 数据前先升级所有读写节点。回退先关闭新开关并停用新平台数据，保留向前迁移；详细范围和混合版本限制见[本次审查](../docs/reviews/upstream-sync-20261207/README.md)。

## 视频理解

原片保留在调用方时，使用原生 Responses 的客户端模式。若实例不允许暂存 MP4，在配置文件中设 `gateway.codex_video_read_staging_disabled: true`。服务端兼容模式默认关闭，多实例启用前请先配置会话亲和。参见[视频理解](../docs/VIDEO_UNDERSTANDING.md)。

### 异步图片任务结果保留

配置文件顶层的 `image_task_result_ttl_seconds` 或环境变量 `IMAGE_TASK_RESULT_TTL_SECONDS` 控制成功和失败结果的保留时间，默认 86400 秒。该值独立于对象存储链接有效期。滚动升级和回退前先停止新建异步任务，等待旧节点的执行和上传结束。详见[异步图片任务](../docs/ASYNC_IMAGE_TASKS.md)。
