# Build 5B UI Screen Audit & Gap Analysis

This document captures the complete audit of existing Paper designs against the full AutoLab API surface, identifies coverage gaps, and recommends additional screens.

Generated: 2026-04-02

---

## Existing Screens (9 total, v2 Sekiguchi Genetics)

### 1. Pipeline Dashboard
- **Artboard**: 4CV-0
- **Endpoints**: `GET /api/v1/control-plane/overview`
- **Shows**: Pipeline stage counts (Ingest → Scout → Architect → Review → Engineer → Chronicler), active experiments list (name, provider, status, cost), recent reports
- **Missing from overview**: The `ControlPlaneOverview` response contains 8 sub-structs (inbox, discovery, governance, experiments, cost, manifests, taste, failures) — only pipeline counts, experiments, and reports are shown. Governance queue depth, failure classifications, cost metrics, manifest state, and discovery status are not surfaced.

### 2. Research Item Feed
- **Artboard**: 4OT-0
- **Endpoints**: `GET /api/v1/research-items`
- **Shows**: Paper listings with source pill (arXiv, GitHub, HF), date, domain, status pill (propose, hydrate, watch, archive), description, scout scores (relevance, novelty, urgency, confidence). Source filter pills + recommendation filter pills + search.
- **Filters used**: `status`, `kind`, `domain`, `source`, `limit`

### 3. Proposal Review (detail)
- **Artboard**: 4H7-0
- **Endpoints**: `GET /api/v1/proposals/{id}`, `GET /api/v1/proposal-reviews`, `GET /api/v1/council/escalations`, `GET /api/v1/council/votes`
- **Shows**: Proposal detail with hypothesis, thread/source/cost/risk metadata, 3 reviewer columns (score + verdict + rationale + confidence + model), escalation panel with reason tags (disagreement, high_risk, high_cost, low_confidence), approve/reject/revise action buttons.
- **Mutations**: `POST /admin/proposals/{id}/approve`, `POST /admin/council/escalations/{id}/resolve`

### 4. Experiment Detail
- **Artboard**: 4JE-0
- **Endpoints**: `GET /api/v1/experiments/{id}`
- **Shows**: Experiment with runs timeline (status, provider, GPU, date, description), live metrics table (accuracy, loss, epochs, eval_f1, throughput, load_balance), cost tracker, pause/cancel/sync controls.
- **Mutations**: `POST /experiments/{id}/cancel`, `POST /experiments/{id}/pause`, `POST /experiments/{id}/rerun`

### 5. Thread Overview (detail)
- **Artboard**: 4M8-0
- **Endpoints**: `GET /api/v1/threads/{id}`, `GET /api/v1/threads/{id}/programs`
- **Shows**: Thread lineage flow (seed → related → proposals → experiments → reports), latest report summary, thread stats (items, proposals, experiments, reports, cost, owner).
- **Missing**: Thread backlog (`threads/{id}/backlog`), thread manifest (`threads/{id}/manifest`), program plan details (objectives, milestones, continue/stop criteria).

### 6. Memory Search
- **Artboard**: 4T9-0
- **Endpoints**: `GET /api/v1/memory/search?q=...`
- **Shows**: Search bar, chunk results (title, relevance score, content type + chunk index pills, chunk text body, item ID), report matches (title, summary, match strength bar, thread ID). Chunks/Reports toggle.

### 7. LLM Observability
- **Artboard**: 4VM-0
- **Endpoints**: `GET /api/v1/llm-runs`, `GET /api/v1/llm-runs/{id}`, `GET /api/v1/prompt-versions`
- **Shows**: Total runs hero stat, input/output token totals, success rate. Role/model/status/time-range filter pills. Prompt version cards per role (version, call count, avg latency). Run log table (status dot, role, model, tokens in/out, latency, time).
- **Filters used**: `cursor`, `limit`, `model_provider`, `model_name`, `status`, `prompt_role`, `workflow_kind`

