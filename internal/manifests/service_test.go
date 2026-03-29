package manifests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestDeterministicSynthesisIncludesScope(t *testing.T) {
	result := deterministicSynthesis(research.ManifestDeterministicBundle{
		Scope: "proposal",
		ScopeRef: map[string]string{
			"proposal_id": "proposal-1",
			"thread_id":   "thread-1",
		},
		SourceRefs: []research.ManifestSourceRef{
			{Kind: "proposal", ID: "proposal-1"},
			{Kind: "thread", ID: "thread-1"},
		},
		LinkedEntities: map[string]any{
			"proposal_id": "proposal-1",
		},
	})

	if !strings.Contains(strings.ToLower(result.Summary), "proposal") {
		t.Fatalf("expected scope in summary, got %q", result.Summary)
	}
	if len(result.KeyFacts) == 0 {
		t.Fatal("expected key facts")
	}
}

func TestBuildArtifactPayloadIncludesSections(t *testing.T) {
	service := NewService(nil, nil, nil)
	markdown, metadataJSON, sourceRefsJSON, err := service.buildArtifactPayload(2, ManifestPayload{
		Scope:   "thread",
		Summary: "Thread summary",
		SourceRefs: []research.ManifestSourceRef{
			{Kind: "thread", ID: "thread-1"},
		},
		KeyFacts:        []string{"fact"},
		Risks:           []string{"risk"},
		OpenQuestions:   []string{"question"},
		RecentLearnings: []string{"learning"},
		NextActions:     []string{"action"},
		ScopeRef:        map[string]string{"thread_id": "thread-1"},
	}, "unit_test")
	if err != nil {
		t.Fatalf("buildArtifactPayload returned error: %v", err)
	}
	if !strings.Contains(markdown, "Thread Manifest v2") {
		t.Fatalf("expected thread manifest header, got %q", markdown)
	}
	if len(metadataJSON) == 0 || len(sourceRefsJSON) == 0 {
		t.Fatal("expected metadata and source refs json")
	}
}

func TestManifestSeedQueryUsesRetrievalSeeds(t *testing.T) {
	payloadJSON, err := json.Marshal(ManifestPayload{
		Summary: "fallback summary",
		RetrievalSeeds: []research.ManifestRetrievalSeed{
			{Query: "alpha"},
			{Query: "beta"},
		},
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	query := manifestSeedQuery(payloadJSON)
	if !strings.Contains(query, "alpha") || !strings.Contains(query, "beta") {
		t.Fatalf("expected retrieval seeds in query, got %q", query)
	}
}
