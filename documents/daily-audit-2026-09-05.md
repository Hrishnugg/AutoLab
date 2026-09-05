# AutoLab Daily Audit — 2026-09-05

**Auditor**: automated review (Claude, scheduled routine)
**Branch**: `claude/happy-franklin-9xqfn4`
**HEAD**: `a1afd1e` (Merge PR #14 — engineer-v2 slice 4c signal-lifecycle)
**Last activity on `main`**: 2026-06-08 (repo has been quiet ~3 months since the engineer v2 line landed)
**Build & test signals**: `go build ./...` clean · `go vet ./...` clean · `gofmt -l` clean · `go test ./...` → 44/44 packages pass
**Migrations**: 000001 → 000038 present, sequential, tested by `internal/testdb/migrations_test.go`
**Code size**: 78,091 LOC Go (154 source / 92 test files) · 14,863 LOC TS/TSX in `web/src`

## Executive summary

The tree is in good working order — everything builds, everything tests green, formatting is clean, migrations round-trip. The engineer v2 line (slices 1 → 4c) is the dominant change since April: five new packages (`engineer2`, `critic`, `mcpserver`, `opencode`, `workspace`) plus eight migrations (000031–000038). Each new package ships with dedicated tests and a live E2E harness.

The most important finding is a **P1 authentication gap on the new MCP surface** (`/api/v1/mcp/engineer/*`). It is mounted outside every auth middleware, and the bearer-token model it advertises is not verified server-side — anyone who can reach the port and knows a session UUID can drive signals into an in-flight engineer session. This is the one item that warrants attention this week.

Below that, findings are a mix of quality-tightening (concurrency edges in the new signal bus, a `Dispatcher.Stop` placeholder-leak race, unvalidated fetches on 12 frontend list pages) and cleanup (log a decade of `pgx.ErrNoRows` direct comparisons, three files past 1.3 kLOC).

---

## Severity legend

- `P1` — production-serious defect, security exposure, or workflow blocker
- `P2` — meaningful operator-facing defect
- `P3` — minor defect, hidden schema drift, or code-quality risk
- `P4` — informational / stylistic

---

## Findings — most severe first

### P1 — MCP endpoint is unauthenticated

- **`internal/httpserver/router.go:109-111`** — `/api/v1/mcp/engineer` is mounted outside every auth middleware (no admin-token gate, no bearer verification, no CORS/Origin check). `mcpserver.SignalHandlers` exposes writes that can kill or reroute in-flight engineer sessions: `autolab_declare_blocked`, `autolab_declare_ready_for_review`, `autolab_request_architect_revision`.
  - **Reproduce**: `curl -X POST http://localhost:8080/api/v1/mcp/engineer/ -H 'Authorization: Bearer session:<engineer_session_id>:x'` — the tool call goes through as long as the session exists.
  - **Fix (short)**: gate the mount behind loopback/Origin, add a required bearer that has to match a stored hash on `engineer_sessions`.

### P1 — MCP bearer tokens are never verified

- **`internal/mcpserver/session_helpers.go:19-45`** and **`internal/engineer2/dispatcher.go:610-616`** — `generateMCPBearerToken` builds `session:<id>:<random>` at dispatch, but the random suffix is never persisted. `currentEngineerSessionContext` only checks that the parsed session ID exists in the DB — the opaque suffix is used as a non-empty sentinel and thrown away. Combined with the previous finding, possession of a session UUID (which leaks into audit events, workspace files handed to opencode, and logs) is sufficient to impersonate that session's MCP client.
  - **Fix**: store `sha256(token)` on `engineer_sessions` (or a sidecar `engineer_session_tokens` table); compare with `subtle.ConstantTimeCompare` on every MCP call.

### P2 — SignalBus `Publish` / `Release` can panic on send-to-closed channel

- **`internal/mcpserver/signal_bus.go:100-113`** — `Publish` reads the channel under `RLock`, releases, and then sends non-blockingly. `Release` (called from session `Kill`, budget breach, or blocked-signal cleanup) can close the same channel between the `RUnlock` and the `select`, panicking the process with "send on closed channel".
  - **Reproduce**: a targeted race test spinning `Publish` and `Release` on the same session id.
  - **Fix (short)**: promote `Publish` to a full `Lock` around the send, or `recover()` around the send and return `ErrSessionNotListening`.

### P2 — Admin token-management is self-elevatable when `OPERATOR_ADMIN_TOKEN` is unset

- **`internal/httpserver/router.go:194-197`** + **`internal/api/handlers_admin_tokens.go`** — When the env token is unset (documented "dev-without-env" legacy path), the whole admin group is installed with no middleware, including `POST /admin/tokens`. On a production deploy that forgets the env var at first boot, any reachable caller can mint a persistent, DB-backed `op_…` token that will survive the later env-var enablement.
  - **Fix**: require the env token unconditionally on the token-management routes, even when other admin routes stay legacy-open. Better: fail-closed when the env token is unset outside a dev build tag.

### P2 — Three visibly non-functional proposal action buttons

- **`web/src/routes/proposals/index.tsx:365-374`** — `Reject`, `Request Revision`, `Approve` render with no `onClick` handler; clicks are silent no-ops. Operators will assume they've dispatched a decision when they haven't. Approve DOES have a real endpoint on the backend (`POST /admin/proposals/{id}/approve`), so this is purely a wire-up gap on the click path.

### P2 — 12 list pages skip zod validation at the fetch boundary

- **`web/src/routes/{dashboard,audit,research,jobs/index,artifacts/index,experiments/index,entities,llm,manifests/index,memory,council,discovery}/index.tsx`** — All use raw `fetchApi<T>()` with a TypeScript cast; the response envelope is never validated. Schemas exist for most (`web/src/lib/schemas/*.ts`); only detail pages call `fetchApiParsed`. Any backend field rename here fails with `.toLocaleString of undefined` at render time, not with a `contract_violation` at the fetch boundary. Currently masked because the backend hasn't been renaming fields.

### P3 — `Dispatcher.reserveExperiment` inserts a placeholder that can leak on `Stop`

- **`internal/engineer2/dispatcher.go:310-343`** — `reserveExperiment` installs a placeholder `dispatchedSession{cancel: func(){}, done: make(chan struct{})}`; the real cancel + goroutine-linked `done` are attached later in `runSupervisedSession`. If `Dispatcher.Stop(ctx)` fires in that window it captures the placeholder, calls a no-op cancel, and blocks on a `done` no one will ever close — falling back to `ctx.Err()` while the eventual session goroutine leaks.
  - **Fix**: insert the entry only once the goroutine is spawned, or have `reserveExperiment` supply a `done` channel that the caller commits to closing on every error path.

### P3 — `runSupervisedSession` drops its request context silently

- **`internal/engineer2/dispatcher.go:326-343`** — The passed `ctx` is discarded (`_ = ctx`) and replaced by `context.WithCancel(context.Background())`. The decoupling is intentional (session must outlive the HTTP request), but the anonymous drop obscures the intent, and it means HTTP cancellation on `POST /admin/engineer/dispatch` neither reaches the session nor emits a log line. Add a comment or a named `_ context.Context` and log the decoupling.

### P3 — `taste` diagnostics schema hides `version_name` drift

- **`web/src/routes/taste/index.tsx:276`** reads `diagnosticsData?.version_name` but **`web/src/lib/schemas/taste.ts`** never declares it — the value only survives because of `.passthrough()`. A backend rename would silently show `—` with no drift signal. Fix by adding `version_id` / `version_name` explicitly.

### P3 — `threads.ts` schema tolerates PascalCase leakage

- **`web/src/lib/schemas/threads.ts:32-46`** — `latest_experiment` accepts both snake_case `id/name/status/cost_cents` AND a nested `experiment: { ID, Name, Status }` PascalCase blob (plus `runs[].CostCents`). This is a workaround for `internal/research/store_experiments.go:16` — the `Experiment` and `ExperimentRunDetail` types have no `json:` tags. The dual-shape schema masks the drift instead of forcing a fix.

### P3 — Detail-page errors bypass `formatApiError`

- **`web/src/routes/{experiments,proposals,threads,manifests,artifacts,jobs}/$*.tsx`** — Every detail page renders a static string like `Failed to load experiment` on error rather than threading `error` through `formatApiError`. `contract_violation` and other actionable `ApiError.code` values are lost. `admin-tokens/index.tsx` and `engineer-sessions/$sessionId.tsx` are the two pages that do this correctly.

### P3 — Discovery page has zero zod schema

- **`web/src/routes/discovery/index.tsx:9-62`** — `DirectionWatch`, `ScoutFinding`, `DiscoveryEntry`, `DiscoveryTask`, `DiscoveryTaskResponse` are all hand-written inline TS interfaces. No matching zod schema anywhere in `web/src/lib/schemas/`; this is the only major page with no schema file at all.

### P3 — `WorkflowKind` search-param enum is too narrow

- **`web/src/lib/schemas/search.ts:12-19`** — `WorkflowKindValues` accepts 6 coarse buckets (`scout`, `architect`, `review`, `council`, `engineer`, `discovery`) while `jobs.ts:WorkflowKindSchema` and the backend accept ~20 concrete kinds (`manifest_refresh`, `scout_source_scan`, `strategic_council`, …). Pasting `/jobs?workflow_kind=manifest_refresh` silently drops the filter to "All Kinds".

### P3 — Admin decode paths lack `MaxBytesReader`

- **`internal/api/handlers.go:172`** (`decodeJSONBody`) and every admin decode site — no `http.MaxBytesReader` wrap. `DisallowUnknownFields()` is applied (good), but bodies are unbounded. An authenticated operator (or an unauthenticated caller inside the legacy-no-token window) can send arbitrarily large payloads. A 64–256 KiB cap fits every current admin payload.

### P4 — Cleanups

- **`err == pgx.ErrNoRows` → `errors.Is(err, pgx.ErrNoRows)`** across 19 call sites in `internal/research/{discovery_mesh,engineer_contracts,engineer_tool_calls,operator_control,strategic_council,workflow_runs}.go`. Not a live bug (pgx v5 returns the sentinel unwrapped) but any future wrapper flips "no row" → 500.
- **Files past 1.3 kLOC**: `internal/engineer/service.go` (1672), `internal/research/discovery_mesh.go` (2105), `internal/research/manifest_context.go` (1314), `internal/strategic/service.go` (1623), `internal/taste/service.go` (1384). `engineer/service.go` in particular now mixes legacy engineer, reviewed-launch orchestration, and post-run critic wiring.
- **`internal/opencode/ingest.go:31-33`** — `assistantMessages` is a singleton map keyed by opencode messageID; a stuck session that never emits `session.idle` accumulates snapshots forever. Bound the map or drain on `session.deleted`.
- **CORS `AllowedHeaders`** in `internal/httpserver/router.go:94` omits `X-Operator-Token`. Not a security issue (same-origin dev proxy hides it today), but the config no longer truthfully reflects the auth model.
- **CI workflows** (`.github/workflows/{test,e2e}.yml`) — third-party actions pinned to major-tag (`@v4`/`@v5`/`@v6`) rather than SHA; no explicit `permissions:` block, so jobs inherit the default `GITHUB_TOKEN` scope. `permissions: contents: read` would be a cheap least-privilege improvement.

---

## Admin-gate matrix (delta from CLAUDE.md audit)

Every mutating route is inside the admin gate group, conditional on `OPERATOR_ADMIN_TOKEN`. Diagnostic endpoints (`/admin/live-stats`, `/admin/metrics`, `/client-errors`) are intentionally ungated and don't leak secrets (`redactSecrets` runs on client-error payloads before logging). Full list is enumerated in the security agent's transcript; nothing new added versus CLAUDE.md except that `POST /admin/tokens` inherits the same conditional install and therefore the P2 self-elevation risk.

---

## What's holding up well

- **Backend hygiene**: 60% test-to-source ratio (92/154 in `internal/`). Every new engineer2 slice landed with per-file tests plus a live E2E harness (`internal/engineer2/e2e_test.go`, 812 LOC).
- **Operator-token slice** (migration 000030 + `operator_tokens.go` + `auth_validator.go`) is a textbook implementation: sha256 hashing at rest, `subtle.ConstantTimeCompare` on both auth paths, raw token returned exactly once at issuance, `token_prefix` stored for UX, operator name threaded onto request context for audit attribution.
- **Client-error redaction** (`internal/api/handlers_admin.go:70-93`) is defense-in-depth done right — multiple regex classes applied to both message and stack, dev-token prefix explicitly covered.
- **Migration reversal test** (`internal/testdb/migrations_test.go`) round-trips 000031–000038 down and back up, and asserts both table absence and CHECK-constraint tokens. Strong guard against migration drift on the engineer v2 line.
- **`LiveUpdatesProvider`** on the frontend is genuinely well-engineered: exponential backoff + jitter, `connectRef` shim to avoid stale-closure self-reference, per-registration throttling with delayed flush, hidden-tab batching that drains on `visibilitychange`, `online`/`offline` handlers, no leaks on unmount.
- **`admin-tokens` and `engineer-sessions` pages** are the current template for "how a page should be built": `fetchApiParsed` everywhere, `formatApiError` on error branches, mutations invalidating query keys, refetch polling gated on `status === 'running'`.

---

## Recommended actions (ranked)

1. **This week, security first**: gate `/api/v1/mcp/engineer` behind loopback/Origin AND persist a hashed bearer on `engineer_sessions`; verify it on every MCP call. Fixes both P1s together.
2. **This week, security tail**: require the env admin token unconditionally on `POST /admin/tokens{,/…}` so a fresh deploy cannot be self-elevated to a persistent DB-backed operator token.
3. **Concurrency**: close the `signal_bus.Publish` / `Release` race (full `Lock` around the send is the simplest correct fix) and land a stress test in `internal/mcpserver/signal_bus_test.go`. Fix the `Dispatcher.reserveExperiment` placeholder leak in the same PR.
4. **Frontend contract discipline**: ship `fetchApiParsed` to the 12 list pages that still cast; reconcile `TasteDiagnosticsSchema` and `WorkflowKindValues` with the backend; delete the PascalCase branches in `threads.ts` after adding `json:` tags to `internal/research/store_experiments.go:Experiment`.
5. **User-visible defect**: wire the three no-op proposal action buttons in `web/src/routes/proposals/index.tsx:365-374` to `POST /api/v1/admin/proposals/{id}/approve` (and equivalent reject/revision endpoints if they exist; otherwise add them or hide the buttons).
6. **Housekeeping**: sweep `err == pgx.ErrNoRows` → `errors.Is(...)` across the six research files; wrap `decodeJSONBody` in a `MaxBytesReader`; add `permissions: contents: read` to both CI workflow jobs.

---

## Feature spotlight — one candidate for the roadmap

### "Live Experiment Metric Streaming" (build on existing WebSocket broker)

**What it is**: replace the current polling-based experiment detail page with a live-metric stream. When a Modal/local_python run emits a new metric snapshot, `engineer.Sync` (or a new `engineer2` supervisor callback) publishes an `experiment.metrics` event on the `live` broker; the operator UI subscribes and updates the run's loss/reward/throughput plots in real time — no page refresh, no cache-invalidation dance.

**Why now**:

- The pipeline just got its most substantial upgrade in six months (engineer v2 with per-session supervisors, critic in the post-run loop, failure diagnostics). Operators are about to run more runs, more frequently, and want to catch runaway trajectories early.
- The infrastructure is already sitting there. `internal/live/` already publishes on 17 topics and hands the frontend a re-connecting `useLiveSubscription`. The engineer v2 signal bus (`internal/mcpserver/signal_bus.go`) already speaks in structured signal envelopes — adding a `metric_snapshot` variant is a small delta.
- The frontend's `LiveUpdatesProvider` batches by throttle window and hidden-tab visibility, so a fanned-out metric stream would coalesce cleanly for the human at the terminal without pounding React state.
- It ties together three otherwise-loosely-coupled workstreams: engineer2 supervisor lifecycle, the metrics endpoint (`/admin/metrics`), and the experiment detail page. Today those live at different refresh cadences (2s / 15s / on-nav).

**Suggested slicing** (roughly two weeks of focused work):

1. **Signal spec + producer**: define `MetricSnapshot { experiment_id, run_id, step, wall_time, metrics: map[string]float64 }` in `internal/live/events.go`; teach the Modal + local_python providers to emit it whenever the run reports a new step. Persist to a bounded `experiment_run_metrics` table (rolling window, e.g. last 5k snapshots per run) via migration 000039.
2. **Broker wiring**: publish on `experiments.metrics` (and cache-invalidate the run-detail cache slice).
3. **Frontend subscription**: extend `web/src/lib/live-updates.tsx` with a typed `useMetricStream(runId)` hook; render a lightweight sparkline (existing `web/src/lib/format.ts` has the pieces).
4. **Backfill**: on run-detail mount, page the persisted snapshots so the plot is populated before the first live event.
5. **Guardrail hook**: extend the engineer v2 supervisor to consume the same stream and auto-`autolab_declare_blocked` when a configured metric threshold is breached (loss NaN, reward flat for N steps). This closes the loop with the recent `critic` and failure-diagnostics work.

**Prerequisite / gating**: the MCP auth hardening (finding P1 above) should land first — a broadcast metric stream is a bigger juicier target if the surface underneath it still allows anonymous signal writes.

---

*Report file: `documents/daily-audit-2026-09-05.md` — placed here per the daily-audit routine's specification.*
