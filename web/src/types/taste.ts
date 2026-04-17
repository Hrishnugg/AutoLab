export interface TasteBacktestRun {
  id: string;
  version_id: string;
  version_name: string;
  source: string;
  sample_limit: number;
  status: string;
  summary_metrics?: Record<string, unknown>;
  error: string;
  created_at: string;
}

export interface TasteConvergenceEvent {
  id: string;
  research_item_id: string;
  version_id: string;
  version_name: string;
  direction_key: string;
  lag_days: number;
  signal_strength: number;
  created_at: string;
}

export interface TasteInternalConsistencyEvent {
  id: string;
  research_item_id: string;
  proposal_id?: string | null;
  experiment_id?: string | null;
  report_id?: string | null;
  version_id: string;
  version_name: string;
  outcome_score: number;
  label: string;
  created_at: string;
}

export interface TasteMetricSnapshot {
  id: string;
  version_id: string;
  version_name: string;
  metric_kind: string;
  window_label: string;
  payload?: Record<string, unknown>;
  created_at: string;
}

export interface TasteDiagnostics {
  version_id: string;
  version_name: string;
  latest_metrics: Record<string, TasteMetricSnapshot>;
  thread_rollups?: unknown[];
  latest_comparison?: unknown;
  portfolio_snapshot?: TasteMetricSnapshot;
}

export interface TasteThreadRollup {
  thread_id: string;
  thread_slug: string;
  thread_title: string;
  thread_status: string;
  version_id: string;
  version_name: string;
  quality_score: number;
  calibration_confidence: number;
  outcome_momentum: number;
  evidence_breadth: number;
  payload?: Record<string, unknown>;
  allocation_hint?: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}
