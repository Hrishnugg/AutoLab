package research

import (
	"context"
	"fmt"
	"time"
)

// LLMLatencyStats captures percentile latency for a single model_provider
// over the metrics window (last 24h of succeeded runs).
type LLMLatencyStats struct {
	P50Ms int `json:"p50_ms"`
	P95Ms int `json:"p95_ms"`
	P99Ms int `json:"p99_ms"`
	Count int `json:"count"`
}

// ControlPlaneMetrics is a point-in-time operator diagnostic snapshot.
// Queue depth is current; token/cost/latency stats are rolling windows.
// Surfaced via /api/v1/admin/metrics (no token gate — it's diagnostic).
type ControlPlaneMetrics struct {
	GeneratedAt           time.Time                  `json:"generated_at"`
	QueueDepthByKind      map[string]int             `json:"queue_depth_by_kind"`
	QueueDepthTotal       int                        `json:"queue_depth_total"`
	LLMTokensLast1h       int64                      `json:"llm_tokens_last_1h"`
	LLMTokensLast24h      int64                      `json:"llm_tokens_last_24h"`
	LLMTokensLast7d       int64                      `json:"llm_tokens_last_7d"`
	LLMLatencyByProvider  map[string]LLMLatencyStats `json:"llm_latency_by_provider"`
	ExperimentCost24hCent int64                      `json:"experiment_cost_cents_last_24h"`
	ExperimentCost7dCent  int64                      `json:"experiment_cost_cents_last_7d"`
	CriticReviseRate24h   float64                    `json:"critic_revise_rate_24h"`
	CriticReviewCount24h  int                        `json:"critic_review_count_24h"`
}

// GetControlPlaneMetrics aggregates four diagnostic windows with four
// separate queries. Could be collapsed into a CTE but the readability and
// partial-failure isolation (one window errors, rest still return) are
// worth the extra roundtrips — metrics are not latency-sensitive.
func (s *Store) GetControlPlaneMetrics(ctx context.Context) (ControlPlaneMetrics, error) {
	metrics := ControlPlaneMetrics{
		GeneratedAt:          time.Now().UTC(),
		QueueDepthByKind:     map[string]int{},
		LLMLatencyByProvider: map[string]LLMLatencyStats{},
	}

	queueRows, err := s.db.Query(ctx, `
		SELECT workflow_kind, COUNT(*)
		FROM workflow_runs
		WHERE status IN ('queued', 'running')
		GROUP BY workflow_kind
	`)
	if err != nil {
		return metrics, fmt.Errorf("queue depth: %w", err)
	}
	for queueRows.Next() {
		var kind string
		var count int
		if err := queueRows.Scan(&kind, &count); err != nil {
			queueRows.Close()
			return metrics, fmt.Errorf("queue depth scan: %w", err)
		}
		metrics.QueueDepthByKind[kind] = count
		metrics.QueueDepthTotal += count
	}
	queueRows.Close()
	if err := queueRows.Err(); err != nil {
		return metrics, fmt.Errorf("queue depth iterate: %w", err)
	}

	if err := s.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(input_tokens + output_tokens) FILTER (WHERE created_at > NOW() - INTERVAL '1 hour'), 0),
			COALESCE(SUM(input_tokens + output_tokens) FILTER (WHERE created_at > NOW() - INTERVAL '24 hours'), 0),
			COALESCE(SUM(input_tokens + output_tokens) FILTER (WHERE created_at > NOW() - INTERVAL '7 days'), 0)
		FROM llm_runs
	`).Scan(&metrics.LLMTokensLast1h, &metrics.LLMTokensLast24h, &metrics.LLMTokensLast7d); err != nil {
		return metrics, fmt.Errorf("llm tokens: %w", err)
	}

	// Use PERCENTILE_CONT because latency distributions are skewed; NTILE
	// would bucket poorly. Succeeded-only because failed runs have latency
	// dominated by timeout rather than actual work.
	latencyRows, err := s.db.Query(ctx, `
		SELECT
			model_provider,
			COUNT(*),
			COALESCE(PERCENTILE_CONT(0.50) WITHIN GROUP (ORDER BY latency_ms), 0),
			COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY latency_ms), 0),
			COALESCE(PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY latency_ms), 0)
		FROM llm_runs
		WHERE created_at > NOW() - INTERVAL '24 hours' AND status = 'succeeded'
		GROUP BY model_provider
		ORDER BY model_provider
	`)
	if err != nil {
		return metrics, fmt.Errorf("llm latency: %w", err)
	}
	for latencyRows.Next() {
		var provider string
		var count int
		var p50, p95, p99 float64
		if err := latencyRows.Scan(&provider, &count, &p50, &p95, &p99); err != nil {
			latencyRows.Close()
			return metrics, fmt.Errorf("llm latency scan: %w", err)
		}
		metrics.LLMLatencyByProvider[provider] = LLMLatencyStats{
			Count: count,
			P50Ms: int(p50),
			P95Ms: int(p95),
			P99Ms: int(p99),
		}
	}
	latencyRows.Close()
	if err := latencyRows.Err(); err != nil {
		return metrics, fmt.Errorf("llm latency iterate: %w", err)
	}

	if err := s.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(cost_cents) FILTER (WHERE created_at > NOW() - INTERVAL '24 hours'), 0),
			COALESCE(SUM(cost_cents) FILTER (WHERE created_at > NOW() - INTERVAL '7 days'), 0)
		FROM experiment_runs
	`).Scan(&metrics.ExperimentCost24hCent, &metrics.ExperimentCost7dCent); err != nil {
		return metrics, fmt.Errorf("experiment cost: %w", err)
	}

	rate, count, err := s.GetCriticReviseRate(ctx, time.Now().UTC().Add(-24*time.Hour))
	if err != nil {
		return metrics, fmt.Errorf("critic revise rate: %w", err)
	}
	metrics.CriticReviseRate24h = rate
	metrics.CriticReviewCount24h = count

	return metrics, nil
}

func (s *Store) GetCriticReviseRate(ctx context.Context, since time.Time) (float64, int, error) {
	if s.db == nil {
		return 0, 0, fmt.Errorf("database not configured")
	}

	var total, revises int
	if err := s.db.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE review_stage = 'pre_launch'),
			COUNT(*) FILTER (WHERE review_stage = 'pre_launch' AND verdict = 'revise')
		FROM critic_reviews
		WHERE created_at >= $1
	`, since).Scan(&total, &revises); err != nil {
		return 0, 0, fmt.Errorf("query critic revise rate: %w", err)
	}
	if total == 0 {
		return 0, 0, nil
	}
	return float64(revises) / float64(total), total, nil
}
