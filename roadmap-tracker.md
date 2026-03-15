# AutoLab Roadmap Tracker

## Current State

The repository currently has:

- Go control-plane scaffold
- Postgres schema and migrations
- Docker + Adminer local stack
- Arxiv ingestion into `research_items`
- autonomous background discovery loop
- PDF hydration into:
  - raw `source_pdf` artifacts
  - extracted `full_text` `source_documents`
- first Scout layer with persisted `scout_findings`
- first-pass `taste_scores`
- Architect draft proposal generation with thread creation/reuse
- reviewer pass with proposal reviews and manual approval endpoint
- Engineer dispatch/sync with experiments, experiment runs, eval-log artifacts, and discovery entries
- internal read APIs for inbox, scout findings, proposals, experiments, and manifests

## V1 Goal

V1 is complete when the system can run a usable internal research loop:

1. ingest research items from multiple sources
2. triage them with Scout workers
3. escalate promising items into Architect proposals
4. approve promising proposals
5. run experiments through Engineer
6. generate reports and manifest updates through Chronicler
7. retain durable memory and retrieval across papers, runs, and reports

## Immediate Next Steps

### In Progress

- Chronicler reports and manifest generation
- moving from heuristic Scout/Architect/Reviewer logic toward model-backed agents

### Next Up

1. replace heuristic Scout profiles with model-backed Scout workers
2. replace heuristic Architect/Reviewer logic with model-backed agents
3. implement Engineer dispatch to Modal
4. harden experiment templates, richer sync, and cost accounting
5. implement Chronicler reports and manifest rebuilds
6. populate `memory_chunks` and retrieval
7. build internal dashboard views for inbox, findings, proposals, runs, and manifests

## Remaining Work For V1

### Discovery

- multi-source ingestion beyond Arxiv
- Scout-driven hydration recommendations
- LLM-backed Scout subagents working in parallel by topic/source

### Taste

- first-class `taste_scores`
- score versioning and calibration
- retrospective and backtesting jobs

### Planning

- proposal revision loop
- richer reviewer/council UX
- approval queue UI

### Execution

- experiment templates
- Modal provider integration
- run logs and cost accounting
- kill/pause controls

### Memory

- chunking and embeddings
- deep retrieval over papers and reports
- working memory manifest generation

### Reporting

- Chronicler report generation
- weekly digests
- thread summaries

### Product/Operations

- richer UI
- integration tests
- deploy scripts
- observability and audit coverage across workflows

## Final Vision

The final system goes beyond V1 into a continuously running autonomous research lab:

- Scout swarms across Arxiv, web search, GitHub, Hugging Face, Semantic Scholar, and more
- Architect sub-planners owning long-lived research threads
- Engineer workers running experiments across multiple compute providers
- Chroniclers continuously summarizing and updating memory
- multi-model Council governing direction, quality, and resource allocation
- calibrated taste engine with backtesting, convergence detection, and disagreement tracking
- portfolio allocation across moonshots, core research, and micro-experiments
- bounded self-improvement of prompts, routing, taste weights, and infrastructure policies
- eventually multi-user productization and externalization if desired

## Final Vision Remaining

### Governance

- full multi-model Council
- disagreement rounds
- veto logic
- resource allocator

### Research Engine

- richer multi-agent decomposition
- thread ownership and long-running research programs
- ablation planning and experiment portfolio management

### Taste

- convergence detection
- predictive backtesting
- internal consistency metrics
- researcher-prior tuning

### Self-Improvement

- benchmark suite for the lab itself
- staged rollout of prompt/policy changes
- rollback and regression detection

### Platform

- internal dashboard maturity
- collaborative/supervised modes
- external platform evaluation

## Execution Order

The fastest path remains:

1. finish autonomous discovery loop
2. build approval flow
3. harden Engineer execution
4. build Chronicler + manifest
5. then add Council/taste maturity
6. then add safe self-improvement
