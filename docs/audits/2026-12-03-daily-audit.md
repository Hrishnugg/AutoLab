# AutoLab Daily Audit — 2026-12-03

> Automated daily review covering Go backend, React operator frontend, database/migrations/security posture, and recent-commit health signals. Produced by parallel subagent review of `/home/user/AutoLab` at commit `a1afd1e`.

## 1. Summary

- Build and tests are green across the Go backend and the frontend unit suite. `make build`, `go vet ./...`, `make lint`, `make test` (44 packages), `make web-test` (91 tests), `make web-lint` all pass. `make web-build` fails only because `web/node_modules/` is empty in this sandbox — not a code regression.
- Three HIGH-severity security findings exist today and should be tracked as blockers for any non-local deployment. ~20 other correctness, data-integrity, and UX issues sit behind them.
- The repository has had **no commits in ~180 days** (tip of main is `2026-06-08`). The engineer2 rollout visible across the last 30 commits appears paused mid-stream; `CLAUDE.md` has drifted and no longer describes the current subsystem list (claims 29 migrations, reality is 38; omits `engineer2`, `critic`, `mcpserver`, `opencode`, `workspace`).
- One concrete feature proposal is included at §8: an **Insight Ledger** that turns completed experiments into structured, queryable lessons that the strategic council can consult. It is justified below as the smallest change that materially advances the spec's "taste over throughput" and "self-improvement as a first-class feature" principles given what already exists.

## 2. Build & test health

| Check | Result | Notes |
|---|---|---|
| `make build` | pass | Clean Go build of `./cmd/lab`. |
| `go vet ./...` | pass | Silent across all packages. |
| `make lint` | pass | gofmt + vet both clean. |
| `make test` | pass | All 44 Go packages, ~20s wall-clock. `internal/providers` longest at ~16s. DB integration tests under `internal/integration/` skipped (no local Postgres). |
| `make web-test` | pass | 27 files, 91 tests, 10.6s. |
| `make web-lint` | pass | 0 errors, 22 warnings — all `react-hooks/exhaustive-deps`. |
| `make web-build` | fails (env) | `TS2688: Cannot find type definition file for 'vite/client' / 'node'` because `web/node_modules/` is empty in the sandbox. `npm ci && npm run build` would resolve. |

CI: `.github/workflows/test.yml` (backend + frontend lint/build/test) and `.github/workflows/e2e.yml` (Playwright smoke against a live pg17 stack, 35-min timeout, with `ENGINEER_SESSIONS_ENABLED=false` by design). No jobs are commented out or disabled.

## 3. Recent-commit workstreams (last ~30 commits before the 180-day pause)

1. **Engineer v2 end-to-end rollout.** Slice-series landing: foundation, workspace scaffolder, critic foundation, opencode substrate, MCP read-only tools, signal & lifecycle. Followed by session supervisor, live opencode stabilization, reviewed-workspace launch + dispatch, default discovery dispatch, post-run critic routing, and the chronicler fix for reviewed engineer2 runs.
2. **Operator surface for engineer2.** Experiment operator panel, sessions drilldown, failure diagnostics + critic revise-rate health metric, operator readiness runbook.
3. **Critic service.** New `internal/critic/` package plus `CRITIC_REVISE_RATE_ALERT` surfaced on `/api/v1/admin/metrics`.
4. **Per-operator admin tokens.** Issuance/revoke endpoints, sha256-hashed `operator_tokens` table (migration 000030), audit-trail attribution via request context, `/admin/tokens` UI.
5. **CI + observability hardening.** `/api/v1/admin/metrics` endpoint, Playwright e2e smoke with stabilization follow-ups, handlers/store split into per-domain files, zod as source of truth, growing route test coverage.

## 4. Priority findings

### 4.1 Security — HIGH

