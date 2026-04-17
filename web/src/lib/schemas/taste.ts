import { z } from 'zod';

// Taste endpoints tightened to their actual shapes. We keep .passthrough()
// only where extra fields legitimately round-trip (metric payloads, rollup
// allocation hints). Required top-level fields fail loudly on contract drift.

const TasteMetricSnapshotSchema = z.object({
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
  allocation_hint: z.record(z.string(), z.unknown()).optional(),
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
  status: z.string().optional(),
  created_at: z.string(),
  summary_metrics: z.record(z.string(), z.unknown()).optional(),
  error: z.string().optional(),
}).passthrough();

export const TasteBacktestListSchema = z.object({
  items: z.array(TasteBacktestRunSchema),
});

export type TasteDiagnosticsParsed = z.infer<typeof TasteDiagnosticsSchema>;
export type TasteThreadRollupParsed = z.infer<typeof TasteThreadRollupSchema>;
