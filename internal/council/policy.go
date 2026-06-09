package council

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/confidence"
)

type Route string

const (
	RouteReviewerFinalize Route = "reviewer_finalize"
	RouteCouncilLite      Route = "council_lite"
	RouteCouncil          Route = "council"
)

type EscalationReason string

const (
	EscalationReasonDisagreement  EscalationReason = "disagreement"
	EscalationReasonHighRisk      EscalationReason = "high_risk"
	EscalationReasonHighCost      EscalationReason = "high_cost"
	EscalationReasonLowConfidence EscalationReason = "low_confidence"
)

type LitePolicy struct {
	MinConfidenceBeforeEscalate  float64
	MaxRiskScoreBeforeEscalate   float64
	MaxBudgetCentsBeforeEscalate int64
}

type ProposalEvidence struct {
	ProposalID           string
	ProposalTitle        string
	ProposalConfidence   float64
	EstimatedBudgetCents *int64
	RiskScore            *float64
	RiskFlags            []string
	ReviewerDecisions    []ReviewerDecision
}

type ReviewerDecision struct {
	ReviewerRole    string
	PrimaryAxis     string
	Recommendation  string
	AxisScore       float64
	Confidence      float64
	NeedsHumanCheck bool
	Concerns        []string
}

type DecisionEvidence struct {
	ReviewerCount        int            `json:"reviewer_count"`
	RecommendationCounts map[string]int `json:"recommendation_counts"`
	NeedsHumanChecks     int            `json:"needs_human_checks"`
	EvaluatedConfidence  float64        `json:"evaluated_confidence"`
	RiskScore            float64        `json:"risk_score"`
	EstimatedBudgetCents int64          `json:"estimated_budget_cents"`
}

type Decision struct {
	Route    Route              `json:"route"`
	Escalate bool               `json:"escalate"`
	Reasons  []EscalationReason `json:"reasons"`
	Summary  string             `json:"summary"`
	Evidence DecisionEvidence   `json:"evidence"`
}

func DefaultLitePolicy() LitePolicy {
	return LitePolicy{
		MinConfidenceBeforeEscalate:  0.6,
		MaxRiskScoreBeforeEscalate:   70,
		MaxBudgetCentsBeforeEscalate: 5000,
	}
}

func (p LitePolicy) Evaluate(evidence ProposalEvidence) Decision {
	p = p.withDefaults()

	decision := Decision{
		Route: RouteReviewerFinalize,
		Evidence: DecisionEvidence{
			ReviewerCount:        len(evidence.ReviewerDecisions),
			RecommendationCounts: map[string]int{},
			EvaluatedConfidence:  confidence.Normalize(evidence.ProposalConfidence),
			RiskScore:            -1,
			EstimatedBudgetCents: -1,
		},
	}

	reasonsSet := map[EscalationReason]struct{}{}
	if decision.Evidence.RecommendationCounts == nil {
		decision.Evidence.RecommendationCounts = map[string]int{}
	}

	uniqueRecommendations := map[string]struct{}{}
	reviewerConfidence := make([]float64, 0, len(evidence.ReviewerDecisions))
	for _, review := range evidence.ReviewerDecisions {
		recommendation := normalizedRecommendation(review.Recommendation)
		if recommendation != "" {
			decision.Evidence.RecommendationCounts[recommendation]++
			uniqueRecommendations[recommendation] = struct{}{}
		}
		if review.NeedsHumanCheck {
			decision.Evidence.NeedsHumanChecks++
		}
		if normalized := confidence.Normalize(review.Confidence); normalized > 0 {
			reviewerConfidence = append(reviewerConfidence, normalized)
		}
	}

	if len(uniqueRecommendations) > 1 || decision.Evidence.NeedsHumanChecks > 0 {
		reasonsSet[EscalationReasonDisagreement] = struct{}{}
	}

	if evidence.RiskScore != nil {
		decision.Evidence.RiskScore = *evidence.RiskScore
		if *evidence.RiskScore >= p.MaxRiskScoreBeforeEscalate {
			reasonsSet[EscalationReasonHighRisk] = struct{}{}
		}
	}
	if hasCriticalRiskFlag(evidence.RiskFlags) {
		reasonsSet[EscalationReasonHighRisk] = struct{}{}
	}

	if evidence.EstimatedBudgetCents != nil {
		decision.Evidence.EstimatedBudgetCents = *evidence.EstimatedBudgetCents
		if *evidence.EstimatedBudgetCents > p.MaxBudgetCentsBeforeEscalate {
			reasonsSet[EscalationReasonHighCost] = struct{}{}
		}
	}

	if decision.Evidence.EvaluatedConfidence <= 0 {
		decision.Evidence.EvaluatedConfidence = average(reviewerConfidence)
	}
	if decision.Evidence.EvaluatedConfidence > 0 && decision.Evidence.EvaluatedConfidence < p.MinConfidenceBeforeEscalate {
		reasonsSet[EscalationReasonLowConfidence] = struct{}{}
	}

	decision.Reasons = orderedReasons(reasonsSet)
	decision.Escalate = len(decision.Reasons) > 0
	if decision.Escalate {
		decision.Route = RouteCouncil
	}
	decision.Summary = decisionSummary(decision, evidence)
	return decision
}