### 8. Working Memory Manifest
- **Artboard**: 508-0
- **Endpoints**: `GET /api/v1/manifests/current`, `GET /api/v1/manifests/{id}`, `GET /api/v1/threads/{id}/manifest`, `GET /api/v1/proposals/{id}/manifest`
- **Shows**: Manifest summary (editorial long-form), scope nav (Global/Thread/Proposal), version + published time + status. Key facts (numbered), recent learnings (arrow-prefixed), risks (coral left border cards), open questions (italic with coral ?), next actions (cards with reference pills).

### 9. Taste Analytics
- **Artboard**: 532-0
- **Endpoints**: `GET /api/v1/taste/backtests`, `GET /api/v1/taste/convergence`, `GET /api/v1/taste/internal-consistency`, `GET /api/v1/taste/diagnostics`
- **Shows**: Headline metrics (hit rate, convergence count, hits/misses), scoring dimensions grid (Novelty, Bridging, Tractability, Impact, Community, Strategic Fit, Final Score, Confidence), backtest history table (version, N, hit rate, date), consistency tracking log (label, item, score, version, date).
- **Missing taste endpoints**: `taste/comparisons`, `taste/comparisons/{id}`, `taste/metrics`, `taste/outcomes`, `taste/threads`, `taste/portfolio`

---

## Complete Route Registry (85 routes)

### GET Endpoints (54 routes)

| # | Path | Designed? | Screen |
|---|------|-----------|--------|
| 1 | `/` | — | System |
| 2 | `/healthz` | — | System |
| 3 | `/readyz` | — | System |
| 4 | `/api/v1/control-plane/overview` | YES | Pipeline Dashboard |
| 5 | `/api/v1/research-items` | YES | Research Item Feed |
| 6 | `/api/v1/threads` | NO | — |
| 7 | `/api/v1/threads/{id}` | YES | Thread Overview |
| 8 | `/api/v1/threads/{id}/programs` | PARTIAL | Thread Overview (lineage only) |
| 9 | `/api/v1/threads/{id}/backlog` | NO | — |
| 10 | `/api/v1/threads/{id}/manifest` | YES | Manifest Viewer |
| 11 | `/api/v1/proposals` | NO | — |
| 12 | `/api/v1/proposals/{id}` | YES | Proposal Review |
| 13 | `/api/v1/proposals/{id}/manifest` | YES | Manifest Viewer |
| 14 | `/api/v1/reports` | NO | — |
| 15 | `/api/v1/proposal-reviews` | YES | Proposal Review |
| 16 | `/api/v1/experiments` | NO | — |
| 17 | `/api/v1/experiments/{id}` | YES | Experiment Detail |
| 18 | `/api/v1/discovery` | NO | — |
| 19 | `/api/v1/discovery/batches/{id}` | NO | — |
| 20 | `/api/v1/discovery/directions` | NO | — |
| 21 | `/api/v1/discovery/directions/{key}` | NO | — |
| 22 | `/api/v1/discovery/directions/{key}/plans` | NO | — |
| 23 | `/api/v1/discovery/plans/{id}` | NO | — |
| 24 | `/api/v1/discovery/tasks` | NO | — |
| 25 | `/api/v1/discovery/tasks/{id}` | NO | — |
| 26 | `/api/v1/scout/findings` | NO | — |
| 27 | `/api/v1/scout/evidence` | NO | — |
| 28 | `/api/v1/council/escalations` | YES | Proposal Review |
| 29 | `/api/v1/council/votes` | YES | Proposal Review |
| 30 | `/api/v1/strategic-council/sessions` | NO | — |
| 31 | `/api/v1/strategic-council/sessions/{id}` | NO | — |
| 32 | `/api/v1/strategic-council/votes` | NO | — |
| 33 | `/api/v1/allocations/threads` | NO | — |
| 34 | `/api/v1/allocations/policy` | NO | — |
| 35 | `/api/v1/jobs` | NO | — |
| 36 | `/api/v1/jobs/{id}` | NO | — |
| 37 | `/api/v1/llm-runs` | YES | LLM Observability |
| 38 | `/api/v1/llm-runs/{id}` | YES | LLM Observability |
| 39 | `/api/v1/prompt-versions` | YES | LLM Observability |
| 40 | `/api/v1/artifacts` | NO | — |
| 41 | `/api/v1/artifacts/{id}` | NO | — |
| 42 | `/api/v1/artifacts/{id}/content` | NO | — |
| 43 | `/api/v1/audit-events` | NO | — |
| 44 | `/api/v1/memory/search` | YES | Memory Search |
| 45 | `/api/v1/manifests/current` | YES | Manifest Viewer |
| 46 | `/api/v1/manifests/{id}` | YES | Manifest Viewer |
| 47 | `/api/v1/taste/diagnostics` | YES | Taste Analytics |
| 48 | `/api/v1/taste/backtests` | YES | Taste Analytics |
| 49 | `/api/v1/taste/backtests/{id}` | NO | — |
| 50 | `/api/v1/taste/comparisons` | NO | — |
| 51 | `/api/v1/taste/comparisons/{id}` | NO | — |
| 52 | `/api/v1/taste/metrics` | NO | — |
| 53 | `/api/v1/taste/convergence` | YES | Taste Analytics |
| 54 | `/api/v1/taste/internal-consistency` | YES | Taste Analytics |
| 55 | `/api/v1/taste/outcomes` | NO | — |
| 56 | `/api/v1/taste/threads` | NO | — |
| 57 | `/api/v1/taste/portfolio` | NO | — |

