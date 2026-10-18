# Daily Repository Audit — 2026-10-18

Scope: full repository code review across backend, frontend, database, security, tests/CI, and documentation. Conducted via parallel subagent audits over `internal/` (246 Go files), `web/src/` (110 TS/TSX files, 20 routes), `migrations/000001–000038`, HTTP/auth/provider surface, test & CI pipelines, and docs.

Branch at audit time: `claude/happy-franklin-x0sy20`, head `a1afd1e` (post-merge of PR #14 — engineer2 slice4c signal lifecycle).

---

## Executive Summary

The codebase is in healthy overall shape. No critical or data-corrupting bugs were found. Six themes stand out as worth addressing in the next week:

1. **Admin surface hardening.** `/admin/*` writes stay open when `OPERATOR_ADMIN_TOKEN` is unset (documented legacy), and the two diagnostic endpoints (`live-stats`, `metrics`) are deliberately unauthenticated — both are landmines for a hasty production deploy.
2. **Unbounded LLM/API fan-out** in `scout` and `discoverysources` risks cost spikes and provider rate-limit cascades.
3. **Frontend contract drift** — 42 call sites still use the untyped `fetchApi<T>` instead of the project convention `fetchApiParsed`; backend shape changes crash renders instead of surfacing a clean `contract_violation`.
4. **Index gaps** on `proposals.thread_id` (hot read path) and tuning of the `ivfflat` memory_chunks index.
5. **CI gaps** — no `govulncheck`, no `go test -race`, `make ci` has drifted from the actual CI pipeline.
6. **CLAUDE.md drift** — "migrations 000001–000029" is stale; repo is at 000038.

A single major feature improvement is proposed at the bottom: a bounded Reviewer → Architect **proposal revision loop**.

---

## 1. Backend (Go) — `internal/`

### High
*None clearly data-corrupting or crash-level found at this review depth.*

### Medium

- **`internal/scout/service.go:180-202`** — Unbounded goroutine fan-out: one goroutine per candidate calls `evaluateCandidate` (paid LLM request) with no semaphore. A 200-candidate batch spins 200 concurrent LLM calls → provider 429s, bursty cost spikes, cascading timeouts.
- **`internal/discoverysources/service.go:278-304`** — Same unbounded fan-out across (sources × tasks) upstream API calls (arXiv/GitHub/HF). On upstream rate-limit every task fails together; no retry/backoff at this call site.
- **`internal/engineer2/dispatcher.go:326-343`** — `runSupervisedSession` creates `context.WithCancel(context.Background())` but never calls `cancel()` on normal completion; the entry is deleted from `inFlight` so the cancel func is dropped. `go vet lostcancel` would warn; also discards the incoming `ctx` (`_ = ctx`), so request-scoped cancellation is lost — a cancelled dispatch keeps running until `Shutdown`.

### Low

- **`internal/httpserver/router.go:38-55`** — `requireAdminToken` short-circuits only when both `envToken == ""` *and* `handler == nil`. A defensive mis-wiring (nil handler, non-empty env token) hits a nil-receiver panic on `h.research`, recovered as a 500 instead of a clean 503.
- **`internal/api/handlers.go:195-202`** — `writeJSON` double-writes the header on encode failure (noisy "superfluous WriteHeader" warnings; truncated bodies).
- **`internal/providers/openai_analysis.go:522-532`** — `call.Status = "succeeded"` is set before `resp.StatusCode >= 300` is checked. Fragile ordering; any early return added between those lines would record a false success in the LLM trace.
- **`internal/engineer2/supervisor.go:326, 337` & `session.go:777-820`** — Several `context.Background()` writes in cleanup paths bypass the shutdown timeout; can block `Shutdown` past its deadline if the DB is slow.

### Dead code
- Engineer v1 (`internal/engineer/`, ~4.5k LOC) **is still active** — wired in `app.go:324, 343, 562`, reachable from automation + experiments handlers. Engineer v2 is a sibling, not a replacement; v1's `HandlePostRun` is set from v2's dispatcher. No orphan service observed.

### Clean areas (verified)
- DB row lifecycle: 77 `Query` vs 81 `defer rows.Close()` (deltas tx-scoped). `rows.Err()` consistently checked.
- Admin middleware correctly chains `WithOperatorName` for audit attribution; token issuance returns the raw secret exactly once, stores only `sha256`.
- All HTTP providers properly `defer resp.Body.Close()`.
- Single tx site (`store_versions.go:148-204`) uses correct `defer tx.Rollback(ctx)` + explicit `tx.Commit(ctx)` idiom.

---

## 2. Frontend — `web/src/`

### High
- **`web/src/routes/experiments/$experimentId.tsx:339`** — Cancel/Pause/Rerun fire immediately on click with no confirmation. A misclick kills a long-running experiment with no undo.
- **`web/src/lib/use-engineer-session.ts:40`** — `useEngineerSessionDetail` has no `refetchInterval` and no `useLiveSubscription` registration on the detail page. A session transitioning `running → succeeded/failed` while the operator watches leaves a stale "running" header; downstream iteration polling is driven by that stale status, so polling can halt forever after the first stale snapshot.
- **`fetchApi<T>` vs `fetchApiParsed` drift** — 42 call sites across `taste`, `discovery`, `council`, `research`, `proposals`, `manifests`, `entities` still use the untyped helper. Backend contract drift reaches render as a `TypeError` instead of a clean `contract_violation` surface. Highest-leverage shape at risk: `/api/v1/control-plane/overview` (dashboard, council, manifests).

### Medium
- **`web/src/components/layout/nav-bar.tsx:20`** — `/admin/tokens` is registered in `router.tsx` but absent from `NAV_GROUPS`. Operators can't reach the screen without typing the URL.
- **`web/src/routes/admin-tokens/index.tsx:206`** — `revokeMutation.isPending` disables *every* row's Revoke button; batch revocations serialize visibly.
- **`web/src/lib/query-keys.ts:15`** — `engineerSessions.iterations(id)` nests `id` in position 2 while `detail/list/forExperiment` put the discriminator in position 1. Prefix invalidation inconsistency; some invalidations work "by accident".
- Ad-hoc query keys scattered across routes bypass the `queryKeys` registry → WS invalidations miss.
- **`status-dot.tsx:12`, `filter-bar.tsx:14`** — status conveyed by color only; missing `aria-pressed`, `role="img"`, `aria-label`.

### Low
- `web/src/lib/telemetry.ts:30` — `error.stack` sent to `/api/v1/client-errors` can embed state values via React stack frames.
- Many `<button>` elements across `nav-bar.tsx`, `cursor-pagination.tsx`, `empty-state.tsx`, `taste/deep-dive.tsx` omit `type="button"`.
- `web/package.json` — `vite ^8.0.4`, `typescript ~6.0.2`, `vitest ^4.1.4`, `jsdom ^29.0.2` are unusually high majors; confirm the lockfile resolves to real published versions.
- `web/src/router.tsx:189` — `legacyManifestRoute` is a one-shot redirect; worth retiring after a release cycle.

### Clean areas (verified)
- `ErrorBoundary` wraps the Outlet with a `key={pathname}` reset.
- Zod boundary parsing is implemented correctly in `fetchApiParsed`.
- No `: any` or `<any>` found in route or lib code.
- Admin-token header scoped to `/admin/*` + experiment mutations in `api-client.ts:76` — never attached to other routes.

---

## 3. Database — `migrations/`, `scripts/seed.sql`

Up/down pairs: 38/38 present. No `ADD COLUMN NOT NULL` without `DEFAULT`. pgvector dim 1536 matches `internal/memory/service.go:16`.

### High
- **`migrations/000016_source_observations_and_discovery_tasks.up.sql:2`** — `ALTER TABLE research_items ADD COLUMN canonical_key …` is the only `ADD COLUMN` in the repo missing `IF NOT EXISTS`. Re-apply after a partial failure, or a down-then-up round-trip, errors mid-migration instead of being idempotent like peers.
- **`migrations/000003_source_document_identity.up.sql:3-7`** — Up silently `DELETE`s older-duplicate `source_documents` rows (keeps newest per `(research_item_id, content_type)`). The down only swaps indexes back and cannot restore rows — a legitimate dataset with multi-version PDFs loses history on upgrade and is unrecoverable on rollback.

### Medium
- **`migrations/000001_initial.up.sql:329-330`** — `CREATE INDEX … USING ivfflat (embedding vector_cosine_ops)` with no `WITH (lists = …)`. Default `lists=100` is fine today, but once `memory_chunks` passes a few hundred thousand rows the index silently degrades to full-scan behavior, with no later migration tuning it.
- **`migrations/000001_initial.up.sql:163-196`** — No index on `proposals.thread_id`, despite being `NOT NULL REFERENCES research_threads(id) ON DELETE RESTRICT` and filtered on every planning read (`internal/research/thread_programs.go:594-598`). Grows into a seq-scan; any delete on `research_threads` triggers a full-table check.
- The `000003` self-joined `DELETE` is not wrapped in an explicit transaction with isolation call-out — a concurrent ingest insert between `DELETE` and `CREATE UNIQUE INDEX` could lose a fresh row that would otherwise survive.

### Low
- **`migrations/000012_engineer_workspaces_and_artifacts.up.sql:23`** — `parent_run_id UUID REFERENCES experiment_runs(id)` with no index; benign today but any future filter/delete of a parent run will seq-scan.
- **`scripts/seed.sql`** drifts from current schema — no fixtures for `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, or `operator_tokens` (migrations 000030–000037). Operator UI pages for the engineer v2 pipeline render empty in `make seed` dev stacks.
- **`migrations/000038_git_artifact_kinds.down.sql:3-4`** — `DELETE FROM artifacts WHERE artifact_kind IN ('git_log','git_format_patch')` silently drops rows written while the up was applied. Fourteen other down-migrations share the shape.

---

## 4. Security surface

### Critical
*None.*

### High
- **Admin routes open when `OPERATOR_ADMIN_TOKEN` unset** — `internal/httpserver/router.go:195` conditionally installs `requireAdminToken`; empty env token leaves all `/admin/*` writes (including `POST /admin/tokens`, experiment cancel/rerun) accepting any caller. CLAUDE.md flags this as legacy, but a prod deploy that forgets the env var ships wide open.
- **Diagnostic endpoints unauthenticated** — `router.go:180-181` keeps `GET /admin/live-stats` and `GET /admin/metrics` outside the token gate. Exposes queue depth per workflow, LLM token sums (1h/24h/7d), per-provider latency percentiles, and 24h/7d experiment cost — operational and cost intelligence any caller can scrape.

### Medium
- **Workspace path from DB-origin IDs with no traversal guard** — `internal/engineer/workspace.go:72` joins `absoluteWorkspaceRoot, experiment.ID, run.ID` without a `..` or `os.PathSeparator` check. Server-generated UUIDs only today, so not currently exploitable, but any future caller-supplied ID path yields write-outside-root.
- **CORS and WebSocket origin only allow localhost** — `router.go:84-92` and `internal/api/live.go:134-146`. Not an exploit, but a trap: production/staging deploys silently fail until someone patches it, inviting a hasty `*` fix.
- **`POST /api/v1/client-errors` unauthenticated, logs attacker payload** — pattern-based redaction (`handlers_admin.go:70, 84`) covers obvious patterns; crafted bodies still log-flood `slog.Error` and can smuggle high-entropy strings into logs. DoS + log-noise vector.
- **`local_python` env smuggling** — `internal/providers/local_python.go:122-123` builds env entries via `fmt.Sprintf("%s=%s", key, value)` without rejecting `=`, `\n`, or `\x00` in keys. A map-key with `\n` could inject arbitrary env vars into the subprocess.

### Low (clean/verified)
- `ValidateOperatorToken` uses `subtle.ConstantTimeCompare` — timing-safe.
- `.env.example` ships empty values for every `*_TOKEN`, `*_KEY`, `*_SECRET`.
- `GitRepoCloner.Clone` properly rejects non-`https://github.com/<owner>/<repo>` URLs via `normalizeGitHubRepoURL` scheme/host/user/query/fragment checks.
- The four `fmt.Sprintf`-into-SQL sites (`internal/research/manifest_context.go:989,1031`, `store_discovery.go:126`, `store_reports.go:372`) interpolate only hardcoded `clause` strings; parameters go through `$1/$2`. Clean today, but the pattern invites regression.
- All 14 `exec.Command` sites use fixed binaries with controlled or validated args. Clean.

---

## 5. Tests, CI, Docs

### Tests
- Coverage breadth is healthy: 92 Go test files cover the pipeline. Web side has 28 Vitest files plus a Playwright `golden-path.spec.ts`.
- **Thin spots.** `internal/strategic` has a single test file for a decision-emitting LLM stage — a policy/edge-case suite is overdue. `internal/engineer2/supervisor_test.go` uses `time.Sleep`; supervisor timing is a common flake source.
- **Flake surface.** 18 `time.Sleep` call-sites in Go tests across providers, cache, research, api/live, engineer2 integration. 17 `t.Skip` guards (env-gated integration tests) — correctly gated, no silent skips.
- `internal/integration/` is gated behind `AUTOLAB_RUN_DB_INTEGRATION=1` and intentionally skipped in CI — reasonable, but means multi-service regressions are only caught by e2e Playwright.

### CI
- Two workflows: `test.yml` (Go: tidy check, vet, gofmt, build, `go test ./...`; Web: lint, `tsc -b`, vitest) and `e2e.yml` (Postgres + backend + frontend + Playwright, mock providers, 35-min timeout).
- **Gap — `make ci` not used.** Makefile defines `ci: fmt lint test web-lint web-test`; CI reimplements inline. The two can drift; `make ci` is missing `web-build`/`tsc -b` which CI does run.
- **Gap — no security scan.** No `gosec`, `govulncheck`, `codeql`, Dependabot, or `npm audit` step. Top missing gate for a control plane holding LLM/compute provider keys.
- **Gap — `go test -race` not enabled.** `live/broker`, `jobs/manager`, `cache/ttl` would benefit; cheap to add.
- E2E disables `ENGINEER_SESSIONS_ENABLED` — known compromise; engineer2 stays e2e-untested in CI.

### Docs
- **Drift in CLAUDE.md.** Claims "currently 000001–000029" migrations; repo has 38. README correctly says 38. The "migration 000029 introduced structured failure diagnostics" line needs refreshing with the eight migrations added since.
- **Root-level sprawl.** `engineer-critic-harness-plan.md` is 268 KB and still live (335 engineer2 hits), but belongs under `docs/plans/` with a root pointer. `operator-qa-report-2026-04-17.md` sits at root while `2026-04-16.md` is already in `docs/archive/` — the newer one should move too.
- `automated-research-lab-{spec,technical-design,implementation-plan}.md` are the north-star trio; keep at root but mark that the harness plan has superseded parts (`engineer2`).
- `docs/operators/engineer-v2-runbook.md` matches CLAUDE.md's new auth model — good shape.

---

## Top Fixes to Land This Week

Ranked by (impact × ease):

1. **Add `govulncheck` and `go test -race` to `.github/workflows/test.yml`.** One-line additions, close two real gates.
2. **Index `proposals.thread_id`.** Three-line migration; prevents a seq-scan growing in a hot read path.
3. **Confirmation dialog on experiment Cancel/Pause/Rerun** (`web/src/routes/experiments/$experimentId.tsx:339`). Prevents misclick disaster.
4. **Register `useLiveSubscription` on engineer session detail** (`web/src/lib/use-engineer-session.ts:40`). Fixes the "frozen running state" bug.
5. **Make admin middleware fail-closed when `OPERATOR_ADMIN_TOKEN` is unset in non-dev `APP_ENV`.** Keep legacy behavior only for `APP_ENV=dev`.
6. **Cap concurrent LLM calls in `scout.evaluateCandidate` fan-out** with a semaphore (default 8, env-tunable).
7. **Update CLAUDE.md** migration count line (000001–000038) and move `operator-qa-report-2026-04-17.md` into `docs/archive/`.
8. **Backfill `scripts/seed.sql`** with fixtures for `engineer_sessions`, `engineer_iterations`, `critic_reviews`, `engineer_tool_calls`, `operator_tokens`.

---

## Potential Major Feature

### Reviewer → Architect Proposal Revision Loop (bounded, 1–2 iterations)

**Pitch.** Today a proposal has three terminal verdicts from Reviewer: approve, reject, or escalate to Council. When a proposal has a solid thesis but a fixable weakness (bad baseline, missing ablation, under-specified success criteria), Reviewer must either waste a 5-seat strategic Council round on it or discard the ~2–3 LLM calls of upstream Scout/Architect work. A bounded revision loop — Reviewer emits a `revise` verdict with structured critique → Architect regenerates against the critique → Reviewer re-scores the revised version, with a hard cap of 1–2 revisions before escalation or rejection — recovers the "almost there" long tail without pulling Council in. Directly multiplies useful experiment output per Scout hour.

**Who benefits.** Operators (fewer proposals bottoming out, less Council throughput burned on fixable issues). Research throughput itself. Thread owners once Architect gains program ownership (Build 2 on the convergence plan) — revision becomes the primitive long-lived threads use.

**Where it lives.**
- `internal/reviewer/`: new `ReviewVerdictRevise` with a typed `revision_critique` (list of concrete asks).
- `internal/architect/`: new `ReviseProposal(ctx, proposalID, critique)` path; distinct prompt from first-draft generation, grounded in the prior proposal + critique + manifest.
- Schema: new `proposals.parent_proposal_id` + `revision_round` columns, or a `proposal_versions` table (preferred; aligns with existing `prompt_versions`/`llm_runs` pattern).
- `internal/research/`: extend `proposal_reviews` with `verdict='revise'` + critique JSON.
- Live events: emit on the existing `proposals` topic.
- UI: proposal detail page gets a "Revisions" tab showing diff v1↔v2 and the critique that drove it. Approval queue filter adds "awaiting revision".

**Scope.** Medium. Mostly plumbing on existing services; the hard part is the Architect revision prompt + eval that it actually responds to critique rather than paraphrasing. Expect ~1 week with tests; +2–3 days for the `proposal_versions` table and UI diff.

**Risks / open questions.**
- Revision loops that don't converge — hard cap at 2 revisions, then force reject or Council escalation.
- Architect might reaffirm its prior design. Mitigate with "address each numbered critique item in order" prompt structure and a Reviewer check that each item was addressed.
- Does this duplicate the Council round-2 deliberation primitive? No — Council deliberates among seats on the same proposal; this is Architect producing a new proposal from critique.
- Cost: cheap vs the alternative. One extra Architect call beats one Council round.

---

*Audit conducted automatically on 2026-10-18 against `claude/happy-franklin-x0sy20` @ `a1afd1e`. Six parallel subagent reviewers covered backend, frontend, database, security, tests/CI, and feature ideation. No files were modified.*
