# 2026-12-07 上游主线同步审查

冻结本项目 `4cd683a518060f1b153f209bc36691d230a094de`，上游区间为 `874e1b337a0d3b2c9c476454909cec1df119e8a7..aa5d53fe81509314f371d53e3b3aa6495ac88b00`。184 个提交由 31 个 PR 与两个直接提交的首父净补丁覆盖。[机器台账](UPSTREAM_PRS.json)保存每项摘要、当前 owner、能力和重开条件。

本批保留已经重构的 application owner、可靠结算队列、候选快照和前端 feature。#9269 的依赖图已由主线覆盖；#8560 复用本项目 #270 容量重试；SSE 读取与熔断查询继续使用缓冲池、背压及不可变快照。旧台账原始字节保持不变。

## 性能与契约

- 用户用量在分页前全局排序，聚合先限制到匹配用户；保留零用量和唯一 ID 次序。该管理查询仍需扫描匹配用户时间窗口内的实际用量，并非常数时间。
- 模型失败诊断采用 1024 项、5 秒缓存及 singleflight；满缓存插入用 O(1) LRU 淘汰，替代上游每次扫描整张 map。Docker linux/arm64 基准三次样本为 1039–1368 ns/op、160 B/op、2 次分配。账号×代理熔断查询保持 0 B/op、0 分配，启用样本为 102.5–176.6 ns/op。这些数字只反映夹具，不代表生产吞吐。
- 组合池保留显式 route 优先、精确声明高于通配。每次尝试独立解析平台、渠道与配额；委派 OpenAI 后沿用原始 OpenAI 用量入账，不把缓存输入重复计费。普通多分组 Key 的原有规则继续生效。
- Gemini Responses 历史按用户与 Key 双重校验，Redis TTL 24 小时、单条 4 MiB；本地 fallback 另限 256 条/32 MiB。缓存缺失或异主返回明确错误；进程内 fallback 无法跨节点恢复。PDF 文档作为同级 inlineData，只有图片进入 functionResponse.parts。
- #9212 复用本站已有 zstd 与 400/415 请求级编码恢复，不创建第二套压缩管线；管理开关写入既有 `extra.codex_request_compression_enabled`，缺省继续开启。共享编码器并发上限仍为 4。新增 gzip 采用主机白名单、4 并发、16 KiB–64 MiB，至少节省 10% 才替换；签名请求不改字节，默认空名单不新增压缩工作。

## 平滑升级与回退

以下新增行为默认关闭：

- `gateway.composite_account_pools_enabled` / `GATEWAY_COMPOSITE_ACCOUNT_POOLS_ENABLED`：升级全部网关后再启用自动账号归属和跨平台池。现有显式组合路由不依赖此开关。
- `payment_late_success_recovery_enabled` / `PAYMENT_LATE_SUCCESS_RECOVERY_ENABLED`：开启后接受经过现有验签、商户、金额核对的超期成功支付。默认仍保留本站 30 分钟报价预留恢复契约；旧报价预留可能已经释放，迟到收款计入收款日。启用/回退应先暂停到期写入并升级全部支付 worker。
- `gateway.upstream_gzip_request_hosts`：默认空列表。Codex zstd 沿用既有默认开启策略与账号覆盖键，不属于本批默认关闭项。

迁移 383 放宽监控 provider，384 以 CONCURRENTLY 新增 Ollama 平台索引并保留旧节点索引，385 放宽本站配额和组合路由约束，386 在独立事务验证新约束。约束替换先用 NOT VALID，避免在 ACCESS EXCLUSIVE 锁下扫描大配额表；随后验证允许普通读写。不执行 DML 回填、不改历史迁移摘要。旧镜像可共用已升级库，但旧节点不理解新增平台；创建 Ollama 数据和监控前先升级所有读写节点。回退前停用新平台账号与监控，并关闭新开关；保留向前迁移，不执行 Down SQL。

容量长提示、空产物识别和图片统一入口仅在处理该请求的新节点生效。需要确定行为的长 WS/Vertex 会话应在升级后重连；按实际处理节点收到的用量结算，不重算历史费用。真实外部 OAuth、支付商收款与生产数据不在隔离夹具范围内。

## 验证状态

原始 Docker 日志与临时脚本位于被 Git 忽略的 `artifacts/upstream-sync-20261207/`，保留首次失败记录。后端完整单元套件通过（`unit-final-pass.log`），最终静态检查为 0 issues（`lint-final-pass.log`）。

PostgreSQL 18 / Redis 8.4 的最终完整 repository 集成套件已通过（`integration-final-pass.log`），包括分页前全局用量排序、Ollama 跨平台原子状态和 outbox、共享 Responses 历史与 TTL，以及 383–386 的全新安装、约束重入与最终 validated 状态。Ent 与 Wire 均在 Docker 中由源定义生成。

用户已明确授权本轮 localhost 测试管理员登录；已观察到旧版登录、新版恢复，及新版登录、旧版恢复的双向会话。测试只验证登录/刷新和仪表盘，不接受部署协议，不进行管理端业务写入。完整集成套件的清空 Redis 夹具与运行演练使用不同 Redis DB，防止夹具清除会话干扰回退结果。

定向 race 已通过（`race-final-pass.log`），包含组合池、跨分组权限与历史归属、Gemini Responses 和诊断缓存。

前端最终 lint/typecheck 通过。全量 Vitest 有 486 个文件、2938 项测试；首次只有 2 项语言覆盖因新增 CC Switch 词条缺失失败，修复后全站语言覆盖与密钥 feature 的 19 个文件、103 项回归全部通过（`frontend-final-pass.log`、`frontend-locales-pass.log`）。未把资源不足而被终止的首轮检查计为通过。

正式 Dockerfile 从最终源码成功构建完整前后端镜像（`release-final-pass.log`）。旧版先初始化隔离库，新版与旧版共库通过 health/readiness；340 项历史迁移摘要全部不变，只新增 383–386 四项。停止新版并重启旧版后，升级库保持可用、迁移摘要不变，新版签发的管理员会话可直接在旧版恢复，无需重新输入密码（`rollout-mixed-final.log`、`rollout-rollback-final.log`、`browser-session-verification.md`）。这些结果覆盖隔离夹具，不代表生产流量或真实上游的验收。

## 补充行为回归

冻结上游的 generic pool 三入口、缓存输入不重复计费、推理强度、跨分组回退、权限拒绝与会话归属用例移入当前 handler owner。新增 Ollama 目录用例确保默认、显式清单与组合目录一致；价卡用例逐项验证默认目录可识别。

## 价卡来源

新 MiniMax-M4 兜底与[官方价目](https://platform.minimax.io/docs/pricing/overview)核对。Ollama 新增独占模型的冻结价卡参考[官方定价](https://ollama.com/pricing)，已存在的国内模型仍按本站价卡策略计算；本批不将整个官方价格表替换到现有分组，也不改历史费用。