| # | File:line | Finding |
|---|---|---|
| S1 | `internal/httpserver/router.go:194-197` | Admin middleware is only installed when `OPERATOR_ADMIN_TOKEN != ""`. If the env var is unset the entire `/admin/*` group and every experiment mutator are unauthenticated — including `POST /admin/tokens`, so an attacker can self-issue a persistent DB-backed token. CLAUDE.md calls this "legacy behavior for tests"; there is no startup warning and no prod-vs-dev gate. Should fail closed by default with an explicit `ADMIN_AUTH_DISABLED=true` opt-out for test environments. |
| S2 | `internal/api/handlers.go` + router `router.go:157-158` + `internal/research/operator_control.go:566-568` | `GET /api/v1/llm-runs/{id}` is outside the admin group yet returns raw `request_payload`, `response_payload`, and `structured_output`. Any CORS-allowed caller can read prompts and responses verbatim. Either gate behind `requireAdminToken` or redact for non-admin callers. |
| S3 | `internal/api/live.go:21-54` | The WebSocket upgrade accepts any `Origin` resolving to `localhost`/`127.0.0.1`/`::1` and never checks an operator token. Subscribers receive every topic in `live.SupportedTopics()`. Combined with S1/S2, any local process can drain research/proposals/council/audit events. Require token at handshake (query param or first-message auth); drop hard-coded origin list in favor of config. |

### 4.2 Security — MEDIUM / LOW

- **`internal/providers/gemini_analysis.go:391`** builds `?key=<apiKey>` into the request URL. Lands in any proxy/round-tripper log. Switch to the `x-goog-api-key` header to match the other providers.
- **`internal/httpserver/router.go:93-96`** CORS `AllowedHeaders` omits `X-Operator-Token`; a compliant browser cross-origin admin request would fail preflight. Either admin writes have been exercised only same-origin (so CORS layer is misleading) or non-browser clients are the only consumers. Add the header and narrow `AllowedOrigins` from "any localhost port" to the configured dev origins.
- **`internal/mcpserver/session.go:38-48`** `sessionFromRequest` splits `Bearer session:<id>:<secret>` and trusts `<id>` without validating `<secret>`. Any peer that reaches `/api/v1/mcp/engineer` with a guessed session id can impersonate it.
- **`internal/api/operator_control.go:329-331`** `PutThreadAllocationOverride` and similar handlers take `created_by`/`updated_by` from the request body and use them as audit `actor_ref` instead of `OperatorNameFromContext(ctx)`. A valid-token caller can forge the audit trail. Replace body fields with context identity.
- **`internal/api/handlers.go:172-187`** `decodeJSONBody` reads unbounded `r.Body`. Any POST (including `POST /api/v1/client-errors`, which is deliberately public) can OOM the process. Wrap with `http.MaxBytesReader` (e.g. 1 MiB default, 10 MiB for hydrate routes).
- **`web/.env.local` baked into Vite bundle.** `VITE_OPERATOR_TOKEN` ships inside the built JS. Fine for a solo dev, but should be documented and the UI should prefer a session-only paste-in token, especially once the DB-backed per-operator tokens become primary.

### 4.3 Correctness — Backend

- **`internal/mcpserver/signal_bus.go:88-112`** send-on-closed channel race. `Publish` reads `ch` under `RLock`, releases, then does `ch <- sig`. A concurrent `Release` can `close(ch)` between RUnlock and the send. Caught by `server.WithRecovery()` so it doesn't crash, but it is a live data race; serialize close via `sync.Once` or move the send under the read lock.
- **`internal/api/live.go:23,27`** returns plain `http.Error` for "broker not configured" / "forbidden origin" instead of the project's `writeError` envelope. Frontend `formatApiError` can't map these.
- **`internal/jobs/manager.go:96-113, 468-500`** in-memory job queue appends snapshots to `m.order` / `m.jobs` forever and spawns one `go m.executeMemory` per Submit with `context.Background()`. Long-lived processes grow without bound and shutdown doesn't wait on these goroutines. Add an eviction cap + propagate the manager's root ctx.
- **`internal/engineer2/session.go:210-230`** if `CreateSession` succeeds but `SetEngineerSessionOpenCodeSessionID` fails, `Start` returns without calling `client.Abort`. Orphans an opencode session per failure. Wrap the write with a deferred `Abort` on error.
- **`internal/engineer/workspace.go:287-306`** `copyDir` registers `defer sourceFile.Close()` / `defer targetFile.Close()` inside the `filepath.WalkDir` callback, so defers accumulate until the walk ends. Large templates can exhaust fds, and the deferred close also swallows the final write error. Refactor to a per-file helper where the defer scope ends per file.
- **`internal/live/broker.go:188-203`** `onDrop` is invoked while the broker's write lock is held during `Publish`. A synchronous handler that touches other locks would stall every publish. Move drop callbacks off the critical section.
- **`internal/httpserver/router.go:38-55`** `requireAdminToken` nils out only when both env token is empty and handler is nil; a non-empty token plus nil handler NPEs at line 45. Unreachable in production wiring but exposed by the interface.
- **`internal/scout/service.go:180-202`, `internal/council/service.go:630-653`, `internal/discoverysources/service.go:287-303`** unbounded fan-out: one goroutine per candidate with no concurrency cap. A 50-candidate scout batch issues 50 concurrent LLM requests. Bound via `errgroup.SetLimit` or a worker pool.
- **`internal/automation/discovery.go:149-304`** cycle fails fast on any sub-stage error, aborting later stages. A transient reviewer error should not block architect/council/engineer/chronicler for that cycle.
- **`internal/engineer2/session.go:634-642`** `ObserveTurn` drops `tokensIn`/`tokensOut` on the floor — only cost and turn count are persisted.

