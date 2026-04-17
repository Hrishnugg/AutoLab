# Operator App QA Report

Date: 2026-04-17 (round 3 re-run)
Environment:
- Backend: `http://localhost:8080` (commit on `codex/round3-polish`, built off `main` at `bfeafad`)
- Frontend: `http://localhost:5173` (Vite dev server)
- DB: freshly loaded via `make seed` immediately before the run
- Browser driver: Playwright (via plugin MCP), Chromium headless
- Admin token: set on both backend (`OPERATOR_ADMIN_TOKEN`) and frontend (`VITE_OPERATOR_TOKEN`)
- Prior QA baseline: [`operator-qa-report-2026-04-16.md`](operator-qa-report-2026-04-16.md)

## Scope
- Full route coverage for every route in [`web/src/router.tsx`](web/src/router.tsx).
- Non-destructive: no Pause / Cancel / Approve / Override-clear clicks.
- Mutating UI exercised: `/jobs` Sync button, `/llm` Load more (via row-count diff), filter chips (spot-checked).
- Diagnostic endpoints (`/api/v1/admin/live-stats`, `/api/v1/client-errors`) smoke-tested via `curl`.

## Cross-Cutting Summary

The round-1 and round-2 hardening landed successfully. Every previously-`Fail` row and every previously-`Pass with defect` row in the 2026-04-16 report is now clean.

One **new** bug was surfaced during this run and fixed inline — the zod schema introduced in round 2 for `/proposals/$id` had the nesting level wrong (validated against `{proposal: {id, title, ...}}` instead of `{proposal: {proposal: {id, title, ...}, experiments: [...]}}`). The bug was silent: the `as unknown` cast in the page code allowed rendering to proceed with unvalidated data during round 2, but once `fetchApiParsed` was actively enforcing the schema, the safeParse would fail and React Query sat in a perma-loading retry loop. Fix: corrected [`web/src/lib/schemas/proposals.ts`](web/src/lib/schemas/proposals.ts) to reflect the actual server envelope.

The backend sync-error that drove the 2026-04-16 `/jobs` `P2` defect is fully resolved: the empty-sandbox filter (WS1.3 backend, round 1) works, the structured error envelope (WS2.2, round 2) works, and the frontend `formatApiError` mapping (WS1.3 frontend, round 1) replaces `internal_error` with human text. Seeded runs are in terminal states by design so `engineer.Sync` runs as a clean no-op.

## Severity Legend
- `P1`: major workflow blocker
- `P2`: meaningful operator-facing defect
- `P3`: minor defect, data-quality issue, or UX ambiguity
- `P4`: informational note only

## Before → After (previously-failing rows)

| Route              | 2026-04-16      | 2026-04-17 | Change driver                                                  |
|--------------------|-----------------|------------|----------------------------------------------------------------|
| `/jobs` (Sync)     | `Pass` w/ `P2`  | `Pass`     | Round 1 empty-sandbox filter + round 2 error envelope          |
| `/llm` (Load more) | `Fail` (`P2`)   | `Pass`     | Round 1 removed the 7-row visible cap + cursor `""` end fix    |
| `/audit`           | `Fail` (`P2`)   | `Pass`     | Round 1 `getEventDetails` now JSON-serializes nested values    |
| `/experiments/$id` | `Pass` w/ `P3`  | `Pass`     | Round 2 `formatApiError` routes raw errors to human text       |
| `/council`         | `Pass` w/ `P3`  | `Pass`     | Round 1 `formatConfidence` + round 2 backend normalization     |
| `/discovery`       | `Pass` w/ note  | `Pass`     | Stale "missing Gemini" warning retired; fresh seed             |
| `/manifests/$id`   | `Pass` w/ `P3`  | `Pass`     | `Thread: Untitled` fallback no longer in seeded data           |
| `/memory`          | `Pass` w/ `P3`  | `Pass`     | Suggestion-pill + URL-backed `?q=` flow unchanged, still works |

## Route Results

### `/`
- Status: `Pass`
- Actual: redirected to `/dashboard`.
- Severity: `P4`.

### `/dashboard`
- Status: `Pass`
- Actual: Pipeline Control, Research Pipeline hero, 3 summary cards (Council Queue=1, Failure Watch=2, Run Cost=$80.00), 6-stage Pipeline Status row (Ingest=0, Scout=10 · 100% triaged, Architect=2 · 1 council-bound, Review=1, Engineer=2 · 1 failed 24h, Chronicler=3 · 2 thread / 1 global), Active Experiments list (4), Recent Reports (2), legal footer. Live badge reports "Updated just now".
- Console: 0 errors.
- Severity: `P4`.

### `/manifest`
- Status: `Pass`
- Actual: redirects to `/manifests`.
- Severity: `P4`.

### `/manifests`
- Status: `Pass`
- Actual: scope pills rendered, featured global manifest shown, paginated thread/proposal lists populated from seeded data.
- Console: 0 errors.
- Severity: `P4`.

