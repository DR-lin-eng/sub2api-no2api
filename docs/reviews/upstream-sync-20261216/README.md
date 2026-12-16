# 2026-12-16 upstream main review

The frozen upstream boundary is `b0d97176144fddc6e860a011bb43e10397650165..3e3708377f131b084439f51fdeb435138b076a9d`. It contains 58 commits, including 26 first-parent pull requests. The machine ledger records each merge SHA, full file list, first-parent patch digest, current implementation owner, decision, capability status, and reopen condition in [UPSTREAM_PRS.json](UPSTREAM_PRS.json). The prior 2026-12-12 closure ledger is inherited by digest and remains unchanged.

This is a patch-level adaptation into the current fork, not a source-level tracking merge. The shared upstream base is an ancestor of the project baseline, while the fork has 1,657 commits after that base and uses different current owners and paths. The verifier confirms the frozen upstream patches, file lists, hashes, and owner paths without requiring the upstream head itself to be an ancestor of the adapted branch.

## Reviewed changes

Adapted the requested upstream behaviors at this repository's current owners. The reviewed PR set is #9385, #8527, #9435, #9429, #9442, #9469, #9419, #9420, #9439, #9440, #9466, #9406, #9432, #9411, #9437, #9468, #9472, #9470, #9471, #9465, #9475, #9476, #9331, #9474, #9139, and #9473.

- Non-stream client disconnect billing is available across Anthropic Messages, Chat Completions, and Responses. `gateway.non_stream_client_disconnect_timeout` defaults to 1800 seconds and accepts 0 to disable, or 30–3600 seconds. Detached upstream work retains request values, is canceled at the configured deadline, and holds user/account concurrency slots until the handler finishes. Usage uses existing idempotent billing. There are no migrations or queue-format changes.
- Account/model metadata and probing changes use current owners. Anthropic official API keys use standard probes while OAuth and relay probes preserve their existing protocol identity. Gemini model-list selection excludes mapped accounts. Cline's recommended model catalog is fetched only for its official endpoint and is merged within the existing response/model bounds. Zhipu team IDs are normalized in probe headers without changing credentials.
- Protocol changes preserve Chat-to-Responses refusal events, report content-filter truncation, terminate interrupted Anthropic-compatible streams with an error, strip the Claude billing attribution line only on the direct Gemini conversion, and normalize Gemini thinking-tier aliases for audit without changing recorded model values.
- Rate-limit, billing, and scheduling changes honor Gemini subsecond retry hints, Zhipu's stated reset boundary, short Kimi/Coding Plan frequency cooldowns when quota snapshots support them, committed rounded balance transitions, stream temporary-unschedulable rules, and sticky-account cache billing. Account/platform boundaries and existing retry budgets remain in place.
- GPT-6.2/6.3 default/system guidance is kept in the reusable developer prefix. The compact fallback is restricted to account-compatible OpenAI models and retries once only for an explicit compact request with a model-availability failure.
- Cleanup filters and confirmation show only the actual deletion scope. Composite API-key CC Switch import lets the user select Claude, Gemini, or Codex.
- Redis test setup waits for service readiness. Payment result titles are neutral. Antigravity allOf required fields have deterministic ordering.

The existing application already had bounded queues, shared response parsing, compact signals, SSE scanners, and idempotent billing. The synchronization reuses those owners. No new database schema, indexes, Ent/Wire generation, Redis keys, retry queues, or per-request catalog lookups were introduced.

## Passthrough module layout

`openai_gateway_passthrough.go` remains the public orchestration entry. Its implementation is split within the gateway package by responsibility:

- `openai_gateway_passthrough_request.go` builds upstream requests and identity headers.
- `openai_gateway_passthrough_stream.go` owns the streaming relay.
- `openai_gateway_passthrough_stream_support.go` owns stream state, output staging, and event classification.
- `openai_gateway_passthrough_stream_errors.go` maps terminal stream failures.
- `openai_gateway_passthrough_nonstream.go` handles non-stream responses and SSE-to-JSON aggregation.
- `openai_gateway_passthrough_errors.go` owns account/error outcomes and downstream error envelopes.
- `openai_gateway_passthrough_headers.go` stages response headers.

This is a source-layout refactor. Public signatures, upstream/downstream wire formats, response commit points, stream buffering and backpressure, retry budgets, and usage lifecycle remain in the same application package. The oversized-source allowlist entry was removed.

## Upgrade, rollback, and performance

There are no schema or durable state changes, so old and new binaries use the same database and Redis formats. For mixed versions, the only new configurable behavior is post-disconnect draining. Set the timeout to 0 to preserve immediate cancellation during rollout or before rollback. A completed drain request retains concurrency slots until its bounded upstream attempt and usage submission return. Rollback requires no down migration.

The hot-path review found no additional database/network calls, unbounded queues, goroutine-per-request work, or history-dependent repeated body rewrites. The Chat idle bound reuses the synchronous scanner and existing closeable-body watchdog. The Cline supplemental request is confined to manual/scheduled model synchronization, not inference. No isolated microbenchmark was justified for these bounded control-path changes.

## Project mainline catch-up

While this synchronization was underway, `origin/main` advanced to `c266fd7565c6e0e4974dfcb05101902753d7882e` with project PR #295 (`72312f72628e9bdf9f1b04e6619969eef8d34f80`). The PR retries complete OpenAI tool-result turns only for eligible transient failures before client-visible output, reuses existing failover and retry bounds, and leaves policy failures, partial output, and unsafe replays untouched. Its GitHub CI, frontend, backend, security, and Docker image checks all succeeded. Several gateway files overlap this synchronization's local owner changes. The local candidate is still based on the pre-#295 project baseline and must integrate and retest that merge before publication.

## Validation and publication

Docker Go 1.26.12 compilation, all 13 affected package suites, the full gateway unit suite, and the full backend `go test -tags=unit ./...` suite passed. Focused frontend Vitest tests passed (49 tests), frontend typecheck and ESLint passed. The full frontend suite passed 3013 of 3014 tests. Its single failure is `StripePaymentPage.spec.ts` storage-unavailable behavior, reproduced in isolation. The billing test and implementation files are unchanged in this synchronization. Docs, source-layout and repository-hygiene checks passed. See [verification receipts](VERIFICATION.json).

The baseline image and a candidate image were built. Against one isolated PostgreSQL 18/Redis 7 database, baseline and candidate were healthy together, candidate-only remained healthy, and rollback to baseline was healthy. The observed migration count was 346 after candidate startup and after rollback, with one test administrator row after rollback. The candidate image predates integration of project PR #295, which arrived on `origin/main` while this synchronization was underway. PR #295's bounded pre-output tool-result retry path and its interaction with the gateway changes still need final branch integration and validation. Push and CI remain pending. See [verification receipts](VERIFICATION.json) for image IDs and commands.
