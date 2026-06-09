package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type AnthropicAnalysisProvider struct {
	name       string
	apiKey     string
	baseURL    string
	model      string
	policy     AnthropicAnalysisPolicy
	httpClient *http.Client
}

type AnthropicAnalysisPolicy struct {
	ThinkingType    string
	ThinkingEffort  string
	ThinkingBudget  int
	MaxOutputTokens int
}

func NewAnthropicAnalysisProvider(apiKey, baseURL, model string, timeout time.Duration, policy AnthropicAnalysisPolicy) *AnthropicAnalysisProvider {
	return NewNamedAnthropicAnalysisProvider("anthropic", apiKey, baseURL, model, timeout, policy)
}

func NewNamedAnthropicAnalysisProvider(name, apiKey, baseURL, model string, timeout time.Duration, policy AnthropicAnalysisPolicy) *AnthropicAnalysisProvider {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "anthropic"
	}
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://api.anthropic.com/v1"
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "claude-sonnet-4-5"
	}
	policy = normalizeAnthropicAnalysisPolicy(policy)

	return &AnthropicAnalysisProvider{
		name:       name,
		apiKey:     strings.TrimSpace(apiKey),
		baseURL:    strings.TrimRight(baseURL, "/"),
		model:      model,
		policy:     policy,
		httpClient: newProviderHTTPClient(timeout),
	}
}

func (p *AnthropicAnalysisProvider) Name() string {
	return p.name
}

func (p *AnthropicAnalysisProvider) AnalyzeResearchItem(ctx context.Context, req ScoutAnalysisRequest) (ScoutAssessment, error) {
	var output struct {
		ScoutKey          string         `json:"scout_key"`
		ScoutLabel        string         `json:"scout_label"`
		Recommendation    string         `json:"recommendation"`
		Rationale         string         `json:"rationale"`
		RelevanceScore    float64        `json:"relevance_score"`
		NoveltyScore      float64        `json:"novelty_score"`
		UrgencyScore      float64        `json:"urgency_score"`
		BridgingScore     float64        `json:"bridging_score"`
		TractabilityScore float64        `json:"tractability_score"`
		ImpactScore       float64        `json:"impact_score"`
		CommunityScore    float64        `json:"community_score"`
		StrategicFitScore float64        `json:"strategic_fit_score"`
		FinalScore        float64        `json:"final_score"`
		Confidence        float64        `json:"confidence"`
		Signals           map[string]any `json:"signals"`
		Explanation       map[string]any `json:"explanation"`
	}

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    scoutPromptInstructions(),
		UserText:        buildScoutInput(req),
		Attachment:      req.PDF,
		SchemaName:      "scout_assessment",
		Schema:          scoutStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return ScoutAssessment{}, err
	}

	return ScoutAssessment{
		ScoutKey:          output.ScoutKey,
		ScoutLabel:        output.ScoutLabel,
		Recommendation:    output.Recommendation,
		Rationale:         output.Rationale,
		RelevanceScore:    output.RelevanceScore,
		NoveltyScore:      output.NoveltyScore,
		UrgencyScore:      output.UrgencyScore,
		BridgingScore:     output.BridgingScore,
		TractabilityScore: output.TractabilityScore,
		ImpactScore:       output.ImpactScore,
		CommunityScore:    output.CommunityScore,
		StrategicFitScore: output.StrategicFitScore,
		FinalScore:        output.FinalScore,
		Confidence:        output.Confidence,
		Signals:           output.Signals,
		Explanation:       output.Explanation,
		Call:              call,
	}, nil
}

func (p *AnthropicAnalysisProvider) PlanDiscoveryAgenda(ctx context.Context, req DiscoveryAgendaRequest) (DiscoveryAgendaResult, error) {
	var output struct {
		Summary    string                     `json:"summary"`
		Candidates []DiscoveryAgendaCandidate `json:"candidates"`
	}

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    discoveryAgendaPlannerInstructions(),
		UserText:        buildDiscoveryAgendaInput(req),
		SchemaName:      "discovery_agenda_plan",
		Schema:          discoveryAgendaStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return DiscoveryAgendaResult{}, err
	}

	result := normalizeDiscoveryAgendaResult(DiscoveryAgendaResult{
		Summary:    output.Summary,
		Candidates: output.Candidates,
		Call:       call,
	})
	return result, nil
}

