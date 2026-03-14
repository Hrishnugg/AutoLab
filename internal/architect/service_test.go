package architect

import (
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestThreadSlugIncludesStableSuffix(t *testing.T) {
	slug := threadSlug("A New Multimodal Agent System", "12345678-90ab-cdef")
	if !strings.HasSuffix(slug, "12345678") {
		t.Fatalf("expected slug suffix to include research item prefix, got %s", slug)
	}
}

func TestBuildProposalUsesFullTextSignal(t *testing.T) {
	service := NewService(nil, nil)

	params, err := service.buildProposal(research.ArchitectCandidate{
		ResearchItemID:  "item-1",
		Title:           "Paper title",
		Summary:         "Paper summary",
		ScoutKey:        "agents",
		TasteScore:      88.5,
		TasteConfidence: 76.2,
		HasFullText:     true,
	}, "thread-1")
	if err != nil {
		t.Fatalf("buildProposal returned error: %v", err)
	}
	if params.Status != "draft" {
		t.Fatalf("expected draft status, got %s", params.Status)
	}
	if !strings.Contains(params.Hypothesis, "extracted full paper context") {
		t.Fatalf("expected hypothesis to reflect full text availability, got %q", params.Hypothesis)
	}
}
