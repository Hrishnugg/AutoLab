# AutoLab Daily Audit — 2026-11-11

Branch audited: `main` at `a1afd1e` (also present on `claude/happy-franklin-azygrq`).
Audit mode: four parallel subagents (backend services, HTTP/API edge, frontend, ops/docs) + CI gate reruns.
Scope: full repo, non-destructive — reads only. No code was changed during audit; this report records what was found.

## Executive Summary

Health is **green on mechanics, yellow on invariants**. Every gate the repo defines for itself is passing — `make lint`, the full `go test ./...` suite (37 packages), and the web vitest run (27 files, 91 tests) — and the migration tree is clean end-to-end with matching up/down pairs through `000038_git_artifact_kinds`. What the audit surfaces are **invariant drifts** that the test suites do not cover: a confidence-normalization bypass on the strategic-council write path, three operator-facing P1s where a documented feature is absent in the actual code (proposal review buttons, MCP opaque-token verification, operator attribution on audit events), and a widening gap between `CLAUDE.md` and the real schema (the narrative stops at migration 000029 while the tree is at 000038).

| Dimension | Verdict | Highlight |
|-----------|---------|-----------|
| Build / Lint | Pass | `go vet` + `gofmt` clean. |
| Tests | Pass | Go 37/37 packages, Web 91/91 tests. |
| Domain services | Yellow | P1 confidence bypass + P1 provider-sentinel gap. |
| HTTP/API edge | Yellow | P1 MCP opaque not verified + P1 CORS header gap. |
| Frontend | Yellow | P1 dead approve/reject buttons on proposal review. |
| Ops / docs | Yellow | CLAUDE.md drifted ~9 migrations behind reality. |

Four P1s were verified by hand before being written up; see §Verification Notes.

## Severity Legend
- `P1`: data integrity, security, or load-bearing operator action broken
- `P2`: operator-facing defect, meaningful risk or drift
- `P3`: minor defect, UX, or doc drift
- `P4`: nit / observation

---

## P1 — Verified (4)

1. **Strategic council confidence written raw to DB** — `internal/strategic/service.go:614`. `UpsertStrategicCouncilVote` stores `vote.Confidence` verbatim; only the round-aggregate on line 761 runs through `confidencepkg.Normalize`. Any provider that emits a 0..100 confidence lands as 100× inflated in `strategic_council_votes.confidence`, which the dashboard and downstream decision math both read as 0..1. CLAUDE.md explicitly promises Normalize "at council/strategic emit boundaries".
2. **`local_python` provider does not surface `ErrProviderRunNotFound`** — `internal/providers/local_python.go:160`. Returns `fmt.Errorf("local python run %q not found", ...)` instead of wrapping the sentinel the way `modal.go:322` does. The engineer sync loop keys its `failure_class=provider_run_expired / retryable=true` recovery off that sentinel (CLAUDE.md "Provider Pattern"), so when `DEFAULT_COMPUTE_PROVIDER=local_python` sync 500s instead of marking the run cleanly rerunable. (Same gap exists on `MockProvider.GetRun`, lower stakes.)
3. **MCP engineer-session bearer: opaque segment required but never verified** — `internal/mcpserver/session.go:44-55`, `session_helpers.go:17-34`. The bearer is parsed as `session:<id>:<opaque>`; `<opaque>` must be non-empty but is never compared against anything stored. Knowledge of the engineer-session UUID is sufficient to call `declare_ready_for_review`, `declare_blocked`, `request_architect_revision`, etc. MCP is mounted at `/api/v1/mcp/engineer`, outside the admin-token gate — this bearer is the only line of defense.
4. **Proposal review page: Approve / Reject / Request Revision have no `onClick`** — `web/src/routes/proposals/index.tsx:365-374`. All three buttons are visual-only. The primary review gate between Architect and Engineer is non-functional from the UI; operators can inspect proposals but cannot act on them. (No `window.confirm` anywhere in `web/src/routes/`, so these are not deferred-to-modal either.)

## P2 — High (10)

