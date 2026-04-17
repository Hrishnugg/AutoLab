# Operator App QA Report

Date: 2026-04-16
Environment:
- Backend: `http://localhost:8080`
- Frontend: `http://localhost:5173`
- Browser driver: Google Chrome via Computer Use
- Audit oracle: [`operator-screen-audit.md`](/Users/hrishihari/Projects/AutoLab/operator-screen-audit.md)

## Scope
- Full route coverage for every shipped route in `web/src/router.tsx`
- Primary validation in browser only
- Terminal/log inspection used only after browser-visible failures
- Non-destructive pass: no `Pause`, `Cancel`, or proposal approval/rejection actions

## Cross-Cutting Summary
- Routing and navigation are broadly sound. `/` and `/manifest` both redirect correctly, deep links load, and query-param filters on list pages mutate the URL as expected.
- The largest concrete defects are on `/audit` and `/llm`. Audit detail rendering leaks raw JavaScript object coercion as `[object Object]`, and the LLM `Load more` flow updates counts without expanding the visible table.
- Safe workflow sync behavior is not healthy. Clicking `Sync` from `/jobs` surfaced `internal_error` inline. Backend logs at the same time showed `modal sandbox "" not found`, which indicates a real backend failure rather than a pure client rendering issue.
- Most screens are visually stable and match the documented partial contract. Remaining issues are mostly data rendering, mutation feedback, or stale/historical operational messages rather than route crashes.

## Severity Legend
- `P1`: major workflow blocker
- `P2`: meaningful operator-facing defect
- `P3`: minor defect, data-quality issue, or UX ambiguity
- `P4`: informational note only

## Route Results

### `/`
- Status: `Pass`
- Expected: redirect-only route that forwards to `/dashboard`
- Actual: redirected to `/dashboard` in Chrome
- Repro:
  1. Open `http://127.0.0.1:5173/`
  2. Observe redirect target
- Severity: `P4`
- Evidence: Computer Use showed the app landing on the Pipeline Dashboard rather than rendering an intermediate screen.

### `/dashboard`
- Status: `Pass`
- Expected: KPI cards, stage counters, active experiments, recent reports, experiment drill-in
- Actual: loaded KPI cards, stage counters, active experiment list, recent reports, and shell live-status indicator without crash
- Repro:
  1. Open `http://127.0.0.1:5173/dashboard`
  2. Verify KPI cards, stage cards, active experiments, and recent reports render
- Severity: `P4`
- Evidence: Computer Use showed `Council Queue 10`, `Failure Watch 12`, `Run Cost $53.68`, six stage counters, active experiments, and recent reports.

### `/manifest`
- Status: `Pass`
- Expected: redirect to `/manifests`
- Actual: redirected correctly to `/manifests`
- Repro:
  1. Open `http://127.0.0.1:5173/manifest`
  2. Confirm the final route is `/manifests`
- Severity: `P4`
- Evidence: Browser URL changed to `/manifests`.

### `/manifests`
- Status: `Pass`
- Expected: manifest picker with scope controls, featured global manifest, and paged lists for thread/proposal manifests
- Actual: loaded scope pills, KPI cards, featured global manifest, and thread/proposal manifest lists
- Repro:
  1. Open `http://127.0.0.1:5173/manifests`
  2. Verify `All Scopes`, `Global`, `Thread`, `Proposal` controls and manifest sections render
- Severity: `P4`
- Evidence: Computer Use showed the heading `Working memory is scoped across the lab, not singular.` plus counts for global, thread, and proposal manifests.

### `/manifests/$manifestId`
- Status: `Pass` with note
- Expected: synthesized manifest reader with facts, learnings, risks, open questions, and next actions
- Actual: loaded all expected sections and rendered manifest detail correctly
- Repro:
  1. Open `http://127.0.0.1:5173/manifests/b38ac259-a0e5-4660-8acb-218b3570b9a9`
  2. Verify the content sections render
- Severity: `P3`
- Evidence: Computer Use showed `Global manifest summarizing 34 linked records` with `Key Facts`, `Recent Learnings`, `Risks`, `Open Questions`, and `Next Actions`.
- Note: one global-manifest fact displayed `Thread: Untitled`, which looks like a fallback/data-quality issue rather than a reader crash.

### `/jobs`
- Status: `Pass` with mutation defect
- Expected: queue summary, representative rows, kind/status filters, and safe workflow triggers
- Actual: queue rendered correctly, filters changed the URL and narrowed rows, but `Sync` surfaced `internal_error` inline
- Repro:
  1. Open `http://127.0.0.1:5173/jobs`
  2. Verify summary cards and representative queue rows
  3. Click `Failed`
  4. Confirm URL becomes `/jobs?status=failed` and the table narrows to failed rows
  5. Click `Sync`
  6. Observe `internal_error` rendered above the run-pipeline controls
- Severity: `P2`
- Evidence: Computer Use showed the filtered URL state and the inline `internal_error` label after `Sync`.
- Diagnostic note: backend logs at the same time reported `get provider run status for a4e89d08-6988-478c-95e7-390b8b7be53c: modal sandbox "" not found`.

