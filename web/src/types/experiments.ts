export interface ExperimentListItem {
  id: string;
  proposal_id: string;
  name: string;
  status: string;
  provider_name: string;
  latest_run_status: string;
  updated_at: string;
}

export interface ExperimentRun {
  id: string;
  parent_run_id?: string | null;
  provider_name: string;
  provider_run_id: string;
  status: string;
  code_ref: string;
  environment_ref: string;
  workspace_uri: string;
  failure_summary: string;
  failure_class: string;
  failure_stage: string;
  retryable: boolean;
  recommended_operator_action: string;
  cost_cents: number;
  seed: number;
  metrics?: Record<string, unknown>;
  provider_metadata?: Record<string, unknown>;
  started_at?: string | null;
  finished_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ExperimentDetail {
  id: string;
  proposal_id: string;
  thread_id: string;
  name: string;
  objective: string;
  template_name: string;
  status: string;
  budget_cents: number;
  spec?: Record<string, unknown>;
  runs: ExperimentRun[];
}
