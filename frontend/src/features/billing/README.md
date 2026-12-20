# Billing

`billing` owns user payment protocols, checkout orchestration, payment recovery, shared payment display rules, and user-facing payment pages.

## Stable Public Contracts

- `paymentContracts.ts`: payment, order, plan, provider, checkout, and dashboard protocol types shared with administrator and subscription features.
- `paymentDisplay.ts`: currency normalization/formatting, order status display, refund eligibility, date display, and plan-validity wording.
- `cryptoPayments.ts` owns the BEpusdt network list, direct wallet, Binance/OKX transfer and Binance Pay method labels, fee overrides and validated checkout references. Rehydrate pending orders through the authenticated order endpoint. Never trust receiving instructions from storage. [Configuration](../../../../docs/PAYMENT.md#cryptocurrency-payments).
- `paymentMethods.ts`: canonical visible-method normalization shared with administrator payment settings.
- `rechargeBonus.ts`: bounded tier validation and currency-aware bonus/discount previews shared with administrator settings. Checkout applies tiers only when the server explicitly enables the feature; the server order snapshot is authoritative.
- Recharge multipliers retain up to six decimal places independently of currency settlement precision. EasyPay refund success codes are per provider instance and default to 1; changing this setting requires all refund workers to support it. See the [upgrade boundaries](../../../../docs/UPSTREAM_SYNC_20261112.md).
- `orderStatusBadge.ts`, `orderTable.ts`: narrow order-component exports.
- `paymentProviderDialog.ts`, `paymentProviderList.ts`: narrow provider-management component exports.
- `paymentStore.ts`: compatibility-safe public Store entry.

Other features must not import `billing/presentation/`. Add a specific public entry only when the shared contract is stable; do not create a general UI barrel.

`@/types/payment` and the old presentation formatter modules remain type/function-compatible forwarding paths while consumers migrate. New code uses the public owners above.

## Invariants

- Keep Stripe and other payment SDKs lazy until the corresponding payment flow starts.
- Stripe checkout reads its client secret only from an unexpired recovery snapshot bound to the URL order and optional resume token. URL secrets are ignored; missing or unavailable storage stops before loading the SDK.
- Preserve checkout-info loading, visible-method alias handling, order payloads, recovery storage, callback resume tokens, polling, and popup/redirect/QR decisions.
- User and administrator routes both load the shared `payment.*` vocabulary from the user locale scope; shared components must not depend on `admin.*` keys.
- Currency fallbacks, ISO normalization, zero-decimal currencies, legacy USD plan display, and plural validity-unit behavior must remain unchanged.

## Verification

```sh
pnpm exec vitest run src/features/billing
pnpm exec vitest run src/features/subscriptions/__tests__/SubscriptionPlanCard.spec.ts
pnpm exec vitest run src/core/i18n/__tests__/routeLocaleCoverage.spec.ts
pnpm run lint:check
pnpm run typecheck
```
