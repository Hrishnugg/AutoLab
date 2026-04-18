import { z } from 'zod';

export const PortfolioPolicySchema = z.object({
  id: z.string(),
  version: z.number(),
  active: z.boolean(),
  moonshot_target_pct: z.number(),
  core_target_pct: z.number(),
  micro_target_pct: z.number(),
  min_active_moonshots: z.number(),
  tier_defaults: z.record(z.string(), z.unknown()).optional(),
  rationale: z.string(),
  created_at: z.string(),
  updated_at: z.string(),
});

export const StrategicCouncilSessionSchema = z.object({
  id: z.string(),
  session_kind: z.string(),
  scope_kind: z.string(),
  scope_ref: z.string().nullable().optional(),
  trigger_kind: z.string(),
  status: z.string(),
  current_round: z.number(),
  summary: z.string(),
  evidence: z.record(z.string(), z.unknown()).optional(),
  final_recommendation: z.string(),
  resolved_by: z.string(),
  auto_applied_actions: z.array(z.unknown()).optional(),
  human_gate_actions: z.array(z.unknown()).optional(),
  created_at: z.string(),
  updated_at: z.string(),
  finished_at: z.string().nullable().optional(),
});

export const StrategicCouncilVoteSchema = z.object({
  id: z.string(),
  session_id: z.string(),
  round: z.number(),
  seat_role: z.string(),
  model_provider: z.string(),
  model_name: z.string(),
  primary_axis: z.string(),
  axis_scores: z.record(z.string(), z.number()).optional(),
  recommendation: z.string(),
  confidence: z.number(),
  hard_veto: z.boolean(),
  llm_run_id: z.string().nullable().optional(),
  created_at: z.string(),
});

export const ThreadAllocationRecordSchema = z.object({
  thread_id: z.string(),
  thread_slug: z.string(),
  thread_title: z.string(),
  portfolio_tier: z.string(),
  queue_priority: z.number(),
  dispatch_policy: z.string(),
  target_budget_cents: z.number(),
  max_parallel_experiments: z.number(),
  source_kind: z.string(),
  override_id: z.string().nullable().optional(),
  created_at: z.string(),
  updated_at: z.string(),
});

export type PortfolioPolicy = z.infer<typeof PortfolioPolicySchema>;
export type StrategicCouncilSession = z.infer<typeof StrategicCouncilSessionSchema>;
export type StrategicCouncilVote = z.infer<typeof StrategicCouncilVoteSchema>;
export type ThreadAllocationRecord = z.infer<typeof ThreadAllocationRecordSchema>;
