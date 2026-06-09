package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type GeminiAnalysisProvider struct {
	name       string
	apiKey     string
	baseURL    string
	model      string
	policy     GeminiAnalysisPolicy
	httpClient *http.Client
}

type GeminiAnalysisPolicy struct {
	ThinkingLevel   string
	ThinkingBudget  int
	MaxOutputTokens int
}

func NewGeminiAnalysisProvider(apiKey, baseURL, model string, timeout time.Duration, policy GeminiAnalysisPolicy) *GeminiAnalysisProvider {
	return NewNamedGeminiAnalysisProvider("gemini", apiKey, baseURL, model, timeout, policy)
}

func NewNamedGeminiAnalysisProvider(name, apiKey, baseURL, model string, timeout time.Duration, policy GeminiAnalysisPolicy) *GeminiAnalysisProvider {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "gemini"
	}
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com/v1beta"
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gemini-2.5-pro"
	}
	policy = normalizeGeminiAnalysisPolicy(policy)

	return &GeminiAnalysisProvider{
		name:       name,
		apiKey:     strings.TrimSpace(apiKey),
		baseURL:    strings.TrimRight(baseURL, "/"),
		model:      model,
		policy:     policy,
		httpClient: newProviderHTTPClient(timeout),
	}
}

func (p *GeminiAnalysisProvider) Name() string {
	return p.name
}

