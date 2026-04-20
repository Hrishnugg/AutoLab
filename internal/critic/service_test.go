package critic

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

type criticTestProvider struct {
	result providers.CritiqueResult
	err    error
}

func (p criticTestProvider) Name() string { return "critic-test" }

func (p criticTestProvider) AnalyzeResearchItem(context.Context, providers.ScoutAnalysisRequest) (providers.ScoutAssessment, error) {
	return providers.ScoutAssessment{}, nil
}

func (p criticTestProvider) PlanDiscoveryAgenda(context.Context, providers.DiscoveryAgendaRequest) (providers.DiscoveryAgendaResult, error) {
	return providers.DiscoveryAgendaResult{}, nil
}

func (p criticTestProvider) DraftProposal(context.Context, providers.ProposalDraftRequest) (providers.ProposalDraft, error) {
	return providers.ProposalDraft{}, nil
}

func (p criticTestProvider) PlanThreadProgram(context.Context, providers.ThreadProgramRequest) (providers.ThreadProgramPlan, error) {
	return providers.ThreadProgramPlan{}, nil
}

func (p criticTestProvider) ReviewProposal(context.Context, providers.ProposalReviewRequest) (providers.ProposalReviewResult, error) {
	return providers.ProposalReviewResult{}, nil
}

func (p criticTestProvider) ReviewCritique(context.Context, providers.CritiqueRequest) (providers.CritiqueResult, error) {
	return p.result, p.err
}

func (p criticTestProvider) ComposeManifest(context.Context, providers.ManifestComposeRequest) (providers.ManifestComposition, error) {
	return providers.ManifestComposition{}, nil
}

func (p criticTestProvider) ReviewStrategicCouncil(context.Context, providers.StrategicCouncilRequest) (providers.StrategicCouncilResult, error) {
	return providers.StrategicCouncilResult{}, nil
}

func TestReviewIterationRequiresAnalyzer(t *testing.T) {
	service := NewService(nil, nil, nil)
	_, err := service.ReviewIteration(context.Background(), ReviewRequest{
		IterationID:     "iteration-1",
		ExperimentID:    "experiment-1",
		ProposalID:      "proposal-1",
		ReviewedGitSHA:  "deadbeef",
		SuccessCriteria: json.RawMessage(`{"human_readable":["ship it"],"criteria":[]}`),
	})
	if err == nil || !strings.Contains(err.Error(), "critic service not configured") {
		t.Fatalf("expected critic service not configured error, got %v", err)
	}
}

func TestReviewIterationPersistsCriticReviewAndVerdict(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Mode:            "build",
		Scratchpad:      "engineer notes",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}
	if err := db.Store.MarkEngineerIterationReady(ctx, research.MarkEngineerIterationReadyParams{
		ID:          iteration.ID,
		ReadyGitSHA: "deadbeef",
		ReadyGitTag: "iter-1-ready",
	}); err != nil {
		t.Fatalf("mark engineer iteration ready: %v", err)
	}

	provider := criticTestProvider{
		result: providers.CritiqueResult{
			Verdict:    "launch_full",
			Confidence: 87,
			Summary:    "Ready to launch after review.",
			FlaggedIssues: []providers.CritiqueIssue{
				{Severity: "minor", Category: "other", Message: "No blocking issues found."},
			},
			SuggestedNextSteps: []string{"launch the experiment"},
			Call: &providers.AnalysisCall{
				ModelProvider:    "openai",
				ModelName:        "gpt-5.4",
				InputTokens:      120,
				OutputTokens:     45,
				RequestPayload:   map[string]any{"iteration_id": iteration.ID},
				ResponsePayload:  map[string]any{"verdict": "launch_full"},
				StructuredOutput: map[string]any{"summary": "Ready to launch after review."},
				Status:           "succeeded",
			},
		},
	}
	service := NewService(nil, db.Store, provider)

	result, err := service.ReviewIteration(ctx, ReviewRequest{
		IterationID:      iteration.ID,
		ExperimentID:     experiment.ID,
		ProposalID:       experiment.ProposalID,
		ReviewedGitSHA:   "deadbeef",
		ReviewStage:      "pre_launch",
		ProposalTitle:    "Seed Proposal",
		Hypothesis:       "Seeded hypothesis.",
		SuccessCriteria:  json.RawMessage(`{"human_readable":["beat baseline"],"criteria":[]}`),
		AGENTSMDBody:     "# AGENTS",
		GitDiff:          "diff --git a/file.go b/file.go",
		CurrentFileTree:  "internal/critic/service.go",
		KeyFiles:         map[string]string{"internal/critic/service.go": "package critic"},
		OutputsSummary:   "targeted tests passed",
		PriorVerdictJSON: json.RawMessage(`{"verdict":"revise"}`),
		WorkingContext:   "operator-triggered review",
	})
	if err != nil {
		t.Fatalf("ReviewIteration returned error: %v", err)
	}
	if result.ReviewID == "" {
		t.Fatal("expected persisted review id")
	}
	if result.Verdict != "launch_full" {
		t.Fatalf("unexpected verdict %q", result.Verdict)
	}
	if result.Confidence != 0.87 {
		t.Fatalf("expected normalized confidence 0.87, got %v", result.Confidence)
	}
	if len(result.FlaggedIssues) != 1 || len(result.NextSteps) != 1 {
		t.Fatalf("unexpected result payload: %+v", result)
	}

	reviews, err := db.Store.ListCriticReviewsByIteration(ctx, iteration.ID)
	if err != nil {
		t.Fatalf("list critic reviews: %v", err)
	}
	if len(reviews) != 1 {
		t.Fatalf("expected 1 critic review, got %d", len(reviews))
	}
	if reviews[0].Verdict != "launch_full" {
		t.Fatalf("unexpected persisted verdict: %+v", reviews[0])
	}
	if reviews[0].Confidence != 0.87 {
		t.Fatalf("expected persisted normalized confidence 0.87, got %v", reviews[0].Confidence)
	}
	if reviews[0].LLMRunID == nil || *reviews[0].LLMRunID == "" {
		t.Fatalf("expected llm run id to persist: %+v", reviews[0])
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations: %v", err)
	}
	if len(iterations) != 1 || iterations[0].CriticVerdict != "launch_full" {
		t.Fatalf("expected engineer iteration verdict update, got %+v", iterations)
	}

	promptVersions, _, err := db.Store.ListPromptVersions(ctx, research.ListPromptVersionsParams{Limit: 10})
	if err != nil {
		t.Fatalf("list prompt versions: %v", err)
	}
	foundPrompt := false
	for _, version := range promptVersions {
		if version.Name == "critic-iteration-review" && version.Role == "critic" && version.Version == "v1" {
			foundPrompt = true
			break
		}
	}
	if !foundPrompt {
		t.Fatalf("expected critic prompt version to be persisted, got %+v", promptVersions)
	}
}
