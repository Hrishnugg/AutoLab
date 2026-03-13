# Automated AI/ML Research Lab

## Implementation Plan

### Document Goal

This document turns the vision in `automated-research-lab-spec.md` into a buildable implementation plan.

The plan keeps the original strategic intent:

- autonomous research loops
- explicit research taste
- institutional memory
- governance over raw throughput
- eventual self-improvement

But it changes the implementation stance in one important way:

- the system should be lightweight, operationally simple, and fast

To support that, the control plane should be written in Go. Research execution should still use Python containers where the ML ecosystem demands it, but Python should be the execution substrate, not the application backend.

---

## 1. Product Thesis

The system is best understood as two planes:

1. A **control plane** that decides what to ingest, what to prioritize, what to run, what to remember, and what to show the user.
2. An **execution plane** that runs experiments, evaluations, and training jobs in isolated compute environments.

For this product, the control plane is the actual application. It should be:

- low-latency
- strongly typed
- easy to deploy
- cheap to operate
- observable
- resilient to partial failure

That makes Go a good fit for the backend.

### Recommended language split

- **Go** for API, orchestration, scheduling, provider adapters, ingestion, memory management, budgeting, audit trails, and dashboard/backend logic
- **Python** only inside experiment runners, evaluation containers, and one-off research jobs

This gives the system a small, fast core without fighting the reality that most ML tooling is still Python-native.

---

## 2. Scope Strategy

The original spec is directionally right, but too broad for an initial implementation. The implementation plan should deliberately separate:

- what must exist for the lab to be useful
- what can be added after the loop is reliable

### 2.1 What v1 must prove

V1 does not need to be a fully autonomous research organization.

V1 must prove a narrower claim:

> The system can discover relevant research in a bounded domain, generate credible experiment proposals, execute selected experiments, write useful internal reports, and accumulate knowledge without collapsing into coordination overhead.

If that loop works, the rest of the architecture becomes worth building.

### 2.2 Initial operating constraints

For the first implementation:

- single tenant, internal use only
- one or two research domains only
- one primary compute backend
- human approval before expensive execution
- no automatic self-modification of core architecture
- no external publication workflow
- no broad multi-user platform requirements

### 2.3 Recommended initial wedge

Start with one narrow domain such as:

- LLM agents and eval methods
- small-model finetuning and inference optimization
- retrieval and memory architectures

Avoid trying to support "all AI/ML research" in the first version. Domain focus is what makes taste, proposals, and evaluation tractable.

---

## 3. Core Product Decisions

### 3.1 Architectural shape

Build a **modular monolith** in Go first.

Do not start with microservices. The system needs clear module boundaries, not network boundaries. A single deployable Go application with background workers is the right default for:

- lower ops complexity
- simpler local development
- easier schema evolution
- better observability
- fewer consistency problems

Split into separate services only when specific load or deployment constraints justify it.

### 3.2 Workflow model

Implement agents as **typed workflows with structured handoffs**, not as long-lived freeform personalities.

Each agent run should:

- receive a typed input payload
- load scoped context
- call one or more LLMs with structured output requirements
- emit a typed artifact
- transition a workflow state machine

This preserves the spec's hierarchy while keeping the system debuggable.

### 3.3 Go-first control plane

The backend should own:

- ingestion scheduling
- deduplication
- research item triage
- taste scoring
- council reviews
- proposal tracking
- experiment dispatch
- manifest generation
- discovery board storage
- budget enforcement
- user-facing APIs
- audit logs

The backend should not own actual model training code. That belongs in isolated Python workloads.

### 3.4 Lightweight UI stance

For the internal dashboard, prefer a thin UI.

Recommended options:

- **Option A:** Go server-rendered UI using `templ` plus HTMX
- **Option B:** small Vite/React client over JSON APIs if the interface becomes more interactive

Do not default to Next.js for the first version. It adds operational and build complexity that the internal product does not need yet.

---

## 4. Functional Scope by Phase

### Phase A: Usable internal loop

This is the first version that should exist in production.

Included:

- source ingestion from Arxiv and selected GitHub/Hugging Face feeds
- deduplicated research item registry
- Scout workflow
- Architect workflow
- human review queue
- Engineer experiment dispatch to one compute backend
- Chronicler report generation
- discovery board
- working memory manifest
- experiment and artifact registry
- internal dashboard

Not included:

- automatic self-improvement
- full five-member council as a hard dependency
- multi-provider compute routing
- multi-tenant SaaS
- external publication pipeline

