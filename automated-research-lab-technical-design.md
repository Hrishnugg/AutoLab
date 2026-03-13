# Automated AI/ML Research Lab

## Technical Design

This document defines the concrete technical contract for the first implementation of the Automated Research Lab.

It is intentionally narrower and more operational than the product spec and implementation plan. The goal is to answer:

- what runs in Go
- what runs in Python
- what data is persisted
- what workflows exist
- what APIs the app exposes
- what jobs the system schedules
- what can ship first without blocking the rest of the vision

---

## 1. System Boundary

### Control plane

The Go application owns:

- source ingestion
- normalization and deduplication
- workflow orchestration
- LLM calls for Scout, Architect, Council, and Chronicler steps
- taste scoring
- proposal approval flow
- experiment dispatch
- manifest generation
- discovery board persistence
- audit trails
- dashboard and internal APIs

### Execution plane

Python runners own:

- experiment scripts
- evaluation scripts
- task-specific ML logic
- artifact production
- metrics emission during runs

The Go backend must remain healthy even if all Python runners are down.

---

## 2. Deployment Shape

### Initial deployment units

- `lab-api`
  - Go binary
  - HTTP API
  - background workers
  - scheduler
- `postgres`
  - primary transactional store
  - `pgvector` for retrieval
- `object-storage`
  - reports
  - artifacts
  - raw snapshots
  - manifests
- `modal`
  - experiment execution backend

### Non-goals for initial deployment

- Kubernetes
- microservices
- multiple compute providers
- multiple vector databases
- real-time websockets

---

## 3. Core Data Model

The system should use Postgres as the source of truth. JSON columns are allowed for structured payloads, but the main entities should remain relational and strongly typed.

### 3.1 `research_items`

Canonical records for papers, repos, datasets, blog posts, model releases, and other ingested research artifacts.

Fields:

- `id UUID PK`
- `kind TEXT`
  - `paper`
  - `repo`
  - `dataset`
  - `model`
  - `blog_post`
- `source TEXT`
  - `arxiv`
  - `github`
  - `huggingface`
  - `semantic_scholar`
- `external_id TEXT`
- `title TEXT`
- `summary TEXT`
- `canonical_url TEXT`
- `published_at TIMESTAMPTZ`
- `status TEXT`
  - `ingested`
  - `triaged`
  - `threaded`
  - `archived`
- `domain TEXT`
- `subdomain TEXT`
- `authors JSONB`
- `tags JSONB`
- `metadata JSONB`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

Constraints:

- unique on `(source, external_id)`

### 3.2 `source_documents`

Raw snapshots and normalized text derived from a `research_item`.

Fields:

- `id UUID PK`
- `research_item_id UUID FK`
- `content_type TEXT`
  - `abstract`
  - `full_text`
  - `readme`
  - `model_card`
  - `dataset_card`
- `storage_uri TEXT`
- `checksum TEXT`
- `token_count INT`
- `extracted_text TEXT`
- `metadata JSONB`
- `created_at TIMESTAMPTZ`

### 3.3 `memory_chunks`

Chunked retrieval records for semantic search.

Fields:

- `id UUID PK`
- `source_document_id UUID FK`
- `research_item_id UUID FK`
- `chunk_index INT`
- `content TEXT`
- `embedding VECTOR`
- `metadata JSONB`
- `created_at TIMESTAMPTZ`

Indexes:

- vector index on `embedding`
- btree index on `research_item_id`

### 3.4 `research_threads`

Tracks coherent lines of inquiry across multiple related research items, proposals, experiments, and reports.

Fields:

- `id UUID PK`
- `slug TEXT UNIQUE`
- `title TEXT`
- `goal TEXT`
- `status TEXT`
  - `active`
  - `paused`
  - `stalled`
  - `completed`
  - `archived`
- `priority INT`
- `domain TEXT`
- `owner_kind TEXT`
  - `architect`
  - `council`
  - `human`
- `owner_ref TEXT`
- `current_manifest_id UUID NULL`
- `metadata JSONB`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

### 3.5 `thread_items`

Join table linking `research_items` to `research_threads`.

