package research

import "testing"

func TestNormalizeObservationRunModeDefaultsToAPI(t *testing.T) {
	if got := normalizeObservationRunMode(""); got != "api" {
		t.Fatalf("expected empty run mode to default to api, got %q", got)
	}

	if got := normalizeObservationRunMode("  API  "); got != "api" {
		t.Fatalf("expected api run mode to normalize to api, got %q", got)
	}
}

func TestNormalizeObservationRunModePreservesInteractiveWeb(t *testing.T) {
	if got := normalizeObservationRunMode(" interactive_web "); got != "interactive_web" {
		t.Fatalf("expected interactive_web to be preserved, got %q", got)
	}
}

func TestNormalizeDiscoveryTaskErrorDefaultsToEmptyString(t *testing.T) {
	if got := normalizeDiscoveryTaskError(""); got != "" {
		t.Fatalf("expected empty error text to stay empty, got %q", got)
	}

	if got := normalizeDiscoveryTaskError("  "); got != "" {
		t.Fatalf("expected whitespace error text to normalize to empty string, got %q", got)
	}
}

func TestNormalizeDiscoveryTaskErrorTrimsMessages(t *testing.T) {
	if got := normalizeDiscoveryTaskError("  boom  "); got != "boom" {
		t.Fatalf("expected error text to be trimmed, got %q", got)
	}
}