func (p *GeminiAnalysisProvider) AnalyzeResearchItem(ctx context.Context, req ScoutAnalysisRequest) (ScoutAssessment, error) {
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

	call, err := p.runStructuredJSON(ctx, geminiAnalysisRequest{
		Instructions:    scoutPromptInstructions(),
		UserText:        buildScoutInput(req),
		Attachment:      req.PDF,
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

func (p *GeminiAnalysisProvider) PlanDiscoveryAgenda(ctx context.Context, req DiscoveryAgendaRequest) (DiscoveryAgendaResult, error) {
	var output struct {
		Summary    string                     `json:"summary"`
		Candidates []DiscoveryAgendaCandidate `json:"candidates"`
	}

	call, err := p.runStructuredJSON(ctx, geminiAnalysisRequest{
		Instructions:    discoveryAgendaPlannerInstructions(),
		UserText:        buildDiscoveryAgendaInput(req),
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

func (p *GeminiAnalysisProvider) DraftProposal(ctx context.Context, req ProposalDraftRequest) (ProposalDraft, error) {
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

	call, err := p.runStructuredJSON(ctx, geminiAnalysisRequest{
		Instructions:    architectPromptInstructions(),
		UserText:        buildArchitectInput(req),
		Attachment:      req.PDF,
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

func (p *GeminiAnalysisProvider) PlanThreadProgram(ctx context.Context, req ThreadProgramRequest) (ThreadProgramPlan, error) {
	var output threadProgramPlannerOutput

	call, err := p.runStructuredJSON(ctx, geminiAnalysisRequest{
		Instructions:    threadProgramPlannerInstructions(),
		UserText:        buildThreadProgramInput(req),
		Schema:          threadProgramStructuredSchema(),
		MaxOutputTokens: p.policy.MaxOutputTokens,
	}, &output)
	if err != nil {
		return ThreadProgramPlan{}, err
	}

	return planFromPlannerOutput(output, call), nil
}

func (p *GeminiAnalysisProvider) ReviewProposal(ctx context.Context, req ProposalReviewRequest) (ProposalReviewResult, error) {
	var output struct {
		Recommendation    string         `json:"recommendation"`
		AxisScore         float64        `json:"axis_score"`
		Summary           string         `json:"summary"`
		Checks            []string       `json:"checks"`
		DisagreementFlags map[string]any `json:"disagreement_flags"`
		Scores            map[string]any `json:"scores"`
		Reasoning         map[string]any `json:"reasoning"`
	}

	call, err := p.runStructuredJSON(ctx, geminiAnalysisRequest{
		Instructions:    reviewerPromptInstructions(),
		UserText:        buildReviewerInput(req),
		Attachment:      req.PDF,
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

func (p *GeminiAnalysisProvider) ReviewCritique(context.Context, CritiqueRequest) (CritiqueResult, error) {
	return CritiqueResult{}, fmt.Errorf("%s provider: ReviewCritique not yet implemented", p.Name())
}

func (p *GeminiAnalysisProvider) ComposeManifest(ctx context.Context, req ManifestComposeRequest) (ManifestComposition, error) {
	var output struct {
		Summary         string   `json:"summary"`
		KeyFacts        []string `json:"key_facts"`
		Risks           []string `json:"risks"`
		OpenQuestions   []string `json:"open_questions"`
		RecentLearnings []string `json:"recent_learnings"`
		NextActions     []string `json:"next_actions"`
	}

	call, err := p.runStructuredJSON(ctx, geminiAnalysisRequest{
		Instructions:    manifestPromptInstructions(),
		UserText:        buildManifestInput(req),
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

func (p *GeminiAnalysisProvider) ReviewStrategicCouncil(ctx context.Context, req StrategicCouncilRequest) (StrategicCouncilResult, error) {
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

	call, err := p.runStructuredJSON(ctx, geminiAnalysisRequest{
		Instructions:    strategicCouncilPromptInstructions(),
		UserText:        buildStrategicCouncilInput(req),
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

type geminiAnalysisRequest struct {
	Instructions    string
	UserText        string
	Attachment      *DocumentAttachment
	Schema          map[string]any
	MaxOutputTokens int
}

func normalizeGeminiAnalysisPolicy(policy GeminiAnalysisPolicy) GeminiAnalysisPolicy {
	policy.ThinkingLevel = strings.ToLower(strings.TrimSpace(policy.ThinkingLevel))
	switch policy.ThinkingLevel {
	case "", "low", "medium", "high":
	default:
		policy.ThinkingLevel = ""
	}
	if policy.ThinkingBudget < 0 {
		policy.ThinkingBudget = 0
	}
	if policy.MaxOutputTokens <= 0 {
		policy.MaxOutputTokens = 6000
	}
	return policy
}

func (p *GeminiAnalysisProvider) runStructuredJSON(ctx context.Context, req geminiAnalysisRequest, output any) (*AnalysisCall, error) {
	if strings.TrimSpace(p.apiKey) == "" {
		return nil, fmt.Errorf("gemini api key not configured")
	}

	parts := []map[string]any{}
	if req.Attachment != nil && strings.TrimSpace(req.Attachment.URI) != "" {
		documentPart, err := buildGeminiInlineDataPart(req.Attachment)
		if err != nil {
			return nil, err
		}
		parts = append(parts, documentPart)
	}
	parts = append(parts, map[string]any{
		"text": req.UserText,
	})

	generationConfig := map[string]any{
		"responseMimeType": "application/json",
		"responseSchema":   sanitizeGeminiSchema(req.Schema),
		"maxOutputTokens":  req.MaxOutputTokens,
	}
	if thinkingConfig := buildGeminiThinkingConfig(p.policy); len(thinkingConfig) > 0 {
		generationConfig["thinkingConfig"] = thinkingConfig
	}

	body := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]any{
				{"text": req.Instructions},
			},
		},
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": parts,
			},
		},
		"generationConfig": generationConfig,
	}

	requestBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal gemini request: %w", err)
	}

	call := &AnalysisCall{
		ModelProvider:  p.Name(),
		ModelName:      p.model,
		RequestPayload: cloneMap(body),
		Status:         "failed",
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent?key=%s", p.baseURL, url.PathEscape(p.model), url.QueryEscape(p.apiKey))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(requestBytes))
	if err != nil {
		call.Error = fmt.Sprintf("build gemini request: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("build gemini request: %w", err))
	}
	httpReq.Header.Set("Content-Type", "application/json")

	started := time.Now()
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		call.LatencyMs = int(time.Since(started) / time.Millisecond)
		call.Error = fmt.Sprintf("gemini request failed: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("gemini request failed: %w", err))
	}
	defer resp.Body.Close()

	responseBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		call.LatencyMs = int(time.Since(started) / time.Millisecond)
		call.Error = fmt.Sprintf("read gemini response: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("read gemini response: %w", err))
	}

	var responsePayload map[string]any
	if len(responseBytes) > 0 {
		if err := json.Unmarshal(responseBytes, &responsePayload); err != nil {
			call.LatencyMs = int(time.Since(started) / time.Millisecond)
			call.Error = fmt.Sprintf("decode gemini response: %v", err)
			return nil, WrapAnalysisCallError(call, fmt.Errorf("decode gemini response: %w", err))
		}
	} else {
		responsePayload = map[string]any{}
	}

	call.InputTokens = extractGeminiUsageInt(responsePayload, "promptTokenCount")
	call.OutputTokens = extractGeminiUsageInt(responsePayload, "candidatesTokenCount")
	call.LatencyMs = int(time.Since(started) / time.Millisecond)
	call.ResponsePayload = responsePayload
	call.Status = "succeeded"

	if resp.StatusCode >= 300 {
		call.Status = "failed"
		call.Error = extractAPIError(responsePayload, resp.Status)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("gemini generateContent api error: %s", call.Error))
	}

	textOutput, err := extractGeminiOutputText(responsePayload)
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

func buildGeminiThinkingConfig(policy GeminiAnalysisPolicy) map[string]any {
	config := map[string]any{}
	if policy.ThinkingBudget > 0 {
		config["thinkingBudget"] = policy.ThinkingBudget
	}
	if policy.ThinkingLevel != "" {
		config["thinkingLevel"] = policy.ThinkingLevel
	}
	return config
}

func buildGeminiInlineDataPart(attachment *DocumentAttachment) (map[string]any, error) {
	data, _, contentType, err := readAttachmentData(attachment)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"inlineData": map[string]any{
			"mimeType": contentType,
			"data":     base64.StdEncoding.EncodeToString(data),
		},
	}, nil
}

func extractGeminiUsageInt(payload map[string]any, key string) int {
	usage, ok := payload["usageMetadata"].(map[string]any)
	if !ok {
		return 0
	}
	switch value := usage[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	default:
		return 0
	}
}

func sanitizeGeminiSchema(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		cleaned := make(map[string]any, len(typed))
		for key, nested := range typed {
			if key == "additionalProperties" {
				continue
			}
			cleaned[key] = sanitizeGeminiSchema(nested)
		}
		return cleaned
	case []any:
		cleaned := make([]any, 0, len(typed))
		for _, nested := range typed {
			cleaned = append(cleaned, sanitizeGeminiSchema(nested))
		}
		return cleaned
	default:
		return value
	}
}

func extractGeminiOutputText(payload map[string]any) (string, error) {
	candidates, ok := payload["candidates"].([]any)
	if !ok || len(candidates) == 0 {
		return "", fmt.Errorf("gemini response missing candidates")
	}

	candidate, ok := candidates[0].(map[string]any)
	if !ok {
		return "", fmt.Errorf("gemini response candidate malformed")
	}
	content, ok := candidate["content"].(map[string]any)
	if !ok {
		return "", fmt.Errorf("gemini response missing content")
	}
	parts, ok := content["parts"].([]any)
	if !ok {
		return "", fmt.Errorf("gemini response missing parts")
	}
	for _, raw := range parts {
		part, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if text, ok := part["text"].(string); ok && strings.TrimSpace(text) != "" {
			return text, nil
		}
	}
	return "", fmt.Errorf("gemini response missing text part")
}
