# Spec Feature Parity Audit

> **Archived.** This audit (2026-03-29) predates the engineer2/critic/opencode/taste-rollup
> work and contains internal inconsistencies (e.g. strategic governance is described as
> implemented in the matrix but as missing in the gaps list). The maintained snapshot is
> `current-state-findings-2026-06-08.md` at the repo root.

Date: 2026-03-29
Source of truth: `automated-research-lab-spec.md`
Additional vision references: `roadmap-tracker.md`, `scout-mesh-vision.md`
Audit target: current implementation on `main`

## Status Legend

- `Implemented`: shipped behavior exists and materially matches the spec intent.
- `Partial`: core scaffolding exists, but major parts of the spec are still missing or simplified.
- `Not Implemented`: little or none of the spec behavior exists yet.
- `Intentional Divergence`: implemented differently on purpose.

## Executive Summary

AutoLab now has a live-validated v1 backbone, but it is not yet at full feature parity with the product spec.

What is already strong:

- Go control plane, Postgres schema, local Docker stack, and background orchestration loop
- inbox ingestion from Arxiv with selective PDF hydration and full-text extraction
- the first full internal loop: Scout -> Architect -> Reviewer/Council -> Engineer -> Chronicler -> Manifest -> Memory
- provider-backed planning calls with persisted traces
- Engineer workspaces, local Python execution, and Modal sandbox support
- durable workflow-backed async planning jobs
- reviewer resolution plus a real Council workflow with persisted escalation and votes
- proposal-scoped Council depth with round-two deliberation, veto handling, three-provider composition, blocked-configuration fail-closed behavior, and human-gate handoffs
- strategic five-seat Council with thread-level and portfolio-level sessions, allocation actions, and human-gated lifecycle controls
- active multi-source discovery sync for OpenAlex, GitHub, and Hugging Face, with web-search scaffolding
- a durable Scout discovery mesh with batches, tasks, raw scout evidence, one-hop corroboration/hydration, and delayed revisit scans
- a live GPT-5.4 plus Modal smoke path that completed end to end
- retrieval memory over papers and reports
- working-memory manifests at global, thread, and proposal scope with event-driven refresh and manifest-first context assembly

What is still materially below spec:

- taste function now has first-pass calibration depth, but it is still not the mature system in the spec
- discovery now has a real bounded Scout mesh, but it is not yet the fuller autonomous scout swarm described in the spec
- working memory manifests now exist, but they are still early and not yet deeply consumed by every agent role
- self-improvement loop is not implemented
- user-facing platform is still API-first with Adminer, not an internal dashboard product

Current rollout position: `Phase 1 complete` with substantial `Phase 2` capability depth in place. The codebase now has a real, live-validated internal research loop with a bounded Scout discovery mesh, a materially deeper proposal-level Council path, a new strategic Council allocator layer, scoped working-memory manifests, and paper-first taste-calibration workflows, but it is still behind on the later spec-defining features: deeper Planner/Architect autonomy, mature taste optimization, and self-improvement.

## Final-Vision Snapshot

Estimated current progress against the full final vision: about `74-78%`.

This estimate is intentionally lower than the practical V1 completion estimate. The system is close to a strong internal v1 loop, but the final vision in the spec is much more ambitious than "working end to end."

| Final-Vision Pillar | Status | What Exists Today | Biggest Remaining Delta |
|---|---|---|---|
| Discovery Network | Partial | Multi-source ingestion, canonicalization, a bounded Scout discovery mesh, raw `scout_evidence`, merged candidate outputs, live Semantic Scholar coverage, and a benchmark-adjacent public papers feed. | No deeper semantic planner beyond the current bounded mesh, no true leaderboard-specific benchmark source yet, and no social-source early-signal coverage. |
| Governance | Partial | Proposal-level Reviewer plus three-provider Council, and a separate five-seat strategic Council with thread/portfolio review, allocation controls, and human-gated lifecycle actions. | Still no richer operator UX around governance, no broader strategic dashboard, and no deeper authority above the current thread/portfolio allocator. |
| Planning / Research Programs | Partial | Architect proposals, thread creation/reuse, and structured experiment plans. | No long-lived Architect ownership of research programs, no proposal revision loop, no explicit ablation/portfolio planner. |
| Execution Engine | Partial | Local + Modal execution, run-spec validation, workspace materialization, artifacts, retries, and sync. | No broader provider set, limited cost governance, limited operator controls, and no stronger code-authoring / experiment-iteration loop inside Engineer. |
| Memory / Knowledge | Partial | Deep memory, manifest-first working memory, event-driven refresh, and report generation. | Manifests are not yet deeply consumed by every role, and Chronicler does not yet produce richer thread summaries or periodic digests. |
| Taste / Evaluation | Partial | Versioned scoring config, backtests, convergence detection, and internal-consistency metrics. | No richer version-comparison tooling, broader outcome sourcing, portfolio-aware taste, or operator-facing calibration controls. |
| Platform / Operations | Partial | Internal APIs, Adminer, workflow-backed jobs, and some run/council observability. | No internal dashboard, limited failure taxonomy, limited operator control plane, and no richer audit/ops UX. |
| Self-Improvement | Not Implemented | Prompt/run version primitives exist. | No proposal flow, benchmark suite, staging, rollout gates, rollback loop, or human-checkpointed self-improvement system. |

