import { z } from 'zod';

const JsonRecordSchema = z.record(z.string(), z.unknown());

export const EngineerSessionSchema = z.object({
  id: z.string(),
  experiment_id: z.string(),
  opencode_version: z.string(),
  opencode_session_id: z.string().nullable().optional(),
  status: z.enum(['running', 'completed', 'blocked', 'budget_exceeded', 'timeout', 'killed']),
  terminal_reason: z.string().optional().default(''),
  iteration_count: z.number(),
  total_tokens_in: z.number(),
  total_tokens_out: z.number(),
  total_cost_cents: z.number(),
  disk_bytes_peak: z.number(),
  metadata: JsonRecordSchema.optional().default({}),
  workspace_path: z.string().nullable().optional(),
  workspace_git_root: z.string().nullable().optional(),
  started_at: z.string(),
  ended_at: z.string().nullable().optional(),
  created_at: z.string(),
  updated_at: z.string(),
}).passthrough();

export const EngineerSessionEnvelopeSchema = z.object({
  session: EngineerSessionSchema.nullable(),
});

export const EngineerSessionSummarySchema = EngineerSessionSchema.extend({
  experiment_name: z.string(),
  experiment_status: z.string(),
  latest_iteration_id: z.string().nullable().optional(),
  latest_iteration_number: z.number().nullable().optional(),
  latest_iteration_status: z.string().nullable().optional(),
  latest_critic_verdict: z.string().nullable().optional(),
});

export const EngineerSessionsEnvelopeSchema = z.object({
  sessions: z.array(EngineerSessionSummarySchema),
});

export const EngineerSessionDetailEnvelopeSchema = z.object({
  session: EngineerSessionSummarySchema,
});

export const EngineerIterationSchema = z.object({
  id: z.string(),
  session_id: z.string(),
  workflow_run_id: z.string().nullable().optional(),
  iteration_number: z.number(),
  status: z.enum(['authoring', 'ready_for_review', 'reviewed', 'resumed', 'terminal']),
  mode: z.enum(['plan', 'build']),
  ready_git_sha: z.string().nullable().optional(),
  ready_git_tag: z.string().nullable().optional(),
  scratchpad: z.string().optional().default(''),
  critic_verdict: z.string().optional().default(''),
  tokens_in: z.number(),
  tokens_out: z.number(),
  cost_cents: z.number(),
  turn_count: z.number(),
  tool_call_count: z.number(),
  metadata: JsonRecordSchema.optional().default({}),
  started_at: z.string(),
  ready_at: z.string().nullable().optional(),
  ended_at: z.string().nullable().optional(),
  created_at: z.string(),
  updated_at: z.string(),
}).passthrough();

export const EngineerIterationsEnvelopeSchema = z.object({
  iterations: z.array(EngineerIterationSchema),
});

export const CriticIssueSchema = z.object({
  file: z.string().optional(),
  line: z.number().optional(),
  severity: z.string().optional(),
  category: z.string().optional(),
  message: z.string(),
}).passthrough();

export const CriticReviewSchema = z.object({
  id: z.string(),
  iteration_id: z.string(),
  workflow_run_id: z.string().nullable().optional(),
  reviewed_git_sha: z.string(),
  review_stage: z.enum(['pre_launch', 'post_run']),
  verdict: z.enum(['launch_full', 'revise', 'block', 'escalate_to_architect', 'conclusive']),
  feedback: JsonRecordSchema.optional().default({}),
  confidence: z.number(),
  flagged_issues: z.array(CriticIssueSchema).default([]),
  llm_run_id: z.string().nullable().optional(),
  created_at: z.string(),
}).passthrough();

export const CriticReviewsEnvelopeSchema = z.object({
  reviews: z.array(CriticReviewSchema),
});

export const EngineerToolCallSchema = z.object({
  id: z.string(),
  iteration_id: z.string(),
  opencode_message_id: z.string(),
  opencode_part_id: z.string(),
  tool_name: z.string(),
  tool_source: z.enum(['builtin', 'mcp_autolab', 'mcp_other']),
  status: z.enum(['pending', 'running', 'completed', 'error']),
  input_json: JsonRecordSchema.optional().default({}),
  output_truncated: z.string().optional().default(''),
  output_bytes_total: z.number(),
  error_message: z.string().optional().default(''),
  duration_ms: z.number(),
  started_at: z.string(),
  finished_at: z.string().nullable().optional(),
}).passthrough();

export const EngineerToolCallsEnvelopeSchema = z.object({
  tool_calls: z.array(EngineerToolCallSchema),
});

export type EngineerSession = z.infer<typeof EngineerSessionSchema>;
export type EngineerSessionSummary = z.infer<typeof EngineerSessionSummarySchema>;
export type EngineerIteration = z.infer<typeof EngineerIterationSchema>;
export type CriticReview = z.infer<typeof CriticReviewSchema>;
export type CriticIssue = z.infer<typeof CriticIssueSchema>;
export type EngineerToolCall = z.infer<typeof EngineerToolCallSchema>;