Fields:

- `thread_id UUID FK`
- `research_item_id UUID FK`
- `relationship TEXT`
  - `seed`
  - `related_work`
  - `baseline`
  - `follow_up`
- `created_at TIMESTAMPTZ`

Primary key:

- `(thread_id, research_item_id, relationship)`

### 3.6 `taste_score_versions`

Tracks versioned scoring logic so backtests and live scores are comparable.

Fields:

- `id UUID PK`
- `name TEXT UNIQUE`
- `description TEXT`
- `weights JSONB`
- `normalization JSONB`
- `status TEXT`
  - `draft`
  - `active`
  - `retired`
- `created_at TIMESTAMPTZ`

### 3.7 `taste_scores`

Versioned scores for research items and proposals.

Fields:

- `id UUID PK`
- `target_kind TEXT`
  - `research_item`
  - `proposal`
- `target_id UUID`
- `version_id UUID FK`
- `novelty_score NUMERIC(5,2)`
- `bridging_score NUMERIC(5,2)`
- `tractability_score NUMERIC(5,2)`
- `impact_score NUMERIC(5,2)`
- `community_score NUMERIC(5,2)`
- `strategic_fit_score NUMERIC(5,2)`
- `final_score NUMERIC(5,2)`
- `confidence NUMERIC(5,2)`
- `explanation JSONB`
- `signals JSONB`
- `scored_at TIMESTAMPTZ`

Indexes:

- `(target_kind, target_id, scored_at DESC)`

### 3.8 `prompt_versions`

Versioned prompt templates used for LLM workflows.

Fields:

- `id UUID PK`
- `name TEXT`
- `role TEXT`
  - `scout`
  - `architect`
  - `reviewer`
  - `chronicler`
  - `manifest`
- `version TEXT`
- `template TEXT`
- `output_schema JSONB`
- `status TEXT`
  - `draft`
  - `active`
  - `retired`
- `created_at TIMESTAMPTZ`

Unique key:

- `(name, version)`

### 3.9 `llm_runs`

Complete audit trail of model invocations.

Fields:

- `id UUID PK`
- `workflow_run_id UUID NULL`
- `prompt_version_id UUID FK NULL`
- `model_provider TEXT`
- `model_name TEXT`
- `input_tokens INT`
- `output_tokens INT`
- `latency_ms INT`
- `request_payload JSONB`
- `response_payload JSONB`
- `structured_output JSONB`
- `status TEXT`
  - `succeeded`
  - `failed`
  - `timed_out`
- `error TEXT NULL`
- `created_at TIMESTAMPTZ`

### 3.10 `proposals`

Architect outputs that propose a concrete research plan.

Fields:

- `id UUID PK`
- `thread_id UUID FK`
- `source_research_item_id UUID FK NULL`
- `title TEXT`
- `summary TEXT`
- `hypothesis TEXT`
- `execution_plan JSONB`
- `baselines JSONB`
- `evaluation_plan JSONB`
- `compute_estimate JSONB`
- `risk_assessment JSONB`
- `status TEXT`
  - `draft`
  - `under_review`
  - `approved`
  - `rejected`
  - `scheduled`
  - `superseded`
  - `cancelled`
- `created_by TEXT`
- `approved_by TEXT NULL`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

### 3.11 `proposal_reviews`

Structured reviewer outputs from the Council or smaller ensembles.

Fields:

- `id UUID PK`
- `proposal_id UUID FK`
- `reviewer_role TEXT`
- `model_provider TEXT`
- `model_name TEXT`
- `primary_axis TEXT`
- `scores JSONB`
- `recommendation TEXT`
  - `approve`
  - `revise`
  - `reject`
  - `veto`
- `reasoning JSONB`
- `disagreement_flags JSONB`
- `llm_run_id UUID FK NULL`
- `created_at TIMESTAMPTZ`

### 3.12 `experiments`

Experiment definitions derived from approved proposals.

Fields:

- `id UUID PK`
- `proposal_id UUID FK`
- `thread_id UUID FK`
- `name TEXT`
- `objective TEXT`
- `template_name TEXT`
- `spec JSONB`
- `status TEXT`
  - `draft`
  - `queued`
  - `running`
  - `succeeded`
  - `failed`
  - `cancelled`
  - `paused`