## Highest-Value Final-Vision Gaps

These are the most important remaining deltas between the current codebase and the final vision:

1. Planner and Architect autonomy above the new strategic allocator.
   Strategic governance now exists, but the spec still expects a stronger long-lived planning layer above per-proposal execution, with iterative research-program ownership and more autonomous direction-setting.

2. Scout autonomy beyond the bounded discovery mesh.
   The mesh is a strong architectural step, but it is still a bounded one-hop system. The final vision expects broader source coverage, richer corroboration, direction watch behavior, and eventually planner-generated discovery agendas.

3. Long-lived research-program ownership.
   Architect can seed threads and proposals, but the final vision expects longer-lived research programs with iterative planning, revisions, and ablation management rather than mostly proposal-by-proposal planning.

4. Taste maturity beyond first-pass calibration.
   Backtests, convergence, and internal consistency exist, but there is no stronger version-comparison tooling, portfolio-aware taste, richer derivative/outcome sourcing, or operator controls.

5. Platform and self-improvement remain the largest product-level omissions.
   There is still no internal dashboard, no council/taste/operator UX, and no bounded self-improvement workflow with benchmarks, staging, rollout, and rollback.

## Highest-Value Remaining Gaps

1. Strategic governance is still missing.
   The spec's Council is a root planner plus resource allocator. The current implementation has a materially deeper proposal-level Council, but not thread- or portfolio-level authority, no allocator, and no strategic planning loop above Architect.
2. Scout is now a real bounded mesh, but not yet a fully autonomous discovery swarm.
   Durable tasks, raw evidence, corroboration, hydration, and revisit scans exist, but there is still no richer query planner, no broader corroboration for repos/models, and no strong Scout publishing into the discovery board.
3. Architect is still closer to proposal drafting than true thread ownership.
   It creates proposals and threads, but does not yet own long-lived research programs, richer subplans, or revision loops.
4. The taste system is now measurable, but not yet strategically mature.
   Backtests, convergence, and internal consistency exist, but there is no stronger version-comparison tooling, portfolio-aware taste, richer derivative/outcome sourcing, or operator controls.
5. Platform and self-improvement remain the largest product-level omissions.
   There is still no internal dashboard, no council/taste/operator UX, and no bounded self-improvement workflow with benchmarks, staging, rollout, and rollback.

## Section-by-Section Parity

