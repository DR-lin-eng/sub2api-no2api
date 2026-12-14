# Settings

[前端静态资源加速](../../../../docs/FRONTEND_STATIC_ACCELERATION_PLAN.md)的读写校验在 `setting_frontend_assets.go`。来源配置随 HTML 注入对象在服务端传递，不向公开设置 JSON 输出。

系统设置的读取、校验、持久化和运行时缓存。缓存状态留在本包，调用方通过方法读取快照或注册同步回调。部署配置、设置仓储和调度引擎切换分别通过配置与端口注入。

兼容名称由 `../service/settings_alias.go` 暂时转发。其他应用模块不能导入 `application/service`。
