# Build 5B Frontend Contract Freeze

This document captures the practical API contract for the Build 5B Paper design and frontend track.

Use it as the working assumption for:

- information architecture
- page hierarchy
- table and detail view shapes
- primary filters
- placement of operator actions
- empty state design

The backend is ready enough that remaining changes should be additive convenience fields, not structural API churn.

## Contract Status

Safe to freeze now:

- page set
- navigation and grouping
- list versus detail relationships
- primary filter bar shapes
- operator mutation placement
- empty states
- canonical operator tables and feeds

Still soft:

- auth and actor identity
- RBAC
- richer audit actor metadata beyond generic `human`
- additive filters on some older non-cursor list endpoints

## Canonical Operator Feeds

Treat these as the primary operator-grade tables for 5B:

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

These are the most stable and operator-oriented surfaces.

## Page Map

### Overview

- Primary endpoint: `GET /api/v1/control-plane/overview`
- Purpose: summary cards for inbox, discovery, governance, experiments, cost, manifests, taste, and failures
- Stability: frozen

### Inbox / Research Intake

- Primary endpoint: `GET /api/v1/research-items`
- Filters: `status`, `kind`, `domain`, `source`, `limit`
- Purpose: intake list for papers and research items
- Stability: frozen enough for design

### Discovery Board

- Primary endpoint: `GET /api/v1/discovery`
- Filters: `source_workflow`, `entry_type`, `thread_id`, `proposal_id`, `experiment_run_id`, `limit`
- Purpose: discovery stream across scout, engineer, chronicler, and human entries
- Stability: frozen

### Discovery Direction Watch

- Primary endpoints:
- `GET /api/v1/discovery/directions`
- `GET /api/v1/discovery/directions/{direction_key}`
- `GET /api/v1/discovery/directions/{direction_key}/plans`
- `GET /api/v1/discovery/plans/{id}`
- Filters on directions list: `status`, `topic_shard`, `direction_key`, `limit`
- Purpose: operator planning and watch policy over discovery directions
- Stability: frozen

### Discovery Tasks / Evidence

- Primary endpoints:
- `GET /api/v1/discovery/tasks`
- `GET /api/v1/discovery/tasks/{id}`
- `GET /api/v1/scout/evidence`
- Task filters: `batch_id`, `status`, `task_kind`, `target_kind`, `target_id`, `direction_key`, `limit`
- Evidence filters: `research_item_id`, `discovery_task_id`, `source`, `topic_shard`, `limit`
- Purpose: low-level discovery execution inspection
- Stability: frozen

### Scout Findings

- Primary endpoint: `GET /api/v1/scout/findings`
- Filters: `source`, `topic_shard`, `limit`
- Purpose: merged scout recommendations that feed Architect
- Stability: frozen

### Threads

- Primary endpoints:
- `GET /api/v1/threads`
- `GET /api/v1/threads/{id}`
- `GET /api/v1/threads/{id}/programs`
- `GET /api/v1/threads/{id}/backlog`
- `GET /api/v1/threads/{id}/manifest`
- Thread list filters: `status`, `dispatch_policy`, `portfolio_tier`, `limit`
- Thread backlog filters: `status`, `kind`, `limit`
- Purpose: thread state, allocation, program planning, backlog, manifest context
- Stability: frozen

### Proposals / Review / Council

- Primary endpoints:
- `GET /api/v1/proposals`
- `GET /api/v1/proposals/{id}`
- `GET /api/v1/proposal-reviews`
- `GET /api/v1/council/escalations`
- `GET /api/v1/council/votes`
- `GET /api/v1/proposals/{id}/manifest`
- Escalation filters: `proposal_id`, `status`, `limit`
- Council vote filters: `proposal_id`, `status`, `limit`
- Purpose: proposal lifecycle, review history, council resolution
- Stability: mostly frozen
- Note: `proposals` list itself is less filter-rich than the newer operator feeds

### Strategic Council / Allocations

- Primary endpoints:
- `GET /api/v1/strategic-council/sessions`
- `GET /api/v1/strategic-council/sessions/{id}`
- `GET /api/v1/strategic-council/votes`
- `GET /api/v1/allocations/threads`
- `GET /api/v1/allocations/policy`
- Strategic session filters: `session_kind`, `status`, `scope_kind`, `scope_ref`, `limit`
- Strategic vote filters: `session_id`, `round`, `limit`
- Purpose: portfolio governance, strategic council state, allocation state
- Stability: frozen

### Experiments

- Primary endpoints:
- `GET /api/v1/experiments`
- `GET /api/v1/experiments/{id}`
- Filters: `status`, `provider_name`, `proposal_id`, `thread_id`, `latest_run_status`, `failure_class`, `limit`
- Purpose: experiment list and detail, including runs and failure info
- Stability: frozen

### Workflow / Jobs

