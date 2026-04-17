export interface ControlPlaneOverview {
  generated_at: string;
  inbox: {
    under_review_proposals: number;
    council_required_proposals: number;
    pending_council_escalations: number;
  };
  discovery: {
    active_direction_watches: number;
    queued_tasks: number;
    running_tasks: number;
    failed_tasks: number;
  };
  scout: {
    research_items_total: number;
    research_items_triaged: number;
  };
  governance: {
    pending_strategic_sessions: number;
    human_gate_strategic_sessions: number;
    pending_council_escalations: number;
  };
  experiments: {
    active_runs: number;
    failed_runs_24h: number;
    retryable_failed_runs: number;
  };
  cost: {
    total_run_cost_cents: number;
    last_7d_run_cost_cents: number;
  };
  manifests: {
    published_count: number;
    published_global_count: number;
    published_thread_count: number;
  };
  taste: {
    comparison_runs: number;
    backtest_runs: number;
    convergence_events: number;
    internal_consistency_events: number;
  };
  failures: {
    failed_workflow_runs: number;
    failed_experiment_runs: number;
    classified_experiment_runs: number;
    latest_audit_event_at?: string | null;
  };
}
