# 新增功能与数据迁移

以「在使用记录里增加一个只对管理员显示的统计字段」为例。先判断字段能从现有数据计算，还是需要写入和迁移。以下目录都相对于仓库根目录。

<DocShot name="usage-detail" width="1120" height="1122" caption="管理员详情同时呈现账号、入口、模型和费用。新增字段前要确定谁可读、旧数据缺失时如何显示，以及是否进入导出。" />

## 先描述用户能看到的结果

1. 定义字段名、数据单位、时区、可见角色和空值含义。例如延迟单位为毫秒，历史记录缺少观测时显示「—」。不要把缺失值记成 0 毫秒。
2. 从[代码地图](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/CODE_MAP.md)沿已有功能找到 DTO、查询、详情弹窗和导出。使用记录的管理和普通用户视图会复用部分组件，必须分别测试。
3. 设计验收数据。一位普通用户、一位有特定权限的员工、完整管理员各自查询同一批演示记录。普通用户响应体不应包含管理员专属字段，即使前端没有显示。

## 落在哪个目录

| 工作 | 起点 | 需要一起核对 |
| --- | --- | --- |
| 路由与鉴权 | `backend/internal/transport/http/server/routes/` | 对应中间件、角色、功能开关、受限管理 Key 与错误响应 |
| 对外协议 | `backend/internal/transport/http/handler/` 与 `dto/` | 管理和用户字段分开映射，保留 JSON、SSE、WS 兼容 |
| 业务计算 | `backend/internal/application/` | 在目标子包定义所需接口，共享实体与契约在 `domain`、`ports` |
| 持久化 | `backend/internal/infrastructure/repository/` | 实现端口，考虑筛选、分页、索引、批量和空数据 |
| 用户界面 | `frontend/src/features/<domain>/` | 依次核对 data、页面、组件和 composable，跨功能走公开入口 |
| 登录和菜单 | `frontend/src/core/routes/` | 路由守卫、标题、侧栏、权限、语言包与登录后落点 |

独立的领域能力优先放入 `backend/internal/modules/<domain>`。HTTP handler 不直连 repository，application 不导入 infrastructure。由 Wire 连接实际实现。前端网络调用统一通过 `frontend/src/core/networks/client.ts`，业务页面不自行维护第二套凭据或刷新逻辑。

## 表结构与生成文件

需要持久化时，先改 `backend/ent/schema/` 的源定义，在 `backend/migrations/` 新增向前迁移，再更新仓储读写、测试数据、索引和 DTO。旧节点还可能写旧格式的行，新增列先允许旧写入方式。对需要回填的大表明确批次、失败恢复和验证查询。保留已经发布的迁移文件和校验历史。

在 **backend/** 重新生成 Ent 与 Wire 并检查差异，避免直接改生成代码。仅新增展示字段且没有修改 schema 或装配关系时不需要重新生成。

```bash
make generate
make check-layout
git status --short
```

同一测试库按旧版写入 → 新版迁移 → 新旧节点混用 → 回退旧版 → 再上新版验证。每次记录版本、用户和样本行，检查原记录、变更新记录、重复写及读取权限。旧版无法理解新增状态时，先设计禁用和排空路径，不能依赖删除新列来回退。

## 前端与文档同步

- 新页面按需加载，路由 meta 写清所需身份和开关。查询要处理加载、空数据、失败、分页、过期响应与切换账号。
- 在 `frontend/src/core/i18n/locales/zh` 和 `en` 同步文案，检查实际路由加载了相应词表。测试旧后端缺字段、未知枚举、桌面和手机宽度。
- 新功能登记到 [FEATURES](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/FEATURES.md) 和最近的目录 README。更新本站对应教程、[按功能查找](/guide/directory)以及相关请求示例。图片用无敏感信息的演示账号。
- 调度改动要验收账号过滤、失败排除、会话粘性和槽位释放。费用改动要验证取消、重试、可靠落库和恢复。按[测试矩阵](/develop/local#按改动选择回归)执行，交付前复查生成文件和最终差异。
