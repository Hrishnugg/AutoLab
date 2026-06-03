package research

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestControlPlaneMetricsShape locks the JSON contract consumed by the
// frontend and any operator tooling polling /api/v1/admin/metrics. A field
// rename or tag change breaks this test before it breaks a dashboard.
func TestControlPlaneMetricsShape(t *testing.T) {
	snapshot := ControlPlaneMetrics{
		GeneratedAt: time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC),
		QueueDepthByKind: map[string]int{
			"scout":             2,
			"engineer_dispatch": 1,
		},
		QueueDepthTotal:  3,
		LLMTokensLast1h:  100,
		LLMTokensLast24h: 4_500,
		LLMTokensLast7d:  42_000,
		LLMLatencyByProvider: map[string]LLMLatencyStats{
			"openai": {P50Ms: 1200, P95Ms: 4500, P99Ms: 9000, Count: 23},
		},
		ExperimentCost24hCent: 300,
		ExperimentCost7dCent:  2_500,
		CriticReviseRate24h:   0.25,
		CriticReviewCount24h:  4,
	}

	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s := string(raw)

	for _, key := range []string{
		`"generated_at"`,
		`"queue_depth_by_kind"`,
		`"queue_depth_total"`,
		`"llm_tokens_last_1h"`,
		`"llm_tokens_last_24h"`,
		`"llm_tokens_last_7d"`,
		`"llm_latency_by_provider"`,
		`"p50_ms"`,
		`"p95_ms"`,
		`"p99_ms"`,
		`"count"`,
		`"experiment_cost_cents_last_24h"`,
		`"experiment_cost_cents_last_7d"`,
		`"critic_revise_rate_24h"`,
		`"critic_review_count_24h"`,
	} {
		if !strings.Contains(s, key) {
			t.Errorf("metrics JSON missing %s: %s", key, s)
		}
	}
}
