export interface PortfolioPolicy {
  id: string;
  version: number;
  active: boolean;
  moonshot_target_pct: number;
  core_target_pct: number;
  micro_target_pct: number;
  min_active_moonshots: number;
  tier_defaults?: Record<string, unknown>;
  rationale: string;
  created_at: string;
  updated_at: string;
}

export interface StrategicCouncilSession {
  id: string;
  session_kind: string;
  scope_kind: string;
  scope_ref?: string | null;
  trigger_kind: string;
  status: string;
  current_round: number;
  summary: string;
  evidence?: Record<string, unknown>;
  final_recommendation: string;
  resolved_by: string;
  auto_applied_actions?: unknown[];
  human_gate_actions?: unknown[];
  created_at: string;
  updated_at: string;
  finished_at?: string | null;
}

export interface StrategicCouncilVote {
  id: string;
  session_id: string;
  round: number;
  seat_role: string;
  model_provider: string;
  model_name: string;
  primary_axis: string;
  axis_scores?: Record<string, number>;
  recommendation: string;
  confidence: number;
  hard_veto: boolean;
  llm_run_id?: string | null;
  created_at: string;
}

export interface ThreadAllocationRecord {
  thread_id: string;
  thread_slug: string;
  thread_title: string;
  portfolio_tier: string;
  queue_priority: number;
  dispatch_policy: string;
  target_budget_cents: number;
  max_parallel_experiments: number;
  source_kind: string;
  override_id?: string | null;
  created_at: string;
  updated_at: string;
}
