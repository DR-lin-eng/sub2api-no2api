# Admin API

Admin API 面向站点管理员，用于以程序方式管理用户、上游账号、分组、系统设置和运维数据。它与网关 API 使用不同的前缀和凭据。

要在网页上配置网关，请从[管理员入门](/admin/start)、[厂商接入](/admin/providers/)或[渠道配置](/admin/channels)开始。本页介绍自动化工具如何调用管理接口。

## 基础信息

| 项 | 值 |
| --- | --- |
| 前缀 | `https://api.example.com/api/v1/admin` |
| 机器调用 | `x-api-key: <admin-api-key>` |
| 管理页面会话 | `Authorization: Bearer <admin-jwt>` |
| 请求体 | `Content-Type: application/json` |

::: warning Admin API Key 不是网关 API Key
Admin API Key 以 `admin-` 开头，在「系统设置 → 安全与认证」创建，用于 `/api/v1/admin`。用户的网关 API Key 不能调用管理接口。复制命令前请独立核实域名，避免将管理员凭证发给陌生的示例地址。
:::

## 创建 Admin API Key

1. 用管理员账号登录站点。
2. 进入「系统设置 → 安全与认证 → 管理员 API Key 权限控制」。
3. 填写用途和有效期，按需选择权限。只读账号巡检可先用 `admin.accounts.read`，无需勾选全部只读。
4. 创建后立即保存完整 Key。仅在创建或轮换时显示新值。按环境分别维护，避免把密钥放进浏览器脚本或 Git。

<DocShot name="admin-key" width="1652" height="1306" caption="按集成选择权限。在下方还可以限定来源 IP 与资源范围。" />

可以填写允许的 IP 或 CIDR，先确认调用程序的实际出口。启用资源限制后，部分资源要求该类的精确权限，空规则集合不匹配任何资源。若出现 403，依次核对来源 IP、权限、资源范围和接口是否只接受管理员会话。

## 权限范围

按最小权限授予。读权限不包含写权限，写权限也不包含读权限。

| Scope | 允许的操作 |
| --- | --- |
| `admin.read` | 所有非敏感的读取请求 |
| `admin.write` | 未划分到专属资源的写入请求 |
| `admin.users.read` / `admin.users.write` | 用户管理 |
| `admin.accounts.read` / `admin.accounts.write` | 上游账号管理 |
| `admin.settings.read` / `admin.settings.write` | 系统设置 |
| `admin.backups.read` / `admin.backups.write` | 备份 |
| `admin.system.read` / `admin.system.write` | 系统状态与生命周期 |
| `admin.audit.read` / `admin.audit.write` | 审计日志 |
| `admin.ops.read` / `admin.ops.write` | 运维监控 |
| `admin.redeem.secrets` | 读取明文卡密，需要单独勾选 |

站点迁移还需专用的 `admin.migration.*` 权限，按[迁移页](/admin/maintenance)列出的具体方向和范围选择。部分敏感操作只允许完整管理员 JWT 会话执行，包括导出账号或代理数据、获取备份下载链接和创建、编辑、轮换或撤销管理员密钥。

## 调用示例

读取用户通常需要 `admin.users.read` 或 `admin.read`。请先在本地终端设置 `ADMIN_API_KEY`，并将示例 ID 换为测试用户 ID。

```bash
curl -sS "https://api.example.com/api/v1/admin/users/123" \
  -H "x-api-key: $ADMIN_API_KEY"
```

下面的写操作需要 `admin.users.write`，会给用户增加余额。仅在测试站点确认用户 ID 和金额后执行。同一笔操作重试使用相同的 `Idempotency-Key`，不同操作要换新值。

```bash
curl -sS -X POST "https://api.example.com/api/v1/admin/users/123/balance" \
  -H "x-api-key: $ADMIN_API_KEY" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: balance-adjust-order-123" \
  -d '{"balance": 10, "operation": "add", "notes": "order 123"}'
```

## 响应结构

管理接口的常规 JSON 响应中，`code` 为 `0` 表示成功，业务数据位于 `data` 字段。

```json
{
  "code": 0,
  "message": "success",
  "data": {}
}
```

## 相关文档

- [Admin API 调用文档](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/ADMIN_API.md)
- [支付集成 API](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/ADMIN_PAYMENT_INTEGRATION_API.md)
- [虚拟货币收款配置图解](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/crypto-payment/README.md)
- [Management MCP](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/MANAGEMENT_MCP.md)
- [OAuth2 Provider](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/OAUTH2_PROVIDER.md)
