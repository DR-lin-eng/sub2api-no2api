# Admin API 调用文档

本文档说明如何使用管理员 JWT 或 scoped Admin API Key 调用 Sub2API 管理接口，并介绍 Admin API Key 的创建、权限范围、轮换和撤销方式。

## 基础信息

- 基础地址：`https://<your-domain>`
- Admin API 前缀：`/api/v1/admin`
- 账号列表 `GET /api/v1/admin/accounts` 支持 `oauth_quota` 筛选：`exhausted`（兼容值，任一 OAuth 窗口满额）、`has_quota`（有已知额度且当前没有满额窗口）、`with_reset`（OpenAI OAuth 有可用重置次数）、`5h_exhausted` 和 `7d_exhausted`（OpenAI OAuth 对应窗口满额）。筛选在数据库分页前检查已持久化快照；有效重置时间已过去的窗口按已重置处理，缺少快照或无法确认窗口的账号不会被误判为有额度或满额。
- 账号列表传 `lite=1` 时返回紧凑行 `AccountListLiteItem`（id、name、platform、type、status、error_message、schedulable、scheduling_disabled_reason、temp_unschedulable_reason、concurrency、priority、current_concurrency、group_ids、parent_account_id），不含 credentials/extra，并跳过窗口费用、会话、RPM、调度分、最近一小时用量、CPA 容量和影子母账号补全；ETag 以 `"lite-` 前缀与完整列表区分。默认请求不变；全选 ID 和状态诊断使用该模式。
- JSON 请求头：`Content-Type: application/json`
- 机器调用认证头：`x-api-key: <admin-api-key>`
- 管理员页面调用：`Authorization: Bearer <admin-jwt>`

Admin API Key 适合服务间调用。管理员 JWT 适合浏览器管理页面和需要交互式 TOTP step-up 的操作。

## 创建 Admin API Key

首次创建建议在管理页面完成：

1. 使用管理员账号登录。
2. 进入“系统设置 -> 安全”。
3. 输入 Key 名称和有效期。
4. 勾选需要的权限范围。
5. 创建后立即保存完整 Key。

完整 Key 只会在创建或轮换时显示一次。服务端仅保存 SHA-256 摘要、前缀、后四位和权限元数据。

也可以使用管理员 JWT 调用创建接口：

```bash
BASE="https://<your-domain>"
ADMIN_JWT="<admin-jwt>"

curl -X POST "${BASE}/api/v1/admin/settings/admin-api-keys" \
  -H "Authorization: Bearer ${ADMIN_JWT}" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "只读运维",
    "scopes": ["admin.read", "admin.ops.read"],
    "expires_at": "2026-12-31T23:59:59Z"
  }'
```

