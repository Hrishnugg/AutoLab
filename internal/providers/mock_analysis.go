package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type MockAnalysisProvider struct {
	name                  string
	criticVerdictOverride string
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

func (p *MockAnalysisProvider) SetCriticVerdict(verdict string) {
	p.criticVerdictOverride = strings.TrimSpace(verdict)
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

func (p *MockAnalysisProvider) PlanDiscoveryAgenda(_ context.Context, req DiscoveryAgendaRequest) (DiscoveryAgendaResult, error) {
	candidates := buildMockDiscoveryAgendaCandidates(req)
	summary := fmt.Sprintf(
		"Hybrid discovery plan for %q adds %d bounded follow-up queries across enabled sources, emphasizing implementation, corroboration, release, and community coverage gaps.",
		defaultPromptString(req.DirectionKey, req.CandidateTitle),
		len(candidates),
	)

	result := normalizeDiscoveryAgendaResult(DiscoveryAgendaResult{
		Summary:    summary,
		Candidates: candidates,
	})
	result.Call = &AnalysisCall{
		ModelProvider:  p.Name(),
		ModelName:      "mock-analysis-v1",
		RequestPayload: map[string]any{"direction_key": req.DirectionKey, "enabled_sources": req.EnabledSources},
		ResponsePayload: map[string]any{
			"summary":         result.Summary,
			"candidate_count": len(result.Candidates),
		},
		StructuredOutput: map[string]any{
			"summary":    result.Summary,
			"candidates": result.Candidates,
		},
		Status: "succeeded",
	}
	return result, nil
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
		EvaluationAxes: []string{"faithfulness", "performance", "cost", "reproducibility"},
		Deliverables:   []string{"reproduction_report", "metric_table", "artifact_bundle"},
		SuccessCriteria: []string{
			"match or explain the core reported result",
			"identify the main implementation sensitivities",
			"document one credible extension experiment",
		},
		SuccessCriteriaSpec: []CriterionSpec{
			{
				Name:                  "core_result_match_or_explanation",
				NegativeResultIsValid: true,
				Notes:                 "Either recover the paper's headline result or produce a clear causal explanation for the gap.",
			},
			{
				Name:  "implementation_sensitivities_documented",
				Notes: "Record the main training, data, or infrastructure sensitivities that materially affect reproduction.",
			},
			{
				Name:  "credible_extension_experiment",
				Notes: "Produce at least one bounded extension that tests robustness, generalization, or cost-quality tradeoffs.",
			},
		},
		ComputeTier:     computeTier,
		ExpectedRuntime: expectedRuntime,
		GPUClass:        recommendedGPUClassFromText(req.Title + "\n" + req.Summary),
		Risks:           riskList,
		Call: &AnalysisCall{
			ModelProvider:   p.Name(),
			ModelName:       "mock-analysis-v1",
			RequestPayload:  map[string]any{"title": req.Title, "scout_key": req.ScoutKey},
			ResponsePayload: map[string]any{"proposal_title": truncateWithEllipsis(fmt.Sprintf("Reproduce and extend: %s", strings.TrimSpace(req.Title)), 96)},
			StructuredOutput: map[string]any{
				"proposal_title": truncateWithEllipsis(fmt.Sprintf("Reproduce and extend: %s", strings.TrimSpace(req.Title)), 96),
				"compute_tier":   computeTier,
				"success_criteria_spec": []CriterionSpec{
					{Name: "core_result_match_or_explanation"},
					{Name: "implementation_sensitivities_documented"},
					{Name: "credible_extension_experiment"},
				},
			},
			Status: "succeeded",
		},
	}, nil
}

func (p *MockAnalysisProvider) PlanThreadProgram(_ context.Context, req ThreadProgramRequest) (ThreadProgramPlan, error) {
	if shouldPreserveCurrentThreadProgram(req) {
		if current, ok := currentThreadProgramPlan(req); ok {
			current.Call = &AnalysisCall{
				ModelProvider: p.Name(),
				ModelName:     "mock-analysis-v1",
				RequestPayload: map[string]any{
					"thread_id":    req.Thread.Thread.ID,
					"trigger_kind": req.TriggerKind,
					"mode":         "preserve_current_program",
				},
				ResponsePayload: map[string]any{
					"summary":            current.Summary,
					"backlog_item_count": len(current.BacklogItems),
				},
				StructuredOutput: map[string]any{
					"summary":            current.Summary,
					"objectives":         current.Objectives,
					"milestones":         current.Milestones,
					"continue_criteria":  current.ContinueCriteria,
					"stop_criteria":      current.StopCriteria,
					"backlog_items":      current.BacklogItems,
					"proposal_revisions": current.ProposalRevisions,
				},
				Status: "succeeded",
			}
			return current, nil
		}
	}

	objectives := []ThreadProgramObjective{
		{
			Title:     "Stabilize the thread around one governing proposal",
			Rationale: "Keep proposal-level approval as the control point while allowing experiments and revisions to accumulate under one durable thread plan.",
		},
	}
	if req.Thread.LatestReport != nil {
		objectives = append(objectives, ThreadProgramObjective{
			Title:     "Convert the latest report into concrete next experiments",
			Rationale: "Use the freshest experimental evidence to decide whether the thread should branch into ablations, follow-ups, or stop conditions.",
		})
	} else {
		objectives = append(objectives, ThreadProgramObjective{
			Title:     "Reach a first publishable experimental result",
			Rationale: "The thread still needs a completed experiment/report cycle before deeper branching is justified.",
		})
	}

	milestones := []ThreadProgramMilestone{
		{
			Title:         "Proposal governance stays current",
			Status:        "active",
			SuccessSignal: "Every active revision request is converted into a successor draft or explicitly rejected.",
		},
		{
			Title:         "Primary experiment loop is executed",
			Status:        milestoneStatusForThread(req.Thread),
			SuccessSignal: "At least one approved proposal in the thread reaches a published report with actionable next steps.",
		},
	}

	backlog := make([]ThreadProgramBacklogDraft, 0)
	revisions := make([]ThreadProgramProposalRevision, 0)
	approvedCount := 0
	for _, proposal := range req.Proposals {
		switch proposal.Status {
		case "approved", "scheduled":
			approvedCount++
		case "revision_requested":
			backlog = append(backlog, ThreadProgramBacklogDraft{
				Kind:             "proposal",
				Title:            fmt.Sprintf("Revise proposal: %s", proposal.Title),
				Objective:        "Produce a successor proposal draft that responds directly to the recorded revision request.",
				Rationale:        defaultPromptString(proposal.RevisionReason, "Reviewer or council requested a targeted revision before more execution work proceeds."),
				Priority:         90,
				Status:           "ready",
				DependsOn:        []string{},
				SourceProposalID: proposal.ID,
			})
			revisions = append(revisions, ThreadProgramProposalRevision{
				SourceProposalID: proposal.ID,
				RevisionReason:   defaultPromptString(proposal.RevisionReason, "Address governance-requested revisions."),
				ProposalTitle:    truncateWithEllipsis(proposal.Title+" (Revision "+fmt.Sprintf("%d", proposal.RevisionNumber+1)+")", 96),
				ProposalSummary:  reviseProposalSummary(proposal),
				Hypothesis:       reviseHypothesis(proposal.Hypothesis),
				ExecutionPhases: []ProposalPhase{
					{Name: "gap_analysis", Goal: "Audit the failed or incomplete parts of the previous proposal and restate the minimum viable revision.", Needs: []string{"prior_reviews", "proposal_manifest"}},
					{Name: "targeted_revision", Goal: "Update the proposal so governance concerns are explicitly resolved.", Needs: []string{"new_execution_plan", "updated_success_criteria"}},
					{Name: "reapproval", Goal: "Return the revision to reviewer/council with a narrower, more defensible plan.", Needs: []string{"revision_summary", "risk_updates"}},
				},
				Inputs:          []string{"prior_proposal", "review_feedback", "thread_manifest"},
				Baselines:       []BaselineRef{{Name: "superseded_proposal", Source: "thread_history"}},
				EvaluationAxes:  []string{"feasibility", "faithfulness", "governance_readiness"},
				Deliverables:    []string{"revised_proposal", "delta_summary"},
				SuccessCriteria: []string{"explicitly addresses revision request", "retains a tractable first experiment", "clarifies evaluation and stopping conditions"},
				ComputeTier:     "small",
				ExpectedRuntime: "1-3h",
				GPUClass:        "cpu_or_equivalent",
				Risks: []string{
					"revision may still leave execution details underspecified",
					"scope may remain too broad without tighter milestones",
				},
			})
		}
	}

	if approvedCount > 0 {
		if req.Thread.LatestReport != nil {
			reportID := req.Thread.LatestReport.ID
			backlog = append(backlog, ThreadProgramBacklogDraft{
				Kind:           "follow_up",
				Title:          "Design the next experiment from the latest report",
				Objective:      "Turn the most recent report into one follow-up experiment with a clear outcome target.",
				Rationale:      "Published reports should produce a concrete next step so the thread does not stall after one experiment cycle.",
				Priority:       70,
				Status:         "ready",
				DependsOn:      []string{},
				SourceReportID: reportID,
			})
		} else if req.Thread.LatestExperiment != nil {
			sourceExperimentID := req.Thread.LatestExperiment.Experiment.ID
			kind := "ablation"
			status := "ready"
			rationale := "Approved work exists, so the next unit should deepen the current result rather than create a new top-level proposal."
			if strings.EqualFold(req.Thread.LatestExperiment.Experiment.Status, "failed") || strings.EqualFold(req.Thread.LatestExperiment.Experiment.Status, "timed_out") || strings.EqualFold(req.Thread.LatestExperiment.Experiment.Status, "cancelled") {
				kind = "rerun"
				rationale = "The most recent experiment terminated without a publishable result and should be rerun or narrowed before expanding scope."
			}
			backlog = append(backlog, ThreadProgramBacklogDraft{
				Kind:               kind,
				Title:              "Advance the current experiment line",
				Objective:          "Schedule one bounded next experiment that either validates sensitivity or repairs the previous run failure.",
				Rationale:          rationale,
				Priority:           68,
				Status:             status,
				DependsOn:          []string{},
				SourceExperimentID: sourceExperimentID,
			})
		}
	}

	if len(backlog) == 0 {
		title := req.Thread.Thread.Title
		if req.Thread.LatestProposal != nil && strings.TrimSpace(req.Thread.LatestProposal.Title) != "" {
			title = req.Thread.LatestProposal.Title
		}
		backlog = append(backlog, ThreadProgramBacklogDraft{
			Kind:      "proposal",
			Title:     fmt.Sprintf("Advance thread: %s", strings.TrimSpace(title)),
			Objective: "Create or refine the next proposal-sized unit of work for this thread.",
			Rationale: "The thread needs a ready work unit before execution can continue.",
			Priority:  60,
			Status:    "ready",
			DependsOn: []string{},
		})
	}

	summary := fmt.Sprintf(
		"Thread %q is being managed as a durable research program with %d tracked proposals, %d ready backlog items, and trigger %q.",
		req.Thread.Thread.Title,
		len(req.Proposals),
		len(backlog),
		defaultPromptString(req.TriggerKind, "manual"),
	)

	plan := normalizeThreadProgramPlan(ThreadProgramPlan{
		Summary:    summary,
		Objectives: objectives,
		Milestones: milestones,
		ContinueCriteria: []string{
			"keep the thread active while proposal governance is unblocked and each completed experiment/report cycle produces a concrete next step",
			"continue when the backlog still contains at least one ready or blocked item tied to a meaningful learning objective",
		},
		StopCriteria: []string{
			"stop when revision loops no longer produce a governable proposal",
			"stop when repeated experiment/report cycles fail to generate a differentiated next step",
		},
		BacklogItems:      backlog,
		ProposalRevisions: revisions,
		Call: &AnalysisCall{
			ModelProvider: p.Name(),
			ModelName:     "mock-analysis-v1",
			RequestPayload: map[string]any{
				"thread_id":      req.Thread.Thread.ID,
				"trigger_kind":   req.TriggerKind,
				"proposal_count": len(req.Proposals),
			},
			ResponsePayload: map[string]any{
				"summary":            summary,
				"backlog_item_count": len(backlog),
				"proposal_revisions": len(revisions),
				"milestone_count":    len(milestones),
			},
			StructuredOutput: map[string]any{
				"summary":    summary,
				"objectives": objectives,
				"milestones": milestones,
				"continue_criteria": []string{
					"keep the thread active while proposal governance is unblocked and each completed experiment/report cycle produces a concrete next step",
					"continue when the backlog still contains at least one ready or blocked item tied to a meaningful learning objective",
				},
				"stop_criteria": []string{
					"stop when revision loops no longer produce a governable proposal",
					"stop when repeated experiment/report cycles fail to generate a differentiated next step",
				},
				"backlog_items":      backlog,
				"proposal_revisions": revisions,
			},
			Status: "succeeded",
		},
	})
	return plan, nil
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

func (p *MockAnalysisProvider) ReviewCritique(_ context.Context, req CritiqueRequest) (CritiqueResult, error) {
	summary := "mock critic: looks fine"
	if strings.TrimSpace(req.ProposalTitle) != "" {
		summary = fmt.Sprintf("mock critic reviewed %q and found no blocking issues", strings.TrimSpace(req.ProposalTitle))
	}

	return CritiqueResult{
		Verdict:            p.criticDefaultVerdict(),
		Confidence:         0.8,
		Summary:            summary,
		FlaggedIssues:      []CritiqueIssue{},
		SuggestedNextSteps: []string{"proceed with the next scheduled step"},
		Call: &AnalysisCall{
			ModelProvider: "mock",
			ModelName:     "mock-critic",
			Status:        "succeeded",
			StructuredOutput: map[string]any{
				"verdict": p.criticDefaultVerdict(),
			},
		},
	}, nil
}

func (p *MockAnalysisProvider) criticDefaultVerdict() string {
	if strings.TrimSpace(p.criticVerdictOverride) != "" {
		return strings.TrimSpace(p.criticVerdictOverride)
	}
	return "launch_full"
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

func buildMockDiscoveryAgendaCandidates(req DiscoveryAgendaRequest) []DiscoveryAgendaCandidate {
	enabled := make(map[string]struct{}, len(req.EnabledSources))
	for _, source := range req.EnabledSources {
		source = strings.ToLower(strings.TrimSpace(source))
		if source != "" {
			enabled[source] = struct{}{}
		}
	}
	if len(enabled) == 0 {
		enabled["websearch"] = struct{}{}
	}

	seen := make(map[string]struct{}, len(req.BaselineCandidates))
	for _, candidate := range req.BaselineCandidates {
		seen[discoveryAgendaQueryKey(candidate.Source, candidate.Query)] = struct{}{}
	}

	topic := mockDiscoveryAgendaTopic(req)
	sources := []string{"releasefeeds", "github", "huggingface", "paperswithcode", "openalex", "semanticscholar", "websearch", "socialnews"}
	candidates := make([]DiscoveryAgendaCandidate, 0, 4)
	for _, source := range sources {
		if len(candidates) >= 4 {
			break
		}
		if _, ok := enabled[source]; !ok {
			continue
		}
		candidate, ok := mockDiscoveryAgendaCandidateForSource(source, topic, req)
		if !ok {
			continue
		}
		key := discoveryAgendaQueryKey(candidate.Source, candidate.Query)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		candidates = append(candidates, candidate)
	}

	if len(candidates) == 0 {
		candidates = append(candidates, DiscoveryAgendaCandidate{
			Source:        "websearch",
			Query:         fmt.Sprintf("%s benchmark implementation release", topic),
			NoveltyClass:  "coverage_gap",
			Rationale:     "Use a broad web search fallback when no source-specific candidates survive dedupe.",
			Confidence:    68,
			SignalFamily:  "core",
			PreferredMode: "auto",
			MaxResults:    intPointer(5),
		})
	}

	return candidates
}

func mockDiscoveryAgendaCandidateForSource(source, topic string, req DiscoveryAgendaRequest) (DiscoveryAgendaCandidate, bool) {
	text := normalizedAnalysisText(req.Summary, req.CandidateTitle, req.CandidateSummary, req.TopicShard)
	benchmarkHeavy := strings.Contains(text, "benchmark") || strings.Contains(text, "leaderboard") || strings.Contains(text, "eval")

	switch source {
	case "releasefeeds":
		return DiscoveryAgendaCandidate{
			Source:        source,
			Query:         fmt.Sprintf("%s release benchmark notes", topic),
			NoveltyClass:  "release_monitor",
			Rationale:     "Check official publisher feeds for release notes, benchmark reports, or linked artifacts tied to this direction.",
			Confidence:    81,
			SignalFamily:  "release_feed",
			PreferredMode: "auto",
			MaxResults:    intPointer(4),
		}, true
	case "github":
		query := fmt.Sprintf("%s implementation benchmark", topic)
		if strings.EqualFold(strings.TrimSpace(req.CandidateKind), "repo") {
			query = fmt.Sprintf("%s issues evaluation", topic)
		}
		return DiscoveryAgendaCandidate{
			Source:        source,
			Query:         query,
			NoveltyClass:  "implementation_followup",
			Rationale:     "Add a repo-centric pass to find live implementations, issue discussions, and evaluation harnesses.",
			Confidence:    86,
			SignalFamily:  "core",
			PreferredMode: "auto",
			MaxResults:    intPointer(8),
		}, true
	case "huggingface":
		return DiscoveryAgendaCandidate{
			Source:        source,
			Query:         fmt.Sprintf("%s model card evaluation", topic),
			NoveltyClass:  "implementation_followup",
			Rationale:     "Model and dataset cards can surface checkpoints, eval tables, and linked repos that the paper trail misses.",
			Confidence:    80,
			SignalFamily:  "core",
			PreferredMode: "auto",
			MaxResults:    intPointer(6),
		}, true
	case "paperswithcode":
		query := fmt.Sprintf("%s leaderboard task", topic)
		if !benchmarkHeavy {
			query = fmt.Sprintf("%s benchmark tasks", topic)
		}
		return DiscoveryAgendaCandidate{
			Source:        source,
			Query:         query,
			NoveltyClass:  "benchmark_check",
			Rationale:     "Benchmark-adjacent feeds help confirm whether this direction is surfacing on tasks, leaderboards, or trending evaluation pages.",
			Confidence:    78,
			SignalFamily:  "core",
			PreferredMode: "auto",
			MaxResults:    intPointer(5),
		}, true
	case "openalex":
		return DiscoveryAgendaCandidate{
			Source:        source,
			Query:         fmt.Sprintf("%s benchmark reproduction", topic),
			NoveltyClass:  "corroboration_followup",
			Rationale:     "Academic discovery should test whether adjacent papers or citations corroborate the claimed direction.",
			Confidence:    76,
			SignalFamily:  "core",
			PreferredMode: "auto",
			MaxResults:    intPointer(6),
		}, true
	case "semanticscholar":
		return DiscoveryAgendaCandidate{
			Source:        source,
			Query:         fmt.Sprintf("%s related work replication", topic),
			NoveltyClass:  "corroboration_followup",
			Rationale:     "A second paper surface broadens corroboration beyond the initial academic source and may expose replication threads.",
			Confidence:    74,
			SignalFamily:  "core",
			PreferredMode: "auto",
			MaxResults:    intPointer(6),
		}, true
	case "websearch":
		return DiscoveryAgendaCandidate{
			Source:        source,
			Query:         fmt.Sprintf("%s release implementation benchmark", topic),
			NoveltyClass:  "coverage_gap",
			Rationale:     "A broad web search closes coverage gaps across papers, repos, releases, and benchmark discussions.",
			Confidence:    72,
			SignalFamily:  "core",
			PreferredMode: "auto",
			MaxResults:    intPointer(5),
		}, true
	case "socialnews":
		return DiscoveryAgendaCandidate{
			Source:        source,
			Query:         fmt.Sprintf("%s discussion launch benchmark", topic),
			NoveltyClass:  "community_signal",
			Rationale:     "Community discussion is useful as an early signal, but it should stay shadow-only until the planner policy promotes it.",
			Confidence:    64,
			SignalFamily:  "social_news",
			PreferredMode: "shadow",
			MaxResults:    intPointer(5),
		}, true
	default:
		return DiscoveryAgendaCandidate{}, false
	}
}

func mockDiscoveryAgendaTopic(req DiscoveryAgendaRequest) string {
	for _, value := range []string{req.CandidateTitle, req.Summary, req.CandidateSummary, req.TopicShard} {
		value = strings.TrimSpace(value)
		if value != "" {
			return truncateWithEllipsis(value, 96)
		}
	}
	return "ai ml direction"
}

func discoveryAgendaQueryKey(source, query string) string {
	return strings.ToLower(strings.TrimSpace(source)) + "|" + strings.Join(strings.Fields(strings.ToLower(query)), " ")
}

func milestoneStatusForThread(thread research.ThreadDetail) string {
	if thread.LatestReport != nil {
		return "complete"
	}
	if thread.LatestExperiment != nil {
		switch thread.LatestExperiment.Experiment.Status {
		case "failed", "timed_out", "cancelled":
			return "at_risk"
		case "queued", "starting", "running":
			return "active"
		}
	}
	if thread.LatestProposal != nil {
		switch thread.LatestProposal.Status {
		case "approved", "scheduled":
			return "active"
		case "revision_requested":
			return "blocked"
		}
	}
	return "planned"
}

func reviseProposalSummary(proposal research.ThreadPlanningProposal) string {
	base := strings.TrimSpace(proposal.Summary)
	if base == "" {
		base = fmt.Sprintf("Revise proposal %q with narrower scope and clearer execution details.", proposal.Title)
	}
	return truncateWithEllipsis(base+" This revision explicitly addresses the prior governance feedback and tightens the next experiment boundary.", 600)
}

func reviseHypothesis(hypothesis string) string {
	hypothesis = strings.TrimSpace(hypothesis)
	if hypothesis == "" {
		return "A narrower revised proposal should preserve the core claim while improving tractability and review readiness."
	}
	return truncateWithEllipsis(hypothesis+" The revision should make the first experimental step easier to govern and execute.", 400)
}

func shouldPreserveCurrentThreadProgram(req ThreadProgramRequest) bool {
	if req.Thread.ActiveProgram == nil || req.Thread.ActiveRevisionRequestCount > 0 {
		return false
	}
	switch strings.TrimSpace(req.TriggerKind) {
	case "", "manual", "background", "human_override":
		return true
	default:
		return false
	}
}

func currentThreadProgramPlan(req ThreadProgramRequest) (ThreadProgramPlan, bool) {
	if req.Thread.ActiveProgram == nil {
		return ThreadProgramPlan{}, false
	}
	current := req.Thread.ActiveProgram

	var objectives []ThreadProgramObjective
	if len(current.Plan.ObjectivesJSON) > 0 {
		if err := json.Unmarshal(current.Plan.ObjectivesJSON, &objectives); err != nil {
			return ThreadProgramPlan{}, false
		}
	}
	var milestones []ThreadProgramMilestone
	if len(current.Plan.MilestonesJSON) > 0 {
		if err := json.Unmarshal(current.Plan.MilestonesJSON, &milestones); err != nil {
			return ThreadProgramPlan{}, false
		}
	}
	var continueCriteria []string
	if len(current.Plan.ContinueCriteriaJSON) > 0 {
		if err := json.Unmarshal(current.Plan.ContinueCriteriaJSON, &continueCriteria); err != nil {
			return ThreadProgramPlan{}, false
		}
	}
	var stopCriteria []string
	if len(current.Plan.StopCriteriaJSON) > 0 {
		if err := json.Unmarshal(current.Plan.StopCriteriaJSON, &stopCriteria); err != nil {
			return ThreadProgramPlan{}, false
		}
	}

	backlog := make([]ThreadProgramBacklogDraft, 0, len(current.Items))
	for _, item := range current.Items {
		var dependsOn []string
		if len(item.DependsOnJSON) > 0 {
			if err := json.Unmarshal(item.DependsOnJSON, &dependsOn); err != nil {
				return ThreadProgramPlan{}, false
			}
		}
		backlog = append(backlog, ThreadProgramBacklogDraft{
			Kind:               item.Kind,
			Title:              item.Title,
			Objective:          item.Objective,
			Rationale:          item.Rationale,
			Priority:           item.Priority,
			Status:             item.Status,
			DependsOn:          dependsOn,
			SourceProposalID:   stringPointerValue(item.SourceProposalID),
			SourceExperimentID: stringPointerValue(item.SourceExperimentID),
			SourceReportID:     stringPointerValue(item.SourceReportID),
		})
	}

	return normalizeThreadProgramPlan(ThreadProgramPlan{
		Summary:           current.Plan.Summary,
		Objectives:        objectives,
		Milestones:        milestones,
		ContinueCriteria:  continueCriteria,
		StopCriteria:      stopCriteria,
		BacklogItems:      backlog,
		ProposalRevisions: []ThreadProgramProposalRevision{},
	}), true
}

func stringPointerValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func intPointer(value int) *int {
	copied := value
	return &copied
}
