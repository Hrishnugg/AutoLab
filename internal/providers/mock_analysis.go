package providers

import (
	"context"
	"fmt"
	"math"
	"strings"
)

type MockAnalysisProvider struct {
	name string
}

type analysisProfile struct {
	Key      string
	Label    string
	Keywords []string
}

var mockAnalysisProfiles = []analysisProfile{
	{Key: "agents", Label: "Agents Scout", Keywords: []string{"agent", "agents", "autonomous", "reasoning", "tool use", "workflow"}},
	{Key: "foundation_models", Label: "Foundation Models Scout", Keywords: []string{"language model", "llm", "transformer", "alignment", "fine-tuning", "lora"}},
	{Key: "multimodal_accessibility", Label: "Multimodal Scout", Keywords: []string{"vision", "video", "audio", "multimodal", "virtual reality", "accessibility", "blind", "low vision"}},
	{Key: "ml_systems", Label: "ML Systems Scout", Keywords: []string{"inference", "latency", "throughput", "system", "optimization", "serving", "memory"}},
	{Key: "general_ml", Label: "General ML Scout", Keywords: nil},
}

func NewMockAnalysisProvider() *MockAnalysisProvider {
	return NewNamedMockAnalysisProvider("mock")
}

func NewNamedMockAnalysisProvider(name string) *MockAnalysisProvider {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "mock"
	}
	return &MockAnalysisProvider{name: name}
}

func (p *MockAnalysisProvider) Name() string {
	return p.name
}