Backend / services
- **Automation `DiscoveryLoop.Run` has no `recover()`** — `internal/automation/discovery.go:104-142`. Any panic in arxiv/scout/architect/etc. crashes the process; the main background worker is unprotected.
- **Discovery ticker not reset after long stage** — `internal/automation/discovery.go:156-275`. A slow LLM call back-fills the tick queue; no backpressure or per-stage isolation.
- **`runSupervisedSession` detaches caller ctx** — `internal/engineer2/dispatcher.go:326-343`. Uses `context.WithCancel(context.Background())` and explicitly drops `ctx`; shutdown or caller-level cancel never reaches the supervised session.
- **In-memory job path missing panic recovery** — `internal/jobs/manager.go:96-113`. `executeMemory` runs with `context.Background()` and no `recover`, unlike `executePersisted`; a panicking taste search can take the server down.
- **`copyDir` fd leak** — `internal/engineer/workspace.go:287-306`. `defer sourceFile.Close()` inside a `WalkDir` callback accumulates fds until the walk returns.
- **`LocalPythonProvider.LaunchRun` leaks timeout cancel on success** — `internal/providers/local_python.go:102-115`. Deferred `cancel()` only fires on the error path.
- **Scout evaluator unbounded fanout** — `internal/scout/service.go:180-202`. One goroutine per candidate with no semaphore; a panic in a single goroutine takes the process down.

API edge
- **CORS `AllowedHeaders` missing `X-Operator-Token`** — `internal/httpserver/router.go:93-97`. Every admin write preflight will be rejected on a cross-origin deploy. Masked today only because the Vite dev proxy makes requests same-origin.
- **Admin token gate installs iff `OPERATOR_ADMIN_TOKEN != ""`** — `internal/httpserver/router.go:194-197`. If unset, all `/admin/*` writes are open with no warning log; `README.md` claims fail-closed.
- **`recordAuditEvent` sites hardcode `ActorRef: "human"`** — 9 handlers across `internal/api/*.go`. The entire per-operator-token plumbing resolves a real name onto ctx via `WithOperatorName`, but no handler calls `OperatorNameFromContext`. The audit chain cannot distinguish operators despite the UI promising it does.
- **`PutThreadAllocationOverride` trusts body-supplied `CreatedBy`/`UpdatedBy`** — `internal/api/operator_control.go:329-339`. Attribution is forgeable.
- **`LiveWebSocket` returns raw `http.Error`** — `internal/api/live.go:23,27`. Bypasses the `writeError` envelope; `formatApiError` cannot parse.
- **Overview-cache invalidation topic set incomplete** — `internal/api/handlers_admin.go:99-108`. Missing `threads`, `allocations`, `audit`, `taste`, `llm`, `memory`, `prompt-versions`, `artifacts`; up to 15 s staleness on the dashboard after an operator write.
- **Stringly-typed error classification** — `internal/api/operator_control.go:159,223-228,490` and peers use `strings.Contains(err.Error(), ...)` to pick HTTP status; typed sentinels exist.

Frontend
- **Admin-token revoke is one-click, no confirm, no toast** — `web/src/routes/admin-tokens/index.tsx:202-212`. Misclick instantly kills an operator's access.
- **Experiment Cancel/Pause/Rerun also one-click** — `web/src/routes/experiments/$experimentId.tsx:329-355`. Destructive actions on live pipeline rows with no confirmation.
- **Experiment detail "Sync" button posts a global sync** — `web/src/routes/experiments/$experimentId.tsx:356-363`. Labelled per-experiment, body is `{ limit: 10 }` to `/admin/engineer/sync` — label/intent mismatch.
- **Unbounded client-side aggregation on `/jobs`** — `web/src/routes/jobs/index.tsx:103-123`. Loops up to 20 × 200 = 4,000 rows per mount + 60 s refresh. Same pattern on `/artifacts` (10 × 200).
- **List routes paginated at `limit:50` with no pagination control** — `/experiments`, `/research`, `/council` allocations; headline count is misleading above 50.
- **`/entities` tab preloads all four streams + subscribes to all four topics** — doubles traffic from an adjacent tab.

