package scout

import (
	"context"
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

func TestEvaluateCandidateReturnsTasteScore(t *testing.T) {
	service := NewService(nil, nil)

	finding, score, err := service.evaluateCandidate(context.Background(), research.ScoutCandidate{
		ID:             "item-1",
		Source:         "arxiv",
		Title:          "A new multimodal accessibility agent",
		Summary:        "This work introduces a new multimodal agent with benchmark and code release.",
		Domain:         "ai_ml",
		Tags:           []string{"cs.AI"},
		HasPDFArtifact: false,
		HasFullText:    false,
	}, "version-1")
	if err != nil {
		t.Fatalf("evaluateCandidate returned error: %v", err)
	}
	if finding.Recommendation == "" {
		t.Fatal("expected scout recommendation to be set")
	}
	if score.VersionID != "version-1" {
		t.Fatalf("expected version id version-1, got %s", score.VersionID)
	}
	if score.FinalScore <= 0 {
		t.Fatalf("expected positive final score, got %f", score.FinalScore)
	}
}