func (p *MockAnalysisProvider) AnalyzeResearchItem(_ context.Context, req ScoutAnalysisRequest) (ScoutAssessment, error) {
	text := normalizedAnalysisText(req.Title, req.Summary, strings.Join(req.Tags, " "), req.FullTextSnippet)
	profile, matches := matchAnalysisProfile(text)
	if strings.TrimSpace(req.ScoutKey) != "" {
		profile.Key = strings.TrimSpace(req.ScoutKey)
	}
	if strings.TrimSpace(req.ScoutLabel) != "" {
		profile.Label = strings.TrimSpace(req.ScoutLabel)
	}

	relevance := 54.0 + float64(matches*12)
	if req.Domain == "ai_ml" {
		relevance += 9
	}
	if req.Source == "arxiv" {
		relevance += 4
	}
	relevance = boundedRound(relevance, 98)

	novelty := 58.0
	if strings.Contains(text, "first") || strings.Contains(text, "novel") || strings.Contains(text, "new") {
		novelty += 10
	}
	if strings.Contains(text, "code") || strings.Contains(text, "github") || strings.Contains(text, "open source") {
		novelty += 6
	}
	novelty = boundedRound(novelty, 95)

	urgency := 60.0
	if !req.HasPDFArtifact {
		urgency += 8
	}
	if strings.Contains(text, "benchmark") || strings.Contains(text, "evaluation") || strings.Contains(text, "leaderboard") {
		urgency += 6
	}
	urgency = boundedRound(urgency, 95)

	bridging := 54.0
	if strings.Contains(text, "cross-domain") || strings.Contains(text, "interdisciplinary") || strings.Contains(text, "multimodal") {
		bridging += 16
	}
	if profile.Key == "multimodal_accessibility" {
		bridging += 10
	}
	bridging = boundedRound(bridging, 95)

	tractability := 56.0
	if req.HasPDFArtifact {
		tractability += 8
	}
	if req.HasFullText {
		tractability += 10
	}
	if strings.Contains(text, "benchmark") || strings.Contains(text, "dataset") || strings.Contains(text, "code") {
		tractability += 8
	}
	tractability = boundedRound(tractability, 95)

	impact := 60.0
	if strings.Contains(text, "foundation") || strings.Contains(text, "language model") || strings.Contains(text, "agent") {
		impact += 12
	}
	if strings.Contains(text, "accessibility") || strings.Contains(text, "real-world") {
		impact += 8
	}
	impact = boundedRound(impact, 96)

	community := 55.0
	if req.Source == "arxiv" {
		community += 8
	}
	if strings.Contains(text, "github") || strings.Contains(text, "code") {
		community += 8
	}
	community = boundedRound(community, 93)

	strategicFit := boundedRound(relevance, 98)
	confidence := boundedRound(64+float64(matches*5), 95)
	if req.HasPDFArtifact || req.HasFullText {
		confidence = boundedRound(confidence+4, 98)
	}
	finalScore := round2(novelty*0.22 + bridging*0.12 + tractability*0.16 + impact*0.22 + community*0.10 + strategicFit*0.18)

	recommendation := "watch"
	switch {
	case finalScore >= 78 && (req.HasPDFArtifact || req.HasFullText):
		recommendation = "propose"
	case finalScore >= 72 && !req.HasPDFArtifact:
		recommendation = "hydrate"
	case finalScore < 60:
		recommendation = "archive"
	}

	rationale := fmt.Sprintf(
		"%s reviewed %q with %d strong topical matches. Final score %.2f with relevance %.2f and tractability %.2f, so the recommendation is %s.",
		profile.Label,
		req.Title,
		matches,
		finalScore,
		relevance,
		tractability,
		recommendation,
	)

	return ScoutAssessment{
		ScoutKey:          profile.Key,
		ScoutLabel:        profile.Label,
		Recommendation:    recommendation,
		Rationale:         rationale,
		RelevanceScore:    relevance,
		NoveltyScore:      novelty,
		UrgencyScore:      urgency,
		BridgingScore:     bridging,
		TractabilityScore: tractability,
		ImpactScore:       impact,
		CommunityScore:    community,
		StrategicFitScore: strategicFit,
		FinalScore:        finalScore,
		Confidence:        confidence,
		Signals: map[string]any{
			"matched_profile":  profile.Key,
			"topic_shard":      req.TopicShard,
			"discovery_query":  req.DiscoveryQuery,
			"keyword_matches":  matches,
			"has_pdf_artifact": req.HasPDFArtifact,
			"has_full_text":    req.HasFullText,
			"full_text_chars":  len(req.FullTextSnippet),
			"canonical_url":    req.CanonicalURL,
			"attached_pdf_uri": attachmentURI(req.PDF),
		},
		Explanation: map[string]any{
			"provider":       p.Name(),
			"recommendation": recommendation,
			"rationale":      rationale,
		},
		Call: &AnalysisCall{
			ModelProvider:    p.Name(),
			ModelName:        "mock-analysis-v1",
			InputTokens:      0,
			OutputTokens:     0,
			LatencyMs:        0,
			RequestPayload:   map[string]any{"title": req.Title, "source": req.Source},
			ResponsePayload:  map[string]any{"recommendation": recommendation, "final_score": finalScore},
			StructuredOutput: map[string]any{"recommendation": recommendation, "scout_key": profile.Key, "final_score": finalScore},
			Status:           "succeeded",
		},
	}, nil
}

