import { z } from 'zod';

const WorkflowRunRecordSchema = z.object({
  id: z.string(),
  workflow_kind: z.string(),
  target_kind: z.string(),
  target_id: z.string().nullable().optional(),
  status: z.string(),
  attempt: z.number(),
  scheduled_for: z.string(),
  failure_class: z.string().optional(),
  failure_stage: z.string().optional(),
  retryable: z.boolean().optional(),
  recommended_operator_action: z.string().optional(),
  started_at: z.string().nullable().optional(),
  finished_at: z.string().nullable().optional(),
  created_at: z.string(),
}).passthrough();

export const JobDetailSchema = z.object({
  job: WorkflowRunRecordSchema,
}).passthrough();

export type JobDetailParsed = z.infer<typeof JobDetailSchema>;
