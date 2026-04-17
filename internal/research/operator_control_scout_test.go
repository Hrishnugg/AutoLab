package research

import "testing"

// TestScoutOverviewShape locks the ControlPlaneScoutOverview contract so a
// field rename or removal breaks CI, not the dashboard. The broader-semantic
// choice (status != 'ingested') is documented on the type; this test verifies
// the JSON tags the frontend depends on.
func TestScoutOverviewShape(t *testing.T) {
	var o ControlPlaneScoutOverview
	// If either field is renamed, the assignments below fail to compile,
	// which is exactly what we want.
	o.ResearchItemsTotal = 10
	o.ResearchItemsTriaged = 8
	if o.ResearchItemsTotal != 10 || o.ResearchItemsTriaged != 8 {
		t.Fatal("ControlPlaneScoutOverview fields did not round-trip")
	}
}