| Spec Area | Status | Current State | Main Gaps |
|---|---|---|---|
| 1. Vision / Core Principles | Partial | The repo is aligned with the hierarchical lab concept and emphasis on structured handoffs, memory, and reproducibility. | Not yet a fully autonomous research organization; no recursive self-improvement; no strategic governance layer. |
| 2.1 High-Level Overview | Partial | The end-to-end pipeline exists, runs asynchronously, and has been validated live with GPT-5.4 and Modal. | The loop is still narrower than the spec and not yet governed by a strategic root planner. |
| 2.2 Agent Roles | Partial | Scout, Architect, Reviewer, Council, Engineer, and Chronicler all exist as concrete services, and Scout now has a durable task/evidence mesh underneath the merged read model. | Each role is still simplified relative to the spec, especially Scout and Architect. |
| 2.3 Coordination Architecture | Partial | There is a real workflow pipeline, append-only discovery stream, durable persisted job execution, and now a Scout-specific task graph. | No root Council planner, no richer escalation routing, no full dead-letter/error-taxonomy framework. |
| 2.4 Dual Memory System | Partial | Deep memory exists via chunking, embeddings, retrieval, and manifest-first working memory at global/thread/proposal scope. | Manifest consumption is still early, and working memory is not yet deeply adaptive or agent-specific across the full lab. |
| 3. Council | Partial | There is now a proposal Council plus a separate strategic Council workflow with persisted sessions/votes, five provider-backed seats, allocation actions, and human-gated lifecycle controls. | No richer strategic governance UX, no broader strategic dashboard, and no deeper autonomous planning authority layered above the current allocator. |
| 4. Taste Function | Partial | `taste_scores`, versioning, scoring config, historical backtests, convergence detection, and internal-consistency evaluation now exist. | No richer version-comparison tooling, portfolio allocation, or user-configurable taste priors yet. |
| 5. Infrastructure Layer | Partial | Compute abstraction, local execution, Modal integration, artifacts, and reproducibility primitives exist, and the main execution path is live-validated. | Data-source breadth, production experiment tracking depth, and cost governance are still below spec. |
| 6. Self-Improvement Loop | Not Implemented | Some versioning primitives exist for prompts and run specs. | No self-improvement proposals, staging, rollout, rollback, or monitoring loop. |
| 7. User-Facing Platform | Not Implemented | Read APIs and Adminer exist for internal inspection. | No dashboard, no feed, no council UI, no taste controls, no interaction modes. |
| 8. Phased Rollout | Partial | The implementation has completed the practical foundation loop and now includes active discovery breadth plus a live, deeper proposal-level Council workflow. | Full Phase 2 depth is still incomplete, and Phases 3 and 4 capability areas are still largely open. |
| 9. Open Questions / Decision Log | Partial | Several resolved design ideas are reflected in the code. | Some resolved items in the spec still lack implementation, especially Council behavior and taste evaluation. |
| 10. Technical Stack | Intentional Divergence | The implementation is Go-first and lighter weight than the proposed stack. | No issue here; divergence is deliberate and consistent with the repo direction. |

## Detailed Findings

### 1. Vision

Status: `Partial`

Aligned:

- The codebase is clearly built around a specialized lab, not a generic chat agent.
- There is a concrete research loop with role separation and durable artifacts.
- The implementation favors reproducibility and persistence over ephemeral agent chatter.

Missing:

- The system is now setting bounded strategic direction, but not yet with the fuller long-range autonomy in the spec.
- The lab does not yet recursively improve itself in a governed way.
- The most important differentiator in the spec, governance plus taste maturity, is still mostly aspirational.

### 2. System Architecture

#### 2.1 High-Level Overview

Status: `Partial`

Implemented:

- Source ingestion and inbox persistence
- Scout triage and scoring
- Architect proposal creation and thread seeding
- Reviewer pass plus Council escalation/resolution
- Engineer dispatch, sync, reporting, and artifact registration
- Chronicler report generation
- Global manifest rebuild
- Retrieval memory embedding and search
- Background loop to run these stages automatically
- durable async planning jobs
- live validation of the planning and execution loop with real providers

Missing:

- No Council-rooted planning layer
- Strategic portfolio approval now exists in bounded form, but not yet with a richer operator-facing control plane
- No long-lived strategic portfolio management

#### 2.2 Agent Roles

Status: `Partial`

Scout:

- Implemented:
  - Arxiv inbox triage
  - provider-backed paper analysis
  - taste score persistence
  - recommendation outputs like `hydrate`, `propose`, `watch`, and `archive`
  - active source sync for OpenAlex, Semantic Scholar, GitHub, and Hugging Face
  - durable `discovery_batches`, `discovery_tasks`, and `scout_evidence`
  - bounded one-hop Scout mesh behavior for source scans, corroboration, hydration, and revisit scans
  - source foundation code for web search normalization
- Missing:
  - fuller query-planning autonomy across sources
  - broader corroboration for repos/models and deeper direction watch behavior
  - lab/researcher/social early-signal monitoring
  - broader source coverage closer to the spec, especially Papers with Code / benchmark surfaces and social-style early signals
  - source-driven discovery board posting as a first-class behavior

Architect:

- Implemented:
  - proposal drafting
  - research-thread creation/reuse
  - provider-backed structured proposal generation
- Missing:
  - decomposition into richer experiment plans or subplans
  - proposal revision loops
  - true long-lived thread ownership with iterative planning

Engineer:

- Implemented:
  - experiment and run persistence
  - per-run workspaces
  - file-based templates
  - `local_python` execution
  - Modal sandbox execution path
  - resolved run-spec validation and policy enforcement
  - artifacts, logs, metrics, and patch-bundle persistence
  - retry and recovery for stuck pre-launch runs
  - live-validated Modal-backed experiment execution