func (p *MockAnalysisProvider) DraftProposal(_ context.Context, req ProposalDraftRequest) (ProposalDraft, error) {
	computeTier := "medium"
	expectedRuntime := "4-12h"
	if req.HasFullText {
		computeTier = "small"
		expectedRuntime = "2-8h"
	}
	if strings.Contains(strings.ToLower(req.Title+" "+req.Summary), "foundation") || strings.Contains(strings.ToLower(req.Title+" "+req.Summary), "pretrain") {
		computeTier = "large"
		expectedRuntime = "12-24h"
	}

	riskList := []string{
		"paper may omit important implementation details",
		"reported benchmark or dataset may not be directly available",
	}
	if !req.HasPDFArtifact {
		riskList = append(riskList, "paper has not been hydrated to a raw PDF artifact yet")
	}

	inputs := []string{req.CanonicalURL}
	if req.PDF != nil && req.PDF.URI != "" {
		inputs = append(inputs, req.PDF.URI)
	}
	if req.HasFullText {
		inputs = append(inputs, "stored_full_text_snippet")
	}

	return ProposalDraft{
		ThreadTitle:     fmt.Sprintf("Thread: %s", strings.TrimSpace(req.Title)),
		ThreadGoal:      fmt.Sprintf("Validate, reproduce, and extend the core claims of %q.", strings.TrimSpace(req.Title)),
		ProposalTitle:   truncateWithEllipsis(fmt.Sprintf("Reproduce and extend: %s", strings.TrimSpace(req.Title)), 96),
		ProposalSummary: fmt.Sprintf("Investigate %q as a proposal-worthy thread. %s marked this item for proposal with taste score %.2f. The goal is to recover the primary claim, identify hidden implementation constraints, and design one credible in-house extension.", req.Title, req.ScoutLabel, req.TasteScore),
		Hypothesis:      draftHypothesis(req.Title, req.HasFullText),
		ExecutionPhases: []ProposalPhase{
			{Name: "paper_analysis", Goal: "Extract the experimental setup, datasets, metrics, and implementation details from the paper.", Needs: []string{"source_pdf", "full_text", "structured_notes"}},
			{Name: "reproduction", Goal: "Rebuild the main result on the closest tractable benchmark or reported configuration.", Needs: []string{"code_or_reimplementation", "baseline_metrics"}},
			{Name: "extension", Goal: "Probe one extension that tests generalization, robustness, or cost-quality tradeoffs.", Needs: []string{"reproducible_baseline", "evaluation_harness"}},
		},
		Inputs: inputs,
		Baselines: []BaselineRef{
			{Name: "paper_reported_baseline", Source: "seed_paper"},
			{Name: "simple_reimplementation", Source: "autolab_engineer"},
		},
		EvaluationAxes:  []string{"faithfulness", "performance", "cost", "reproducibility"},
		Deliverables:    []string{"reproduction_report", "metric_table", "artifact_bundle"},
		SuccessCriteria: []string{"match or explain the core reported result", "identify the main implementation sensitivities", "document one credible extension experiment"},
		ComputeTier:     computeTier,
		ExpectedRuntime: expectedRuntime,
		GPUClass:        recommendedGPUClassFromText(req.Title + "\n" + req.Summary),
		Risks:           riskList,
		Call: &AnalysisCall{
			ModelProvider:    p.Name(),
			ModelName:        "mock-analysis-v1",
			RequestPayload:   map[string]any{"title": req.Title, "scout_key": req.ScoutKey},
			ResponsePayload:  map[string]any{"proposal_title": truncateWithEllipsis(fmt.Sprintf("Reproduce and extend: %s", strings.TrimSpace(req.Title)), 96)},
			StructuredOutput: map[string]any{"proposal_title": truncateWithEllipsis(fmt.Sprintf("Reproduce and extend: %s", strings.TrimSpace(req.Title)), 96), "compute_tier": computeTier},
			Status:           "succeeded",
		},
	}, nil
}

