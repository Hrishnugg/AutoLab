# Daily Repo Audit — 2026-07-23

Branch under review: `claude/happy-franklin-rwlpzs` (in sync with `origin/main` at
`a1afd1e Merge pull request #14 …engineer-v2-slice4c-signal-lifecycle`).

## Automated checks

| Check | Result |
| --- | --- |
| `go build ./...` | pass |
| `make lint` (`go fmt` + `go vet` + gofmt-diff) | pass |
| `go test ./... -short` | **42/42 packages pass**; 3 packages have no test files (`cmd/lab`, `internal/ingest`, `internal/postgres`) |
| `npm run lint` (frontend) | pass; 22 `react-hooks/exhaustive-deps` warnings, no errors |
| `npx vitest run` (frontend) | **91/91 tests across 27 files** |

Every gate the PR pipeline enforces is green today. All findings below are
review-quality issues surfaced by reading the code, not CI failures.

## Findings

Severity legend: **P1** blocker / security / correctness · **P2** real defect
worth fixing soon · **P3** minor / quality · **P4** informational.

### Backend (Go)

**[P1 · security] MCP engineer bearer token is parsed but never validated**
`internal/mcpserver/session.go:29-49`. `sessionFromRequest` splits the token
`session:<id>:<opaque>`, keeps `<id>`, and discards the opaque secret without
comparing it to anything stored. Anyone who learns a session id (they leak
into audit events, WS updates, URLs) can forge a token and call
`autolab_declare_ready_for_review`, `autolab_declare_blocked`, or
`autolab_request_architect_revision` against a live session. There is no
`mcp_tokens` table; nothing in `internal/research/` stores a hash. Fix: persist
`sha256(opaque)` alongside the session in `engineer2/dispatcher.go:610` at
issuance and reject non-matching tokens.

**[P1 · correctness] Unknown critic verdict tears down the engineer session**
`internal/engineer2/supervisor.go:413-415` and
`internal/engineer2/post_run_supervisor.go:202-204`. `critic.Service.ReviewIteration`
(`internal/critic/service.go:129-146`) persists whatever `Verdict` string the
LLM returns; the supervisor then routes on that string and falls through to
`return false, fmt.Errorf("unsupported critic verdict %q", …)`, which
`failSession` promotes to `killed:supervisor_error`. A single hallucinated
verdict (`"Revise "`, `"needs_work"`, casing drift) permanently tags the review
+ iteration rows with garbage and kills the session. No test in
`supervisor_test.go` or `critic/service_test.go` covers the fallthrough.

**[P2 · concurrency] `Dispatcher.Stop` can wait forever on a placeholder channel**
`internal/engineer2/dispatcher.go:310-343`. `reserveExperiment` seeds
`inFlight[id]` with `{cancel: func(){}, done: make(chan struct{})}`;
`runSupervisedSession` later replaces that value with a real pair. If `Stop`
runs in the window between reserve and replace, it snapshots the placeholder,
calls the no-op cancel, and blocks on a `done` channel nobody ever closes.
Graceful drain then only ends when `Stop`'s own context times out.

**[P2 · error-handling] `Start` leaks a running session on late-stage failure**
`internal/engineer2/session.go:210-230`. Early bail paths clean up via
`context.Background()` (complete workflow_run, terminate engineer_session); the
`SetEngineerSessionOpenCodeSessionID` branch just returns. The `engineer_session`
row stays `running` with an opencode session id set, and `ensureEngineerSession`
(line 881-883) refuses to reuse it — so the experiment is now permanently
un-dispatchable.

**[P2 · api-contract] CORS `AllowedHeaders` omits `X-Operator-Token`**
`internal/httpserver/router.go:83-97`. Every frontend admin request sends
`X-Operator-Token` (`web/src/lib/api-client.ts:81`). Local dev survives only
because Vite proxies `/api`. In any split-origin deployment the browser
aborts the preflight silently — backend logs show nothing.

**[P2 · correctness] `mergeIntField` / `mergeInt64Field` treat 0 as "unset"**
`internal/api/operator_control.go:266-353`, `537-555`. An operator who
previously stored `queue_priority: 0` or `target_budget_cents: 0` and re-PUTs
the allocation override without those keys silently gets the values replaced.
The request side already distinguishes absent from zero (pointer types); the
merge side does not.

**[P2 · audit] Admin handlers ignore the resolved operator identity**
`internal/api/operator_control.go:337-403`, `472-517`. `requireAdminToken`
threads the authenticated operator name onto the request context, but
`PutThreadAllocationOverride` reads `updated_by` from the request body,
`DeleteThreadAllocationOverride` hardcodes `ActorRef: "human"`, and
`RerunExperiment` does the same. Any token holder can attribute actions to
someone else in audit events. Fix: use `api.OperatorNameFromContext(r.Context())`.

