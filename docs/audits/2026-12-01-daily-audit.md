# Daily Repo Audit — 2026-12-01

Run by an automated routine (6 parallel reviewer agents, one per repo slice).
Scope: entire repo at commit `a1afd1e` on branch `claude/happy-franklin-s4qh5h`;
246 Go source files and 114 TS/TSX files; migrations tip 000038; Engineer v2
subsystem landed, Fisher 1936 live reproduction harness operational, token UI
shipping.

Overall health: **warning**. The codebase is organized and the pipeline runs,
but this audit turned up two **critical** findings (MCP bearer auth,
cache-invalidation race), a cluster of **high-severity** bugs around admin
auth hygiene, pipeline retry economics, and operator-attribution audit trails,
plus a frontend performance regression on the Jobs page that any reasonably
active lab will notice immediately. None are new in the last 24 hours; most
have been latent since Engineer v2 slices landed. Details and remediations
below.

---

## 1. Top findings — ranked by impact

### Critical

1. **MCP bearer token is not validated (security).** The engineer-session MCP
   server accepts any `Authorization: Bearer session:<any-session-id>:x`
   because the opaque third segment is never checked against a stored hash.
   Anyone who can reach the server's port and learns a session ID (leaks via
   audit events, reports, chronicler artifacts) can call
   `autolab_declare_ready_for_review`, force architect revisions, or drain
   read-only tools for other threads. Compounded by the fact that the
   generated token is committed to the workspace git history
   (`internal/workspace/opencode.go:54-62`), tagged into every `iter-N-ready`
   snapshot, and persisted into `git_log.txt`/`git_format_patch.patch`
   artifacts the operator UI surfaces.
   - Fix: persist `sha256(raw_token)` on the engineer_sessions row, validate
     on every MCP request, bind the MCP mount to 127.0.0.1 in the interim,
     and move the token out of the git root into a sibling secrets file.
   - References: `internal/mcpserver/session.go:38-48`,
     `internal/engineer2/dispatcher.go:610`, `internal/workspace/opencode.go:54-62`,
     `internal/engineer/reviewed_launch.go:391-415`.

2. **`cache.SingleValue.Invalidate()` races lose broker-driven cache busts.**
   `Invalidate()` only zeros `c.fetched`; it does not cancel or flag the
   in-flight loader. When a broker publish fires during a cold overview
   load, the loader's post-invalidation `c.value = v; c.fetched = time.Now()`
   overwrites the invalidation, and the dashboard serves stale data for the
   full 15 s TTL — which is exactly the guarantee CLAUDE.md promises the
   broker hook prevents.
   - Fix: track a monotonically incrementing epoch; the loader captures it at
     start and only commits if the current epoch still matches. Invalidate
     bumps the epoch.
   - Reference: `internal/cache/ttl.go:33-79`.

### High

3. **Admin audit events hardcode `actor_ref="human"` across every mutating
   endpoint except token issuance.** The middleware threads the resolved
   per-operator name onto the request context, but handlers at
   `operator_control.go`, `handlers_experiments.go`, `handlers_council.go`,
   `handlers_strategic.go`, `handlers_discovery.go`, and
   `handlers_proposals.go` ignore it. Entire per-operator-token UI feature
   is effectively invisible in `audit_events` — "who approved this?" always
   answers "human".
   - Fix: `firstNonEmpty(OperatorNameFromContext(ctx), request.X, "human")`
     everywhere, mirroring `IssueAdminToken`/`RevokeAdminToken`.

4. **CORS `AllowedHeaders` omits `X-Operator-Token`.** Any non-same-origin
   deployment of the operator UI preflight-fails all admin writes with no
   clear error. Dev works only because Vite proxies `/api` through
   same-origin on :5173.
   - Fix: add `"X-Operator-Token"` to
     `internal/httpserver/router.go:94` AllowedHeaders.

5. **Admin routes fail open when `OPERATOR_ADMIN_TOKEN` is unset.** The
   middleware is only installed if the env var is set
   (`router.go:194-197`). Forget to set it in staging/prod → every
   `/admin/*` write is world-callable. Comment calls it "legacy backward
   compat"; it is a prod footgun.
   - Fix: require a non-empty admin token to boot the server in non-dev, or
     install the middleware unconditionally when any research store is
     wired.

