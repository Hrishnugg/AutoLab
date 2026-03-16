package reviewer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

type RunRequest struct {
	Limit int `json:"limit"`
}

type RunResult struct {
	Processed        int      `json:"processed"`
	ReviewsCreated   int      `json:"reviews_created"`
	ProposalsUpdated int      `json:"proposals_updated"`
	ApproveSignals   int      `json:"approve_signals"`
	ReviseSignals    int      `json:"revise_signals"`
	RejectSignals    int      `json:"reject_signals"`
	ProposalIDs      []string `json:"proposal_ids"`
	ReviewerRoles    []string `json:"reviewer_roles"`
}

type Service struct {
	logger    *slog.Logger
	research  *research.Store
	analyzer  providers.AnalysisProvider
	profiles  []profile
	provider  string
	modelName string
}

type profile struct {
	Role        string
	PrimaryAxis string
}

func NewService(logger *slog.Logger, researchStore *research.Store, analyzers ...providers.AnalysisProvider) *Service {
	var analyzer providers.AnalysisProvider
	if len(analyzers) > 0 {
		analyzer = analyzers[0]
	}

	providerName := "system"
	modelName := "heuristic-review-v1"
	if analyzer != nil {
		providerName = analyzer.Name()
		modelName = analyzer.Name() + "-proposal-review-v1"
	}

	return &Service{
		logger:    logger,
		research:  researchStore,
		analyzer:  analyzer,
		provider:  providerName,
		modelName: modelName,
		profiles: []profile{
			{Role: "feasibility_reviewer", PrimaryAxis: "feasibility"},
			{Role: "novelty_reviewer", PrimaryAxis: "novelty"},
			{Role: "strategic_fit_reviewer", PrimaryAxis: "strategic_fit"},
		},
	}
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("reviewer service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	candidates, err := s.research.ListProposalReviewCandidates(ctx, limit)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:     len(candidates),
		ProposalIDs:   make([]string, 0, len(candidates)),
		ReviewerRoles: make([]string, 0, len(candidates)*len(s.profiles)),
	}

	for _, candidate := range candidates {
		for _, profile := range s.profiles {
			reviewParams, err := s.buildReview(ctx, candidate, profile)
			if err != nil {
				return RunResult{}, err
			}
			if err := s.research.UpsertProposalReview(ctx, reviewParams); err != nil {
				return RunResult{}, fmt.Errorf("upsert review for proposal %s: %w", candidate.ProposalID, err)
			}
			result.ReviewsCreated++
			result.ReviewerRoles = append(result.ReviewerRoles, profile.Role)
			switch reviewParams.Recommendation {
			case "approve":
				result.ApproveSignals++
			case "revise":
				result.ReviseSignals++
			case "reject":
				result.RejectSignals++
			}
		}

		result.ProposalsUpdated++
		result.ProposalIDs = append(result.ProposalIDs, candidate.ProposalID)
	}

	return result, nil
}

func (s *Service) buildReview(ctx context.Context, candidate research.ProposalReviewCandidate, profile profile) (research.UpsertProposalReviewParams, error) {
	if s.analyzer != nil {
		return s.buildReviewWithProvider(ctx, candidate, profile)
	}

	return s.buildReviewHeuristic(candidate, profile)
}

func (s *Service) buildReviewWithProvider(ctx context.Context, candidate research.ProposalReviewCandidate, profile profile) (research.UpsertProposalReviewParams, error) {
	review, err := s.analyzer.ReviewProposal(ctx, providers.ProposalReviewRequest{
		ProposalID:           candidate.ProposalID,
		ThreadID:             candidate.ThreadID,
		SourceResearchItemID: candidate.SourceResearchItemID,
		ProposalTitle:        candidate.ProposalTitle,
		ProposalSummary:      candidate.ProposalSummary,
		Hypothesis:           candidate.Hypothesis,
		Status:               candidate.Status,
		SourceTitle:          candidate.SourceTitle,
		CanonicalURL:         candidate.CanonicalURL,
		Domain:               candidate.Domain,
		ScoutKey:             candidate.ScoutKey,
		TasteScore:           candidate.TasteScore,
		TasteConfidence:      candidate.TasteConfidence,
		HasPDFArtifact:       candidate.HasPDFArtifact,
		HasFullText:          candidate.HasFullText,
		FullTextSnippet:      candidate.FullTextSnippet,
		PDF:                  reviewDocument(candidate.PDFStorageURI, "source_pdf", "application/pdf", "Seed paper PDF"),
		ReviewerRole:         profile.Role,
		PrimaryAxis:          profile.PrimaryAxis,
	})
	if err != nil {
		return research.UpsertProposalReviewParams{}, fmt.Errorf("review proposal: %w", err)
	}

	llmRunID, err := llmtrace.Persist(ctx, s.research, reviewerPromptVersionParams(), review.Call)
	if err != nil {
		return research.UpsertProposalReviewParams{}, fmt.Errorf("persist reviewer llm trace: %w", err)
	}

	scoresJSON, err := json.Marshal(review.Scores)
	if err != nil {
		return research.UpsertProposalReviewParams{}, fmt.Errorf("marshal review scores: %w", err)
	}

	reasoningJSON, err := json.Marshal(review.Reasoning)
	if err != nil {
		return research.UpsertProposalReviewParams{}, fmt.Errorf("marshal review reasoning: %w", err)
	}

	disagreementJSON, err := json.Marshal(review.DisagreementFlags)
	if err != nil {
		return research.UpsertProposalReviewParams{}, fmt.Errorf("marshal disagreement flags: %w", err)
	}

	return research.UpsertProposalReviewParams{
		ProposalID:            candidate.ProposalID,
		ReviewerRole:          profile.Role,
		ModelProvider:         s.provider,
		ModelName:             s.modelName,
		PrimaryAxis:           profile.PrimaryAxis,
		ScoresJSON:            scoresJSON,
		Recommendation:        review.Recommendation,
		ReasoningJSON:         reasoningJSON,
		DisagreementFlagsJSON: disagreementJSON,
		LLMRunID:              llmRunID,
	}, nil
}