### POST/PUT/DELETE Mutation Endpoints (28 routes)

| # | Path | Designed? | Screen |
|---|------|-----------|--------|
| 1 | `POST /experiments/{id}/cancel` | YES | Experiment Detail |
| 2 | `POST /experiments/{id}/pause` | YES | Experiment Detail |
| 3 | `POST /experiments/{id}/rerun` | YES | Experiment Detail |
| 4 | `POST /admin/proposals/{id}/approve` | YES | Proposal Review |
| 5 | `POST /admin/council/escalations/{id}/resolve` | YES | Proposal Review |
| 6 | `POST /admin/ingest/arxiv` | NO | — |
| 7 | `POST /admin/discovery/sync` | NO | — |
| 8 | `POST /admin/discovery/directions/{key}/status` | NO | — |
| 9 | `POST /admin/scout/run` | NO | — |
| 10 | `POST /admin/architect/run` | NO | — |
| 11 | `POST /admin/architect/threads/run` | NO | — |
| 12 | `POST /admin/review/run` | NO | — |
| 13 | `POST /admin/council/run` | NO | — |
| 14 | `POST /admin/strategic-council/run` | NO | — |
| 15 | `POST /admin/strategic-council/sessions/{id}/resolve` | NO | — |
| 16 | `POST /admin/allocations/policy` | NO | — |
| 17 | `PUT /admin/allocations/threads/{id}/override` | NO | — |
| 18 | `DELETE /admin/allocations/threads/{id}/override` | NO | — |
| 19 | `POST /admin/threads/{id}/replan` | NO | — |
| 20 | `POST /admin/engineer/dispatch` | NO | — |
| 21 | `POST /admin/engineer/sync` | NO | — |
| 22 | `POST /admin/chronicler/run` | NO | — |
| 23 | `POST /admin/taste/backtest` | NO | — |
| 24 | `POST /admin/taste/compare` | NO | — |
| 25 | `POST /admin/taste/convergence/run` | NO | — |
| 26 | `POST /admin/taste/outcomes/backfill` | NO | — |
| 27 | `POST /admin/taste/internal-consistency/run` | NO | — |
| 28 | `POST /admin/manifests/rebuild` | NO | — |
| 29 | `POST /admin/memory/embed` | NO | — |
| 30 | `POST /admin/research-items/{id}/hydrate-full-text` | NO | — |

---

## Coverage Summary

- **GET endpoints designed**: 21 / 54 (39%)
- **Mutations designed**: 5 / 28 (18%)
- **Total designed**: 26 / 82 non-system routes (32%)

---

## Recommended Additional Screens

### Tier 1 — Must-Have

