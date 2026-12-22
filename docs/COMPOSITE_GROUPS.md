# Composite Groups

Composite groups are an admin routing layer for API keys that should choose a
concrete provider from the requested model instead of binding the key to a
single provider group. They support both built-in model detection and an
admin-configured model route registry for public model aliases.

## Supported Providers

Composite routes accept the concrete platforms in
`backend/internal/domain/platforms.go`, including Ollama Cloud and the local
multi-protocol providers. Each endpoint still requires a compatible account and
protocol; Responses WebSocket supports OpenAI and Grok.

The selected concrete platform is used for account selection, user platform
quota checks, post-usage billing, ops error platform attribution, channel
mapping/pricing lookup, and platform usage reporting.

## Route Registry

Admins can configure routes on a composite group from the group list's
`Routes` action or through the admin API:

- `GET /api/v1/admin/groups/:id/composite-routes`
- `POST /api/v1/admin/groups/:id/composite-routes`
- `PUT /api/v1/admin/groups/:id/composite-routes/:route_id`
- `DELETE /api/v1/admin/groups/:id/composite-routes/:route_id`
- `POST /api/v1/admin/groups/:id/composite-routes/preview`

Each route belongs to one composite group and contains:

- `public_model`: model identifier the client sends.
- `match_type`: `exact` or `prefix`.
- `target_platform`: concrete provider platform.
- `upstream_model`: model identifier sent upstream. If omitted, the public
  model is reused.
- `endpoint`: `any`, `messages`, `count_tokens`, `responses`,
  `chat_completions`, `embeddings`, `images`, or `gemini`.
- `priority`: lower values win after match specificity.
- `enabled`: disabled routes are ignored by runtime resolution but remain
  visible to admins.

Resolution order is explicit route first, then account ownership when enabled,
then built-in detection. When more
than one explicit route matches, exact matches beat prefix matches,
endpoint-specific routes beat `any`, longer prefixes beat shorter prefixes,
then lower `priority`, then lower route id.

For JSON-body endpoints, the gateway rewrites the request `model` field to the
route's `upstream_model` before dispatch. For Gemini native paths such as
`/v1beta/models/{model}:generateContent`, the gateway resolves `{model}` and
the handler forwards the resolved upstream model.

## Responses WebSocket

Responses WebSocket resolves the first `response.create` model in the
`responses` route domain (including `any` routes); only OpenAI and Grok targets
are supported. Like HTTP, a route's `upstream_model` replaces the model before
channel/account mapping, scheduling and billing, and the group model allowlist
checks the public model. Later turns may repeat or omit the public model, or
switch to another model only when it resolves to the same target without a
rewrite; otherwise the client must reconnect so the route and account are
selected again.

## Codex Endpoints

Composite groups also serve the direct Codex endpoints. `/backend-api/codex/models`
pins the target platform to OpenAI and reuses the same `modelcatalog` projection
(administrator overrides, live upstream fields, successful snapshots, compiled
defaults) as OpenAI groups. `/alpha/search`, `/live` and `/realtime/calls`
resolve in the `responses` route domain; Live reads `session.model` from JSON or
the multipart `session` field and rewrites it to the route's `upstream_model`.
Non-OpenAI targets return 404. `allow_live` is kept for Composite groups and
still requires a Live-capable OpenAI account.

## Account ownership and cross-platform pools

`gateway.composite_account_pools_enabled` defaults to `false`. Upgrade all
nodes before enabling it. The gateway then resolves the requested public model
against persistent account declarations in the composite group, independently
of transient cooldowns. Exact mappings and supported native declarations take
priority; wildcard accounts participate only if no exact declaration exists.
One claiming platform selects that platform; several claiming platforms form an
account pool. Explicit routes always take precedence.

Each attempt resolves channel mapping, pricing, platform quota and account model
mapping for its selected platform. Retries retain the original candidate pool,
failed-account exclusions, account priority, sticky affinity and concurrency
release behavior. Usage records retain the customer's billing group while
charging the actual platform. Existing API-key multi-group fallback rules
continue to apply. Responses WebSocket narrows the pool to OpenAI/Grok and must
reconnect for an incompatible model or routing change.