### Phase B: Governance and taste maturity

Add after the basic loop works:

- multi-model council review
- disagreement tracking
- taste calibration jobs
- predictive backtesting
- convergence detection
- portfolio allocation rules

### Phase C: Safe self-improvement

Add only after there is a benchmark suite for the system itself:

- prompt and workflow version experiments
- sandboxed staging of behavior changes
- regression evaluation
- rollback automation

Restrict this phase to:

- prompts
- routing policies
- scoring weights
- provider selection heuristics

Do not let the system rewrite core governance or deployment topology autonomously.

---

## 5. Proposed System Architecture

### 5.1 High-level design

The initial system should consist of:

- one Go application
- one Postgres instance
- one object storage bucket
- one job queue backed by Postgres
- one vector index layer inside Postgres
- one primary compute provider
- one internal UI

### 5.2 Recommended stack

#### Backend

- Go 1.24+
- `net/http` or `chi` for HTTP routing
- `pgx` plus `sqlc` for database access
- `goose` or `atlas` for migrations
- `river` for Postgres-backed jobs
- OpenTelemetry for tracing and metrics
- structured JSON logging

#### Persistence

- Postgres as the source of truth
- `pgvector` for semantic search in v1
- S3-compatible object storage for reports, logs, model artifacts, and manifests

Avoid introducing Redis, Kafka, and a separate vector database in v1 unless real scale forces it.

#### Frontend

- `templ` plus HTMX for the first internal dashboard

or

- Vite plus React if richer client-side interactions become necessary

#### Compute and execution

- Modal as the first compute backend
- Python Docker images for experiment execution
- fixed runner interface for train, eval, ablation, and report-generation jobs

### 5.3 Why Postgres-first

A lightweight system should minimize moving parts.

Postgres can handle:

- transactional state
- audit trails
- workflow metadata
- queues via River
- semantic retrieval via `pgvector`
- full-text search for documents and reports

That is enough for the first meaningful version.

Move to specialized components only when needed:

- Qdrant or similar if vector scale or latency becomes a real issue
- NATS or Kafka if event throughput grows beyond what database-backed jobs should handle
- Kubernetes only when single-service deployment and managed compute are no longer sufficient

---

## 6. Core Modules

The modular monolith should be organized around these modules.

### 6.1 Source Ingestion

Responsibilities:

- scheduled pulls from Arxiv, Semantic Scholar, GitHub, Hugging Face
- document normalization
- deduplication
- author and topic tagging
- source reliability and freshness metadata

Outputs:

- normalized `research_item`
- raw document snapshot
- embeddings
- ingestion audit event

### 6.2 Research Registry

Responsibilities:

- canonical record for papers, repos, datasets, model releases
- thread linkage
- status tracking
- provenance tracking

This becomes the source object every downstream workflow references.

### 6.3 Taste Engine

Responsibilities:

- compute initial scores from structural, community, and novelty signals
- maintain tunable weights
- store score breakdowns and confidence
- run backtesting and calibration jobs

Important design choice:

The taste engine should not be a single opaque model. It should be a scoring pipeline with versioned inputs, versioned weights, and explainable output fields.

### 6.4 Council Review

Responsibilities:

- run one or more model reviewers against a proposal
- aggregate structured scores
- detect disagreement
- record recommendations and vetoes

In the first production version, this can start as a smaller ensemble:

- Pragmatist
- Skeptic

Add the full five-role council later.

### 6.5 Workflow Orchestrator

Responsibilities:

- state transitions for Scout, Architect, Engineer, and Chronicler jobs
- retries and failure handling
- timeouts
- cancellation
- budget-aware dispatch

This module is the operational heart of the system.

### 6.6 Experiment Manager

Responsibilities:

- materialize experiment specs
- dispatch runs to compute providers
- track status and logs
- collect outputs
- attach reproducibility metadata

This module should expose a strict runner contract so every experiment produces consistent metadata.

### 6.7 Memory System

Responsibilities:

- deep memory retrieval across reports, proposals, outcomes, and discovery entries
- working memory manifest generation
- manifest versioning and rollback
- retrieval analytics

The working memory manifest should be treated as a first-class artifact with its own lifecycle.

### 6.8 Discovery Board

Responsibilities:

- append-only discovery events
- lightweight tagging
- relevance filters
- digest generation into manifests

Do not turn this into chat. Keep it strictly one-way and structured.

### 6.9 Reporting and Knowledge Base

Responsibilities:

