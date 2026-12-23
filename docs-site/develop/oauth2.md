# OAuth2 对外授权

让第三方应用在用户明确同意后读取本站的用户标识和获准字段。若要让用户用外部账号登录 Sub2API，改看[身份源配置](/admin/identity#providers)。如果应用需要调用管理工具，使用[管理 MCP](/develop/mcp)。

## 管理员登记应用

功能默认关闭。使用完整管理员会话，从 **系统设置 → 安全与认证 → OAuth2 对外授权服务** 进入。管理员 API Key 和自定义员工不能维护这组信任关系。

<DocShot name="oauth2" width="1380" height="571" caption="签发地址与令牌有效期在上半部分保存。演示环境使用回环地址，生产请填写站点对外的 HTTPS 地址。" />

1. 核对公开签发地址和反代路径，设置访问令牌寿命，默认 3,600 秒，允许 60 至 86,400 秒。保存后检查 `GET /.well-known/oauth-authorization-server`，服务未启用时发现文档返回 404。
2. 选择 **添加客户端**。能在后端安全保存密钥的服务可选机密客户端；浏览器或原生应用选公共客户端，公共客户端不签发 Secret。
3. 按实际应用登记完整重定向 URI，远程使用 HTTPS，本地开发允许回环 HTTP。路径、端口和末尾斜杠必须与授权请求逐字相同。需要浏览器跨源请求时由部署管理员配置准确的 CORS Origin。
4. 只勾选需要的范围，确认启用并保存。机密客户端的 Secret 只在创建或轮换成功时显示一次，存入服务端凭据管理系统。

<DocShot name="oauth-client" width="1120" height="772" caption="示例应用只申请 profile。回调填接入应用自己的接收地址，不要填本站第三方登录的后端回调。" />

## 从授权到读取资料

<ol class="steps">
  <li><strong>客户端</strong><br>准备 state 与 PKCE</li>
  <li><strong>本站用户</strong><br>登录、核对并同意</li>
  <li><strong>回调接收方</strong><br>核对 state，兑换 code</li>
  <li><strong>资料接口</strong><br>按 scope 返回字段</li>
</ol>

使用支持 Authorization Code 和 PKCE S256 的 OAuth 客户端库。为每次登录保存独立的随机 `state` 和 `code_verifier`，发起请求时只传对应的 challenge。下列为请求结构，尖括号代表应用生成或登记的值，实际 URL 需逐项编码。

```text
GET https://api.example.com/oauth/authorize
  ?response_type=code
  &client_id=<client-id>
  &redirect_uri=https%3A%2F%2Fapp.example.com%2Foauth%2Fcallback
  &scope=profile
  &state=<single-use-state>
  &code_challenge=<s256-challenge>
  &code_challenge_method=S256
```

用户在 `/oauth/authorize` 查看应用和权限，同意或拒绝。接入方首先核对回调的 `state` 并处理错误。授权码仅能兑换一次，5 分钟过期。下面以公共客户端为例，在本地测试终端使用由应用提供的环境变量。真实服务应在授权流程内部消费响应，避免输出令牌。

```bash
curl -sS 'https://api.example.com/oauth/token' \
  --data-urlencode 'grant_type=authorization_code' \
  --data-urlencode "client_id=$CLIENT_ID" \
  --data-urlencode "code=$AUTH_CODE" \
  --data-urlencode 'redirect_uri=https://app.example.com/oauth/callback' \
  --data-urlencode "code_verifier=$CODE_VERIFIER"
```

`/oauth/token` 使用表单编码。机密客户端采用 `client_secret_basic` 或 `client_secret_post`。从成功结果取 `access_token`，仅向本站用户资料端点发送。这里不签发刷新令牌。

```bash
curl -fsS 'https://api.example.com/oauth/userinfo' \
  -H "Authorization: Bearer $OAUTH_ACCESS_TOKEN"
```

`profile` 返回按客户端隔离的 `sub`、`preferred_username` 和 `name`。只有另行申请并获准 `email` 才能读取邮箱。不同客户端的 `sub` 不应被当成全站统一 ID。

## 验收撤销与异常

- 用一个仅有 `profile` 的账号流程验证没有意外返回邮箱。再从用户页拒绝一次授权，接入方应回到登录前状态。
- 退出接入时向 `POST /oauth/revoke` 提交本客户端令牌，使用对应客户端身份和表单编码。撤销后再次请求 userinfo 应失败。停用客户端或收回所需 scope 后也要验证旧授权不再生效。
- 若返回 `invalid_grant`，核对授权码时间、是否已经消费、redirect URI 和 verifier 是否属于同一次流程。不要反复调用同一码。协议错误使用 `error` 与 `error_description`，不按管理接口的 `code` 解析。

完整端点和管理操作见[OAuth2 服务说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/OAUTH2_PROVIDER.md)。
