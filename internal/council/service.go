package council

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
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
	Processed     int      `json:"processed"`
	Resolved      int      `json:"resolved"`
	Approved      int      `json:"approved"`
	ReviseCount   int      `json:"revise_count"`
	Rejected      int      `json:"rejected"`
	VotesCreated  int      `json:"votes_created"`
	ProposalIDs   []string `json:"proposal_ids"`
	EscalationIDs []string `json:"escalation_ids"`
}

type Member struct {
	Role        string
	PrimaryAxis string
	Analyzer    providers.AnalysisProvider
}

type Service struct {
	logger   *slog.Logger
	research *research.Store
	members  []Member
}

func NewService(logger *slog.Logger, researchStore *research.Store, members ...Member) *Service {
	configured := make([]Member, 0, len(members))
	for _, member := range members {
		if member.Analyzer == nil {
			continue
		}
		if strings.TrimSpace(member.Role) == "" {
			continue
		}
		if strings.TrimSpace(member.PrimaryAxis) == "" {
			member.PrimaryAxis = "governance"
		}
		configured = append(configured, member)
	}
	return &Service{
		logger:   logger,
		research: researchStore,
		members:  configured,
	}
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("council service not configured")
	}
	if len(s.members) == 0 {
		return RunResult{}, fmt.Errorf("council service has no configured members")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	candidates, err := s.research.ListCouncilCandidates(ctx, limit)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:     len(candidates),
		ProposalIDs:   make([]string, 0, len(candidates)),
		EscalationIDs: make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		if err := s.research.UpdateCouncilEscalationStatus(ctx, candidate.EscalationID, "under_review", "", nil); err != nil {
			return RunResult{}, fmt.Errorf("mark escalation under_review: %w", err)
		}

		votes := make([]MemberVote, 0, len(s.members))
		for _, member := range s.members {
			vote, err := s.buildVote(ctx, candidate, member)
			if err != nil {
				return RunResult{}, fmt.Errorf("build council vote for proposal %s: %w", candidate.ProposalID, err)
			}
			if err := s.research.UpsertCouncilVote(ctx, vote.ToParams(candidate)); err != nil {
				return RunResult{}, fmt.Errorf("upsert council vote: %w", err)
			}
			votes = append(votes, vote)
			result.VotesCreated++
		}

		deliberation := Resolve(candidate.ProposalTitle, candidate.EscalationSummary, candidate.EscalationReasonsJSON, votes)
		evidenceJSON, err := json.Marshal(deliberation.Evidence)
		if err != nil {
			return RunResult{}, fmt.Errorf("marshal council evidence: %w", err)
		}
		if err := s.research.UpdateCouncilEscalationStatus(ctx, candidate.EscalationID, "resolved", deliberation.Summary, evidenceJSON); err != nil {
			return RunResult{}, fmt.Errorf("resolve council escalation: %w", err)
		}

		switch deliberation.Recommendation {
		case "approve":
			approvedBy := "council"
			if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, "approved", &approvedBy); err != nil {
				return RunResult{}, fmt.Errorf("update proposal approved: %w", err)
			}
			result.Approved++
		case "reject", "veto":
			if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, "rejected", nil); err != nil {
				return RunResult{}, fmt.Errorf("update proposal rejected: %w", err)
			}
			result.Rejected++
		default:
			if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, "under_review", nil); err != nil {
				return RunResult{}, fmt.Errorf("update proposal under_review: %w", err)
			}
			result.ReviseCount++
		}

		result.Resolved++
		result.ProposalIDs = append(result.ProposalIDs, candidate.ProposalID)
		result.EscalationIDs = append(result.EscalationIDs, candidate.EscalationID)

		if err := s.insertDiscoveryEntry(ctx, candidate, deliberation); err != nil && s.logger != nil {
			s.logger.Error("failed to insert council discovery entry", "proposal_id", candidate.ProposalID, "escalation_id", candidate.EscalationID, "error", err)
		}

		if s.logger != nil {
			s.logger.Info(
				"council resolved proposal escalation",
				"proposal_id", candidate.ProposalID,
				"escalation_id", candidate.EscalationID,
				"recommendation", deliberation.Recommendation,
				"summary", deliberation.Summary,
			)
		}
	}

	return result, nil
}

