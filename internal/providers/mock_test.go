package providers

import "testing"

func TestMockProviderIsDeterministic(t *testing.T) {
	provider := NewMockProvider()

	first, err := provider.GetRun(nil, "mock-123")
	if err != nil {
		t.Fatalf("GetRun returned error: %v", err)
	}
	second, err := provider.GetRun(nil, "mock-123")
	if err != nil {
		t.Fatalf("GetRun returned error: %v", err)
	}

	if first.CostCents != second.CostCents {
		t.Fatalf("expected deterministic cost, got %d and %d", first.CostCents, second.CostCents)
	}
	if first.Metrics["primary_metric"] != second.Metrics["primary_metric"] {
		t.Fatalf("expected deterministic metric output")
	}
}
