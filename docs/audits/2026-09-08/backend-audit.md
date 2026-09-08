# AutoLab Backend Audit

Scope: `cmd/lab/`, `internal/` (~78k Go LOC total across app + tests), `migrations/000001–000038`, `workers/`, `scripts/`.
Date: 2026-09-08.

---

## 1. Overall architecture health

The pipeline (Ingest → Scout → Architect → Reviewer → Council/Strategic → Engineer/Engineer2 → Chronicler → Manifests → Memory) is wired through a single composition root at `internal/app/app.go:123-691`. Each stage is an interface-typed dependency threaded into `api.NewHandler(...)` and the `automation.DiscoveryLoop`. Coupling is disciplined: every stage service depends only on `*research.Store` + `providers.AnalysisProvider` + peer schedulers, and services are wired with `WithXxx` builder methods rather than 15-arg constructors.

- The **provider pattern is consistent**: `providers.AnalysisProvider` (`internal/providers/analysis.go`) and `providers.ComputeProvider` (`internal/providers/compute.go:58`) both have a registry (`AnalysisRegistry`, `Registry`), a `mock` implementation, and 5+ live implementations (openai/anthropic/gemini/deepseek/kimi; modal/local_python/mock). The registry-lookup pattern is used everywhere, so provider swaps are a config knob.
- **Engineer v1 vs Engineer v2 coexist.** `internal/engineer/service.go` (~1670 lines) is the traditional Modal/local-python dispatcher; `internal/engineer2/` is the OpenCode-driven interactive engineer. `automation.DiscoveryLoop` prefers v2 when configured (`internal/automation/discovery.go:239-255`), falling back to v1. The line between the two is now blurring — `engineer2` still calls back into `engineer.Service.LaunchReviewedWorkspace` for "launch_full" (`internal/app/app.go:831-854`) — which is a good bridge but adds a mutual dependency worth watching.
- The `research.Store` (`internal/research/*.go`, ~18.5k lines) is the god-store of the codebase; every stage talks to it. It's now spread across ~30 files by concern (store_experiments, store_scouts, store_proposals, thread_programs, taste_build4, etc.), but it's essentially one blob with one broker hooked in. See §9.
- The 15s TTL cache + broker-driven invalidator for `/control-plane/overview` (`internal/app/app.go:666`, `internal/api/handlers_admin.go:99-137`) is a clean pattern; overview aggregations run 27 subselects in a single query (`internal/research/operator_control.go:915-943`) but that cost is amortized well.

Overall: architecture is coherent for the size, and stages are cleanly decoupled behind interfaces. Watch items are the size of `research.Store`, the memory-embedding fake (see §6), and the growing engineer/engineer2 duality.

---

## 2. Correctness / potential bugs (high-signal)

