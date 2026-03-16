# Spec Feature Parity Audit

Date: 2026-03-16
Source of truth: `automated-research-lab-spec.md`
Audit target: current implementation on `main`

## Status Legend

- `Implemented`: shipped behavior exists and materially matches the spec intent.
- `Partial`: core scaffolding exists, but major parts of the spec are still missing or simplified.
- `Not Implemented`: little or none of the spec behavior exists yet.
- `Intentional Divergence`: implemented differently on purpose.

## Executive Summary

AutoLab has solid v1 foundations, but it is not yet at full feature parity with the product spec.

What is already strong:

- Go control plane, Postgres schema, local Docker stack, and background orchestration loop
- inbox ingestion from Arxiv with selective PDF hydration and full-text extraction
- the first full internal loop: Scout -> Architect -> Reviewer/manual approval -> Engineer -> Chronicler -> Manifest -> Memory
- provider-backed planning calls with persisted traces
- Engineer workspaces, local Python execution, and Modal sandbox support
- retrieval memory over papers and reports

What is still materially below spec:

- no real Council layer yet
- no multi-model governance or disagreement-driven deliberation
- taste function is still a first-pass scorer, not the calibrated system in the spec
- discovery is still mostly source polling plus inbox triage, not a true scout swarm across the web
- working memory manifests are minimal
- self-improvement loop is not implemented
- user-facing platform is still API-first with Adminer, not an internal dashboard product

Current rollout position: roughly `late Phase 1` with some selective enablers from later phases. The codebase is ahead of the spec's Phase 1 on execution infrastructure, but still behind on Council, taste maturity, platform UX, and self-improvement.

## Section-by-Section Parity

| Spec Area | Status | Current State | Main Gaps |
|---|---|---|---|
| 1. Vision / Core Principles | Partial | The repo is aligned with the hierarchical lab concept and emphasis on structured handoffs, memory, and reproducibility. | Not yet a fully autonomous research organization; no recursive self-improvement; no strategic governance layer. |
| 2.1 High-Level Overview | Partial | The end-to-end pipeline exists and can run in the background. | The loop is still narrow, mostly single-model, and dependent on manual approval. |
| 2.2 Agent Roles | Partial | Scout, Architect, Engineer, and Chronicler all exist as concrete services. | Each role is still simplified relative to the spec, especially Scout and Architect. |
| 2.3 Coordination Architecture | Partial | There is a real workflow pipeline and append-only discovery stream. | No root Council planner, no richer escalation routing, no robust retry/dead-letter/error-tolerance framework. |
| 2.4 Dual Memory System | Partial | Deep memory exists via chunking, embeddings, and retrieval; a global manifest exists. | Working-memory manifests are still thin and mostly global, not an active context layer per thread/proposal. |
| 3. Council | Not Implemented | Reviewer is acting as council-lite for proposal review. | No separate Council workflow, no heterogeneous models, no disagreement protocol, no resource allocator. |
| 4. Taste Function | Partial | `taste_scores` and versioning exist; Scout produces first-pass scores. | No calibration jobs, backtesting, convergence detection, portfolio allocation, or user-configurable taste priors. |
| 5. Infrastructure Layer | Partial | Compute abstraction, local execution, Modal integration, artifacts, and reproducibility primitives exist. | Data-source breadth, production experiment tracking depth, and cost governance are below spec. |
| 6. Self-Improvement Loop | Not Implemented | Some versioning primitives exist for prompts and run specs. | No self-improvement proposals, staging, rollout, rollback, or monitoring loop. |
| 7. User-Facing Platform | Not Implemented | Read APIs and Adminer exist for internal inspection. | No dashboard, no feed, no council UI, no taste controls, no interaction modes. |
| 8. Phased Rollout | Partial | The implementation has completed most of the practical foundation work and part of the loop. | Phase 2, 3, and 4 capability areas are still largely open. |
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

- The system is not yet autonomously setting strategic direction.
- The lab does not yet recursively improve itself in a governed way.
- The most important differentiator in the spec, governance plus taste maturity, is still mostly aspirational.

