# Phase 2 Workstreams

This document tracks the next four major workstreams after the core v1 loop.

The dashboard is intentionally excluded here because it is waiting on the Paper design pass.

## Workstream 1: Scout Swarm

Status: `source-specialized foundation landed`

### Goal

Move from active multi-source sync into source-specialized Scout subagents that discover, filter, rank, and hydrate candidates in parallel.

### Current State

- Arxiv ingestion is live.
- OpenAlex, Semantic Scholar, GitHub, and Hugging Face source sync are live, plus a benchmark-adjacent papers surface via the public Hugging Face Papers feed.
- Scout can triage persisted `research_items`.
- Discovery entries are generated for source sync results.
- canonicalized `research_item_observations` exist across sources

### Target State

- source-specialized Scout workers for Arxiv, OpenAlex, GitHub, Hugging Face, and later web search
- per-source query strategies instead of one generic sync request
- topic partitions so multiple Scouts can run in parallel without duplicating work
- source-specific hydration and escalation rules
- stronger deduplication and merging across sources
- better Scout outputs for Architect, including source provenance and why the item matters now

### Main Deliverables

1. Source-specific Scout profiles and run requests.
2. Per-source query planning and pagination strategy.
3. Cross-source dedupe and merge logic.
4. Source-aware hydration policy.
5. Parallel Scout execution with clearer attribution in `discovery_entries` and `scout_findings`.

Current state: most of the source-specialized discovery foundation is now in place, but the true task-driven mesh lives in Workstream 5 below.

### Open Questions

- Should Scouts search first and persist second, or persist first and evaluate second?
- How much source-specific prompting should be encoded in Go vs delegated to the model?
- When should a repo or model trigger Architect directly vs route through a paper-first thread?

## Workstream 2: Council Depth

Status: `proposal-scope implementation landed`

### Goal

Move from proposal-level Council resolution into a stronger governance layer with disagreement handling, veto semantics, and resource governance.

### Current State

- Reviewer can resolve non-escalated proposals directly.
- Reviewer can escalate proposals into Council.
- Council now runs as a real three-seat proposal-governance layer.
- Council votes are persisted by round.
- Council can trigger round 2, move unresolved cases into `human_gate_required`, and fail closed into `blocked_configuration` when provider policy is not satisfied.

### Target State

- disagreement rounds or a second-pass deliberation step
- stronger vote aggregation and tie handling
- veto and override semantics
- explicit resource and budget governance
- richer decision summaries and operator visibility
- eventual expansion beyond proposal scope into broader thread and portfolio governance

### Main Deliverables

1. Deliberation rounds for split votes or high-risk proposals. Implemented.
2. Budget-aware and risk-aware Council rules. Implemented at proposal scope.
3. Stronger Council audit payloads and discovery-board summaries. Implemented.
4. Clear final-decision states and override paths. Implemented via `human_gate_required`.
5. Remaining: expand beyond proposal scope and add deeper operator visibility.

### Open Questions

- Should the Council remain proposal-scoped in v1.x, or begin to govern thread-level prioritization too?
- How much authority should Council have over budgets before a dedicated allocator exists?

## Workstream 3: Working Memory Manifests

Status: `implementation landed`

### Goal

Turn memory from mostly durable storage plus retrieval into active context shaping for threads and proposals.

### Current State

- full text, reports, and memory chunks are stored
- semantic search works
- global, thread, and proposal manifests now exist
- manifest refresh runs as persisted `manifest_refresh` jobs on workflow events
- Reviewer and Council can now consume proposal-scoped working context built manifest-first

### Target State

- thread-level manifests
- proposal-level manifests
- promoted key facts, risks, open questions, and prior results
- agent-facing context assembly from manifest plus retrieval

### Main Deliverables

1. Thread manifest generation. Implemented.
2. Proposal manifest generation. Implemented.
3. Manifest refresh triggers after Scout, Architect, Engineer, and Chronicler events. Implemented.
4. Retrieval layering that uses manifests before broader semantic search. Implemented.
5. Remaining: broaden manifest consumption and improve adaptive trimming/citation behavior.

### Open Questions

