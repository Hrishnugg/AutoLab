# AutoLab Frontend Audit (web/)

Scope: `web/` — Vite 8 + React 19 + TanStack Router/Query, Tailwind 4 glass UI. Read-only audit; no code changed. Findings cite `file:line`.

Headline: the shell is solid — one shared `LiveUpdatesProvider`, one `fetchApiParsed` zod boundary, one `ErrorBoundary` per route, and a full route tree. The two structural weaknesses are (1) the zod boundary is only used on ~15 of ~63 API call sites so most responses are still cast, and (2) several first-class backend surfaces (proposal approve/reject, admin `/metrics`, per-thread thread lists, reports list) either short-circuit into dead buttons or aren't exposed as pages.

## 1. Route coverage & UX gaps

Route tree (`web/src/router.tsx:44-231`): `dashboard`, `jobs` + `$jobId`, `experiments` + `$experimentId`, `engineer-sessions` + `$sessionId`, `artifacts` + `$artifactId`, `audit`, `research`, `discovery`, `entities`, `memory`, `llm`, `manifests` + `$manifestId`, `council`, `taste` + `taste/deep-dive`, `proposals/$proposalId` (detail only), `threads/$threadId` (detail only), `admin/tokens`, and a legacy `/manifest → /manifests` redirect.

Coverage of backend stages:
- Scout → **`/research`** and **`/discovery`** (`web/src/routes/research/index.tsx`, `web/src/routes/discovery/index.tsx`). No dedicated Scout screen; findings show inside Discovery.
- Architect → surfaced via **Entities Hub → Proposals** tab and **`/proposals/$proposalId`**; no proposal list route (must be reached via Entities).
- Reviewer / Council → **`/council`** (`web/src/routes/council/index.tsx`). Council escalations render inside the proposal detail; there is no dedicated escalation queue page.
- Strategic Council → covered by `/council`.
- Engineer / Engineer v2 → **`/engineer-sessions`** + **`$sessionId`** (`web/src/routes/engineer-sessions/*`), plus experiment detail dispatch controls (`$experimentId.tsx:195-209`).
- Chronicler / Reports → **no dedicated `/reports` list or detail route**. Dashboard shows 3 reports (`dashboard/index.tsx:64-66`) and Entities Hub has a Reports tab (`entities/index.tsx:379-427`) but there is no way to open a report; the tab renders unclickable rows (`entities/index.tsx:402-415`).
- Manifests → **`/manifests`** + **`$manifestId`**.
- Memory → **`/memory`** (`memory/index.tsx`).
- Sessions (engineer) → present.
- Tokens → **`/admin/tokens`** (`admin-tokens/index.tsx`) — but not linked from the nav (`components/layout/nav-bar.tsx:21-52`); operators can only reach it by URL.
- Audits → **`/audit`**; rows are non-interactive (no drilldown link).
- Metrics dashboard — **missing**. `web/src/lib/schemas/metrics.ts:13` defines `ControlPlaneMetricsSchema` (queue depth, LLM token windows, per-provider latency percentiles, cost windows, critic revise rate) but no page consumes `/api/v1/admin/metrics`. Test file `web/src/lib/schemas/metrics.test.ts` exercises the schema only. `/admin/live-stats` is likewise unused.
- Overview / Pipeline → **`/dashboard`** (`dashboard/index.tsx`).

Broken / non-functional UI surfaces:
- `web/src/routes/proposals/index.tsx:365-374` — the Approve / Reject / Request Revision buttons have **no `onClick`**, no mutation, no `formAction`. `grep -n onClick web/src/routes/proposals/index.tsx` returns nothing. This is the flagship human-in-the-loop screen and it is a dead facade.
- `web/src/routes/research/index.tsx:120-127` — the "Search papers…" affordance is a **span, not an input**. It looks like search, does nothing.
- `web/src/routes/audit/index.tsx:112-135` — audit rows have no link to the referenced target (workflow, proposal, experiment). All navigation dead-ends.
- `web/src/routes/llm/index.tsx:286-312` — LLM run rows have no drilldown to prompt/response even though the backend exposes `/api/v1/llm-runs/{id}`. `truncateMs` is fine but users can't inspect a failure.
- Admin token nav item — issued page exists (`admin-tokens/index.tsx`) but `NAV_GROUPS` doesn't list it (`nav-bar.tsx:21-52`).
- `formatReportTitle`, `getReportTag` in `dashboard/index.tsx:359-369` are declared and unused.

