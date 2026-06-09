import { z } from 'zod';

export const ExperimentListItemSchema = z.object({
  id: z.string(),
  proposal_id: z.string(),
  name: z.string(),
  status: z.string(),
  provider_name: z.string(),
  latest_run_status: z.string(),
  updated_at: z.string(),
}).passthrough();

export const ExperimentRunSchema = z.object({
  id: z.string(),
  parent_run_id: z.string().nullable().optional(),
  provider_name: z.string(),
  provider_run_id: z.string(),
  status: z.string(),
  code_ref: z.string(),
  environment_ref: z.string(),
  workspace_uri: z.string(),
  failure_summary: z.string(),
  failure_class: z.string(),
  failure_stage: z.string(),
  retryable: z.boolean(),
  recommended_operator_action: z.string(),
  cost_cents: z.number(),
  cost_source: z.string().optional(),
  cost_observed_at: z.string().nullable().optional(),
  provider_observed_state: z.string().optional(),
  provider_observed_at: z.string().nullable().optional(),
  provider_exit_code: z.number().nullable().optional(),
  provider_reconcile_attempts: z.number().optional(),
  provider_last_error: z.string().optional(),
  seed: z.number(),
  metrics: z.record(z.string(), z.unknown()).optional(),
  provider_metadata: z.record(z.string(), z.unknown()).optional(),
  started_at: z.string().nullable().optional(),
  finished_at: z.string().nullable().optional(),
  created_at: z.string(),
  updated_at: z.string(),
}).passthrough();

export const ExperimentRecordSchema = z.object({
  id: z.string(),
  proposal_id: z.string(),
  thread_id: z.string(),
  name: z.string(),
  objective: z.string(),
  template_name: z.string(),
  status: z.string(),
  budget_cents: z.number(),
  spec: z.record(z.string(), z.unknown()).optional(),
  runs: z.array(ExperimentRunSchema),
}).passthrough();

export const ExperimentDetailSchema = z.object({
  experiment: ExperimentRecordSchema,
});

export type ExperimentListItem = z.infer<typeof ExperimentListItemSchema>;
export type ExperimentRun = z.infer<typeof ExperimentRunSchema>;
export type ExperimentDetail = z.infer<typeof ExperimentRecordSchema>;
