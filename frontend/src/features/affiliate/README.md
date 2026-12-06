# Affiliate

本 feature 同时持有 `/affiliate` 用户邀请返利页，以及 `/admin/affiliates/dashboard`、`invites`、`rebates`、`transfers`、`settings` 管理端页面（位于侧边栏「用户与商业化 > 邀请返利」）。

- [presentation/pages](presentation/pages/)：用户邀请页、管理员可视化数据看板、邀请/返利/提取记录页及返利规则与专属用户配置页。
- [presentation/widgets](presentation/widgets/)：趋势图表（返利与提取趋势、新增邀请趋势）、额度分布与转化漏斗、头部邀请人排行及管理记录表格。
- [presentation/composables/useAdminAffiliateSettings.ts](presentation/composables/useAdminAffiliateSettings.ts)：全局返利规则读写与专属用户增删改查逻辑。
- [data/datasources/adminAffiliatesDatasource.ts](data/datasources/adminAffiliatesDatasource.ts)：管理员看板聚合、规则配置、专属用户及记录查询接口。
- 系统设置中的「功能开关」仅保留 `affiliate_enabled` 总开关，并链接至 `/admin/affiliates/settings`。
- 用户详情与额度转入请求当前归属 [profileDatasource.ts](../profile/data/datasources/profileDatasource.ts) 的 `getAffiliateDetail`、`transferAffiliateQuota`，不是本目录另建的用户 datasource。
- 后端规则来自 [affiliate_service.go](../../../../backend/internal/application/affiliate/affiliate_service.go)、[affiliate_dashboard.go](../../../../backend/internal/application/affiliate/affiliate_dashboard.go) 和对应 repository。

返利额度转入账户余额不等于现金提现。管理员可在用户概览登记已在站外完成的线下提现：请求必须携带 `Idempotency-Key`，后端在同一事务内解冻已到期额度、扣减可用额度并写入 `withdraw` 流水，不增加余额；相同键重放返回原结果，不同用户或金额返回冲突。前端重试复用同一键。生效返利率、可转入额度和最终余额以服务端返回为准，转入成功后再刷新用户信息与记录；不要在前端自行累加返利作为账务事实。

退款按历史实际返利比例追回，已转出导致的不足以 `aff_debt` 独立展示，后续返利先偿还欠额。旧响应缺少字段时按零展示；可用额度仍由后端独立计算，欠额不等于普通钱包扣款。

从 `frontend/` 执行 `pnpm exec vitest run src/features/affiliate`。费率、幂等或账务变更还需 affiliate service/repository 回归。