## 2. API integration hygiene

- The zod boundary (`web/src/lib/api-client.ts:148-163`) exists and is correct, but is used on **only 15 of 63 non-test API call sites** (`grep fetchApiParsed`). Widely-used pages like the dashboard, entities hub, taste analytics, discovery, LLM observability, research feed, and council still call `fetchApi<T>` with a hand-written generic, so a shape drift on those endpoints produces a runtime `TypeError` deep inside the render rather than a `contract_violation` at the boundary. Examples:
  - `dashboard/index.tsx:56,61,66` — `fetchApi<{ overview: ControlPlaneOverview }>('/api/v1/control-plane/overview')` even though `ControlPlaneOverviewSchema` exists in `lib/schemas/overview.ts:3-51`.
  - `council/index.tsx:68,73,78,83,88,101,108` — every query is unvalidated.
  - `taste/index.tsx:118,124,131`, `taste/deep-dive.tsx:303-319`, `research/index.tsx:76-81`, `entities/index.tsx:67-82`, `experiments/index.tsx:55`, `discovery/index.tsx:142-165`, `llm/index.tsx:109`, `memory/index.tsx:36`.
- Admin-token header handling is correct: `api-client.ts:10-38, 79-85` sends `X-Operator-Token` on any `/admin/*` path plus experiment `cancel|pause|rerun`, with dev warnings when `VITE_OPERATOR_TOKEN` is missing or a 401 comes back. Good.
- Error envelope decoding (`api-client.ts:93-108`) handles the new `{code,message,error}` shape and falls back gracefully; `formatApiError` maps a small allowlist (`format.ts:84-108`).
- `fetchApiParsed` throws `code:'contract_violation'` and `formatApiError` maps it (`format.ts:89`). Consistent.
- Endpoint envelope shapes are inconsistent: proposal detail is `{ proposal: { proposal: {...} } }` (double-nested — see `proposals/index.tsx:167-176`, `experiments/$experimentId.tsx:116`, `council/index.tsx:32-40`); thread detail is `{ thread: { thread: {...} } }` (`experiments/$experimentId.tsx:122`, `dashboard/index.tsx:21-29`). The zod schema at `lib/schemas/proposals.ts:33-42` wraps it correctly, but seven other call sites re-type this shape by hand. Consolidating on schema-backed hooks (as done in `lib/use-engineer-session.ts`) would eliminate the duplication.

## 3. Live updates

- `useLiveSubscription` is used on 18 pages (`grep useLiveSubscription`), consistent shape: `topics + queryKeys + fallbackIntervalMs`. Coverage looks near-complete.
- Provider correctness (`web/src/lib/live-updates.tsx`) is careful and tested (`lib/live-updates.test.tsx`): visibility-buffering, exponential backoff with jitter, per-registration throttling, invalidate-on-reconnect, and dev warnings when a caller passes empty `topics`/`queryKeys` (`live-updates.tsx:413-420`). Solid.
- Two small gaps:
  - `LiveBadge` shows `formatLastUpdate(lastUpdateAt)` but only re-renders on context change, so "just now / 1m ago" is stale between events (`components/ui/live-badge.tsx:44-49`). A 30s tick or `useSyncExternalStore` would fix it.
  - Engineer session detail (`routes/engineer-sessions/$sessionId.tsx`) uses only `refetchInterval` polling; no `useLiveSubscription`, so critic reviews and tool calls don't invalidate on the `engineer-sessions` or `iterations` broker topics if those exist. All other detail pages subscribe.
- Cache-invalidation choreography: mutations correctly invalidate related keys (see `experiments/$experimentId.tsx:185-193` and `council/index.tsx:137-146`).