- **Memory service uses a fake FNV hash "embedding", not real semantic embeddings** — `internal/memory/service.go:190-227`. `embedText` builds a 1536-D vector by hashing tokens with fnv64a and toggling signs. The pgvector `ivfflat` index on `memory_chunks.embedding` (`migrations/000001_initial.up.sql:329-330`) then ranks by cosine distance over these hash vectors — effectively bag-of-words similarity, not semantics. This has real product consequences (see §10, feature recommendation).
- **`cache.SingleValue[T]` leaks `inflight` on panic** — `internal/cache/ttl.go:53-67`. `load(ctx)` runs outside the mutex; if it panics, `c.inflight = nil; close(ch)` in the fixup block never runs, and every subsequent `Get` for that key will `select` on a channel that nothing will ever close (deadlock). Wrap the load with a `defer` that always clears `inflight` on exit (panic + normal path).
- **Admin audit trail is untrusted operator-attribution.** The middleware resolves the operator name from the DB token and stashes it via `api.WithOperatorName` (`internal/httpserver/router.go:44-53`), but only `handlers_admin_tokens.go:55,89` actually reads it back. Every other admin handler writes `ActorRef: "human"` (`internal/api/handlers_experiments.go:272,317`), `ActorRef: defaultResolvedBy(request.ResolvedBy)` (`handlers_council.go:160`), or `ActorRef: approvedBy` from the request body (`handlers_proposals.go:319`). One operator can attribute an approval to another operator by lying in the JSON body. Threading `OperatorNameFromContext(ctx)` into every audit event is a small, high-leverage fix.
- **Token issue/revoke is not persisted to `audit_events`.** `handlers_admin_tokens.go:56-61,90-93` only slog.Info. Given operator_tokens is a security boundary, we need immutable audit rows (`operator_token.issued`, `.revoked`).
- **`live.Broker.Publish` invokes `onDrop` under the write lock** — `internal/live/broker.go:198-200`. If a caller ever wires a drop handler that Publishes or Subscribes back into the broker, we deadlock. Trivial to fix by capturing the handler + counters, releasing the lock, then invoking.
- **`live.Broker.SetDropHandler` acquires the write lock via `b.mu.Lock()`** (`internal/live/broker.go:153-155`) even though `onDrop` is read under lock; the field is written after the map is already published. Not a bug, just cheaper as an atomic if hot.
- **`jobs.Manager.Submit` (in-memory path) launches a goroutine that never observes cancellation** — `internal/jobs/manager.go:110`, then `executeMemory` at `manager.go:479` runs `run(context.Background())`. During shutdown, in-memory jobs are neither cancelled nor waited for; only the persisted worker loop is (via `wg.Wait()` at `manager.go:239`). If any caller uses `Submit`, shutdown may terminate mid-flight silently.
- **Engineer2 supervisor prompt goroutine can outlive `Run`.** `internal/engineer2/supervisor.go:143-146` spawns `session.DispatchPendingPrompt(ctx)` but never `promptErrCh = nil`s before the outer function may exit through other cases; if the loop returns via `<-ctx.Done()` before the prompt goroutine finishes, the goroutine may still send on a 1-buffer channel with no receiver — buffered send succeeds, but the goroutine is untethered from any WaitGroup. Practical effect: transient, but during shutdown you can leak this goroutine per dispatched session.
- **`engineer2.Dispatcher.runSupervisedSession` deliberately drops the request ctx** — `internal/engineer2/dispatcher.go:326-343` (`_ = ctx` on line 342). The supervised session runs on `context.Background()` with a `Dispatcher.Stop`-driven cancellation. If a caller ever cancels their request context expecting propagation, the session keeps running. It's documented via `Stop()` but easy to mis-use.
- **Modal `sdkModalClient.waitForCompletion` uses `context.Background()`** — `internal/providers/modal.go:459`. Combined with the in-memory `runs` map (`modal.go:294-296`), a process restart:
  1. loses every in-flight Modal sandbox handle,
  2. yields `ErrProviderRunNotFound` on the next sync → each is marked `provider_run_expired`,
  3. leaves the sandbox running (billing) in Modal until Modal's own idle timeout.
  This is both a bug and a cost issue — see §10 for a related feature suggestion.
