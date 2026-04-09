# Build 5B Paper Design Review

This document captures the qualitative review of the current Paper screens for Build 5B, plus the implementation-oriented difficulty pass against the Build 5A backend contract.

Related docs:
- `build5b-frontend-contract-freeze.md` for the endpoint and filter contract.
- `build5b-ui-screen-audit.md` for earlier screen coverage and gap analysis.

Generated: 2026-04-05

## Overall Verdict

The current Paper direction is ready to finalize.

The screen set feels like one coherent operator product rather than a generic dashboard collection. Typography, spacing, and pacing are disciplined across the file, and the designs map well to the Build 5A backend surface that is now in place.

This is not a case where design is ahead of the product contract. The main remaining risks are implementation composition, interaction clarity in dense tables, and legibility of secondary metadata over long operator sessions.

## What Is Working

- The product has a strong point of view without becoming theatrical.
- The serif headline layer gives the system identity while the body/UI typography stays controlled.
- Page purposes are clear at a glance. The major operational surfaces read correctly and distinctly.
- The color system is restrained and consistent across the full set.
- The designs fit the frozen Build 5 API surface well enough to treat the IA and page set as stable.
- The strongest screens in terms of clarity and maturity are `Memory Search`, `Manifest Viewer`, and `Strategic Council`.

## Global Watch Items

- Contrast is the biggest global watch item. Pale backgrounds with quiet secondary labels are elegant, but some metadata and small table text are close to the legibility floor for long sessions.
- Dense tables need explicit interaction states in implementation: hover, selected row, drill-in affordance, and keyboard focus.
- A few screens imply richer summaries than the API emits as single payloads. That is acceptable, but those screens should be treated as frontend composition work rather than 1:1 endpoint renderings.
- Empty states matter. Fresh or lightly used labs may legitimately show no experiments, no artifacts, and no audit history.

## Screen-By-Screen Review

### Pipeline Dashboard v2

- Keep: the stage belt and the split between active experiments and recent reports.
- Watch: failure visibility. The page is visually serene, so high-severity failures could disappear into the calmness.
- Implementation risk: medium-high. `control-plane/overview` is strong, but the screen still behaves like a composed dashboard rather than a strict 1-endpoint render.

### Proposal Review v2

- Keep: the three-review-card structure and escalation block.
- Watch: action buttons may feel slightly too soft for high-stakes decisions.
- Implementation risk: high. The page composes proposal detail, proposal reviews, council escalation state, and votes. It is implementable, but not from a single canonical payload.

### Experiment Detail v2

- Keep: the run progression strip and the metrics/cost/controls layout.
- Watch: small run annotations and failure copy legibility.
- Implementation risk: low. The experiment detail API already supports this screen well.

### Thread Overview v2

- Keep: the lineage map and latest report summary.
- Watch: connector density and small lineage labels.
- Implementation risk: high. The narrative/thread-storytelling quality of the design is stronger than the current raw thread payloads, so the frontend will need to synthesize that view carefully.

### Research Item Feed v2

- Keep: the editorial list layout and right-rail score cards.
- Watch: left-right eye travel on longer scans.
- Implementation risk: low. This fits the `research-items` feed cleanly.

### Memory Search v2

- Keep: the chunk/report split and similarity scoring treatment.
- Watch: how result expansion works for longer bodies.
- Implementation risk: low to medium depending on how rich previews become.

### LLM Observability v2

- Keep: the stats header and role summaries above the trace table.
- Watch: long model names and token counts in narrow widths.
- Implementation risk: medium. The core table maps well, but the top KPIs and summary cards are frontend rollups.

### Manifest Viewer v2

- Keep: the large narrative block and the structured sections below it.
- Watch: line length in the main narrative area.
- Implementation risk: medium-low. The contract fit is very good, with only minor scope switching complexity.

### Taste Analytics v2

- Keep: the calibration summary cards and split history/tracking tables.
- Watch: whether threshold coloring needs helper copy or a legend.
- Implementation risk: medium. This is an analytics composition page, not a single endpoint screen.

### Jobs / Workflow Queue v2

- Keep: the status/kind filter bars and queue table.
- Watch: row affordance. Drill-in behavior is not visually obvious yet.
- Implementation risk: low. This is one of the cleanest API-to-screen mappings in the set.

### Discovery Command Center v2