### 4.4 Correctness — Frontend

- **`web/src/lib/use-engineer-session.ts:36`** `useEngineerSessionsList` hard-codes `refetchInterval: 5000`. Every browser tab hammers the list endpoint every 5 s even when nothing is running. Detail hooks correctly gate polling on `session?.status === 'running'`; the list should match.
- **`web/src/lib/live-updates.tsx:422-435`** `normalizedQueryKeys = useMemo(..., [options.queryKeys])` — but every caller passes a fresh inline array, so the dep changes every render. The registration effect re-runs each render and the broker sees a new `subscribe` frame per parent render. Normalize on a JSON-stable key instead of reference.
- **`web/src/lib/live-updates.tsx:191,212`** `lastEntryInvalidatedAtRef.current.set(...)` is never deleted. `unregister()` cleans the delayed timer but leaves this map; auto-incrementing ids mean it grows unboundedly in long-lived sessions. Minor leak.
- **`web/src/routes/experiments/$experimentId.tsx:114-124`** two inline `useQuery`s call `fetchApi<...>` with inline shape assertions, bypassing `fetchApiParsed`/zod. The page assumes nested `proposal.proposal.proposal.title`; if the backend ever flattens, a runtime crash lands on a user-visible page.
- **`web/src/routes/admin-tokens/index.tsx`** no revoke confirmation (a single-click kills an active token), and no entry in `nav-bar.tsx`'s `NAV_GROUPS` — the route exists but is unreachable from the UI. Tests do not cover the admin-tokens page.
- **`web/src/routes/engineer-sessions/index.tsx`** has no `useLiveSubscription`; stale rows persist for up to 5 s even when WS events are available.
- **`web/src/lib/api-client.ts:79-84`** attaches `X-Operator-Token` to every `/api/v1/admin/*` request, including the intentionally token-less `/admin/live-stats` and `/admin/metrics` diagnostic endpoints. Any proxy that logs headers will record the token. Add a path allow-list.

### 4.5 Data integrity / migrations

- **`migrations/000013_council_escalations.up.sql:17`** `UNIQUE (proposal_id, status)` combined with `ON CONFLICT (proposal_id, status)` in `internal/research/council_escalations.go:82` allows a single proposal to have both a `pending` and a `resolved` row. Either drop `status` from the key or make it `WHERE status='pending'` partial.
- **Enum CHECK rewrites in `000013/000014/000015/000017/000018/000019/000020/000031`** are all up-only: down migrations shrink the allowed set and will fail if any row holds one of the removed values. Not a runtime bug today, but a foot-gun for ops.
- **Dynamic-filter columns lack indexes**: `llm_runs.model_provider`, `llm_runs.model_name`, `prompt_versions.role`, `artifacts.owner_kind/owner_id/artifact_kind`, `audit_events.actor_kind/target_id`. On a growing audit/LLM table the operator dashboard will degrade. Add targeted btree indexes.
- **No body size caps** at the API layer (see §4.2).
- **`experiment_runs UNIQUE (provider_name, provider_run_id)`** treats NULLs as distinct — many pre-launch failures with NULL `provider_run_id` are accepted per provider. Document that the uniqueness only protects launched rows.