func (p *AnthropicAnalysisProvider) DraftProposal(ctx context.Context, req ProposalDraftRequest) (ProposalDraft, error) {
	var output struct {
		ThreadTitle         string          `json:"thread_title"`
		ThreadGoal          string          `json:"thread_goal"`
		ProposalTitle       string          `json:"proposal_title"`
		ProposalSummary     string          `json:"proposal_summary"`
		Hypothesis          string          `json:"hypothesis"`
		ExecutionPhases     []ProposalPhase `json:"execution_phases"`
		Inputs              []string        `json:"inputs"`
		Baselines           []BaselineRef   `json:"baselines"`
		EvaluationAxes      []string        `json:"evaluation_axes"`
		Deliverables        []string        `json:"deliverables"`
		SuccessCriteria     []string        `json:"success_criteria"`
		SuccessCriteriaSpec []CriterionSpec `json:"success_criteria_spec"`
		ComputeTier         string          `json:"compute_tier"`
		ExpectedRuntime     string          `json:"expected_runtime"`
		GPUClass            string          `json:"gpu_class"`
		Risks               []string        `json:"risks"`
	}

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    architectPromptInstructions(),
		UserText:        buildArchitectInput(req),
		Attachment:      req.PDF,
		SchemaName:      "proposal_draft",
		Schema:          proposalDraftStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return ProposalDraft{}, err
	}

	return ProposalDraft{
		ThreadTitle:         output.ThreadTitle,
		ThreadGoal:          output.ThreadGoal,
		ProposalTitle:       output.ProposalTitle,
		ProposalSummary:     output.ProposalSummary,
		Hypothesis:          output.Hypothesis,
		ExecutionPhases:     output.ExecutionPhases,
		Inputs:              output.Inputs,
		Baselines:           output.Baselines,
		EvaluationAxes:      output.EvaluationAxes,
		Deliverables:        output.Deliverables,
		SuccessCriteria:     output.SuccessCriteria,
		SuccessCriteriaSpec: output.SuccessCriteriaSpec,
		ComputeTier:         output.ComputeTier,
		ExpectedRuntime:     output.ExpectedRuntime,
		GPUClass:            output.GPUClass,
		Risks:               output.Risks,
		Call:                call,
	}, nil
}

func (p *AnthropicAnalysisProvider) PlanThreadProgram(ctx context.Context, req ThreadProgramRequest) (ThreadProgramPlan, error) {
	var output threadProgramPlannerOutput

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    threadProgramPlannerInstructions(),
		UserText:        buildThreadProgramInput(req),
		SchemaName:      "thread_program_plan",
		Schema:          threadProgramStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return ThreadProgramPlan{}, err
	}

	return planFromPlannerOutput(output, call), nil
}

func (p *AnthropicAnalysisProvider) ReviewProposal(ctx context.Context, req ProposalReviewRequest) (ProposalReviewResult, error) {
	var output struct {
		Recommendation    string         `json:"recommendation"`
		AxisScore         float64        `json:"axis_score"`
		Summary           string         `json:"summary"`
		Checks            []string       `json:"checks"`
		DisagreementFlags map[string]any `json:"disagreement_flags"`
		Scores            map[string]any `json:"scores"`
		Reasoning         map[string]any `json:"reasoning"`
	}

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    reviewerPromptInstructions(),
		UserText:        buildReviewerInput(req),
		Attachment:      req.PDF,
		SchemaName:      "proposal_review",
		Schema:          proposalReviewStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return ProposalReviewResult{}, err
	}

	return ProposalReviewResult{
		Recommendation:    output.Recommendation,
		AxisScore:         output.AxisScore,
		Summary:           output.Summary,
		Checks:            output.Checks,
		DisagreementFlags: output.DisagreementFlags,
		Scores:            output.Scores,
		Reasoning:         output.Reasoning,
		Call:              call,
	}, nil
}

func (p *AnthropicAnalysisProvider) ReviewCritique(ctx context.Context, req CritiqueRequest) (CritiqueResult, error) {
	var output critiqueRawOutput

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    criticPromptInstructions(),
		UserText:        buildCritiqueInput(req),
		SchemaName:      "critic_verdict",
		Schema:          critiqueStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return CritiqueResult{}, err
	}

	return critiqueResultFromOutput(output, call), nil
}

