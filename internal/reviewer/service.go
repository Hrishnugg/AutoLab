package reviewer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/council"
	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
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
	Processed          int      `json:"processed"`
	ReviewsCreated     int      `json:"reviews_created"`
	ProposalsUpdated   int      `json:"proposals_updated"`
	ApproveSignals     int      `json:"approve_signals"`
	ReviseSignals      int      `json:"revise_signals"`
	RejectSignals      int      `json:"reject_signals"`
	CouncilEscalations int      `json:"council_escalations"`
	ProposalIDs        []string `json:"proposal_ids"`
	CouncilProposalIDs []string `json:"council_proposal_ids"`
	ReviewerRoles      []string `json:"reviewer_roles"`
}

type Service struct {
	logger    *slog.Logger
	research  *research.Store
	analyzer  providers.AnalysisProvider
	profiles  []profile
	provider  string
	modelName string
	refresher manifests.RefreshScheduler
	contexts  manifests.ContextBuilder
	scheduler architect.Scheduler
}

type profile struct {
	Role        string
	PrimaryAxis string
}

func (s *Service) WithManifestRefresher(refresher manifests.RefreshScheduler) *Service {
	s.refresher = refresher
	return s
}

func (s *Service) WithContextBuilder(builder manifests.ContextBuilder) *Service {
	s.contexts = builder
	return s
}