创建成功返回 `201`：

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "key": "admin-<仅显示一次的完整密钥>",
    "metadata": {
      "id": "<key-id>",
      "name": "只读运维",
      "key_prefix": "admin-abcd",
      "last_four": "1234",
      "scopes": ["admin.read", "admin.ops.read"],
      "status": "active",
      "expires_at": "2026-12-31T23:59:59Z"
    }
  }
}
```

不要把返回的完整 Key 写入日志、URL、前端代码或 Git 仓库。

## 权限范围

账号质量诊断接口详见[降智账号 API](ACCOUNT_QUALITY_DEGRADED_ACCOUNTS_API.md)。`GET /api/v1/admin/account-quality/degraded-accounts` 需要 `admin.accounts.read` scope（或管理员 JWT 对应的 `accounts.manage` 权限），返回降智 OAuth 账号的 `email`、`account_id`，并在数据项中保留上游 401（`http_status: 401`）。

| Scope | 允许的操作 |
| --- | --- |
| `admin.read` | 所有非敏感 Admin GET/HEAD/OPTIONS 请求 |
| `admin.write` | 未划分到专属资源的 Admin POST/PUT/PATCH/DELETE 请求 |
| `admin.redeem.secrets` | 显式允许读取明文卡密、按卡密搜索和导出；生成/创建并兑换还需原写权限 |
| `admin.users.read` | 用户管理读取接口 |
| `admin.users.write` | 用户管理写入接口 |
| `admin.accounts.read` | 上游账号管理读取接口 |
| `admin.claude.resets.read` | 仅查询 `GET /api/v1/admin/accounts/:id/claude/reset-credits`，受账号资源范围约束，不授予兑换或其他账号读取权限 |
| `admin.accounts.write` | 上游账号管理写入接口 |
| `admin.settings.read` | 系统设置读取和 Admin API Key 列表 |
| `admin.settings.write` | 系统设置修改；不包含管理员密钥管理 |
| `admin.backups.read` | 备份元数据读取，不包含下载链接 |
| `admin.backups.write` | 备份创建、恢复和删除 |
| `admin.system.read` | 系统状态和版本读取 |
| `admin.system.write` | 系统生命周期操作 |
| `admin.audit.read` | 审计日志读取 |
| `admin.audit.write` | 审计日志管理操作 |
| `admin.ops.read` | 运维监控读取 |
| `admin.ops.write` | 运维规则、告警和配置修改 |

读权限不会自动授予写权限，写权限也不会自动授予读权限。需要完整访问时必须同时授予对应的 read 和 write scope。

卡密权限独立于 `admin.read` 和 `admin.write`，必须明确勾选 `admin.redeem.secrets`。没有该权限时，兑换码列表、详情、过期操作返回值和用户余额历史的 `code` 返回 `********`，支付订单的 `recharge_code` 被清空，支付审计中的对应卡密也会脱敏；非空卡密搜索、导出、生成和创建并兑换返回 `403`。生成和创建并兑换同时需要原有的 `admin.write`。普通只读密钥仍可读取脱敏列表和其他已授权数据。

现有软件需要明文卡密时，在“系统设置 -> 安全”编辑原密钥，保留已有 scope 并增加“读取卡密”即可；不需要创建或轮换密钥，调用方的 `x-api-key` 值保持不变。完整管理员 JWT 会话保留原有卡密访问规则。权限检查先于幂等响应缓存，撤权后不能重放旧缓存取得卡密。

以下敏感读取无论授予什么 scope 都不允许 Admin API Key 调用：

- `GET /api/v1/admin/accounts/data`
- `GET /api/v1/admin/proxies/data`
- `GET /api/v1/admin/backups/:id/download-url`

这些操作必须使用管理员 JWT，并通过接口要求的 TOTP step-up。

管理员密钥的创建、编辑、轮换、撤销，以及旧版密钥的重新生成和删除，只允许完整管理员的 JWT 会话调用。机器密钥不能管理自身或其他密钥，无论其 scope 或 step-up 开关状态如何；仅含脱敏元数据的列表/状态读取保留原 scope 规则。

### 全权兼容模式

需要覆盖所有机器 Key 可用接口的旧自动化，可以在 scoped Key 上开启 `full_access`。开启必须同时提交 `"confirm_full_access": true`，并经过与迁移授权相同的 step-up；未确认返回 `400`。已开启的 Key 后续编辑不需要重复确认。新建 Key 和升级前已有 Key 默认 `full_access: false`，行为不变。

```json
{"name": "legacy-automation", "scopes": ["admin.read"], "full_access": true, "confirm_full_access": true}
```

全权模式只跳过普通 read/write 资源族 scope 匹配；上面列出的敏感读取、客服聊天、站点迁移（仍需 `admin.migration.*`）、卡密明文（仍需 `admin.redeem.secrets`）以及仅限管理员 JWT 的操作继续拒绝。旧版 `legacy` 密钥不能开启全权模式。

### 资源范围与来源 IP

scoped Key 可以附加两项限制，创建和编辑接口都接受；不提交时行为与之前完全一致。修改这两项需要 step-up。旧版 `legacy` 密钥不支持。

```json
{
  "name": "team-a-automation",
  "scopes": ["admin.accounts.read", "admin.accounts.write"],
  "allowed_ips": ["203.0.113.10", "198.51.100.0/24"],
  "resource_policy": {
    "rules": [
      {"group_ids": [12, 15], "platforms": ["openai"], "account_types": ["oauth"]},
      {"include_ungrouped": true, "platforms": ["anthropic"]}
    ]
  }
}
```

- `allowed_ips`：IP 或 CIDR，最多 100 条；为空表示不限制。来源地址不匹配返回 `403 ADMIN_API_KEY_IP_NOT_ALLOWED`。
- `resource_policy`：省略或 `null` 表示不限制资源。编辑时提交 `null` 可移除策略。`{"rules": []}` 是合法策略，但不匹配任何资源。
- 一条规则内的分组、平台、账号类型必须同时满足；多条规则之间取“或”，不会跨规则拼接条件。`platforms`、`account_types` 为空表示不限。
- `all_groups` 覆盖现有和将来的所有分组，但不包含未分组账号；未分组账号必须显式设置 `include_ungrouped`。
- 账号属于多个分组时，只要其中一个分组在规则内即可操作。修改或删除共享账号会影响它所在的所有分组，签发规则时需要考虑这一点。

带资源策略的 Key 先通过上面的 scope 检查，再按下列规则判定；不满足返回 `403 ADMIN_API_KEY_RESOURCE_SCOPE`（账号不存在与无权访问返回相同结果）：

| 请求 | 判定 |
| --- | --- |
| `GET /accounts`、`GET /groups`、`GET /groups/all` | 在数据库查询中过滤，分页和总数只包含规则内的资源 |
| `/accounts/:id` 及其子操作（测试、刷新、用量、统计、模型、调度开关、删除等） | 账号必须匹配某条规则 |
| `POST /accounts`、`PUT /accounts/:id` 修改分组或类型 | 变更后的平台、类型和全部目标分组必须落在同一条规则内。创建时自动补入的平台默认分组也参与校验 |
| 批量接口（`account_ids`） | 全部账号匹配才执行，否则整批拒绝，不会部分执行 |
| `POST /accounts/bulk-update` | 按筛选条件更新时只作用于规则内账号；带 `group_ids` 的批量改组被拒绝 |
| `GET /groups/:id`、`GET /groups/:id/models-list-candidates` | 分组必须在规则内 |
| 其他账号/分组路由（导入导出、CRS 同步、OAuth 授权引导、复制、影子账号、分组写入、分组统计与汇总等） | 拒绝 |
| 仪表盘、用量、代理、运维、账号巡检/质量及其余管理端路由 | 拒绝 |
| `/users`、`/settings`、`/backups`、`/system`、`/audit` | 仅当 Key 持有该资源族的精确 scope 时允许；`admin.read`/`admin.write` 不再覆盖 |

未登记的新路由默认拒绝。账号响应沿用现有格式，其中会包含该账号所属的其他分组名称。

`full_access` 开启时资源策略保留但不生效，关闭后恢复生效；`allowed_ips` 在两种模式下都生效。操作粒度沿用 read/write 资源族 scope，不提供上游的逐操作权限目录。

旧版单一 Admin API Key 默认保留 `admin.read`。完整管理员可直接编辑列表中的旧密钥权限和有效期，ID 为 `legacy`，原密钥值保持不变。权限元数据绑定该密钥的摘要；重新生成旧密钥后回到默认只读，不继承此前的额外授权。机器密钥仍不能编辑、轮换自身或管理其他密钥。

## 权限组与客服角色

分步操作见 [权限组与客服账号使用教程](PERMISSION_GROUPS.md)。配置和分配权限组仅限完整管理员；`settings.manage` 不开放权限组修改或管理员密钥管理。

管理员账号除内置 `admin` 角色外，还可以使用设置中的“权限组”配置自定义管理角色。权限组保存在 `settings.permission_groups`，角色 ID 会直接保存到用户的 `role` 字段；创建或编辑用户时选择权限组即可生效。自定义角色只能访问被授予的权限，未列入权限目录的 Admin 路由默认拒绝；前端导航隐藏只是体验层，后端中间件仍会逐路由校验。

内置权限组 `support`（显示名称“客服”）默认包含：

- `support.read`：查看在线客服会话、消息、未读数和素材。
- `support.write`：回复、处理、标记已读/未读、撤回消息以及上传客服资源。
- `users.read_basic`：查看客服资料弹窗所需的用户基本信息。

默认客服组不包含余额转账权限。余额转账需要额外授予 `support.balance_transfer`，该权限由后端单独保护。基本信息接口只返回明确白名单字段（用户 ID、邮箱、用户名、角色、状态、余额快照、并发/RPM 限制、备注、调度等级和时间字段），不会返回 API Key、身份绑定或通知收件人。

权限组配置接口：

- `GET /api/v1/admin/settings/permission-groups`：返回权限目录和当前权限组。
- `PUT /api/v1/admin/settings/permission-groups`：以完整列表替换权限组；内置客服组不能删除，权限必须来自返回的目录。
- `GET /api/v1/admin/users/permission-groups`：返回用户角色选择器使用的权限组列表。
- `GET /api/v1/admin/users/:id/basic`：返回客服资料弹窗使用的基本用户信息。

更新示例：

```bash
curl -X PUT "${BASE}/api/v1/admin/settings/permission-groups" \
  -H "Authorization: Bearer ${ADMIN_JWT}" \
  -H "Content-Type: application/json" \
  -d '{
    "groups": [
      {
        "id": "support",
        "name": "客服",
        "permissions": ["support.read", "support.write", "users.read_basic"],
        "built_in": true
      },
      {
        "id": "ops",
        "name": "运营只读",
        "permissions": ["dashboard.read"],
        "built_in": false
      }
    ]
  }'