### 2. System Architecture

#### 2.1 High-Level Overview

Status: `Partial`

Implemented:

- Source ingestion and inbox persistence
- Scout triage and scoring
- Architect proposal creation and thread seeding
- Reviewer pass plus manual approval
- Engineer dispatch, sync, reporting, and artifact registration
- Chronicler report generation
- Global manifest rebuild
- Retrieval memory embedding and search
- Background loop to run these stages automatically

Missing:

- No Council-rooted planning layer
- No autonomous proposal approval path
- No long-lived strategic portfolio management

#### 2.2 Agent Roles

Status: `Partial`

Scout:

- Implemented:
  - Arxiv inbox triage
  - provider-backed paper analysis
  - taste score persistence
  - recommendation outputs like `hydrate`, `propose`, `watch`, and `archive`
- Missing:
  - multi-source discovery across web, GitHub, Hugging Face, OpenAlex, Semantic Scholar
  - true subagent swarm behavior with source-specialized parallel search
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
- Missing:
  - richer experiment template catalog
  - stronger code-authoring loop inside the workspace
  - live-verified production Modal workflows
  - more advanced operator controls, cost accounting, and budget intervention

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
- Missing:
  - robust retries and dead-letter handling
  - workflow recovery semantics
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
  - global manifest exists as a synthesized view over reports, discoveries, and threads
- Missing:
  - per-thread and per-proposal manifests in active use
  - automatic promotion of high-value information into working memory
  - agent-specific active context assembly from manifests

### 3. The Council

Status: `Not Implemented`

What exists today:

- Reviewer runs several fixed review roles.
- Manual approval exists after review.
- Provider-backed structured review calls and trace persistence are in place.

What is missing relative to the spec:

- no separate Council workflow or service
- no multi-model composition by role
- no independent model panel with heterogeneous evaluative lenses
- no disagreement rounds or escalation protocol
- no strategic direction setting
- no resource allocation authority
- no explicit council audit trail beyond generic review traces

Current reality: Reviewer is a council-lite proposal-review stage, not the Council described in the spec.

### 4. The Taste Function

Status: `Partial`

Implemented:

- `taste_score_versions`
- first-pass research-item scoring
- provider-backed taste signal generation
- score persistence and retrieval into downstream proposal context

Missing:

- proposal-level or thread-level taste evaluation as a first-class system
- calibration jobs
- predictive backtesting
- convergence detection
- internal consistency monitoring
- configurable researcher priors
- portfolio-aware taste allocation

Current reality: the repo has an initial scoring substrate, not the full taste function described in the spec.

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

Missing:

- Semantic Scholar
- OpenAlex
- GitHub
- Hugging Face
- web-search-based discovery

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
- explicit interaction modes such as advisory, hybrid, or council override

### 8. Phased Rollout Assessment

Status: `Partial`

Practical assessment:

- `Phase 0`: mostly complete
- `Phase 1`: substantially underway, with a stronger execution substrate than the original outline
- `Phase 2`: not truly started in the spec sense, because the real Council is still absent
- `Phase 3`: not started
- `Phase 4`: not started

This is a key point: the implementation is more mature on control-plane and execution plumbing than the spec's nominal phase number suggests, but still behind on the strategic features that define the system's identity.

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

1. Run one real end-to-end loop with live analysis and Modal credentials.
2. Expand Scout into multi-source discovery and hydration selection.
3. Turn Reviewer into a true Council-lite system with escalation triggers and heterogeneous models.
4. Add richer working-memory manifests and thread summaries.
5. Build the internal dashboard for operators.
6. Add taste calibration jobs and only then begin bounded self-improvement work.

## Bottom Line

The repo has strong implementation momentum and a credible v1 backbone, but the current system is still closer to an autonomous research pipeline than to the full autonomous research lab described in the spec. The defining differentiators of the spec are still ahead of the codebase:

- governance via a real Council
- calibrated taste
- multi-source agentic discovery
- active working memory
- safe self-improvement

That is normal for the current stage, but it means we should be precise: the implementation has reached meaningful operational depth without yet reaching full conceptual parity.