- `budget_cents BIGINT`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

### 3.13 `experiment_runs`

Concrete executions of an experiment.

Fields:

- `id UUID PK`
- `experiment_id UUID FK`
- `provider_name TEXT`
- `provider_run_id TEXT`
- `status TEXT`
  - `queued`
  - `starting`
  - `running`
  - `succeeded`
  - `failed`
  - `cancelled`
  - `timed_out`
- `code_ref TEXT`
- `dataset_refs JSONB`
- `environment_ref TEXT`
- `seed INT`
- `config JSONB`
- `metrics JSONB`
- `cost_cents BIGINT`
- `started_at TIMESTAMPTZ NULL`
- `finished_at TIMESTAMPTZ NULL`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

### 3.14 `artifacts`

Artifacts produced by experiment runs and reports.

Fields:

- `id UUID PK`
- `owner_kind TEXT`
  - `experiment_run`
  - `proposal`
  - `report`
  - `manifest`
- `owner_id UUID`
- `artifact_kind TEXT`
  - `checkpoint`
  - `eval_log`
  - `figure`
  - `report_md`
  - `report_json`
  - `manifest`
- `storage_uri TEXT`
- `content_type TEXT`
- `checksum TEXT`
- `size_bytes BIGINT`
- `metadata JSONB`
- `created_at TIMESTAMPTZ`

### 3.15 `discovery_entries`

Append-only notes that allow passive cross-agent information sharing.

Fields:

- `id UUID PK`
- `thread_id UUID FK NULL`
- `proposal_id UUID FK NULL`
- `experiment_run_id UUID FK NULL`
- `source_workflow TEXT`
  - `scout`
  - `architect`
  - `engineer`
  - `chronicler`
  - `human`
- `entry_type TEXT`
  - `insight`
  - `dead_end`
  - `warning`
  - `anomaly`
  - `optimization`
  - `result`
- `title TEXT`
- `body TEXT`
- `payload JSONB`
- `created_at TIMESTAMPTZ`

### 3.16 `reports`

Canonical research reports produced by the Chronicler.

Fields:

- `id UUID PK`
- `thread_id UUID FK`
- `proposal_id UUID FK NULL`
- `experiment_id UUID FK NULL`
- `title TEXT`
- `summary TEXT`
- `conclusions JSONB`
- `open_questions JSONB`
- `storage_uri TEXT`
- `status TEXT`
  - `draft`
  - `published`
  - `superseded`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

### 3.17 `manifests`

Versioned working memory manifests.

Fields:

- `id UUID PK`
- `thread_id UUID FK NULL`
- `scope TEXT`
  - `global`
  - `thread`
- `version INT`
- `status TEXT`
  - `draft`
  - `published`
  - `rolled_back`
- `summary TEXT`
- `storage_uri TEXT`
- `source_refs JSONB`
- `metadata JSONB`
- `created_at TIMESTAMPTZ`

Unique key:

- `(scope, thread_id, version)`

### 3.18 `provider_configs`

Logical provider configuration records.

Fields:

- `id UUID PK`
- `provider_name TEXT UNIQUE`
- `kind TEXT`
  - `compute`
  - `llm`
- `enabled BOOLEAN`
- `config JSONB`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

### 3.19 `budget_policies`

Controls for proposal and experiment approval.

Fields:

- `id UUID PK`
- `scope TEXT`
  - `global`
  - `thread`
  - `proposal`
- `scope_ref UUID NULL`
- `max_run_cost_cents BIGINT NULL`
- `max_thread_cost_cents BIGINT NULL`
- `requires_human_approval BOOLEAN`
- `kill_switch_threshold JSONB`
- `enabled BOOLEAN`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

### 3.20 `workflow_runs`

State machine execution records for agent workflows.

Fields:

- `id UUID PK`
- `workflow_kind TEXT`
  - `ingest`
  - `scout`
  - `architect`
  - `review`
  - `engineer_dispatch`
  - `engineer_sync`
  - `chronicler`
  - `manifest_rebuild`
  - `taste_backtest`
