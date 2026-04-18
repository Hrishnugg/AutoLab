# Build 5B Designer / Developer Handoff

This is the compact handoff for Build 5B.

It combines:
- the practical frontend contract freeze
- the Paper design review
- the screen audit and implementation sequencing

Use this as the primary Build 5B working doc.

Source notes:
- `build5b-frontend-contract-freeze.md`
- `build5b-paper-design-review.md`
- `build5b-ui-screen-audit.md`

Generated: 2026-04-05

## Readout

Build 5A is ready enough that the Build 5B screen set can be treated as stable.

The current Paper direction is strong and coherent. The main remaining work is implementation discipline, not product-definition churn. Remaining backend changes should be additive convenience fields rather than structural changes to the IA or page model.

## Freeze Summary

Safe to freeze now:
- page set
- navigation and grouping
- list versus detail relationships
- primary filter bar shapes
- operator action placement
- empty states
- canonical operator tables and feeds

Still soft:
- auth and RBAC
- actor identity semantics in audit records
- richer audit storytelling beyond generic `human/system/workflow`
- additive filters on some older non-cursor endpoints
- additive badges, counts, and helper summary fields

## Canonical Operator Surfaces

Treat these as the backbone of the operator product:

- `GET /api/v1/control-plane/overview`
- `GET /api/v1/jobs`
- `GET /api/v1/jobs/{id}`
- `GET /api/v1/llm-runs`
- `GET /api/v1/llm-runs/{id}`
- `GET /api/v1/prompt-versions`
- `GET /api/v1/artifacts`
- `GET /api/v1/artifacts/{id}`
- `GET /api/v1/artifacts/{id}/content`
- `GET /api/v1/audit-events`

Design implication:
- `jobs`, `llm-runs`, `artifacts`, and `audit-events` should feel like first-class operator tables.
- `proposals`, `reports`, and some discovery views are supporting views, not the deepest inspection primitives.

## Global UX Watch Items

- Contrast is the biggest visual risk. Secondary labels and small metadata are elegant but close to the floor for long sessions.
- Dense tables need explicit interaction states in implementation: hover, selected row, drill-in affordance, and keyboard focus.
- Several screens are composition-heavy. They are not blocked by missing backend work, but they are not simple 1-endpoint renders either.
- Empty states matter. Fresh labs can legitimately show no experiments, no artifacts, and no audit history.

## Screen Registry

### 1. Pipeline Dashboard v2

- Purpose: top-level operator overview
- Primary endpoints:
  - `GET /api/v1/control-plane/overview`
- Supporting data:
  - likely lightweight pulls from experiments and reports depending on implementation
- Primary filters: none required at the screen level
- Primary actions: navigation to downstream operational views
- Difficulty: hard
- Keep:
  - the stage belt
  - the active experiments and recent reports split
- Watch:
  - the current design is visually serene, so failures and operational urgency need strong emphasis
- Notes:
  - `overview` is stable, but this screen behaves like a composed dashboard rather than a strict single-payload screen

### 2. Proposal Review v2

- Purpose: proposal decisioning, review inspection, escalation resolution
- Primary endpoints:
  - `GET /api/v1/proposals/{id}`
  - `GET /api/v1/proposal-reviews`
  - `GET /api/v1/council/escalations`
  - `GET /api/v1/council/votes`
- Filters:
  - proposal context plus `proposal_id`, `status` on escalation/vote lists
- Primary actions:
  - `POST /api/v1/admin/proposals/{id}/approve`
  - `POST /api/v1/admin/council/escalations/{id}/resolve`
- Difficulty: hard
- Keep:
  - the three-review-card structure
  - the escalation block
- Watch:
  - the action controls may need firmer interaction language for high-stakes decisions
- Notes:
  - this screen is fully supported by the backend, but it is a multi-surface composition rather than a single-detail render

### 3. Experiment Detail v2

- Purpose: experiment monitoring and operator intervention
- Primary endpoints:
  - `GET /api/v1/experiments/{id}`
- Supporting list endpoint:
  - `GET /api/v1/experiments`
- Filters on list view:
  - `status`
  - `provider_name`
  - `proposal_id`
  - `thread_id`
  - `latest_run_status`
  - `failure_class`
- Primary actions:
  - `POST /api/v1/experiments/{id}/rerun`
  - `POST /api/v1/experiments/{id}/pause`
  - `POST /api/v1/experiments/{id}/cancel`
