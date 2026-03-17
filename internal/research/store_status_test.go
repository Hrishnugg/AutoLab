package research

import "testing"

func TestEffectiveExperimentStatusUsesLatestRunStatus(t *testing.T) {
	latest := "timed_out"
	got := effectiveExperimentStatus("running", &latest)
	if got != "failed" {
		t.Fatalf("expected failed from timed_out run, got %s", got)
	}
}

func TestEffectiveExperimentStatusFallsBackWhenNoRunExists(t *testing.T) {
	got := effectiveExperimentStatus("queued", nil)
	if got != "queued" {
		t.Fatalf("expected fallback status queued, got %s", got)
	}
}
