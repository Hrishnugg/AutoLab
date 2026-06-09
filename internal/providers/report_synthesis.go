package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type ReportComposer interface {
	ComposeReport(context.Context, ReportSynthesisRequest) (ReportSynthesis, error)
}

type ReportSynthesisRequest struct {
	ExperimentID              string
	ExperimentName            string
	ExperimentStatus          string
	ProposalID                string
	ProposalTitle             string
	ProposalSummary           string
	Hypothesis                string
	ThreadID                  string
	RunID                     string
	ParentRunID               *string
	SourceRunKind             string
	RunStatus                 string
	FailureSummary            string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
	ProviderName              string
	ProviderRunID             string
	Metrics                   map[string]any
	CostCents                 int64
	CostSource                string
	WorkspaceURI              string
	ReviewedGitSHA            string
	Iteration                 *int
	ProviderMetadata          map[string]any
	RunConfig                 map[string]any
	CriticReview              any
}

type ReportSynthesis struct {
	Summary              string
	Conclusions          ReportConclusions
	OpenQuestions        []string
	RecommendedNextSteps []string
	Call                 *AnalysisCall
}

type ReportConclusions struct {
	Outcome        string `json:"outcome"`
	Evidence       string `json:"evidence"`
	Limitations    string `json:"limitations"`
	Interpretation string `json:"interpretation"`
	CostProvenance string `json:"cost_provenance"`
}

type reportSynthesisRawOutput struct {
	Summary              string            `json:"summary"`
	Conclusions          ReportConclusions `json:"conclusions"`
	OpenQuestions        []string          `json:"open_questions"`
	RecommendedNextSteps []string          `json:"recommended_next_steps"`
}

func (p *OpenAIAnalysisProvider) ComposeReport(ctx context.Context, req ReportSynthesisRequest) (ReportSynthesis, error) {
	var output reportSynthesisRawOutput
	maxOutputTokens := p.policy.ReviewerMaxOutputTokens
	if maxOutputTokens <= 0 {
		maxOutputTokens = 2048
	}

	call, err := p.runStructuredJSON(ctx, openAIAnalysisRequest{
		Instructions:    reportPromptInstructions(),
		UserText:        buildReportSynthesisInput(req),
		SchemaName:      "chronicler_report_synthesis",
		Schema:          reportSynthesisStructuredSchema(),
		ReasoningEffort: p.policy.ReviewerReasoningEffort,
		MaxOutputTokens: maxOutputTokens,
	}, &output)
	if err != nil {
		return ReportSynthesis{}, err
	}

	return reportSynthesisFromOutput(output, call), nil
}

func (p *AnthropicAnalysisProvider) ComposeReport(ctx context.Context, req ReportSynthesisRequest) (ReportSynthesis, error) {
	var output reportSynthesisRawOutput

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    reportPromptInstructions(),
		UserText:        buildReportSynthesisInput(req),
		SchemaName:      "chronicler_report_synthesis",
		Schema:          reportSynthesisStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return ReportSynthesis{}, err
	}

	return reportSynthesisFromOutput(output, call), nil
}