- Difficulty: easy
- Keep:
  - run progression strip
  - metrics/cost/controls layout
- Watch:
  - small run annotations and failure copy legibility

### 4. Thread Overview v2

- Purpose: thread narrative, lineage, planning, and operational context
- Primary endpoints:
  - `GET /api/v1/threads/{id}`
  - `GET /api/v1/threads/{id}/programs`
  - `GET /api/v1/threads/{id}/backlog`
  - `GET /api/v1/threads/{id}/manifest`
- Supporting list endpoint:
  - `GET /api/v1/threads`
- Filters on thread list:
  - `status`
  - `dispatch_policy`
  - `portfolio_tier`
- Filters on backlog:
  - `status`
  - `kind`
- Primary actions:
  - `PUT /api/v1/admin/allocations/threads/{id}/override`
  - `DELETE /api/v1/admin/allocations/threads/{id}/override`
  - `POST /api/v1/admin/threads/{id}/replan`
- Difficulty: hard
- Keep:
  - lineage map
  - latest report summary
- Watch:
  - connector density
  - small lineage labels
- Notes:
  - strongest narrative screen, but easiest one to under-power if rendered too literally from raw data

### 5. Research Item Feed v2

- Purpose: intake and scout-facing research review
- Primary endpoints:
  - `GET /api/v1/research-items`
- Filters:
  - `status`
  - `kind`
  - `domain`
  - `source`
  - `limit`
- Primary actions:
  - navigation into discovery/proposal workflows
  - optional future admin action: `POST /api/v1/admin/research-items/{id}/hydrate-full-text`
- Difficulty: easy
- Keep:
  - editorial list layout
  - right-rail score cards
- Watch:
  - left-right eye travel on long scans

### 6. Memory Search v2

- Purpose: semantic recall across reports and memory chunks
- Primary endpoints:
  - `GET /api/v1/memory/search?q=...`
- Filters:
  - query string plus result-type toggles in UI
- Primary actions:
  - search and drill into source entities
- Difficulty: easy
- Keep:
  - chunk/report split
  - similarity score treatment
- Watch:
  - expansion behavior for long bodies

### 7. LLM Observability v2

- Purpose: model trace inspection and prompt lineage
- Primary endpoints:
  - `GET /api/v1/llm-runs`
  - `GET /api/v1/llm-runs/{id}`
  - `GET /api/v1/prompt-versions`
- Filters on runs:
  - `cursor`
  - `limit`
  - `model_provider`
  - `model_name`
  - `status`
  - `prompt_role`
  - `workflow_kind`
- Filters on prompt versions:
  - `cursor`
  - `limit`
  - `role`
  - `status`
  - `name`
- Primary actions:
  - read-only first
- Difficulty: medium
- Keep:
  - stats header
  - role summaries above the trace table
- Watch:
  - long model names and token counts at narrower widths
- Notes:
  - the table is direct; the KPI/header layer is frontend aggregation

### 8. Manifest Viewer v2

- Purpose: working-memory and narrative context inspection
- Primary endpoints:
  - `GET /api/v1/manifests/current`
  - `GET /api/v1/manifests/{id}`
  - `GET /api/v1/threads/{id}/manifest`
  - `GET /api/v1/proposals/{id}/manifest`
- Primary actions:
  - mostly read-only
  - optional system action placement for `POST /api/v1/admin/manifests/rebuild`
- Difficulty: medium
- Keep:
  - large narrative block
  - structured sections below it
- Watch:
  - long line lengths in the main body

### 9. Taste Analytics v2

- Purpose: score calibration, backtests, convergence, and consistency tracking
- Primary endpoints:
  - `GET /api/v1/taste/diagnostics`
  - `GET /api/v1/taste/backtests`
  - `GET /api/v1/taste/convergence`
  - `GET /api/v1/taste/internal-consistency`
- Supporting endpoints:
  - `GET /api/v1/taste/metrics`
  - `GET /api/v1/taste/outcomes`
  - `GET /api/v1/taste/threads`
  - `GET /api/v1/taste/portfolio`
- Common filters:
  - `version_id`
  - optional entity filters depending on subview
- Primary actions:
  - `POST /api/v1/admin/taste/backtest`
  - `POST /api/v1/admin/taste/compare`
  - `POST /api/v1/admin/taste/convergence/run`
  - `POST /api/v1/admin/taste/outcomes/backfill`
  - `POST /api/v1/admin/taste/internal-consistency/run`
