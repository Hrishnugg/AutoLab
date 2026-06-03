import { z } from 'zod';

// Mirrors internal/research/metrics.go ControlPlaneMetrics. Snapshot
// endpoint — every window is absolute (counts/sums), not rate-smoothed.

export const LLMLatencyStatsSchema = z.object({
  p50_ms: z.number(),
  p95_ms: z.number(),
  p99_ms: z.number(),
  count: z.number(),
});

export const ControlPlaneMetricsSchema = z.object({
  generated_at: z.string(),
  queue_depth_by_kind: z.record(z.string(), z.number()),
  queue_depth_total: z.number(),
  llm_tokens_last_1h: z.number(),
  llm_tokens_last_24h: z.number(),
  llm_tokens_last_7d: z.number(),
  llm_latency_by_provider: z.record(z.string(), LLMLatencyStatsSchema),
  experiment_cost_cents_last_24h: z.number(),
  experiment_cost_cents_last_7d: z.number(),
  critic_revise_rate_24h: z.number(),
  critic_review_count_24h: z.number(),
});

export type LLMLatencyStats = z.infer<typeof LLMLatencyStatsSchema>;
export type ControlPlaneMetrics = z.infer<typeof ControlPlaneMetricsSchema>;