```

## 使用 scoped Key 调用 Admin API

```bash
BASE="https://<your-domain>"
ADMIN_API_KEY="admin-<your-key>"
```

读取用户，需要 `admin.users.read` 或 `admin.read`：

```bash
curl -sS "${BASE}/api/v1/admin/users/123" \
  -H "x-api-key: ${ADMIN_API_KEY}"
```

调整余额，需要 `admin.users.write`：

```bash
curl -X POST "${BASE}/api/v1/admin/users/123/balance" \
  -H "x-api-key: ${ADMIN_API_KEY}" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: balance-adjust-order-123" \
  -d '{
    "balance": 10,
    "operation": "add",
    "notes": "order 123"
  }'
```

读取运维状态，需要 `admin.ops.read` 或 `admin.read`：

```bash
curl -sS "${BASE}/api/v1/admin/ops/concurrency" \
  -H "x-api-key: ${ADMIN_API_KEY}"
```

OAuth 账号套餐到期分布使用同一权限，按 `subscription_expires_at` 返回已到期、1/2/4/5/10/15/20/25 天及更长期限梯度；可选 `platform`、`group_id` 筛选：

```bash
curl -sS "${BASE}/api/v1/admin/ops/oauth-plan-expiry-distribution?platform=openai" \
  -H "x-api-key: ${ADMIN_API_KEY}"