#### 10. Jobs / Workflow Queue
- **Priority**: Highest — the contract freeze marks `jobs` as a "canonical operator table"
- **Endpoints**: `GET /jobs`, `GET /jobs/{id}`
- **Data shape** (`WorkflowRunOperatorRecord`): id, workflow_kind (24 types), target_kind, target_id, status, attempt, input/output payloads, error, failure_class, failure_stage, retryable, recommended_operator_action, started_at, finished_at, target_label, linked_discovery_ids, linked_llm_run_ids, linked_experiment_ids, summary
- **Filters**: `cursor`, `limit`, `workflow_kind`, `status`, `target_kind`, `target_id`, `failure_class`
- **Design notes**: Paginated table with status dots, workflow_kind pills, target links, failure_class color coding. Job detail expansion showing payload inspection, linked entities, and operator action recommendation. Pipeline stage trigger buttons (ingest, scout, architect, review, council, engineer dispatch/sync, chronicler) could live here as a "Run Pipeline" action bar.
- **Admin actions housed here**: `admin/ingest/arxiv`, `admin/scout/run`, `admin/architect/run`, `admin/review/run`, `admin/council/run`, `admin/engineer/dispatch`, `admin/engineer/sync`, `admin/chronicler/run`
- **New endpoints covered**: 2 GET + 8 admin POST = 10

#### 11. Discovery Command Center
- **Priority**: High — 6+ database tables, 8 endpoints, zero design coverage
- **Endpoints**: `GET /discovery`, `GET /discovery/batches/{id}`, `GET /discovery/directions`, `GET /discovery/directions/{key}`, `GET /discovery/directions/{key}/plans`, `GET /discovery/plans/{id}`, `GET /discovery/tasks`, `GET /discovery/tasks/{id}`, `GET /scout/findings`, `GET /scout/evidence`
- **Data shapes**:
  - `DiscoveryEntry`: thread/proposal/experiment context, source_workflow (scout/architect/council/engineer/chronicler/human), entry_type (insight/dead_end/warning/anomaly/optimization/result), title, body
  - `DiscoveryDirectionWatch`: direction_key, topic_shard, summary, status (active/cooling_off/paused/dismissed), lead_research_item, strongest_recommendation/score/confidence, predicted_horizon_days, merged_count, support/agenda sources
  - `DiscoveryDirectionPlan`: plan_mode, planner_summary, baseline/generated/selected snapshots with candidates
  - `DiscoveryTask`: batch/parent task, task_kind (source_scan/corroborate/hydrate_paper/merge_candidate), status, priority, source, topic_shard, direction_key
  - `ScoutFinding`: recommendation (hydrate/propose/watch/archive), relevance/novelty/urgency/confidence scores
  - `ScoutEvidence`: per-observation evidence with full score breakdown across all taste dimensions
- **Design notes**: Three sections — (1) Discovery stream/feed showing latest entries from all workflows, (2) Direction Watch cards with status, topic shards, plans per direction, strongest signals, (3) Scout findings summary showing what the system is recommending before proposal creation. Discovery tasks table for debugging (batch status, evidence counts).
- **Admin actions**: `admin/discovery/sync`, `admin/discovery/directions/{key}/status`, `admin/scout/run`
- **New endpoints covered**: 10 GET + 3 admin POST = 13

#### 12. Entity Lists Hub (Threads + Proposals + Experiments)
- **Priority**: High — operators need navigable list views to reach the existing detail screens
- **Endpoints**: `GET /threads`, `GET /proposals`, `GET /experiments`, `GET /reports`
- **Data shapes**:
  - Thread list: id, slug, title, status (active/paused/stalled/completed/archived), priority, allocation (portfolio_tier, queue_priority, dispatch_policy, target_budget_cents, max_parallel_experiments)
  - Proposal list: id, thread_id, title, status (draft/under_review/revision_requested/council_required/human_gate_required/approved/rejected/scheduled/superseded/cancelled), approved_by, review_count
  - Experiment list: id, proposal_id, name, status (draft/queued/running/succeeded/failed/cancelled/paused), provider_name, latest_run_status, failure_class
  - Report list: id, thread_id, title, summary, status (draft/published/superseded)
