import { z } from 'zod';

// Permissive schemas: the taste surface evolves frequently and the
// frontend tolerates extra fields. We validate the shape we rely on and
// `.passthrough()` the rest.

export const TasteDiagnosticsSchema = z.object({
  calibration_mae: z.number().optional(),
  calibration_rmse: z.number().optional(),
  convergence_score: z.number().optional(),
  internal_consistency_score: z.number().optional(),
}).passthrough();

export const TasteRollupSchema = z.object({
  thread_id: z.string().optional(),
  calibration_confidence: z.number().optional(),
}).passthrough();

export type TasteDiagnosticsParsed = z.infer<typeof TasteDiagnosticsSchema>;
export type TasteRollupParsed = z.infer<typeof TasteRollupSchema>;
