# Payment System Configuration Guide

Sub2API supports self-service top-ups and subscriptions. Direct wallets and exchange transfers use the built-in payment service. The optional BEpusdt adapter requires a separate gateway.

---

## Table of Contents

- [Supported Payment Methods](#supported-payment-methods)
- [Quick Start](#quick-start)
- [System Settings](#system-settings)
- [Provider Configuration](#provider-configuration)
- [Cryptocurrency Payments](#cryptocurrency-payments)
- [Provider Instance Management](#provider-instance-management)
- [Webhook Configuration](#webhook-configuration)
- [Payment Flow](#payment-flow)
- [Migrating from Sub2ApiPay](#migrating-from-sub2apipay)

---

## Supported Payment Methods

| Provider | Payment Methods | Description |
|----------|----------------|-------------|
| **EasyPay** | Alipay, WeChat Pay | Third-party aggregation via EasyPay protocol |
| **Alipay (Direct)** | Desktop QR code, mobile Alipay redirect | Direct integration with Alipay Open Platform, returning desktop QR codes and mobile WAP/app launch links |
| **WeChat Pay (Direct)** | Native QR, H5, MP/JSAPI Pay | Direct integration with WeChat Pay APIv3 with environment-aware routing |
| **Stripe** | Card, Alipay, WeChat Pay, Link, etc. | International payments, multi-currency support |
| **USDT wallet** | TRON mainnet TRC20 | Watch-only collection with confirmed TronGrid receipts |
| **BEpusdt** | USDT, USDC, TRX, ETH, BNB | Self-hosted gateway with a fixed asset and network per instance |
| **Binance and OKX transfers** | USDT, USDC | Internal transfer to a verified recipient UID |
| **Binance Pay** | USDT | Merchant checkout and QR code |

> Alipay/WeChat Pay direct and EasyPay can both exist as backend provider instances. The frontend uses the shared `Alipay` and `WeChat Pay` names; enabled instances and their supported methods determine which provider handles checkout. Direct channels connect to payment APIs directly with lower fees; EasyPay aggregates through third-party platforms with easier setup.

> **EasyPay Provider Recommendations**: Both options below are third-party aggregators compatible with the EasyPay protocol. Pick based on the funding channel and settlement currency you need:
>
> - **Domestic channel / CNY settlement** — [ZPay](https://z-pay.cn/?uid=23808) (`https://z-pay.cn/?uid=23808`): direct integration with official Alipay / WeChat Pay APIs, fee **1.6%**; funds go straight to the merchant account with **T+1 automatic settlement**. Supports **individual users** (no business license required) with up to 10,000 CNY daily transactions; business-licensed accounts have no limit. Link contains the referral code of [Sub2ApiPay](https://github.com/touwaeriol/sub2apipay) original author [@touwaeriol](https://github.com/touwaeriol) — feel free to remove it.
> - **International channel / USDT or USD settlement** — [Kyren Topup](https://kyrenpay.com/?code=SUB2API) (`https://kyrenpay.com/?code=SUB2API`): a ready-to-launch global payment stack for AI startups with WeChat Pay and Alipay support, local-currency checkout, and USD settlement. Fees: WeChat 2.5%, Alipay 2.5%; Multiple withdrawal methods are available. Withdrawals to overseas company accounts incur a $20 fee, while USDT withdrawals incur a $30 fee plus a 0.4% transaction fee, settled in **USDT or USD**. No qualification review required — sign up and use immediately, making it the lowest barrier to entry. Withdrawal threshold is relatively high, recommended for users **who do not use domestic Chinese payment channels, cannot tolerate Stripe's 6%+ fees, have high transaction volume, and have USD or USDT channels to receive withdrawn funds**. Kyren Topup charges a $200 account opening fee; the linked signup offer **waives the opening fee**. Review the provider's current terms before use.
>
> Please evaluate the security, reliability, and compliance of any third-party payment provider on your own — this project does not endorse or guarantee any of them.

---

## Quick Start

1. Go to Admin Dashboard → **Settings** → **Payment Settings** tab
2. Enable **Payment**
3. Set the amount range and timeout, select the provider types you plan to use, and save the settings.
4. In **Provider Management**, add an instance, enter its credentials, enable it, and save.
5. Check the available methods, fees, and total on the user checkout page.

---

## System Settings

Configure the following in Admin Dashboard **Settings → Payment Settings**:

### Basic Settings

| Setting | Description | Default |
|---------|-------------|---------|
| **Enable Payment** | Enable or disable the payment system | Off |
| **Product Name Prefix** | Prefix shown on payment page | - |
| **Product Name Suffix** | Suffix (e.g., "Credits") | - |
| **Minimum Amount** | Minimum single top-up amount | 1 |
| **Maximum Amount** | Maximum single top-up amount (empty = unlimited) | - |
| **Daily Limit** | Per-user daily cumulative limit (empty = unlimited) | - |
| **Order Timeout** | Order timeout in minutes (minimum 1) | 30 |
| **Max Pending Orders** | Maximum concurrent pending orders per user | 3 |
| **Load Balance Strategy** | Strategy for selecting provider instances | Round Robin |

### Frontend Visible Method Routing

Control payments in **Settings → Payment Settings → Provider Management**:

- **Enable Payment** is the global switch; disabling it rejects all new orders with `PAYMENT_DISABLED`.
- Each provider's **Enabled** switch controls that instance. Its payment method buttons control the methods it supports. Disabling every matching instance or deselecting a method removes it from checkout and rejects direct order requests.
- A single provider source routes automatically without extra source settings. Existing configurations with multiple sources retain their source selection and compatibility routing.

The retired `payment_visible_method_alipay_enabled` and `payment_visible_method_wxpay_enabled` fields no longer control payment availability, and settings saves no longer create or update them. Legacy API fields remain for response and request compatibility; existing database values need no migration. The 2026-11-14 order guard incorrectly treated their default `false` values as active switches, rejecting orders even when global payment and provider instances were enabled. Checkout and order creation now use the same provider state.

### Load Balance Strategies

| Strategy | Description |
|----------|-------------|
| **Round Robin** | Distribute orders to instances in rotation |
| **Least Amount** | Prefer instances with the lowest daily cumulative amount |

### Cancel Rate Limiting

Prevents users from repeatedly creating and canceling orders:

| Setting | Description |
|---------|-------------|
| **Enable Limit** | Toggle |
| **Window Mode** | Sliding / Fixed window |
| **Time Window** | Window duration |
| **Window Unit** | Minutes / Hours |
| **Max Cancels** | Maximum cancellations allowed within the window |

### Help Information

| Setting | Description |
|---------|-------------|
| **Help Image** | Customer service QR code or help image (supports upload) |
| **Help Text** | Instructions displayed on the payment page |

---

## Provider Configuration

Each provider type requires different credentials. Select the type when adding a new provider instance in **Provider Management → Add Provider**.

> **Callback URLs are auto-generated**: When adding a provider, the Notify URL and Return URL are automatically constructed from your site domain. You only need to confirm the domain is correct.

### Cryptocurrency Payments

The [illustrated setup guide in Chinese](crypto-payment/README.md) shows the provider forms, callback domains, fee calculation, and checkout screens. For transfers to a personal Binance ID, select **Binance internal transfer**. Use **Binance Pay** for a merchant checkout with a QR code.

In **Settings → Payment Settings**, enable payment, select the desired provider and add an instance. These channels start unconfigured. Each instance represents one asset on one network for both top-ups and subscriptions. All active instances of the same method must agree on the fiat currency, rate and fee policy.

| Provider | Configuration and settlement |
|---|---|
| Direct USDT wallet | Enter a dedicated TRON mainnet address. A TronGrid API key helps avoid anonymous rate limits. The server checks [confirmed transfers](https://developers.tron.network/reference/get-trc20-transaction-info-by-account-address), the [solidified receipt](https://developers.tron.network/reference/gettransactioninfobyid-1), the [USDT contract](https://tether.to/en/supported-protocols/), destination, time and exact units. |
| BEpusdt | Use a public HTTPS base URL, API token, [trade type](https://github.com/v03413/BEpusdt/blob/main/docs/trade-type.md), notification and return domains. Optionally specify a receiving address. Use exact matching, synchronized prices and a 3–60 minute order timeout. [Create transaction](https://github.com/v03413/BEpusdt/blob/main/docs/api/api.md) locks the rate. The server verifies signed notifications and queries the same trade for status 2. |
| Binance internal | Enter the numeric Binance ID and read-only account HMAC key and secret. The backend checks the UID and [incoming personal transfer records](https://github.com/binance/binance-connector-python/blob/master/clients/pay/src/binance_sdk_pay/rest_api/api/default_api.py). |
| OKX internal | Enter the numeric OKX UID, read-only API key, secret and API passphrase. Select the [official domain for your region](https://www.okx.com/docs-v5/en/). Matching covers [tokens received](https://www.okx.com/docs-v5/en/#funding-account-rest-api-asset-bills-details) and [successful internal deposits](https://www.okx.com/docs-v5/en/#funding-account-rest-api-get-deposit-history). Ordinary on-chain deposits and withdrawals are excluded. |
| Binance Pay merchant | Provide Binance Pay merchant credentials and the HTTPS notification and return domains. The server creates a USDT order, [verifies the platform signature](https://github.com/binance/binance-pay-signature-examples/blob/master/python/webhook.py), then checks the prepay ID, merchant order, asset and amount with Binance. |

Internal transfers follow the account-based approach in [HashPay](https://github.com/TGDash/HashPay). Use a dedicated recipient, read-only API access and a server IP allowlist. Disable trading and withdrawals. The account UID must match its credentials. Never enter a wallet private key, seed phrase or login password. Send internal transfers by UID in the same exchange. Binance Pay merchant credentials are separate.

Use dedicated addresses and accounts. Amount and time alone cannot identify a sender's local user account. Do not share destinations with unrelated transfers or payment systems. Keep the direct wallet separate from BEpusdt. Custom gateway hosts must resolve to public addresses over HTTPS. If Clash uses Fake-IP, arrange real DNS resolution for the self-hosted BEpusdt domain. Keep the encryption key (for example, `TOTP_ENCRYPTION_KEY`) stable across all nodes and synchronize server clocks.

**Pricing and reconciliation**

- Choose CNY (default) or USD. Leave the fixed rate blank to use [CoinLore v2](https://www.coinlore.com/cryptocurrency-data-api#playground). A 60-second process cache shares prices. Missing, nonpositive or stale prices older than five minutes block live checkout. A positive fixed rate specifies fiat units per coin with up to 12 decimals and skips live pricing.
- A blank fee inherits the global rate. Enter 0 for no fee, or a percentage between 0 and 100 with up to two decimals. A 70 CNY payment with a 2.5% fee and a rate of 7 CNY per USDT costs 71.75 CNY or 10.25 USDT before any unique suffix. Existing discounts, subscription conversion and balance multipliers remain in effect.
- Direct wallets and internal transfers round up to six decimals. A collision can add up to 0.000999 units, capped at 1%. Amounts remain reserved until 24 hours past the original expiry, including paid or cancelled orders. Binance Pay uses eight decimals. BEpusdt supplies the final assigned amount within 1% of the computed quote.
- Pay the exact units shown in one transfer after fees. Keep all decimals. The authenticated **My Orders** page can resume an unexpired checkout. A price or fee change affects new orders only. Background reconciliation and authenticated verification can recover missed notifications. Only direct transfers recorded during the original payment window qualify. Late, split, incorrect and unresolved payments require manual review. Automatic refunds are disabled for these providers.
- Migrations 389 and 390 add concurrent indexes. Upgrade all application nodes and workers before enabling the new methods. Before rollback stop new orders, settle outstanding and recoverable orders, and disable the new instances. Keep the indexes and order history. Older versions cannot process these orders or edit the new credentials.

### EasyPay

Supports EasyPay V1 synchronous redirects and asynchronous API checkout. Select
the payment mode under **Provider Management → Edit → Payment Mode**:

| Option | Behavior |
|--------|----------|
| **QR Code** (`qrcode`) | Existing server-side `mapi.php` flow, displaying the returned QR or checkout URL |
| **Synchronous redirect (popup)** (`popup`) | Existing browser checkout through `submit.php` |
| **Async payment** (`async`) | Explicit server-side `mapi.php` checkout for gateways that have retired synchronous redirects |

Upgrades preserve every existing instance's mode. Legacy `api`, `redirect`, and
empty values retain their existing API behavior, including on unrelated edits.
Admins can select a different mode and switch back. New instances still default
to QR Code; no database migration is needed.

All modes use signed callbacks and upstream queries to confirm payment; a
browser return does not authorize crediting. V2 RSA-only gateways still need a
compatible V1 `mapi.php` endpoint.

| Parameter | Description | Required |
|-----------|-------------|----------|
| **Merchant ID (PID)** | EasyPay merchant ID | Yes |
| **Merchant Key (PKey)** | EasyPay merchant secret key | Yes |
| **API Base URL** | EasyPay API base address | Yes |
| **Alipay Channel ID** | Specify Alipay channel (optional) | No |
| **WeChat Channel ID** | Specify WeChat channel (optional) | No |

### Alipay (Direct)

Direct integration with Alipay Open Platform. Mobile flows return an Alipay WAP/app redirect URL. Desktop flows prefer Face-to-Face Precreate QR payloads; if the merchant has not enabled that product, the provider falls back to Computer Website Pay and also returns the cashier URL so the frontend can render a QR code or open the hosted checkout page directly.

| Parameter | Description | Required |
|-----------|-------------|----------|
| **AppID** | Alipay application AppID | Yes |
| **Private Key** | RSA2 application private key | Yes |
| **Alipay Public Key** | Alipay public key | Yes |

### WeChat Pay (Direct)

Direct integration with WeChat Pay APIv3. Supports Native QR code payment, H5 payment, and MP/JSAPI payment inside the WeChat environment.

| Parameter | Description | Required |
|-----------|-------------|----------|
| **AppID** | WeChat Pay AppID | Yes |
| **Merchant ID (MchID)** | WeChat Pay merchant ID | Yes |
| **Merchant API Private Key** | Merchant API private key (PEM format) | Yes |
| **APIv3 Key** | 32-byte APIv3 key | Yes |
| **WeChat Pay Public Key** | WeChat Pay public key (PEM format) | Yes |
| **WeChat Pay Public Key ID** | WeChat Pay public key ID | Yes |
| **Certificate Serial Number** | Merchant certificate serial number | Yes |

### Stripe

International payment platform supporting multiple payment methods and currencies.

| Parameter | Description | Required |
|-----------|-------------|----------|
| **Secret Key** | Stripe secret key (`sk_live_...` or `sk_test_...`) | Yes |
| **Publishable Key** | Stripe publishable key (`pk_live_...` or `pk_test_...`) | Yes |
| **Webhook Secret** | Stripe Webhook signing secret (`whsec_...`) | Yes |

---

## Provider Instance Management

You can create **multiple instances** of the same provider type for load balancing and risk control:

- **Multi-instance load balancing** — Distribute orders via round-robin or least-amount strategy
- **Independent limits** — Each instance can have its own min/max amount and daily limit
- **Independent toggle** — Enable/disable individual instances without affecting others
- **Refund control** — Configure refunds per instance where supported. Cryptocurrency providers do not support automatic refunds.
- **Payment methods** — Each cryptocurrency instance uses one asset and network. Other providers can offer a subset of their supported methods.
- **Ordering** — Drag to reorder instances

### Instance Limit Configuration

Each instance supports these limits:

| Limit | Description |
|-------|-------------|
| **Minimum Amount** | Minimum order amount accepted by this instance |
| **Maximum Amount** | Maximum order amount accepted by this instance |
| **Daily Limit** | Daily cumulative transaction limit for this instance |

> During load balancing, instances that exceed their limits are automatically skipped.

---

## Webhook Configuration

Payment callbacks are essential for the payment system to work correctly.

### Callback URL Format

When adding a provider, the system auto-generates callback URLs from your site domain:

| Provider | Callback Path |
|----------|-------------|
| **EasyPay** | `https://your-domain.com/api/v1/payment/webhook/easypay` |
| **Alipay (Direct)** | `https://your-domain.com/api/v1/payment/webhook/alipay` |
| **WeChat Pay (Direct)** | `https://your-domain.com/api/v1/payment/webhook/wxpay` |
| **Stripe** | `https://your-domain.com/api/v1/payment/webhook/stripe` |
| **BEpusdt** | `https://your-domain.com/api/v1/payment/webhook/bepusdt` |
| **Binance Pay merchant** | `https://your-domain.com/api/v1/payment/webhook/binancepay` |

Direct wallet and Binance/OKX UID transfers rely on read-only reconciliation and need no webhook.

> Replace `your-domain.com` with your actual domain. For EasyPay / Alipay / WeChat Pay, the callback URL is auto-filled when adding the provider — no manual configuration needed.

### Stripe Webhook Setup

1. Log in to [Stripe Dashboard](https://dashboard.stripe.com/)
2. Go to **Developers → Webhooks**
3. Add an endpoint with the callback URL
4. Subscribe to events: `payment_intent.succeeded`, `payment_intent.payment_failed`
5. Copy the generated Webhook Secret (`whsec_...`) to your provider configuration

### Important Notes

- Callback URLs must use **HTTPS** (required by Stripe, strongly recommended for others)
- Ensure your firewall allows callback requests from payment platforms
- The system automatically verifies callback signatures to prevent forgery
- Balance top-up is processed automatically upon successful payment — no manual intervention needed

---

## Payment Flow

```
User selects amount and payment method
       │
       ▼
  Create Order (PENDING)
  ├─ Validate amount range, pending order count, daily limit
  ├─ Load balance to select provider instance
  └─ Call provider to get payment info
       │
       ▼
  User completes payment
  ├─ EasyPay     → Configured synchronous redirect or API checkout with QR / H5 payment
  ├─ Alipay      → Desktop QR payload (Face-to-Face preferred, Website Pay fallback) / mobile Alipay redirect
  ├─ WeChat Pay  → Desktop Native QR / non-WeChat H5 / in-WeChat JSAPI
  └─ Stripe      → Payment Element (card/Alipay/WeChat/etc.)
       │
       ▼
  Webhook callback verified → Order PAID
       │
       ▼
  Auto top-up to user balance → Order COMPLETED
```

### Order Status Reference

| Status | Description |
|--------|-------------|
| `PENDING` | Waiting for user to complete payment |
| `PAID` | Payment confirmed, awaiting balance credit |
| `COMPLETED` | Balance credited successfully |
| `EXPIRED` | Timed out without payment |
| `CANCELLED` | Cancelled by user |
| `FAILED` | Balance credit failed, admin can retry |
| `REFUND_REQUESTED` | Refund requested |
| `REFUNDING` | Refund in progress |
| `REFUNDED` | Refund completed |

### Timeout and Fallback

- Before marking an order as expired, the background job queries the upstream payment status first
- If the user has actually paid but the callback was delayed, the system will reconcile automatically
- The background job runs every 60 seconds to check for timed-out orders
- A payment can recover an order only through the order's `expires_at` plus a 30-minute recovery window. `updated_at` changes from reconciliation writes and is not used as the deadline. Payments received after the window are acknowledged and recorded for manual reconciliation without automatic crediting.

### Refund and Concurrency Rules

- Normal balance refunds claim the order and recheck/deduct funds in one transaction. A concurrent spend that leaves insufficient funds aborts the claim without a gateway refund. Explicit forced refunds retain the available-balance behavior.
- EasyPay orders without an upstream trade number issue a real refund by merchant order number. Missing Stripe or Airwallex intent references return an error rather than synthetic refund success.
- Alipay retries reuse the request ID for the same order and refund amount. Timeouts and empty replies retain the deduction in pending state until refund lookup confirms the result. Historical request IDs remain queryable.
- Stripe callbacks select the original merchant instance before signature verification. Temporary storage or pinned-provider errors remain retryable. Delayed creation responses and reconciliation cannot overwrite an accepted trade or fulfillment lease.

Refund deductions also reclaim Activity Center uplifts proportionally from the actual redemption usage record; cash refunds continue to use the original payment snapshot. Legacy orders without that record retain their snapshot and require manual review of untraceable extra credit.

Migration `258_payment_order_gateway_precision.sql` expands the charged amount to `DECIMAL(21,3)`, preserving existing integer capacity and two-decimal values. Retain the expanded precision during binary rollback. Upgrade every payment-processing node; older nodes retain the previous recovery behavior, and rolling back reintroduces it.

Subscription deductions/revocation and refund claims share one transaction. Pending checkpoints can be replaced on retry. Uncertain gateway outcomes keep the deduction held; providers without a queryable refund ID require manual reconciliation. `REFUND_PREPARED` records the committed deduction before dispatch for crash reconciliation.

For legacy pending refunds whose holds were returned early, full non-forced settlement requires historical proof of a positive approved deduction and authoritative upstream success. Existing negative-balance debt semantics recover any spent shortfall. Records without that proof retain the old available-balance behavior and need manual review; no new debt is inferred.

User checkout locks reserve pending capacity and daily allowance, including unpaid orders within their recovery window. Explicitly disabled payment methods reject direct API checkout. Affiliate cap calculations and grants share the inviter budget lock. Admin-key authentication updates only current usage metadata, preserving concurrent revocations, rotations and scope changes.

### Merchant Limits and Rebate Reversals

Channel minimum, maximum and daily limits are hard checkout conditions, measured against the final quotation including fees. No eligible merchant means checkout is rejected. The creation transaction locks the merchant row, rereads its configuration and usage, and reserves capacity across concurrent users. Invalid limits or storage failures cannot become unlimited capacity; blank configuration or a missing channel still means no configured limit for that channel.

Daily merchant usage includes the original quotations for all orders paid on the current UTC day, including refunded orders. Recoverable unpaid orders, including cancelled, expired and failed creation attempts, reserve capacity through `expires_at + 30 minutes` across midnight. Callback amount tolerance cannot change an admitted reservation. This controls checkout quotations in this application; actual collection limits remain a provider responsibility.

Successful refunds reverse the actual historical rebate in proportion to `refund amount / original recharge amount`, rounded to eight decimals, in the same transaction as the terminal order and success audit. Current campaign settings do not change the original award. Pending or failed refunds do not reverse rebates; repeated confirmation is idempotent. Frozen awards reduce frozen quota; thawed awards reduce available quota. Any shortfall after a transfer becomes affiliate debt. Future rebates repay that debt before becoming transferable, without debiting the inviter's ordinary wallet. User and admin pages expose debt separately from available quota.

Synchronous gateway success is first persisted in the existing pending checkpoint. If local rebate or success-audit settlement then fails, the order remains pending and the existing refund finalization endpoint retries only the local transaction, without issuing another gateway refund or repeating deductions. A process interruption or storage outage before persisting the gateway receipt still needs manual reconciliation using `REFUND_PREPARED` and provider records.

Migration `259_affiliate_refund_reversals.sql` records the reversed amount per award while preserving lifetime grants for cap calculations. Historical entries without `source_order_id` need manual reconciliation; previously completed refunds are not automatically backfilled. Upgrade all payment nodes before processing refunds or changing voucher permissions. Keep migrations 258 and 259 during binary rollback. After a rebate reversal, old lazy-thaw code ignores the reversed amount, so affiliate reads and writes cannot safely resume on an old binary. Keep affiliate processing on the new version, or block all affiliate reads/writes and refunds in maintenance mode until manual reconciliation is complete; disabling new rebate grants alone is insufficient. Old binaries also lack the new voucher permission and hard merchant admission. See [Admin API](ADMIN_API.md) for updating existing keys without changing their values.

---

## Migrating from Sub2ApiPay

If you previously used [Sub2ApiPay](https://github.com/touwaeriol/sub2apipay) as an external payment system, you can migrate to the built-in payment system:

### Key Differences

| Aspect | Sub2ApiPay | Built-in Payment |
|--------|-----------|-----------------|
| Deployment | Separate service (Next.js + PostgreSQL) | Built into Sub2API, no extra deployment |
| Payment Methods | EasyPay, Alipay, WeChat, Stripe | Same |
| Configuration | Environment variables + separate admin UI | Unified in Sub2API admin dashboard |
| Top-up Integration | Via Admin API callback | Internal processing, more reliable |
| Subscription Plans | Supported | Not yet (planned) |
| Order Management | Separate admin interface | Integrated in Sub2API admin dashboard |

### Migration Steps

1. Enable payment in Sub2API admin dashboard and configure providers (use the same payment credentials)
2. Update webhook callback URLs to Sub2API's callback endpoints
3. Verify that new orders are processed correctly via built-in payment
4. Decommission the Sub2ApiPay service

> **Note**: Historical order data from Sub2ApiPay will not be automatically migrated. Keep Sub2ApiPay running for a while to access historical records.