- **Thread filters**: `status`, `dispatch_policy`, `portfolio_tier`, `limit`
- **Experiment filters**: `status`, `provider_name`, `proposal_id`, `thread_id`, `latest_run_status`, `failure_class`, `limit`
- **Design notes**: Tabbed or segmented view. Each entity row links to its existing detail screen. Thread rows show portfolio tier pill + dispatch policy. Proposal rows show council/review status. Experiment rows show failure class when failed.
- **New endpoints covered**: 4 GET

### Tier 2 — Should-Have

#### 13. Audit Trail
- **Priority**: Medium — contract freeze marks this as a "canonical operator table"
- **Endpoints**: `GET /audit-events`
- **Data shape** (`AuditEvent`): id, actor_kind (system/workflow/human/provider), actor_ref, event_type, target_kind, target_id, payload JSON, created_at
- **Filters**: `cursor`, `limit`, `actor_kind`, `event_type`, `target_kind`, `target_id`
- **Design notes**: Timeline-style log with actor/action/target grouping. Filter pills for actor kind and event type. Could include a "System Actions" panel housing admin triggers that don't belong elsewhere (`admin/manifests/rebuild`, `admin/memory/embed`, `admin/research-items/{id}/hydrate-full-text`).
- **New endpoints covered**: 1 GET + 3 admin POST = 4

#### 14. Strategic Council & Allocations
- **Priority**: Medium — portfolio governance, budget allocation
- **Endpoints**: `GET /strategic-council/sessions`, `GET /strategic-council/sessions/{id}`, `GET /strategic-council/votes`, `GET /allocations/threads`, `GET /allocations/policy`
- **Data shapes**:
  - `StrategicCouncilSession`: session_kind (thread_review/portfolio_review), scope_kind (thread/portfolio), status (7 states), current_round, summary, evidence, auto_applied_actions, human_gate_actions, final_recommendation
  - `StrategicCouncilVote`: seat_role, primary_axis, axis_scores JSON, recommendation, confidence, hard_veto, cross_axis_tensions, action_proposal
  - `ThreadAllocation`: portfolio_tier (moonshot/core/micro), queue_priority, dispatch_policy (eligible/hold), target_budget_cents, max_parallel_experiments
  - `PortfolioPolicy`: moonshot/core/micro target percentages, min_active_moonshots, tier_defaults
- **Admin actions**: `admin/strategic-council/run`, `admin/strategic-council/sessions/{id}/resolve`, `admin/allocations/policy`, `PUT/DELETE admin/allocations/threads/{id}/override`, `admin/threads/{id}/replan`
- **Design notes**: Three sections — (1) Active/recent strategic sessions with vote breakdown per round, (2) Thread allocation table with tier/priority/budget/policy columns, (3) Portfolio policy overview with tier distribution. Resolve action for human-gate sessions. Override controls for individual thread allocations.
- **New endpoints covered**: 5 GET + 6 admin mutations = 11

### Tier 3 — Nice-to-Have

#### 15. Artifacts Browser
- **Priority**: Low — useful but not critical for operator workflow
- **Endpoints**: `GET /artifacts`, `GET /artifacts/{id}`, `GET /artifacts/{id}/content`
- **Data shape** (`ArtifactRecord`): id, owner_kind (experiment_run/proposal/report/manifest/research_item), owner_id, artifact_kind (checkpoint/eval_log/figure/report_md/report_json/manifest/source_pdf/workspace_manifest/run_summary/metrics_json/stdout_log/stderr_log/patch_bundle), content_type, checksum, size_bytes, metadata
- **Filters**: `cursor`, `limit`, `owner_kind`, `owner_id`, `artifact_kind`
- **Design notes**: Filterable list with kind pills, size display, owner links. Preview/download for content endpoint.
- **New endpoints covered**: 3 GET