## 5. Documentation drift

- `CLAUDE.md` still says "migrations 000001–000029" and does not mention `engineer2`, `critic`, `mcpserver`, `opencode`, or `workspace` as subsystems. Reality is migrations 000001–000038, with those directories well-populated. `AGENTS.md` is current; `CLAUDE.md` should be regenerated from it.
- `README.md` describes admin auth exclusively via `OPERATOR_ADMIN_TOKEN` + `VITE_OPERATOR_TOKEN`. The newer DB-backed `operator_tokens` flow and `/admin/tokens` UI are undocumented at the README level.
- Root-level loose planning docs (`automated-research-lab-{spec,implementation-plan,technical-design}.md`, `engineer-critic-harness-{design,plan}.md`, and the one-off `operator-qa-report-2026-04-17.md`) crowd the repo top. Candidate for `docs/archive/` move.

## 6. Repo activity signal

- Latest commit on `main`: `a1afd1e` (`2026-06-08`). The scheduler ran this audit on `2026-12-03`, so the tree has been frozen for ~180 days.
- 209 net-new files landed across the last 30 commits before that pause, dominated by `internal/engineer2/`, `internal/critic/`, `internal/mcpserver/`, `internal/workspace/`, `internal/opencode/`, and the matching React surfaces.
- Zero stale TODO/FIXME/HACK markers in `.go` / `.ts` / `.tsx`. The only grep hits are an assertion in `engineer-critic-harness-plan.md` and lockfile noise.
- CI workflows are intact and would run on a resumed push.

**Interpretation:** the engineer2 rollout appears in-flight (post-run critic routing landed, operator UI shipped, docs runbook added) but no commit has followed in six months. This audit treats that as a project-level observation to surface, not a code finding to fix.

## 7. Positive observations (no action)

- Go test suite is small, fast (~20s), and green across all 44 packages.
- Frontend test coverage grew from 19 to 77 routes-with-tests over the last audit cycles.
- Zero dated TODOs in the source tree.
- The `operator_tokens` table + sha256 + prefix-only listing is a solid foundation once S1 is closed.
- `writeError` envelope + `formatApiError` give a clean error-contract surface; only the WS upgrade path and admin-token issuance route break the convention.
- The `/api/v1/control-plane/overview` cache (`internal/cache/`) with broker-driven invalidation is a nice piece of design.

## 8. Feature recommendation — the "Insight Ledger"

### 8.1 Motivation

The spec's two load-bearing principles are *taste over throughput* and *self-improvement as a first-class feature*. The current pipeline writes a `report` per completed experiment and embeds its text into `memory_chunks` for retrieval. That gives the system vector-search over prose, but **no structured record of what a run actually taught the lab.** The strategic council reviews portfolio allocation using `thread_allocations` metrics (budget, parallelism) and retrieval over reports — not a canonical list of lessons. Consequently:

- The system cannot answer "which hypothesis families have we already disproven?" without a council seat re-reading every relevant report.
- The taste function has no labeled feedback signal from downstream outcomes beyond the existing `taste_calibration` snapshot, which works off convergence detection rather than outcome labels.
- Human operators reviewing `human_gate_required` proposals have no structured "what did last quarter's experiments in this thread conclude?" view.

This is exactly the gap where a small, well-typed layer beats more LLM retrieval.

### 8.2 Proposal

Add an **Insight Ledger**: a structured, append-only table of lessons extracted at each experiment's close, keyed to the originating proposal/thread, with explicit hypothesis / outcome / confidence / applicability fields. A meta-Chronicler stage writes rows, operators can edit them via `/admin/insights`, and both the Architect and the strategic council read from it during planning.

**New table** (migration 000039 shape):