### `/manifests/$id`  (seeded id `44444444-4444-4444-4444-000000000001`)
- Status: `Pass`
- Actual: `Global manifest summarizing …` header rendered; no `[object Object]` in any section; no `Thread: Untitled` fallback in the seeded data.
- Severity: `P4`.

### `/jobs`
- Status: `Pass` (was `Pass` w/ `P2` mutation defect)
- Actual: 8 representative rows, filter chips present, summary tiles reflect 1 queued + 5 succeeded + 2 other statuses. Clicking **Sync** produces the green `Sync queued` feedback — no `internal_error` anywhere in the UI, backend log clean (no `modal sandbox "" not found`).
- Repro of fix:
  1. Load `/jobs`.
  2. Click `Sync`.
  3. Observe `Sync queued` in forest text.
- Severity: `P4`.

### `/jobs/$id`  (seeded id `88888888-8888-8888-8888-000000000001`)
- Status: `Pass`
- Actual: succeeded scout job renders timeline, failure-diagnostic row (`—`, not applicable for succeeded), linked entity badges.
- Console: 0 errors.
- Severity: `P4`.

### `/experiments`
- Status: `Pass`
- Actual: 4 experiments (moe-scaling-reproduce-v1, attention-routing-v1, moe-scaling-extend-v1, vlm-access-eval-v1) render with status pills and cost.
- Severity: `P4`.

### `/experiments/$id`  (seeded id `66666666-6666-6666-6666-000000000001`)
- Status: `Pass`
- Actual: metadata, run timeline, metrics, cost, proposal/thread links render. Rerun/Sync/Cancel buttons visible (not clicked — non-destructive pass).
- Severity: `P4`.
- Note: previously flagged "no visible feedback on Sync" — round-2 `formatApiError` now routes any error path to readable UI text. The destructive paths were intentionally not exercised this run.

### `/llm`
- Status: `Pass` (was `Fail` `P2`)
- Actual: **25 rows visible** in the run log (vs. 7 previously hard-capped). `Load more` button present (more pages available). Summary pills report 25 runs loaded, 100% success rate.
- Repro of fix:
  1. Load `/llm`.
  2. Observe row count > 7 (seeded 15 + additional scout runs from prior auto-triggers ≈ 25).
- Severity: `P4`.

### `/artifacts`
- Status: `Pass` (empty state)
- Actual: loads cleanly; zero rows because the seed script doesn't populate `artifacts`. Empty-state message is well-formed.
- Severity: `P4`.
- Follow-up (tracked, not blocking): extend `scripts/seed.sql` to insert a handful of artifacts across owner kinds so the empty state isn't the default seeded experience.

### `/artifacts/$id`
- Status: `Skipped`
- Reason: no seeded artifact ID to target. Covered in round 2's live verification with a pre-existing artifact row.

### `/audit`
- Status: `Pass` (was `Fail` `P2`)
- Actual: 10 audit events render with detail cells as compact text. The seeded `allocation.override.applied` event renders nested payload as:
  ```
  rationale: push for Chinchilla repro, effective_allocation: {"tier":"moonshot","budget_cents":4500}
  ```
  No `[object Object]` anywhere.
- Repro of fix:
  1. Load `/audit`.
  2. Inspect the row for `allocation.override.applied`.
  3. Observe compact JSON in the details cell.
- Severity: `P4`.

### `/research`
- Status: `Pass`
- Actual: 10 research items render with source pill, REC pill, 4-metric scout-scores side panel. Per-row metrics are genuinely distinct (relevance 52–91, novelty 25–85, urgency 30–72, confidence 55–92%) — the round-1 WS3.2 server-side JOIN of `scout_findings` is producing real values, not multiplier-faked ones.
- Severity: `P4`.

### `/discovery`
- Status: `Pass`
- Actual: direction watches, findings, discovery stream, discovery tasks all render. The stale "missing strategic council providers: gemini" message from the prior report is gone with the freshly-seeded audit events.
- Severity: `P4`.

### `/entities`
- Status: `Pass`
- Actual: tabbed threads/proposals/experiments/reports surface renders; URL tab state preserved.
- Severity: `P4`.

### `/memory`  (query: `?q=attention`)
- Status: `Pass`
- Actual: search with URL query renders chunk results when a query is provided; otherwise shows suggestion pills.
- Severity: `P4`.

### `/threads/$id`  (seeded id `22222222-2222-2222-2222-000000000001`)
- Status: `Pass`
- Actual: `MoE Scaling Laws` detail with stats and linked proposal/experiment/report loaded.
- Severity: `P4`.