#### 16. Taste Deep Dive
- **Priority**: Low — expands existing Taste Analytics with remaining endpoints
- **Endpoints**: `GET /taste/comparisons`, `GET /taste/comparisons/{id}`, `GET /taste/metrics`, `GET /taste/outcomes`, `GET /taste/threads`, `GET /taste/portfolio`, `GET /taste/backtests/{id}`
- **Data shapes**:
  - `TasteComparisonRun`: baseline vs candidate version, source, cohort_hash, summary_metrics, winner
  - `TasteComparisonExample`: score_delta, confidence_delta, top_decile flags per version
  - `TasteOutcomeSignal`: citation_count, influence_score, derivative_repo/model_count, adoption_score, overall_outcome_score
  - `ThreadTasteRollup`: quality_score, calibration_confidence, outcome_momentum, evidence_breadth, allocation_hint
  - `TasteMetricSnapshot`: metric_kind (backtest/convergence/internal_consistency/rollup/portfolio), window_label, payload
- **Admin actions**: `admin/taste/compare`, `admin/taste/outcomes/backfill`
- **Design notes**: Could be tabs within existing Taste Analytics screen — Comparisons, Outcomes, Thread Rollups, Portfolio, Metrics Timeline.
- **New endpoints covered**: 7 GET + 2 admin POST = 9

---

## Coverage After All Recommended Screens

| Metric | Current (9 screens) | After Tier 1 (+3) | After Tier 2 (+2) | After Tier 3 (+2) |
|--------|---------------------|--------------------|--------------------|---------------------|
| GET endpoints | 21/54 (39%) | 37/54 (69%) | 43/54 (80%) | 53/54 (98%) |
| Mutations | 5/28 (18%) | 16/28 (57%) | 22/28 (79%) | 24/28 (86%) |
| Total | 26/82 (32%) | 53/82 (65%) | 65/82 (79%) | 77/82 (94%) |

The remaining ~6 undesigned mutations are low-frequency admin actions that can be placed as buttons on relevant screens (e.g., `admin/research-items/{id}/hydrate-full-text` on the Research Item Feed).

---

## Build Order Recommendation

| Order | Screen | Rationale |
|-------|--------|-----------|
| 10 | Jobs / Workflow Queue | Establishes table + filter + detail-expansion pattern for operator tables |
| 11 | Discovery Command Center | Largest uncovered domain, combines feed + cards + tasks table |
| 12 | Entity Lists Hub | Connects existing detail screens with navigable entry points |
| 13 | Audit Trail | Reuses table pattern from Jobs, adds timeline variant |
| 14 | Strategic Council & Allocations | Reuses vote cards from Proposal Review, adds policy/allocation tables |
| 15 | Artifacts Browser | Simple list + preview, lowest complexity |
| 16 | Taste Deep Dive | Extension of existing screen, can be tabs |

---

## Database Context

The system has **43 tables + 1 view** across these domains:

- **Research**: research_items, source_documents, memory_chunks, research_item_observations
- **Scout**: scout_findings, scout_evidence
- **Discovery**: discovery_batches, discovery_tasks, discovery_direction_watches, discovery_direction_plans, discovery_direction_plan_candidates, discovery_entries
- **Threads**: research_threads, thread_items, thread_program_plans, thread_backlog_items, thread_allocations, thread_allocation_overrides
- **Proposals**: proposals, proposal_reviews
- **Experiments**: experiments, experiment_runs
- **Reports**: reports
- **Council**: council_escalations, council_votes
- **Strategic Council**: strategic_council_sessions, strategic_council_votes
- **Allocations**: portfolio_policies (+ effective_thread_allocations view)
- **Jobs/Workflow**: workflow_runs
- **LLM Trace**: llm_runs, prompt_versions
- **Artifacts**: artifacts
- **Audit**: audit_events
- **Memory**: (memory_chunks in Research)
- **Manifests**: manifests
- **Taste**: taste_score_versions, taste_scores, taste_backtest_runs, taste_backtest_examples, taste_comparison_runs, taste_comparison_examples, taste_convergence_events, taste_internal_consistency_events, taste_outcome_signals, taste_thread_rollups, taste_metric_snapshots
- **Config**: provider_configs, budget_policies
