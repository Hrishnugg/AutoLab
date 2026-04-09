export type JobStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'cancelled';

export type WorkflowKind =
  // Discovery
  | 'scout' | 'discovery_sync' | 'web_discovery'
  | 'scout_source_scan' | 'scout_corroborate' | 'scout_hydrate' | 'scout_merge'
  // Planning
  | 'architect' | 'architect_thread_plan'
  // Review
  | 'review'
  // Governance
  | 'council' | 'strategic_council'
  // Execution
  | 'engineer_dispatch' | 'engineer_sync' | 'chronicler'
  // Manifest
  | 'manifest_refresh'
  // Taste
  | 'taste_backtest' | 'taste_compare' | 'taste_convergence'
  | 'taste_internal_consistency' | 'taste_outcome_backfill' | 'taste_rollup_refresh';

export interface WorkflowRunOperatorRecord {
  id: string;
  workflow_kind: WorkflowKind;
  target_kind: string;
  target_id?: string | null;
  status: JobStatus;
  attempt: number;
  scheduled_for: string;
  input_payload?: Record<string, unknown>;
  output_payload?: Record<string, unknown>;
  error?: string;
  failure_class?: string;
  failure_stage?: string;
  retryable: boolean;
  recommended_operator_action?: string;
  started_at?: string | null;
  finished_at?: string | null;
  created_at: string;
  target_label: string;
  linked_discovery_task_id?: string | null;
  linked_discovery_task_kind?: string;
  linked_discovery_direction_key?: string;
  linked_llm_run_ids?: string[];
  linked_experiment_ids?: string[];
  linked_experiment_run_ids?: string[];
  summary: string;
}

export interface ListJobsParams {
  limit?: number;
  cursor?: string;
  workflow_kind?: WorkflowKind;
  status?: JobStatus;
  target_kind?: string;
  target_id?: string;
  failure_class?: string;
}