- Difficulty: medium
- Keep:
  - calibration summary cards
  - split history/tracking tables
- Watch:
  - whether score coloring needs helper copy or a legend

### 10. Jobs / Workflow Queue v2

- Purpose: canonical workflow execution inspection
- Primary endpoints:
  - `GET /api/v1/jobs`
  - `GET /api/v1/jobs/{id}`
- Filters:
  - `cursor`
  - `limit`
  - `workflow_kind`
  - `status`
  - `target_kind`
  - `target_id`
  - `failure_class`
- Primary actions:
  - read-only queue inspection
  - possible action bar for system runs:
    - `POST /api/v1/admin/scout/run`
    - `POST /api/v1/admin/architect/run`
    - `POST /api/v1/admin/architect/threads/run`
    - `POST /api/v1/admin/review/run`
    - `POST /api/v1/admin/council/run`
    - `POST /api/v1/admin/engineer/dispatch`
    - `POST /api/v1/admin/engineer/sync`
    - `POST /api/v1/admin/chronicler/run`
- Difficulty: easy
- Keep:
  - status/kind filter bars
  - queue table
- Watch:
  - drill-in affordance on rows
- Notes:
  - one of the cleanest API-to-screen mappings in the system

### 11. Discovery Command Center v2

- Purpose: discovery stream, direction watch, scout findings, and task inspection
- Primary endpoints:
  - `GET /api/v1/discovery`
  - `GET /api/v1/discovery/directions`
  - `GET /api/v1/discovery/directions/{direction_key}`
  - `GET /api/v1/discovery/directions/{direction_key}/plans`
  - `GET /api/v1/discovery/plans/{id}`
  - `GET /api/v1/discovery/tasks`
  - `GET /api/v1/discovery/tasks/{id}`
  - `GET /api/v1/scout/findings`
  - `GET /api/v1/scout/evidence`
- Supporting endpoints:
  - `GET /api/v1/discovery/batches/{id}`
- Filters:
  - discovery stream: `source_workflow`, `entry_type`, `thread_id`, `proposal_id`, `experiment_run_id`
  - directions: `status`, `topic_shard`, `direction_key`
  - tasks: `batch_id`, `status`, `task_kind`, `target_kind`, `target_id`, `direction_key`
  - evidence: `research_item_id`, `discovery_task_id`, `source`, `topic_shard`
  - findings: `source`, `topic_shard`
- Primary actions:
  - `POST /api/v1/admin/discovery/sync`
  - `POST /api/v1/admin/discovery/directions/{direction_key}/status`
  - `POST /api/v1/admin/scout/run`
- Difficulty: hard
- Keep:
  - direction watches
  - findings
  - stream and task table on one page
- Watch:
  - cognitive load
- Notes:
  - strongest concept, heaviest composition load

### 12. Entity Lists Hub v2

- Purpose: consolidated navigation and inventory across top-level entities
- Primary endpoints:
  - `GET /api/v1/threads`
  - `GET /api/v1/proposals`
  - `GET /api/v1/experiments`
  - `GET /api/v1/reports`
- Primary filters:
  - threads: `status`, `dispatch_policy`, `portfolio_tier`
  - experiments: `status`, `provider_name`, `proposal_id`, `thread_id`, `latest_run_status`, `failure_class`
  - proposals and reports: lighter supporting filters
- Primary actions:
  - navigation to dedicated detail views
- Difficulty: medium
- Keep:
  - the tabbed inventory concept
- Watch:
  - redundancy with the dedicated entity pages
- Notes:
  - if scope tightens, this is the first screen to cut

### 13. Audit Trail v2

- Purpose: operator mutation history and system event tracing
- Primary endpoints:
  - `GET /api/v1/audit-events`
- Filters:
  - `cursor`
  - `limit`
  - `actor_kind`
  - `event_type`
  - `target_kind`
  - `target_id`
- Primary actions:
  - read-only first
  - optional adjacency to system actions such as:
    - `POST /api/v1/admin/manifests/rebuild`
    - `POST /api/v1/admin/memory/embed`
    - `POST /api/v1/admin/research-items/{id}/hydrate-full-text`
- Difficulty: easy
- Keep:
  - actor/event/target/details structure
- Watch:
  - filter depth and payload readability at higher volume

### 14. Strategic Council v2