### `/jobs/$jobId`
- Status: `Pass`
- Expected: status header, timeline, normalized failure diagnostics, linked entity badges, input/output/failure anchors
- Actual: loaded failed strategic-council job detail with failure diagnostics and linked refs
- Repro:
  1. Open `http://127.0.0.1:5173/jobs/6ce03d24-ac22-47e6-9ac4-6e9e2f1d918f`
  2. Verify timeline, failure classification, retryability, and operator action render
- Severity: `P4`
- Evidence: Computer Use showed `failure_class timeout`, `failure_stage governance`, `retryable yes`, and `recommended_operator_action inspect_logs_and_retry`.

### `/experiments`
- Status: `Pass`
- Expected: experiment list with status filtering and KPI cards
- Actual: experiment list and KPIs rendered correctly
- Repro:
  1. Open `http://127.0.0.1:5173/experiments`
  2. Verify experiment rows and status filter controls
- Severity: `P4`
- Evidence: Computer Use showed 6 tracked experiments, provider/success/flagged KPI cards, and multiple status pills.

### `/experiments/$experimentId`
- Status: `Pass` with mutation-feedback concern
- Expected: experiment metadata, run timeline, cost/metrics, proposal/thread links, `Rerun` and `Sync`
- Actual: detail page loaded correctly, but clicking `Sync` produced no visible success feedback or data change
- Repro:
  1. Open `http://127.0.0.1:5173/experiments/f9666318-df24-45fb-87a9-69c09f083d9e`
  2. Verify run timeline, metrics, cost, and controls
  3. Click `Sync`
  4. Observe no visible success state, toast, or obvious detail refresh
- Severity: `P3`
- Evidence: Computer Use showed the page remaining visually static after the click; no success UI appeared.
- Note: this may share the same backend sync failure seen on `/jobs`, but the page itself did not surface a clear operator error state.

### `/llm`
- Status: `Fail`
- Expected: LLM run list with filters, prompt catalog context, and working cursor pagination
- Actual: `Load more` increased loaded counts but the visible table stayed hard-limited to the first visible slice
- Repro:
  1. Open `http://127.0.0.1:5173/llm`
  2. Note the visible table rows and loaded-run count
  3. Click `Load more`
  4. Observe the loaded count increase while the visible table does not materially expand
- Severity: `P2`
- Evidence: Computer Use showed `25 runs loaded` becoming `50 runs loaded` while the table still displayed only the first small row set.

### `/artifacts`
- Status: `Pass`
- Expected: artifact summary, filters, and representative table
- Actual: loaded count, filters, and artifact table rendered correctly
- Repro:
  1. Open `http://127.0.0.1:5173/artifacts`
  2. Verify kind filters, owner filters, and representative rows
- Severity: `P4`
- Evidence: Computer Use showed `138 artifacts stored` and a populated artifact list with type, owner, size, and created time.

### `/artifacts/$artifactId`
- Status: `Pass`
- Expected: artifact metadata, preview/content access, no raw filesystem path leakage
- Actual: loaded detail correctly and exposed content access via the route contract
- Repro:
  1. Open `http://127.0.0.1:5173/artifacts/564d7821-f7ad-421a-8dca-9aea0e64263b`
  2. Verify metadata and content preview render
- Severity: `P4`
- Evidence: Computer Use showed a `workspace_manifest` artifact with checksum, owner metadata, JSON preview, and a `Download content` action.

### `/audit`
- Status: `Fail`
- Expected: audit table with usable event details, filters, and load-more behavior
- Actual: route loaded, but nested detail payloads rendered as `[object Object]`
- Repro:
  1. Open `http://127.0.0.1:5173/audit`
  2. Inspect rows involving allocation overrides or related structured payloads
  3. Observe `[object Object]` in the detail content
- Severity: `P2`
- Evidence: Computer Use showed examples like `effective_allocation: [object Object]` and `allocation: [object Object]`.

### `/research`
- Status: `Pass`
- Expected: source/status filters, research rows, and documented partial search behavior
- Actual: route loaded cleanly with source filters, status controls, and populated research rows
- Repro:
  1. Open `http://127.0.0.1:5173/research`
  2. Verify filters and research cards render
- Severity: `P4`
- Evidence: Computer Use showed source filters for `All`, `arXiv`, `GitHub`, and `HF`, plus research rows with scout scores.

### `/discovery`
- Status: `Pass` with note
- Expected: direction watches, findings, discovery stream, and task surface
- Actual: all major sections loaded without crash
- Repro:
  1. Open `http://127.0.0.1:5173/discovery`
  2. Verify directions, findings, stream, and tasks render
- Severity: `P4`
- Evidence: Computer Use showed active/cooling-off/dismissed watches, scout findings, stream entries, and discovery tasks.
- Note: the stream still included a historical `missing strategic council providers: gemini` warning. That appears to be preserved history, not necessarily current config truth.

