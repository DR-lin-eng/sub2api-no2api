# Identity

登录、注册、身份绑定、会话、API Key、用户资料、MCP/OAuth、TOTP 与人机验证。

通过各消费方的小接口读取设置、发送邮件、绑定邀请和读取并发；可选依赖在构造期保留空指针语义。实体和共享缓存/仓储契约分别归属 domain 与 ports，`wire.go` 提供独立 ProviderSet。