- Purpose: portfolio governance, allocation state, and strategic resolution
- Primary endpoints:
  - `GET /api/v1/strategic-council/sessions`
  - `GET /api/v1/strategic-council/sessions/{id}`
  - `GET /api/v1/strategic-council/votes`
  - `GET /api/v1/allocations/threads`
  - `GET /api/v1/allocations/policy`
- Filters:
  - sessions: `session_kind`, `status`, `scope_kind`, `scope_ref`
  - votes: `session_id`, `round`
- Primary actions:
  - `POST /api/v1/admin/strategic-council/run`
  - `POST /api/v1/admin/strategic-council/sessions/{id}/resolve`
  - `POST /api/v1/admin/allocations/policy`
  - `PUT /api/v1/admin/allocations/threads/{id}/override`
  - `DELETE /api/v1/admin/allocations/threads/{id}/override`
  - `POST /api/v1/admin/threads/{id}/replan`
- Difficulty: medium
- Keep:
  - policy cards
  - recent session summary
  - allocation table
- Watch:
  - small metadata on reviewer/session cards
  - clarity of override actions

### 15. Artifacts Browser v2

- Purpose: artifact inventory, metadata inspection, and file retrieval
- Primary endpoints:
  - `GET /api/v1/artifacts`
  - `GET /api/v1/artifacts/{id}`
  - `GET /api/v1/artifacts/{id}/content`
- Filters:
  - `cursor`
  - `limit`
  - `owner_kind`
  - `owner_id`
  - `artifact_kind`
- Primary actions:
  - inspect metadata
  - fetch or preview content
- Difficulty: easy
- Keep:
  - the simple inventory-table approach
- Watch:
  - long content types and large file sizes in narrow columns
- Notes:
  - `content` is a binary fetch, not a JSON detail response

### 16. Taste Deep Dive v2

- Purpose: detailed comparative taste analysis and deep diagnostics
- Primary endpoints:
  - `GET /api/v1/taste/comparisons`
  - `GET /api/v1/taste/comparisons/{id}`
  - `GET /api/v1/taste/backtests/{id}`
  - `GET /api/v1/taste/metrics`
  - `GET /api/v1/taste/outcomes`
  - `GET /api/v1/taste/threads`
  - `GET /api/v1/taste/portfolio`
- Common filters:
  - `version_id`
  - optional `research_item_id`, `proposal_id`, `thread_id`
- Primary actions:
  - mostly read-only
  - optional entry points into taste admin runs
- Difficulty: medium if tabbed/lazy-loaded, hard if fully hydrated at load
- Keep:
  - tabbed analytical structure
  - comparative tables
- Watch:
  - whether this should remain one deep surface or break into lighter subviews

## Highest-Risk Screens

- `Discovery Command Center v2`
- `Thread Overview v2`
- `Strategic Council v2`
- `Taste Deep Dive v2`

These are the screens most likely to need thoughtful frontend synthesis rather than literal endpoint rendering.

## Lowest-Risk Screens

- `Jobs / Workflow Queue v2`
- `Artifacts Browser v2`
- `Audit Trail v2`
- `Research Item Feed v2`
- `Experiment Detail v2`

These are the best screens to use for validating the frontend shell, table system, detail patterns, and data-loading conventions.

## Recommended Build Order

1. `Jobs / Workflow Queue v2`
2. `Artifacts Browser v2`
3. `Audit Trail v2`
4. `Research Item Feed v2`
5. `Experiment Detail v2`
6. `Memory Search v2`
7. `LLM Observability v2`
8. `Manifest Viewer v2`
9. `Strategic Council v2`
10. `Entity Lists Hub v2`
11. `Taste Analytics v2`
12. `Pipeline Dashboard v2`
13. `Proposal Review v2`
14. `Thread Overview v2`
15. `Discovery Command Center v2`
16. `Taste Deep Dive v2`

Rationale:
- start with canonical operator tables and direct API fits
- establish list/detail and data-loading patterns early
- defer synthesis-heavy narrative and analytics pages until the frontend shell is proven

## Scope Guidance

- If scope tightens, cut `Entity Lists Hub v2` first.
- If implementation pressure rises, keep the hardest screens but reduce initial hydration requirements.
- Prefer progressive loading, tab-based fetches, and staged composition over trying to fully hydrate every dense screen on first load.

## Final Recommendation

Finalize the Paper direction and proceed into Build 5B implementation.

The page set is sound, the API fit is strong enough, and the remaining uncertainty is mostly about execution quality: visual contrast, table interaction states, and disciplined composition on the synthesis-heavy screens.
