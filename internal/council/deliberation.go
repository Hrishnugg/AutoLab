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
	Round          int
}

func (v MemberVote) ToParams(candidate research.CouncilCandidate) research.UpsertCouncilVoteParams {
	return research.UpsertCouncilVoteParams{
		EscalationID:   candidate.EscalationID,
		ProposalID:     candidate.ProposalID,
		Round:          v.Round,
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

type RoundEvaluation struct {
	VoteCount              int
	RecommendationCounts   map[string]int
	AverageConfidence      float64
	DisagreementMagnitude  int
	MemberSummaries        []string
	HasVeto                bool
	HasApprove             bool
	HasReject              bool
	MajorityRecommendation string
	HasMajority            bool
}

type DeliberationEvidence struct {
	VoteCount                    int               `json:"vote_count"`
	RecommendationCounts         map[string]int    `json:"recommendation_counts"`
	AverageConfidence            float64           `json:"average_confidence"`
	EscalationReasons            []string          `json:"escalation_reasons"`
	MemberSummaries              []string          `json:"member_summaries"`
	EscalationSummary            string            `json:"escalation_summary"`
	DisagreementMagnitude        int               `json:"disagreement_magnitude"`
	RoundCount                   int               `json:"round_count"`
	RoundTriggerReasons          []string          `json:"round_trigger_reasons,omitempty"`
	RoundOneRecommendationCounts map[string]int    `json:"round_one_recommendation_counts,omitempty"`
	RoundTwoRecommendationCounts map[string]int    `json:"round_two_recommendation_counts,omitempty"`
	SeatProviders                map[string]string `json:"seat_providers,omitempty"`
	ResolutionPath               string            `json:"resolution_path"`
}

type Deliberation struct {
	Recommendation string               `json:"recommendation"`
	Summary        string               `json:"summary"`
	Evidence       DeliberationEvidence `json:"evidence"`
	HumanGate      bool                 `json:"human_gate"`
}

func EvaluateVotes(votes []MemberVote) RoundEvaluation {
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

		if summary := strings.TrimSpace(vote.Summary); summary != "" {
			summaries = append(summaries, fmt.Sprintf("%s: %s", vote.CouncilRole, summary))
		}
	}

	averageConfidence := 0.0
	if len(votes) > 0 {
		averageConfidence = totalConfidence / float64(len(votes))
	}

	majorityRecommendation, hasMajority := majorityRecommendation(counts)
	return RoundEvaluation{
		VoteCount:              len(votes),
		RecommendationCounts:   counts,
		AverageConfidence:      averageConfidence,
		DisagreementMagnitude:  len(uniqueRecommendations),
		MemberSummaries:        summaries,
		HasVeto:                counts["veto"] > 0,
		HasApprove:             counts["approve"] > 0,
		HasReject:              counts["reject"] > 0,
		MajorityRecommendation: majorityRecommendation,
		HasMajority:            hasMajority,
	}
}

func ShouldRunSecondRound(escalationReasons []string, roundOne RoundEvaluation) []string {
	reasons := make([]string, 0, 4)
	reasonSet := map[string]struct{}{}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		if _, ok := reasonSet[value]; ok {
			return
		}
		reasonSet[value] = struct{}{}
		reasons = append(reasons, value)
	}

	if roundOne.HasVeto {
		add("veto_present")
	}
	for _, reason := range escalationReasons {
		switch strings.TrimSpace(reason) {
		case string(EscalationReasonHighRisk):
			add("high_risk")
		case string(EscalationReasonHighCost):
			add("high_cost")
		}
	}
	if !roundOne.HasMajority {
		add("no_majority")
	}
	if roundOne.HasApprove && roundOne.HasReject {
		add("approve_reject_split")
	}

	return reasons
}

func ResolveAfterRoundOne(title, escalationSummary string, escalationReasonsJSON json.RawMessage, roundOne []MemberVote) Deliberation {
	evaluation := EvaluateVotes(roundOne)
	reasons := decodeEscalationReasons(escalationReasonsJSON)
	recommendation := evaluation.MajorityRecommendation
	if recommendation == "" {
		recommendation = "revise"
	}

	return Deliberation{
		Recommendation: recommendation,
		Summary:        buildDeliberationSummary(title, recommendation, escalationSummary, reasons, 1, nil, false, evaluation.RecommendationCounts),
		Evidence: DeliberationEvidence{
			VoteCount:                    evaluation.VoteCount,
			RecommendationCounts:         evaluation.RecommendationCounts,
			AverageConfidence:            evaluation.AverageConfidence,
			EscalationReasons:            reasons,
			MemberSummaries:              evaluation.MemberSummaries,
			EscalationSummary:            strings.TrimSpace(escalationSummary),
			DisagreementMagnitude:        evaluation.DisagreementMagnitude,
			RoundCount:                   1,
			RoundOneRecommendationCounts: cloneRecommendationCounts(evaluation.RecommendationCounts),
			SeatProviders:                seatProviders(roundOne),
			ResolutionPath:               "round_1",
		},
	}
}