- experiment reports
- proposal summaries
- weekly digests
- thread summaries
- searchable archive views

### 6.10 Budgeting and Governance

Responsibilities:

- budget caps
- run approval rules
- cost-to-progress checks
- pause and kill controls
- audit history

Unlike the original spec, this implementation should include hard budget controls from day one.

---

## 7. Recommended Data Model

The exact schema will evolve, but these are the core records that should exist early.

### Primary entities

- `research_items`
- `research_threads`
- `source_documents`
- `taste_scores`
- `proposals`
- `proposal_reviews`
- `experiments`
- `experiment_runs`
- `artifacts`
- `discovery_entries`
- `manifests`
- `model_configs`
- `provider_configs`
- `budget_policies`
- `audit_events`

### Important invariants

- every downstream record must reference a stable parent object
- every LLM-generated decision must store prompt version, model, and raw structured output
- every experiment run must store code version, environment version, seed, and cost
- every manifest must be reproducible from underlying source records

### Suggested schema direction

Use UUIDs and explicit status enums.

Avoid schemaless event blobs as the primary system of record. JSON columns are fine for secondary structured payloads, but not as the whole data model.

---

## 8. Agent Workflow Design

### 8.1 Scout workflow

Input:

- newly ingested research items
- active domain focus
- current manifest

Output:

- triage packet with relevance, novelty clues, dependencies, and suggested thread mapping

### 8.2 Architect workflow

Input:

- triaged research items
- historical context from memory
- budget constraints

Output:

- proposal with hypothesis, baselines, eval plan, compute estimate, and execution risk

### 8.3 Engineer workflow

Input:

- approved proposal
- experiment template
- provider selection

Output:

- structured run records
- artifacts
- failure notes
- discovery board entries

### 8.4 Chronicler workflow

Input:

- proposal
- run outputs
- discovery entries
- historical thread context

Output:

- experiment report
- thread summary update
- manifest candidate updates

### 8.5 Handoff contract

Every handoff should have:

- summary
- structured facts
- uncertainties
- risks
- references to source records
- recommended next actions

This is more important than trying to make the agents feel human.

---

## 9. Taste Function Implementation Strategy

The original spec is right to treat taste as central. For implementation, it needs to become a versioned, testable subsystem.

### 9.1 V1 taste score structure

Start with a weighted score composed of:

- novelty signals
- cross-domain linkage signals
- tractability signals
- impact proxies
- community velocity signals
- internal strategic fit

Every score should store:

- raw component values
- normalized values
- final weighted score
- confidence
- scoring version

### 9.2 Calibration and tuning

Implement the spec's three tuning loops explicitly:

- retrospective analysis
- researcher-prior distillation
- self-play on internal proposals

Treat researcher priors as a configurable bias term, not as the objective function.

### 9.3 Ground-truth evaluation jobs

Implement three separate evaluation jobs:

- **convergence detection**
- **predictive backtesting**
- **internal consistency**

Each job should write structured results to the database so score-version performance can be compared over time.

### 9.4 Hard requirement

Do not ship a taste function that only returns a number.

It must produce:

- score breakdown
- explanation fields
- version metadata
- evaluation results

Without that, it cannot be tuned safely.

---

## 10. Council Implementation Strategy

The council should not block the first usable version.

### 10.1 V1 governance model

For the first build:

- use a small structured review ensemble
- keep human approval in the loop for costly runs
- log reviewer disagreement

### 10.2 Phase-up path

Move through these stages:

1. Single reviewer rubric
2. Two-reviewer ensemble
3. Full five-member council with weighted aggregation
4. Automated routing based on disagreement and confidence

This preserves the spec's intent without forcing maximum complexity on day one.

---

## 11. Compute and Execution Design

### 11.1 Provider strategy

Start with one provider:

- Modal

Do not build a broad multi-provider abstraction before there is real need. Define a provider interface in Go, but implement only one provider well.

### 11.2 Runner contract

Every execution job should accept a standard spec:

- experiment ID
- code reference
- dataset references
- environment definition
- hyperparameters
- budget constraints
- artifact upload target

Every execution job should emit:

- status transitions
- logs
- metric snapshots
- cost data
- artifact metadata
- structured final result

### 11.3 Python boundary

Python should live behind a narrow execution interface:

- experiment template entrypoints
- evaluation scripts
- report helpers if needed

The control plane should never depend on Python processes to remain healthy.

---

## 12. Observability and Reliability

This system will fail constantly if it is not instrumented well.

### Required from the start