6. **Discovery automation loop is fail-fast across all stages.** `runCycle`
   (`internal/automation/discovery.go:149-304`) `return`s on any stage
   error. A transient arxiv 503, OpenAlex timeout, or flaky council provider
   blocks every downstream stage — including `engineerSync.Sync`,
   `chronicler`, and `memory` embedding — which are cleanup/sync stages
   that must run regardless of upstream health. Result: experiments stall
   in `running`, reports never generate, and retrying only re-fails the
   same upstream.
   - Fix: run stages independently, capture errors per-stage, aggregate at
     the end. Never gate engineer-sync/chronicler/memory on upstream
     success.

7. **Council and strategic retry rewind every candidate back to round 1,
   re-paying for successful LLM calls.** `processCandidate`
   (`internal/council/service.go:266-283`) unconditionally resets
   `CurrentRound=1` on every pickup and re-invokes `collectVotes(…, 1, …)`.
   After a partial failure in round 2, next cycle re-runs round 1 for every
   seat; `UpsertCouncilVote` overwrites, so the old cost is lost. Same
   pattern in `internal/strategic/service.go:1096`.
   - Fix: on entry read the existing escalation's `CurrentRound`; skip
     round-1 if its votes are complete.

8. **Memory "semantic" embedding is an FNV hash sketch.**
   `internal/memory/service.go:190-227` tokenizes with
   `[a-zA-Z0-9_]+`, FNV-hashes each token, scatters ±1 into a 1536-dim
   vector keyed by `hash % 1536`. No analysis-provider embed call.
   Downstream `manifests.AssembleContext` seeds working context with this
   search, so every LLM-backed service (architect, reviewer, both
   councils) reads mis-targeted retrieval tails. This is the single biggest
   quality-of-reasoning gap in the pipeline.
   - Fix: wire a real embedder behind `AnalysisProvider`
     (`ProviderEmbedding(ctx, texts)`), persist the model id in
     `memory_chunks.metadata`, fall back to FNV only when provider is
     `mock`.

9. **`Dispatcher.Stop` can hang forever on a placeholder reservation.**
   `reserveExperiment` inserts a placeholder `dispatchedSession` with a
   no-op cancel and an un-closed `done` channel; if SIGTERM arrives
   between reservation and the goroutine starting, `Stop` blocks on a
   channel that is never closed. Shutdown deadlocks indefinitely.
   - Fix: don't register in `inFlight` until the supervised goroutine is
     live, or have `releaseExperiment` close the entry's `done` channel.
     Also bound `Stop`'s wait with a context and pass a real shutdown
     context from `app.go` (currently `context.Background()` at
     `app.go:1349-1352`).

10. **Jobs page refetches up to 4000 workflow rows on every live event.**
    `fetchJobSummary` (`web/src/routes/jobs/index.tsx:77-123`) walks 20
    pages × 200 jobs via sequential requests to compute 5 counters for a
    hero strip; `useLiveSubscription` invalidates `['jobs']` on every WS
    event; `triggerPipelineAction` wipes the same key. On a reasonably
    active lab this is N₁ × operator-count sequential GETs per minute.
    - Fix: back the hero strip with `GET /api/v1/admin/metrics` (per
      CLAUDE.md it already carries queue depth by workflow_kind), or add
      a dedicated counters endpoint. Never paginate a full table to
      render a card.

11. **Jobs page filters are client-side only on a paginated list —
    filtered views are silently incomplete.** `status` and `workflow_kind`
    aren't passed to `useCursorQuery`. Only page 1 is fetched and
    `matchesWorkflowFilter`/`matchesStatusFilter` prune client-side. An
    operator opening `/jobs?status=failed` sees whatever failed rows
    happen to land in the first 50 and has no signal that more exist.
    - Fix: pass `status` and `workflow_kind` into `apiFilters`.

12. **Approve / Reject / Request Revision buttons on proposal detail are
    dead clicks.** `web/src/routes/proposals/index.tsx:365-375` — three
    primary CTAs with no `onClick`, no `type="button"`. Council voters
    click and nothing happens. Blocks the review flow entirely for any
    operator who uses this surface.
    - Fix: wire mutations, or `disabled` with a "Not implemented yet"
      tooltip until the revision-loop backend ships (see §3 below).

13. **`council_escalations UNIQUE (proposal_id, status)` deadlocks
    re-escalation resolutions.** The composite unique from migration
    000013 persists; `ResolveCouncilEscalationByHuman` does a plain
    `UPDATE SET status='resolved'` which collides with any prior
    resolved row for the same proposal. Proposal stuck.
    - Fix: drop the composite unique; replace with a partial unique index
      on `(proposal_id) WHERE status IN ('pending','under_review',
      'human_gate_required','blocked_configuration')`.