- **`internal/engineer2/supervisor.go:127-141` stream goroutine can send twice on capacity-1 channel** if `ctx.Done()` fires and simultaneously `stream.Next()` returns false; the two paths race on `streamErrCh`. Buffered-1 mostly saves us, but the code is fragile. `select { case streamErrCh <- err: default: }` on both writes would remove the class.
- **`live.Broker.Publish` iterates `subscribers` under the WRITE lock but sends non-blocking, so subscribers are fine — but note `Stats()` (`broker.go:224-248`) uses `RLock`; if a subscriber's slog handler (installed via `SetDropHandler`) is slow, publish contention rises. Realistic under fan-out to many operator tabs.
- **`live.NewUpdate` returns nil-`Refs` when the argument list is empty**; consumers must be defensive. `Subscription.Matches` (`internal/live/broker.go:108`) handles that correctly (empty refs → topic-only match).
- **`translateExperimentStatus` in `store.go:100-115` collapses `timed_out` to `failed` for experiments even though `experiment_runs.status` distinguishes the two** — the collapsing is intentional but means the operator can't tell timeouts apart from failures at the experiment level.
- **`ClaimNextWorkflowRun` (`internal/research/workflow_runs.go:392-473`) does `attempt = wr.attempt + 1` on claim**, and `StartWorkflowRun` (`workflow_runs.go:511-531`) also increments attempts. Engineer2 uses `StartWorkflowRun` on manually-created `engineer_session` / `engineer_iteration` workflow rows that never enter the claim path, so no double-increment in practice, but any future code that claims-then-starts will double-count.
- **String matching for domain errors is brittle**: `internal/api/handlers_experiments.go:263,308` (`strings.Contains(err.Error(), "no active run found")`), `handlers_experiments.go:490` (`"active run already exists"`), and `operator_control.go:159,223-225,227` (manifest-scope + artifact-store text matches). These are un-typed sentinel errors dressed as strings. Recommend `errors.Is(...)` against exported sentinels.
- **`decodeJSONBody` disallows unknown fields globally** (`internal/api/handlers.go:180-186`). This is generally fine but silently breaks minor version compatibility if the frontend ever sends a new field ahead of a rolled backend.
- **`internal/api/handlers.go:139` fixes the overview cache TTL at 15s** with no way to disable in tests — the tests wire the handler with `nil` deps so `overviewCache` still exists; if a future test hits `GetControlPlaneOverview` it may cache a stale nil DB result across cases. Cosmetic today.

---

## 3. Concurrency & shutdown

Shutdown wiring in `App.Run` (`internal/app/app.go:1284-1344`) is careful:
- SIGTERM/SIGINT via `signal.NotifyContext` cancels the shared ctx.
- Background jobs run in a `sync.WaitGroup` and are `wg.Wait()`ed after `server.Shutdown`.
- `engineerRuntime.Stop(ctx)` cancels every in-flight dispatched session and waits for `done` channels (`internal/engineer2/dispatcher.go:134-154`).
- DB pool closes last.