```

## 按 OAuth 健康指标关闭调度

仓库附带的 `tools/disable_oauth_accounts.py` 会扫描 `type=oauth` 账号，并按最近一小时的账号统计判断：

- `avg_first_token_ms > 30000`；
- `success_rate < 0.60`（至少有 `--min-requests` 条请求，默认 1）；
- 账号返回的 OAuth 快照中，某个配额窗口达到 100% 且其重置时间仍有效。

脚本默认只预览；缺失 `hourly_usage` 时会中止并返回非零状态，不会把未知数据当成坏账号。它只将目标账号的 `schedulable` 设为 `false`，不会自动重新启用账号，也不会把 Admin API Key 写入文件或命令行参数。

```bash
export SUB2API_ADMIN_API_KEY='<admin-api-key>'

# 预览全部 OAuth 平台账号
python3 tools/disable_oauth_accounts.py --base-url "https://<your-domain>"

# 确认后执行；也可以加 --platform openai 只处理 OpenAI OAuth
python3 tools/disable_oauth_accounts.py --base-url "https://<your-domain>" --platform openai --apply
```

执行需要同时具备 `admin.accounts.read` 和 `admin.accounts.write`；旧版只读 Admin API Key 会被拒绝。脚本在本地按返回的快照和重置时间判定额度，不依赖远端筛选结果，也不需要读取或导出 OAuth 凭据。

管理面“账号巡检”使用同一套规则，接口如下：

- `GET /api/v1/admin/account-inspection`：读取设置、最近一次运行摘要和分页结果；支持 `status`、`type`、`search`、`page`、`page_size`。
- `PUT /api/v1/admin/account-inspection/settings`：保存自动开关、检查间隔和阈值。
- `POST /api/v1/admin/account-inspection/run`：按当前设置手动执行一次巡检。

自动 runner 默认关闭，需要管理员在页面开启；手动执行不依赖自动开关。`auto_disable` 开启时，异常且当前仍可调度的账号会通过现有调度快照同步路径批量停调。

## 网关 OAuth 错误策略

“网关服务 -> 网关韧性 -> 429 回避与 OAuth 熔断”使用以下接口：

- `GET /api/v1/admin/settings/rate-limit-429-cooldown`
- `PUT /api/v1/admin/settings/rate-limit-429-cooldown`

请求中的 `auto_disable_enabled` 默认 `false`，`auto_disable_threshold` 允许 `1-100`。
开启后只统计 OpenAI OAuth 账号的账号级 429 与 502；API Key 对接账号、请求级上游过载、
参数错误和客户端取消不计入。成功请求会清零连续计数。达到阈值后，服务将账号的
`schedulable` 持久设为 `false`，账号列表通过 `scheduling_disabled_reason` 显示触发阈值和
最后状态码。该账号若绑定多个分组，会从所有相关调度候选中移除。

`auto_disable_quota_check_enabled` 默认 `false`。开启后，达到失败阈值时会触发实时主
Codex 额度检查，而不会直接停调；只有上游明确返回限额状态，或主额度窗口已用比例达到
`100%`，才会关闭调度。额度查询失败、缺少可判定数据、尚有额度，或仅未知/辅助额度桶
达到上限时都不会关闭账号；连续计数保留，后续账号级 429/502 会再次检查。该检查只读取主额度，不查询
重置额度明细或服务端 token 活动。

`auto_enable_after_quota_reset_enabled` 与 `auto_enable_when_quota_available_enabled` 也默认
`false`。前者会在额度检查记录的主 Codex 重置倒计时结束后，由分钟级后台任务恢复账号；
后者会在管理端主动刷新额度且主 Codex bucket 明确仍有额度时立即恢复账号。两者只处理由
上述 OpenAI OAuth 失败熔断写入专用恢复标记的账号；管理员手工停调会清除该标记，因此不会被
后台恢复。OpenAI API Key 账号以及其它平台/账号类型不参与自动恢复。

“网关服务 -> 网关韧性 -> OAuth 401 自动清理”使用独立接口：

- `GET /api/v1/admin/settings/oauth-401-cleanup`
- `PUT /api/v1/admin/settings/oauth-401-cleanup`

该接口的 `enabled` 默认 `false`。开启后，网关已将请求发送到上游且收到 HTTP 401 时，
会自动软删除直接持有 OAuth 凭据的账号及其 Spark 影子账号，并清理调度快照以及
token、会话和统计缓存；已删除账号会留下短时进程内阻断，防止并发旧快照继续调度。
API Key、Setup Token 和不持有凭据的 Spark 影子账号不会
直接触发删除；影子账号的 401 继续使用原有父账号刷新冷却逻辑。

删除前仓储会在同一 PostgreSQL 事务中锁定账号，并比较收到 401 的完整
`credentials` JSONB（包括 `_token_version`）。如果请求期间账号已重新授权，比较失败会
保留新凭据，仅让当前失败请求切换账号。删除写入失败时，网关保留账号并回退到
原有 401 停调/冷却逻辑。多实例节点通过 scheduler outbox 同步删除结果；设置在各节点
最多经过约 5 秒缓存周期生效。

```bash
curl -X PUT "${BASE}/api/v1/admin/settings/rate-limit-429-cooldown" \
  -H "x-api-key: ${ADMIN_API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{
    "enabled": true,
    "cooldown_seconds": 5,
    "auto_disable_enabled": true,
    "auto_disable_threshold": 3,
    "auto_disable_quota_check_enabled": true,
    "auto_enable_after_quota_reset_enabled": true,
    "auto_enable_when_quota_available_enabled": true
  }'

