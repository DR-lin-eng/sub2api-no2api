# Admin Settings

系统设置 feature 负责设置读取、编辑、敏感保存与后台配置对话框。

- `adminSettingsStore.ts`: 跨 feature 读取运维开关时使用的稳定 Store 公开出口；实现仍归属本 feature。
- `data/dtos/adminSettingsDtos.ts`: 独立设置子域的请求/响应 DTO 与面板限流兼容归一化。
- `data/dtos/systemSettingsDtos.ts`: 主设置协议与注册、平台限额、支付、微信兼容归一化规则。
- `data/datasources/adminSettingsQueries.ts`: 已迁移设置子域的只读请求 owner。
- `data/datasources/adminSettingsActions.ts`: 已迁移设置子域的保存、恢复和预览请求 owner。
- `data/datasources/adminSettingsDatasource.ts`: 迁移期纯兼容 facade；新调用直接进入明确 DTO、Query 或 Action owner。
- `presentation/pages/`: 路由级加载、保存、step-up 与对话框编排。
- `presentation/widgets/settings-tabs/`: 按设置领域拆分的 tab 和 panel。
- `presentation/widgets/settings-tabs/general/SettingsFrontendAssetsCard.vue` 提供[前端静态资源加速](../../../../docs/FRONTEND_STATIC_ACCELERATION_PLAN.md)，仅向完整管理员展示。后台读取部署授权列表并只提交修改过的选项。
- `SettingsNotificationsTab.vue` 与 `notificationsDatasource.ts` 负责完整管理员的独立[通知设置](../../../../docs/ADMIN_NOTIFICATIONS.md)，包含关注渠道、每小时状态报告、恢复及欠费提醒、加密接收信息与试发。
- `presentation/widgets/settings-tabs/SettingsOpenAIRequestTimezoneFields.vue`: 网关服务 → 请求转发行为中的 OpenAI 请求时区开关与目标时区；复用主设置统一保存，数据库值覆盖部署默认值，保存后无需重启。
- `presentation/widgets/settings-tabs/SettingsOpenAILocationFields.vue`: 网关服务 → 请求转发行为中的 OpenAI 大概坐标、账号持久化偏移和缓存精度策略设置。
- `presentation/widgets/settings-tabs/SettingsImageSchedulingFields.vue`: 网关服务调度面板中的画图模型独立调度开关，允许健康但关闭调度的账号参与画图，复用主设置的加载与统一保存。
- `presentation/widgets/settings-tabs/SettingsGatewayForwardingPanel.vue`: 独立 OAuth attestation 与 Lenovo 归因开关；统一持久化保存和回填，运行时刷新，旧客户端省略时保留现值。
- `presentation/widgets/settings-tabs/gateway-forwarding/SettingsCNYPricingCard.vue` 控制国产模型的内置价格币种。Seedance 和其他国产模型共用默认开启的人民币开关，关闭后采用独立美元价表。见[计价说明](../../../../docs/CUSTOM_MODELS_AND_MEDIA.md#seedance-价格和币种)。
- `presentation/widgets/settings-tabs/SettingsOpenAIImagesModeFields.vue`: 网关生图旧版回退开关；关闭时默认使用新版 App 流程，复用主设置的读取、部分保存与回填。
- `presentation/widgets/settings-tabs/gateway-resilience/SettingsOAuth401CleanupCard.vue`: 网关 OAuth 失效账号处理；自动删除与同工作区联动停用独立保存，联动默认关闭，覆盖所有分组中的同工作区 OAuth owner 和影子账号。
- `presentation/widgets/settings-tabs/SettingsOAuth2ProviderPanel.vue`: 完整管理员专用的 OAuth2 provider 总开关、issuer、token TTL、客户端、回调、scope 与密钥轮换面板。
- `presentation/widgets/settings-tabs/gateway-resilience/`: Codex A/B/C、系统强制账号预热、关注模型的 Turn State 自动监测/代理探测/重放、兼容多值随机重放与质量巡检一键同步、临时不可调度、OAuth 401 自动清理、冷却、流超时、请求修正与策略设置卡片；直接复用页面 context，由网关韧性 panel 按原顺序装配。Codex 查询失败时不得显示默认关闭状态，独立强制恢复 action 必须保持可用。
- `presentation/widgets/settings-tabs/identity-providers/`: LinuxDo、邮箱 OAuth、微信、钉钉与 OIDC 静态设置卡片；直接复用页面 context，由身份源 panel 按原顺序装配。
- `presentation/composables/`: 页面局部控制器、表单初始化和纯转换。
- `presentation/composables/settingsSavePreparation.ts`: 按页面既有顺序完成统一保存前的归一化与校验。
- `presentation/composables/settingsSavePayload.ts`: 按设置领域组装兼容 payload；新增字段放入所属 builder，不改变统一保存请求。
- `presentation/composables/settingsSaveResponse.ts`: 回填保存响应并清理敏感输入，保持后续缓存刷新与通知顺序。

默认的常规标签静态加载。其余标签按首次选择异步加载，切换时保留已访问标签和未保存的输入。`useSettingsSectionScrollSpy.ts` 等待标签根节点就绪后恢复深链接。支付服务商弹窗每次打开时通过属性初始化，创建和编辑互不继承输入。新增标签需要检查单次请求、统一保存和敏感操作确认。

邮件模板、面板限流、管理员 API Key、OAuth2 provider、独立网关策略、Web Search、SMTP 测试及主设置均已迁入明确 owner。同域兼容对象留在 `adminSettingsDatasource.ts`，新调用直接引用对应查询或操作。

管理员密钥面板提供独立“读取卡密”权限 `admin.redeem.secrets`，普通读写 scope 不会自动勾选它。已有 scoped/legacy 密钥均通过编辑接口更新权限，保持原密钥值；创建和轮换仍只展示一次完整值。scope 数组完整替换，编辑时保留已有选项。

验证入口：

```sh
pnpm exec vitest run src/features/admin-settings
pnpm run typecheck
```

## 人员权限组

`SettingsPermissionGroupsTab.vue` 按需挂载、独立加载和保存权限组，保存失败保留草稿。`permissionGroupsDatasource.ts` 与对应 DTO 负责协议。只有完整管理员可以编辑；`settings.manage` 不等同于授权管理。操作教程见 [权限组教程](../../../../docs/PERMISSION_GROUPS.md)。

`RegistrationEmailBlacklistEditor.vue` 独立加载和保存注册邮箱名单；所属 datasource 直接使用统一网络客户端。
匹配用户查询/禁用属于 `admin-users/data/datasources/userBlacklistActions.ts`；只有具备用户管理权限时展示
核对入口，保存名单不会自动禁用用户。名单最多 20,000 地址，列表最多渲染 200 行，确认后按 1,000 用户
顺序提交；失败保留未提交批次。升级与回退见 [同步审查](../../../../docs/UPSTREAM_SYNC_20261107.md)。
