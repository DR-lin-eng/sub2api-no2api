.PHONY: build build-backend build-frontend build-docs-site test test-backend test-frontend test-frontend-critical check-docs check-repository-hygiene

FRONTEND_CRITICAL_VITEST := \
	src/features/admin-accounts/__tests__/ModelWhitelistSelector.spec.ts \
	src/features/admin-accounts/presentation/composables/__tests__/useModelWhitelist.spec.ts \
	src/common/widgets/data/__tests__/GroupOptionItem.spec.ts \
	src/common/widgets/layout/__tests__/AppHeaderResponsive.spec.ts \
	src/core/i18n/__tests__/routeLocaleCoverage.spec.ts \
	src/__tests__/dynamicLocaleMapping.spec.ts \
	src/core/__tests__/credentialCryptoUsage.spec.ts \
	src/core/routes/__tests__/adminRouteAccess.spec.ts \
	src/features/auth/__tests__/authProfileLocaleScopes.spec.ts \
	src/features/mcp/__tests__/MCPOAuthAuthorizePage.spec.ts \
	src/features/mcp/__tests__/MCPConnectionsPage.spec.ts \
	src/features/billing/__tests__/paymentLocaleScopes.spec.ts \
	src/features/subscriptions/__tests__/subscriptionStatus.spec.ts \
	src/features/admin-backup/presentation/pages/__tests__/backupStatus.spec.ts \
	src/core/utils/__tests__/usageLocale.spec.ts \
	src/core/utils/__tests__/embedded-url.spec.ts \
	src/core/utils/__tests__/homeContent.spec.ts \
	src/__tests__/dynamicHtmlSecurity.spec.ts \
	src/common/pages/__tests__/HomePageCompact.spec.ts \
	src/features/channels-user/__tests__/customPageHtml.spec.ts \
	src/features/channel-monitor-user/__tests__/channelMonitorLocale.spec.ts \
	src/features/channels-user/__tests__/CustomLandingPage.security.spec.ts \
	src/features/prompt-audit/__tests__/promptAuditLocale.spec.ts \
	src/features/prompt-audit/__tests__/RuntimeOverview.spec.ts \
	src/features/admin-usage/__tests__/UsageDetailDialog.spec.ts \
	src/features/admin-usage/__tests__/UsageStatsCards.spec.ts \
	src/features/admin-usage/__tests__/UsageTable.spec.ts \
	src/features/auth/__tests__/LinuxDoCallbackView.spec.ts \
	src/features/auth/__tests__/WechatCallbackView.spec.ts \
	src/features/billing/__tests__/PaymentPage.spec.ts \
	src/features/billing/__tests__/PaymentResultPage.spec.ts \
	src/features/profile/__tests__/ProfileInfoCard.spec.ts \
	src/features/admin-settings/__tests__/SettingsPage.spec.ts \
	src/features/admin-settings/__tests__/SettingsPage.gatewayForwarding.spec.ts \
	src/features/admin-settings/__tests__/SettingsPage.gatewayResilience.spec.ts \
	src/features/admin-settings/__tests__/SettingsPage.securityAndIdentity.spec.ts \
	src/features/admin-settings/__tests__/SettingsPage.usersAndQuotas.spec.ts \
	src/features/admin-settings/__tests__/SettingsNavigationAndLazyLoad.spec.ts

# 一键编译前后端
build: build-backend build-frontend

# 编译后端（复用 backend/Makefile）
build-backend:
	@$(MAKE) -C backend build

# 编译前端（需要已安装依赖）
build-frontend:
	@pnpm --dir frontend run build

# 编译独立文档站（不属于 build，产物由 GitHub Actions 发布到 GitHub Pages）
build-docs-site:
	@pnpm --dir docs-site install --frozen-lockfile
	@pnpm --dir docs-site run build

# 运行测试（后端 + 前端）
test: check-repository-hygiene check-docs test-backend test-frontend

check-docs:
	@./tools/check-docs.sh

check-repository-hygiene:
	@tracked="$$(git ls-files -- diagnostics artifacts verification DIFF_FILE MODIFIED_FILE ROLLBACK.sh VERIFICATION.txt \
		.pnpm-store frontend/.pnpm-store backend/repository.test)" && \
	if [ -n "$$tracked" ]; then \
		printf '%s\n' 'Store generated artifacts outside Git (see docs/REPOSITORY_ARTIFACTS.md):' "$$tracked" >&2; \
		exit 1; \
	fi

test-backend:
	@$(MAKE) -C backend test

test-frontend:
	@pnpm --dir frontend run lint:check
	@pnpm --dir frontend run typecheck
	@$(MAKE) test-frontend-critical

test-frontend-critical:
	@pnpm --dir frontend exec vitest run $(FRONTEND_CRITICAL_VITEST)