func (s *Service) WithArchitectScheduler(scheduler architect.Scheduler) *Service {
	s.scheduler = scheduler
	return s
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
		reviewParamsByCandidate := make([]research.UpsertProposalReviewParams, 0, len(s.profiles))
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
			reviewParamsByCandidate = append(reviewParamsByCandidate, reviewParams)
		}

		councilDecision := councilDecisionForCandidate(candidate, reviewParamsByCandidate, council.DefaultLitePolicy())
		if councilDecision.Escalate {
			reasonsJSON, err := json.Marshal(councilDecision.Reasons)
			if err != nil {
				return RunResult{}, fmt.Errorf("marshal council reasons: %w", err)
			}
			evidenceJSON, err := json.Marshal(councilDecision.Evidence)
			if err != nil {
				return RunResult{}, fmt.Errorf("marshal council evidence: %w", err)
			}
			if err := s.research.UpsertCouncilEscalation(ctx, research.UpsertCouncilEscalationParams{
				ProposalID:   candidate.ProposalID,
				Route:        string(councilDecision.Route),
				Status:       "pending",
				ReasonsJSON:  reasonsJSON,
				Summary:      councilDecision.Summary,
				EvidenceJSON: evidenceJSON,
			}); err != nil {
				return RunResult{}, fmt.Errorf("upsert council escalation: %w", err)
			}
			if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, "council_required", nil); err != nil {
				return RunResult{}, fmt.Errorf("update proposal status to council_required: %w", err)
			}
			if s.refresher != nil {
				if err := s.refresher.ScheduleProposalAndThread(ctx, candidate.ProposalID, candidate.ThreadID, "reviewer_escalated_proposal"); err != nil {
					return RunResult{}, fmt.Errorf("schedule manifest refresh from reviewer escalation: %w", err)
				}
			}
			result.CouncilEscalations++
			result.CouncilProposalIDs = append(result.CouncilProposalIDs, candidate.ProposalID)
			s.logger.Info(
				"reviewer escalated proposal to council",
				"proposal_id", candidate.ProposalID,
				"proposal_title", candidate.ProposalTitle,
				"reasons", councilDecision.Reasons,
				"summary", councilDecision.Summary,
			)
		} else {
			status, approvedBy := reviewerResolutionStatus(reviewParamsByCandidate)
			if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, status, approvedBy); err != nil {
				return RunResult{}, fmt.Errorf("apply reviewer resolution to proposal %s: %w", candidate.ProposalID, err)
			}
			if s.refresher != nil {
				if err := s.refresher.ScheduleProposalAndThread(ctx, candidate.ProposalID, candidate.ThreadID, "reviewer_updated_proposal"); err != nil {
					return RunResult{}, fmt.Errorf("schedule manifest refresh from reviewer resolution: %w", err)
				}
			}
			if status == "revision_requested" && s.scheduler != nil {
				if err := s.scheduler.ScheduleThreadPlan(ctx, candidate.ThreadID, "revision_requested"); err != nil {
					return RunResult{}, fmt.Errorf("schedule architect thread plan from reviewer revise decision: %w", err)
				}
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
	workingContext := ""
	if s.contexts != nil {
		if contextResult, err := s.contexts.AssembleContext(ctx, manifests.ContextRequest{
			Scope:      "proposal",
			ThreadID:   &candidate.ThreadID,
			ProposalID: &candidate.ProposalID,
			Query:      strings.TrimSpace(candidate.ProposalTitle + " " + candidate.SourceTitle),
		}); err == nil {
			workingContext = contextResult.AssembledText
		}
	}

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
		WorkingContext:       workingContext,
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

func councilDecisionForCandidate(candidate research.ProposalReviewCandidate, reviews []research.UpsertProposalReviewParams, policy council.LitePolicy) council.Decision {
	decisions := make([]council.ReviewerDecision, 0, len(reviews))
	for _, review := range reviews {
		decisions = append(decisions, council.ReviewerDecision{
			ReviewerRole:    review.ReviewerRole,
			PrimaryAxis:     review.PrimaryAxis,
			Recommendation:  review.Recommendation,
			AxisScore:       extractNumericScore(review.ScoresJSON, "axis_score"),
			Confidence:      extractConfidence(candidate.TasteConfidence, review.ScoresJSON),
			NeedsHumanCheck: extractBool(review.DisagreementFlagsJSON, "needs_human_check"),
			Concerns:        extractStringSlice(review.DisagreementFlagsJSON, "concerns"),
		})
	}

	budgetCents := estimateProposalBudget(candidate.ComputeEstimateJSON)
	riskScore, hasRiskScore := estimateRiskScore(candidate.RiskAssessmentJSON)

	evidence := council.ProposalEvidence{
		ProposalID:         candidate.ProposalID,
		ProposalTitle:      candidate.ProposalTitle,
		ProposalConfidence: candidate.TasteConfidence,
		ReviewerDecisions:  decisions,
		RiskFlags:          extractStringSlice(candidate.RiskAssessmentJSON, "risks"),
	}
	if budgetCents > 0 {
		evidence.EstimatedBudgetCents = &budgetCents
	}
	if hasRiskScore {
		evidence.RiskScore = &riskScore
	}

	return policy.Evaluate(evidence)
}

func reviewerResolutionStatus(reviews []research.UpsertProposalReviewParams) (string, *string) {
	decisions := make([]council.ReviewerDecision, 0, len(reviews))
	for _, review := range reviews {
		decisions = append(decisions, council.ReviewerDecision{
			Recommendation: review.Recommendation,
		})
	}

	switch council.RecommendedResolution(decisions) {
	case "approve":
		approvedBy := "reviewer"
		return "approved", &approvedBy
	case "reject":
		return "rejected", nil
	default:
		return "revision_requested", nil
	}
}

func estimateProposalBudget(raw json.RawMessage) int64 {
	payload := decodeJSONMap(raw)
	if value, ok := int64Value(payload["budget_cents"]); ok {
		return value
	}

	switch strings.ToLower(strings.TrimSpace(stringValue(payload["tier"]))) {
	case "small":
		return 1500
	case "medium":
		return 4500
	case "large", "xlarge":
		return 9000
	default:
		return 0
	}
}

func estimateRiskScore(raw json.RawMessage) (float64, bool) {
	if value := extractNumericScore(raw, "risk_score"); value > 0 {
		return value, true
	}
	if value := extractNumericScore(raw, "confidence"); value > 0 {
		return round2(100 - value), true
	}
	return 0, false
}

func int64Value(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		return int64(typed), true
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	case json.Number:
		parsed, err := typed.Int64()
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func stringValue(value any) string {
	typed, ok := value.(string)
	if !ok {
		return ""
	}
	return typed
}

func extractConfidence(fallback float64, scoresJSON json.RawMessage) float64 {
	if value := extractNumericScore(scoresJSON, "confidence"); value > 0 {
		return value
	}
	if value := extractNumericScore(scoresJSON, "taste_confidence"); value > 0 {
		return value
	}
	return fallback
}

func extractNumericScore(raw json.RawMessage, key string) float64 {
	payload := decodeJSONMap(raw)
	value, ok := payload[key]
	if !ok {
		return 0
	}
	switch typed := value.(type) {
	case float64:
		return typed
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	default:
		return 0
	}
}

func extractBool(raw json.RawMessage, key string) bool {
	payload := decodeJSONMap(raw)
	value, ok := payload[key]
	if !ok {
		return false
	}
	typed, ok := value.(bool)
	return ok && typed
}

func extractStringSlice(raw json.RawMessage, key string) []string {
	payload := decodeJSONMap(raw)
	value, ok := payload[key]
	if !ok {
		return nil
	}
	rawList, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(rawList))
	for _, item := range rawList {
		text, ok := item.(string)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		out = append(out, text)
	}
	return out
}

func decodeJSONMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return map[string]any{}
	}
	if payload == nil {
		return map[string]any{}
	}
	return payload
}