- Keep: the direction watches, findings, stream, and task table on one page.
- Watch: cognitive load. This is the densest operational screen in the system.
- Implementation risk: high. It is fully buildable, but it is the heaviest multi-endpoint composition surface.

### Entity Lists Hub v2

- Keep: the tabbed neutral inventory concept.
- Watch: redundancy with the dedicated entity pages.
- Implementation risk: medium. Straightforward to build, but its product value depends on whether operators actually need a consolidated management hub.

### Audit Trail v2

- Keep: the actor/event/target/details structure.
- Watch: filter depth and readability when volume gets high.
- Implementation risk: low. The API maps directly to the screen, but the details pane will depend on how well generic audit payloads are rendered.

### Strategic Council v2

- Keep: the policy cards, recent session summary, and allocation table.
- Watch: small metadata on reviewer cards and action clarity on overrides.
- Implementation risk: medium. The page composes session, vote, policy, and allocation data, but the design matches the governance model well.

### Artifacts Browser v2

- Keep: the simple inventory-table approach.
- Watch: long content types and large file sizes in narrow columns.
- Implementation risk: low. The backend contract fits this screen directly.

### Taste Deep Dive v2

- Keep: the tabbed analytical structure and comparative tables.
- Watch: whether it wants to remain one deep page or break into lighter subviews.
- Implementation risk: medium if tabs lazy-load; high if the screen is expected to arrive fully hydrated as one monolith.

## Highest-Risk Screens

- `Discovery Command Center v2`: strongest concept, highest composition load.
- `Thread Overview v2`: strongest narrative page, easiest to under-power with raw data.
- `Strategic Council v2`: very good screen, but it depends on good synthesized summaries.
- `Taste Deep Dive v2`: strong IA, but the frontend will need disciplined data stitching.

## Lowest-Risk Screens

- `Jobs / Workflow Queue v2`
- `Artifacts Browser v2`
- `Audit Trail v2`
- `Research Item Feed v2`
- `Experiment Detail v2`

## Difficulty Pass

### Easy

- `Research Item Feed v2`
- `Memory Search v2`
- `Experiment Detail v2`
- `Jobs / Workflow Queue v2`
- `Audit Trail v2`
- `Artifacts Browser v2`

These screens mostly map to one canonical endpoint or one clear detail payload.

### Medium

- `LLM Observability v2`
- `Manifest Viewer v2`
- `Taste Analytics v2`
- `Entity Lists Hub v2`
- `Strategic Council v2`
- `Taste Deep Dive v2` if lazy-loaded by tab

These screens require 2-3 endpoints, tabbed loading, or moderate client-side aggregation.

### Hard

- `Pipeline Dashboard v2`
- `Proposal Review v2`
- `Thread Overview v2`
- `Discovery Command Center v2`
- `Taste Deep Dive v2` if built as one fully hydrated screen

These screens are not blocked by missing backend work. They are hard because they require heavier frontend orchestration, composition, and derived summaries.

## Recommended Build Order

1. `Jobs / Workflow Queue v2`
2. `Artifacts Browser v2`
3. `Audit Trail v2`
4. `Research Item Feed v2`
5. `Experiment Detail v2`
6. `Memory Search v2`
7. `LLM Observability v2`
8. `Manifest Viewer v2`
9. `Strategic Council v2`
10. `Entity Lists Hub v2`
11. `Taste Analytics v2`
12. `Pipeline Dashboard v2`
13. `Proposal Review v2`
14. `Thread Overview v2`
15. `Discovery Command Center v2`
16. `Taste Deep Dive v2`

This order prioritizes canonical operator tables and low-risk screens first, then moves into synthesis-heavy pages once the frontend shell and data-loading patterns are established.

## Scope Guidance

If scope ever needs to tighten, keep the full system but cut `Entity Lists Hub v2` first. It is the most optional screen because dedicated entity pages already carry more direct product value.

If implementation pressure rises, the correct move is not to drop the hardest screens entirely. The better move is to keep them and reduce initial hydration requirements by using progressive loading and tab-based fetches.

## Final Readout

The designs are mature enough to finalize. The main remaining work is implementation discipline, not design direction.

The Build 5B screen set is aligned with the Build 5A API surface, the interaction model is clear, and no major conceptual rework looks necessary before frontend build-out starts.
