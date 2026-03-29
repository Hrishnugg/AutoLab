# Phase 2 Workstreams

This document tracks the next four major workstreams after the core v1 loop.

The dashboard is intentionally excluded here because it is waiting on the Paper design pass.

## Workstream 1: Scout Swarm

### Goal

Move from active multi-source sync into source-specialized Scout subagents that discover, filter, rank, and hydrate candidates in parallel.

### Current State

- Arxiv ingestion is live.
- OpenAlex, GitHub, and Hugging Face source sync are live.
- Scout can triage persisted `research_items`.
- Discovery entries are generated for source sync results.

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

### Goal

Turn the first-pass taste scorer into an evaluated and tunable system.

### Current State

- `taste_scores` exist
- Scout writes first-pass scores and confidence
- score versions are tracked

### Target State

- retrospective evaluation jobs
- backtesting on historical inputs
- convergence-detection signals
- calibration metrics and monitoring
- version comparisons

### Main Deliverables

1. Historical backtest job pipeline.
2. Calibration metrics for score/confidence quality.
3. Score-version comparison tooling.
4. Basic convergence-detection jobs and reports.

### Open Questions

- What is the first operational definition of a successful taste prediction?
- How should execution quality be separated from idea quality in evaluations?

## Recommended Execution Order

1. Workstream 1: Scout Swarm
2. Workstream 2: Council Depth
3. Workstream 3: Working Memory Manifests
4. Workstream 4: Taste Calibration

Current next focus: `Workstream 4: Taste Calibration`

## Item 1 Deliberation Starter

The cleanest next step is not a giant generic Scout rewrite. It is a bounded shift from:

- source sync -> generic Scout triage

to:

- source-specific discovery worker -> normalized candidate persistence -> source-specialized Scout analysis -> shared ranking and hydration policy

That keeps the current schema and pipeline mostly intact while making Scout behavior meaningfully more agentic.