func ResolveAfterRoundTwo(title, escalationSummary string, escalationReasonsJSON json.RawMessage, roundOne []MemberVote, roundTwo []MemberVote, triggerReasons []string) Deliberation {
	roundOneEval := EvaluateVotes(roundOne)
	roundTwoEval := EvaluateVotes(roundTwo)
	reasons := decodeEscalationReasons(escalationReasonsJSON)

	recommendation := roundTwoEval.MajorityRecommendation
	if recommendation == "" {
		recommendation = "revise"
	}

	humanGate := false
	resolutionPath := "round_2"
	switch {
	case roundTwoEval.HasVeto:
		humanGate = true
		recommendation = "veto"
		resolutionPath = "round_2_human_gate_veto"
	case roundTwoEval.RecommendationCounts["approve"] >= 2:
		recommendation = "approve"
	case roundTwoEval.RecommendationCounts["reject"] >= 2:
		recommendation = "reject"
	case roundTwoEval.RecommendationCounts["revise"] >= 2:
		recommendation = "revise"
	default:
		humanGate = true
		resolutionPath = "round_2_human_gate_deadlock"
	}

	return Deliberation{
		Recommendation: recommendation,
		Summary:        buildDeliberationSummary(title, recommendation, escalationSummary, reasons, 2, triggerReasons, humanGate, roundTwoEval.RecommendationCounts),
		Evidence: DeliberationEvidence{
			VoteCount:                    roundTwoEval.VoteCount,
			RecommendationCounts:         roundTwoEval.RecommendationCounts,
			AverageConfidence:            roundTwoEval.AverageConfidence,
			EscalationReasons:            reasons,
			MemberSummaries:              roundTwoEval.MemberSummaries,
			EscalationSummary:            strings.TrimSpace(escalationSummary),
			DisagreementMagnitude:        roundTwoEval.DisagreementMagnitude,
			RoundCount:                   2,
			RoundTriggerReasons:          append([]string(nil), triggerReasons...),
			RoundOneRecommendationCounts: cloneRecommendationCounts(roundOneEval.RecommendationCounts),
			RoundTwoRecommendationCounts: cloneRecommendationCounts(roundTwoEval.RecommendationCounts),
			SeatProviders:                seatProviders(roundTwo),
			ResolutionPath:               resolutionPath,
		},
		HumanGate: humanGate,
	}
}

func buildDeliberationSummary(title, recommendation, escalationSummary string, reasons []string, roundCount int, triggerReasons []string, humanGate bool, counts map[string]int) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "proposal"
	}

	parts := []string{
		fmt.Sprintf("Council reviewed %q across %d round(s).", title, roundCount),
	}
	if humanGate {
		parts = append(parts, "The proposal now requires human gate resolution.")
	} else {
		parts = append(parts, fmt.Sprintf("Final recommendation is %s.", recommendation))
	}

	if len(reasons) > 0 {
		sorted := append([]string(nil), reasons...)
		sort.Strings(sorted)
		parts = append(parts, fmt.Sprintf("Escalation reasons: %s.", strings.Join(sorted, ", ")))
	}
	if strings.TrimSpace(escalationSummary) != "" {
		parts = append(parts, fmt.Sprintf("Escalation summary: %s.", strings.TrimSpace(escalationSummary)))
	}
	if len(triggerReasons) > 0 {
		sorted := append([]string(nil), triggerReasons...)
		sort.Strings(sorted)
		parts = append(parts, fmt.Sprintf("Round-two triggers: %s.", strings.Join(sorted, ", ")))
	}
	parts = append(parts, fmt.Sprintf("Votes approve=%d revise=%d reject=%d veto=%d.", counts["approve"], counts["revise"], counts["reject"], counts["veto"]))

	return strings.Join(parts, " ")
}

func decodeEscalationReasons(raw json.RawMessage) []string {
	var out []string
	_ = json.Unmarshal(raw, &out)
	return out
}

func cloneRecommendationCounts(counts map[string]int) map[string]int {
	out := make(map[string]int, len(counts))
	for key, value := range counts {
		out[key] = value
	}
	return out
}

func seatProviders(votes []MemberVote) map[string]string {
	out := make(map[string]string, len(votes))
	for _, vote := range votes {
		out[vote.CouncilRole] = vote.ModelProvider
	}
	return out
}

func majorityRecommendation(counts map[string]int) (string, bool) {
	order := []string{"approve", "reject", "revise"}
	for _, key := range order {
		if counts[key] >= 2 {
			return key, true
		}
	}
	return "", false
}
