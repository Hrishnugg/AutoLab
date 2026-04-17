import { z } from 'zod';

export const ControlPlaneOverviewSchema = z.object({
  generated_at: z.string(),
  inbox: z.object({
    under_review_proposals: z.number(),
    council_required_proposals: z.number(),
    pending_council_escalations: z.number(),
  }),
  discovery: z.object({
    active_direction_watches: z.number(),
    queued_tasks: z.number(),
    running_tasks: z.number(),
    failed_tasks: z.number(),
  }),
  scout: z.object({
    research_items_total: z.number(),
    research_items_triaged: z.number(),
  }),
  governance: z.object({
    pending_strategic_sessions: z.number(),
    human_gate_strategic_sessions: z.number(),
    pending_council_escalations: z.number(),
  }),
  experiments: z.object({
    active_runs: z.number(),
    failed_runs_24h: z.number(),
    retryable_failed_runs: z.number(),
  }),
  cost: z.object({
    total_run_cost_cents: z.number(),
    last_7d_run_cost_cents: z.number(),
  }),
  manifests: z.object({
    published_count: z.number(),
    published_global_count: z.number(),
    published_thread_count: z.number(),
  }),
  taste: z.object({
    comparison_runs: z.number(),
    backtest_runs: z.number(),
    convergence_events: z.number(),
    internal_consistency_events: z.number(),
  }),
  failures: z.object({
    failed_workflow_runs: z.number(),
    failed_experiment_runs: z.number(),
    classified_experiment_runs: z.number(),
    latest_audit_event_at: z.string().nullable().optional(),
  }),
});

export type ControlPlaneOverview = z.infer<typeof ControlPlaneOverviewSchema>;
