# Admin Handlers

管理端 HTTP 接口，负责权限已校验后的参数绑定、DTO 映射和 application 调用。

`channel_pricing_candidates.go` 为已登录管理员提供渠道模型定价预览。请求只包含渠道编号、计费基准及草稿分组和映射，响应仅含厂商、定价模型名、别名和关联分组编号。

`account_video_test_handler.go` 为多模态账号提供模型与规则、手动生成、原任务查询和视频下载。测试只接受完整管理员会话，创建时需确认可能产生的供应商费用。

## 文件索引

文件按资源前缀组织：`account_*`, `user_*`, `group_*`, `setting_*`, `ops_*`, `usage_*`, `payment_*`, `channel_*`, `proxy_*`, `cluster_*`。`*_data.go` 只放请求/响应结构，`*_handler.go` 放端点实现，`*_test.go` 与对应前缀并排。

公共分页、ID 列表和幂等辅助仅在确有多个资源复用时保留；资源特有逻辑应回到对应前缀文件。

`notification_handler.go` 负责完整管理员的通知策略、接收方式与单路试发，规则及加密交给 [adminnotify](../../../../modules/adminnotify/README.md)。

账号基础读写位于 `account_handler.go`。列表筛选和 ETag 在 `account_list.go`，调度评分查询在 `account_scheduler_scores.go`。批量写入、OAuth、用量与运行状态、模型发现分别由 `account_batch_operations.go`、`account_oauth.go`、`account_runtime.go` 和 `account_models.go` 处理。

`redeem_secrets.go` 统一管理端卡密投影：没有显式 `admin.redeem.secrets` 的机器密钥读取脱敏码，包含用户余额历史和支付订单副本。返回明文的生成、创建兑换、导出及卡密搜索在幂等缓存前检查该权限；普通资源读写权限继续由管理鉴权检查。

`openai_usage.go` 提供管理员账号额度 WebSocket 与固定资源用量 Query。协议校验、订阅、批量和分页边界位于 application 的 `openai_usage*`；见 [用量说明](../../../../../../docs/OPENAI_USAGE.md)。

设置更新以 `setting_handler_update.go` 为编排入口：

| 文件组 | 职责 |
| --- | --- |
| `setting_handler_update_data.go` | 更新请求 DTO 与字段存在性语义 |
| `setting_handler_update_*_validation.go`, `setting_handler_update_prepare.go` | 按原始顺序解析旧值、执行安全门控并校验各设置域 |
| `setting_handler_update_mapping.go` | 将已校验请求映射为 application service 输入 |
| `setting_handler_update_persistence.go` | 持久化系统设置、独立策略和支付配置，并刷新支付 provider |
| `setting_handler_update_response*.go` | 回读最新设置、同步运行时副作用、审计并映射响应 DTO |
| `setting_handler_audit*.go` | 按设置域比较更新前后值，并按兼容顺序生成审计字段列表 |

设置更新的校验顺序、字段省略语义和持久化后副作用属于兼容性边界；扩展字段时应在对应阶段补齐映射与回归测试，不应重新堆回入口 handler。

Codex 导入的存量索引与批内索引共用 workspace/account + user 组合键，长度编码避免分隔符碰撞；没有 refresh token 的 session 仍按 access-token 指纹去重，不跨 workspace 合并同一 user。