- What is the smallest useful manifest schema that still improves agent behavior?
- Which fields are authoritative vs summarization-only?

## Workstream 4: Taste Calibration

Status: `implementation landed`

### Goal

Turn the first-pass taste scorer into an evaluated and tunable system.

### Current State

- `taste_scores` exist
- Scout writes first-pass scores and confidence
- score versions now carry `scoring_config`
- historical backtests, convergence detection, and internal-consistency runs now exist
- calibration output is persisted separately from the inbox in dedicated taste-evaluation tables
- backtest artifacts and rollup snapshots are available through read APIs

### Target State

- retrospective evaluation jobs
- backtesting on historical inputs
- convergence-detection signals
- calibration metrics and monitoring
- version comparisons

### Main Deliverables

1. Historical backtest job pipeline. Implemented.
2. Calibration metrics for score/confidence quality. Implemented.
3. Score-version comparison tooling. Remaining.
4. Basic convergence-detection jobs and reports. Implemented.

### Open Questions

- What is the first operational definition of a successful taste prediction?
- How should execution quality be separated from idea quality in evaluations?

## Recommended Execution Order

1. Workstream 1: Scout Swarm
2. Workstream 2: Council Depth
3. Workstream 3: Working Memory Manifests
4. Workstream 4: Taste Calibration

Current next focus: `Ops hardening and deeper Scout autonomy`

## Item 1 Deliberation Starter

The cleanest next step is not a giant generic Scout rewrite. It is a bounded shift from:

- source sync -> generic Scout triage

to:

- source-specific discovery worker -> normalized candidate persistence -> source-specialized Scout analysis -> shared ranking and hydration policy

That keeps the current schema and pipeline mostly intact while making Scout behavior meaningfully more agentic.

## Workstream 5: True Scout Discovery Mesh

Status: `implementation landed`

### Goal

Turn Scout from a single triage pass into a durable bounded discovery mesh that produces raw evidence first and merged candidate decisions second.

### Current State

- `discovery_batches` exist as run-level planning units
- `discovery_tasks` exist as the durable task graph
- `scout_evidence` exists as the raw pre-merge evidence layer
- `POST /api/v1/admin/discovery/sync` plans root `source_scan` tasks
- `POST /api/v1/admin/scout/run` now performs merge-only reruns over persisted canonical items
- one-hop paper, repo, and model `corroborate` tasks, `hydrate_paper`, and delayed revisit scans are implemented
- strong merged directions now schedule planner-built multi-source follow-up agendas keyed by `direction_key`
- durable `discovery_direction_watches` records now persist direction state between merge cycles
- manual `paused` and `dismissed` watch states now block future planner scheduling and queued revisit execution
- operators can now inspect a direction watch with recent task history and queued/succeeded task counts
- hybrid direction plans now persist baseline, generated, and selected candidates with plan/task linkage
- provider-backed agenda planning now traces `llm_runs` through the shared prompt/version path
- revisit timing now uses watch history and corroboration breadth instead of only score/confidence thresholds
- merged Scout decisions now publish direction-level entries into the discovery board
- optional `releasefeeds` and bounded `socialnews` surfaces now feed early-signal discovery into the mesh
- Architect and the rest of the lab still consume the existing merged Scout read model

### Target State

- broader corroboration beyond papers into repos and models
- richer direction watchlists and revisit policies
- deeper Scout publishing into the discovery board
- planner evaluation and policy tuning on top of the new hybrid generated agenda path
- eventually source-specific model-routing policy and more autonomous agendas

### Main Deliverables

1. Durable `discovery_batches` and `discovery_tasks`. Implemented.
2. Raw `scout_evidence` separated from merged public outputs. Implemented.
3. One-hop bounded task autonomy for corroboration, hydration, and revisit scans. Implemented.
4. Mesh-backed discovery and merge admin APIs. Implemented.
5. Full architectural vision doc in [scout-mesh-vision.md](/Users/hrishihari/Projects/AutoLab/scout-mesh-vision.md). Implemented.

### Open Questions

- How aggressively should `socialnews` move beyond initial shadow mode?
- How should generated-query quality be measured against the deterministic baseline over time?
- How much source-specific model routing should be encoded centrally vs delegated to workers?