## Built-In Detection

Composite routing detects common public model IDs and provider-prefixed IDs:

- `claude-*` and `anthropic/claude-*` route to Anthropic.
- `gemini-*` and `google/gemini-*` route to Gemini.
- `gpt-*`, `o*`, `codex-*`, `text-embedding-*`, `dall-e-*`, and
  `openai/*` route to OpenAI.
- `grok-*` and `xai/grok-*` route to Grok.

Unknown or ambiguous model names fail closed with a client error instead of
guessing a provider.

## Admin Workflows

- Admins can create a group with platform `composite`.
- Admins can add, edit, delete, and preview composite model routes.
- Composite groups can copy accounts from concrete provider groups.
- Concrete provider accounts can be assigned directly to composite groups from
  account create/edit and bulk account workflows.
- Subscription payment plans can bind to a composite group when that group's
  `subscription_type` is `subscription`. The plan grants access to the
  composite group; each request is still billed and quota-checked against the
  resolved concrete provider platform.
- Channel configuration exposes composite groups in concrete provider sections.
  The channel `group_ids` payload is still flat; provider-specific model
  mapping and pricing remain keyed by concrete platform.

## Bucket 2 Setup: OpenAI + Claude + Gemini + Grok

Use one composite subscription group when one customer-facing plan should expose
model aliases across OpenAI, Claude, Gemini, and Grok without issuing separate
keys per provider.

1. Create concrete provider groups for the upstream account pools, for example
   `OpenAI Paid`, `Claude Paid`, `Gemini Paid`, and `Grok Paid`.
2. Create a `composite` group with `subscription_type` set to `subscription`.
3. Assign provider accounts directly to the composite group, or copy accounts
   from the concrete provider groups during group creation.
4. Add explicit routes for public aliases that should not rely on built-in
   model detection:

   | Public model | Endpoint | Target platform | Upstream model |
   | --- | --- | --- | --- |
   | `all/gpt-5` | `responses` | `openai` | `gpt-5` |
   | `all/claude-sonnet` | `messages` | `anthropic` | `claude-sonnet-4-6` |
   | `all/gemini-pro` | `gemini` | `gemini` | `gemini-2.5-pro` |
   | `all/grok` | `responses` | `grok` | `grok-4.3` |

5. Configure channel pricing and model mapping under the concrete platforms
   named in each route. Composite routing does not create pricing records.
6. Create a subscription payment plan for the composite group.

The same composite group can also rely on built-in detection for standard model
names such as `gpt-*`, `claude-*`, `gemini-*`, and `grok-*`. Explicit routes are
recommended for bundled plan aliases because they make endpoint, provider, and
upstream model attribution reviewable in the admin UI.

## Account selection errors

To customize a local 503 when a Composite group cannot select an account, add
an enabled error passthrough rule on the Accounts page. Enter
`composite_no_available_accounts` as a standalone keyword. Choose the routed
provider or leave the platform list empty. In a pool, the highest-priority
matching rule across candidate providers wins. A resolved target takes precedence.

To return a 429 with your own message, disable status and message passthrough
and set the response code and message. The rule also supports the existing
monitoring option. It covers Messages, token counting, Chat Completions,
Responses, and Gemini generation. Unsupported models, classified rate limits,
storage errors, and real provider errors keep their own handling.

Wait until all nodes have upgraded before enabling this keyword. Disable the
rule before rolling back. Older nodes treat its keywords and status codes as
ordinary provider error conditions.

## Limits

Composite routes choose a concrete provider and upstream model; they do not
create synthetic model metadata, pricing, or upstream capability records by
themselves. Keep channel pricing/model mapping configured for the concrete
provider platforms that the routes target.

Account ownership is based on declared models. It does not provide:

- AUTO smart-routing among multiple providers for the same abstract task.
- Protocol-agnostic provider decoupling or a LiteLLM-style adapter rewrite.
