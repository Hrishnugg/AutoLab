package critic

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	confidencepkg "github.com/Hrishnugg/AutoLab/internal/confidence"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Service struct {
	logger   *slog.Logger
	research *research.Store
	analyzer providers.AnalysisProvider
}

type ReviewRequest struct {
	IterationID      string
	ExperimentID     string
	ProposalID       string
	ThreadID         string
	WorkflowRunID    *string
	ReviewedGitSHA   string
	ReviewStage      string
	ProposalTitle    string
	Hypothesis       string
	SuccessCriteria  json.RawMessage
	AGENTSMDBody     string
	GitDiff          string
	CurrentFileTree  string
	KeyFiles         map[string]string
	OutputsSummary   string
	PriorVerdictJSON json.RawMessage
	WorkingContext   string
}

type ReviewResult struct {
	ReviewID      string                    `json:"review_id"`
	Verdict       string                    `json:"verdict"`
	Confidence    float64                   `json:"confidence"`
	Summary       string                    `json:"summary"`
	FlaggedIssues []providers.CritiqueIssue `json:"flagged_issues"`
	NextSteps     []string                  `json:"next_steps"`
}

func NewService(logger *slog.Logger, store *research.Store, analyzer providers.AnalysisProvider) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		logger:   logger,
		research: store,
		analyzer: analyzer,
	}
}

func (s *Service) ReviewIteration(ctx context.Context, req ReviewRequest) (ReviewResult, error) {
	if s.research == nil || s.analyzer == nil {
		return ReviewResult{}, fmt.Errorf("critic service not configured")
	}
	if strings.TrimSpace(req.IterationID) == "" || strings.TrimSpace(req.ExperimentID) == "" || strings.TrimSpace(req.ProposalID) == "" || strings.TrimSpace(req.ReviewedGitSHA) == "" {
		return ReviewResult{}, fmt.Errorf("critic review requires iteration_id, experiment_id, proposal_id, and reviewed_git_sha")
	}

	workflowRunID := strings.TrimSpace(valueOrEmpty(req.WorkflowRunID))
	if workflowRunID != "" {
		ctx = jobs.WithWorkflowRunID(ctx, workflowRunID)
	} else if ctxWorkflowRunID := jobs.WorkflowRunID(ctx); ctxWorkflowRunID != "" {
		workflowRunID = ctxWorkflowRunID
	}

	reviewStage := strings.TrimSpace(req.ReviewStage)
	if reviewStage == "" {
		reviewStage = "pre_launch"
	}

	critique, err := s.analyzer.ReviewCritique(ctx, providers.CritiqueRequest{
		IterationID:      strings.TrimSpace(req.IterationID),
		ExperimentID:     strings.TrimSpace(req.ExperimentID),
		ProposalID:       strings.TrimSpace(req.ProposalID),
		ThreadID:         strings.TrimSpace(req.ThreadID),
		ReviewStage:      reviewStage,
		ProposalTitle:    strings.TrimSpace(req.ProposalTitle),
		Hypothesis:       strings.TrimSpace(req.Hypothesis),
		SuccessCriteria:  req.SuccessCriteria,
		AGENTSMDBody:     req.AGENTSMDBody,
		GitDiff:          req.GitDiff,
		CurrentFileTree:  req.CurrentFileTree,
		KeyFiles:         req.KeyFiles,
		OutputsSummary:   req.OutputsSummary,
		PriorVerdictJSON: req.PriorVerdictJSON,
		WorkingContext:   req.WorkingContext,
	})
	if err != nil {
		return ReviewResult{}, fmt.Errorf("critic analyzer call: %w", err)
	}

	if critique.FlaggedIssues == nil {
		critique.FlaggedIssues = []providers.CritiqueIssue{}
	}
	if critique.SuggestedNextSteps == nil {
		critique.SuggestedNextSteps = []string{}
	}

	llmRunID, err := llmtrace.Persist(ctx, s.research, promptVersionParams(), critique.Call)
	if err != nil {
		return ReviewResult{}, fmt.Errorf("persist critic llm trace: %w", err)
	}

	feedbackJSON, err := json.Marshal(map[string]any{
		"summary":              strings.TrimSpace(critique.Summary),
		"suggested_next_steps": critique.SuggestedNextSteps,
	})
	if err != nil {
		return ReviewResult{}, fmt.Errorf("marshal critic feedback: %w", err)
	}
	flaggedIssuesJSON, err := json.Marshal(critique.FlaggedIssues)
	if err != nil {
		return ReviewResult{}, fmt.Errorf("marshal critic flagged issues: %w", err)
	}

	normalizedConfidence := confidencepkg.Normalize(critique.Confidence)
	review, err := s.research.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:       strings.TrimSpace(req.IterationID),
		WorkflowRunID:     stringPointer(workflowRunID),
		ReviewedGitSHA:    strings.TrimSpace(req.ReviewedGitSHA),
		ReviewStage:       reviewStage,
		Verdict:           critique.Verdict,
		FeedbackJSON:      feedbackJSON,
		Confidence:        normalizedConfidence,
		FlaggedIssuesJSON: flaggedIssuesJSON,
		LLMRunID:          llmRunID,
	})
	if err != nil {
		return ReviewResult{}, fmt.Errorf("persist critic review: %w", err)
	}

	if err := s.research.SetEngineerIterationCriticVerdict(ctx, strings.TrimSpace(req.IterationID), critique.Verdict); err != nil {
		return ReviewResult{}, fmt.Errorf("update engineer iteration critic verdict: %w", err)
	}

	return ReviewResult{
		ReviewID:      review.ID,
		Verdict:       critique.Verdict,
		Confidence:    normalizedConfidence,
		Summary:       strings.TrimSpace(critique.Summary),
		FlaggedIssues: critique.FlaggedIssues,
		NextSteps:     critique.SuggestedNextSteps,
	}, nil
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func stringPointer(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}