func (p *AnthropicAnalysisProvider) ComposeManifest(ctx context.Context, req ManifestComposeRequest) (ManifestComposition, error) {
	var output struct {
		Summary         string   `json:"summary"`
		KeyFacts        []string `json:"key_facts"`
		Risks           []string `json:"risks"`
		OpenQuestions   []string `json:"open_questions"`
		RecentLearnings []string `json:"recent_learnings"`
		NextActions     []string `json:"next_actions"`
	}

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    manifestPromptInstructions(),
		UserText:        buildManifestInput(req),
		SchemaName:      "working_memory_manifest",
		Schema:          manifestStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return ManifestComposition{}, err
	}

	return ManifestComposition{
		Summary:         output.Summary,
		KeyFacts:        output.KeyFacts,
		Risks:           output.Risks,
		OpenQuestions:   output.OpenQuestions,
		RecentLearnings: output.RecentLearnings,
		NextActions:     output.NextActions,
		Call:            call,
	}, nil
}

func (p *AnthropicAnalysisProvider) ReviewStrategicCouncil(ctx context.Context, req StrategicCouncilRequest) (StrategicCouncilResult, error) {
	var output struct {
		Recommendation    string             `json:"recommendation"`
		Confidence        float64            `json:"confidence"`
		HardVeto          bool               `json:"hard_veto"`
		Summary           string             `json:"summary"`
		AxisScores        map[string]float64 `json:"axis_scores"`
		CrossAxisTensions []string           `json:"cross_axis_tensions"`
		ProposedActions   StrategicActions   `json:"proposed_actions"`
		Reasoning         map[string]any     `json:"reasoning"`
	}

	call, err := p.runStructuredJSON(ctx, anthropicAnalysisRequest{
		Instructions:    strategicCouncilPromptInstructions(),
		UserText:        buildStrategicCouncilInput(req),
		SchemaName:      "strategic_council_review",
		Schema:          strategicCouncilStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return StrategicCouncilResult{}, err
	}

	return StrategicCouncilResult{
		Recommendation:    output.Recommendation,
		Confidence:        output.Confidence,
		HardVeto:          output.HardVeto,
		Summary:           output.Summary,
		AxisScores:        output.AxisScores,
		CrossAxisTensions: output.CrossAxisTensions,
		ProposedActions:   normalizeStrategicActions(output.ProposedActions),
		Reasoning:         output.Reasoning,
		Call:              call,
	}, nil
}

type anthropicAnalysisRequest struct {
	Instructions    string
	UserText        string
	Attachment      *DocumentAttachment
	SchemaName      string
	Schema          map[string]any
	MaxOutputTokens int
}

func normalizeAnthropicAnalysisPolicy(policy AnthropicAnalysisPolicy) AnthropicAnalysisPolicy {
	policy.ThinkingType = strings.ToLower(strings.TrimSpace(policy.ThinkingType))
	switch policy.ThinkingType {
	case "", "adaptive", "enabled":
	default:
		policy.ThinkingType = ""
	}
	policy.ThinkingEffort = normalizedEffort(policy.ThinkingEffort, "")
	if policy.ThinkingBudget < 0 {
		policy.ThinkingBudget = 0
	}
	if policy.MaxOutputTokens <= 0 {
		policy.MaxOutputTokens = 6000
	}
	return policy
}

func (p *AnthropicAnalysisProvider) runStructuredJSON(ctx context.Context, req anthropicAnalysisRequest, output any) (*AnalysisCall, error) {
	if strings.TrimSpace(p.apiKey) == "" {
		return nil, fmt.Errorf("anthropic api key not configured")
	}

	content := []map[string]any{}
	if req.Attachment != nil && strings.TrimSpace(req.Attachment.URI) != "" {
		documentPart, err := buildAnthropicDocumentPart(req.Attachment)
		if err != nil {
			return nil, err
		}
		content = append(content, documentPart)
	}
	content = append(content, map[string]any{
		"type": "text",
		"text": req.UserText,
	})

	body := map[string]any{
		"model":      p.model,
		"max_tokens": req.MaxOutputTokens,
		"system":     req.Instructions,
		"messages": []map[string]any{
			{
				"role":    "user",
				"content": content,
			},
		},
		"output_config": map[string]any{
			"format": map[string]any{
				"type":   "json_schema",
				"schema": sanitizeAnthropicSchema(req.Schema),
			},
		},
	}
	if thinking := buildAnthropicThinking(p.policy); len(thinking) > 0 {
		body["thinking"] = thinking
	}

	requestBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal anthropic request: %w", err)
	}

	call := &AnalysisCall{
		ModelProvider:  p.Name(),
		ModelName:      p.model,
		RequestPayload: cloneMap(body),
		Status:         "failed",
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/messages", bytes.NewReader(requestBytes))
	if err != nil {
		call.Error = fmt.Sprintf("build anthropic request: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("build anthropic request: %w", err))
	}
	httpReq.Header.Set("x-api-key", p.apiKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	httpReq.Header.Set("content-type", "application/json")

	started := time.Now()
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		call.LatencyMs = int(time.Since(started) / time.Millisecond)
		call.Error = fmt.Sprintf("anthropic request failed: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("anthropic request failed: %w", err))
	}
	defer resp.Body.Close()

	responseBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		call.LatencyMs = int(time.Since(started) / time.Millisecond)
		call.Error = fmt.Sprintf("read anthropic response: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("read anthropic response: %w", err))
	}

	var responsePayload map[string]any
	if len(responseBytes) > 0 {
		if err := json.Unmarshal(responseBytes, &responsePayload); err != nil {
			call.LatencyMs = int(time.Since(started) / time.Millisecond)
			call.Error = fmt.Sprintf("decode anthropic response: %v", err)
			return nil, WrapAnalysisCallError(call, fmt.Errorf("decode anthropic response: %w", err))
		}
	} else {
		responsePayload = map[string]any{}
	}

	call.ModelName = responseModelName(responsePayload, p.model)
	call.InputTokens = extractUsageInt(responsePayload, "input_tokens")
	call.OutputTokens = extractUsageInt(responsePayload, "output_tokens")
	call.LatencyMs = int(time.Since(started) / time.Millisecond)
	call.ResponsePayload = responsePayload
	call.Status = "succeeded"

	if requestID := strings.TrimSpace(resp.Header.Get("request-id")); requestID != "" {
		call.ResponsePayload["request_id"] = requestID
	}

	if resp.StatusCode >= 300 {
		call.Status = "failed"
		call.Error = extractAPIError(responsePayload, resp.Status)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("anthropic messages api error: %s", call.Error))
	}

	textOutput, err := extractAnthropicOutputText(responsePayload)
	if err != nil {
		call.Status = "failed"
		call.Error = err.Error()
		return nil, WrapAnalysisCallError(call, err)
	}

	if err := json.Unmarshal([]byte(textOutput), output); err != nil {
		call.Status = "failed"
		call.Error = fmt.Sprintf("decode structured output: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("decode structured output: %w", err))
	}

	structuredBytes, err := json.Marshal(output)
	if err != nil {
		call.Status = "failed"
		call.Error = fmt.Sprintf("marshal structured output: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("marshal structured output: %w", err))
	}
	if err := json.Unmarshal(structuredBytes, &call.StructuredOutput); err != nil {
		call.Status = "failed"
		call.Error = fmt.Sprintf("decode structured output map: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("decode structured output map: %w", err))
	}

	return call, nil
}

func buildAnthropicThinking(policy AnthropicAnalysisPolicy) map[string]any {
	thinkingType := strings.TrimSpace(policy.ThinkingType)
	if thinkingType == "" {
		return nil
	}
	thinking := map[string]any{
		"type": thinkingType,
	}
	if policy.ThinkingBudget > 0 {
		thinking["budget_tokens"] = policy.ThinkingBudget
	}
	return thinking
}

func buildAnthropicDocumentPart(attachment *DocumentAttachment) (map[string]any, error) {
	data, _, contentType, err := readAttachmentData(attachment)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"type": "document",
		"source": map[string]any{
			"type":       "base64",
			"media_type": contentType,
			"data":       base64.StdEncoding.EncodeToString(data),
		},
	}, nil
}

func extractAnthropicOutputText(payload map[string]any) (string, error) {
	content, ok := payload["content"].([]any)
	if !ok {
		return "", fmt.Errorf("anthropic response missing content array")
	}
	for _, raw := range content {
		part, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if text, ok := part["text"].(string); ok && strings.TrimSpace(text) != "" {
			return text, nil
		}
	}
	return "", fmt.Errorf("anthropic response missing text content")
}

func sanitizeAnthropicSchema(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		cleaned := make(map[string]any, len(typed))
		for key, nested := range typed {
			switch key {
			case "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum":
				continue
			default:
				cleaned[key] = sanitizeAnthropicSchema(nested)
			}
		}
		return cleaned
	case []any:
		cleaned := make([]any, 0, len(typed))
		for _, nested := range typed {
			cleaned = append(cleaned, sanitizeAnthropicSchema(nested))
		}
		return cleaned
	default:
		return value
	}
}