func (p LitePolicy) withDefaults() LitePolicy {
	defaults := DefaultLitePolicy()
	if p.MinConfidenceBeforeEscalate <= 0 {
		p.MinConfidenceBeforeEscalate = defaults.MinConfidenceBeforeEscalate
	} else {
		p.MinConfidenceBeforeEscalate = confidence.Normalize(p.MinConfidenceBeforeEscalate)
	}
	if p.MaxRiskScoreBeforeEscalate <= 0 {
		p.MaxRiskScoreBeforeEscalate = defaults.MaxRiskScoreBeforeEscalate
	}
	if p.MaxBudgetCentsBeforeEscalate <= 0 {
		p.MaxBudgetCentsBeforeEscalate = defaults.MaxBudgetCentsBeforeEscalate
	}
	return p
}

func decisionSummary(decision Decision, evidence ProposalEvidence) string {
	title := strings.TrimSpace(evidence.ProposalTitle)
	if title == "" {
		title = strings.TrimSpace(evidence.ProposalID)
	}
	if title == "" {
		title = "proposal"
	}
	if !decision.Escalate {
		return fmt.Sprintf("Council-lite not required for %q.", title)
	}
	return fmt.Sprintf("Escalate %q to council due to: %s.", title, joinReasonLabels(decision.Reasons))
}

func RecommendedResolution(decisions []ReviewerDecision) string {
	counts := map[string]int{
		"approve": 0,
		"revise":  0,
		"reject":  0,
		"veto":    0,
	}

	for _, decision := range decisions {
		key := normalizedRecommendation(decision.Recommendation)
		if key == "" {
			continue
		}
		counts[key]++
	}

	if counts["veto"] > 0 {
		return "reject"
	}

	best := "revise"
	bestCount := counts[best]
	order := []string{"approve", "reject", "revise"}
	for _, key := range order {
		if counts[key] > bestCount {
			best = key
			bestCount = counts[key]
		}
	}

	leaders := 0
	for _, key := range order {
		if counts[key] == bestCount && bestCount > 0 {
			leaders++
		}
	}
	if leaders > 1 {
		return "revise"
	}

	return best
}

func joinReasonLabels(reasons []EscalationReason) string {
	labels := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		labels = append(labels, string(reason))
	}
	sort.Strings(labels)
	return strings.Join(labels, ", ")
}

func orderedReasons(reasonsSet map[EscalationReason]struct{}) []EscalationReason {
	out := make([]EscalationReason, 0, len(reasonsSet))
	order := []EscalationReason{
		EscalationReasonDisagreement,
		EscalationReasonHighRisk,
		EscalationReasonHighCost,
		EscalationReasonLowConfidence,
	}
	for _, reason := range order {
		if _, ok := reasonsSet[reason]; ok {
			out = append(out, reason)
		}
	}
	return out
}

func normalizedRecommendation(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "approve":
		return "approve"
	case "revise":
		return "revise"
	case "reject":
		return "reject"
	case "veto":
		return "veto"
	default:
		return ""
	}
}

func average(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

func hasCriticalRiskFlag(flags []string) bool {
	for _, flag := range flags {
		value := strings.ToLower(strings.TrimSpace(flag))
		if value == "" {
			continue
		}
		if strings.Contains(value, "safety") ||
			strings.Contains(value, "security") ||
			strings.Contains(value, "legal") ||
			strings.Contains(value, "compliance") ||
			strings.Contains(value, "privacy") ||
			strings.Contains(value, "data leak") {
			return true
		}
	}
	return false
}
