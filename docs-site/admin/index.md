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
| `admin.read` | 常规非敏感读取。特定接口和资源策略要求更精确的权限 |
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

## 限定资源与轮换

允许来源可填固定 IP 或 CIDR。启用资源范围时，同一条规则内的分组、平台和账号类型需要同时满足，多条规则之间任意一条符合即可。空规则集不匹配资源。未分组账号需单独指定。共享账号的改动会影响它归属的其他组。

- 资源限制下，账号列表和分组列表由服务端过滤后分页。提交一组账号 ID 时，只要存在不匹配的资源，整个受限批次可能被拒绝。后台部分资源还需要精确的权限名称。
- `ADMIN_API_KEY_IP_NOT_ALLOWED` 查实际来源地址与代理配置。`ADMIN_API_KEY_RESOURCE_SCOPE` 查目标资源或该操作是否在支持范围内。不要为修正单个 403 直接打开全权模式。
- 编辑权限不会改变原密钥值。提交 scope 时保留需要的完整清单。轮换操作会更换密钥，先核对所有消费者，更新后验证只读请求和旧值失效。需要并行切换时可新建等范围的独立 Key，确认新调用方正常后撤销旧 Key。
- 全权兼容模式仍有专用权限和仅限管理员会话的边界，会使已有资源策略暂不生效。客服消息、迁移、读取卡密、导出与密钥管理要按各自要求确认。

## 只读巡检与模型同步

<DocShot name="filters" width="1232" height="655" caption="账号列表里的平台、类型、分组、额度和状态筛选。脚本需要快速获取调度状态时可用 lite=1。" />

在本地受控终端设置 `ADMIN_API_KEY`，先给专门的 `admin.accounts.read` 权限。以下读取紧凑列表，不带账号完整凭据。按 `data.items` 和分页数据继续查询。`lite=1` 省略详细额度、窗口费用和最近一小时统计；不要把未返回的指标当成 0。

```bash
curl -fsS 'https://api.example.com/api/v1/admin/accounts?lite=1&page=1&page_size=20&platform=openai' \
  -H "x-api-key: $ADMIN_API_KEY"
```

`oauth_quota` 可按已持久化快照筛选 `has_quota`、`exhausted`、`with_reset`、`5h_exhausted` 或 `7d_exhausted`，未上报的账号可能不在任一结果中。读取[降智或 401 诊断](/admin/quality#只读查询异常账号)需额外核实接口支持的资源范围。查询[结算积压](/admin/capacity#queue)则用独立的运维权限。

若要**实际更新**账号的模型清单，`POST /api/v1/admin/accounts/models/sync-upstream-batch` 接收 `{"account_ids":[12,15]}`，每次 1–100 个正整数 ID，重复项去重。给调用方相应账号写权限，先用隔离账号，核对 `total`、`success`、`failed`、`skipped` 和逐条 `results`。成功的新增映射已落库，即使同批有失败也需逐个复核。[操作与重试说明](/admin/account-operations)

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

站内教程可直接查看[外部支付入账](/develop/payments)、[嵌入页验证](/develop/embed)、[管理 MCP](/develop/mcp) 和 [OAuth2 授权](/develop/oauth2)。下列为仓库里的完整协议文档。

- [Admin API 调用文档](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/ADMIN_API.md)
- [支付集成 API](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/ADMIN_PAYMENT_INTEGRATION_API.md)
- [虚拟货币收款配置图解](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/crypto-payment/README.md)
- [Management MCP](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/MANAGEMENT_MCP.md)
- [OAuth2 Provider](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/OAUTH2_PROVIDER.md)
