# 登录方式与身份源

在 **系统设置 → 安全与认证**（`/admin/settings?tab=security`）配置谁可以创建账号、如何登录及哪些操作需要二次验证。保留一个已登录的管理员窗口，在另一个隔离的浏览器会话里验收。上游模型账号的 OAuth 授权请去[账号管理](/admin/accounts)。

## 先决定注册范围

<DocShot name="registration" width="1380" height="921" caption="注册设置的邮箱验证、域名白名单、黑名单、优惠码与邀请码。更改黑名单要在弹窗中独立保存。" />

1. 决定是否开放注册。内部站点可以由管理员[创建普通用户](/admin/access)。自助注册建议先验证 [SMTP 连接和真实收件](/admin/settings#先测试邮件-再开放注册)。
2. 如需限定邮箱来源，填允许的域名。`*.edu.cn` 这种形式覆盖对应域和子域。先用应允许和应拒绝的演示地址各走一次注册页。
3. 精确邮箱黑名单独立保存，影响新注册和邮箱绑定。Gmail 的点号、别名后缀与 googlemail.com 按同一收件箱匹配，其他域按原地址处理。保存名单不会停用存量用户。用「检查已注册用户」复核命中对象，**禁用会影响已有登录与 API Key**，切勿当作查询操作。
4. 若只允许凭码加入，需要启用 **邀请码注册** 并提前准备[邀请类型卡密](/admin/codes)。注册优惠码和返利邀请各有用途，不能代替入站资格。
5. 回到 **用户默认值** 检查新用户初始余额、订阅及不同身份源首次绑定的授权策略。使用一个全新账号确认实际发放结果。

## 为登录配置人机验证

<DocShot name="captcha" width="1380" height="730" caption="「认证机器人防护」一次只选择一种渠道。图中展示所有选项，实际需要的字段随所选服务变化。" />

选择 Turnstile、reCAPTCHA、CAP、腾讯天御、阿里云或本地验证码。外部服务要核对站点域名、前端标识与服务端密钥，CAP 还需确认浏览器能访问已配置的服务。本地图片验证码依赖 Redis。保存后在独立窗口确认验证码能加载、过期可刷新、正确提交能完成登录。

登录页加载失败时，先看浏览器中验证码资源和本站验证请求。不要把面向浏览器的挑战规则套给 SDK、OAuth 回调或支付通知。面板接口限流和[网关限流](/admin/scheduling)分别检查。

## 添加第三方登录 {#providers}

在实际身份服务中为本环境登记应用。下面以站点根地址 `https://api.example.com` 为例，表中间一列须加在域名后，作为供应商登记的**完整后端回调地址**。右列是本站页面。以表单生成结果和本环境设置为准。

| 身份源 | 后端接收授权结果 | 前端完成流程 |
| --- | --- | --- |
| GitHub、Google 邮箱快捷登录 | `/api/v1/auth/oauth/github/callback` 或 `/api/v1/auth/oauth/google/callback` | `/auth/oauth/callback`（`/auth/callback` 的别名） |
| LinuxDo | `/api/v1/auth/oauth/linuxdo/callback` | `/auth/linuxdo/callback` |
| 微信 | `/api/v1/auth/oauth/wechat/callback` | `/auth/wechat/callback` |
| 钉钉 | `/api/v1/auth/oauth/dingtalk/callback` | `/auth/dingtalk/callback`，需补邮箱时进入 `/auth/dingtalk/email-completion` |
| OIDC | `/api/v1/auth/oauth/oidc/callback` | `/auth/oidc/callback` |

- **GitHub、Google**　核对客户端 ID、密钥和邮箱读取范围。GitHub 卡片提示 `read:user user:email`，Google 为 `openid email profile`。验证已有邮箱绑定和首次注册两条路径。
- **微信**　按目标场景区分网站扫码、公众号或移动应用。付款授权还有 `/api/v1/auth/oauth/wechat/payment/callback` 与 `/auth/wechat/payment/callback`，不要混用登录回调、支付授权回调和商户通知。
- **LinuxDo、钉钉**　分别配置对应应用凭据及回跳。检查新用户是否要求补充邮箱、是否继承来源默认值。验证一次取消授权后的提示和重新登录。

### OIDC 示例

<DocShot name="oidc" width="1380" height="1062" caption="在 OIDC 登录卡片中检查 Issuer、发现地址、Scopes、后端回调和前端路径。截图中敏感字段为空，按自己的身份源填写。" />

1. 输入 Provider 名称、Client ID 与对应的认证方式。使用机密客户端时填客户端密钥。Issuer 应与身份服务签发的值一致，若用发现文档，检查解析出的授权、Token、UserInfo 和 JWKS 地址。
2. Scopes 至少含 `openid`。按实际需要请求 `profile`、`email`。核对 PKCE、ID Token 校验、签名算法和 verified email 要求是否与身份源一致。
3. 使用页面按钮生成回调地址，核对协议、域名、端口和路径再复制到身份服务。保存后从登录页发起授权，确认返回用户名和邮箱映射正确。
4. 若身份源使用嵌套字段，按实际 UserInfo 响应指定用户 ID、用户名和邮箱的字段路径。避免在排障资料中公开授权码、令牌和完整用户响应。

## TOTP、Passkey 与敏感操作

<DocShot name="two-factor" width="1380" height="484" caption="页面会提示 Passkey 缺少的运行配置。TOTP 登录、通行密钥和敏感操作二次验证有各自的开关。" />

- **TOTP**　先开放双因素认证，由管理员在自己的[个人资料](/guide/account)完成绑定，再启用敏感操作二次验证。部分动作即使已有验证窗口，仍要求现场输入动态码。
- **Passkey**　先在应用使用的 `config.yaml` 合并以下示例并重启相应实例，再在安全与认证启用 Passkey。RP ID 使用登录页面的域名，不带协议和端口。RP Origins 填浏览器实际访问的完整来源。下方域名需成对替换。
- **会话 IP/UA 绑定**　启用时 IP 或 User-Agent 变化会要求重登。先核对[可信代理和实际客户端地址](/admin/proxy)，再评估移动网络切换的影响。

```yaml
webauthn:
  enabled: true
  rp_display_name: "Sub2API"
  rp_id: "console.example.com"
  rp_origins:
    - "https://console.example.com"
```

若要让其他应用通过本站读取获准的用户信息，请配置 [OAuth2 对外授权](/develop/oauth2)。让 AI 助手管理站内数据则使用[管理 MCP](/develop/mcp)。