### Medium — abbreviated

14. **OpenCode server runs unauthenticated when `OPENCODE_SERVER_PASSWORD`
    is unset**, trivially exploitable when `OPENCODE_SERVER_HOST=0.0.0.0`
    (`internal/opencode/supervisor.go:40-62`). Refuse to start if password
    empty; auto-generate a per-process password.
15. **WebSocket `CheckOrigin` and CORS predicate are hardcoded to
    localhost.** No production path for a real DNS origin — live updates
    die in any non-localhost deployment. Add `WEB_ALLOWED_ORIGINS` CSV
    config, consult from both predicates (`internal/api/live.go:134-146`,
    `internal/httpserver/router.go:83-97`).
16. **`GetArtifactContent` serves raw bytes with stored `Content-Type` and
    no safety headers.** Risks stored-XSS if HTML/SVG lands in the artifact
    store (`internal/api/operator_control.go:198-239`). Add
    `X-Content-Type-Options: nosniff`, `Content-Disposition: attachment`,
    `Content-Security-Policy: default-src 'none'`, allow-list serveable
    content types.
17. **MCP bearer in opencode.json is committed by `git add -A` on
    scaffold.** See critical finding #1; same root cause.
18. **Reviewer and Architect abort the whole batch on single-candidate
    failure.** Zero `RunResult` returned, the already-processed candidates
    stay in DB but admin endpoint reports `processed=0`. Mirror the
    per-candidate error capture scout already does
    (`scout/service.go:208-213`).
19. **Manifest `NextManifestVersion` → `CreateManifest` is a TOCTOU.**
    Concurrent refreshes race on `MAX(version)+1` and collide on the
    unique version index. Wrap in a single transaction with an
    `pg_advisory_xact_lock`.
20. **Strategic council counts distinct providers by display name, not
    family** (`strategic/service.go:1175-1197`). Council uses
    `providerFamily()`; the two should share the helper.
21. **Dashboard N+1 fetches 5 experiments × 1 detail each + per-thread
    detail, keyed with a `'dashboard'` suffix so results aren't shared
    with the experiment detail page** (`routes/dashboard/index.tsx:74-104`).
    Extend list payload or drop the suffix.
22. **Admin-tokens raw token held in React state can leak to telemetry**
    if a future refactor throws with the token in scope. Redact
    `/op_[0-9a-f]{24}/` in `telemetry.ts` and clear from state on first
    copy (`routes/admin-tokens/index.tsx:36-47`).
23. **`experiments/$experimentId` polling fallback gates on experiment
    status instead of latest run status** (`:99-111`). Operators see
    stale metrics on WS disconnect.
24. **`engineer-sessions` list polls every 5 s regardless of running
    state** — 86k/op/day of waste. Gate on `sessions.some(s =>
    s.status === 'running')` (`lib/use-engineer-session.ts:20-38`).
25. **Operator overview's 27 COUNT subselects lack supporting indexes** on
    `experiment_runs.status`, `manifests.(status, scope)`,
    `discovery_tasks.status`, `council_escalations.status`
    (`internal/research/operator_control.go:915-944`).
26. **`idx_proposals_active_source_unique` partial index omits
    `revision_requested`** from its status filter. Reviewer flips a
    proposal to that state → index drops it → concurrent `CreateProposal
    (SkipActiveLookup=true)` can create a second "active" proposal for
    the same source_research_item
    (`migrations/000017_council_depth.up.sql:9-12`).
27. **`axisVariances` iterates axis scores unnormalized** while
    `DisagreementThreshold` is on a 0..100 scale — any provider emitting
    0..1 axis scores silently disables round-two triggers in strategic
    council (`strategic/service.go:1325-1345`).
28. **`majorityRecommendation` hardcodes `count >= 2`** irrespective of
    council size; makes any 4/5-seat council skip round two on a 40%
    plurality (`internal/council/deliberation.go:286-294`).
29. **Reviewed-run launch runs in the authoring workspace in-place** with
    no fresh checkout of the tagged SHA (`internal/engineer/
    reviewed_launch.go:76-115`). Local-python provider executes
    LLM-authored code with full process privileges.