func (p *MockAnalysisProvider) ReviewProposal(_ context.Context, req ProposalReviewRequest) (ProposalReviewResult, error) {
	text := normalizedAnalysisText(req.ProposalTitle, req.ProposalSummary, req.Hypothesis, req.SourceTitle, req.FullTextSnippet)
	score := 55.0

	switch req.PrimaryAxis {
	case "feasibility":
		score += req.TasteScore * 0.20
		if req.HasPDFArtifact {
			score += 10
		}
		if req.HasFullText {
			score += 12
		}
		if strings.Contains(text, "benchmark") || strings.Contains(text, "reproduce") {
			score += 4
		}
	case "novelty":
		score += req.TasteScore * 0.30
		if strings.Contains(text, "extend") || strings.Contains(text, "generalization") || strings.Contains(text, "robust") {
			score += 8
		}
		if strings.Contains(text, "multimodal") || strings.Contains(text, "agent") {
			score += 4
		}
	case "strategic_fit":
		score += req.TasteScore * 0.25
		score += req.TasteConfidence * 0.10
		if req.Domain == "ai_ml" {
			score += 5
		}
		if req.ScoutKey == "agents" || req.ScoutKey == "foundation_models" {
			score += 5
		}
	default:
		score += req.TasteScore * 0.20
	}
	if isCouncilDeliberationStage(req.DeliberationStage) {
		score += 4
		escalationText := strings.ToLower(strings.Join(req.EscalationReasons, " "))
		if strings.Contains(escalationText, "high_risk") {
			score -= 12
		}
		if strings.Contains(escalationText, "high_cost") {
			score -= 8
		}
	}

	axisScore := round2(math.Min(96, score))
	recommendation := reviewRecommendation(axisScore)
	summary := fmt.Sprintf(
		"%s reviewed %q on the %s axis. Score %.2f with recommendation %s. Source taste score %.2f and full text available: %t.",
		req.ReviewerRole,
		req.ProposalTitle,
		req.PrimaryAxis,
		axisScore,
		recommendation,
		req.TasteScore,
		req.HasFullText,
	)
	if isCouncilDeliberationStage(req.DeliberationStage) {
		summary = fmt.Sprintf(
			"%s cast a council vote on %q. Score %.2f with recommendation %s. Escalation reasons: %s.",
			req.ReviewerRole,
			req.ProposalTitle,
			axisScore,
			recommendation,
			strings.Join(req.EscalationReasons, ", "),
		)
	}

	return ProposalReviewResult{
		Recommendation: recommendation,
		AxisScore:      axisScore,
		Summary:        summary,
		Checks: []string{
			"reviewed proposal summary and hypothesis",
			"looked at Scout/Taste context from the source research item",
			"used document availability as a tractability signal",
		},
		DisagreementFlags: map[string]any{
			"needs_human_check": recommendation != "approve",
			"axis":              req.PrimaryAxis,
		},
		Scores: map[string]any{
			"axis_score":       axisScore,
			"taste_score":      req.TasteScore,
			"taste_confidence": req.TasteConfidence,
			"has_pdf_artifact": req.HasPDFArtifact,
			"has_full_text":    req.HasFullText,
			"proposal_status":  req.Status,
		},
		Reasoning: map[string]any{
			"summary":  summary,
			"provider": p.Name(),
		},
		Call: &AnalysisCall{
			ModelProvider:    p.Name(),
			ModelName:        "mock-analysis-v1",
			RequestPayload:   map[string]any{"proposal_title": req.ProposalTitle, "primary_axis": req.PrimaryAxis},
			ResponsePayload:  map[string]any{"recommendation": recommendation, "axis_score": axisScore},
			StructuredOutput: map[string]any{"recommendation": recommendation, "axis_score": axisScore},
			Status:           "succeeded",
		},
	}, nil
}