- Missing:
  - richer experiment template catalog
  - stronger code-authoring loop inside the workspace
  - more advanced operator controls, cost accounting, remote artifact syncing, and budget intervention

Chronicler:

- Implemented:
  - report creation from completed experiments
  - report artifacts
  - discovery-entry generation from run outcomes
  - global manifest rebuild trigger
- Missing:
  - per-thread summaries
  - weekly or periodic digests
  - council-deliberation summaries
  - memory-aware synthesis beyond basic report generation

#### 2.3 Agent Coordination Architecture

Status: `Partial`

Hierarchy:

- Implemented:
  - there is a sequential control-plane workflow with clear ownership transitions
  - durable `workflow_runs`-backed async planning
- Missing:
  - Council as the root planner
  - richer upward/downward structured handoffs
  - multi-thread strategic allocation

Discovery Board:

- Implemented:
  - `discovery_entries` exists
  - Engineer and Chronicler publish into the stream
- Missing:
  - broad, passive use by all agent roles
  - cross-thread or cross-agent consumption patterns
  - explicit use as a fire-and-forget knowledge substrate

Error Tolerance:

- Implemented:
  - idempotent upserts in several places
  - uniqueness constraints on proposals, reviews, manifests, and scores
  - workflow recovery for interrupted persisted planning jobs
  - retry of stuck pre-launch experiment runs
- Missing:
  - dead-letter handling
  - operator-visible failure taxonomy and remediation flows

#### 2.4 Dual Memory System

Status: `Partial`

Deep Memory:

- Implemented:
  - full-text storage for papers
  - report persistence
  - chunking and embedding into `memory_chunks`
  - semantic retrieval plus report search

Working Memory Manifest:

- Implemented:
  - global, thread, and proposal manifests now exist
  - manifests carry structured `payload` plus markdown artifacts
  - manifest refresh is event-driven through persisted `manifest_refresh` jobs
  - proposal and thread context assembly is manifest-first, with retrieval as a smaller tail
- Missing:
  - broader consumption across all agent roles
  - smarter promotion/compaction heuristics
  - richer adaptive context shaping and citation management

### 3. The Council

Status: `Partial`

What exists today:

- Reviewer runs several fixed review roles.
- Reviewer can now resolve non-escalated proposals directly.
- Provider-backed structured review calls and trace persistence are in place.
- Council escalation is implemented and persisted.
- proposals can now move into `council_required`.
- a separate Council workflow exists for escalated proposals.
- Council member votes are persisted in `council_votes`.
- Council now runs up to two rounds.
- proposals can move into `human_gate_required` when vetoes or unresolved deadlocks persist.
- production Council requires distinct OpenAI, Anthropic, and Gemini seats and fails closed into `blocked_configuration` otherwise.

What is missing relative to the spec:

- no five-seat heterogeneous council of the kind described in the spec; the shipped implementation intentionally uses a tighter three-seat panel
- thread-level and portfolio-level strategic direction now exist, and Scout now has a real bounded hybrid direction planner; the remaining gap is long-lived Architect program ownership above proposal review
- no dedicated resource allocator beyond proposal-scope governance
- no richer council UX or strategic audit views

Current reality: there is now a materially deeper proposal-level Council path with heterogeneous providers and human-gate handling, but it is still much narrower than the full governing Council described in the spec.

### 4. The Taste Function

Status: `Partial`

Implemented:

- `taste_score_versions`
- first-pass research-item scoring
- provider-backed taste signal generation
- score persistence and retrieval into downstream proposal context
- historical backtesting over OpenAlex snapshots
- convergence detection over recent high-scored directions
- internal-consistency scoring from proposal/experiment/report outcomes
- metric snapshot persistence for calibration outputs

Missing:

- proposal-level or thread-level taste evaluation as a first-class system
- richer version-comparison tooling across taste versions
- stronger external outcome sourcing and derivative linking across papers/repos/models
- configurable researcher priors
- portfolio-aware taste allocation
- stronger operator controls and inspection UX for taste tuning

Current reality: the repo now has a real paper-first taste-evaluation substrate, but it is still well short of the mature taste engine described in the spec.

### 5. Infrastructure Layer

Status: `Partial`

#### 5.1 Compute Provider Abstraction

Status: `Implemented` with some gaps

Implemented:

- provider registry
- local Python execution
- Modal sandbox execution
- mock provider for tests
- run-spec validation and policy normalization

Gaps:

- no additional remote backends yet
- no production-grade cost telemetry
- no stronger lifecycle controls beyond cancel and placeholder pause

#### 5.2 Data Sources

Status: `Partial`

Implemented:

- Arxiv feed ingestion
- selective PDF fetch and extraction
- active source sync for OpenAlex, GitHub, and Hugging Face
- source integration foundation for web search

Missing:

- Semantic Scholar
- live web-search-based discovery in the main automatic loop

#### 5.3 Experiment Tracking & Reproducibility

Status: `Partial`

Implemented:

- experiments, runs, artifacts, reports, manifests, and llm traces
- workspaces and materialized run manifests
- deterministic local template contract

Missing:

- richer dataset and code provenance
- stronger run comparison views
- explicit kill-switch or cost-to-progress governance
- deeper experiment analytics comparable to MLflow/W&B style surfaces

### 6. Self-Improvement Loop

Status: `Not Implemented`

Implemented:

- none of the loop behavior itself
- only supporting primitives like versioned prompts and validated run specs

Missing:

- self-improvement proposal flow
- elevated council review for self-modification
- staging/canary rollout
- rollback triggers
- regression monitoring
- configurable human checkpointing for self-improvement

### 7. User-Facing Platform

Status: `Not Implemented`

Implemented:

- HTTP APIs for internal inspection and control
- Adminer for database inspection

Missing:

- dashboard
- research feed
- experiment monitor
- council-deliberation transparency UI
- taste configuration UI
- richer operator visibility over discovery batches, discovery tasks, and scout evidence
- explicit interaction modes such as advisory, hybrid, or council override

### 8. Phased Rollout Assessment

Status: `Partial`

Practical assessment:

- `Phase 0`: complete in practical terms
- `Phase 1`: complete in practical terms, including a live-validated end-to-end loop
- `Phase 2`: underway, with active discovery breadth and a real proposal-level Council path
- `Phase 3`: not started in the spec sense
- `Phase 4`: not started

This is the key point: the implementation now has more operational depth than the older phase label suggested, but it is still behind on the strategic features that define the system's identity.

### 9. Open Questions / Decision Log

Status: `Partial`

Reflected well:

- hierarchical decomposition is directionally correct
- discovery board exists in schema and workflow
- experiment execution is bounded and reproducibility-oriented

Still unresolved in code:

- how and when review escalates into a true Council
- how taste is objectively calibrated over time
- how budget governance evolves from simple limits into strategic allocation

### 10. Technical Stack

Status: `Intentional Divergence`

The implementation intentionally diverges from the proposed stack in sensible ways:

- Go modular monolith instead of a Python-heavy agent framework
- Postgres plus `pgvector` instead of a separate vector database
- API-first internal surface instead of building the dashboard first
- local Python plus Modal instead of Modal-only execution

These are healthy divergences, not parity failures. They support the stated goal of a lightweight, performant control plane.

## Biggest Parity Gaps

If the goal is true parity with the spec's identity rather than just shipping a usable v1, these are the highest-impact missing areas:

1. Real Council layer with heterogeneous models, disagreement handling, and resource authority.
2. Multi-source Scout swarm rather than mostly Arxiv-driven inbox triage.
3. Taste calibration and evaluation jobs, especially backtesting and convergence detection.
4. Working-memory manifests that actively shape agent context at thread and proposal scope.
5. User-facing internal dashboard.
6. Self-improvement workflow with bounded rollout and rollback.

## Recommended Sequence To Close Parity

1. Deepen Scout into source-specialized multi-source discovery and hydration selection.
2. Deepen the Council path with disagreement rounds and resource governance.
3. Add richer working-memory manifests and thread summaries.
4. Add taste calibration jobs, especially backtesting and convergence detection.
5. Implement the internal dashboard once the Paper design is ready.
6. Only then begin bounded self-improvement work.

## Bottom Line

The repo now has a real, live-validated v1 backbone, but the current system is still closer to an autonomous research pipeline with governance scaffolding than to the full autonomous research lab described in the spec. The defining differentiators of the spec are still ahead of the codebase:

- governance via a real Council
- calibrated taste
- multi-source agentic discovery
- active working memory
- safe self-improvement

That is normal for the current stage, but it means we should be precise: the implementation has reached meaningful operational depth without yet reaching full conceptual parity.
