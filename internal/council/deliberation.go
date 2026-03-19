package council

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type MemberVote struct {
	CouncilRole    string
	ModelProvider  string
	ModelName      string
	Recommendation string
	Confidence     float64
	Summary        string
	ReasoningJSON  json.RawMessage
	ScoresJSON     json.RawMessage
	LLMRunID       *string
}

func (v MemberVote) ToParams(candidate research.CouncilCandidate) research.UpsertCouncilVoteParams {
	return research.UpsertCouncilVoteParams{
		EscalationID:   candidate.EscalationID,
		ProposalID:     candidate.ProposalID,
		CouncilRole:    v.CouncilRole,
		ModelProvider:  v.ModelProvider,
		ModelName:      v.ModelName,
		Recommendation: normalizedRecommendation(v.Recommendation),
		Confidence:     v.Confidence,
		Summary:        v.Summary,
		ReasoningJSON:  v.ReasoningJSON,
		ScoresJSON:     v.ScoresJSON,
		LLMRunID:       v.LLMRunID,
	}
}

type DeliberationEvidence struct {
	VoteCount             int            `json:"vote_count"`
	RecommendationCounts  map[string]int `json:"recommendation_counts"`
	AverageConfidence     float64        `json:"average_confidence"`
	EscalationReasons     []string       `json:"escalation_reasons"`
	MemberSummaries       []string       `json:"member_summaries"`
	EscalationSummary     string         `json:"escalation_summary"`
	DisagreementMagnitude int            `json:"disagreement_magnitude"`
}

type Deliberation struct {
	Recommendation string              `json:"recommendation"`
	Summary        string              `json:"summary"`
	Evidence       DeliberationEvidence `json:"evidence"`
}

func Resolve(title, escalationSummary string, escalationReasonsJSON json.RawMessage, votes []MemberVote) Deliberation {
	counts := map[string]int{}
	summaries := make([]string, 0, len(votes))
	totalConfidence := 0.0
	uniqueRecommendations := map[string]struct{}{}

	for _, vote := range votes {
		recommendation := normalizedRecommendation(vote.Recommendation)
		if recommendation == "" {
			recommendation = "revise"
		}
		counts[recommendation]++
		uniqueRecommendations[recommendation] = struct{}{}
		totalConfidence += vote.Confidence

		summary := strings.TrimSpace(vote.Summary)
		if summary != "" {
			summaries = append(summaries, fmt.Sprintf("%s: %s", vote.CouncilRole, summary))
		}
	}

	reasons := make([]string, 0)
	_ = json.Unmarshal(escalationReasonsJSON, &reasons)

	averageConfidence := 0.0
	if len(votes) > 0 {
		averageConfidence = totalConfidence / float64(len(votes))
	}

	recommendation := "revise"
	switch {
	case counts["veto"] > 0:
		recommendation = "reject"
	case counts["reject"] > counts["approve"] && counts["reject"] >= counts["revise"]:
		recommendation = "reject"
	case counts["approve"] > counts["reject"] && counts["approve"] >= counts["revise"]:
		recommendation = "approve"
	case counts["revise"] > 0:
		recommendation = "revise"
	}

	disagreementMagnitude := len(uniqueRecommendations)
	summary := buildDeliberationSummary(title, recommendation, escalationSummary, reasons, counts, disagreementMagnitude)

	return Deliberation{
		Recommendation: recommendation,
		Summary:        summary,
		Evidence: DeliberationEvidence{
			VoteCount:             len(votes),
			RecommendationCounts:  counts,
			AverageConfidence:     averageConfidence,
			EscalationReasons:     reasons,
			MemberSummaries:       summaries,
			EscalationSummary:     strings.TrimSpace(escalationSummary),
			DisagreementMagnitude: disagreementMagnitude,
		},
	}
}

func buildDeliberationSummary(title, recommendation, escalationSummary string, reasons []string, counts map[string]int, disagreementMagnitude int) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "proposal"
	}

	reasonLabel := ""
	if len(reasons) > 0 {
		sorted := append([]string(nil), reasons...)
		sort.Strings(sorted)
		reasonLabel = strings.Join(sorted, ", ")
	}

	parts := []string{
		fmt.Sprintf("Council resolved %q with recommendation %s.", title, recommendation),
	}
	if reasonLabel != "" {
		parts = append(parts, fmt.Sprintf("Escalation reasons: %s.", reasonLabel))
	}
	if strings.TrimSpace(escalationSummary) != "" {
		parts = append(parts, fmt.Sprintf("Escalation summary: %s.", strings.TrimSpace(escalationSummary)))
	}
	parts = append(parts, fmt.Sprintf("Votes approve=%d revise=%d reject=%d veto=%d.", counts["approve"], counts["revise"], counts["reject"], counts["veto"]))
	if disagreementMagnitude > 1 {
		parts = append(parts, "Council noted meaningful disagreement across members.")
	}
	return strings.Join(parts, " ")
}
