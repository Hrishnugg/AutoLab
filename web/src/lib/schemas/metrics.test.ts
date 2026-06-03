import { describe, expect, it } from 'vitest';
import { ControlPlaneMetricsSchema } from './metrics';

describe('ControlPlaneMetricsSchema', () => {
  it('parses critic revise-rate fields', () => {
    const parsed = ControlPlaneMetricsSchema.parse({
      generated_at: new Date().toISOString(),
      queue_depth_by_kind: { engineer_session: 1 },
      queue_depth_total: 1,
      llm_tokens_last_1h: 100,
      llm_tokens_last_24h: 500,
      llm_tokens_last_7d: 2500,
      llm_latency_by_provider: {
        openai: { p50_ms: 1000, p95_ms: 2000, p99_ms: 3000, count: 3 },
      },
      experiment_cost_cents_last_24h: 125,
      experiment_cost_cents_last_7d: 900,
      critic_revise_rate_24h: 0.25,
      critic_review_count_24h: 4,
    });

    expect(parsed.critic_revise_rate_24h).toBe(0.25);
    expect(parsed.critic_review_count_24h).toBe(4);
  });
});
