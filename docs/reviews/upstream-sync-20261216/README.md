# 2026-12-16 upstream main review

The frozen upstream boundary is `b0d97176144fddc6e860a011bb43e10397650165..3e3708377f131b084439f51fdeb435138b076a9d`. It contains 58 commits, including 26 first-parent pull requests. The machine ledger records each merge SHA, full file list, first-parent patch digest, current implementation owner, decision, capability status, and reopen condition in [UPSTREAM_PRS.json](UPSTREAM_PRS.json). The prior 2026-12-12 closure ledger is inherited by digest and remains unchanged.

This is a patch-level adaptation into the current fork, not a source-level tracking merge. The shared upstream base is an ancestor of the project baseline, while the fork has 1,657 commits after that base and uses different current owners and paths. The verifier confirms the frozen upstream patches, file lists, hashes, and owner paths without requiring the upstream head itself to be an ancestor of the adapted branch.

See the [2026-12-17 follow-up](../upstream-sync-20261217/README.md) for corrections, additional tests and the current closure ledger.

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

While this synchronization was underway, `origin/main` advanced to `c266fd7565c6e0e4974dfcb05101902753d7882e` with project PR #295 (`72312f72628e9bdf9f1b04e6619969eef8d34f80`). The PR retries complete OpenAI tool-result turns only for eligible transient failures before client-visible output, reuses bounded history, failover and retry controls, and leaves policy failures, partial output, and unsafe replays untouched. It is integrated at the gateway's split passthrough, stream, HTTP, WebSocket and handler owners in local merge commit `28e730fb4`. The merged gateway, handler and full backend unit suites passed in Docker. PR #295's GitHub CI, frontend, backend, security and Docker image checks all succeeded.

## Validation and publication

Docker Go 1.26.12 compilation, all 13 affected package suites, the merged gateway and handler unit suites, and the full backend `go test -tags=unit ./...` suite passed. The full frontend suite passed all 3014 tests after making the storage-unavailable test stub the actual `localStorage` instance. Frontend typecheck and ESLint passed. Docs, source-layout and repository-hygiene checks passed. See [verification receipts](VERIFICATION.json).

The first PR CI run found two test/setup issues. The browser-storage test now simulates the browser's throwing `window.localStorage` accessor, which is stable across the repository's parallel Vitest workers. The Redis integration test helper imports `time` for its startup timeout. The test fixes landed in `50f09d22d3b225a31ba5ad345bac198c2fb19147`. The final PR head `aa86c89c38899f0b4b3b7d0a7e2c96cc3813d60f` passed both CI runs' backend unit and integration suites, race checks, frontend shards, lint, security and Docker image build. The PR-triggered `shell` job passed. The duplicate push-triggered shell job also passed before merge.

The baseline image and integrated candidate image were built. Against one isolated PostgreSQL 18/Redis 7 database, baseline and integrated candidate were healthy together, candidate-only remained healthy, and rollback to baseline was healthy. The migration count was 346 after candidate startup and rollback, with one test administrator row after rollback. The first rollback readiness probe ran immediately after container start and got connection refused; the next readiness check returned HTTP 200 and Docker reported healthy. PR #296 was squash-merged as b99f3c4fbae0865ad451a9e4b753b1fb0ef8405b. Post-merge main CI, Security Scan and Docker Image workflows passed on that exact SHA. See [verification receipts](VERIFICATION.json) for image IDs and results.