30. **Live broker `Publish` holds the write lock across subscriber
    iteration and `onDrop` callback** — slow handler = pipeline stall or
    deadlock. Snapshot subscribers under lock, dispatch outside
    (`internal/live/broker.go:188-203`).
31. **`SearchReports` evaluates the tsvector expression twice per row with
    no supporting index** — O(N) full-scan per MCP/report search
    (`internal/research/store_memory.go:200-233`).
32. **`memory_chunks` ivfflat index uses default `lists=100`**, no tuning
    migration, no REINDEX schedule. Fine today, harmful at ~500k rows.
    Consider HNSW via pgvector 0.5+.
33. **CLAUDE.md is stale against reality**: lists migrations 000001–000029
    (actual tip: 000038), omits `engineer2/`, `critic/`, `mcpserver/`,
    `opencode/`, `workspace/` from the directory map. AGENTS.md is the
    kept-current copy; CLAUDE.md should be regenerated from it.
34. **README has broken absolute paths** pointing at
    `/Users/hrishihari/Projects/AutoLab/...` for the browser-use scout
    worker and the archived scout-mesh vision doc. Also at top level:
    `operator-qa-report-2026-04-17.md` belongs in `docs/archive/`, and
    the 8,349-line `engineer-critic-harness-plan.md` is an archive
    candidate now that Engineer v2 is shipping.
35. **`make seed` can wipe non-local databases** without confirmation — any
    env export of `DATABASE_URL` silently redirects the TRUNCATE
    (`Makefile:47-56`, `scripts/seed.sql`). Guard on host or require
    `AUTOLAB_SEED_CONFIRM=1`.

(Full per-slice reports with Low-severity items and coverage gaps are
captured in `/tmp/claude-0/.../scratchpad/audit/` for this session.)

---

## 2. Test coverage snapshot

- Go: 92 `*_test.go` files vs 153 non-test files in `internal/`. Two
  packages at zero: `internal/postgres/`, `internal/ingest/` (arxiv
  subpackage is tested).
- API handler-level tests cover only 5 of 15+ handler files. Admin writes,
  proposal approval, council/strategic, thread/discovery handlers have no
  unit tests. The 04-17 QA round-4 addendum caught a schema envelope
  regression that handler contract tests would have caught earlier.
- DeepSeek and Kimi analysis providers have no tests (every other
  analysis + compute provider does). They are the Council's Skeptic /
  Bridge-Builder seats; a parsing regression takes Council offline while
  CI stays green.
- Web: 27 vitest files for 17 routes + 7 lib schemas. Only `admin-tokens`
  has no route-level test — the one route that touches raw secrets.