Ops / docs
- **`CLAUDE.md:68` says migrations `currently 000001–000029`** — head is `000038`. AGENTS.md already corrected. CLAUDE.md's "Key tables" line omits every operator-visible table added after 000030: `operator_tokens`, `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `experiments.workspace_path`, `experiment_runs.git_sha/iteration`, `proposals.success_criteria_json`, `git_artifact_kinds`.
- **`CLAUDE.md:59` service list omits `engineer2/` and `critic/`** — AGENTS.md:62 is correct.

## P3 — Medium (14)

Backend / services
- Engineer2 session.go partial-success leaves on-disk workspace behind; CLAUDE.md promises materialization is bounded.
- Multiple `_ = store.CompleteWorkflowRun(context.Background(), ...)` silently swallow persistence errors (engineer2 supervisor, session termination paths).
- `memory.embedText` is a 1536-dim FNV hash bucket count, not a real embedding; CLAUDE.md advertises "semantic search via pgvector embeddings". See §Major Feature Recommendation.
- `reviewer.estimateRiskScore` bypasses Normalize on LLM-emitted confidence.
- `discovery.manifestRebuild` injected but never invoked in `runCycle`; dead dependency.

API edge
- `OperatorAdminToken` empty value is silent in config/startup logs.
- `llmtrace.Persist` archives request/response payloads verbatim; the `handlers_admin.go` redaction regex isn't shared here.
- `cache/ttl.go` returns stale value paired with error on load failure; only call site treats err as fatal today.
- `live/broker.go:188-202` holds write lock across every subscriber send; `onDrop` runs under the broker's write lock.
- Allow-origin logic duplicated between CORS middleware and WS upgrader.

Frontend
- `useEngineerSessionsList` polls every 5 s unconditionally — `web/src/lib/use-engineer-session.ts:36`.
- Dead-search input on `/research` (`routes/research/index.tsx:120-128`): styled search box, no `<input>`.
- Multiple high-traffic routes still use raw TS `interface` at the fetch boundary, not `fetchApiParsed`: `discovery`, `dashboard`, `llm`, `jobs`. Same drift class that produced the earlier `/proposals` schema bug.
- `manifest.payload` is hand-parsed with `as unknown` + `asRecord`/`readString` on three routes; `schemas/manifests.ts` could cover it.

Ops / docs
- `.claude/launch.json` referenced by CLAUDE.md:30 and README.md:23 — directory doesn't exist. AGENTS.md:33 mirrors the bug for `.Codex/launch.json`.
- `operator-qa-report-2026-04-17.md:10` baseline link is dead (file moved to `docs/archive/`).
- `scripts/seed.sql` TRUNCATE list omits `critic_reviews`, `engineer_sessions`, `engineer_iterations`, `engineer_tool_calls`, `thread_programs`, `council_votes`, `council_escalations`; stale rows survive reseed.
- `scripts/seed.sql` does not populate `experiments.workspace_path`/`workspace_git_root` or `experiment_runs.git_sha`/`iteration`; engineer2 operator views lose seeded signal.
- `.env.example:154` writes `AUTOLAB_RESEARCH_ROOT=$HOME/research/autolab` as a literal; dotenv loaders in `scripts/migrate.sh` and `scripts/dev-backend.sh` don't expand `$HOME`.
- `.env.example:65-72` has both `MOONSHOT_*` and `KIMI_*` key sets with overlapping semantics.
- `scripts/setup-dev.sh:62` emits a dev token `dev-operator-token-$(openssl rand -hex 12)`; CLAUDE.md documents the `op_` + 24-hex format.

## P4 — Observations (5)

- CI action pins drift: `.github/workflows/e2e.yml` uses `actions/checkout@v5`/`setup-go@v6`/`setup-node@v5`; `test.yml` uses `@v4`/`@v5`/`@v4`.
- `handlers.go:200` `writeJSON` fallback calls `http.Error` after `WriteHeader` has run (unreachable).
- `router.go:238-247` MCP default mount path duplicated in `config.go:541`.
- `llm/index.tsx:120-127` `stats` useMemo lists `promptVersions` in deps but never reads it.
- `web/src/router.tsx:24-28,207-222`: `ProposalReviewPage` only mounted at `/proposals/$proposalId`; `/proposals` list route not registered — any operator typing `/proposals` gets a 404.

