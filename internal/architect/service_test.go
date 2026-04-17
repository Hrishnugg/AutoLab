package architect

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/providers"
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

func TestBuildProposalFromDraftNormalizesGPUClass(t *testing.T) {
	service := NewService(nil, nil, providers.NewMockAnalysisProvider())

	params, err := service.buildProposalFromDraft(research.ArchitectCandidate{
		ResearchItemID:  "item-1",
		Title:           "Paper title",
		Summary:         "Paper summary",
		ScoutKey:        "agents",
		TasteScore:      88.5,
		TasteConfidence: 76.2,
	}, providers.ProposalDraft{
		ProposalTitle:   "Provider-backed draft",
		ProposalSummary: "Summary",
		Hypothesis:      "Hypothesis",
		ComputeTier:     "medium",
		ExpectedRuntime: "3 weeks",
		GPUClass:        "CPU-only",
	}, "thread-1")
	if err != nil {
		t.Fatalf("buildProposalFromDraft returned error: %v", err)
	}

	var computeEstimate map[string]any
	if err := json.Unmarshal(params.ComputeEstimateJSON, &computeEstimate); err != nil {
		t.Fatalf("unmarshal compute estimate: %v", err)
	}
	if got := computeEstimate["gpu_class"]; got != "cpu" {
		t.Fatalf("expected normalized gpu_class cpu, got %#v", got)
	}
}

func TestBuildRevisionProposalParamsNormalizesGPUClass(t *testing.T) {
	params, err := buildRevisionProposalParams(research.ThreadPlanningProposal{
		ID:                  "proposal-1",
		ThreadID:            "thread-1",
		Title:               "Original",
		Summary:             "Summary",
		Hypothesis:          "Hypothesis",
		ComputeEstimateJSON: json.RawMessage(`{"tier":"small","expected_runtime":"1h","gpu_class":"T4"}`),
	}, providers.ThreadProgramProposalRevision{
		SourceProposalID: "proposal-1",
		ProposalTitle:    "Revision",
		ProposalSummary:  "Revision summary",
		Hypothesis:       "Revision hypothesis",
		ComputeTier:      "medium",
		ExpectedRuntime:  "3 weeks",
		GPUClass:         "CPU-only",
	}, nil)
	if err != nil {
		t.Fatalf("buildRevisionProposalParams returned error: %v", err)
	}

	var computeEstimate map[string]any
	if err := json.Unmarshal(params.ComputeEstimateJSON, &computeEstimate); err != nil {
		t.Fatalf("unmarshal revised compute estimate: %v", err)
	}
	if got := computeEstimate["gpu_class"]; got != "cpu" {
		t.Fatalf("expected normalized revised gpu_class cpu, got %#v", got)
	}
}
