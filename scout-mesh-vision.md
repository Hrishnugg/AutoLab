# Scout Mesh Vision

## Purpose

This document captures the full intended direction for Scout as a real discovery network, not just a single triage pass over newly ingested items.

The implementation on `main` now includes the first durable mesh layer:

- `discovery_batches` as the run-level unit
- `discovery_tasks` as the durable task graph
- `scout_evidence` as the raw pre-merge evidence layer
- `merge_candidate` as the only path that writes the public merged Scout read model
- one-hop child task fan-out for corroboration, hydration, and scheduled revisit scans

This document describes both:

1. what the current mesh v1 implements
2. what the larger Scout mesh should become over time

## Core Idea

Scout should operate as a bounded discovery mesh:

- many narrow discovery workers search and score bounded tasks
- canonicalization merges duplicate sightings into one `research_item`
- raw evidence accumulates per canonical item in `scout_evidence`
- a merge worker produces one merged candidate decision per canonical item
- downstream systems consume only the merged output

The key contract is:

- upstream: many discovery tasks
- middle: one canonical candidate with many evidence records
- downstream: one merged decision for that candidate

## Why This Exists

The old model was:

- source sync
- generic Scout run
- merged result

That was workable, but too coarse. It made it hard to represent:

- cross-source corroboration
- one-hop follow-up work
- delayed revisit scans
- durable task lineage
- raw pre-merge evidence separate from the final read model

The mesh fixes that without forcing Architect, Reviewer, Council, Engineer, or Chronicler to change how they read Scout outputs.

## Canonical Data Flow

```mermaid
flowchart LR
    A["Discovery Batch"] --> B["Root source_scan tasks"]
    B --> C["Source adapters"]
    C --> D["Canonical research_items + observations"]
    D --> E["scout_evidence"]
    E --> F["merge_candidate"]
    F --> G["scout_findings (merged__all)"]
    F --> H["taste_scores"]
    E --> I["corroborate"]
    E --> J["hydrate_paper"]
    F --> K["scheduled revisit source_scan"]
```

## Current V1 Mesh

### Durable objects

- `discovery_batches`
  - one manual, background, or revisit-triggered discovery run
- `discovery_tasks`
  - durable bounded work units
- `scout_evidence`
  - append-only raw evidence before merge
- `workflow_runs`
  - execution/attempt substrate for each task

### Task kinds

- `source_scan`
- `corroborate`
- `hydrate_paper`
- `merge_candidate`

### Public downstream contract

The rest of the lab still reads:

- canonical `research_items`
- merged `scout_findings`
- merged `taste_scores`

That compatibility is intentional. The mesh is an internal execution upgrade, not a platform-wide rewrite.

## Current Spawn Rules

The v1 mesh is deliberately bounded.

### Allowed fan-out

- `source_scan`
  - may enqueue `merge_candidate`
  - may enqueue `corroborate`
  - may enqueue `hydrate_paper`
- `corroborate`
  - may enqueue `merge_candidate`
- `hydrate_paper`
  - may enqueue `merge_candidate`
- `merge_candidate`
  - may enqueue one future revisit `source_scan`

### Forbidden in v1

- recursive planners
- arbitrary grandchildren
- uncontrolled task spawning
- portfolio-wide direction planning
- autonomous web exploration in the default background path

This keeps the mesh agentic enough to be useful without turning discovery into uncontrolled cost sprawl.

## Candidate Lifecycle

### 1. Root planning

`POST /api/v1/admin/discovery/sync` or the background loop creates a `discovery_batch`.

That batch seeds one root `source_scan` task per enabled `source + topic_shard`.

### 2. Source scan

A `source_scan` task:

- fetches candidates from one source/shard/query
- persists canonical `research_items`
- persists `research_item_observations`
- evaluates the resulting observations through the source-specialized Scout logic
- writes raw `scout_evidence`
- enqueues `merge_candidate`
- optionally enqueues `corroborate`
- optionally enqueues `hydrate_paper`

### 3. Corroboration

A `corroborate` task:

- now runs for paper, repo, and model items in the bounded mesh
- searches alternate sources appropriate to the item type
- uses source-specific corroboration surfaces for repos and models
- persists any new observations
- writes more `scout_evidence`
- re-enqueues `merge_candidate`

### 4. Hydration

A `hydrate_paper` task:

- runs only for paper items with strong evidence but missing PDF/full text
- uses the existing full-text hydration path
- re-enqueues `merge_candidate`

