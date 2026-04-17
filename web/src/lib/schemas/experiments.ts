import { z } from 'zod';

const ExperimentRunSchema = z.object({
  id: z.string(),
  provider_name: z.string(),
  status: z.string(),
  cost_cents: z.number().optional(),
  started_at: z.string().nullable().optional(),
  finished_at: z.string().nullable().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
}).passthrough();

const ExperimentRecordSchema = z.object({
  id: z.string(),
  proposal_id: z.string().optional(),
  thread_id: z.string().optional(),
  name: z.string(),
  objective: z.string().optional(),
  status: z.string(),
  budget_cents: z.number().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
  runs: z.array(ExperimentRunSchema).optional(),
}).passthrough();

export const ExperimentDetailSchema = z.object({
  experiment: ExperimentRecordSchema,
}).passthrough();

export type ExperimentDetailParsed = z.infer<typeof ExperimentDetailSchema>;