## Verification Notes

The four P1 findings were manually confirmed before inclusion:

- Strategic: read `internal/strategic/service.go` lines 600-625 and 755-770 — raw `vote.Confidence` passed to `UpsertStrategicCouncilVote`; `Normalize` only on aggregate.
- Local Python: read `internal/providers/local_python.go:157-162` and `grep -n ErrProviderRunNotFound internal/providers/*.go` — sentinel exists in `compute.go`, wrapped only in `modal.go:322`.
- MCP opaque: read `internal/mcpserver/session.go:30-55` + `session_helpers.go` — only `sc.SessionID` is looked up; `parts[2]` ("opaque") is validated as non-empty but never checked against persisted state.
- Proposal buttons: read `web/src/routes/proposals/index.tsx:360-390` — three `<button>` elements, no `onClick`.

The operator-attribution P2 was likewise confirmed: `grep -rn 'ActorRef:\s*"' internal/api/` returned 9 hardcoded `"human"` call sites.

## CI Gate Rerun

```
make lint    → PASS  (go vet + gofmt clean)
go test ./... → PASS  (37/37 packages)
web vitest   → PASS  (27 files, 91 tests, 13.08s)
```

---

# Major Feature Recommendation — Pluggable Embedding Provider for Memory

**Problem.** `internal/memory/service.go:192-227` implements `embedText` as a 1536-dim FNV hash bucket count, not an actual embedding. CLAUDE.md advertises "semantic search via pgvector embeddings (1536-dim)" and the `memory_chunks` table carries a 1536-dim vector column precisely to enable semantic recall — but the vectors stored today are lexical, so `/memory` search behaves as a slightly-garbled keyword match. Every downstream feature that nominally rides on semantic memory (Scout de-duplication against prior findings, Architect reuse of prior experiment designs, Chronicler citation of related reports) is quietly operating on token-overlap.

**Proposal — `providers.EmbeddingProvider`.** Mirror the existing Analysis/Compute provider pattern that CLAUDE.md already documents:

```go
// internal/providers/embedding.go
type EmbeddingProvider interface {
    Name() string
    Embed(ctx context.Context, texts []string) ([][]float32, error)
    Dimension() int
}
```

Implementations:
- `openai_embedding` — `text-embedding-3-small` (1536-dim, matches the existing column).
- `voyage_embedding` — alternative provider for cost arbitrage.
- `mock_embedding` — deterministic hash fallback for tests and air-gapped dev (effectively the current path, but behind the interface).

Wiring:
- New env var `DEFAULT_EMBEDDING_PROVIDER` (default `mock` to preserve current behavior), plus `OPENAI_EMBEDDING_MODEL` already structurally parallel to `OPENAI_ANALYSIS_MODEL`.
- `internal/app` wires the chosen provider into `memory.NewService(...)`.
- New migration `000039_memory_embedding_metadata.up.sql` adds `embedding_provider text`, `embedding_model text`, `embedded_at timestamptz` to `memory_chunks` so we can detect model/provider drift and re-embed selectively.
- Backfill job in `internal/jobs/` that walks existing chunks and re-embeds under the configured provider, surfaced in `/jobs` as `workflow_kind=memory_reembed`.
- Operator UI: on `/memory`, surface the embedding provider + model in the search footer, same pattern as `/llm` surfaces analysis provider.

**Why this is the right size.** It is a true feature (new capability, new operator-visible behavior, new config knob) but scoped — the storage column, the service signature, and the operator screen already exist. It also closes the single widest gap between the `CLAUDE.md` narrative and runtime reality that this audit found. Rough effort estimate: ~2-3 days for the provider interface, two concrete implementations, migration, and backfill job; the operator UI surface is <1 day on top.

**Dependency.** Minimal: `providers.EmbeddingProvider` is independent of the P1 fixes above. However, folding the Normalize-at-boundary fix and the operator-attribution ActorRef fix into the same milestone is cheap and keeps the invariants-vs-narrative drift from accumulating further.

---

_Generated by scheduled daily audit routine — four parallel audit subagents covering backend services, HTTP/API, frontend, and ops/docs._