- `target_kind TEXT`
- `target_id UUID`
- `status TEXT`
  - `queued`
  - `running`
  - `succeeded`
  - `failed`
  - `cancelled`
- `attempt INT`
- `input_payload JSONB`
- `output_payload JSONB`
- `error TEXT NULL`
- `started_at TIMESTAMPTZ NULL`
- `finished_at TIMESTAMPTZ NULL`
- `created_at TIMESTAMPTZ`

### 3.21 `audit_events`

Immutable operational and governance log.

Fields:

- `id UUID PK`
- `actor_kind TEXT`
  - `system`
  - `workflow`
  - `human`
  - `provider`
- `actor_ref TEXT`
- `event_type TEXT`
- `target_kind TEXT`
- `target_id UUID NULL`
- `payload JSONB`
- `created_at TIMESTAMPTZ`

---

## 4. Workflow State Machines

### 4.1 Ingestion workflow

Steps:

1. fetch source feed
2. normalize source payload
3. upsert `research_item`
4. persist raw source document
5. queue embedding job
6. queue Scout triage if item is new

Failure handling:

- item-level failures should not fail the whole feed pull

### 4.2 Scout workflow

Input:

- `research_item`
- active domain rules
- current manifest

Output:

- triage payload
- optional thread assignment
- optional discovery entry

Transitions:

- `ingested -> triaged`
- `ingested -> archived`

### 4.3 Architect workflow

Input:

- triaged `research_item`
- related thread context
- retrieved memory context
- active budget policy

Output:

- `proposal`
- optional `research_thread`
- optional `taste_score`

Transitions:

- `triaged -> proposal draft`

### 4.4 Review workflow

Input:

- proposal
- review model config
- active review prompt version

Output:

- `proposal_review`
- aggregated decision

Transitions:

- `draft -> under_review -> approved`
- `draft -> under_review -> rejected`
- `draft -> under_review -> revise`

### 4.5 Engineer dispatch workflow

Input:

- approved proposal
- experiment template
- provider config

Output:

- `experiment`
- `experiment_run`
- provider run launch

Transitions:

- `approved -> scheduled -> queued -> running`

### 4.6 Engineer sync workflow

Input:

- running experiment run
- provider status

Output:

- metrics updates
- artifacts
- discovery entries
- final run state

Transitions:

- `running -> succeeded`
- `running -> failed`
- `running -> cancelled`

### 4.7 Chronicler workflow

Input:

- proposal
- run results
- artifacts
- discovery entries
- retrieved context

Output:

- `report`
- `discovery_entry` if needed
- manifest rebuild request

### 4.8 Manifest rebuild workflow

Input:

- latest active threads
- recent reports
- recent discovery entries
- budget and council state

Output:

- new `manifest`
- published artifact

---

## 5. Job Types

These should be implemented as River jobs.

### Required initial jobs

- `ingest.arxiv.pull`
- `ingest.github.pull`
- `ingest.huggingface.pull`
- `documents.embed`
- `research.scout.triage`
- `research.architect.propose`
- `research.review.proposal`
- `research.engineer.dispatch`
- `research.engineer.sync`
- `research.chronicler.report`
- `memory.manifest.rebuild`

### Deferred jobs

- `taste.backtest.predictive`
- `taste.evaluate.convergence`
- `taste.evaluate.internal_consistency`
- `reports.digest.weekly`

### Job payload rules

Every job payload must include:

- stable target ID
- idempotency key
- correlation ID
- initiating actor

---

## 6. API Surface

The API should stay internal and narrow.

### 6.1 Health and readiness

- `GET /healthz`
- `GET /readyz`

### 6.2 Research items

- `GET /api/v1/research-items`
- `GET /api/v1/research-items/{id}`
- `POST /api/v1/research-items/{id}/archive`

### 6.3 Threads

- `GET /api/v1/threads`
- `GET /api/v1/threads/{id}`

### 6.4 Proposals