### `/entities`
- Status: `Pass`
- Expected: tabbed threads/proposals/experiments/reports surface with deep links
- Actual: tabs switched correctly and mutated the URL query state
- Repro:
  1. Open `http://127.0.0.1:5173/entities`
  2. Verify the default threads view
  3. Click `Proposals`
  4. Confirm the URL includes `?tab=proposals` and the table content changes
- Severity: `P4`
- Evidence: Computer Use showed the route updating to `/entities?tab=proposals` and the table switching to proposal rows.

### `/memory`
- Status: `Pass` with minor UX ambiguity
- Expected: search-driven memory surface with suggestion pills and anchored results
- Actual: suggestion-pill query flow worked and produced results; the plain search button without a fresh typed change was less obvious
- Repro:
  1. Open `http://127.0.0.1:5173/memory`
  2. Click the suggestion pill `attention routing mechanisms`
  3. Confirm the route becomes `/memory?q=attention+routing+mechanisms`
  4. Verify chunk results render
- Severity: `P3`
- Evidence: Computer Use showed one chunk result and an empty matching-reports section after the suggestion-pill query.

### `/threads/$threadId`
- Status: `Pass`
- Expected: thread lineage, stats, report surface, proposal/experiment links, manifest-derived context
- Actual: thread detail rendered correctly with stats and linked entities
- Repro:
  1. Open `http://127.0.0.1:5173/threads/7d5f3ee5-b44d-4c8b-95c4-ea31f5fcd470`
  2. Verify lineage counts, latest report, and linked proposal/experiment surfaces
- Severity: `P4`
- Evidence: Computer Use showed the thread `Incremental Neural Network Verification via Learned Conflicts` with research, proposal, experiment, report counts, and total cost.

### `/proposals/$proposalId`
- Status: `Pass`
- Expected: proposal detail, hypothesis/context, thread/source metadata, and visible operator actions
- Actual: page loaded with the expected metadata and action buttons; destructive approval-state actions were intentionally not executed
- Repro:
  1. Open `http://127.0.0.1:5173/proposals/242c5815-3886-4f6a-8d70-96d599baf023`
  2. Verify hypothesis, compute/risk metadata, linked thread info, and visible action buttons
- Severity: `P4`
- Evidence: Computer Use showed `Reject`, `Request Revision`, and `Approve` plus proposal metadata and status `scheduled`.

### `/council`
- Status: `Pass` with formatting note
- Expected: strategic-council overview cards, session evidence, allocation table, override editor, and replan controls
- Actual: page loaded, recent session data rendered, and the inline override editor opened successfully
- Repro:
  1. Open `http://127.0.0.1:5173/council`
  2. Verify policy cards, active sessions, and thread allocation table
  3. Click `Override` on a thread row
  4. Confirm the inline override editor opens
- Severity: `P3`
- Evidence: Computer Use showed allocation policy cards, session seat/provider rows, and a `CREATE OVERRIDE` form with tier/dispatch/budget/rationale fields.
- Note: one rendered confidence value displayed as `85.00` while adjacent seats were normalized as fractional values like `0.86` and `0.81`, which looks like a formatting inconsistency.

### `/taste`
- Status: `Pass`
- Expected: read-only taste analytics with calibration and history
- Actual: page loaded correctly with read-only analytics blocks
- Repro:
  1. Open `http://127.0.0.1:5173/taste`
  2. Verify calibration KPIs and historical sections
- Severity: `P4`
- Evidence: Computer Use showed latest backtest, convergence, consistency, scoring dimensions, and history sections.

### `/taste/deep-dive`
- Status: `Pass`
- Expected: deep-dive analytics with tab switching and sparse-safe rendering
- Actual: tab switching worked and content changed without route crash
- Repro:
  1. Open `http://127.0.0.1:5173/taste/deep-dive`
  2. Click `Metrics`
  3. Verify the table content changes to the metric snapshot view
- Severity: `P4`
- Evidence: Computer Use showed the deep-dive tabs and successful switch into the metrics surface.

## Blockers and Environment Notes
- The local database is not cleanly migratable from scratch in its current state. Running migrations produced existing-table and existing-constraint errors. This did not block the browser pass, but it is a real environment concern for reproducibility.
- Backend sync paths are currently degraded by provider-state lookup failures. The concrete observed error was `modal sandbox "" not found`.
- Discovery history still contains a prior configuration warning about a missing Gemini provider. Treat it as historical evidence unless the current backend still reproduces it.

## Recommended Follow-Up Order
1. Fix `/audit` structured detail rendering so nested payloads are serialized meaningfully.
2. Fix `/llm` visible pagination so `Load more` expands the displayed table, not just cached counts.
3. Fix the engineer/provider sync path behind `/jobs` and likely `/experiments/$experimentId` so `Sync` either succeeds or surfaces a clear operator-readable error.
4. Normalize council confidence formatting and clean up minor data-quality fallbacks such as `Thread: Untitled` in global-manifest detail.
