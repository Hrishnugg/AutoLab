import { z } from 'zod';

export const JobStatusSchema = z.enum([
  'queued', 'running', 'succeeded', 'failed', 'cancelled',
]);

export const WorkflowKindSchema = z.enum([
  // Discovery
  'scout', 'discovery_sync', 'web_discovery',
  'scout_source_scan', 'scout_corroborate', 'scout_hydrate', 'scout_merge',
  // Planning
  'architect', 'architect_thread_plan',
  // Review
  'review',
  // Governance
  'council', 'strategic_council',
  // Execution
  'engineer_dispatch', 'engineer_sync', 'chronicler',
  // Manifest
  'manifest_refresh',
  // Taste
  'taste_backtest', 'taste_compare', 'taste_convergence',
  'taste_internal_consistency', 'taste_outcome_backfill', 'taste_rollup_refresh',
]);

export const WorkflowRunOperatorRecordSchema = z.object({
  id: z.string(),
  workflow_kind: WorkflowKindSchema,
  target_kind: z.string(),
  target_id: z.string().nullable().optional(),
  status: JobStatusSchema,
  attempt: z.number(),
  scheduled_for: z.string(),
  input_payload: z.record(z.string(), z.unknown()).optional(),
  output_payload: z.record(z.string(), z.unknown()).optional(),
  error: z.string().optional(),
  failure_class: z.string().optional(),
  failure_stage: z.string().optional(),
  retryable: z.boolean(),
  recommended_operator_action: z.string().optional(),
  started_at: z.string().nullable().optional(),
  finished_at: z.string().nullable().optional(),
  created_at: z.string(),
  target_label: z.string(),
  linked_discovery_task_id: z.string().nullable().optional(),
  linked_discovery_task_kind: z.string().optional(),
  linked_discovery_direction_key: z.string().optional(),
  linked_llm_run_ids: z.array(z.string()).optional(),
  linked_experiment_ids: z.array(z.string()).optional(),
  linked_experiment_run_ids: z.array(z.string()).optional(),
  summary: z.string(),
}).passthrough();

export const JobDetailSchema = z.object({
  job: WorkflowRunOperatorRecordSchema,
});

export type JobStatus = z.infer<typeof JobStatusSchema>;
export type WorkflowKind = z.infer<typeof WorkflowKindSchema>;
export type WorkflowRunOperatorRecord = z.infer<typeof WorkflowRunOperatorRecordSchema>;
export type JobDetail = z.infer<typeof JobDetailSchema>;

export interface ListJobsParams {
  limit?: number;
  cursor?: string;
  workflow_kind?: WorkflowKind;
  status?: JobStatus;
  target_kind?: string;
  target_id?: string;
  failure_class?: string;
}
