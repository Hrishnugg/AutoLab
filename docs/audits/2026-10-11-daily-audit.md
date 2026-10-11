# Daily Audit — 2026-10-11

Scope: repo-wide code + docs review driven by six parallel subagents (one per subsystem). Head commit at audit time: `a1afd1e` (merged PR #14 — engineer v2 slice 4c signal/lifecycle). Audit branch: `claude/happy-franklin-atg1uz`.

## Executive summary

The repo is in reasonably good shape structurally — the broker, store, cache, and engineer2 slice design all read cleanly — but three issues deserve near-term attention:

1. **Admin audit attribution is silently broken.** The per-operator-token system wires the operator name onto the request context, but nine admin-write handlers hard-code `ActorRef: "human"` (or trust the client-supplied body). The whole feature exists so `audit_events.actor_ref` names the real person — today only the token-management handlers themselves honor it. (HIGH)
2. **Confidence normalization is only half-applied.** `confidence.Normalize` runs in council and critic, but strategic + reviewer persist raw provider values. Downstream policy (`LitePolicy.MinConfidenceBeforeEscalate` default 60) misreads 0..1 as "very low" and auto-escalates every provider-backed proposal. (HIGH)
3. **MCP session tokens are effectively just the session UUID.** `generateMCPBearerToken` builds `Bearer session:<id>:<opaque>`, but the server parses only `<id>` and looks the session up by that alone. Anyone who learns a session UUID (DB, logs, UI) can call every engineer2 MCP tool against it. (HIGH / security)

The rest below is finding-by-finding from each slice. Severities: CRITICAL / HIGH / MEDIUM / LOW / NIT.

---

## API / Auth / Observability

Overall: solid — error envelope, token middleware, broker observability, and shutdown-safe job completion are well-factored. One real design miss on audit attribution and a scattering of smaller gaps.

### Findings

- **HIGH — Admin audit events ignore the resolved operator name.** `internal/api/operator_control.go:339,380,424,457,500`; `handlers_strategic.go:195`; `handlers_discovery.go:183`; `handlers_taste.go:556`; `handlers_experiments.go:272,317`. Nine admin-write handlers hard-code `ActorRef: "human"` (or trust client-supplied `request.UpdatedBy/CreatedBy`) instead of calling `OperatorNameFromContext(r.Context())`. The whole per-operator-token system in `auth_validator.go` + `requireAdminToken` exists to make `audit_events.actor_ref` name the real operator — only `handlers_admin_tokens.go` actually reads the context.
- **MEDIUM — CORS `AllowedHeaders` omits `X-Operator-Token`.** `internal/httpserver/router.go:94`. Only `Content-Type` and `Authorization` are allowed. Any cross-origin deployment (not fronting through the Vite dev proxy) will see the browser block the admin preflight.
- **MEDIUM — Persisted jobs emit no live events.** `internal/jobs/manager.go`. Only the in-process `executeMemory` path calls `publishMemoryJobEvent`. `SubmitPersisted` + `executePersisted` (the production path backed by `workflow_runs`) never publish `job_queued`/`job_status_changed`. The overview cache invalidation documented in CLAUDE.md fires only for in-memory jobs.
- **LOW — Broker drop handler runs under the write lock.** `internal/live/broker.go:188-203`. `Publish` holds `b.mu.Lock()` for the whole fanout and calls `b.onDrop(...)` inside the loop. Any onDrop that re-enters the broker self-deadlocks. Safe today, but sharp undocumented edge — snapshot the drop list and call outside the lock.
- **LOW — Live WS read goroutine can leak on backpressure.** `internal/api/live.go:71-79`. If the main select exits while `subscriptionUpdates` holds its one buffered item, the fallback send has no receiver and blocks forever.
- **LOW — `requireAdminToken` nil-check lets `handler == nil, envToken != ""` through.** `internal/httpserver/router.go:38`. The guard is `envToken == "" && handler == nil`; the following `handler.ValidateOperatorToken(...)` nil-defers if someone wires an env-only setup with a nil handler. Not reachable from `app.New`, but the constructor doesn't enforce it.
- **NIT — `mergeIntField` treats `0` as unset.** `internal/api/operator_control.go:537-554`. `queue_priority=0` in overrides is silently replaced by the current value or fallback. Use `*int` presence directly.
- **NIT — llmtrace persists raw provider payloads with no redaction.** `internal/llmtrace/trace.go:28-39`.
- **NIT — `parseLimit` silently normalizes negative input.** `internal/api/handlers.go:220-235`.

### Highlights

- `writeError` + `ErrorResponse` are consistent across admin + router middleware; the `error` back-compat field is honored.
- WebSocket `Origin` check mirrors CORS and uses the same localhost allowlist — no WS smuggling path.
- `ValidateOperatorToken` uses `subtle.ConstantTimeCompare` and prefers DB path first.

---

## Pipeline services (Scout → Architect → Reviewer → Council → Chronicler → Ingest)

Overall: the council service shows the strongest discipline (retry evidence, round-two logic, confidence normalization). The biggest gap is inconsistent application of `confidence.Normalize`.

### Findings

- **HIGH — Strategic persists un-normalized confidence.** `internal/strategic/service.go:614,711`. `UpsertStrategicCouncilVote` is called with `Confidence: vote.Confidence` straight from the analyzer; normalization only happens inside `resolveDecision`'s averaging loop (`:761`). Council does normalize at `council/service.go:733`; strategic does not. Downstream UIs, `toStrategicVoteContexts`, and audit traces receive mixed 0..1 / 0..100 values.
- **HIGH — Reviewer confidence never normalized; LitePolicy misreads 0..1 scale.** `internal/reviewer/service.go:212-282` persists raw `review.Scores` JSON. `councilDecisionForCandidate` → `extractConfidence` (`:548`) pulls that confidence into `council/policy.go` `Evaluate`. `LitePolicy.MinConfidenceBeforeEscalate=60` gates on `review.Confidence <= 100`. A provider returning `confidence: 0.9` becomes 0.9 and always trips `low_confidence`, escalating every provider-backed proposal.
- **MEDIUM — Chronicler orphans reports on partial failure.** `internal/chronicler/service.go:112-138`. `CreateReport` succeeds first; if `attachReportArtifacts` or `insertDiscoveryEntry` fails, the report persists as `status="published"` with no artifact rows; the next loop pass sees `!created` and skips attach permanently.
- **MEDIUM — Dead sub-expression in default task planning.** `internal/discoverysources/service.go:436`: `if len(s.topicShards) == 0 || runMode == "interactive_web" && isInteractiveWebSource(sourceName) && len(s.topicShards) == 0`. Second disjunct repeats first condition — interactive-web branch is unreachable.
- **MEDIUM — Scout partial-write on store failure.** `internal/scout/service.go:215-223`. Mid-loop `UpsertScoutFinding` or `UpsertTasteScore` errors `return` after some candidates have landed findings. Those candidates get findings but no taste score; retries re-run full LLM evaluation.
- **LOW — Council partial-round retry wastes LLM spend.** `internal/council/service.go:387-394`. Successful seats are already upserted; retry re-invokes every seat. Idempotent, but burns budget. Restrict retry to failed-seat roles via `councilRoundError.failures`.
- **LOW — Dead scout-label mapping.** `internal/architect/service.go:493-506`: `scoutLabelForKey` matches `multimodal_accessibility`, but scout emits key `multimodal` (`internal/scout/service.go:134`).
- **NIT — Scout session cancel path.** `scout/service.go:180-220`: all goroutines share parent `ctx` and the outer loop can `return` mid-drain; running goroutines keep executing until wait completes.

### Highlights

- Council service's two-round deliberation, provider-family policy enforcement, and partial-seat retry evidence are well modeled.
- Discovery mesh's `ExecuteWorkflowTask` structure (deferred completion, task-kind dispatch) is clean and keeps task state consistent.
- Chronicler atomically derives sha256 checksums at save time — integrity is traceable.

---

## Engineer / Workspace / Compute / Providers

Overall: execution engine is well-structured and engineer2 slices are internally coherent, but a few real correctness and security gaps need attention.

### Findings

- **HIGH / SECURITY — MCP session auth is effectively unauthenticated.** `internal/mcpserver/session.go:44-48` parses `Bearer session:<id>:<opaque>` and keeps `SessionID` only; `session_helpers.go:14-34` looks up by ID alone. The opaque random suffix from `generateMCPBearerToken` is never persisted or compared. Anyone who learns an engineer_session UUID can call every engineer2 MCP tool against it.
- **HIGH — Dispatcher parent ctx silently discarded.** `internal/engineer2/dispatcher.go:326-343`. `runSupervisedSession` builds `runCtx, cancel := context.WithCancel(context.Background())` and ends with `_ = ctx`. If the HTTP/admin ctx that triggered Dispatch is cancelled, the supervised session keeps running; only `Dispatcher.Stop` can tear it down.
- **MEDIUM — Modal `uploadWorkspace` loads whole files + fails to skip `.git` and reference repos.** `internal/providers/modal.go:432-454`. Walks the workspace skipping only `.venv`, `os.ReadFile`s every file into memory before pushing to the sandbox. Multi-GB uploads possible; `.git` ships verbatim too.
- **MEDIUM — Prompt-cache tokens not captured.** `internal/providers/openai_analysis.go:662-676` and the Anthropic path read only top-level `usage.input_tokens`/`output_tokens`. OpenAI's `cached_tokens` (nested under `input_tokens_details`) and Anthropic's `cache_read_input_tokens`/`cache_creation_input_tokens` are dropped — cost accounting over-counts on cache hits.
- **MEDIUM — Anthropic structured-output request uses a non-existent field.** `internal/providers/anthropic_analysis.go:388-394` sends `output_config.format = {type: json_schema, schema: …}`. Anthropic Messages API has no such field — structured output is via `tools` + `tool_choice`. Server almost certainly ignores it; schema is enforced only via system prompt.
- **LOW — local_python timeout cancel leaked.** `internal/providers/local_python.go:104-114`. `cancel` is dropped on happy launch; timer goroutine lingers until deadline.
- **LOW — modal `copyProcessStream` has no ctx and no idle timeout.** `internal/providers/modal.go:502-515`.
- **LOW — `Ingest.assistantMessages` can leak across never-idling sessions.** `internal/opencode/ingest.go:33,121-149`. Entries only cleaned when a matching `session.idle` fires; crashes/aborts strand snapshots.
- **LOW — `engineer.Service.Cancel` fails hard on `ErrProviderRunNotFound`.** `internal/engineer/service.go:449-455`. Operators can't finalize a run whose Modal sandbox is already gone.
- **NIT — engineer2 `reserveExperiment` placeholder cancel.** `internal/engineer2/dispatcher.go:310-318`.

### Highlights

- Workspace path validation (`internal/workspace/paths.go` + `ExportSnapshot`'s EvalSymlinks+Rel) is tight.
- Sync-side `ErrProviderRunNotFound` handling marks `failure_class="provider_run_expired"`, `retryable=true`, and still routes to the post-run critic.
- `engineer2.Supervisor.Run` has a clean select loop; `killSession` uses a bounded 15s background ctx so a failing parent ctx doesn't block cleanup.

---

## Data layer / Storage / Cache / Memory / Migrations

Overall: store/cache plumbing is well-structured — cursor pagination, single-flight overview cache, consistent `publishLiveUpdate` fan-out. A few real gaps around cache invalidation, pgvector tuning, path safety, and down-migration data loss.

### Findings

- **HIGH — Cache invalidation misses `taste` events.** `internal/research/taste_build4.go:313,335,702,933` and `taste_calibration.go:380,401,500,554,623` publish on `TopicTaste` only, but `GetControlPlaneOverview` reads `taste_comparison_runs/backtest_runs/convergence_events/internal_consistency_events` into the overview. `overviewCacheInvalidateTopics` at `handlers_admin.go:99-108` has no `taste` entry. The overview's Taste block is stale for up to the full 15s TTL after every taste write.
- **MEDIUM — ivfflat index has no `lists`, probes never set.** `migrations/000001_initial.up.sql:329-330` creates the vector index with no `WITH (lists = N)`, and `SearchMemoryChunks` (`store_memory.go:156-170`) issues `ORDER BY embedding <=> $1::vector` without first setting `ivfflat.probes`. Default lists=100 + probes=1 → very low recall. Hidden today because `embedText` is an FNV sign-hash projection; swapping in a real embedder will immediately regress.
- **MEDIUM — Artifact path traversal is unchecked.** `internal/storage/local.go:20-44` does `filepath.Join(absoluteRoot, relativePath)` with no rejection of `..`, absolute paths, or empty segments. `resolveURI` has symlink+boundary checks on read; `Save` has none.
- **MEDIUM — Migration 000038 down drops rows.** `migrations/000038_git_artifact_kinds.down.sql:3-4` `DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')` before re-adding the old CHECK. Rolling back loses metadata; backing files on disk become orphans.
- **LOW — Overview query is ~27 unbounded subselects.** `internal/research/operator_control.go:915-944`. On production-size tables this will drag even with 15s single-flight. Candidate for a `control_plane_snapshots` materialized view refreshed from the invalidator.
- **LOW — Memory search has no filter / threshold.** `store_memory.go:156-170` returns every chunk ordered by cosine distance.
- **NIT — `ControlPlaneOverview.GeneratedAt` is set before the DB round-trip** (`operator_control.go:914`).
- **NIT — `SingleValue` keeps stale value on error.** `internal/cache/ttl.go:59-67`.

### Highlights

- Fan-out of `publishLiveUpdate` is consistent across stores and threads through typed `live.Topic*` constants.
- Operator cursor pagination uses tuple comparison with `ORDER BY created_at DESC, id DESC` — correct against duplicate-timestamp ties.
- Recent migrations (000029-000038) are additive-only with partial indexes and `IF NOT EXISTS` guards; all ship paired `.down.sql` files.

---

## Operator frontend (web/)

Overall: solid architecture — centralized `fetchApiParsed`, consistent `useLiveSubscription`/`formatApiError`, ErrorBoundary wired to telemetry — but the proposals detail page is the clear weak spot (dead buttons, fabricated content), and a handful of boundary-validation and test-coverage gaps are worth closing.

### Findings

- **HIGH — Dead moderation buttons on proposal detail.** `web/src/routes/proposals/index.tsx:365-375`. Approve / Reject / Request Revision have no `onClick`, no mutation, no disabled state. Operator sees affordance but nothing fires.
- **HIGH — Fabricated review content.** `web/src/routes/proposals/index.tsx:86-146 (buildReviewCards)`. Review summaries are hard-coded strings ("The scout signal is strong enough…") and scores are arithmetic over `recommendation`+hydration/taste bumps, not real review content. Rendered under "Council Review" with per-reviewer "confidence X%" labels — operators will believe these are real LLM outputs.
- **MEDIUM — Dashboard overview fetched without zod validation.** `web/src/routes/dashboard/index.tsx:54-57`. `ControlPlaneOverviewSchema` exists at `web/src/lib/schemas/overview.ts` but is not imported anywhere. 30+ `overview.*.*` accesses silently NaN/undefined on drift.
- **MEDIUM — No test file for `admin-tokens`.** The only in-UI surface for issuing/revoking the admin-write secret has zero coverage.
- **MEDIUM — Raw operator token stays in DOM until Dismiss.** `web/src/routes/admin-tokens/index.tsx:88-118`. No mask-until-click toggle, no auto-hide after copy or on route change.
- **LOW — `BASE_URL = import.meta.env.VITE_API_URL ?? ''` has no same-origin assertion.** `web/src/lib/api-client.ts:3,64,79-85`. Misconfigured `VITE_API_URL` → `X-Operator-Token` sent to arbitrary host (CORS blocks the response, not the request).
- **LOW — Non-null assertion at API path boundary.** `web/src/routes/experiments/$experimentId.tsx:116,122`.
- **NIT — Redundant `as unknown` cast and misleading file name/path layout** in `proposals/index.tsx`.

### Highlights

- `fetchApiParsed` + per-feature zod schemas form a clean enforced boundary (26 call-sites migrated).
- `useLiveSubscription` provider: dedupes query keys, drops into fallback polling when WebSocket is away, defers invalidations while tab hidden, cleans timers on unmount.
- ErrorBoundary + `lib/telemetry.ts` with 1s rate-limit is a nice minimal pattern.

---

## Tests / CI / Infra / Docs

Overall OK: CI covers Go+web lint/vet/vitest and a live-stack Playwright run, but e2e is loose, several recent features are untested in CI, and docs disagree with code on load-bearing security defaults.

### Findings

- **HIGH — Doc drift on admin-auth default.** `README.md:27` asserts admin routes fail closed with `503 admin_token_not_configured`. Router (`internal/httpserver/router.go:194-197`) installs `requireAdminToken` only when `adminToken != ""`, and `CLAUDE.md:79` correctly says admin routes stay OPEN when `OPERATOR_ADMIN_TOKEN` is unset. Two docs contradict on a security knob — ship-blocker for anyone trusting README.
- **HIGH — Engineer v2 / Critic has zero CI coverage.** All engineer2 e2e paths are behind `//go:build e2e` plus env flags; `.github/workflows/test.yml` never passes `-tags e2e`, and `e2e.yml` sets `ENGINEER_SESSIONS_ENABLED: "false"`. `make smoke-engineer2` not wired to CI. Phase 1–4 of the engineer-critic-harness plan ships without any automated gate.
- **HIGH — CI runs `go test` without `-race`.** `.github/workflows/test.yml:49`. For a service with broker, jobs/manager, TTL cache single-flight, and 15 `t.Parallel()` suites, race-detection gap is real.
- **MEDIUM — Playwright assertions are vacuous.** `web/e2e/golden-path.spec.ts:21-33`. `getByText(/source/i).first()` matches any element containing those substrings; combined with `retries: 2`, real regressions can be masked.
- **MEDIUM — `make ci` ≠ `.github/workflows/test.yml`.** CI additionally runs `go mod tidy` drift check, `go build ./...`, and `tsc -b`. Local pre-push green doesn't catch tidy drift or TS type errors.
- **MEDIUM — Migration count drift in CLAUDE.md.** Doc says "000001–000029"; actual range is 000001–000038. New tables introduced by 000031–000038 (engineer_sessions, engineer_iterations, critic_reviews, experiments.workspace_*, engineer_tool_calls) aren't listed under "Key tables".
- **LOW — Opencode-gated tests silently skip in CI.** CI never installs `opencode` or `uv`; several `t.Skip`-guarded tests look green by skipping.
- **LOW — `make smoke-live-planning` isn't invoked anywhere.** Mark as dev-only tool if intentional.
- **NIT — `docker-compose.yml` postgres has no healthcheck.** `make db-up` returns before Postgres accepts connections.

### Highlights

- `.github/workflows/e2e.yml` is well-constructed: migrations loop, seed, backend + preview readiness probes, artifact upload on failure.
- Both workflows carry explicit "no untrusted input in `run:`" security comments and use `concurrency` with `cancel-in-progress`.
- `scripts/setup-dev.sh` is idempotent, cross-platform, and correctly syncs `OPERATOR_ADMIN_TOKEN` ↔ `VITE_OPERATOR_TOKEN`.

---

## Suggested major improvement — Prompt / Experiment Replay Lab

Across today's findings three themes recur: (1) LLM-schema contracts drift silently (reviewer confidence, Anthropic `output_config.format`, dead scout labels), (2) cost accounting is lossy (prompt-cache tokens dropped, retries re-invoke full seats), and (3) debugging a failed proposal/experiment today means re-running the whole pipeline. All three point at the same missing piece: there is no way to **replay a single LLM call or a single experiment run from `llm_runs` / `experiment_runs` deterministically against a chosen provider.**

### Proposal

Build a **Replay Lab** that exposes two primitives:

1. `POST /api/v1/admin/replay/llm/{run_id}` — fetches the stored prompt + schema version from `llm_runs` + `prompt_versions`, re-invokes the chosen `AnalysisProvider` (same or different), stores the new row with `replay_of=<run_id>`, and returns a side-by-side diff of raw response, parsed structured output, normalized confidence, token usage, and (post-fix) cache token breakdown.
2. `POST /api/v1/admin/replay/experiment/{run_id}` — rematerializes the workspace at the pinned git iteration (schema already supports it via `experiments.workspace_*` + `experiment_runs_git_iteration`), re-dispatches via the current `ComputeProvider`, and tags the resulting `experiment_runs` row with `replay_of`.

Frontend surface: a "Replay" tab on both `/audit/$runId` and `/experiments/$experimentId` showing provider picker, side-by-side diff, cost delta, and a one-click "promote this response as the new fixture" button for `mock` providers.

### Why this is high leverage

- **Debugs the pipeline bugs the audit flagged** without hand-crafting curl calls. Reviewer `confidence: 0.9` vs `confidence: 90`? Replay against `mock` and `openai` from the same prompt and see.
- **Enables cheap provider A/B** on real prompts (anthropic vs openai vs deepseek) using data already in the audit store — directly answers "did switching to gpt-5.4 regress architect quality?"
- **Grows the mock fixtures organically**: every replay row is a canonical response for the test suite, closing the engineer v2 CI gap flagged under Tests/CI without hand-authored fixtures.
- **Mostly additive**: the schema and store already keep enough state. New work is ~1 provider pass-through, 1 workspace rehydrator (already in `internal/workspace/snapshot.go`), 2 admin routes, 1 React page. No migrations beyond `replay_of` columns on `llm_runs`+`experiment_runs`.
- **Operator-visible value**: pairs with the per-operator-token audit attribution so "I re-ran this" is itself an audit event with a real actor.

Rough sizing: ~1 week backend + 2–3 days frontend for an operator-grade MVP. Could be scoped down to just the LLM half for a first slice.

---

_Generated by Claude Code audit routine running on branch `claude/happy-franklin-atg1uz`._