- `GET /api/v1/proposals`
- `GET /api/v1/proposals/{id}`
- `POST /api/v1/proposals/{id}/approve`
- `POST /api/v1/proposals/{id}/reject`
- `POST /api/v1/proposals/{id}/request-revision`

### 6.5 Experiments

- `GET /api/v1/experiments`
- `GET /api/v1/experiments/{id}`
- `POST /api/v1/experiments/{id}/pause`
- `POST /api/v1/experiments/{id}/cancel`

### 6.6 Discovery board

- `GET /api/v1/discovery`
- `POST /api/v1/discovery`

### 6.7 Manifests

- `GET /api/v1/manifests/current`
- `GET /api/v1/manifests/{id}`
- `POST /api/v1/manifests/rebuild`

### 6.8 Admin

- `GET /api/v1/admin/providers`
- `GET /api/v1/admin/budgets`
- `GET /api/v1/admin/workflows`

---

## 7. Structured LLM Contracts

Every LLM workflow should return validated JSON, not freeform prose as the system of record.

### 7.1 Scout output

Required fields:

- `relevance_score`
- `novelty_signals`
- `key_claims`
- `dependencies`
- `thread_suggestion`
- `triage_decision`
- `reasoning_summary`

### 7.2 Architect output

Required fields:

- `proposal_title`
- `hypothesis`
- `why_now`
- `baseline_plan`
- `experiment_plan`
- `evaluation_plan`
- `compute_estimate`
- `key_risks`
- `go_no_go_recommendation`

### 7.3 Reviewer output

Required fields:

- `scores`
- `recommendation`
- `primary_axis_reasoning`
- `secondary_axis_reasoning`
- `cross_axis_tensions`
- `hard_veto`

### 7.4 Chronicler output

Required fields:

- `report_title`
- `executive_summary`
- `methodology`
- `results`
- `interpretation`
- `failures`
- `open_questions`
- `recommended_next_steps`

### 7.5 Manifest output

Required fields:

- `active_threads`
- `priority_findings`
- `known_dead_ends`
- `budget_watch_items`
- `recent_discoveries`
- `council_or_review_notes`

---

## 8. Provider Interface

The Go backend should define a single compute provider interface:

```go
type ComputeProvider interface {
	Name() string
	LaunchRun(ctx context.Context, spec RunSpec) (ProviderRun, error)
	GetRun(ctx context.Context, providerRunID string) (ProviderRunStatus, error)
	CancelRun(ctx context.Context, providerRunID string) error
}
```

### `RunSpec`

Fields:

- experiment ID
- run ID
- template name
- image reference
- command
- environment variables
- timeout
- budget limit
- artifact upload target

### Provider implementation order

1. Modal
2. second provider only after actual load or cost pressure

---

## 9. Dashboard Screens

Initial internal UI should expose:

- research inbox
- proposal queue
- thread detail view
- experiment run monitor
- discovery board
- current manifest
- admin workflow and budget panel

No design effort should go into external-user account management yet.

---

## 10. Operational Rules

### Required invariants

- all workflow steps must be idempotent
- all model calls must be logged
- all experiment runs must be reproducible from stored metadata
- all approvals and rejections must be auditable
- all manifests must be versioned

### Required manual controls

- approve proposal
- reject proposal
- pause experiment
- cancel experiment
- trigger manifest rebuild

### Required budget controls

- global monthly budget
- per-thread budget
- per-run max cost
- human approval for runs above threshold

---

## 11. What Must Exist Before Self-Improvement

Before any autonomous tuning or system modification is allowed, the following must exist:

- benchmark suite for proposal quality
- benchmark suite for experiment execution quality
- benchmark suite for manifest usefulness
- score-version comparison reports
- rollbackable prompt and weight versioning

Until then, the system may optimize prompts and weights only through operator-approved changes.

---

## 12. Immediate Build Order

Build in this order:

1. Go app skeleton and config
2. Postgres schema and migrations
3. ingestion jobs
4. research inbox API and UI
5. Scout workflow
6. Architect workflow
7. proposal approval flow
8. experiment dispatch and sync
9. Chronicler reports
10. manifest rebuild

This produces a real, working internal lab loop without waiting on every advanced feature.
