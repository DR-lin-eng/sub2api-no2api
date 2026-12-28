# Model Plaza

## Responsibilities

- `data/datasources/`: public model-plaza API contract (`GET /api/v1/model-plaza?compact=1`) and client-side `official_catalog` hydration.
- `presentation/pages/`: standalone and authenticated-layout page composition (`ModelPlazaPage.vue`).
- `presentation/utils/plazaHealth.ts`: health badges, deduplicated cross-group summaries, filters and formatting.
- `presentation/utils/`: pure pricing, real-time peak evaluation, and cross-group model deduplication helpers (`plazaPricing.ts`).
- `presentation/widgets/`:
  - `PlazaCommandBar.vue`: single-row 48px sticky search, compact filter popover, live peak toggle, and view switcher.
  - `PlazaModelCatalogView.vue`: default Model-First deduplicated catalog with vendor tabs, lowest price highlights, and inline cross-group comparison.
  - `PlazaMasterDetailView.vue` (`PlazaGroupSidebar.vue` + `PlazaGroupDetailPane.vue`): two-column group workbench that mounts only the active group at a time (with mobile Bottom Sheet switcher).
  - `PlazaQuickConnectDrawer.vue`: slide-over quick-connect panel linking to `/keys?action=create&group_id=` with ready-to-copy client snippets.
  - `PlazaModelPricingTable.vue`: responsive pricing table with toggleable official-price columns and mobile compact cards.
- `__tests__/`: feature-level pricing, catalog deduplication, URL query sync, and component tests.

The public route is `/model-plaza` and supports bidirectional URL query synchronization (`view`, `group`, `q`, `platform`, `mode`, `rate`, `vendor`, `exclusive`, `subscription`, `peak`) while preserving `embedded=1`. Availability and exclusive-group visibility are enforced by the backend; anonymous responses support ETag/304 and short public caching, while authenticated responses strictly use `Cache-Control: private, no-store`.

When the pricing response advertises `health_enabled`, the page refreshes `GET /api/v1/model-plaza/health` every minute while visible. The health filter uses `healthy=1`. A failed health request clears health indicators and the pricing catalog stays usable. See [health rollout and verification](../../../../docs/reviews/model-plaza-health-20261204/README.md).

The catalog and workbench filter `mode=video` by each offer's `supports_video` flag and retain support for older per-second price cards. Token and per-request video offers keep their units. Price display and rate filters use the independent video rate when enabled. Quick Connect uses the public model ID on `/v1/videos/generations`.