```sql
CREATE TABLE insight_ledger (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  experiment_id   UUID NOT NULL REFERENCES experiments(id) ON DELETE CASCADE,
  thread_id       UUID REFERENCES research_threads(id) ON DELETE SET NULL,
  proposal_id     UUID REFERENCES proposals(id) ON DELETE SET NULL,
  hypothesis      TEXT NOT NULL,
  outcome         TEXT NOT NULL CHECK (outcome IN ('supported','refuted','inconclusive','mixed')),
  evidence_summary TEXT NOT NULL,
  applicability   JSONB NOT NULL DEFAULT '{}'::jsonb, -- tags: model families, task domains, compute regime
  confidence      DOUBLE PRECISION NOT NULL CHECK (confidence BETWEEN 0 AND 1),
  source          TEXT NOT NULL CHECK (source IN ('chronicler','operator')),
  superseded_by   UUID REFERENCES insight_ledger(id),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX insight_ledger_thread_outcome ON insight_ledger(thread_id, outcome);
CREATE INDEX insight_ledger_experiment ON insight_ledger(experiment_id);
```

**New backend service** `internal/insights/` with:
- `ExtractFromReport(ctx, reportID) ([]Insight, error)` — called by the Chronicler post-write, issues one structured LLM call (reuses the `AnalysisProvider` interface) to produce typed rows from the report.
- `List(ctx, ListFilters)` and `Supersede(ctx, oldID, newID)` for the admin UI.

**API** (gated by `requireAdminToken` write, read via the same control-plane cache invalidation pattern already in place):
- `GET /api/v1/insights?thread_id=...&outcome=...`
- `POST /api/v1/admin/insights/{id}/supersede`
- `PATCH /api/v1/admin/insights/{id}` for operator curation

**Planning integration (the payoff):**
1. **Architect prompt** gets a new context section — "Known lessons for this thread (last N, highest-confidence refutations first)" — generated by a cheap SQL rollup, not retrieval. Prevents re-proposing hypotheses the lab has already refuted.
2. **Strategic council seat prompt** gets a per-thread "evidence table" built from the ledger. The council currently votes on allocation with aggregate metrics; the ledger lets it vote on *evidence*.
3. **Taste calibration** gains an outcome-labeled feedback signal: for each past proposal, whether its downstream insight came out `supported` vs `refuted`, feeding a logistic calibration of the taste score alongside the existing convergence-based calibration.

**New operator UI** `/admin/insights`:
- Thread-scoped table with filters on outcome + applicability tags.
- Chronicler-generated rows show a diff view against the originating report.
- Supersede link lets an operator mark an older lesson as replaced by a new one (lineage preserved for the council).

### 8.3 Why this and not something bigger

- Every ingredient already exists: Chronicler service, AnalysisProvider interface, prompt_versions traceability, workflow_runs for async extraction, admin UI pattern, taste_calibration, strategic council prompts, control-plane cache.
- Scope is one new migration, one new Go package, one new React route, and three prompt patches. Shippable inside a two-week slice.
- It materially advances three stated principles (taste, empiricism, self-improvement) without requiring new providers, new compute, or new infrastructure.
- Alternative bigger features considered and deferred:
  - *Cost-aware scheduler with per-thread budget enforcement* — valuable but duplicates portfolio allocation knobs that already exist.
  - *Deterministic experiment replay* — needs lockfile/seed capture across the compute provider abstraction; a bigger cross-cutting change.
  - *Public weekly digest* — nice-to-have but not aligned with the spec's "outputs are primarily internal" v1 scope.

### 8.4 Success criteria (if built)

- After a thread accumulates ~10 completed experiments, the Architect's proposal rate for already-refuted hypothesis families drops measurably (track via tagged applicability).
- The strategic council's rationale text starts citing insight IDs (observable in `strategic_council_sessions.rationale`).
- Taste-score AUC against `outcome='supported'` labels improves over the convergence-only baseline within the next calibration snapshot.

## 9. Not covered in this audit

- **Playwright e2e** was not run (gate skipped by scope).
- **Database integration tests** under `internal/integration/` require `AUTOLAB_RUN_DB_INTEGRATION=1` and a live Postgres; skipped in sandbox.
- **Load / soak testing** of the live broker and the automation loop is out of scope for a daily audit.
- **Dependency CVE scan** was a superficial version check; a proper `govulncheck` + `npm audit` run should be a separate daily or weekly task.

---

*Next audit due: 2026-12-04.*
