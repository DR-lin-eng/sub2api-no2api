# Auth

`auth` owns browser authentication, registration, OAuth completion, access-token restoration, and authentication state.

## Ownership

- `data/dtos/authDtos.ts`: auth, OAuth, captcha, invitation, and password-recovery protocol types.
- `data/datasources/authSessionActions.ts`: login, registration, 2FA login, logout, session refresh, session revocation, and in-memory token helpers.
- `data/datasources/authQueries.ts`: current-user, public-settings, and local-captcha reads.
- `data/datasources/authVerificationActions.ts`: email verification, promo/invitation validation, and password recovery.
- `data/datasources/authOAuthActions.ts`: OAuth start, pending completion, account creation/adoption, bind-token preparation, and WeChat capability selection.
- `data/datasources/oauth2ProviderDatasource.ts`: OAuth2 provider consent preview and resource-owner decision calls.
- `data/datasources/authDatasource.ts`: compatibility facade only. New runtime code imports the owner above.
- `presentation/stores/authStore.ts`: authenticated user state, initial cookie restoration, refresh scheduling, and pending OAuth state.
- `presentation/pages/OAuth2AuthorizePage.vue`: authenticated consent screen for administrator-approved OAuth2 clients.
- `index.ts`: stable `useAuthStore` entry for cross-feature consumers.
- `totpStepUpDialog.ts`: narrow public step-up component entry.

## Session Invariants

- Access tokens and any legacy response refresh token remain in `core/networks/tokenStore.ts` memory only.
- The durable browser refresh credential is an HttpOnly cookie. JavaScript must not persist it in Local Storage, Session Storage, IndexedDB, or a readable cookie.
- Initial protected-route checks await `authStore.checkAuth()` before evaluating user/admin permissions.
- Cached `auth_user` profile data is display-only. Administrator status remains false until a full auth response or `/auth/me` confirms the current role in this tab.
- Browser refresh goes through `core/networks/sessionRefresh.ts`, which deduplicates same-tab requests and serializes refresh-token rotation across tabs.
- Cookie rotation is shared within a session. Login, token adoption and logout invalidate pending profile writes and stale 401 responses. Overlapping profile reads apply the newest successful result.
- A transient `/auth/me` failure after a successful cookie refresh does not discard the restored session, but cached roles cannot unlock admin routes, components, onboarding, or locale scopes; an authenticated 401 clears the session.
- OAuth completion keeps only the existing opaque pending-session summary needed to resume account creation/binding. Passwords and access/refresh token pairs remain memory/server owned.
- Password login and registration always send the existing RSA-OAEP-256 + AES-256-GCM credential envelope. Secure origins use Web Crypto; HTTP IP-and-port origins lazily load the compatible pure-JavaScript implementation and still require `crypto.getRandomValues`, the short-lived public key, and the matching HttpOnly flow cookie. The browser client never falls back to plaintext credentials.

## Dependency Rules

- Other features import `useAuthStore` from `@/features/auth` and step-up UI from `@/features/auth/totpStepUpDialog`.
- Other features must not import `auth/presentation/`.
- Auth/profile presentation must not import `@/api`, `@/stores`, or `authDatasource.ts`.

## Verification

```sh
pnpm exec vitest run src/features/auth src/features/profile
pnpm exec vitest run src/core/networks/__tests__/sessionRefresh.spec.ts
pnpm exec vitest run src/features/auth/__tests__/authProfileLocaleScopes.spec.ts
pnpm run lint:check
pnpm run typecheck
```

## 员工权限

`isAdmin` 只表示经服务端确认的完整管理员；`canAccessAdmin` 表示具有后台授权的员工，`hasPermission` 检查明确授权。持久化的缓存资料不能解锁权限；Router 和菜单使用 `core/routes/adminPermissions.ts`，后端仍逐请求执行鉴权。