curl -X PUT "${BASE}/api/v1/admin/settings/oauth-401-cleanup" \
  -H "x-api-key: ${ADMIN_API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"enabled":true}'
```

该操作需要 `admin.settings.write`。两个恢复开关关闭时，自动停调仍保持原有的人工恢复行为；
管理员在账号管理中单个或批量更新调度开关时，暂停原因、自动恢复标记和 Redis 连续失败计数会清除。

## Key 管理接口

### 查询列表

`GET /api/v1/admin/settings/admin-api-keys`

需要管理员 JWT，或具有 `admin.settings.read` / `admin.read` 的 Admin API Key。

```bash
curl -sS "${BASE}/api/v1/admin/settings/admin-api-keys" \
  -H "Authorization: Bearer ${ADMIN_JWT}"
```

返回值只包含脱敏信息，不包含完整 Key 或摘要。

### 编辑名称、权限和有效期

`PUT /api/v1/admin/settings/admin-api-keys/:id`

```bash
curl -X PUT "${BASE}/api/v1/admin/settings/admin-api-keys/<key-id>" \
  -H "Authorization: Bearer ${ADMIN_JWT}" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "用户只读同步",
    "scopes": ["admin.users.read"],
    "expires_at": "2027-01-31T00:00:00Z"
  }'
