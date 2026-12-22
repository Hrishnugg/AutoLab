# AutoLab Daily Audit — 2026-12-22

**Scope.** Full-repo audit covering backend (API/auth/security), domain services (scout → chronicler), infrastructure (providers, cache, jobs, live broker, DB), frontend (`web/`), and testing/CI. Produced by five parallel sub-audits plus a synthesis pass.

**Repo snapshot.** 245 Go files (154 non-test + 92 test ≈ 60% ratio), 110 TS/TSX frontend files with 27 Vitest suites and 7-case Playwright smoke, 38 migrations (`000001` → `000038_git_artifact_kinds`), last commit on `main` is 2026-06-08 (`a1afd1e`, PR #14 — engineer-v2 slice4c signal lifecycle).

---

## 1. Headline signals

- **CI is currently red on `main`.** `internal/scout/service.go:669-699` fails `gofmt -l`; every PR will bounce until `gofmt -w` is run.
- **Several core guarantees are observed only accidentally.** Semantic "memory" uses an FNV hash instead of a real embedding; cost accounting for Modal/local runs is a placeholder fraction of budget; LLM cost is not tracked at all; operator audit-attribution accepts caller-supplied actor names.
- **Engineer2 lifecycle is fragile under cancel/restart.** The dispatcher detaches from the caller's context, the in-flight reservation has a stub-cancel race, and process restart marks every live Modal sandbox as `provider_run_expired`.
- **No critical new vulnerabilities, no committed secrets, no XSS sinks** — the hygiene baseline is good. The issues below are correctness, honesty of metrics, and attack-surface reduction.

---

## 2. Cross-cutting themes

### 2.1 "Honest metrics" debt
The dashboard and `/admin/metrics` surface look trustworthy but several values are synthetic:

- `estimateModalCostCents = budgetCents / 2` and `estimateLocalCostCents = budgetCents / 5` (`internal/providers/modal.go:609-618`, `local_python.go:361-370`) — compute cost is a placeholder, not a bill.
- `llm_runs` has no `cost_cents` column at all; LLM spend never rolls up anywhere, only tokens.
- `memory.embedText` is a 1536-dim FNV bag-of-tokens projection (`internal/memory/service.go:190-227`); cosine results are lexical, not semantic.
- Gemini `thoughtsTokenCount` is dropped (`internal/providers/gemini_analysis.go:426-427`), so thinking-mode output tokens are under-counted.

### 2.2 Confidence-range drift
CLAUDE.md states `confidence.Normalize` is applied at the council/strategic emit boundaries. In practice:

- **Applied correctly:** council (`council/service.go:733`), critic (`critic/service.go:128`), strategic (`strategic/service.go:761`).
- **Missing:** scout (`scout/service.go:619-628` — merged confidence from per-observation raw values), reviewer (`reviewer/service.go:548-556` — raw taste_confidence passed to `LitePolicy` which assumes 0–100). A provider ever returning 0–1 values will silently either always-escalate or never-escalate.
- **Range stripping:** `sanitizeAnthropicSchema` removes `minimum`/`maximum` from the enforced schema (`internal/providers/anthropic_analysis.go:539-561`), so the Anthropic provider accepts out-of-range scores.

### 2.3 Transactional discipline
Multi-write pipelines commit mid-flight on failure, leaving observable inconsistent state:

- Scout findings + taste score (`scout/service.go:215-224`).
- Reviewer proposal update + council escalation + refresh/scheduler (`reviewer/service.go:120-199`).
- Council escalation update + proposal status + discovery + manifest + scheduler (`council/service.go:399-473`).
- Chronicler report + artifact attach + discovery entry (`chronicler/service.go:112-141`).
- Engineer2 start sequence — five dependent writes with best-effort compensation (`engineer2/session.go:154-230`).
- Admin handlers return 500 after a successful mutation if the audit insert fails (`handlers_proposals.go:292-329`, `handlers_experiments.go:258-284`, `operator_control.go:321-353`), so retries re-run non-idempotent mutations.

### 2.4 Auth / audit integrity
The admin-token middleware now threads the authenticated operator name onto the request context (`httpserver/router.go:52`), but handlers ignore it:

- Token issuance / revoke use it correctly (`handlers_admin_tokens.go:55,89`).
- Every other admin write either hard-codes `"human"` or trusts request-body `ApprovedBy` / `ResolvedBy` / `UpdatedBy` (handlers_experiments, handlers_proposals, handlers_council, handlers_strategic, operator_control).
- Token issuance and revocation themselves are **not** recorded in `audit_events` — the highest-value admin action skips the persistent audit trail.
- `X-Operator-Token` is missing from CORS `AllowedHeaders`, so any real cross-origin preflight for an admin write fails.
- `VITE_OPERATOR_TOKEN` is baked into the Vite bundle at build time — per-operator tokens exist in the DB and UI, but every browser still sends the shared env token on `/admin/*`, so the audit record attributes actions to `env`.
- WebSocket at `/api/v1/ws` enforces origin only; no admin-token gate (`internal/api/live.go:15-45`).
- `GET /admin/metrics`, `/admin/live-stats`, `/artifacts/{id}/content` are unauthenticated by design but leak queue depth, cost sums, subscriber maps, and artifact bodies.

### 2.5 Lifecycle fragility
- `engineer2/dispatcher.go:327,342` — `runSupervisedSession` creates a detached `runCtx` from `context.Background()`; SIGTERM leaves in-flight sessions running until the 15 s `killSession` timer, workflow_run rows orphan.
- `engineer2/dispatcher.go:316,332` — `reserveExperiment` plants a `{cancel: func(){}}` stub that a concurrent `Dispatcher.Stop()` / `HandlePostRun()` reads before the real cancel is swapped in.
- Modal client state is in-memory only (`internal/providers/modal.go:294-317`); AutoLab restart causes every live sandbox to be marked `provider_run_expired` + `retryable=true`.
- `engineer.Cancel/Pause/Rerun` are not engineer2-aware — admin cancel on an engineer2 experiment is effectively a no-op (`engineer/service.go:438-490`).
- Workspaces under `.data/workspaces/{experiment-id}/{run-id}/` have no TTL, LRU, or terminal-status cleanup.
- Retry loops in council/strategic (`council/service.go:502-548`, `strategic/service.go:1096`) persist `retry_count` but no handler reads it — a deterministically failing provider loops forever.

### 2.6 Resource leak risks
- `cache.SingleValue` leaks waiters on loader panic — `inflight` never nil'd, waiters block forever on `<-wait` (`internal/cache/ttl.go:33-70`).
- In-memory `jobs.manager.jobs` map is append-only for the no-store code path (`internal/jobs/manager.go:96-113, 468-500`).
- `copyDir` keeps an FD per walked file via `defer` inside the walker (`internal/engineer/workspace.go:287-305`) and never checks `ctx.Err()`.
- `llm_runs.request_payload`/`response_payload` store full attachments + 8-16 KB prompt excerpts with no cap, no TOAST policy, no age budget (`internal/llmtrace/trace.go:28-59`; schema `migrations/000001_initial.up.sql:137-139`).

---

## 3. Findings by severity

### 3.1 Critical
| # | Area | Finding | Location |
|---|---|---|---|
| C1 | CI | `gofmt` dirty blocks every PR | `internal/scout/service.go:669-699` |
| C2 | Audit | Admin writes accept caller-supplied `ActorRef`; `OperatorNameFromContext` ignored outside token endpoints | `handlers_experiments.go:270-278`, `handlers_proposals.go:287-289`, `handlers_council.go:158-171`, `operator_control.go:337-349` |
| C3 | Lifecycle | engineer2 dispatcher detaches `runCtx` from caller ctx | `engineer2/dispatcher.go:327,342` |
| C4 | Lifecycle | engineer2 `reserveExperiment` races with `Stop`/`HandlePostRun` via stub cancel | `engineer2/dispatcher.go:316,332` |
| C5 | Metrics honesty | Modal/local compute cost is `budget/{2,5}` placeholder; dashboards show fake money | `providers/modal.go:609-618`, `providers/local_python.go:361-370` |
| C6 | Memory | `embedText` is FNV hash, not semantic embedding | `memory/service.go:190-227` |
| C7 | Resource | `cache.SingleValue` leaks waiters on loader panic | `cache/ttl.go:33-70` |
| C8 | Storage | `llm_runs` stores unbounded raw payloads; no cap/redaction/retention | `llmtrace/trace.go:28-59` |
| C9 | Retries | Council/strategic retry loops have no cap | `council/service.go:502-548`, `strategic/service.go:1096` |

### 3.2 High
| # | Area | Finding | Location |
|---|---|---|---|
| H1 | Confidence | Scout + reviewer skip `confidence.Normalize` at emit | `scout/service.go:619-628`, `reviewer/service.go:548-556` |
| H2 | Auth | WebSocket at `/api/v1/ws` has no admin-token gate | `api/live.go:15-45` |
| H3 | Auth | `VITE_OPERATOR_TOKEN` baked into prod bundle; per-operator UI is cosmetic | `web/src/lib/api-client.ts:3-8, 76-85` |
| H4 | Provider resilience | No 429/5xx retry or jitter on any analysis provider; Anthropic/Gemini/DeepSeek/Kimi have no retry at all | `providers/{openai,anthropic,gemini}_analysis.go` |
| H5 | Provider | Anthropic schema sanitizer strips `minimum`/`maximum` | `providers/anthropic_analysis.go:539-561` |
| H6 | Provider | Modal client in-memory only; restart → mass `provider_run_expired` | `providers/modal.go:294-317` |
| H7 | Audit | Token issuance / revocation never written to `audit_events` | `handlers_admin_tokens.go:32-95` |
| H8 | Pipeline tx | Scout / reviewer / council / chronicler multi-write without a tx | see §2.3 |
| H9 | Engineer admin | `Cancel/Pause/Rerun` not engineer2-aware; empty `ProviderRunID` surfaces 400 | `engineer/service.go:438-490` |
| H10 | Frontend bug | Proposal `Approve` / `Reject` / `Request Revision` buttons have no `onClick` | `web/src/routes/proposals/index.tsx:365-374` |
| H11 | Frontend perf | Jobs summary pulls up to 4 000 rows client-side every load | `web/src/routes/jobs/index.tsx:77-123` |
| H12 | Error UX | `formatApiError` maps ~9 of 30+ backend codes; others surface raw code | `web/src/lib/format.ts:84-108` |
| H13 | Correctness | `mergeIntField`/`mergeInt64Field` treat `0` as "unset", can't persist a real 0 | `operator_control.go:537-555` |

### 3.3 Medium (selected — full list in sub-audits)
- CORS `AllowedHeaders` missing `X-Operator-Token` (`httpserver/router.go:94`).
- No `MaxBytesReader` on any POST body; `RecordClientError` echoes bodies into `slog.Error` after redaction — log-storage DoS surface (`handlers_admin.go:33-63`).
- No `WriteTimeout`/`IdleTimeout` on `http.Server`; only `ReadHeaderTimeout: 5s` (`app/app.go:670-679`).
- No rate limiting anywhere (admin, `/client-errors`, `/ws`).
- Most list routes bypass zod validation and call `fetchApi<T>()` with hand-coded generics (dashboard, council, entities, experiments, llm, manifests, memory, research, taste, threads, discovery).
- Router has no `notFoundRoute`; typo URLs render blank (`web/src/router.tsx:231`).
- Admin Tokens route is unlinked in the nav bar (`nav-bar.tsx:21-52`).
- ErrorBoundary reset calls `queryClient.invalidateQueries()` with no key (`error-boundary.tsx:57`).
- `handlers_admin.go:46` and `handlers_admin_tokens.go:39` omit `DisallowUnknownFields` (inconsistent with the rest of the API).
- Mutation handlers return 500 when only the audit insert fails — downgrade to best-effort (§2.3).
- Strategic `rebalanceThreadAllocations` double-writes the thread session (`strategic/service.go:329-340,493-506`).
- Scout runs one unbounded goroutine per candidate with no semaphore (`scout/service.go:180-205`).
- `llm_runs` lacks `(model_provider, created_at DESC)` index for metrics 24h windows.
- `memory_chunks` lacks `UNIQUE (source_document_id, chunk_index)`.
- Migrations 000029+ use plain `CREATE TABLE/INDEX/TRIGGER` without `IF NOT EXISTS` (re-run fragility on partial failure).
- `OPERATOR_ADMIN_TOKEN` doc wording contradicts behavior — CLAUDE.md says "required for middleware to activate" but middleware stays open when unset.
- CLAUDE.md claims migrations "000001-000029" — tree is at 000038.

### 3.4 Nits
- `strings.Title` (Go 1.18-deprecated) in `scout/service.go:941`; project is on 1.25.5.
- Local `maxInt` helpers duplicate the 1.21 builtin (`engineer/service.go:1067`, several others).
- `broker.go` `SetDropHandler` callback runs under `b.mu.Lock()` — anything touching `broker.Stats()` from inside deadlocks.
- OpenAI compat chat emits `call.Status = "completed"` which is only accidentally normalized to `succeeded` by `llmtrace.defaultStatus` — DB CHECK allows only `succeeded/failed/timed_out` (`openai_compat_chat.go:66`).
- `redactSecrets` regex set doesn't cover `ghp_`/`github_pat_`/`sk-ant-`/`sk-proj-` prefixes (`handlers_admin.go:84-93`).
- `ingest.go:290-293` truncates at 16 KiB on byte boundaries, risks corrupt UTF-8.

### 3.5 Strengths observed
- Uniform error envelope via `writeError` with legacy `error` field preserved.
- `DisallowUnknownFields` on nearly every POST (two outliers noted above).
- WebSocket upgrade enforces origin + read deadline + size limit; `writeMu` prevents frame interleave.
- `shouldRequeueOnShutdown` + `RequeueRunningWorkflowRuns` give a clean at-least-once semantics for persisted jobs.
- Live broker drops are counted globally and per-subscriber; `SetDropHandler` is a pluggable observability hook.
- Control-plane overview cache invalidates on broker events (sub-second UI freshness).
- `classifyExperimentFailure` is well-tested and centralized (`engineer/service.go:1624-1663`).
- `confidence.Normalize` consolidates a historically-scattered quirk — clean primitive even if coverage is incomplete.
- All migrations have matching `.down.sql`.
- `storage.LocalStore.resolveURI` refuses symlink escape and non-file URIs.
- Robust hand-rolled migration tool: checksums, advisory locks, baselining, audit mode.
- Admin-token issuance returns the raw token exactly once; only `sha256(raw)` + 8-char prefix is stored.
- `LiveUpdatesProvider` on the frontend is solid: backoff + jitter, visibility defer, online/offline handling, per-registration throttling, batched invalidation.
- Config loader is strict (typed parse errors, min ≤ max pool bounds, trimmed secrets).
- `.env.example` is 179 lines and exhaustively commented.

---

## 4. Recommended fix order (next 1-2 engineering days)

1. `gofmt -w internal/scout/service.go` to unblock PRs.
2. Replace caller-supplied `ActorRef` with `OperatorNameFromContext` across every admin write; add audit rows for token issuance/revocation.
3. Reparent engineer2 `runSupervisedSession` ctx from the dispatcher's lifetime ctx; fix the `reserveExperiment` stub race.
4. Cap `llm_runs.{request,response}_payload` size (e.g., 32 KiB) and add a TTL job.
5. Cap council/strategic retries via a `max_retries` gate reading the existing `retry_count` metadata.
6. Add `MaxBytesReader` + `WriteTimeout`/`IdleTimeout` to the HTTP server; add `X-Operator-Token` to CORS `AllowedHeaders`.
7. Downgrade "audit failed after mutation" from 500 to best-effort log.
8. Wire `confidence.Normalize` at the scout and reviewer emit boundaries.
9. Wire the `Approve` / `Reject` / `Request Revision` button handlers on the proposals page; enrich `formatApiError` to cover the remaining ~20 backend codes.
10. Add `-race` to the `go test` CI step; align `make ci` with the real GitHub Actions gate (`go build`, `tsc -b`, `go mod tidy` drift check).

---

## 5. Proposed major improvement — **Real Semantic Memory + Pluggable Embedder**

### Why this one
Of the honest-metrics debts, this is the only one that currently *blocks downstream capability* rather than just misreporting it. CLAUDE.md promises "semantic search via pgvector embeddings (1536-dim)" as the memory substrate that scout/architect lean on. In reality:

- `memory.embedText` is a hash projection; cosine search returns lexical overlap, not semantic similarity.
- There is already an `Embedder` interface shape in the repo, but it is unused — the service calls `embedText` directly.
- Downstream consumers (scout dedupe, architect novelty guard, manifest "similar work" panels) build on that broken substrate, so none of them can be meaningfully evaluated until the embedder is real.
- The infra cost to fix is low: pgvector + ivfflat index + 1536-dim column already exist and are already migrated; the schema is right, only the producer is wrong.

### Shape of the work (one sprint, three slices)

**Slice 1 — Embedder interface + provider implementations (2-3 days).**
- Define `internal/memory/embedder.go`:
  ```go
  type Embedder interface {
      Embed(ctx context.Context, inputs []string) ([][]float32, error)
      Dimensions() int
      Name() string
  }
  ```
- Implementations:
  - `openai`: `text-embedding-3-small` (1536-dim, matches current column).
  - `anthropic`: via Voyage AI (`voyage-3`) once/if Anthropic surfaces a first-party embedder.
  - `mock`: deterministic hash (the current implementation, relabeled honestly).
  - `local`: optional sentence-transformers subprocess for air-gapped setups.
- Routed via `DEFAULT_EMBEDDING_PROVIDER` env var with `mock` as default so tests stay offline.

**Slice 2 — Wire the service (1-2 days).**
- `memory.Service` constructor gains an `Embedder` dependency; `embedText` becomes a fallback in the `mock` embedder only.
- Add `embedding_provider` and `embedding_model` columns on `memory_chunks` + `source_documents` so re-embedding can be gated (new migration 000039).
- Add a `recompute_embeddings` background job that walks rows whose provider != current and re-embeds; surface a `/admin/memory/reindex` admin endpoint.
- Add dimension-mismatch check at startup: if the configured embedder's `Dimensions()` != the migrated column width, refuse to start with a clear error message.

**Slice 3 — Consumer uplift + evals (1-2 days).**
- Scout dedupe: use cosine similarity > 0.85 against recent `source_documents` as a dedupe candidate (currently dedupes on URL/DOI only, so title paraphrases slip through).
- Architect novelty guard: when drafting a proposal thread, include top-5 cosine neighbours as "prior art" context to the LLM; log the neighbour IDs on `proposals.evidence` for review-time inspection.
- Manifest: add a "Semantically Similar" section to the paper detail route that queries pgvector for the top-10 neighbours.
- Eval harness: seed a labeled set of 20-30 near-duplicate papers (different titles, same contribution) and assert the real embedder's recall ≥ 0.8; keep `mock` on a separate failing track to prove the test differentiates.

### Expected impact
- **Scout dedupe quality** — current URL-only dedupe misses arXiv→OpenAlex→HuggingFace cross-posts and re-submissions; real embedding catches them.
- **Architect novelty** — the architect currently proposes experiments without checking whether a semantically identical proposal landed last month; neighbour context in the prompt fixes that.
- **Manifest discoverability** — the "Research Memory" screen in the operator UI becomes useful instead of ornamental.
- **Downstream unlocks** — a working embedder is the prerequisite for the planned Scout Mesh (cross-item graph), strategic council thematic clustering, and chronicler "related reports" section — none of which are credible on a hash projection.

### Cost envelope
At `text-embedding-3-small` list price (~$0.02 / 1 M tokens) and ~500 tokens / paper, re-embedding the full current corpus (~5-10 k papers) runs ~$0.10 total; ongoing cost at the current ingest rate is well under $5 / month. This is a materially cheaper spend than any analysis provider call the pipeline already makes.

### Alternate candidate considered
A full **real cost-accounting rollup** (Modal billing API + LLM `cost_cents` column + per-provider rate card) is the next-highest-value improvement, but it is strictly surfacing *existing* truth rather than unlocking new behavior. Suggest sequencing it immediately after Memory lands.

---

## 6. Appendix — Agents that produced this report

Five parallel sub-audits were run; each returned a focused report that was synthesized here.

- `agent-backend-api-security` — HTTP layer, auth, CORS, admin-token middleware.
- `agent-domain-services` — scout, architect, reviewer, council, strategic, engineer, engineer2, chronicler, critic, automation, research.
- `agent-infra-data` — providers (analysis + compute), cache, jobs, live broker, llmtrace, memory, postgres, migrations, confidence.
- `agent-frontend` — web/ routes, hooks, live updates, error boundaries, zod validation.
- `agent-testing-ci` — Makefile, GitHub Actions, go.mod drift, coverage breadth, secrets scan.

Hard data: `go vet ./...` clean; `gofmt -l` reports 1 dirty file; 92 Go tests + 27 Vitest files + 1 Playwright spec.
