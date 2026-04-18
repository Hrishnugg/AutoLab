import { z } from 'zod';

// Taste endpoints are deliberately permissive: metric payloads and rollup
// allocation hints are open-ended record blobs. Required top-level fields
// fail loudly on contract drift; optional structural detail passes through.

export const TasteMetricSnapshotSchema = z.object({
  id: z.string(),
  workflow_run_id: z.string().optional(),
  version_id: z.string(),
  version_name: z.string(),
  metric_kind: z.string(),
  window_label: z.string().optional(),
  payload: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string().optional(),
}).passthrough();

/**
 * /api/v1/taste/diagnostics — top-level envelope.
 * latest_metrics is keyed by arbitrary strings (`portfolio` + per-thread
 * uuid), so record<string, TasteMetricSnapshot> is correct.
 */
export const TasteDiagnosticsSchema = z.object({
  latest_metrics: z.record(z.string(), TasteMetricSnapshotSchema).optional(),
  thread_rollups: z.array(z.unknown()).optional(),
  latest_comparison: z.unknown().optional(),
  portfolio_snapshot: TasteMetricSnapshotSchema.optional(),
}).passthrough();

/**
 * /api/v1/taste/threads items — the rollup rows the /taste page renders.
 */
export const TasteThreadRollupSchema = z.object({
  thread_id: z.string(),
  thread_slug: z.string(),
  thread_title: z.string(),
  thread_status: z.string().optional(),
  version_id: z.string(),
  version_name: z.string(),
  quality_score: z.number().optional(),
  calibration_confidence: z.number().optional(),
  outcome_momentum: z.number().optional(),
  evidence_breadth: z.number().optional(),
  payload: z.record(z.string(), z.unknown()).optional(),
  allocation_hint: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
}).passthrough();

export const TasteThreadRollupListSchema = z.object({
  items: z.array(TasteThreadRollupSchema),
});

/**
 * /api/v1/taste/comparisons item shape (for deep-dive page).
 */
export const TasteComparisonRunSchema = z.object({
  id: z.string(),
  version_id: z.string().optional(),
  version_name: z.string().optional(),
  status: z.string().optional(),
  created_at: z.string(),
  summary_metrics: z.record(z.string(), z.unknown()).optional(),
}).passthrough();

export const TasteComparisonListSchema = z.object({
  items: z.array(TasteComparisonRunSchema),
});

/**
 * /api/v1/taste/outcomes item shape.
 */
export const TasteOutcomeSignalSchema = z.object({
  id: z.string(),
  research_item_id: z.string().optional(),
  version_id: z.string().optional(),
  version_name: z.string().optional(),
  created_at: z.string(),
}).passthrough();

export const TasteOutcomeListSchema = z.object({
  items: z.array(TasteOutcomeSignalSchema),
});

/**
 * /api/v1/taste/backtests item shape.
 */
export const TasteBacktestRunSchema = z.object({
  id: z.string(),
  version_id: z.string().optional(),
  version_name: z.string().optional(),
  source: z.string().optional(),
  sample_limit: z.number().optional(),
  status: z.string().optional(),
  created_at: z.string(),
  summary_metrics: z.record(z.string(), z.unknown()).optional(),
  error: z.string().optional(),
}).passthrough();

export const TasteBacktestListSchema = z.object({
  items: z.array(TasteBacktestRunSchema),
});

/**
 * /api/v1/taste/convergence item shape.
 */
export const TasteConvergenceEventSchema = z.object({
  id: z.string(),
  research_item_id: z.string(),
  version_id: z.string(),
  version_name: z.string(),
  direction_key: z.string(),
  lag_days: z.number(),
  signal_strength: z.number(),
  created_at: z.string(),
}).passthrough();

/**
 * /api/v1/taste/internal-consistency item shape.
 */
export const TasteInternalConsistencyEventSchema = z.object({
  id: z.string(),
  research_item_id: z.string(),
  proposal_id: z.string().nullable().optional(),
  experiment_id: z.string().nullable().optional(),
  report_id: z.string().nullable().optional(),
  version_id: z.string(),
  version_name: z.string(),
  outcome_score: z.number(),
  label: z.string(),
  created_at: z.string(),
}).passthrough();

export type TasteMetricSnapshot = z.infer<typeof TasteMetricSnapshotSchema>;
export type TasteDiagnostics = z.infer<typeof TasteDiagnosticsSchema>;
export type TasteThreadRollup = z.infer<typeof TasteThreadRollupSchema>;
export type TasteComparisonRun = z.infer<typeof TasteComparisonRunSchema>;
export type TasteOutcomeSignal = z.infer<typeof TasteOutcomeSignalSchema>;
export type TasteBacktestRun = z.infer<typeof TasteBacktestRunSchema>;
export type TasteConvergenceEvent = z.infer<typeof TasteConvergenceEventSchema>;
export type TasteInternalConsistencyEvent = z.infer<typeof TasteInternalConsistencyEventSchema>;
