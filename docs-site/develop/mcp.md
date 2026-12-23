# 管理 MCP

让支持 **Streamable HTTP 和 OAuth** 的 AI 助手查询个人用量、查看分组或执行已授权的管理操作。推荐先选**个人范围、只读**，确认工具目录和数据归属，再评估写入权限。

## 在站点启用

默认关闭。管理员在部署目录的 `.env` 配置访问者实际使用的公开地址，确保原 Compose 文件将该变量传给应用。非容器部署可设置 `mcp.public_url`。全部后端节点升级后，再按原部署方式逐台加载新配置。

```dotenv
MCP_PUBLIC_URL=https://api.example.com/api/v1/mcp
```

使用站点根路径下的 `/api/v1/mcp`，不带尾斜杠、查询或片段。生产使用 HTTPS，本机开发允许回环 HTTP。不支持挂在其他路径前缀下。反代保留 `/api/v1/mcp`、`/api/v1/mcp/oauth/*`、下列发现端点及认证、Accept、MCP 协议头。前后端分离时核对前端公开地址和 Origin。

在本地终端只读检查两份发现文档。核对返回的资源地址与授权服务器，不能把根路径的[用户身份授权](/develop/oauth2)当成 MCP 的签发地址。

```bash
curl -fsS 'https://api.example.com/.well-known/oauth-protected-resource/api/v1/mcp'
curl -fsS 'https://api.example.com/.well-known/oauth-authorization-server/api/v1/mcp'
```

## 连接与授权

<DocShot name="mcp" width="1302" height="835" caption="从「MCP 接入」复制本实例的服务地址。下方列出自己的已授权应用并提供撤销操作。" />

1. 登录 `/settings/mcp`，复制服务地址。在客户端新增远程 MCP 服务。支持以下格式的客户端可以合并配置，其他客户端用相应的 URL 输入框。
2. 点击客户端的连接或登录。客户端发现授权服务、动态注册并生成 PKCE 参数。浏览器应打开本站 `/oauth/mcp/authorize`。核对站点、应用名称、返回域名和你准备授予的权限。应用名称由注册方提供。
3. 选择个人或管理员范围、只读或读写。即使是管理员，选择个人范围时也只有本人数据。管理员读写始终要求已开启 TOTP 并完成敏感操作验证。不要把浏览器 JWT、网关 Key 或管理员 Key 填到 MCP 凭据栏。
4. 授权成功后先用 `tools/list` 确认工具和参数，再查询个人资料或用量。只读授权不提供修改工具。

```json
{
  "mcpServers": {
    "sub2api": {"url": "https://api.example.com/api/v1/mcp"}
  }
}
```

## 工具与参数示例

| 目标 | 示例工具 |
| --- | --- |
| 个人资料、分组、密钥和用量 | `user_get_profile`、`user_list_groups`、`user_list_api_keys`、`user_list_usage` |
| 个人订阅与额度 | `user_get_subscription_summary`、`user_get_platform_quotas` |
| 管理员看板与运营 | `admin_get_dashboard`、`admin_get_ops_overview`、`admin_list_usage` |
| 管理员用户、分组、账号与订阅 | `admin_list_users`、`admin_list_groups`、`admin_list_accounts`、`admin_list_subscriptions` |

下列是 `tools/call` 的参数部分。路径资源放 `id`，筛选条件放 `query`，写入字段放 `body`。分页从 1 开始，每页最多 100 条。

```json
{
  "name":"user_list_usage",
  "arguments":{"query":{"page":1,"page_size":10,"timezone":"Asia/Shanghai"}}
}
```

工具结果的文本块内包含 `http_status` 和 `result`。业务失败还应检查 `isError`。一次请求只传一个 JSON-RPC 对象。结果过大时缩短时间或减少页大小。创建 Key、调整余额、分配与延长订阅等操作需要顶层 `idempotency_key`，同一次重试使用相同值和参数。新建 Key 的结果含新密钥，避免在共享对话中执行。

## 常见故障与撤销

| 现象 | 处理 |
| --- | --- |
| 503 或没有菜单 | 检查公开地址、是否已传入运行进程、各节点版本与站点模式 |
| 初次连接 401 | 查看客户端能否发现授权入口并完成 OAuth。授权时的 resource 要与配置一致 |
| GET 事件流或 DELETE 返回 405 | 当前采用无状态 Streamable HTTP，以 POST 获取 JSON |
| 看不到管理工具 | 核实范围、角色、读写选项和二次验证。刷新令牌不会自动扩大权限 |

在 `/settings/mcp` 撤销指定应用，确认原工具调用和刷新都无法继续。每人最多 20 个有效授权。授权码 5 分钟且一次有效，访问令牌最长 10 分钟，刷新令牌轮换使用。停用用户、撤销会话或失去相应角色会影响授权。审计时查看[操作日志](/admin/audit#actions)。更多工具与升级关闭步骤见[管理 MCP 协议](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/MANAGEMENT_MCP.md)。