Gaps:
- **In-memory `jobs.Manager.Submit` goroutines aren't part of any WaitGroup** (§2 finding). They may be interrupted mid-flight.
- **`api.Handler.StartOverviewCacheInvalidator` goroutine** (`internal/api/handlers_admin.go:113-137`) is spawned but never joined — it exits on `ctx.Done` but shutdown doesn't wait for it. Harmless in practice (no side effects) but the pattern is different from every other background worker.
- **The live WebSocket per-connection reader goroutine** (`internal/api/live.go:59-81`) has no shutdown drain; `defer conn.Close()` in the request goroutine unblocks `ReadJSON`, so this is fine, but relies on that ordering.
- **Discovery cycle is fail-fast** (`internal/automation/discovery.go:149-303`): a single stage error (arxiv, scout, architect, reviewer, council, engineer, sync, chronicler, memory) aborts the whole cycle. A slow-ticking cycle every 30m means one bad stage blocks discovery, taste refreshes, and memory embedding until the next tick. Consider per-stage error isolation (log-and-continue for most, only hard-abort on arxiv sync since it's the seed).
- **`ClaimNextWorkflowRun` uses `FOR UPDATE SKIP LOCKED`** (`internal/research/workflow_runs.go:410`), safe for the 3-worker pool.
- HTTP request timeout is 15m by default (`config` + `httpserver.NewRouterWithOptions`), consistent with LLM latencies.

---

## 4. Data layer

- **pgx/v5** with `pgxpool`. `postgres.Open` (`internal/postgres/postgres.go:28-59`) pings on open and closes on failure. Good.
- **38 migrations, ordered numerically, run in ascending order** via `scripts/migrate.sh`. Constraints on `workflow_runs.workflow_kind` and `proposals.status` have been evolved via `DROP CONSTRAINT IF EXISTS` + `ADD CONSTRAINT` (e.g. `migrations/000015`, `000016`, `000021`, `000026`, `000031`). Multiple migrations rewrite the same CHECK constraint — safe but audit-noisy; if any historical row has a value not in the current allowlist, migration 000031 will fail at ADD. Worth a rehearsal on staging.
- **Risky migrations:**
  - `000031_engineer_sessions.up.sql:1-33` broadens the `workflow_kind` check to include `engineer_session`, `engineer_iteration`, `critic_review`, `strategic_council`, `taste_*`, `scout_*`. If a prior migration left rows with a legacy value (or the app wrote through the ORM ahead of the migration), this fails hard.
  - `000038_git_artifact_kinds.up.sql` — pure ADD, safe.
  - `000029_operator_control_plane.up.sql:41-70` creates a view `effective_thread_allocations` that FULL OUTER JOINs `thread_allocations` with `thread_allocation_overrides`. Correctness matters here because operator-facing dashboards read it.
  - `000027_manifest_index_cleanup` — worth a look before any large deploy; unique-index churn can lock briefly.
- **N+1 patterns:**
  - `research.Store` overall avoids N+1 via LATERAL joins (see `handlers_experiments.go:20-53`) and JSON aggregation. Good.
  - `Store.CompleteWorkflowRun` (`internal/research/workflow_runs.go:475-509`) does `UPDATE ... RETURNING`-lite followed by a **separate** `GetWorkflowRun` just to publish a live event. Duplicated round trip; use `RETURNING` in the UPDATE to avoid the second query. Same in `StartWorkflowRun` and `RequeueWorkflowRun` (lines 511-559).
  - The 27-subselect overview (`operator_control.go:915-943`) is expensive per hit; already mitigated by the 15s TTL + broker invalidation, but each miss is heavy under load.
- **Transaction scoping:** `pgx.BeginFunc` is used correctly for multi-statement mutations (e.g. `store.go:117-223`, `workflow_runs.go:392-473`, `store_experiments.go:173-...`). No obvious tx-in-tx nesting.
- **`ivfflat` index without `WITH (lists = X)`** (`migrations/000001_initial.up.sql:329`) — pgvector defaults to `lists=100`, which is fine for small corpora but underperforms as `memory_chunks` grows. Given the fake embedding, this is moot for now, but on a real embedding switch, revisit index type (consider HNSW).
- **`syncExperimentStatusToLatestRun`** (`store.go:49-75`) is called from multiple transactional mutations; correct pattern, though the `ORDER BY created_at DESC, updated_at DESC` picks the most recent run — race on retries producing two runs at the same created_at TS. Only cosmetic (both would be terminal or both running).
- Every large table has a purposeful index and most JSON columns default to `'{}'::jsonb` / `'[]'::jsonb`, avoiding the classic NULL-vs-empty accident.

---

## 5. API layer

- **Chi router** (`internal/httpserver/router.go:78-236`) with `RequestID`, `RealIP`, `Recoverer`, CORS (localhost-only), a per-route timeout of 15m, and a well-scoped admin-write group.
- **CORS is localhost-only** (`router.go:83-97`); production deploys behind a reverse proxy will need this expanded.
- **Admin token auth** — `httpserver.requireAdminToken` (`router.go:35-56`) resolves per-operator DB tokens first, env `OPERATOR_ADMIN_TOKEN` second, and injects `operator_name` into the ctx. Order-and-time constraints are correct; `subtle.ConstantTimeCompare` used for env fallback (`internal/api/auth_validator.go:36`). However — as noted in §2 — the resolved name is not used for audit attribution outside of `handlers_admin_tokens.go`. That's the single biggest audit-integrity gap.
- **Middleware gate is optional**: if `OPERATOR_ADMIN_TOKEN` is empty, admin routes are open (`router.go:194-197`). Documented as "backward compat for tests and dev-without-env." Real deploys must set the env var to enable the gate at all — worth an explicit deploy-time preflight check.
- **Error envelope** (`internal/api/errors.go:27-55`) is consistent (`code`, `message`, `error`, `details?`), and the `Err*` string constants are enumerated. `writeError` is used uniformly.
- **WebSocket broker** (`internal/live/broker.go`) is small and readable, publishes 17 topics, and drops rather than blocks under fan-out. Drop counters are surfaced via `/admin/live-stats`. Note the write-lock-drop-handler concern in §2.
- **Origin check** for `/api/v1/ws` (`internal/api/live.go:16-19,134-146`) is localhost-only, matching the CORS policy. Same production-deploy caveat.
- Handler-level ergonomics are consistent: `writeJSON`, `writeError`, `requireDB`, `notImplemented`, cursor pagination via `encodeCreatedCursor`/`decodeCreatedCursor` (`operator_control.go:1120-1144`).
- **Some errors leak through as HTTP 500 due to `h.serverError` on domain errors** — e.g. `PutThreadAllocationOverride` (`operator_control.go:293-303`) reads current allocation and 500s if that fails, but a missing allocation is a normal path. Small polish.

---

## 6. Providers

- **Interface parity is good.** `AnalysisProvider` has 5 live implementations (openai, anthropic, gemini, deepseek, kimi) + `mock`. `ComputeProvider` has 3 (`modal`, `local_python`, `mock`).
- **`ErrProviderRunNotFound` handling is complete** — the only production `GetRun` implementation raising it is `internal/providers/modal.go:322`; the sync path handles it fully (`internal/engineer/service.go:311-350`), including marking `failure_class="provider_run_expired"`, `retryable=true`, and enqueueing a post-run critic. `local_python` never GC's runs (they live in-process). The sentinel is tested (`engineer/service_test.go:693`).
- **Modal client keeps run state in an in-memory map** (`internal/providers/modal.go:288-296`) — see §2 for the process-restart cost hazard. This is the single largest safety gap in the compute provider today.
- **Mock/production parity is good enough** — the mock analysis provider (`internal/providers/mock_analysis.go`) is used as the default and threaded through `analysisRegistry.Get(...)`. The mock compute provider is present but not the default (Modal is). Mock provider is exercised by unit tests everywhere.
- **Timeouts and retries** — `openai_analysis.go:460-559` retries once on transport errors and once on "incomplete" responses. Similar pattern in anthropic/gemini. All use `http.NewRequestWithContext`, so caller ctx cancellation propagates.
- **Analysis providers do not enforce a max concurrent-call limit** — under a wide fan-out (e.g. council 3-way, strategic 5-way) each call is fire-and-forget; large scout waves can spike outbound rate. Consider a per-provider semaphore, especially for Anthropic/OpenAI with tighter TPM ceilings.

---

## 7. Test coverage & quality

- **92 test files.** Density is heavily concentrated in `api/handlers_test.go` (24 funcs), `engineer/service_test.go` (16), `discoverymesh/service_test.go` (13), `app/app_test.go` (13). Pipeline services vary: architect (12 funcs across 3 files), reviewer (4), chronicler (2), scout (3), memory (2), critic (2). Memory and Critic are thin.
- **Skipped-when-live tests are cleanly gated** by env vars: `AUTOLAB_RUN_DB_INTEGRATION`, `AUTOLAB_RUN_ENGINEER_E2E` (`internal/engineer2/e2e_test.go:44-49`, `internal/integration/*_test.go:22-58`). Never leak-fail in CI.
- **`smoke-live-planning`** (`scripts/live_planning_smoke.py`, 670 lines) exercises ingest→scout→architect→review→approve→engineer→chronicler→manifest against a live server, tolerating missing features as SKIP. It's the closest thing to an E2E gate; a nightly job running this against a preview environment would be worth wiring.
- **Integration tests are skipped by default**; four of them exist covering thread program, operator control plane, engineer2/chronicler handoff, and taste version activation — good spread but they're not part of `make test`. Add `make test-db-integration` gating in CI when Docker Postgres is available.
- **No obvious flakes** or `t.Parallel()` misuse in the surveyed test files.

---

## 8. Observability

- **`slog` is used everywhere** with JSON handler (`cmd/lab/main.go:19-21`). Levels are gated by `cfg.LogLevel()`. Structured fields are consistently used (`slog.String`, `slog.Int`).
- **`llmtrace.Persist`** (`internal/llmtrace/trace.go:18-65`) persists every provider call into `llm_runs` with prompt version, request/response payloads, structured output, tokens, latency — and threads `WorkflowRunID` from context via `jobs.WithWorkflowRunID`. This is a solid audit trail. Storing the raw request+response as JSONB is expensive over time; nothing in the codebase truncates or archives old rows.
- **`/api/v1/admin/metrics`** (`internal/api/handlers_admin.go:157-168`) exposes queue depth, LLM token windows, latency percentiles, cost windows, and a critic revise-rate alert. Backed by `research.GetControlPlaneMetrics`. Snapshot semantics — good enough for operator dashboards, not for scraping into Prometheus.
- **`/api/v1/admin/live-stats`** exposes per-subscriber buffer usage — useful when the WebSocket clients drop events.
- **`audit_events`** coverage is spotty — admin routes generally record audit rows, but with fake attribution (see §2); token issue/revoke never records audit rows; internal service transitions don't record audit rows (only chronicler-visible discovery entries). If audit is meant to be the operational source of truth, close the two attribution gaps and add token-lifecycle rows.
- **No integration with a metrics backend** (no Prometheus, OTel, Datadog wiring). Admin metrics endpoint is JSON-only. Fine for the current scale.

---

## 9. Notable technical debt

- **`internal/research/` is a mega-package** (18.5k LOC, 30 files). Files like `discovery_mesh.go` (2105 lines), `manifest_context.go` (1314), `taste_build4.go` (1207), `strategic_council.go` (1153), `thread_programs.go` (1142), `taste_calibration.go` (1162), `operator_control.go` (1144) are each borderline unmaintainable. A logical split into `research/discovery`, `research/taste`, `research/strategic`, `research/manifests` sub-packages (or at least aggressive file splits) would help — but is a big refactor since it's the "god store".
- **`internal/app/app.go` is a 1359-line composition root**. `New` alone is 570 lines. Splitting the analysis-provider bootstrap, discovery-source bootstrap, engineer-runtime bootstrap, and job-handler registration each into their own file/function would make it grep-able. `buildCouncilMembers`, `buildStrategicMembers`, `buildDiscoverySourceSyncer`, and the job-handler `Register` block are already good candidates.
- **`internal/engineer/service.go`** at 1672 lines mixes dispatch, sync, cancel, pause, rerun, critic-enqueue, workspace materialization, and local-capability enforcement. Consider extracting `sync`, `dispatch`, `local_capability`, and `critic_bridge` into siblings.
- **Duplicated engineer paths.** Engineer v1 and v2 share concepts but have parallel dispatchers, runtimes, and post-run bridges. The pattern in `automation.DiscoveryLoop:239-255` — `engineer2Dispatch != nil ? v2 : v1` — is fine but keeps two lifecycles alive. Plan a graceful sunset of v1 (or a formal decision to keep both for local vs remote).
- **Text-substring error branching** in HTTP handlers (see §2) — deserves a shared typed error registry.
- **`normalizeOpenAIAnalysisPolicy` per-role reasoning-effort defaults** live in `openai_analysis.go` and re-emit through 3+ separate `NewOpenAIAnalysisProvider` calls (council chair, critic, strategist) — minor duplication of provider construction wiring across `internal/app/app.go:1091-1275`.
- **In-memory jobs path is largely dead code** now that `SubmitPersisted` is the norm — `Submit`/`executeMemory` in `internal/jobs/manager.go:96-113,468-500` remains callable, but the Manager auto-switches to persisted mode whenever `store != nil`. Consider removing.
- **`memory/service.go` FNV embedding** is documented as the search implementation but is essentially a placeholder. This is the largest single "looks real, isn't" piece of tech debt.

---

## 10. Top 5 recommendations (ranked by impact)

1. **Wire real semantic embeddings into `memory.Service`.** The current FNV-hash "embeddings" (`internal/memory/service.go:190-227`) mean that memory search, and every dashboard/manifest hitting it, are lexical, not semantic. Route through the analysis provider (OpenAI `text-embedding-3-small` at 1536 dim; the schema already fits) and gate rollout on the `DEFAULT_EMBEDDING_PROVIDER` env var. Fallback to the FNV path when no provider is configured, so local/dev keeps working. Also consider switching the pgvector index from `ivfflat` to `hnsw`.
2. **Close the audit-attribution gap.** Read `api.OperatorNameFromContext(r.Context())` in every admin handler and use it as `ActorRef` (`internal/api/handlers_experiments.go:272,317`, `handlers_council.go:160`, `handlers_proposals.go:319`, `operator_control.go:339-345,378-386`, etc.), and record `operator_token.issued` / `.revoked` audit rows from `handlers_admin_tokens.go`. Small diff, large integrity gain.
3. **Persist Modal sandbox handles.** Add a `provider_run_state` table (or reuse an existing metadata column) so `sdkModalClient` can reattach on process restart instead of losing every in-flight sandbox to `ErrProviderRunNotFound`. Otherwise, a rolling restart during a big architect wave can silently kill compute + still leave sandboxes billing until Modal's own timeout.
4. **Isolate discovery-cycle stage failures.** `automation.DiscoveryLoop.runCycle` (`internal/automation/discovery.go:149-303`) currently aborts on any stage error, so one bad architect run stalls the rest of the pipeline until the next tick. Convert most stages to log-and-continue, keep only arxiv-sync as hard-abort (it's the seed).
5. **Fix `cache.SingleValue[T]` panic recovery.** `internal/cache/ttl.go:53-67` — wrap `load(ctx)` with a `defer` that always clears `c.inflight`. Without it a single panic makes the overview endpoint deadlock every future request.

Runner-ups worth listing: (a) split `internal/research` and `internal/app/app.go` for maintainability; (b) replace substring error-matching with `errors.Is` + typed sentinels; (c) add a per-provider concurrency limiter for LLM calls.

---

## One potential major feature or improvement

**Real semantic memory + retrieval (the "memory quality" gap).**

The whole pipeline is designed around a "semantic memory of research" — manifest context builders, scout/architect/reviewer prompts, and memory search all reach for `memory_chunks` embeddings. But `embedText` (`internal/memory/service.go:190-227`) is a token-hash approximation with no semantic content, so:

- Manifest context ends up recycling the same top-k hits per query.
- Search across reports/memory returns lexical, not conceptual, matches.
- Every LLM stage that pulls "similar prior work" is getting bag-of-words neighbors.

A one-week focused effort could:
1. Add an `EmbeddingProvider` interface in `internal/providers` with an OpenAI backend (reusing the analysis provider's HTTP client + retry patterns) and a mock.
2. Move `embedText` behind that interface; keep FNV as the mock fallback so local dev works offline.
3. Add a background re-embed job that reprocesses `memory_chunks` where `metadata->>'embedding_version'` doesn't match the active version.
4. Swap the pgvector index from `ivfflat` to `hnsw` (better recall at the current corpus size).
5. Add `SEMANTIC_MEMORY_ENABLED` in config so operators can A/B before default-on.

This is the single change that would materially improve every downstream LLM stage's context and the operator-visible search experience, and it unblocks a serious version of the "prior work" surface for the operator UI. Everything else in the app is competent; this is the one place where the implementation quietly departs from the design.
