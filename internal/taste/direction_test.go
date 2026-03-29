package taste

import "testing"

func TestDeriveDirectionIsStable(t *testing.T) {
	keyOne, summaryOne := DeriveDirection(
		"agents",
		"Autonomous agent planning with tool use",
		"A system for multi-step tool-using agents with evaluation.",
		[]string{"Agents", "Tool Use", "Planning"},
	)
	keyTwo, summaryTwo := DeriveDirection(
		"agents",
		"Autonomous agent planning with tool use",
		"A system for multi-step tool-using agents with evaluation.",
		[]string{"Agents", "Tool Use", "Planning"},
	)

	if keyOne == "" || summaryOne == "" {
		t.Fatalf("expected non-empty direction outputs, got key=%q summary=%q", keyOne, summaryOne)
	}
	if keyOne != keyTwo || summaryOne != summaryTwo {
		t.Fatalf("expected stable direction outputs, got (%q,%q) and (%q,%q)", keyOne, summaryOne, keyTwo, summaryTwo)
	}
}