**[P2 · availability] Any single-stage failure aborts the whole discovery cycle**
`internal/automation/discovery.go:149-303`. `runCycle` returns on the first
error, so a transient arxiv 5xx or an architect LLM timeout skips engineer
dispatch, chronicler, manifest rebuild, and memory embedding for that cycle
even where no data dependency exists. Prefer per-stage error accumulation.

**[P2 · concurrency] `live.Broker.Publish` runs onDrop callback under a write lock**
`internal/live/broker.go:183-203`. Every publish takes `Lock` (not `RLock`)
and calls the operator-installed `onDrop` (wired to `slog.Warn`) while `mu`
is held. A slow logger blocks all broker activity. Snapshot subscribers under
`RLock`, send after unlock, count drops atomically.

### Frontend (TypeScript / React)

**[P1 · ux] Revoke-token mutation swallows errors — no operator feedback**
`web/src/routes/admin-tokens/index.tsx:53-58, 202-212`. `revokeMutation` has
no `isError` render path (unlike `issueMutation`). A 401/500/network drop
looks like success; the operator believes a compromised token was revoked
when it is still authorized.

**[P2 · security] Admin token is embedded in every browser bundle**
`web/src/lib/api-client.ts:8, 74-85`. `VITE_OPERATOR_TOKEN` is inlined by
Vite at build time and shipped in the JS bundle. Anyone with view-source
lifts a bearer that grants full admin write access. This is architectural —
addressed under the feature proposal below.

**[P2 · perf / react-hooks] Live-updates context churn re-registers every subscriber on each WS event**
`web/src/lib/live-updates.tsx:384-391, 422-435`. The context memo depends on
`lastUpdateAt`, which flips on every batch flush, so every `useLiveSubscription`
consumer's effect re-runs unregister→register→subscribeVersion++ per publish.
Split status/lastUpdateAt out of the API surface, or expose registration APIs
via a separately-stable context.

**[P2 · api-contract] ~80% of pages bypass zod validation at the fetch boundary**
CLAUDE.md and AGENTS.md mandate `fetchApiParsed(..., Schema)`. In practice
most route roots (`dashboard/index.tsx:56-85`, `experiments/$id.tsx:116-122`,
`proposals/index.tsx:180-194`, `memory/index.tsx:36`, `jobs/index.tsx:108`,
`discovery/index.tsx:142-166`) still use `fetchApi<HandTypedShape>()`, which
is a raw cast. Backend rename/type drift will crash the page with a render
`TypeError` rather than the intended `contract_violation` copy.

**[P2 · perf] Engineer sessions list polls every 5s regardless of activity**
`web/src/lib/use-engineer-session.ts:36`. `refetchInterval: 5_000` is
unconditional. With an operator leaving the tab open all day, that is ~17k
requests per day for a page that may have zero active sessions. Detail/
iterations/reviews/toolcalls hooks correctly use a `poll` flag — the list
should do the same and add `useLiveSubscription`.

**[P2 · correctness] "Latest" review picked by array position, not timestamp**
`web/src/routes/engineer-sessions/$sessionId.tsx:258` and
`web/src/components/panels/engineer-session-panel.tsx:35`. Both use
`reviews[reviews.length - 1]`. The zod envelope makes no ordering guarantee.
If backend order flips, the operator sees a stale verdict labeled "latest"
and the list-page "Reviewed / Flagged" counts misclassify sessions.

### Tests, migrations, CI, docs

**[P1 · docs-drift] `CLAUDE.md:79` and `README.md:27` disagree on the admin-auth default**
`README.md` says admin routes "fail closed with `503 admin_token_not_configured`"
when `OPERATOR_ADMIN_TOKEN` is unset. `CLAUDE.md` (and the actual code —
`internal/httpserver/router.go:194-197` only installs `requireAdminToken`
when the token is non-empty) says they stay open. A deployer trusting the
README will assume admin routes are locked by default. Recommend also
tightening the code to fail-closed to match the safer claim.

**[P1 · docs-drift] `CLAUDE.md` migration count is 9 behind**
`CLAUDE.md:68` says "currently 000001–000029". Actual: up to 000038. AGENTS.md
is current.

**[P1 · docs-drift] `CLAUDE.md`/`AGENTS.md` say seed touches 13 tables; it truncates 23**
`CLAUDE.md:70`, `AGENTS.md:76` vs `scripts/seed.sql`. README.md is correct.

**[P2 · migration] Newer engineer/critic tables have unindexed FK columns**
`migrations/000032_engineer_iterations.up.sql:4`,
`migrations/000033_critic_reviews.up.sql:4,14`. `workflow_run_id` and
`llm_run_id` are `REFERENCES … ON DELETE SET NULL` with no supporting index;
every `workflow_runs`/`llm_runs` delete forces a sequential scan proportional
to iteration/review growth.

