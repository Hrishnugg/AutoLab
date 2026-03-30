# Final Vision Convergence Plan

Date: 2026-03-29
Inputs:
- `automated-research-lab-spec.md`
- `roadmap-tracker.md`
- `spec-feature-parity-audit.md`
- `scout-mesh-vision.md`

## Goal

Turn the current strong internal v1 backbone into the fuller autonomous research-lab vision described in the spec.

This plan is explicitly ranked by leverage and dependency order, not by subsystem ownership. The goal is to sequence the remaining major builds so each one unlocks the next instead of creating local capability islands.

## Current Position

Estimated current progress:

- Practical V1 core loop: `97-98%`
- Practical V1 hardening/productization: `84-90%`
- Final vision: `74-78%`

That means the system is already strong as an internal research loop. The remaining distance to the final vision is concentrated in a small number of large capability gaps:

1. strategic governance
2. Scout autonomy beyond the bounded mesh
3. long-lived research-program planning
4. taste maturity beyond first-pass calibration
5. operator platform maturity
6. bounded self-improvement

## Cross-Cutting Prerequisite

Before pushing autonomy materially harder, keep improving the guardrails that make the next builds safe to run:

- stronger cost accounting
- richer run/provider observability
- clearer failure taxonomy for workflows and tasks
- better operator overrides
- stronger remote artifact sync

This is not a separate final-vision pillar, but it is a necessary safety layer for Builds 1-4.

## Ranked Build Sequence

## Build 1: Strategic Council and Resource Allocation

Status: implemented on `main`

### Why first

The current Council is real, but still proposal-scoped. The spec’s distinctive governance layer is a strategic root planner plus resource allocator. Without that, the rest of the system can become more autonomous without becoming more coherent.

### Deliverables

- Council authority above proposal scope
- thread-level and portfolio-level review surfaces
- a first real resource allocator
- explicit budget and portfolio states:
  - moonshot
  - core
  - micro-experiment
- strategic Council sessions that can:
  - set priorities
  - pause or kill threads
  - shift budgets across threads
  - approve major self-improvement candidates later

### Acceptance bar

- Council can govern threads, not just proposals
- a resource allocator can assign and rebalance compute budget across threads
- Architect and Scout can consume Council-set priorities and constraints

## Build 2: Planner-Driven Scout Autonomy

### Why second

The bounded Scout mesh is the right substrate, but it is still reactive and one-hop. Once governance exists above it, the next biggest leverage point is making discovery more agenda-driven and less static.

### Deliverables

- planner-generated discovery agendas on top of the current mesh
- stronger query planning by:
  - source
  - topic shard
  - direction key
- broader corroboration beyond papers into repos and models
- stronger direction-watch behavior and revisit policies
- first-class Scout publishing into the discovery board
- additional high-value sources closer to the spec:
  - Semantic Scholar / OpenAlex expansion
  - Papers with Code / benchmark surfaces
  - later, richer web and social early-signal feeds

### Acceptance bar

- Scout is no longer just a bounded execution mesh; it can generate and prioritize follow-up discovery work
- discovery output quality improves because corroboration and revisit behavior are direction-aware
- discovery board entries become a genuine passive coordination substrate

## Build 3: Architect Research-Program Ownership

### Why third

A better discovery network creates more promising directions, but the system still needs a stronger planner to turn those directions into sustained research programs. Right now Architect is closer to proposal drafting than true thread ownership.

### Deliverables

- long-lived Architect ownership of research threads
- proposal revision loops
- experiment-program planning, not just single proposal generation
- ablation planning
- experiment backlog management within a thread
- explicit thread objectives, milestones, and stop/continue criteria

### Acceptance bar

- an Architect can manage a thread over multiple proposal and experiment cycles
- thread plans can revise in response to failed or partially successful experiments
- the system can represent ablations and staged follow-up work as part of one program

## Build 4: Taste Maturity and Portfolio-Aware Evaluation

### Why fourth

Taste now has a real evaluation substrate, but not yet the maturity needed to guide portfolio allocation or strategic routing. It makes more sense to deepen taste after Builds 1-3 because those builds create richer data and more meaningful decision points to evaluate.

### Deliverables

- version-comparison tooling for `taste_score_versions`
- broader outcome sourcing:
  - citations and influence
  - repo/model derivatives
  - downstream adoption signals
- portfolio-aware taste signals
- stronger linkage between taste and allocation
- operator-visible confidence / calibration diagnostics

### Acceptance bar

- the system can compare taste versions directly instead of only accumulating snapshots
- taste can inform portfolio/resource policy rather than only item-level scoring
- operators can inspect why one taste version is better than another

## Build 5: Operator Control Plane and Dashboard

### Why fifth

This is a large product surface, but it should land after the deeper backend decision layers are stable enough to expose. It is also partially gated on the Paper design work.

### Deliverables

- internal dashboard for:
  - inbox and discovery
  - Scout evidence and merged findings
  - thread/program status
  - proposals, reviews, and Council
  - experiments, runs, costs, and artifacts
  - manifests and memory
  - taste calibration outputs
- stronger operator controls:
  - approvals
  - pauses
  - reruns
  - budget overrides
  - failure inspection
- better workflow and task observability

### Acceptance bar

- operators no longer need to rely primarily on APIs and Adminer
- the dashboard exposes the real decision layers, not just basic record lists
- the system is meaningfully operable under sustained autonomous load

## Build 6: Bounded Self-Improvement

### Why last

This should not come before strategic governance, better discovery/planning, stronger evaluation, and a real operator surface. The self-improvement loop is the most dangerous autonomy layer and should sit on top of the rest, not underneath it.

### Deliverables

- self-improvement proposal flow
- benchmark suite for the lab itself
- sandbox / staging evaluation path
- staged rollout policy
- rollback triggers and monitoring windows
- configurable human checkpoints

### Acceptance bar

- the system can propose improvements to prompts, routing, taste policy, or infrastructure
- improvements must beat a benchmark gate before rollout
- rollouts are reversible and monitored
- humans can require approval by class of change

## Dependency Summary

- Build 1 should precede Builds 2 and 3.
- Build 2 and Build 3 can overlap once Build 1 has landed.
- Build 4 should start after Builds 1-3 generate richer strategic and program data.
- Build 5 can begin in backend/API form earlier, but full UI implementation should follow the Paper design pass.
- Build 6 should follow the completion of Builds 1-5.

## Recommended Immediate Sequence

If work starts now, the best order is:

1. Build 1: Strategic Council and Resource Allocation
2. Build 2: Planner-Driven Scout Autonomy
3. Build 3: Architect Research-Program Ownership
4. Build 4: Taste Maturity and Portfolio-Aware Evaluation
5. Build 5: Operator Control Plane and Dashboard
6. Build 6: Bounded Self-Improvement

## What This Means Practically

The next three major backend builds should be:

1. strategic Council and allocator
2. planner-driven Scout autonomy
3. long-lived Architect thread ownership

That is the shortest route from “strong internal loop” to “system with real strategic agency.”

Build 2 is now effectively in place on `main`, including the hybrid discovery planner, persisted direction plans, and early-signal `releasefeeds`/`socialnews` discovery surfaces. The next system-level step is Build 3.