- No test exercises `Dispatcher.Stop` racing with `dispatchCandidate` in
  its reservation window (ties to finding #9).
- No test asserts audit events carry the per-operator name resolved from
  the token (ties to finding #3).
- No router-level test pins that CORS preflight allow-headers includes
  `X-Operator-Token` (ties to finding #4).

---

## 3. Suggested next feature — Proposal Revision Loop with long-lived
Architect program ownership

### Why now

- **It closes a user-visible gap.** The audit's finding #12 is three dead
  CTAs on the proposal detail page ("Approve", "Reject", "Request
  Revision"). The buttons are there because operators asked for the flow;
  the backend is missing. Today a rejected proposal just stops.
- **The primitives already exist.** The plumbing is partially in place:
  - `POST /api/v1/admin/threads/{id}/replan` is live.
  - `internal/research/thread_programs.go` is a stub with the right
    package shape.
  - Migration `000026_architect_thread_programs` carved out the schema
    frame.
  - The UI has `/threads/$threadId` and `/proposals/$proposalId`.
  - Reviewer already emits structured feedback suitable for a revision
    prompt (`internal/reviewer/service.go` + `proposal_reviews` table).
- **It unblocks the roadmap.** Both `roadmap-tracker.md` and
  `final-vision-convergence-plan.md` name "expand Architect into
  long-lived thread/program ownership" as the next phase; the
  self-improvement loop (§6 of the spec) is a plausible successor once
  this ships.
- **It is bounded.** No new provider, no new storage class, no infra
  change. One migration + service changes + two route surfaces.

### Scope (one-pass MVP)

1. **Schema.** New migration `000039_proposal_revisions.up.sql`:
   - `proposal_revisions` table linking a revision proposal to its
     predecessor, carrying `previous_proposal_id`, `reviewer_feedback_ref`,
     `council_feedback_ref`, `architect_run_id`, timestamps.
   - Index on `previous_proposal_id`, foreign-key to `proposals(id)`.
   - Add `revision_depth INT NOT NULL DEFAULT 0` to `proposals` so the
     operator UI can show lineage and so Architect can refuse to revise
     past a depth cap (e.g. 3).
2. **Architect.** `internal/architect/service.go` gains
   `ReviseProposal(ctx, proposalID) (ProposalID, error)`:
   - Loads the prior proposal, its latest reviewer review, and any council
     dispositions.
   - Builds a prompt that quotes the specific failure points from both.
   - Emits a new proposal that preserves `source_research_item_id`,
     `thread_id`, and `revision_depth = prev + 1`; marks the old proposal
     `revision_requested` → `superseded` (new status).
   - Writes an `audit_events` row with the real operator name (closes
     finding #3 for this path by using `OperatorNameFromContext`).
3. **Reviewer / Council.** Both stages already read the latest proposal
   on a thread; no change required. Council escalation resolution flips
   `revised` when the superseding proposal appears.
4. **Thread program.** `internal/research/thread_programs.go` gets its
   first real method: `AdvanceProgramPhase(ctx, threadID, phase)` to
   record the revision as a phase transition in the thread's program.
   This is the long-lived-ownership primitive.
5. **HTTP.** New endpoint
   `POST /api/v1/admin/proposals/{id}/request-revision` body
   `{"operator_note": "..."}`. Response: `{"new_proposal_id": "..."}`.
   Gated by the existing admin-token middleware.
6. **Frontend.**
   - Wire the three dead buttons at `routes/proposals/index.tsx:365-375`
     to real mutations with `useMutation` + `formatApiError`.
   - Add a revision-lineage breadcrumb to the proposal detail page
     (`v1 ← v2 ← v3 (current)`).
   - Add a "Revision depth" chip + "Open original" link.
   - Add a test for `admin-tokens` while here (per gap #2 above).
7. **Tests.**
   - `architect/service_test.go` — happy path and depth-cap refusal.
   - `research/store_proposals_test.go` — revision link queries.
   - `api/handlers_proposals_test.go` — route-level contract test
     (fills part of coverage gap #1 above).
   - Vitest for the new mutation flow in `routes/proposals/`.

### What it buys

- The council review loop closes; operators stop seeing dead CTAs.
- Architect gains memory of its own prior attempts on a thread, which is
  the first concrete step toward the self-improvement loop (§6 of the
  spec). Once revisions are routinely captured, taste scoring over
  revision outcomes becomes trivial — that's the signal the
  self-improvement loop needs.
- `proposal_reviews` + `council_votes` become the training set for
  "which kinds of criticism actually improve proposals," without any
  explicit learning code yet.

### Out of scope for MVP

- Program phases beyond a single "advance" step.
- Learned revision policy (depth cap stays static; adaptive comes later).
- Multi-proposal programs (ablation plans). Deferred to v2.

---

## 4. Suggested same-day fixes (low effort, high leverage)

Not part of the feature; just the cheap wins the audit surfaced:

- Add `"X-Operator-Token"` to CORS `AllowedHeaders` (one-line, fix #4).
- Replace the hardcoded `"human"` with
  `OperatorNameFromContext(r.Context())` in the six admin handlers
  (fix #3; closes the audit-attribution regression).
- Install admin-token middleware unconditionally when any research store
  is wired; log at startup if no token is configured in prod (fix #5).
- Regenerate `CLAUDE.md` from the current `AGENTS.md` so Claude Code
  sessions get an accurate directory map (finding #33).
- Move `operator-qa-report-2026-04-17.md` to `docs/archive/` (finding
  #34).

---

## 5. Pointers to full per-slice reports

Scratchpad only; live for this session:

- `scratchpad/audit/01-http-wiring.md` — 15 findings, HTTP + wiring
- `scratchpad/audit/02-pipeline-services.md` — 15 findings, pipeline
  services
- `scratchpad/audit/03-execution-subsystem.md` — 15 findings,
  engineer/engineer2/critic/opencode
- `scratchpad/audit/04-web-frontend.md` — 17 findings, web frontend
- `scratchpad/audit/05-db-infra-ci.md` — 15 findings, DB / migrations /
  infra / CI
- `scratchpad/audit/06-docs-tests-roadmap.md` — 10 observations, docs /
  tests / roadmap

End of audit.