func (p *MockAnalysisProvider) ComposeManifest(_ context.Context, req ManifestComposeRequest) (ManifestComposition, error) {
	summary := fmt.Sprintf("%s manifest summarizing %d linked records.", strings.Title(strings.TrimSpace(req.Scope)), len(req.DeterministicBundle.SourceRefs))
	keyFacts := []string{
		fmt.Sprintf("Scope: %s", req.Scope),
		fmt.Sprintf("Linked entities: %d", len(req.DeterministicBundle.LinkedEntities)),
		fmt.Sprintf("Source refs: %d", len(req.DeterministicBundle.SourceRefs)),
	}
	if proposalID := strings.TrimSpace(req.ScopeRef["proposal_id"]); proposalID != "" {
		keyFacts = append(keyFacts, "Proposal ID: "+proposalID)
	}
	if threadID := strings.TrimSpace(req.ScopeRef["thread_id"]); threadID != "" {
		keyFacts = append(keyFacts, "Thread ID: "+threadID)
	}

	return ManifestComposition{
		Summary:         summary,
		KeyFacts:        keyFacts,
		Risks:           []string{"Mock manifest synthesis does not add provider-grade interpretation."},
		OpenQuestions:   []string{"Which linked entities should be promoted into the next agent step?"},
		RecentLearnings: []string{"Deterministic manifest bundle was assembled successfully."},
		NextActions:     []string{"Refresh this manifest after the next related workflow event."},
		Call: &AnalysisCall{
			ModelProvider:    p.Name(),
			ModelName:        "mock-analysis-v1",
			RequestPayload:   map[string]any{"scope": req.Scope, "scope_ref": req.ScopeRef},
			ResponsePayload:  map[string]any{"summary": summary},
			StructuredOutput: map[string]any{"summary": summary, "key_facts": keyFacts},
			Status:           "succeeded",
		},
	}, nil
}

func (p *MockAnalysisProvider) ReviewStrategicCouncil(_ context.Context, req StrategicCouncilRequest) (StrategicCouncilResult, error) {
	threadText := normalizedAnalysisText(string(req.ThreadSnapshotJSON), string(req.PortfolioSnapshotJSON), string(req.RecentSignalsJSON), req.WorkingContext)
	novelty := boundedRound(55+keywordScore(threadText, []string{"novel", "moonshot", "frontier", "breakthrough", "new"}), 95)
	pragmatism := boundedRound(58+keywordScore(threadText, []string{"reproduce", "baseline", "feasible", "runtime", "budget"}), 95)
	bridge := boundedRound(54+keywordScore(threadText, []string{"bridge", "transfer", "cross", "multimodal", "tool"}), 95)
	skepticism := boundedRound(56+keywordScore(threadText, []string{"risk", "failure", "uncertain", "weakness", "cost"}), 95)
	strategy := boundedRound(60+keywordScore(threadText, []string{"portfolio", "thesis", "roadmap", "strategic", "allocation"}), 96)

	axisScores := map[string]float64{
		"novelty":          novelty,
		"pragmatism":       pragmatism,
		"bridge_potential": bridge,
		"skepticism":       skepticism,
		"strategy":         strategy,
	}
	confidence := boundedRound(68+keywordScore(threadText, []string{"report", "experiment", "result", "manifest"}), 95)
	recommendation := "maintain"
	actions := StrategicActions{
		PortfolioTier:          "core",
		QueuePriority:          65,
		DispatchPolicy:         "eligible",
		TargetBudgetCents:      1200,
		MaxParallelExperiments: 1,
	}

	switch req.PrimaryAxis {
	case "novelty":
		if novelty >= 75 && strategy >= 70 {
			recommendation = "accelerate"
			actions.PortfolioTier = "moonshot"
			actions.QueuePriority = 88
			actions.TargetBudgetCents = 2200
		}
	case "skepticism":
		if skepticism >= 78 {
			recommendation = "hold"
			actions.DispatchPolicy = "hold"
			actions.QueuePriority = 30
		}
	default:
		if strategy >= 78 && pragmatism >= 65 {
			recommendation = "accelerate"
			actions.QueuePriority = 82
			actions.TargetBudgetCents = 1800
		} else if skepticism >= 76 && pragmatism < 60 {
			recommendation = "deprioritize"
			actions.PortfolioTier = "micro"
			actions.QueuePriority = 35
			actions.TargetBudgetCents = 500
		}
	}

	summary := fmt.Sprintf("%s reviewed %s scope %q and recommends %s with queue priority %d.", req.SeatRole, defaultPromptString(req.ScopeKind, "thread"), req.ScopeRef, recommendation, actions.QueuePriority)
	return StrategicCouncilResult{
		Recommendation:    recommendation,
		Confidence:        confidence,
		HardVeto:          recommendation == "hold" && req.PrimaryAxis == "skepticism" && skepticism >= 85,
		Summary:           summary,
		AxisScores:        axisScores,
		CrossAxisTensions: []string{"mock strategic reasoning is heuristic only"},
		ProposedActions:   actions,
		Reasoning: map[string]any{
			"summary":           summary,
			"thesis":            "Heuristic strategic vote based on thread text signals.",
			"main_tradeoffs":    []string{"novelty vs delivery confidence", "risk vs queue priority"},
			"action_rationale":  "Mock provider maps higher novelty/strategy to acceleration and higher skepticism to hold/deprioritize.",
			"blocking_concerns": []string{},
		},
		Call: &AnalysisCall{
			ModelProvider:    p.Name(),
			ModelName:        "mock-analysis-v1",
			RequestPayload:   map[string]any{"seat_role": req.SeatRole, "primary_axis": req.PrimaryAxis},
			ResponsePayload:  map[string]any{"recommendation": recommendation, "queue_priority": actions.QueuePriority},
			StructuredOutput: map[string]any{"recommendation": recommendation, "axis_scores": axisScores},
			Status:           "succeeded",
		},
	}, nil
}

