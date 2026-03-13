package scout

import (
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestMatchProfile(t *testing.T) {
	service := NewService(nil, nil)

	profile := matchProfile(research.ScoutCandidate{
		Title:   "Autonomous agent tool use for reasoning",
		Summary: "A new multi-agent workflow for autonomous planning",
	}, service.scouts)

	if profile.Key != "agents" {
		t.Fatalf("expected agents profile, got %s", profile.Key)
	}
}