**[P2 · test-coverage] `internal/research/operator_control.go` (1144 LOC) has effectively no tests**
The only test is `TestScoutOverviewShape`, an 18-line compile-time field
assertion. ~35 correlated sub-selects back the 15s-cached dashboard; a
broken JOIN or NULL handling regresses invisibly.

**[P2 · ci] CI never validates migration reversibility**
`scripts/migrate.sh audit` (exposed as `make migrate-audit`) is not invoked
in `.github/workflows/test.yml` or `.github/workflows/e2e.yml`. e2e applies
every `*.up.sql` but never the `.down.sql` counterparts. A broken down
script only surfaces at production rollback time.

**[P2 · test-coverage] Scout/reviewer/manifests/chronicler have tiny tests for large services**
LOC / test LOC ratios: `scout/service.go` 1079 / 72, `reviewer` 623 / 119,
`manifests` 802 / 77, `chronicler` 521 / 130. Scout is on every discovery
batch.

**[P3 · migration] `000038_git_artifact_kinds.down.sql` silently DELETEs artifacts**
Down script does `DELETE FROM artifacts WHERE artifact_kind IN ('git_log',
'git_format_patch')` so the CHECK reversal succeeds. Defensible but
unrecoverable — no other down migration deletes data. `000018` down carries a
warning comment; add the equivalent here.

**[P3 · flake risk] Multiple `time.Sleep` calls in tests**
`internal/api/handlers_test.go:498,610`, `internal/api/live_test.go:56,95`,
`internal/providers/local_python_test.go:77` (300 ms),
`internal/integration/build3_thread_program_test.go:408`. Prefer
`require.Eventually` or channel synchronization.

### Test-coverage gap ranking (worst first)

1. `internal/research/operator_control.go` — 1144 LOC, one shape assertion,
   backs the whole operator dashboard.
2. `internal/scout/service.go` — 1079 LOC, 72-line test file; hottest path
   in the discovery pipeline.
3. `internal/ingest` — zero test files; `normalizeArxivEntry` is the only
   conversion from external feed to persisted rows.

## Overall health

The pipeline is green today and no P1 slipped past CI, but two of the P1
findings — the unvalidated MCP bearer and the LLM-string-drives-state-machine
bug in the critic loop — are the kind of defect that only shows up in
production. Both live in `engineer2`, the newest and most process-heavy
package. Everything older (`live`, `research`, `automation`, `api`) is mature
and mostly needs resiliency work rather than surgery. The frontend is
solid mechanically; the two rough edges are architectural (the shared
build-time admin token) and hygienic (the drift away from `fetchApiParsed`).
The docs are drifting faster than the code — `CLAUDE.md` is now materially
misleading in three places, one of them a security-posture claim that
contradicts `README.md`.

## Proposed major feature — Critic Ensemble & Verdict Consensus

**Motivation.** Two of today's most concerning findings both trace to a single
brittle point: `critic.Service` accepts whatever `Verdict` string an LLM
returns, `engineer2/supervisor` routes on that string, and any typo or novel
value ends the session. Meanwhile the proposal side already has a well-loved
pattern (`internal/council/`) where multiple reviewers vote with confidence
and the strategic layer synthesizes a decision. Critic reviews get none of
that — one model, one string, one kill switch.

**Shape.** Introduce a Critic Ensemble that mirrors the proposal council:

- Dispatch N critic providers per iteration (configurable per workflow_kind;
  reuse `AnalysisProvider` implementations already registered — `openai`,
  `anthropic`, `gemini`, plus `mock` for CI).
- Each provider is prompted with a strict verdict enum
  (`approve | revise | reject | inconclusive`) and returns a confidence
  normalized through `internal/confidence`.
- A new `critic_ensemble_reviews` row (or extension of `critic_reviews`)
  stores each vote; a synthesis step chooses the routed verdict via majority
  + confidence tie-break, with `inconclusive` on ties.
- Normalize/clamp the verdict inside `critic.Service` at the persistence
  boundary, so the string coming from any single LLM can never break the
  state machine — the ensemble result is the only value the supervisor sees.

**Operator UI.** Extend the existing session drilldown
(`web/src/routes/engineer-sessions/$sessionId.tsx`) with a small verdict
matrix — per-critic verdict, confidence, latency, cost — so operators can
see whether a session was flagged unanimously or by a lone outlier. This
mirrors the council panel already shipped for proposals and gives the newly
matured engineer2 flow a real second signal to trust.

**Why now.** engineer2 has just become the default authoring path
(`efbcd96`, `51c66b3`, `ce08de3`, `18f2eba`, `2702d85`, `a29e868`), and the
critic verdict is what decides whether a session's work becomes a report.
That single string is currently the most impactful LLM output in the system
with the least defensive plumbing around it. Doing this now costs one
migration and reuses infrastructure (`internal/providers`, `internal/council`
patterns, `internal/confidence`) rather than inventing new; the payoff is
that finding P1-#2 becomes structurally impossible instead of a bug to patch.
