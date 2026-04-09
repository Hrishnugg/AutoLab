export interface LLMRunRecord {
  id: string;
  workflow_run_id?: string | null;
  prompt_version_id?: string | null;
  model_provider: string;
  model_name: string;
  input_tokens: number;
  output_tokens: number;
  latency_ms: number;
  status: string;
  error?: string;
  request_payload?: Record<string, unknown>;
  response_payload?: Record<string, unknown>;
  structured_output?: Record<string, unknown>;
  created_at: string;
  prompt_name?: string;
  prompt_role?: string;
  prompt_version?: string;
  workflow_kind?: string;
  workflow_status?: string;
  workflow_target_kind?: string;
}

export interface PromptVersionRecord {
  id: string;
  name: string;
  role: string;
  version: string;
  status: string;
  template: string;
  output_schema?: Record<string, unknown>;
  created_at: string;
}

export interface ListLLMRunsParams {
  limit?: number;
  cursor?: string;
  model_provider?: string;
  model_name?: string;
  status?: string;
  prompt_role?: string;
  workflow_kind?: string;
}