- Primary endpoints:
- `GET /api/v1/jobs`
- `GET /api/v1/jobs/{id}`
- Filters: `cursor`, `limit`, `workflow_kind`, `status`, `target_kind`, `target_id`, `failure_class`
- Purpose: persisted workflow execution inspection
- Stability: very frozen
- Note: this is the primary workflow inspection surface

### LLM Trace

- Primary endpoints:
- `GET /api/v1/llm-runs`
- `GET /api/v1/llm-runs/{id}`
- `GET /api/v1/prompt-versions`
- LLM run filters: `cursor`, `limit`, `model_provider`, `model_name`, `status`, `prompt_role`, `workflow_kind`
- Prompt version filters: `cursor`, `limit`, `role`, `status`, `name`
- Purpose: trace inspection, prompt lineage, run payload inspection
- Stability: very frozen

### Artifacts

- Primary endpoints:
- `GET /api/v1/artifacts`
- `GET /api/v1/artifacts/{id}`
- `GET /api/v1/artifacts/{id}/content`
- Filters: `cursor`, `limit`, `owner_kind`, `owner_id`, `artifact_kind`
- Purpose: artifact listing, metadata, and binary retrieval
- Stability: very frozen
- Note: `content` is a binary fetch, not a JSON document response

### Audit

- Primary endpoint: `GET /api/v1/audit-events`
- Filters: `cursor`, `limit`, `actor_kind`, `event_type`, `target_kind`, `target_id`
- Purpose: operator mutation history
- Stability: frozen

### Manifests / Memory

- Primary endpoints:
- `GET /api/v1/manifests/current`
- `GET /api/v1/manifests/{id}`
- `GET /api/v1/threads/{id}/manifest`
- `GET /api/v1/proposals/{id}/manifest`
- `GET /api/v1/memory/search?q=...`
- Purpose: working-memory inspection and semantic recall
- Stability: frozen

### Taste Diagnostics

- Primary endpoints:
- `GET /api/v1/taste/diagnostics`
- `GET /api/v1/taste/comparisons`
- `GET /api/v1/taste/comparisons/{id}`
- `GET /api/v1/taste/backtests`
- `GET /api/v1/taste/backtests/{id}`
- `GET /api/v1/taste/metrics`
- `GET /api/v1/taste/convergence`
- `GET /api/v1/taste/internal-consistency`
- `GET /api/v1/taste/outcomes`
- `GET /api/v1/taste/threads`
- `GET /api/v1/taste/portfolio`
- Common filters: `version_id`, plus endpoint-specific `research_item_id`, `proposal_id`, or `thread_id`
- Purpose: taste scoring, calibration, convergence, outcome diagnostics
- Stability: frozen enough for design

## Operator Mutations

Design these as explicit operator actions, not passive inline edits.

### Thread Controls

- `PUT /api/v1/admin/allocations/threads/{id}/override`
- `DELETE /api/v1/admin/allocations/threads/{id}/override`
- `POST /api/v1/admin/threads/{id}/replan`

### Experiment Controls

- `POST /api/v1/experiments/{id}/rerun`
- `POST /api/v1/experiments/{id}/pause`
- `POST /api/v1/experiments/{id}/cancel`

### Governance Controls

- `POST /api/v1/admin/proposals/{id}/approve`
- `POST /api/v1/admin/council/escalations/{id}/resolve`
- `POST /api/v1/admin/strategic-council/sessions/{id}/resolve`
- `POST /api/v1/admin/discovery/directions/{direction_key}/status`

### System / Admin Actions

- `POST /api/v1/admin/scout/run`
- `POST /api/v1/admin/architect/run`
- `POST /api/v1/admin/architect/threads/run`
- `POST /api/v1/admin/review/run`
- `POST /api/v1/admin/council/run`
- `POST /api/v1/admin/engineer/dispatch`
- `POST /api/v1/admin/engineer/sync`
- `POST /api/v1/admin/chronicler/run`
- `POST /api/v1/admin/manifests/rebuild`
- `POST /api/v1/admin/memory/embed`
- `POST /api/v1/admin/taste/backtest`
- `POST /api/v1/admin/taste/compare`
- `POST /api/v1/admin/taste/convergence/run`
- `POST /api/v1/admin/taste/outcomes/backfill`
- `POST /api/v1/admin/taste/internal-consistency/run`

## Practical Design Guidance

- Design for sparse data. Fresh labs can legitimately have no experiments, no artifacts, and no audit events.
- Use `jobs`, `llm-runs`, `artifacts`, and `audit-events` as the canonical operator tables.
- Treat `proposals`, `reports`, and some discovery views as supporting views, not the deepest inspection surfaces.
- Expect the biggest remaining backend changes to be additive badges, counts, or convenience filters.
- Do not assume auth or actor identity UX is finalized yet.

## Practical Freeze Summary

Frozen for Paper:

- information architecture
- page set
- endpoint-to-screen mapping
- primary filter bars
- list/detail composition
- action placement
- empty states

Not fully frozen:

- auth and permissions UX
- user identity semantics in audit records
- additive helper fields
- additive filters on older non-cursor endpoints