func (p *GeminiAnalysisProvider) ComposeReport(ctx context.Context, req ReportSynthesisRequest) (ReportSynthesis, error) {
	var output reportSynthesisRawOutput

	call, err := p.runStructuredJSON(ctx, geminiAnalysisRequest{
		Instructions:    reportPromptInstructions(),
		UserText:        buildReportSynthesisInput(req),
		Schema:          reportSynthesisStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return ReportSynthesis{}, err
	}

	return reportSynthesisFromOutput(output, call), nil
}

func (p *MockAnalysisProvider) ComposeReport(_ context.Context, req ReportSynthesisRequest) (ReportSynthesis, error) {
	synthesis := deterministicReportSynthesis(req, "mock")
	synthesis.Call = &AnalysisCall{
		ModelProvider: p.Name(),
		ModelName:     "mock-analysis-v1",
		RequestPayload: map[string]any{
			"experiment_id": req.ExperimentID,
			"run_id":        req.RunID,
			"run_status":    req.RunStatus,
		},
		ResponsePayload: map[string]any{
			"summary": synthesis.Summary,
		},
		StructuredOutput: map[string]any{
			"summary":                synthesis.Summary,
			"conclusions":            synthesis.Conclusions,
			"open_questions":         synthesis.OpenQuestions,
			"recommended_next_steps": synthesis.RecommendedNextSteps,
		},
		Status: "succeeded",
	}
	return synthesis, nil
}

func reportSynthesisFromOutput(output reportSynthesisRawOutput, call *AnalysisCall) ReportSynthesis {
	return ReportSynthesis{
		Summary:              strings.TrimSpace(output.Summary),
		Conclusions:          normalizeReportConclusions(output.Conclusions),
		OpenQuestions:        normalizeStringList(output.OpenQuestions, 4),
		RecommendedNextSteps: normalizeStringList(output.RecommendedNextSteps, 4),
		Call:                 call,
	}
}

func deterministicReportSynthesis(req ReportSynthesisRequest, source string) ReportSynthesis {
	status := strings.ToLower(strings.TrimSpace(firstReportNonEmpty(req.RunStatus, req.ExperimentStatus, "unknown")))
	metricText := reportMetricSummary(req.Metrics)
	costSource := strings.TrimSpace(req.CostSource)
	if costSource == "" {
		costSource = "recorded"
	}

	var summary string
	var outcome string
	var nextSteps []string
	var questions []string
	switch status {
	case "succeeded":
		summary = fmt.Sprintf("%s completed successfully on %s with %s. Cost was %d cents (%s).", strings.TrimSpace(req.ExperimentName), strings.TrimSpace(req.ProviderName), metricText, req.CostCents, costSource)
		outcome = "succeeded"
		questions = []string{
			"Which metric movement is strongest enough to isolate in the next ablation?",
			"Does this result match the proposal's success criteria or require a tighter rerun?",
		}
		nextSteps = []string{
			"Compare the captured metrics against the proposal success criteria.",
			"Schedule a targeted ablation or higher-confidence rerun if the signal is promising.",
		}
	case "failed", "timed_out", "cancelled":
		summary = fmt.Sprintf("%s ended as %s on %s. The failure signal is: %s", strings.TrimSpace(req.ExperimentName), status, strings.TrimSpace(req.ProviderName), firstReportNonEmpty(req.FailureSummary, req.FailureClass, "no failure summary recorded"))
		outcome = status
		questions = []string{
			"Is this failure methodological, environmental, provider-related, or an expected negative result?",
			"What is the minimum rerun or code review needed before this thread can trust the result?",
		}
		nextSteps = []string{
			"Classify the failure reason before spending more compute.",
			"Rerun only after the operator reviews the failure summary, logs, and retryability flag.",
		}
	default:
		summary = fmt.Sprintf("%s produced an inconclusive %s report with %s.", strings.TrimSpace(req.ExperimentName), status, metricText)
		outcome = "inconclusive"
		questions = []string{
			"What evidence is missing before the result can be classified?",
			"Should the thread pause, rerun, or branch into a narrower diagnostic?",
		}
		nextSteps = []string{
			"Review the run artifacts and decide whether the result is actionable.",
			"Schedule a narrower diagnostic if the existing evidence is incomplete.",
		}
	}

	if strings.TrimSpace(req.ExperimentName) == "" {
		summary = strings.TrimSpace(summary)
	}
	return ReportSynthesis{
		Summary: summary,
		Conclusions: ReportConclusions{
			Outcome:        outcome,
			Evidence:       metricText,
			Limitations:    firstReportNonEmpty(req.FailureSummary, "This synthesis used the recorded run payload and may need operator review before publication."),
			Interpretation: fmt.Sprintf("Generated from %s report synthesis over terminal run state.", source),
			CostProvenance: costSource,
		},
		OpenQuestions:        questions,
		RecommendedNextSteps: nextSteps,
	}
}

func reportPromptInstructions() string {
	return "You are Chronicler, the reporting layer for an autonomous AI/ML research lab. Synthesize a concise report from the recorded terminal experiment run. Preserve exact statuses, IDs, provider names, costs, and failure signals. Do not assume success: failed, timed-out, cancelled, or inconclusive runs are valuable negative evidence. Return JSON that exactly matches the schema."
}

func buildReportSynthesisInput(req ReportSynthesisRequest) string {
	payload := map[string]any{
		"experiment_id":               req.ExperimentID,
		"experiment_name":             req.ExperimentName,
		"experiment_status":           req.ExperimentStatus,
		"proposal_id":                 req.ProposalID,
		"proposal_title":              req.ProposalTitle,
		"proposal_summary":            req.ProposalSummary,
		"hypothesis":                  req.Hypothesis,
		"thread_id":                   req.ThreadID,
		"run_id":                      req.RunID,
		"parent_run_id":               req.ParentRunID,
		"source_run_kind":             req.SourceRunKind,
		"run_status":                  req.RunStatus,
		"failure_summary":             req.FailureSummary,
		"failure_class":               req.FailureClass,
		"failure_stage":               req.FailureStage,
		"retryable":                   req.Retryable,
		"recommended_operator_action": req.RecommendedOperatorAction,
		"provider_name":               req.ProviderName,
		"provider_run_id":             req.ProviderRunID,
		"metrics":                     req.Metrics,
		"cost_cents":                  req.CostCents,
		"cost_source":                 req.CostSource,
		"workspace_uri":               req.WorkspaceURI,
		"reviewed_git_sha":            req.ReviewedGitSHA,
		"iteration":                   req.Iteration,
		"provider_metadata":           req.ProviderMetadata,
		"run_config":                  req.RunConfig,
		"critic_review":               req.CriticReview,
	}
	payloadJSON, _ := json.MarshalIndent(payload, "", "  ")
	return "Chronicler report synthesis input:\n" + string(payloadJSON)
}

func reportSynthesisStructuredSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary": map[string]any{"type": "string"},
			"conclusions": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"outcome":         map[string]any{"type": "string"},
					"evidence":        map[string]any{"type": "string"},
					"limitations":     map[string]any{"type": "string"},
					"interpretation":  map[string]any{"type": "string"},
					"cost_provenance": map[string]any{"type": "string"},
				},
				"required":             []string{"outcome", "evidence", "limitations", "interpretation", "cost_provenance"},
				"additionalProperties": false,
			},
			"open_questions":         stringArraySchema(),
			"recommended_next_steps": stringArraySchema(),
		},
		"required":             []string{"summary", "conclusions", "open_questions", "recommended_next_steps"},
		"additionalProperties": false,
	}
}

func normalizeReportConclusions(input ReportConclusions) ReportConclusions {
	return ReportConclusions{
		Outcome:        strings.TrimSpace(input.Outcome),
		Evidence:       strings.TrimSpace(input.Evidence),
		Limitations:    strings.TrimSpace(input.Limitations),
		Interpretation: strings.TrimSpace(input.Interpretation),
		CostProvenance: strings.TrimSpace(input.CostProvenance),
	}
}

func normalizeStringList(values []string, limit int) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		out = append(out, value)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func reportMetricSummary(metrics map[string]any) string {
	if len(metrics) == 0 {
		return "no recorded metrics"
	}
	keys := make([]string, 0, len(metrics))
	for key := range metrics {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		value := metrics[key]
		pairs = append(pairs, fmt.Sprintf("%s=%v", key, value))
	}
	return strings.Join(pairs, ", ")
}

func firstReportNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}