## 4. Type safety

- No raw `any` in application code (`grep ': any\\b' src/` returns nothing).
- Non-null assertions are limited to five call sites and are safe with `enabled: Boolean(...)` gating: `experiments/$experimentId.tsx:116,122` (`exp!.proposal_id / thread_id`), `council/index.tsx:101,108` (`latestSession!`), and `main.tsx:22` (`document.getElementById('root')!`).
- Casts through `as Record<string, unknown>` recur across five routes (`proposals/index.tsx:26`, `threads/index.tsx:19`, `manifests/$manifestId.tsx:12`, `taste/index.tsx:16`, `taste/deep-dive.tsx:56`) plus a chain `(manifestData?.manifest.payload as unknown)` in `proposals/index.tsx:240`. These are defensive when the payload really is `Record<string, unknown>`, but they duplicate the same asRecord/readString/readNumber helper in each file — a shared module would remove ~40 lines of drift-prone code.
- Enum casts through `as JobStatus` appear in four rows for status-dot rendering (`llm/index.tsx:289`, `experiments/index.tsx:144`, `entities/index.tsx:357`, `dashboard/index.tsx:273`); each could be narrowed at the schema layer.
- `entities/index.tsx:59` — `(search.tab as EntityTab)` casts a value the router already validated via `EntitiesSearchSchema.tab` (`lib/schemas/search.ts:118-120`), so the cast is redundant but not unsafe.

## 5. State management

