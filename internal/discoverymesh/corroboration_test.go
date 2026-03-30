package discoverymesh

import (
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

func TestShouldSpawnCorroborationForExecutionAssets(t *testing.T) {
	config := Config{
		CorroborateScoreThreshold:      70,
		CorroborateConfidenceThreshold: 60,
	}

	shouldCorroborate, shouldHydrate := shouldSpawnCorroboration(
		research.ScoutCandidate{Kind: "repo"},
		[]scout.ObservationEvidence{{
			Recommendation: "propose",
			FinalScore:     81,
			Confidence:     74,
		}},
		config,
	)
	if !shouldCorroborate {
		t.Fatal("expected strong repo signal to trigger corroboration")
	}
	if shouldHydrate {
		t.Fatal("expected repo corroboration to avoid paper hydration")
	}

	shouldCorroborate, shouldHydrate = shouldSpawnCorroboration(
		research.ScoutCandidate{Kind: "paper"},
		[]scout.ObservationEvidence{{
			Recommendation: "hydrate",
			FinalScore:     82,
			Confidence:     72,
		}},
		config,
	)
	if !shouldCorroborate || !shouldHydrate {
		t.Fatalf("expected strong paper signal to trigger corroboration and hydration, got corroborate=%v hydrate=%v", shouldCorroborate, shouldHydrate)
	}
}

func TestCorroborationSourcesForCandidateBroadensBeyondPapers(t *testing.T) {
	if got := strings.Join(corroborationSourcesForCandidate("github", "repo"), ","); got != "websearch" {
		t.Fatalf("expected repo corroboration to use websearch, got %q", got)
	}
	if got := strings.Join(corroborationSourcesForCandidate("huggingface", "model"), ","); got != "github,websearch" {
		t.Fatalf("expected model corroboration to use github and websearch, got %q", got)
	}
	if got := strings.Join(corroborationSourcesForCandidate("openalex", "paper"), ","); got != "semanticscholar,websearch" {
		t.Fatalf("expected openalex paper corroboration to use semanticscholar and websearch, got %q", got)
	}
}

func TestCorroborationQueryForSourceUsesSourceSpecificContext(t *testing.T) {
	modelQuery := corroborationQueryForSource("github", research.ScoutCandidate{
		Kind:  "model",
		Title: "Autonomy-2",
	})
	if !strings.Contains(modelQuery, "inference repo implementation benchmark") {
		t.Fatalf("expected github model corroboration query to emphasize implementation, got %q", modelQuery)
	}

	paperQuery := corroborationQueryForSource("semanticscholar", research.ScoutCandidate{
		Kind:  "paper",
		Title: "Planner Agents",
	})
	if !strings.Contains(paperQuery, "research paper benchmark citation") {
		t.Fatalf("expected semanticscholar paper corroboration query to emphasize citations, got %q", paperQuery)
	}

	repoQuery := corroborationQueryForSource("websearch", research.ScoutCandidate{
		Kind:  "repo",
		Title: "owner/agent-framework",
	})
	if !strings.Contains(repoQuery, "release benchmark repository") {
		t.Fatalf("expected repo corroboration query to emphasize releases, got %q", repoQuery)
	}
}