### 5. Merge

A `merge_candidate` task:

- loads the latest `scout_evidence` for one canonical item
- applies the current weighted merge policy
- normalizes the recommendation by item kind
- writes the public merged output:
  - `scout_findings` with `scout_key = merged__all`
  - `taste_scores`
- preserves `direction_key`, `direction_summary`, and `predicted_horizon_days`
- may schedule one delayed revisit scan for strong directions

### 6. Downstream use

Architect and everything after it continue to consume only the merged read model.

## Why `scout_evidence` Exists

`scout_evidence` is the most important structural addition in the mesh.

It separates:

- raw observation-level Scout judgments

from:

- the final merged candidate decision

That gives the system:

- task lineage
- auditable source attribution
- merge replayability
- better future dashboarding
- room for richer corroboration and disagreement handling

Without `scout_evidence`, Scout can only expose its final answer, not how it got there.

## Directionality

The current mesh uses lightweight directional memory:

- `direction_key`
- `direction_summary`
- `predicted_horizon_days`

These are generated at merge time and used for:

- convergence detection in taste calibration
- revisit scan scheduling

The current mesh now persists separate `discovery_direction_watches` records so direction state, agenda sources, and revisit policy survive across merge cycles. Operators can also manually pause or dismiss a direction to suppress future revisit work.

## What Is Implemented Now

The codebase currently implements:

- durable discovery batches and tasks
- task execution through `workflow_runs`
- root planning from discovery sync
- merge-only reruns from `POST /api/v1/admin/scout/run`
- raw evidence persistence
- source-scan -> corroborate/hydrate -> merge task flow
- OpenAlex plus Semantic Scholar paper-search coverage inside the bounded source mesh
- a benchmark-adjacent public papers surface via Hugging Face Papers, filling the old Papers with Code slot pragmatically
- revisit scans with queue dedupe on `direction_key + topic_shard`
- planner-built multi-source follow-up agendas for strong merged directions
- `discovery_direction_watches` for persistent direction planning state and operator watch controls
- persisted hybrid direction plans with:
  - deterministic baseline candidates
  - provider-generated additive candidates
  - bounded selector policy
  - task linkage back to plan candidates
- shared `prompt_versions` and `llm_runs` trace persistence for discovery agenda planning
- first-class `releasefeeds` for official lab/framework feeds and bounded `socialnews` for early-signal shadow discovery
- revisit timing that now considers watch history and corroboration breadth
- direction-level publishing into the discovery board
- read APIs for:
  - discovery batches
  - discovery tasks
  - scout evidence
  - discovery direction watches
  - discovery direction detail with recent task history and task summaries
  - discovery direction plans and persisted candidate queries

## What Is Still Deferred

The current mesh is not the end state.

### Deferred intentionally

- portfolio-level direction watchlists
- recursive planners
- multi-provider Scout seat composition
- source-specific model routing beyond the default analysis provider
- deeper corroboration strategy beyond the current one-hop repo/model expansion
- web search in the automatic background path
- more open-ended semantic planning beyond the current bounded hybrid agenda planner

### Still missing for the final vision

- deeper semantic planners beyond the current source-templated agendas
- explicit Scout worker identity and specialization beyond source/shard
- better revisit cadence policies
- richer repo/model corroboration strategies and benchmark surfaces
- cross-direction clustering and trend tracking
- stronger discovery-board publishing from Scout itself
- richer operator UX over batch/task/evidence state

## Near-Term Evolution Path

The next clean expansions after v1 are:

1. Add stronger operator policy controls on top of the direction watch records.
2. Add source-specific model/routing policy for scan vs merge vs corroboration work.
3. Deepen corroboration quality beyond the current one-hop repo/model expansion.
4. Add a planner that proposes novel high-value follow-up queries beyond the current source-templated agendas.
5. Make Scout publish higher-signal discovery-board entries and operator surfaces directly from merge events.

## Principles To Preserve

Future Scout work should keep these invariants:

1. Persist first, evaluate second.
2. Keep raw evidence separate from merged public outputs.
3. Keep canonical identity stable across sources.
4. Bound autonomy with strict task taxonomy and spawn rules.
5. Let downstream systems consume the merged read model, not raw worker chatter.

If future changes violate those principles, the mesh will drift back toward a monolithic Scout service or toward an unbounded agent swarm. Neither is the desired architecture.
