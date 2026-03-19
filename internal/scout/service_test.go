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
	}, service.profiles)

	if profile.Key != "agents" {
		t.Fatalf("expected agents profile, got %s", profile.Key)
	}
}

func TestEvaluateCandidateReturnsTasteScore(t *testing.T) {
	service := NewService(nil, nil)

	findings, score, err := service.evaluateCandidate(context.Background(), research.ScoutCandidate{
		ID:             "item-1",
		Kind:           "paper",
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
	if len(findings) == 0 || findings[len(findings)-1].Recommendation == "" {
		t.Fatal("expected scout recommendation to be set")
	}
	if score.VersionID != "version-1" {
		t.Fatalf("expected version id version-1, got %s", score.VersionID)
	}
	if score.FinalScore <= 0 {
		t.Fatalf("expected positive final score, got %f", score.FinalScore)
	}
}

func TestEvaluateCandidateDoesNotHydrateRepos(t *testing.T) {
	service := NewService(nil, nil)

	findings, _, err := service.evaluateCandidate(context.Background(), research.ScoutCandidate{
		ID:             "repo-1",
		Kind:           "repo",
		Source:         "github",
		Title:          "Open source agent framework",
		Summary:        "A new open source agent framework with benchmarks and release artifacts.",
		Domain:         "ai_ml",
		Tags:           []string{"agents", "framework"},
		HasPDFArtifact: false,
		HasFullText:    false,
	}, "version-1")
	if err != nil {
		t.Fatalf("evaluateCandidate returned error: %v", err)
	}
	merged := findings[len(findings)-1]
	if merged.Recommendation == "hydrate" {
		t.Fatalf("expected repo recommendation to avoid hydrate, got %#v", merged)
	}
}
