import { z } from 'zod';

// Taste endpoints evolve frequently and the frontend is tolerant of extra
// fields; schemas use `.passthrough()` and only guard the keys the pages
// actually read.

const TasteMetricSnapshotSchema = z.object({
  id: z.string().optional(),
  version_id: z.string().optional(),
  version_name: z.string().optional(),
  metric_kind: z.string().optional(),
  window_label: z.string().optional(),
  payload: z.record(z.string(), z.unknown()).optional(),
}).passthrough();

export const TasteDiagnosticsSchema = z.object({
  version_id: z.string().optional(),
  version_name: z.string().optional(),
  latest_metrics: z.record(z.string(), TasteMetricSnapshotSchema).optional(),
  thread_rollups: z.array(z.unknown()).optional(),
  latest_comparison: z.unknown().optional(),
  portfolio_snapshot: TasteMetricSnapshotSchema.optional(),
}).passthrough();

export const TasteThreadRollupSchema = z.object({
  thread_id: z.string(),
  thread_slug: z.string().optional(),
  thread_title: z.string().optional(),
  version_id: z.string().optional(),
  version_name: z.string().optional(),
  quality_score: z.number().optional(),
  calibration_confidence: z.number().optional(),
}).passthrough();

export type TasteDiagnosticsParsed = z.infer<typeof TasteDiagnosticsSchema>;
export type TasteThreadRollupParsed = z.infer<typeof TasteThreadRollupSchema>;