func (s *Service) insertDiscoveryEntry(ctx context.Context, candidate research.CouncilCandidate, deliberation Deliberation) error {
	if s.research == nil {
		return nil
	}

	payloadJSON, err := json.Marshal(map[string]any{
		"proposal_id":          candidate.ProposalID,
		"escalation_id":        candidate.EscalationID,
		"recommendation":       deliberation.Recommendation,
		"escalation_summary":   candidate.EscalationSummary,
		"deliberation_summary": deliberation.Summary,
		"evidence":             deliberation.Evidence,
	})
	if err != nil {
		return fmt.Errorf("marshal council discovery payload: %w", err)
	}

	entryType := "result"
	switch deliberation.Recommendation {
	case "reject", "veto":
		entryType = "warning"
	case "revise":
		entryType = "insight"
	}

	threadID := candidate.ThreadID
	proposalID := candidate.ProposalID
	return s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:       &threadID,
		ProposalID:     &proposalID,
		SourceWorkflow: "council",
		EntryType:      entryType,
		Title:          fmt.Sprintf("Council %s for %s", deliberation.Recommendation, candidate.ProposalTitle),
		Body:           deliberation.Summary,
		PayloadJSON:    payloadJSON,
	})
}

func (s *Service) buildVote(ctx context.Context, candidate research.CouncilCandidate, member Member) (MemberVote, error) {
	review, err := member.Analyzer.ReviewProposal(ctx, providers.ProposalReviewRequest{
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
		ReviewerRole:         member.Role,
		PrimaryAxis:          member.PrimaryAxis,
		DeliberationStage:    "council",
		EscalationSummary:    candidate.EscalationSummary,
		EscalationReasons:    decodeStringList(candidate.EscalationReasonsJSON),
		PriorReviewSummary:   summarizePriorReviews(candidate.PriorReviewsJSON),
	})
	if err != nil {
		return MemberVote{}, err
	}

	llmRunID, err := llmtrace.Persist(ctx, s.research, councilPromptVersionParams(), review.Call)
	if err != nil {
		return MemberVote{}, fmt.Errorf("persist council llm trace: %w", err)
	}

	reasoningJSON, err := json.Marshal(map[string]any{
		"summary":            review.Summary,
		"checks":             review.Checks,
		"reasoning":          review.Reasoning,
		"disagreement_flags": review.DisagreementFlags,
	})
	if err != nil {
		return MemberVote{}, fmt.Errorf("marshal council reasoning: %w", err)
	}

	scores := map[string]any{}
	for key, value := range review.Scores {
		scores[key] = value
	}
	scores["axis_score"] = review.AxisScore
	scoresJSON, err := json.Marshal(scores)
	if err != nil {
		return MemberVote{}, fmt.Errorf("marshal council scores: %w", err)
	}

	modelProvider := member.Analyzer.Name()
	modelName := modelProvider + "-council"
	if review.Call != nil {
		if value := strings.TrimSpace(review.Call.ModelProvider); value != "" {
			modelProvider = value
		}
		if value := strings.TrimSpace(review.Call.ModelName); value != "" {
			modelName = value
		}
	}

	confidence := review.AxisScore
	if value, ok := numericValue(review.Scores["confidence"]); ok {
		confidence = value
	}
	if confidence <= 0 {
		confidence = candidate.TasteConfidence
	}

	return MemberVote{
		CouncilRole:    member.Role,
		ModelProvider:  modelProvider,
		ModelName:      modelName,
		Recommendation: review.Recommendation,
		Confidence:     confidence,
		Summary:        review.Summary,
		ReasoningJSON:  reasoningJSON,
		ScoresJSON:     scoresJSON,
		LLMRunID:       llmRunID,
	}, nil
}

func councilPromptVersionParams() research.EnsurePromptVersionParams {
	outputSchemaJSON, _ := json.Marshal(map[string]any{
		"type": "council_vote",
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
		Name:             "council-deliberation-analysis",
		Role:             "council",
		Version:          "v1",
		Template:         "Deliberate on an escalated proposal and return a structured council vote.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func summarizePriorReviews(raw json.RawMessage) string {
	var payload []map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil || len(payload) == 0 {
		return ""
	}
	lines := make([]string, 0, len(payload))
	for _, item := range payload {
		role, _ := item["reviewer_role"].(string)
		recommendation, _ := item["recommendation"].(string)
		axis, _ := item["primary_axis"].(string)
		line := strings.TrimSpace(strings.Join([]string{role, axis, recommendation}, " "))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "; ")
}

func decodeStringList(raw json.RawMessage) []string {
	var out []string
	_ = json.Unmarshal(raw, &out)
	return out
}

func numericValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	default:
		return 0, false
	}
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
