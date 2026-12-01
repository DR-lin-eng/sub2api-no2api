# Gemini Explicit Cache

Gemini 显式上下文缓存（`cachedContents`）的纯协议规则，不依赖 application、transport 或 infrastructure。

- `geminicache.go`：网关缓存 ID、请求中 `cachedContent` 引用的查找与改写（拒绝重复键、snake_case 与冲突引用）、创建/更新请求校验、TTL 解析、上游资源名校验与 4 MiB 以内响应元数据解析。
- `geminicache_test.go`：协议回归与引用查找 benchmark（无引用请求只做一次字节扫描）。

编排在 `application/service/gemini_cached_content*.go`：缓存只创建在 AI Studio API Key、Vertex service account 或凭据 `explicit_cache_upstream=true` 的第三方 API Key 账号上，绑定 API Key、用户、分组和持有账号并持久化在 `gemini_cached_contents`（迁移 315）。每个 API Key 未过期缓存数受 `gateway.gemini_cached_content.max_active_per_api_key` 限制，创建在按 Key 的 advisory lock 事务内计数并清理过期 1 天以上的行。

引用缓存的生成请求只调度到持有账号，不使用粘性会话、不跨账号 failover；第三方网关的 429/5xx 不限流也不临时下线本地账号，池模式账号按配置的重试状态码同账号重试。创建按缓存写入 token 计费一次（`request_id=gcache:create:<id>`），命中由上游 `cachedContentTokenCount` 按既有缓存读取规则计费。`storage_billing_enabled`（默认关闭）开启后按内置官方存储单价预收存储：创建收 token×TTL 小时（同一 `create` 请求 ID），延长 TTL 只收新增小时（`gcache:extend:<id>:<新过期 unix>`），缩短与提前删除不退款，无存储价的模型不收存储费；存储费并入缓存写入费用列。账号编辑页的 Gemini API Key 账号可直接切换 `explicit_cache_upstream`。功能默认关闭，关闭时路由和调度与之前一致。
