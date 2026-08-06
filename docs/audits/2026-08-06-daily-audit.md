# AutoLab Daily Audit — 2026-08-06

*Automated repo-wide review. Findings surfaced by four parallel audit subagents (backend Go, frontend React/TS, security & observability, recent-changes & roadmap) and synthesized here. All `file:line` references are anchors, not requests to change anything — this is a report, not a patch.*

## Table of contents
1. [Executive summary](#executive-summary)
2. [Critical & high-severity findings](#critical--high-severity-findings)
3. [Medium & low findings, grouped](#medium--low-findings-grouped)
4. [Repeated patterns worth flagging](#repeated-patterns-worth-flagging)
5. [Spec vs. reality — gaps](#spec-vs-reality--gaps)
6. [Tech-debt hotspots](#tech-debt-hotspots)
7. [Potential major feature for next cycle](#potential-major-feature-for-next-cycle)
8. [Overall health](#overall-health)

---

## Executive summary

The Engineer v2 + Critic harness is the dominant workstream and has landed cleanly through the last ~26 commits, followed by a week of CI stabilization. Structure, provider abstraction, migration hygiene, and slog/context threading are all in good shape. Two areas need immediate attention:

- **Security posture**: the admin gate is opt-in on an env var; the `mcpserver` mount sits outside every middleware layer with an unvalidated bearer; every read endpoint (including full LLM prompt/response payloads and artifact bytes) is anonymous; the Gemini provider embeds its API key in the URL where any transport error persists it to `llm_runs.error` and returns it from an anonymous endpoint. In a hardened deployment these compound. See [SEC-1](#sec-1-mcp-mount-outside-admin-gate) through [SEC-5](#sec-5-live-websocket-anonymous).
- **Engineer v2 lifecycle**: sessions run on `context.Background()` detached from request ctx, have no per-experiment cancel path, and can leak done-channels through a Stop-vs-dispatch race on the `inFlight` map. See [BE-3](#be-3-engineer2-dispatcherstop-can-deadlock) and [BE-4](#be-4-engineer2-supervised-sessions-detached-from-request-ctx).

Notable frontend concern: the operator admin token is a `VITE_*` env var and therefore inlined into the shipped JS bundle — the per-operator token feature is currently cosmetic attribution unless the UI is behind a network gate. See [FE-1](#fe-1-operator-admin-token-baked-into-shipped-js-bundle).

Everything else is tractable maintenance. The proposed major feature for the next cycle is documented at the end: **wire Engineer v2 sessions into the live-update broker and give operators a live iteration view** — high leverage, small surface, unblocks observability of the newest capability.

---

## Critical & high-severity findings

### SEC-1: MCP mount outside admin gate
**File:** `internal/httpserver/router.go:109-111`

`opts.MCPHandler` is mounted on the root router *before* the admin sub-group, unwrapped by any middleware. Registered tools (`internal/mcpserver/tools_signals.go:41-63`) include write signals — `autolab_declare_ready_for_review`, `autolab_declare_blocked`, `autolab_request_architect_revision` — that steer engineer runtime state. The session bearer at `internal/mcpserver/session.go:44-47` parses `session:<id>:<opaque>` but never validates the opaque part, so knowing (or brute-forcing) a UUID is enough to publish signals and read prior experiments/critic feedback via the read-only tools.

### SEC-2: Admin middleware fails open when env var is empty
**File:** `internal/httpserver/router.go:194-197`

```go
r.Group(func(r chi.Router) {
    if adminToken != "" {
        r.Use(requireAdminToken(handler, adminToken))
    }
    r.Post("/experiments/{id}/cancel", handler.CancelExperiment)
    ...
})
```

If `OPERATOR_ADMIN_TOKEN` is unset, every admin write (including token issuance, council/architect/scout kick-offs, allocation overrides, experiment cancel/pause/rerun) becomes anonymous. This "legacy/dev" fallthrough contradicts the surrounding comment and the `.env.example` note, and it means the DB-token path is unreachable unless the env var is also set.

### SEC-3: Gemini API key in URL leaks to `llm_runs.error`
**File:** `internal/providers/gemini_analysis.go:391`

```go
endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", p.baseURL, url.PathEscape(p.model), url.QueryEscape(p.apiKey))
```

`*url.Error.Error()` prints the full URL, which `internal/providers/gemini_analysis.go:403` wraps and persists to `llm_runs.error`. That row is returned verbatim from the unauthenticated `GET /api/v1/llm-runs/{id}` (`internal/api/operator_control.go:61-84`). Anyone with network access to the port can trigger a Gemini failure and read the exfiltrated key. OpenAI/Anthropic use `Authorization: Bearer` headers so are unaffected.

### SEC-4: All read endpoints anonymous, including LLM payloads and artifact bytes
**File:** `internal/httpserver/router.go:113-181`

Every `GET` on `/api/v1/**` and `POST /client-errors` sits in the general group with no auth. `LLMRunRecord` (`internal/research/operator_control.go:64-66`) includes full `request_payload` / `response_payload` — every system prompt, user prompt, tool input, and completion. `GET /api/v1/artifacts/{id}/content` streams raw bytes. `GET /api/v1/audit-events` exposes actor/target/payload_json. Combined with [SEC-2](#sec-2-admin-middleware-fails-open-when-env-var-is-empty) and [SEC-5](#sec-5-live-websocket-anonymous), an attacker who reaches the port can enumerate and siphon everything the pipeline has produced.

### SEC-5: Live WebSocket anonymous
**File:** `internal/httpserver/router.go:114`, `internal/api/live.go:15-19,26-29,134-146`

`/api/v1/ws` requires no operator token. `Origin` is gated only to `localhost`/`127.0.0.1`/`::1`. Metadata events don't carry payload bodies, but the topics stream discloses IDs that unlock the anonymous GET surface above.

### FE-1: Operator admin token baked into shipped JS bundle
**File:** `web/src/lib/api-client.ts:8`

```ts
const OPERATOR_TOKEN: string = import.meta.env.VITE_OPERATOR_TOKEN ?? '';
```

Because Vite inlines `VITE_*` at build, the admin token becomes a string literal in the served bundle. Anyone who loads the operator UI can grep DevTools for it and forge writes. The per-operator-token feature (`/admin/tokens` UI at `web/src/routes/admin-tokens/index.tsx:96`) instructs operators to paste per-operator tokens back into the same bundle-time env — collapsing per-operator attribution to whatever token the bundle was built with. This is defensible only behind a trusted-network gate; worth an explicit decision.

### FE-2: Duplicate query keys silently collide across routes
**File:** `web/src/routes/taste/index.tsx:130` and `web/src/routes/taste/deep-dive.tsx:312`

Both fetch `/api/v1/taste/threads` with different `limit=` params under the same `queryKey: ['taste', 'threads']`. Whichever page mounts first wins the cache; the other silently shows the wrong page size. Compounded by `useLiveSubscription({ queryKeys: [['taste'], …] })` triggering repeated cross-refetches. Same shape implicitly for `['experiments','detail', id, '<page>']`, `['threads','detail', id, '<page>']`, `['proposals','detail', id, '<page>']` — 3–4 cache silos per detail record.

### FE-3: ~30 fetch sites bypass runtime validation
**File:** `web/src/lib/api-client.ts:120` (`fetchApi<T>`)

`fetchApi<T>` casts `JSON.parse(text) as T`; only ~8 pages use the zod-validated `fetchApiParsed`. The rest hand-write TS interfaces and trust the wire. Impact list: `dashboard/index.tsx`, `council/index.tsx`, `discovery/index.tsx`, `entities/index.tsx`, `manifests/index.tsx`, `experiments/$experimentId.tsx`, `threads/index.tsx`, `proposals/index.tsx`, `research/index.tsx`, `taste/*`, `llm/index.tsx`, `memory/index.tsx`. A backend rename yields `undefined.something` at render.

### FE-4: Full-collection fetches to derive header counts
**Files:** `web/src/routes/jobs/index.tsx:77-101`, `web/src/routes/artifacts/index.tsx:28-46`

Jobs page fetches up to 4,000 workflow runs (`pageNumber < 20`, `limit: 200`) to display a running/failed/queued header. Artifacts page fetches 2,000 rows for an 8-tile list. Should be an aggregate endpoint — `overview.failures.failed_workflow_runs` already carries some of it.

### FE-5: Reconnect race in the live-update provider drops one event per reconnect
**File:** `web/src/lib/live-updates.tsx:242-297`

`socket.onopen` bulk-invalidates on reconnect, but `lastEntryInvalidatedAtRef` isn't reset. An event arriving in the first ~throttle-ms after reconnect coalesces into the reconnect flush; the `delayedEntryTimersRef` schedule never fires because the "already invalidated" timestamp is pre-disconnect. Follow-up events resync so it's not data loss, but the "Live" badge implies a freshness that isn't guaranteed.

### BE-1: `local_python` provider omits `ErrProviderRunNotFound` sentinel
**File:** `internal/providers/local_python.go:160`

```go
return ProviderRunStatus{}, fmt.Errorf("local python run %q not found", providerRunID)
```

CLAUDE.md documents the contract that `GetRun` must return `providers.ErrProviderRunNotFound` when a previously-launched run is lost so the engineer sync loop can mark it `provider_run_expired`/retryable. Only `modal.go:322` honors it. `local_python` keeps runs in an in-memory map so every process restart orphans them; without the sentinel, the sync loop at `internal/engineer/service.go:317` bubbles a 500 for every orphan instead of transitioning cleanly.

### BE-2: Provider-specific error-string matching leaked into service code
**File:** `internal/engineer/service.go:1368-1399` and `1650-1655`

`isModalFallbackEligibleError` and `classifyExperimentFailure` switch on substrings like `"create modal client"`, `"lookup modal app"`, `"create modal sandbox"`, `"resourceexhausted"`, `"unauthenticated"`, `"spend limit"`. Any upstream rewording silently disables Modal→local fallback. Violates the provider abstraction promised in CLAUDE.md; belongs behind a typed sentinel or `IsFallbackEligible() bool` on the provider interface.

### BE-3: `engineer2.Dispatcher.Stop()` can deadlock
**File:** `internal/engineer2/dispatcher.go:310-343`

`reserveExperiment` inserts a placeholder `dispatchedSession{cancel: func(){}, done: make(chan struct{})}`, then `runSupervisedSession` overwrites the map entry with a real `done` channel closed in the goroutine. If `Stop()` runs concurrently with a `dispatchCandidate` between `reserveExperiment` and `runSupervisedSession`, `Stop()` can capture a placeholder whose `done` is never closed, blocking `<-item.done` at line 148 indefinitely (only `ctx.Done()` unblocks it).

### BE-4: Engineer2 supervised sessions detached from request ctx
**File:** `internal/engineer2/dispatcher.go:326-343`

```go
runCtx, cancel := context.WithCancel(context.Background())
...
_ = ctx
```

Incoming ctx explicitly discarded. Sessions survive HTTP request cancellation, only killable via `Dispatcher.Stop()`. `POST /experiments/{id}/cancel` cancels the provider run but not the authoring session. Combined with BE-3 this is a real lifecycle hole — sessions can pile up in `inFlight` if Stop is never called.

### BE-5: `live.Broker.Publish` invokes drop handler while holding write lock
**File:** `internal/live/broker.go:183-203`

Drop handler installed via `SetDropHandler` runs under `b.mu`. Any handler that calls back into `Subscribe`/`Stats`/`Publish` deadlocks the process. Current handler is a `logger.Debug` (safe), but the contract is undocumented and Publish also serializes with every subscribe under the same lock — throttles fan-out to many WS clients.

### BE-6: In-memory `jobs.Manager.Submit` uses `context.Background()`
**File:** `internal/jobs/manager.go:479`

Memory-mode Submit (used when `store == nil` — tests + dev-without-DB) fires the job with `context.Background()`, so shutdown never cancels handler-side work. Even in persisted mode, `Run(ctx)` waits only on the worker-loop `wg`, not in-flight handler invocations dispatched inside `executePersisted`. Panic recovery at line 301 also masks the panic into `err` without a stack trace.

---

## Medium & low findings, grouped

### Backend
- **BE-7 (M)**: `engineer.Service.Rerun` matches errors by string (`strings.Contains(err.Error(), "no active run found")`) — `internal/engineer/service.go:502-506`.
- **BE-8 (M)**: `local_python.LaunchRun` cancel-leak + shadowed `err` — deferred `cancel()` is keyed on outer `err` that `cmd.Start` never assigns to. `internal/providers/local_python.go:102-128`.
- **BE-9 (M)**: Unbounded goroutine fan-out per candidate in `scout.Service` — one goroutine per candidate hitting the analyzer with no semaphore. `internal/scout/service.go:178-202`.
- **BE-10 (M)**: Reviewer / jobs.Manager test coverage covers only heuristic paths. `internal/reviewer/service_test.go` exercises `recommendationForScore`/`axisScore`; `Service.Run`, `buildReviewWithProvider`, escalation persistence, and `ScheduleThreadPlan` are untested. `internal/jobs/manager_test.go` similarly leaves the worker loop, panic recovery, `Submit`/`SubmitPersisted`, and live-broker publishing untested.
- **BE-11 (M)**: `council.providerFamily` uses hard-coded prefixes (`openai`, `anthropic`, `claude`, `gemini`, `google`, `mock`) — `internal/council/service.go:799-818`. Adding `deepseek`/`kimi` falls through to the `IndexByte('-')` heuristic.
- **BE-12 (M)**: `engineer.Service` is a 1,672-line god object mixing dispatch/sync/fallback/workspace/artifact/discovery/critic-enqueue/error-classification. `reviewed_launch.go` (468 lines) duplicates a smaller version of `createAndLaunchRun`.
- **BE-13 (M)**: WebSocket origin allowlist is localhost-only (`internal/api/live.go:134-146`); breaks any non-loopback deployment silently.
- **BE-14 (L)**: Variadic-store constructors weaken injection contract; every method then guards `if s.x == nil`.
- **BE-15 (L)**: `000038_git_artifact_kinds.down.sql` deletes user data (`git_log`, `git_format_patch` artifacts) — required for constraint rollback but merits a comment header.

### Frontend
- **FE-6 (M)**: `/engineer-sessions/$sessionId` has no live subscription and session-status polling is gated on `session?.status === 'running'` — once a running session transitions the badge and subordinate polling stay wrong until the user navigates away. `web/src/routes/engineer-sessions/$sessionId.tsx:30`, `web/src/lib/use-engineer-session.ts:40-53`.
- **FE-7 (M)**: Glass row-button focus is essentially invisible (`focus:outline-none focus:bg-white/25` on a translucent panel). Only the dashboard uses `focus:ring-2 focus:ring-forest/40`. Inconsistent and inaccessible.
- **FE-8 (M)**: Row keyboard handlers Enter-only on Entities and Experiments — Space scrolls the page. Jobs/Artifacts handle Enter+Space correctly. Not enforced.
- **FE-9 (M)**: Admin nav undiscoverable (`/admin/tokens` not in `NAV_GROUPS`), popover trigger lacks `aria-expanded`/`aria-haspopup`/`aria-controls`, popup has no `role="menu"`, no arrow-key nav, no Escape-to-close. `web/src/components/layout/nav-bar.tsx:21-52,103-109`.
- **FE-10 (M)**: Three inert Reject/Request Revision/Approve buttons on the proposal review page. `web/src/routes/proposals/index.tsx:365-374`.
- **FE-11 (M)**: Inverted ternary → manifest global headline never uses the real summary. `web/src/routes/manifests/index.tsx:405-408`.
- **FE-12 (L)**: `useCursorQuery` filters not automatically added to `queryKey`; `manifests/index.tsx:63,76` misses `{scope, latest_only, limit}`.
- **FE-13 (L)**: ErrorBoundary reset invalidates every mounted query app-wide (`queryClient.invalidateQueries()` with no key), triggering a bundle-wide refetch storm on any per-route render error. `web/src/components/error-boundary.tsx:57`.
- **FE-14 (L)**: Static "Search papers…" pill in `web/src/routes/research/index.tsx:121-127` — looks like an input but has no handler.
- **FE-15 (L)**: `asRecord`/`readString`/`readNumber`/`formatCents`/`formatBytes`/`compactTitle` copy-pasted across at least 10 files.

### Security & observability
- **SEC-6 (H)**: `/experiments/{id}/{cancel,pause,rerun}` are admin-writes sitting outside `/admin/` prefix — protected only via the middleware group, silently public if [SEC-2](#sec-2-admin-middleware-fails-open-when-env-var-is-empty) triggers, and invisible to any WAF rule keyed on the literal `/admin/` prefix.
- **SEC-7 (M)**: Audit trails accept operator identity from the request body without cross-checking `OperatorNameFromContext`. `handlers_proposals.go:274-329` (`approved_by`), `operator_control.go:337-350` (`created_by`/`updated_by`), `handlers_council.go:99-158` (`resolved_by`). Only `handlers_admin_tokens.go` bothers to use the context-resolved operator.
- **SEC-8 (M)**: No request-body size limit; no rate limiting anywhere. `decodeJSONBody` never wraps in `http.MaxBytesReader`; no `golang.org/x/time/rate` or `middleware.Throttle` imports across `internal/`. Rerun/dispatch fan-out has no back-pressure.
- **SEC-9 (M)**: CORS `AllowCredentials: true` with localhost-only host allow-list — dev-friendly but ships as-is. Combined with anonymous read/WS surface, any localhost page can drive the API. `AllowedHeaders` also omits `X-Operator-Token`, so cross-origin admin calls fail — teams likely edit prod CORS rather than tighten it.
- **SEC-10 (M)**: `redactSecrets` (`internal/api/handlers_admin.go:65-93`) is applied only at `RecordClientError`. Not wrapped around `serverError`, provider `call.Error` writes, or any `slog.Error(..., "error", err)` — dozens of sites in `architect`, `council`, `discoverymesh`.
- **SEC-11 (L)**: `AdminMetrics`/`LiveStats` diagnostic endpoints skip admin auth by design (per-subscriber `JoinedAt` and queue depth are recon surface).
- **SEC-12 (L)**: `config.Config` has no `String()`/`LogValue()` scrubber — any future `logger.Info("startup", "cfg", cfg)` prints all API keys, DB URL, and admin token.
- **SEC-13 (L)**: `loadTemplateManifest` (`internal/engineer/template.go:26-57`) joins caller-supplied `templateName` under `experiments/templates/` with `filepath.Clean` but no `..`/`/`/`\` guard or allow-list. Not exploitable today because no HTTP endpoint sets it directly, but a defense-in-depth guard is cheap.

---

## Repeated patterns worth flagging

- **Sentinel errors declared but not consistently returned.** `providers.ErrProviderRunNotFound` (Modal-only), `latestActiveRun`'s stringly sentinel, `jobs.classifyWorkflowFailure`'s substring switches — all combine to make error-flow interpretation brittle. An `errors.Is`-friendly sentinel family enforced via an interface test would fix all three.
- **`context.Background()` in deferred completion paths.** `jobs/manager.go:383`, `engineer2/session.go:193/199/215/221/273/277/818`, `engineer2/supervisor.go:326/337`, `discoverymesh/service.go:392`, `engineer2/dispatcher.go:272/298`. Consistent behavior but no shared helper — a central `ctxutil.CompletionContext(parent, 5*time.Second)` would centralize the policy.
- **Provider-specific keywords in service-layer error interpretation.** [BE-2](#be-2-provider-specific-error-string-matching-leaked-into-service-code), [BE-11](#backend), and `jobs/manager.go:397-435` (`classifyWorkflowFailure` matching `"oom"`/`"memory"`/`"unauthorized"`) all encode business rules as text searches.
- **`WithX` fluent setters + nil guards.** Every service is `NewService(...)` then further mutated by `WithLiveBroker`, `WithPostRunCritic`, `WithManifestRefresher`, etc. Every method then guards `if s.x != nil`. A `Deps` struct passed to `NewService` would eliminate the nil-guard proliferation.
- **Two parallel fetch layers on the frontend.** `fetchApi<T>` (unchecked assertion) and `fetchApiParsed` (zod). New pages default to the shorter unchecked one; discouraging `fetchApi<T>` in code review is the practical fix.
- **Detail-record caches segregated by consumer suffix.** `['threads','detail', id, '<page>']` across 4 pages, `['proposals','detail', id, '<page>']` across 2. Each page independently hits the backend and independently reconciles WS invalidations. Consolidate on one key per (kind, id).
- **Row-as-button pattern implemented four different ways.** Should be a shared `<RowLink>` component around TanStack Router `<Link>` so keyboard, focus ring, prefetch, and right-click-to-new-tab behave identically.
- **Live subscriptions declared per-page with hand-picked topics + query-key arrays.** Easy to forget a key (memory page invalidates `['research']`/`['artifacts']`/`['manifests']` which it doesn't own). A topic→queryKey registry would let pages declare only topics they care about.

---

## Spec vs. reality — gaps

Ranked by distance from the automated-research-lab spec / convergence plan:

1. **Self-Improvement Loop (spec §6) is 0% implemented.** No `self_improve`/`SelfImprov` symbols in `internal/` or `web/src/`. Prompt-version and llm_runs primitives exist, but the proposal → benchmark → staged-rollout → rollback flow is absent. Largest identity-defining gap.
2. **`escalate_to_architect` → real Architect revision loop.** Engineer2 routes escalations to a `architect_revises_proposal` human gate. Design doc §17 (Deferred) acknowledges this; `providers/thread_program.go` has `ProposalRevisions` schema slots but nothing consumes them mid-experiment.
3. **Chronicler weekly digests / per-thread summaries.** `internal/chronicler/service.go` (521 lines) has no `digest`/`weekly`/`WeeklyDigest`/`thread_summary` symbols. Explicitly listed under V1 Reporting on the roadmap.
4. **Engineer session state invisible to live broker.** `engineer_sessions`/`engineer_iterations`/`critic_reviews`/`engineer_tool_calls` inserts have zero `publishLiveUpdate` calls; broker has no `TopicEngineer`; `/engineer-sessions/$sessionId` and `engineer-session-panel` don't call `useLiveSubscription`. Operators can't watch a session iterate live.
5. **Mid-session human feedback injection.** Runbook §Human Feedback explicitly: "not supported yet". Operators can only cancel + revise proposal + re-dispatch.
6. **Long-lived Architect research-program ownership.** `thread_program.go` produces a plan, but there is no persistent Architect worker driving a thread across multiple experiment cycles. Called out as Build 3 in the convergence plan.
7. **Portfolio-aware taste + version-comparison UX.** `taste_build4.go` (1,207 lines) produces the metrics; frontend has placeholder tables and no version-diff view.
8. **Compute provider set narrow.** `modal`, `local_python`, `mock` only. Spec §5.1 implies multi-provider swappable execution.
9. **No container isolation for engineer workspaces.** Design §13 accepts host-level blast radius. Given Engineer authors and runs arbitrary code, this will bite in a shared-host deployment.
10. **Prompt-version editing / rollout UI absent.** `prompt_versions` table + `store_versions.go` + `TopicPromptVersion` exist and `/llm` lists them, but no editing, staged-rollout, or A/B. Precondition for safe self-improvement.

---

## Tech-debt hotspots

- **Legacy Engineer v1 is still live** alongside v2. `internal/engineer/service.go` (1,672 lines), `reviewed_launch.go` (468), `template.go`, `capability.go`, `policy.go`, `spec.go`, `select.go`, `workspace.go` — all threaded through `app.go:148-347` and `app.go:557-582`. Every engineer2 change has to keep the v1 surface consistent. Pick a cutover date or explicitly own the dual path.
- **Store monoliths ripe for a Round-5-style split.** `internal/research/discovery_mesh.go` (2,105), `manifest_context.go` (1,314), `taste_build4.go` (1,207), `taste_calibration.go` (1,162), `strategic_council.go` (1,153), `operator_control.go` (1,144), `thread_programs.go` (1,142), `engineer_contracts.go` (1,008). Round-5 split covered the top two; the next tier is now the tallest.
- **Engineer2 hot files are already large.** `session.go` (1,063), `dispatcher.go` (677), `supervisor.go` (594), `post_run_supervisor.go` (296). Follow-up split would help.
- **Documentation drift.** CLAUDE.md says "migrations 000001-000029"; actual is 000001-000038. CLAUDE.md doesn't list `engineer2/`, `critic/`, `workspace/`, `opencode/`, or `mcpserver/` under key directories, and describes Analysis providers with only Scout/Architect/Reviewer roles (no Critic). AGENTS.md is current and now drifts from CLAUDE.md — effectively two different agent contracts.
- **`DEFAULT_COMPUTE_PROVIDER` default drift.** `internal/config/config.go:578` defaults to `mock`; AGENTS.md/CLAUDE.md/README.md/`.env.example` all say `modal`.
- **`paperswithcode` discovery source is actually scraping HuggingFace trending papers.** `internal/discoverysources/paperswithcode/client.go:19` sets `defaultBaseURL = "https://huggingface.co/papers/trending"`. Regex-based HTML scraper is fragile. Off by default so blast radius is low.
- **Admin-token handlers lack HTTP-level tests and audit events.** `handlers_admin_tokens.go` only `slog.Info`s issuance/revocation despite being security-sensitive. Every other admin write emits `audit_events` via `recordAuditEvent`.
- **21 `notImplemented(w, "...")` early-outs remain** in split handler files — unreachable in production because dependencies are always wired at app startup. Either drop or collapse into the standard `requireDB(w)` gate.
- **Commit-message drift on `2bcc31e`.** Message describes ErrProviderRunNotFound + cache invalidation + 19→77 route test expansion; the diff is only `engineer-critic-harness-design.md` + `web/test-results/.last-run.json`. Not incorrect, just noise for future commit-log archaeology.

---

## Potential major feature for next cycle

### Recommendation: Live Engineer v2 iteration observability + Architect revision loop (Slice 1)

**Why this one.** Engineer v2 is the newest capability and the least observable — sessions run through opencode, emit signals via MCP, and pass through the Critic, but the operator UI can only *poll* their state, and once a session transitions past `running` even the polling stops (see [FE-6](#frontend)). Meanwhile the design doc lists the `escalate_to_architect → Architect revision → re-dispatch` triangle as Deferred, even though the schema slots (`providers/thread_program.go` `ProposalRevisions`) and the human-gate stub already exist. Combining these two into one deliverable gives operators the "watch an experiment iterate itself into a working state" view that the whole system is built around, and it's genuinely two tractable slices, not a full self-improvement build.

**Slice A: live engineer session pipe.** Est. ~2–3 PRs.
1. Add `TopicEngineer` to `internal/live/broker.go` alongside the existing 17 topics.
2. Wire `publishLiveUpdate(...)` calls into `research/engineer_contracts.go` (`CreateEngineerSession`, `AdvanceEngineerIteration`, `UpdateEngineerSessionStatus`), `research/engineer_tool_calls.go` (`RecordEngineerToolCall`), and the critic-review inserts.
3. Add `useLiveSubscription({ topics: ['engineer'], queryKeys: [['engineer-sessions','detail', sessionId]] })` on `web/src/routes/engineer-sessions/$sessionId.tsx` and `components/panels/engineer-session-panel.tsx`.
4. Move `useEngineerSessionDetail` off the `poll` gate onto broker invalidation (keep polling as a fallback while the WS is disconnected — the provider already handles offline replays).
5. Extend the operator dashboard tile that shows Engineer v2 health with a "live sessions" strip.
6. Add a unit test that fires `AdvanceEngineerIteration` and asserts a broker publish arrives on `TopicEngineer`.

**Slice B: automated Architect revision loop.** Est. ~3–5 PRs.
1. New workflow_kind `architect_revision` registered in `jobs/manager.go` with its own handler.
2. Extend `engineer2` escalation router: `escalate_to_architect` writes a `proposal_revision_request` row (new column set on `proposals` or a small child table) instead of parking in `architect_revises_proposal` human gate.
3. Architect worker consumes the request via `strategic.ThreadPlan` output, produces a successor proposal (schema already there via `thread_program.go` `ProposalRevisions`), and re-enters `engineer2.Dispatcher.dispatchCandidate`.
4. Reviewer/Council pass gated by config (`ARCHITECT_REVISION_REVIEWED=true`) — keep the existing human gate as a fallback path behind a feature flag.
5. Chronicler picks up the revision chain (parent proposal + successor + engineer runs) into a single report and threads the audit trail.
6. Operator UI: on the proposal-detail page, show "revised from" / "revised to" links; on the engineer-session-detail page, show "escalations sent, revisions received" counters. Both surfaces already exist; the additions are ~50 lines.

**Complementary hardening to bundle in (small).** Address the two blockers surfaced in this audit that would otherwise trip this feature:
- **[BE-3](#be-3-engineer2-dispatcherstop-can-deadlock)/[BE-4](#be-4-engineer2-supervised-sessions-detached-from-request-ctx)** — because Slice B multiplies the number of concurrent supervised sessions per experiment, the Stop-vs-dispatch race and detached `context.Background()` become materially more likely. Fix `dispatcher.go`'s `inFlight` to atomically replace the placeholder with the real entry (single map insert holding the full `dispatchedSession` at reservation time, mutating the real cancel/done in-place under the same lock), and thread the incoming ctx through `runSupervisedSession` via `context.WithoutCancel` so shutdown is real but request cancellation isn't propagated to detached sessions.

**What this unlocks.** Slice A gives operators live drop-in on the Engineer v2 loop for the first time. Slice B closes the outer feedback triangle — the system can revise a proposal that the Engineer can't finish, without a human touching it. Together they're the last precondition to Build 6 (bounded self-improvement) because you have a shipping baseline of automated inner-loop revision to compare against.

**Explicit non-goals.** No shadow prompt-rollout, no benchmark harness, no prompt-editor UI (all part of the eventual Build 6 self-improvement work — deliberately deferred).

---

## Overall health

**Backend.** Structure is good: interfaces used consistently for provider abstraction, `slog` + `context` threaded through most services, migrations numbered and symmetric with idempotent `IF EXISTS` guards, pipeline stages have clear boundaries. Constructor injection is the norm and errors wrap with `%w`. Test coverage is strong for pure logic (council deliberation, engineer validation, engineer2 state machine, taste heuristics) and integration tests cover several cross-service handoffs. Weak points cluster in three areas: the `engineer` package has drifted into a god object mixing orchestration with provider-specific error interpretation; `engineer2`'s in-flight session lifecycle has a real race and a detached ctx; and the mission-critical async job/queue paths have thin unit coverage despite carrying every LLM-driven workflow.

**Frontend.** All the right building blocks are present — typed router with zod-validated URL params, working WebSocket + query-invalidation provider with visibility handling and reconnect resync, zod schema layer, shared api-client with a typed `ApiError`, global ErrorBoundary keyed on route. Live-update tests cover visibility/hidden-buffer/reconnect paths. Where discipline slips: ~30 fetch sites bypass `fetchApiParsed` and hand-write TS interfaces; query-key hygiene has drifted (3–4 cache silos per detail record, one outright collision); two pages fetch whole tables to derive header numbers; a live route (`engineer-sessions/$sessionId`) shows a "Live" badge with neither WS nor polling on its session record. Glass-UI accessibility is the weakest surface: row-button focus is barely perceptible, admin nav popover has no ARIA state, three prominent proposal decision buttons are inert.

**Security & observability posture.** Token issuance itself is well-designed — sha256 storage, one-time raw-token return, prefix-only UX, constant-time compare, context-threaded operator name. The surrounding router aggressively favors dev ergonomics: admin gate opt-in on an env var, MCP handler outside every middleware, every GET/WS anonymous, one provider embedding its key in a URL that persists into an anonymous-read table. Redaction exists but is applied at exactly one call site. Audit events are recorded consistently but three handlers accept `approved_by`/`resolved_by`/`updated_by` from the request body without cross-checking the middleware-resolved operator. No request-body size limits, no rate limiting, no back-pressure on rerun/dispatch fan-out. The system is currently defended primarily by network isolation, not by application-layer controls — worth an explicit decision if the deployment target ever changes.

**Development activity.** Single-author, PR-per-branch cadence, no inline `TODO`/`FIXME`/`XXX` markers anywhere in `internal/` or `web/src/` (debt tracked in docs instead). The last 26 commits are the Engineer v2 + Critic harness landing cleanly through slices 1→4c→post-run→dispatcher→operator drilldowns→failure diagnostics→operator runbook, then a week of CI stabilization for Chromium/Playwright. Momentum is strong. The main risk right now is not features shipping too slowly — it's the security-in-depth and observability items in this report accumulating unaddressed while the Engineer v2 surface grows.