func (s *Service) buildReviewHeuristic(candidate research.ProposalReviewCandidate, profile profile) (research.UpsertProposalReviewParams, error) {
	score := axisScore(candidate, profile.PrimaryAxis)
	recommendation := recommendationForScore(score)

	scoresJSON, err := json.Marshal(map[string]any{
		"axis_score":       score,
		"taste_score":      candidate.TasteScore,
		"taste_confidence": candidate.TasteConfidence,
		"has_pdf_artifact": candidate.HasPDFArtifact,
		"has_full_text":    candidate.HasFullText,
		"proposal_status":  candidate.Status,
	})
	if err != nil {
		return research.UpsertProposalReviewParams{}, fmt.Errorf("marshal review scores: %w", err)
	}

	reasoningJSON, err := json.Marshal(map[string]any{
		"summary": reviewSummary(candidate, profile, score, recommendation),
		"checks": []string{
			"reviewed proposal summary and hypothesis",
			"looked at Scout/Taste context from the source research item",
			"used document availability as a tractability signal",
		},
	})
	if err != nil {
		return research.UpsertProposalReviewParams{}, fmt.Errorf("marshal review reasoning: %w", err)
	}

	disagreementJSON, err := json.Marshal(map[string]any{
		"needs_human_check": recommendation != "approve",
		"axis":              profile.PrimaryAxis,
	})
	if err != nil {
		return research.UpsertProposalReviewParams{}, fmt.Errorf("marshal disagreement flags: %w", err)
	}

	return research.UpsertProposalReviewParams{
		ProposalID:            candidate.ProposalID,
		ReviewerRole:          profile.Role,
		ModelProvider:         s.provider,
		ModelName:             s.modelName,
		PrimaryAxis:           profile.PrimaryAxis,
		ScoresJSON:            scoresJSON,
		Recommendation:        recommendation,
		ReasoningJSON:         reasoningJSON,
		DisagreementFlagsJSON: disagreementJSON,
	}, nil
}

func reviewDocument(uri, kind, contentType, label string) *providers.DocumentAttachment {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return nil
	}

	return &providers.DocumentAttachment{
		Kind:        kind,
		URI:         uri,
		ContentType: contentType,
		Label:       label,
	}
}

func reviewerPromptVersionParams() research.EnsurePromptVersionParams {
	outputSchemaJSON, _ := json.Marshal(map[string]any{
		"type": "proposal_review",
		"fields": []string{
			"recommendation",
			"axis_score",
			"summary",
			"checks",
			"disagreement_flags",
			"scores",
			"reasoning",
		},
	})

	return research.EnsurePromptVersionParams{
		Name:             "reviewer-proposal-analysis",
		Role:             "reviewer",
		Version:          "v1",
		Template:         "Review a proposal on a single axis and return structured review JSON.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func axisScore(candidate research.ProposalReviewCandidate, axis string) float64 {
	text := strings.ToLower(candidate.ProposalTitle + " " + candidate.ProposalSummary + " " + candidate.Hypothesis + " " + candidate.SourceTitle)

	base := 55.0
	switch axis {
	case "feasibility":
		base += candidate.TasteScore * 0.20
		if candidate.HasPDFArtifact {
			base += 10
		}
		if candidate.HasFullText {
			base += 12
		}
		if strings.Contains(text, "benchmark") || strings.Contains(text, "reproduce") {
			base += 4
		}
	case "novelty":
		base += candidate.TasteScore * 0.30
		if strings.Contains(text, "extend") || strings.Contains(text, "generalization") || strings.Contains(text, "robust") {
			base += 8
		}
		if strings.Contains(text, "multimodal") || strings.Contains(text, "agent") {
			base += 4
		}
	case "strategic_fit":
		base += candidate.TasteScore * 0.25
		base += candidate.TasteConfidence * 0.10
		if candidate.Domain == "ai_ml" {
			base += 5
		}
		if candidate.ScoutKey == "agents" || candidate.ScoutKey == "foundation_models" {
			base += 5
		}
	default:
		base += candidate.TasteScore * 0.20
	}

	return round2(math.Min(96, base))
}

func recommendationForScore(score float64) string {
	switch {
	case score >= 78:
		return "approve"
	case score >= 65:
		return "revise"
	default:
		return "reject"
	}
}

func reviewSummary(candidate research.ProposalReviewCandidate, profile profile, score float64, recommendation string) string {
	return fmt.Sprintf(
		"%s reviewed %q on the %s axis. Score %.2f with recommendation %s. Source taste score %.2f and full text available: %t.",
		profile.Role,
		candidate.ProposalTitle,
		profile.PrimaryAxis,
		score,
		recommendation,
		candidate.TasteScore,
		candidate.HasFullText,
	)
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}
