# 自定义页面与权限验证

站点可在侧栏加入自己的说明或业务页。只需展示静态帮助时，使用已有文档或公开页面即可。需要让受信任的业务页识别当前用户时，再单独开启权限验证。

<DocShot name="menu" width="1380" height="535" caption="「自定义菜单页面」按菜单设置角色、URL 与权限令牌开关。示例默认关闭身份传递。" />

## 先让页面正常显示

1. 从 **系统设置 → 通用设置 → 自定义菜单页面** 添加一项，例如「帮助中心」。选择目标角色，填写真实可用的 HTTPS 地址，先保持能力令牌开关关闭。
2. 保存后从目标账号点击菜单。站内路径为 `/custom/:id`。如果管理员提供了本地 Markdown 页面，界面使用目录和正文阅读模式。外部 URL 则在嵌入区域加载，也可以从按钮在新窗口打开。
3. 若页面被拒绝，检查受信站点是否允许来自当前业务域名的嵌入，以及浏览器的 CSP 与来源报错。首页内容、Markdown 中的 iframe 和菜单应用有不同的展示限制。不要把本站登录流程塞进没有正常来源的沙盒。
4. 页面可能收到 `user_id`、`theme`、`lang`、`ui_mode=embedded`、`src_host` 和 `src_url`。这些值用于展示。`src_url` 不带原页面的查询和片段。查询参数不能证明用户身份，也不能据此给账户加款。

## 按需核验当前用户

<ol class="steps">
  <li><strong>子页面就绪</strong><br>向指定父来源发送 ready</li>
  <li><strong>宿主核对</strong><br>来源与 iframe 窗口匹配</li>
  <li><strong>短期凭据</strong><br>限菜单和目标来源</li>
  <li><strong>业务后端</strong><br>核验返回的身份和权限</li>
</ol>

管理员只为可信的特定菜单开启 **向嵌入页提供权限验证令牌**。嵌入页安装消息监听器后，将下列消息发送给明确的父页面来源。接收方双向核对预先配置的 `origin` 和 `source`，不能用任意查询参数决定信任对象。

```json
{"type":"sub2api:embedded-auth-ready","version":2}
```

收到 `type=sub2api:embedded-auth`、`version=2`、`credential_type=embedded_capability` 的消息后，使用其中的短期令牌核验。不要把令牌写入 URL、日志或本地持久化存储。示例的 `audience` 是嵌入应用自己的来源，不能附加页面路径。

```http
POST /api/v1/auth/embedded-capability/verify HTTP/1.1
Host: api.example.com
Content-Type: application/json

{"token":"<short-lived-capability>","audience":"https://help.example.com"}
```

核对返回中的 `valid`、`user_id`、`menu_id`、`audience`、`role`、`permissions` 和 `expires_at`。涉及真实业务操作时，由自己的服务端验证后再执行授权。浏览器直接请求需要匹配的 Origin 与[跨源配置](/admin/proxy)。令牌默认 90 秒，仅用于核验，无法用来登录或调用模型。

## 验收与撤销

- 未开启传递时页面应能显示公开内容。新窗口不会收到 iframe 的令牌消息。重复收到同一条就绪响应时，避免重复执行业务动作。
- 令牌过期、账号停用或菜单的来源、角色、授权发生变化时，重新核验应失败。站点关闭该菜单的令牌开关后，原应用应能回到公开视图或明确提示需要授权。
- 需要第三方独立登录并获得有限身份信息，改用 [OAuth2](/develop/oauth2)。支付对接采用[服务端入账](/develop/payments)，不要把管理 Key 交给嵌入页面。