func isCouncilDeliberationStage(stage string) bool {
	stage = strings.ToLower(strings.TrimSpace(stage))
	return stage == "council" || strings.HasPrefix(stage, "council_round_")
}

func normalizedAnalysisText(parts ...string) string {
	return strings.ToLower(strings.Join(parts, "\n"))
}

func matchAnalysisProfile(text string) (analysisProfile, int) {
	best := mockAnalysisProfiles[len(mockAnalysisProfiles)-1]
	bestMatches := -1
	for _, profile := range mockAnalysisProfiles {
		matches := 0
		for _, keyword := range profile.Keywords {
			if strings.Contains(text, strings.ToLower(keyword)) {
				matches++
			}
		}
		if matches > bestMatches {
			best = profile
			bestMatches = matches
		}
	}
	if bestMatches < 0 {
		bestMatches = 0
	}
	return best, bestMatches
}

func attachmentURI(attachment *DocumentAttachment) string {
	if attachment == nil {
		return ""
	}
	return attachment.URI
}

func draftHypothesis(title string, hasFullText bool) string {
	if hasFullText {
		return fmt.Sprintf("If we reproduce the primary claim of %q using the extracted full paper context, we should be able to recover the headline result or isolate the exact dependency that blocks reproduction.", title)
	}
	return fmt.Sprintf("If we hydrate and analyze %q deeply enough to reconstruct the missing implementation details, we should be able to reproduce or clearly falsify the headline claim.", title)
}

func recommendedGPUClassFromText(text string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "foundation") || strings.Contains(lower, "pretrain") || strings.Contains(lower, "7b") || strings.Contains(lower, "13b"):
		return "A100"
	case strings.Contains(lower, "multimodal") || strings.Contains(lower, "video") || strings.Contains(lower, "vision"):
		return "L40S"
	default:
		return "T4"
	}
}

func truncateWithEllipsis(value string, maxLen int) string {
	if len(value) <= maxLen {
		return value
	}
	if maxLen <= 3 {
		return value[:maxLen]
	}
	return strings.TrimSpace(value[:maxLen-3]) + "..."
}

func reviewRecommendation(score float64) string {
	switch {
	case score >= 78:
		return "approve"
	case score >= 65:
		return "revise"
	default:
		return "reject"
	}
}

func boundedRound(value, max float64) float64 {
	return round2(math.Min(max, value))
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func keywordScore(text string, keywords []string) float64 {
	score := 0.0
	for _, keyword := range keywords {
		if strings.Contains(text, keyword) {
			score += 6
		}
	}
	return score
}
