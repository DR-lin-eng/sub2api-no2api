# 反向代理与静态加速

以「用户从一个 HTTPS 域名访问控制台和模型网关，应用在同一宿主机监听 127.0.0.1:8080」为例。先让页面、登录、JSON、SSE 和 WebSocket 都走通，再考虑将静态资源放到其他站点。

<ol class="steps">
  <li><strong>浏览器或 SDK</strong><br>请求站点 HTTPS 域名</li>
  <li><strong>反向代理</strong><br>保留路径和升级头</li>
  <li><strong>Sub2API</strong><br>返回页面或处理鉴权</li>
  <li><strong>上游服务</strong><br>以实际协议返回结果</li>
</ol>

## Nginx 同机示例

以下片段用于已有 HTTPS 站点。`map` 放在 `http` 中，`location` 放在对应 `server` 中，已有同名指令时合并，保留自己的证书、访问控制和限流规则。此例假设 Nginx 直接接收访客请求。若前面还有 CDN 或负载均衡，先按可信来源还原客户端地址。

```nginx
# http 块
map $http_upgrade $sub2api_connection {
    default upgrade;
    ''      close;
}
```

```nginx
# 已有 HTTPS server 块内
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $sub2api_connection;
    proxy_buffering off;
    proxy_request_buffering off;
    gzip off;
    client_body_timeout 150s;
    client_max_body_size 256m;
    proxy_read_timeout 1800s;
    proxy_send_timeout 1800s;
}
```

上传大小和超时是示例，按应用与运营限制收紧。容器里的代理可用同一网络内的 `http://sub2api:8080`。在代理主机上用 `nginx -t` 确认配置成功，再按现有方式重载。使用 Caddy 时参考[仓库 Caddyfile](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/deploy/Caddyfile)。

## 上线前逐条验证

| 现象 | 检查方法 |
| --- | --- |
| 页面打开但登录一直刷新 | 查看 `/api/v1/settings/public`、登录与会话刷新是否走同一站点，确认协议头和 Cookie。不要缓存带身份的 HTML 与接口 |
| 只有 SDK 返回 404 | 检查 `/v1`、`/v1beta`、`/api/v3` 和实际别名有没有被改写。接口返回 HTML 时检查 SPA 回退 |
| JSON 正常，SSE 最后一次性出现 | 用 [curl -N](/guide/streaming) 对照直连与域名。排除代理缓冲及对 `text/event-stream` 的压缩或缓存 |
| 客服显示离线轮询，WS 连接异常 | 确认升级头、Origin、授权和空闲超时，检查浏览器网络面板中的握手与消息 |
| 所有用户显示同一 IP | 到安全与认证 → 客户端 IP 解析，核对应用看到的直接连接方。仅信任自己控制的代理地址 |
| 加载大图或视频报 413、408 | 比较边缘、反代和应用三处大小、请求读取时限。代理先关连接时可能没有应用层 JSON |

前端独立部署时，在构建前设置 `VITE_API_BASE_URL`，例如 `https://api.example.com/api/v1`。后端 `cors.allowed_origins` 填真实前端 Origin（含协议和非默认端口，无路径），配合 `cors.allow_credentials`。`Origin: null` 需检查本地文件或 iframe 沙盒。详见[同源和 CORS 部署](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/FRONTEND_CORS_DEPLOYMENT_CN.md)。

## 中国大陆与海外静态资源 {#assets}

<DocShot name="assets" width="1380" height="449" caption="通用设置中的前端静态资源加速。可以按中国大陆、海外和无法识别地区分别选择来源。" />

1. 用完整管理员打开 `/admin/settings?tab=general&section=frontend-assets`。默认关闭，当前应用仍自带前端。候选来源必须已有相同版本的 JS 与 CSS。新增受信域名用部署变量 `SERVER_FRONTEND_ASSET_ORIGINS`，按部署方式重建应用后检查候选列表。
2. 先选一个区域验证，未知地区保留本站。开启并保存，重新加载。后台首次校验未完成时可能仍走本站。应用只信任来自可信代理的地区信息。
3. 在浏览器网络面板检查首页响应的 `X-Sub2API-Assets`（`cn`、`global`、`local`）和可用时的 `X-Sub2API-Asset-Build`。应用资源应来自对应的 `/s2a/<buildId>/assets/`，登录、业务请求与 WS 留在主站。
4. 如果白屏，先打开主站 `/admin/settings?__asset_try=local`，恢复本站来源或关闭开关。再查构建指纹、404、跨域资源响应和反代追加的 CSP。修正后用新窗口重试，避免仅凭本机已缓存文件判断。

站点主页面、业务 API 与哈希静态资源的缓存策略不同。发布者还要验证[文档与应用资源合并](/develop/release)。