- Global defaults (`main.tsx:13-20`): `staleTime: 30_000`, `refetchOnWindowFocus: true`, and no `gcTime` override (relies on TanStack Query's 5-minute default). Reasonable.
- No `retry: false` at the client, so failed reads retry 3× by default. For the many diagnostic endpoints this is fine; for the 501 handled in `discovery/index.tsx:158-168` it correctly opts out via `retry: false`.
- Refetch intervals are used correctly: engineer session polls every 5s only while running (`use-engineer-session.ts:36,68`), experiment detail sets `fallbackIntervalMs` conditional on `ACTIVE_RUN_STATUSES.has(...)` (`experiments/$experimentId.tsx:110`).
- Mutation invalidations are consistent — see `jobs/index.tsx:245-248`, `council/index.tsx:137-146`, `admin-tokens/index.tsx:49,56`. The admin tokens page uses `useMutation` idiomatically; the experiment detail page uses `useState` + `postApi` directly (`experiments/$experimentId.tsx:195-209`). Both work; the mutation-hook path would carry error-state and `isPending` for free.
- The dashboard fires **`useQueries` over an unbounded input** (`dashboard/index.tsx:74-88`) — one detail query per experiment (5) and one thread query per report (3) — just to fetch `cost_cents` and `slug`. That's 8 extra roundtrips on page load; the backend `/experiments` list already emits `latest_run_status` and should also emit cost + slug, or the frontend could join in memory.

## 6. Accessibility & UX quality

- Focus/keyboard: div-as-button rows are consistently wired (`role="button"` + `tabIndex={0}` + Enter/Space handlers) in `jobs/index.tsx:343-355`, `dashboard/index.tsx:259-272`, `artifacts/index.tsx:164-173`. Three routes only handle Enter (missing Space): `entities/index.tsx:216-218,290-292,354`, `experiments/index.tsx:137-140`.
- `<label>` / `htmlFor` — only three occurrences in the app (`grep -c label htmlFor` = 3). Every filter `<select>` in `llm/index.tsx:420-450` and `audit/index.tsx:236-259` is unlabeled; screen readers get no context. `FilterField` in `council/index.tsx:741-750` uses `<label>` properly.
- `aria-label` used in 5 spots (`nav-bar.tsx:105`, `jobs/index.tsx:346`, `admin-tokens/index.tsx:140`, `dashboard/index.tsx:270`, `artifacts/index.tsx:165`) — every other clickable row lacks one.
- `aria-live` / `role="alert"` / `role="status"` — zero uses across `src/`. Action feedback banners (`jobs/index.tsx:398-402`, `council/index.tsx:413-418`, `experiments/$experimentId.tsx:*`) render into an ordinary `<p>`, so success/failure of mutations is invisible to screen readers.
- Buttons without an explicit `type` — three in `memory/index.tsx` (`71, 143, 170`), three in `proposals/index.tsx:365-374`, plus `TabPill` and `SectionLabel` etc. They aren't inside `<form>` elements, so the "defaults to submit" pitfall doesn't fire, but a lint rule would prevent regressions.
- Form validation: only two forms exist (admin-token issue, council allocation override). Both do basic client-side validation and both set inline error messaging (`council/index.tsx:169-184`, `admin-tokens/index.tsx:124-149`); neither traps focus or announces errors.
- Loading / empty / error states: consistent — every list route has all three, most via the shared `EmptyState` component (`components/ui/empty-state.tsx`).
- Glass-panel legibility: the design assumes light theme only (`globals.css:1-56`); no `prefers-color-scheme` rules and no dark theme. Text tokens like `--color-text-muted: #9A9A9A` on `bg-white/44` on `--color-sage: #D5E8D0` are borderline for WCAG AA at the very small tracking sizes used throughout. Not a bug, but worth measuring.

## 7. Testing

- 21 route/`.test.tsx` files under `web/src/routes/` plus `lib/format.test.ts`, `lib/live-updates.test.tsx`, `lib/schemas/engineer.test.ts`, `lib/schemas/metrics.test.ts`.
- Test infrastructure (`web/src/test/mocks.ts`, `web/src/test/route-harness.tsx`) is well-factored: shared `routerMock`, `liveUpdatesMock`, `apiClientMock(state)`.
- Assertion strength is mixed:
  - Strong: `engineer-sessions.test.tsx` clicks through iteration switching, expands tool calls, verifies critic verdict text (10 `toBeDefined` assertions); `audit.test.tsx:52-53` asserts no `[object Object]` leaks; `dashboard.test.tsx:37-59` computes 80% triaged from data.
  - Smoke-only: `discovery.test.tsx:22,29,41`, `experiments/experiments.test.tsx`, `artifacts/*.test.tsx` (all zero `toBeDefined` calls — they only assert the component renders without throwing).
  - The api mock at `test/mocks.ts:53-55` returns `{ items: [] }` for every unhandled URL — a component that reads a required nested envelope (like `{ manifest: { payload: {...} } }`) gets undefined and the test silently passes. See `entities/entities.test.tsx` — the "Threads" tab render passes without any threads schema being met.
- No test exercises: the proposal Approve buttons (unsurprising — they're inert), the mutation error path in `council`, the `fetchApiParsed` `contract_violation` branch on a real route, or the WebSocket reconnect path in an integration test.
- No visual/regression tests; `web-e2e` (Playwright) exists per Makefile but the `e2e/` dir has 0 files listed by `ls -la web/`.

## 8. Build health & dependency freshness

- React 19.2.4, TanStack Query 5.96, TanStack Router 1.168, Zod 4.3.6, Tailwind 4.2, Vite 8.0, TypeScript ~6.0, Vitest 4.1 (`web/package.json:15-44`). All fresh (build date context is 2026-09-08 per CLAUDE.md).
- ESLint (`web/eslint.config.js`) enables `tseslint.configs.recommended`, `react-hooks/flat.recommended`, and `react-refresh/vite` — but **no accessibility plugin (`eslint-plugin-jsx-a11y`)**, which is why unlabeled inputs and role="button" gaps go unflagged.
- `tsconfig.app.json` isn't inspected here but `pnpm build` runs `tsc -b && vite build` so type-checks are enforced at CI.
- Legacy patterns: none — no class components (only `ErrorBoundaryImpl` which is required), no `defaultProps`, no `React.FC` prop types, no legacy context.

## 9. Client-side telemetry

- Wiring: `components/error-boundary.tsx:49-64` composes `queryClient.invalidateQueries()` + `reportClientError(error, {componentStack})` on `componentDidCatch` and mounts once at the route level in `RootLayout` (`root-layout.tsx:14`), keyed by pathname so a route change resets the boundary.
- `reportClientError` (`lib/telemetry.ts:18-53`) rate-limits to 1 post/second, POSTs to `/api/v1/client-errors`, swallows failures (dev logs only). Correct pattern.
- No non-error telemetry (page views, mutation latency, LLM inspection). Not necessarily needed.
- The single boundary is at the route root; there is no per-panel boundary. If the "Council Review" grid in `proposals/index.tsx:303-334` throws, the whole page falls back to the generic error card. For a control plane, more granular boundaries around each `glass-panel` would let one panel fail while others keep updating.

## 10. Top 5 recommendations (ranked)

1. **Wire up the proposal Approve / Reject / Request Revision buttons.** They are the primary human-in-the-loop step in the pipeline and today they're inert (`proposals/index.tsx:365-374` has no `onClick`). The backend endpoints and audit-attribution are already there; the frontend just needs `useMutation` calls with `X-Operator-Token`. Add a confirmation modal for Reject.
2. **Widen the zod boundary from ~24% to ~100%.** Convert every `fetchApi<T>` call in `dashboard`, `council`, `taste`, `taste/deep-dive`, `discovery`, `entities`, `experiments`, `research`, `memory`, `llm` and `manifests` to `fetchApiParsed(..., Schema)`. Most schemas already exist (`lib/schemas/*.ts`); the dashboard's `ControlPlaneOverviewSchema` in particular is defined and never used. Introduce a lint rule against bare `fetchApi<T>` outside `use-cursor-query`.
3. **Ship the metrics dashboard.** `ControlPlaneMetricsSchema` (`lib/schemas/metrics.ts`) is fully typed and has tests, `/api/v1/admin/metrics` is live per CLAUDE.md, but no page renders queue depth, per-provider p50/p95/p99 latency, or LLM token windows. This is the closest thing to an SRE dashboard and it's one route away.
4. **Fill in the missing consumer surfaces.** (a) `/reports` list + `/reports/$reportId` detail — chronicler output currently reaches operators only as a 3-item dashboard strip; (b) link each Audit-Trail row to its target (`/experiments/{target_id}`, `/proposals/{target_id}`, `/jobs/{target_id}`); (c) drilldown from an LLM run row into the full prompt/response; (d) remove the fake `<span>` "Search papers…" input in `research/index.tsx:120-127` or wire a real backend search; (e) add `/admin/tokens` to the nav bar (currently reachable only by URL).
5. **Raise the a11y and ErrorBoundary floors.** Add `eslint-plugin-jsx-a11y` and address the fallout — label every `<select>` in `llm/index.tsx` and `audit/index.tsx`, add `aria-label` to every div-as-button row, wrap action-feedback banners in `role="status"` so mutation success/failure is announced. Add per-panel ErrorBoundaries around the top-level `glass-panel`s so one screen quadrant failing doesn't blank the whole page.

## Also worth doing (lower impact)

- Fold `asRecord`/`readString`/`readNumber` (duplicated across 5 files) into a shared `lib/json-shape.ts`.
- Consolidate the doubly-nested `{ proposal: { proposal: … } }` and `{ thread: { thread: … } }` shapes behind schema-backed hooks like `useEngineerSessionsList`, so seven call sites stop re-typing the envelope by hand (`experiments/$experimentId.tsx:116-125`, `council/index.tsx:32-40`, `dashboard/index.tsx:21-29`).
- Make `LiveBadge` re-tick on a timer so the "Xs ago" label doesn't freeze between events (`components/ui/live-badge.tsx:44-49`).
- Replace the dashboard's per-experiment `useQueries` fan-out with a wider list endpoint or an in-memory join (`dashboard/index.tsx:74-88`) — 8 extra roundtrips per page load.
- Tighten the API mock helper in `test/mocks.ts:53-55` so unhandled URLs `throw` in tests instead of silently returning `{items:[]}`; this would expose the several "smoke-only" tests that assert nothing meaningful.