```

将 `expires_at` 设置为 `null` 可以取消有效期限制。

此接口只更新元数据，不改变密钥值。旧版密钥也可使用 `:id=legacy`。例如，向旧版只读密钥增加卡密读取权限时，保留完整 scope 列表：

```json
{
  "scopes": ["admin.read", "admin.redeem.secrets"]
}
```

`scopes` 是完整替换；编辑已有 scoped Key 时应一并保留原有授权。

### 轮换 Key

`POST /api/v1/admin/settings/admin-api-keys/:id/rotate`

```bash
curl -X POST "${BASE}/api/v1/admin/settings/admin-api-keys/<key-id>/rotate" \
  -H "Authorization: Bearer ${ADMIN_JWT}"
```

旧 Key 会立即失效，新 Key 只在本次响应的 `data.key` 中返回。

推荐轮换顺序：

1. 调用轮换接口获取新 Key。
2. 将新 Key 写入密钥管理系统。
3. 更新调用方配置并重启或热加载。
4. 使用只读接口验证新 Key。

### 撤销 Key

`DELETE /api/v1/admin/settings/admin-api-keys/:id`

```bash
curl -X DELETE "${BASE}/api/v1/admin/settings/admin-api-keys/<key-id>" \
  -H "Authorization: Bearer ${ADMIN_JWT}"
```

撤销后，使用该 Key 的后续请求返回 `401 INVALID_ADMIN_KEY`。

## 状态码与错误

| HTTP 状态码 | 错误码 | 说明 |
| --- | --- | --- |
| `401` | `UNAUTHORIZED` | 未提供认证信息 |
| `401` | `INVALID_ADMIN_KEY` | Key 不存在、已撤销或已过期 |
| `403` | `ADMIN_API_KEY_SCOPE_REQUIRED` | Key 缺少当前接口需要的 scope，或接口禁止机器 Key 调用 |
| `403` | `FORBIDDEN` | JWT 用户不是管理员 |
| `423` | `ADMIN_COMPLIANCE_ACK_REQUIRED` | 管理员尚未确认当前版本的部署与运营合规承诺 |

错误响应示例：

```json
{
  "code": "ADMIN_API_KEY_SCOPE_REQUIRED",
  "message": "Admin API key does not have permission for this operation"
}
```

## 安全建议

- 每个外部系统创建独立 Key，不要多人或多服务共享。
- 只授予实际需要的 scope，并设置合理的 `expires_at`。
- 将 Key 保存在 Vault、KMS 或部署平台的 Secret 中。
- 不要通过 query string 传递 Key。
- 不要在错误日志、审计 payload 或监控标签中记录完整 Key。
- 定期检查 `last_used_at`，撤销长期未使用的 Key。
- 对余额、兑换、支付回调等接口使用稳定的 `Idempotency-Key`。
- 对系统更新、备份恢复、凭证导出等高影响操作使用管理员 JWT 和 TOTP step-up。

支付集成的具体接口请参阅 [ADMIN_PAYMENT_INTEGRATION_API.md](./ADMIN_PAYMENT_INTEGRATION_API.md)。

## 机器密钥的面板限流

启用面板限流时，Admin API Key 按 Key ID 独立计算普通和重查询请求额度；机器密钥不继承“管理员豁免”。管理员 JWT 仍沿用现有豁免设置，Redis 失败处理保持原策略。资源级账户操作/IP 范围授权尚未随上游 #8319 整体导入，具体状态见 [同步审查](UPSTREAM_SYNC_20261026.md)。

站点迁移使用独立的迁入、迁出权限。`admin.migration.users.*` 允许普通用户的登录及可选额度，包含个人 API Key 时需显式授予 `admin.migration.userkeys.import` 或 `admin.migration.userkeys.export`。连接 HTTP 对端时，升级后新建或轮换的迁移 Key 会携带签发站公钥。签发方式、方向和操作步骤见[双站迁移](SITE_MIGRATION.md)。