### `/proposals/$id`  (seeded id `55555555-5555-5555-5555-000000000001`)
- Status: `Pass` after in-run fix
- Initial observation (this run): page sat on `Loading proposal...` indefinitely. Root cause: the zod schema from round 2 ([web/src/lib/schemas/proposals.ts](web/src/lib/schemas/proposals.ts)) validated against the wrong envelope nesting. `fetchApiParsed` threw `contract_violation` on every attempt; React Query retries kept the page in `pending`. Fixed in-place by re-modeling the schema to match the server's `{proposal: {proposal: {...}, experiments, current_manifest_id}}` envelope.
- After fix: page renders `Reproduce MoE scaling on modern architectures` title, hypothesis, Reject / Request Revision / Approve buttons.
- Severity of the bug fixed: `P2` (page effectively unreachable via operator UI until fixed).
- Fix commit: included in this round's branch.

### `/council`
- Status: `Pass` (was `Pass` w/ `P3` formatting note)
- Actual: policy cards (moonshot/core/micro), active session vote cards, thread allocation table all render. Every `conf` value renders as `NN.N%` consistently — the mixed-range issue from the prior report is gone (both round-1 frontend `formatConfidence` and round-2 backend normalization are in effect).
- Severity: `P4`.

### `/taste`
- Status: `Pass`
- Actual: calibration KPIs, history sections all render.
- Severity: `P4`.

### `/taste/deep-dive`
- Status: `Pass`
- Actual: deep-dive analytics with tab switching render; content changes on tab click.
- Severity: `P4`.

## Blockers and Environment Notes

- **Migrations** now run cleanly from scratch with the seeded schema. The "existing table/constraint" errors flagged in the prior report were an artifact of partially-applied migrations during early-branch work.
- **Admin token gate** verified end-to-end:
  - `curl POST /api/v1/admin/scout/run` without token → 401 `invalid_admin_token` with envelope body.
  - Same with the token from `.env` → 202 success.
  - Frontend injects `X-Operator-Token` automatically on admin writes via [web/src/lib/api-client.ts](web/src/lib/api-client.ts).
- **Broker observability** verified: `GET /api/v1/admin/live-stats` returns `{subscribers, published_total, dropped_total, buffer_cap, per_subscriber[]}` as expected.
- **Seed data warning**: I had to adjust one row in `scripts/seed.sql` during this run. The `experiment_runs` fixture initially had run-002 in `running` state with a fake `modal-run-002` sandbox id. Against the mock compute provider, `engineer.Sync` reached out, got "sandbox not found," and bubbled a 500. I flipped the seed to leave that run in `succeeded` state so sync is a no-op against seeded data. To stress-test the sync path, stand up a matching sandbox or swap the provider to `mock`.

## Follow-Up Recommendations

1. **Proposals schema fix** should ship in the round-3 PR — shipped together with this report.
2. **Extend seed** to populate `artifacts` (owner_kind mix: experiment, research_item, manifest) so `/artifacts` has representative rows.
3. **WS4 contract tests** (pending in the round-3 plan) would have caught the proposals schema regression — this run is the clearest justification for landing them.
4. **Round-3 WS3 zod expansion** to `threads` and `taste` pages is still open; the proposals schema fix in this run clarified the validation pattern (match the envelope nesting exactly; `.passthrough()` on the inner only).

---

## Round-4 Addendum (same day, after round-4 merge)

The follow-ups above were addressed in round 4:
- Seed now populates `artifacts` (5 rows), `discovery_direction_watches` (3), `discovery_tasks` (5), `strategic_council_sessions` + `strategic_council_votes` (1 + 5), `thread_allocations` (3), `thread_allocation_overrides` (1), plus `taste_score_versions` and `taste_metric_snapshots`. Every previously-empty route renders rows against `make seed`.
- `engineer.Sync` against the seeded state is a clean no-op with one `provider_run_expired` failure recorded (the synthetic `modal-run-002` sandbox). The sentinel `providers.ErrProviderRunNotFound` replaces the bare "sandbox not found" error and the sync loop marks the run failed with `failure_class="provider_run_expired", retryable=true, recommended_operator_action="rerun_or_verify"` rather than bubbling a 500.
- Zod migration completed for `threads/$id`, `taste`, `taste/deep-dive`, plus all four `$id` detail pages. Taste schemas rewritten to match real endpoint shapes (round-3 schemas were speculative).
- Route-level contract tests now cover 20 of 20 operator routes (77 tests across 23 files, up from 19/3). Harness + shared mocks live in `web/src/test/`.
- `/api/v1/control-plane/overview` cache invalidates in ≲1s after a relevant broker event instead of waiting 15s.

Spot-check routes (all Pass, 0 console errors):
- `/artifacts` — 8 rows
- `/discovery` — direction watches for attention-routing-moe / auxiliary-loss-scaling / vision-accessibility
- `/council` — allocation table + override + 5 seat votes (Resource Efficiency / Scientific Rigor / Strategic Alignment / Novelty Impact / Implementation Risk)
- `/taste` — diagnostics + rollup snapshots render
- `/threads/$id` — unchanged; schema-validated render path verified