- request tracing
- workflow tracing
- queue metrics
- provider latency metrics
- cost accounting
- retry counts
- failure taxonomies
- audit logs for all model decisions

### Reliability principles

- every workflow step must be idempotent
- retries must be bounded
- side effects must be recorded after durable state transitions
- partial failure is normal and should be represented explicitly
- cancellation and pause need to be first-class operations

---

## 13. Security and Safety Constraints

Even for an internal system, this needs explicit boundaries.

### Required controls

- secret isolation for provider credentials
- signed artifact references
- execution sandboxing
- explicit allowlists for tool use inside runners
- budget caps per thread and per time window
- human approval for high-cost or high-risk runs
- append-only audit log for governance decisions

### Self-improvement rule

Before benchmarked system evaluation exists, self-improvement must be limited to:

- prompts
- templates
- scoring weights
- routing heuristics

No autonomous codebase mutation in early versions.

---

## 14. Build Phases

### Phase 0: Foundation

Target outcome:

- a deployable Go application with persistence, jobs, and basic UI

Deliverables:

- Postgres schema and migrations
- River-backed job system
- source ingestion framework
- research item registry
- object storage integration
- basic dashboard shell
- provider interface with Modal adapter
- audit logging

### Phase 1: Scout and Registry

Target outcome:

- continuous ingestion and triage in one domain

Deliverables:

- Arxiv ingestion
- GitHub and Hugging Face ingestion
- deduplication and normalization
- Scout workflow
- first-pass taste scoring
- search and filters in dashboard

### Phase 2: Proposal Loop

Target outcome:

- proposals created from ingested items and reviewed internally

Deliverables:

- Architect workflow
- proposal schema
- human approval queue
- small reviewer ensemble
- budget estimation
- thread creation and management

### Phase 3: Experiment Execution

Target outcome:

- approved proposals can run real experiments

Deliverables:

- experiment templates
- run dispatcher
- Python runner contract
- run log ingestion
- artifact tracking
- cost accounting
- kill and pause controls

### Phase 4: Chronicler and Memory

Target outcome:

- outputs become reusable institutional knowledge

Deliverables:

- Chronicler workflow
- discovery board
- report generation
- manifest generation
- memory retrieval
- weekly digest generation

### Phase 5: Taste and Council Maturity

Target outcome:

- governance quality improves through measurable calibration

Deliverables:

- convergence detection jobs
- predictive backtesting
- internal consistency scoring
- reviewer disagreement analysis
- full council expansion if justified

### Phase 6: Safe Optimization

Target outcome:

- bounded self-improvement of prompts, routing, and weights

Deliverables:

- benchmark suite for lab behavior
- staging lane for config changes
- automated comparison reports
- rollback automation

---

## 15. Suggested Repository Shape

```text
/cmd/lab
/internal/api
/internal/app
/internal/audit
/internal/budget
/internal/council
/internal/db
/internal/discovery
/internal/experiments
/internal/ingest
/internal/llm
/internal/manifests
/internal/memory
/internal/providers
/internal/proposals
/internal/research
/internal/taste
/internal/workflows
/internal/ui
/pkg/types
/migrations
/runners/python
/templates
```

This structure keeps the Go app cohesive while giving experiment runners a clearly separated home.

---

## 16. What Changes From the Original Spec

This plan intentionally deviates from the original document in a few places.

### Kept as core ideas

- hierarchical planner/worker structure
- discovery board
- dual memory system
- research taste as a differentiator
- council-style governance
- eventual self-improvement

### Changed for implementation realism

- Go control plane instead of a likely Python-heavy orchestration layer
- modular monolith instead of distributed services
- Postgres plus `pgvector` instead of multiple storage systems at the start
- one compute provider first
- thin internal UI instead of a heavier web stack
- hard budget controls from day one
- self-improvement delayed until the system can evaluate itself properly
- council introduced progressively rather than as a launch prerequisite

These changes reduce implementation risk without compromising the long-term architecture.

---

## 17. Immediate Next Steps

The next document after this one should be a technical design for Phase 0 and Phase 1.

That design should specify:

- database schema
- queue/job types
- provider interfaces
- ingestion sources and polling strategy
- first research domain
- first experiment template
- dashboard screens
- LLM prompt contracts for Scout and Architect workflows

If execution starts immediately, the first engineering target should be:

> ingest research items, triage them, score them, and present an approval-ready proposal queue from a Go application backed by Postgres

That is the smallest version of the lab that actually starts behaving like a lab.
