import { z } from 'zod';

export const LLMRunRecordSchema = z.object({
  id: z.string(),
  workflow_run_id: z.string().nullable().optional(),
  prompt_version_id: z.string().nullable().optional(),
  model_provider: z.string(),
  model_name: z.string(),
  input_tokens: z.number(),
  output_tokens: z.number(),
  latency_ms: z.number(),
  status: z.string(),
  error: z.string().optional(),
  request_payload: z.record(z.string(), z.unknown()).optional(),
  response_payload: z.record(z.string(), z.unknown()).optional(),
  structured_output: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string(),
  prompt_name: z.string().optional(),
  prompt_role: z.string().optional(),
  prompt_version: z.string().optional(),
  workflow_kind: z.string().optional(),
  workflow_status: z.string().optional(),
  workflow_target_kind: z.string().optional(),
});

export const PromptVersionRecordSchema = z.object({
  id: z.string(),
  name: z.string(),
  role: z.string(),
  version: z.string(),
  status: z.string(),
  template: z.string(),
  output_schema: z.record(z.string(), z.unknown()).optional(),
  created_at: z.string(),
});

export type LLMRunRecord = z.infer<typeof LLMRunRecordSchema>;
export type PromptVersionRecord = z.infer<typeof PromptVersionRecordSchema>;

export interface ListLLMRunsParams {
  limit?: number;
  cursor?: string;
  model_provider?: string;
  model_name?: string;
  status?: string;
  prompt_role?: string;
  workflow_kind?: string;
}
