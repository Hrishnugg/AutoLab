package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type OpenAIAnalysisProvider struct {
	name       string
	apiKey     string
	baseURL    string
	model      string
	policy     OpenAIAnalysisPolicy
	httpClient *http.Client
}

type OpenAIAnalysisPolicy struct {
	ScoutReasoningEffort     string
	ArchitectReasoningEffort string
	ReviewerReasoningEffort  string
	PlannerReasoningEffort   string
	ScoutMaxOutputTokens     int
	ArchitectMaxOutputTokens int
	ReviewerMaxOutputTokens  int
	PlannerMaxOutputTokens   int
}

func NewOpenAIAnalysisProvider(apiKey, baseURL, model string, timeout time.Duration, policy OpenAIAnalysisPolicy) *OpenAIAnalysisProvider {
	return NewNamedOpenAIAnalysisProvider("openai", apiKey, baseURL, model, timeout, policy)
}

func NewNamedOpenAIAnalysisProvider(name, apiKey, baseURL, model string, timeout time.Duration, policy OpenAIAnalysisPolicy) *OpenAIAnalysisProvider {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "openai"
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "gpt-5.4"
	}
	policy = normalizeOpenAIAnalysisPolicy(policy)

	return &OpenAIAnalysisProvider{
		name:       name,
		apiKey:     strings.TrimSpace(apiKey),
		baseURL:    strings.TrimRight(baseURL, "/"),
		model:      model,
		policy:     policy,
		httpClient: newProviderHTTPClient(timeout),
	}
}

func newProviderHTTPClient(timeout time.Duration) *http.Client {
	transport, _ := http.DefaultTransport.(*http.Transport)
	if transport == nil {
		return &http.Client{Timeout: timeout}
	}

	clone := transport.Clone()
	handshakeTimeout := 30 * time.Second
	if timeout > 0 && timeout < handshakeTimeout {
		handshakeTimeout = timeout
	}
	clone.TLSHandshakeTimeout = handshakeTimeout
	clone.DialContext = (&net.Dialer{
		Timeout:   handshakeTimeout,
		KeepAlive: 30 * time.Second,
	}).DialContext

	return &http.Client{
		Timeout:   timeout,
		Transport: clone,
	}
}

func (p *OpenAIAnalysisProvider) Name() string {
	return p.name
}

func (p *OpenAIAnalysisProvider) AnalyzeResearchItem(ctx context.Context, req ScoutAnalysisRequest) (ScoutAssessment, error) {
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

	call, err := p.runStructuredJSON(ctx, openAIAnalysisRequest{
		Instructions:    scoutPromptInstructions(),
		UserText:        buildScoutInput(req),
		Attachment:      req.PDF,
		SchemaName:      "scout_assessment",
		Schema:          scoutStructuredSchema(),
		ReasoningEffort: p.policy.ScoutReasoningEffort,
		MaxOutputTokens: p.policy.ScoutMaxOutputTokens,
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

func (p *OpenAIAnalysisProvider) PlanDiscoveryAgenda(ctx context.Context, req DiscoveryAgendaRequest) (DiscoveryAgendaResult, error) {
	var output struct {
		Summary    string                     `json:"summary"`
		Candidates []DiscoveryAgendaCandidate `json:"candidates"`
	}

	plannerRequest := openAIAnalysisRequest{
		Instructions:    discoveryAgendaPlannerInstructions(),
		UserText:        buildDiscoveryAgendaInput(req),
		SchemaName:      "discovery_agenda_plan",
		Schema:          discoveryAgendaStructuredSchema(),
		ReasoningEffort: p.policy.PlannerReasoningEffort,
		MaxOutputTokens: p.policy.PlannerMaxOutputTokens,
	}

	call, err := p.runStructuredJSON(ctx, plannerRequest, &output)
	if err != nil && isOpenAIPlannerTimeoutError(err) {
		if fallbackModel := plannerFallbackOpenAIModel(p.model); fallbackModel != "" {
			plannerRequest.Model = fallbackModel
			call, err = p.runStructuredJSON(ctx, plannerRequest, &output)
		}
	}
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

func (p *OpenAIAnalysisProvider) DraftProposal(ctx context.Context, req ProposalDraftRequest) (ProposalDraft, error) {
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

	call, err := p.runStructuredJSON(ctx, openAIAnalysisRequest{
		Instructions:    architectPromptInstructions(),
		UserText:        buildArchitectInput(req),
		Attachment:      req.PDF,
		SchemaName:      "proposal_draft",
		Schema:          proposalDraftStructuredSchema(),
		ReasoningEffort: p.policy.ArchitectReasoningEffort,
		MaxOutputTokens: p.policy.ArchitectMaxOutputTokens,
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

func (p *OpenAIAnalysisProvider) PlanThreadProgram(ctx context.Context, req ThreadProgramRequest) (ThreadProgramPlan, error) {
	var output threadProgramPlannerOutput

	plannerRequest := openAIAnalysisRequest{
		Instructions:    threadProgramPlannerInstructions(),
		UserText:        buildThreadProgramInput(req),
		SchemaName:      "thread_program_plan",
		Schema:          threadProgramStructuredSchema(),
		ReasoningEffort: p.policy.PlannerReasoningEffort,
		MaxOutputTokens: p.policy.PlannerMaxOutputTokens,
	}

	call, err := p.runStructuredJSON(ctx, plannerRequest, &output)
	if err != nil && isOpenAIPlannerTimeoutError(err) {
		if fallbackModel := plannerFallbackOpenAIModel(p.model); fallbackModel != "" {
			plannerRequest.Model = fallbackModel
			call, err = p.runStructuredJSON(ctx, plannerRequest, &output)
		}
	}
	if err != nil {
		return ThreadProgramPlan{}, err
	}

	return planFromPlannerOutput(output, call), nil
}

func (p *OpenAIAnalysisProvider) ReviewProposal(ctx context.Context, req ProposalReviewRequest) (ProposalReviewResult, error) {
	var output struct {
		Recommendation    string         `json:"recommendation"`
		AxisScore         float64        `json:"axis_score"`
		Summary           string         `json:"summary"`
		Checks            []string       `json:"checks"`
		DisagreementFlags map[string]any `json:"disagreement_flags"`
		Scores            map[string]any `json:"scores"`
		Reasoning         map[string]any `json:"reasoning"`
	}

	call, err := p.runStructuredJSON(ctx, openAIAnalysisRequest{
		Instructions:    reviewerPromptInstructions(),
		UserText:        buildReviewerInput(req),
		Attachment:      req.PDF,
		SchemaName:      "proposal_review",
		Schema:          proposalReviewStructuredSchema(),
		ReasoningEffort: p.policy.ReviewerReasoningEffort,
		MaxOutputTokens: p.policy.ReviewerMaxOutputTokens,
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

func (p *OpenAIAnalysisProvider) ReviewCritique(ctx context.Context, req CritiqueRequest) (CritiqueResult, error) {
	var output critiqueRawOutput
	maxOutputTokens := p.policy.ReviewerMaxOutputTokens
	if maxOutputTokens <= 0 {
		maxOutputTokens = 2048
	}

	call, err := p.runStructuredJSON(ctx, openAIAnalysisRequest{
		Instructions:    criticPromptInstructions(),
		UserText:        buildCritiqueInput(req),
		SchemaName:      "critic_verdict",
		Schema:          critiqueStructuredSchema(),
		ReasoningEffort: p.policy.ReviewerReasoningEffort,
		MaxOutputTokens: maxOutputTokens,
	}, &output)
	if err != nil {
		return CritiqueResult{}, err
	}

	return critiqueResultFromOutput(output, call), nil
}

func (p *OpenAIAnalysisProvider) ComposeManifest(ctx context.Context, req ManifestComposeRequest) (ManifestComposition, error) {
	var output struct {
		Summary         string   `json:"summary"`
		KeyFacts        []string `json:"key_facts"`
		Risks           []string `json:"risks"`
		OpenQuestions   []string `json:"open_questions"`
		RecentLearnings []string `json:"recent_learnings"`
		NextActions     []string `json:"next_actions"`
	}

	call, err := p.runStructuredJSON(ctx, openAIAnalysisRequest{
		Instructions:    manifestPromptInstructions(),
		UserText:        buildManifestInput(req),
		SchemaName:      "working_memory_manifest",
		Schema:          manifestStructuredSchema(),
		ReasoningEffort: p.policy.ReviewerReasoningEffort,
		MaxOutputTokens: 0,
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

func (p *OpenAIAnalysisProvider) ReviewStrategicCouncil(ctx context.Context, req StrategicCouncilRequest) (StrategicCouncilResult, error) {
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

	call, err := p.runStructuredJSON(ctx, openAIAnalysisRequest{
		Instructions:    strategicCouncilPromptInstructions(),
		UserText:        buildStrategicCouncilInput(req),
		SchemaName:      "strategic_council_review",
		Schema:          strategicCouncilStructuredSchema(),
		ReasoningEffort: p.policy.ReviewerReasoningEffort,
		MaxOutputTokens: p.policy.ReviewerMaxOutputTokens,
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

type openAIAnalysisRequest struct {
	Model           string
	Instructions    string
	UserText        string
	Attachment      *DocumentAttachment
	SchemaName      string
	Schema          map[string]any
	ReasoningEffort string
	MaxOutputTokens int
}

func (p *OpenAIAnalysisProvider) runStructuredJSON(ctx context.Context, req openAIAnalysisRequest, output any) (*AnalysisCall, error) {
	return p.runStructuredJSONAttempt(ctx, req, output, true)
}

func (p *OpenAIAnalysisProvider) runStructuredJSONAttempt(ctx context.Context, req openAIAnalysisRequest, output any, allowRetry bool) (*AnalysisCall, error) {
	if strings.TrimSpace(p.apiKey) == "" {
		return nil, fmt.Errorf("openai api key not configured")
	}

	content := []map[string]any{
		{
			"type": "input_text",
			"text": req.UserText,
		},
	}

	if req.Attachment != nil && strings.TrimSpace(req.Attachment.URI) != "" {
		filePart, err := buildInputFile(req.Attachment)
		if err != nil {
			return nil, err
		}
		content = append([]map[string]any{filePart}, content...)
	}

	modelName := req.modelOrDefault(p.model)
	body := map[string]any{
		"model":        modelName,
		"store":        false,
		"instructions": req.Instructions,
		"input": []map[string]any{
			{
				"role":    "user",
				"content": content,
			},
		},
		"text": map[string]any{
			"format": map[string]any{
				"type":   "json_schema",
				"name":   req.SchemaName,
				"strict": true,
				"schema": req.Schema,
			},
		},
	}
	if req.MaxOutputTokens > 0 {
		body["max_output_tokens"] = req.MaxOutputTokens
	}
	if supportsOpenAIReasoningEffort(modelName) {
		effort := strings.ToLower(strings.TrimSpace(req.ReasoningEffort))
		if effort == "" {
			effort = "medium"
		}
		body["reasoning"] = map[string]any{
			"effort": effort,
		}
	}

	requestBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal openai request: %w", err)
	}

	call := &AnalysisCall{
		ModelProvider:  p.Name(),
		ModelName:      modelName,
		RequestPayload: cloneMap(body),
		Status:         "failed",
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/responses", bytes.NewReader(requestBytes))
	if err != nil {
		call.Error = fmt.Sprintf("build openai request: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("build openai request: %w", err))
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	started := time.Now()
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if allowRetry && isRetryableOpenAITransportError(err) {
			return p.runStructuredJSONAttempt(ctx, req, output, false)
		}
		call.LatencyMs = int(time.Since(started) / time.Millisecond)
		call.Error = fmt.Sprintf("openai request failed: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("openai request failed: %w", err))
	}
	defer resp.Body.Close()

	responseBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		call.LatencyMs = int(time.Since(started) / time.Millisecond)
		call.Error = fmt.Sprintf("read openai response: %v", err)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("read openai response: %w", err))
	}

	var responsePayload map[string]any
	if len(responseBytes) > 0 {
		if err := json.Unmarshal(responseBytes, &responsePayload); err != nil {
			call.LatencyMs = int(time.Since(started) / time.Millisecond)
			call.Error = fmt.Sprintf("decode openai response: %v", err)
			return nil, WrapAnalysisCallError(call, fmt.Errorf("decode openai response: %w", err))
		}
	} else {
		responsePayload = map[string]any{}
	}

	latencyMS := int(time.Since(started) / time.Millisecond)
	if headerValue := strings.TrimSpace(resp.Header.Get("openai-processing-ms")); headerValue != "" {
		if parsed, err := strconv.Atoi(headerValue); err == nil {
			latencyMS = parsed
		}
	}

	call.ModelName = responseModelName(responsePayload, p.model)
	call.InputTokens = extractUsageInt(responsePayload, "input_tokens")
	call.OutputTokens = extractUsageInt(responsePayload, "output_tokens")
	call.LatencyMs = latencyMS
	call.ResponsePayload = responsePayload
	call.Status = "succeeded"

	if requestID := strings.TrimSpace(resp.Header.Get("x-request-id")); requestID != "" {
		call.ResponsePayload["x_request_id"] = requestID
	}

	if resp.StatusCode >= 300 {
		call.Status = "failed"
		call.Error = extractAPIError(responsePayload, resp.Status)
		return nil, WrapAnalysisCallError(call, fmt.Errorf("openai responses api error: %s", call.Error))
	}
	if strings.EqualFold(strings.TrimSpace(stringValue(responsePayload["status"])), "incomplete") {
		if allowRetry && req.MaxOutputTokens > 0 {
			retryReq := req
			retryReq.MaxOutputTokens = 0
			return p.runStructuredJSONAttempt(ctx, retryReq, output, false)
		}
		call.Status = "failed"
		call.Error = "openai response incomplete before structured output was emitted"
		return nil, WrapAnalysisCallError(call, fmt.Errorf("%s", call.Error))
	}

	textOutput, err := extractResponseOutputText(responsePayload)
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

func (r openAIAnalysisRequest) modelOrDefault(fallback string) string {
	model := strings.TrimSpace(r.Model)
	if model != "" {
		return model
	}
	return strings.TrimSpace(fallback)
}

func supportsOpenAIReasoningEffort(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(model, "gpt-5")
}

func plannerFallbackOpenAIModel(model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.HasPrefix(model, "gpt-5.4-mini"):
		return ""
	case strings.HasPrefix(model, "gpt-5.4"):
		return "gpt-5.4-mini"
	case strings.HasPrefix(model, "gpt-5-mini"):
		return ""
	case strings.HasPrefix(model, "gpt-5"):
		return "gpt-5.4-mini"
	default:
		return ""
	}
}

func normalizeOpenAIAnalysisPolicy(policy OpenAIAnalysisPolicy) OpenAIAnalysisPolicy {
	policy.ScoutReasoningEffort = normalizedEffort(policy.ScoutReasoningEffort, "medium")
	policy.ArchitectReasoningEffort = normalizedEffort(policy.ArchitectReasoningEffort, "xhigh")
	policy.ReviewerReasoningEffort = normalizedEffort(policy.ReviewerReasoningEffort, "xhigh")
	policy.PlannerReasoningEffort = normalizedEffort(policy.PlannerReasoningEffort, "low")
	if policy.ScoutMaxOutputTokens <= 0 {
		policy.ScoutMaxOutputTokens = 6000
	}
	if policy.PlannerMaxOutputTokens <= 0 {
		policy.PlannerMaxOutputTokens = 1200
	}
	return policy
}

func normalizedEffort(value, fallback string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "none", "low", "medium", "high", "xhigh":
		return value
	default:
		return fallback
	}
}

func buildInputFile(attachment *DocumentAttachment) (map[string]any, error) {
	data, filename, contentType, err := readAttachmentData(attachment)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"type":      "input_file",
		"filename":  filename,
		"file_data": fmt.Sprintf("data:%s;base64,%s", contentType, base64.StdEncoding.EncodeToString(data)),
	}, nil
}

func filePathFromURI(rawURI string) (string, error) {
	parsed, err := url.Parse(rawURI)
	if err != nil {
		return "", fmt.Errorf("parse file uri: %w", err)
	}
	if parsed.Scheme != "file" {
		return "", fmt.Errorf("unsupported attachment uri scheme %q", parsed.Scheme)
	}
	return parsed.Path, nil
}

func responseModelName(payload map[string]any, fallback string) string {
	if value, ok := payload["model"].(string); ok && strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func extractUsageInt(payload map[string]any, key string) int {
	usage, ok := payload["usage"].(map[string]any)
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

func extractAPIError(payload map[string]any, fallback string) string {
	errMap, ok := payload["error"].(map[string]any)
	if !ok {
		return fallback
	}
	if message, ok := errMap["message"].(string); ok && strings.TrimSpace(message) != "" {
		return message
	}
	return fallback
}

func extractResponseOutputText(payload map[string]any) (string, error) {
	if value, ok := payload["output_text"].(string); ok && strings.TrimSpace(value) != "" {
		return value, nil
	}

	output, ok := payload["output"].([]any)
	if !ok {
		return "", fmt.Errorf("openai response missing output array")
	}

	for _, rawItem := range output {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}

		content, ok := item["content"].([]any)
		if !ok {
			continue
		}

		for _, rawContent := range content {
			part, ok := rawContent.(map[string]any)
			if !ok {
				continue
			}
			if partType, _ := part["type"].(string); partType == "refusal" {
				if refusal, ok := part["refusal"].(string); ok && strings.TrimSpace(refusal) != "" {
					return "", fmt.Errorf("openai model refusal: %s", refusal)
				}
			}
			if text, ok := part["text"].(string); ok && strings.TrimSpace(text) != "" {
				return text, nil
			}
		}
	}

	return "", fmt.Errorf("openai response missing output text")
}

func isRetryableOpenAITransportError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "tls handshake timeout") || strings.Contains(text, "connection reset by peer")
}

func isOpenAIPlannerTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	if isRetryableOpenAITransportError(err) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "context deadline exceeded") || strings.Contains(text, "client.timeout exceeded while awaiting headers")
}

func cloneMap(input map[string]any) map[string]any {
	data, err := json.Marshal(input)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func scoutPromptInstructions() string {
	return "You are Scout, the discovery and taste triage layer for an autonomous AI/ML research lab. Evaluate the canonical item through the assigned source-specialized scout lens, use any attached PDF when available, and return JSON that exactly matches the schema. Balance novelty, tractability, impact, and strategic fit. Recommendation must be one of propose, hydrate, watch, or archive. All score fields must be numeric values on a 0-100 scale, not 0-1. If evaluation_mode is backtest, use only the provided historical snapshot and ignore any post-publication or later-impact signals."
}

func architectPromptInstructions() string {
	return "You are Architect, the planning layer for an autonomous AI/ML research lab. Given a promising paper and its context, draft a concrete internal research proposal and return JSON that exactly matches the schema. Prefer crisp, testable plans over broad speculation. When possible, include machine-readable success_criteria_spec entries that a downstream critic can evaluate."
}

func reviewerPromptInstructions() string {
	return "You are part of the proposal-governance layer for an autonomous AI/ML research lab. Evaluate the provided proposal on the requested axis and return JSON that exactly matches the schema. If the deliberation stage is council, treat the escalation reasons and prior reviewer context as binding inputs and make a final governance-oriented recommendation."
}

func manifestPromptInstructions() string {
	return "You are the working-memory synthesis layer for an autonomous AI/ML research lab. You will receive deterministic lab state for one scope. Preserve authoritative facts, statuses, identifiers, and timestamps, but synthesize a useful compact working-memory summary, risks, open questions, recent learnings, and next actions. Return JSON that exactly matches the schema."
}

func strategicCouncilPromptInstructions() string {
	return "You are a strategic-governance seat in an autonomous AI/ML research lab. Evaluate the provided thread or portfolio snapshot through your assigned seat role and primary axis, then return JSON that exactly matches the schema. Produce all five strategic axis scores on a 0-100 scale, a recommendation, explicit tensions, and concrete allocation actions. Use hard_veto only for genuinely blocking strategic concerns."
}

func buildScoutInput(req ScoutAnalysisRequest) string {
	sourceEvidenceJSON, _ := json.Marshal(req.SourceEvidence)
	historicalCutoff := ""
	if req.HistoricalCutoff != nil {
		historicalCutoff = req.HistoricalCutoff.UTC().Format(time.RFC3339)
	}
	return fmt.Sprintf(
		"Research item ID: %s\nSource: %s\nAssigned scout key: %s\nAssigned scout label: %s\nEvaluation mode: %s\nHistorical cutoff: %s\nScoring scale: all score fields must be 0-100 numbers.\nTopic shard: %s\nDiscovery query: %s\nTitle: %s\nSummary: %s\nCanonical URL: %s\nDomain: %s\nTags: %s\nHas PDF artifact: %t\nHas full text: %t\nSource evidence bundle: %s\nFull text excerpt:\n%s",
		req.ResearchItemID,
		req.Source,
		req.ScoutKey,
		req.ScoutLabel,
		defaultPromptString(req.EvaluationMode, "live"),
		historicalCutoff,
		req.TopicShard,
		req.DiscoveryQuery,
		req.Title,
		req.Summary,
		req.CanonicalURL,
		req.Domain,
		strings.Join(req.Tags, ", "),
		req.HasPDFArtifact,
		req.HasFullText,
		string(sourceEvidenceJSON),
		truncatePromptText(req.FullTextSnippet, 8000),
	)
}

func buildArchitectInput(req ProposalDraftRequest) string {
	return fmt.Sprintf(
		"Research item ID: %s\nSource: %s\nTitle: %s\nSummary: %s\nCanonical URL: %s\nDomain: %s\nTags: %s\nScout key: %s\nScout label: %s\nTaste version: %s\nTaste score: %.2f\nTaste confidence: %.2f\nHas PDF artifact: %t\nHas full text: %t\nFull text excerpt:\n%s",
		req.ResearchItemID,
		req.Source,
		req.Title,
		req.Summary,
		req.CanonicalURL,
		req.Domain,
		strings.Join(req.Tags, ", "),
		req.ScoutKey,
		req.ScoutLabel,
		req.TasteVersion,
		req.TasteScore,
		req.TasteConfidence,
		req.HasPDFArtifact,
		req.HasFullText,
		truncatePromptText(req.FullTextSnippet, 8000),
	)
}

func buildReviewerInput(req ProposalReviewRequest) string {
	priorCouncilVotesJSON, _ := json.Marshal(req.PriorCouncilVotes)
	priorCouncilCountsJSON, _ := json.Marshal(req.PriorCouncilRecommendationCounts)
	return fmt.Sprintf(
		"Proposal ID: %s\nThread ID: %s\nProposal title: %s\nProposal summary: %s\nHypothesis: %s\nProposal status: %s\nSource title: %s\nCanonical URL: %s\nDomain: %s\nScout key: %s\nTaste score: %.2f\nTaste confidence: %.2f\nHas PDF artifact: %t\nHas full text: %t\nReviewer role: %s\nPrimary axis: %s\nDeliberation stage: %s\nCouncil round: %d\nEscalation summary: %s\nEscalation reasons: %s\nPrior review summary: %s\nPrior council recommendation counts: %s\nPrior council votes: %s\nWorking context:\n%s\nFull text excerpt:\n%s",
		req.ProposalID,
		req.ThreadID,
		req.ProposalTitle,
		req.ProposalSummary,
		req.Hypothesis,
		req.Status,
		req.SourceTitle,
		req.CanonicalURL,
		req.Domain,
		req.ScoutKey,
		req.TasteScore,
		req.TasteConfidence,
		req.HasPDFArtifact,
		req.HasFullText,
		req.ReviewerRole,
		req.PrimaryAxis,
		defaultPromptString(req.DeliberationStage, "reviewer"),
		req.CouncilRound,
		req.EscalationSummary,
		strings.Join(req.EscalationReasons, ", "),
		req.PriorReviewSummary,
		string(priorCouncilCountsJSON),
		string(priorCouncilVotesJSON),
		truncatePromptText(req.WorkingContext, 10000),
		truncatePromptText(req.FullTextSnippet, 8000),
	)
}

func buildManifestInput(req ManifestComposeRequest) string {
	bundleJSON, _ := json.MarshalIndent(req.DeterministicBundle, "", "  ")
	return fmt.Sprintf("Manifest scope: %s\nScope ref: %s\nDeterministic bundle:\n%s", req.Scope, marshalScopeRef(req.ScopeRef), string(bundleJSON))
}

func buildStrategicCouncilInput(req StrategicCouncilRequest) string {
	priorVotesJSON, _ := json.Marshal(req.PriorVotes)
	return fmt.Sprintf(
		"Session kind: %s\nScope kind: %s\nScope ref: %s\nSeat role: %s\nPrimary axis: %s\nDeliberation stage: %s\nCouncil round: %d\nPrior session summary: %s\nActive allocation policy:\n%s\nRecent signals:\n%s\nWorking context:\n%s\nThread snapshot:\n%s\nPortfolio snapshot:\n%s\nPrior votes:\n%s",
		defaultPromptString(req.SessionKind, "thread_review"),
		defaultPromptString(req.ScopeKind, "thread"),
		req.ScopeRef,
		req.SeatRole,
		req.PrimaryAxis,
		defaultPromptString(req.DeliberationStage, "strategic_round_1"),
		req.CouncilRound,
		req.PriorSessionSummary,
		truncatePromptText(string(req.AllocationPolicyJSON), 12000),
		truncatePromptText(string(req.RecentSignalsJSON), 12000),
		truncatePromptText(req.WorkingContext, 12000),
		truncatePromptText(string(req.ThreadSnapshotJSON), 16000),
		truncatePromptText(string(req.PortfolioSnapshotJSON), 16000),
		truncatePromptText(string(priorVotesJSON), 12000),
	)
}

func defaultPromptString(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value != "" {
		return value
	}
	return fallback
}

func truncatePromptText(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) <= max {
		return value
	}
	if max <= 3 {
		return value[:max]
	}
	return value[:max-3] + "..."
}

func scoutStructuredSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"scout_key":           map[string]any{"type": "string"},
			"scout_label":         map[string]any{"type": "string"},
			"recommendation":      map[string]any{"type": "string", "enum": []string{"propose", "hydrate", "watch", "archive"}},
			"rationale":           map[string]any{"type": "string"},
			"relevance_score":     scoreSchema(),
			"novelty_score":       scoreSchema(),
			"urgency_score":       scoreSchema(),
			"bridging_score":      scoreSchema(),
			"tractability_score":  scoreSchema(),
			"impact_score":        scoreSchema(),
			"community_score":     scoreSchema(),
			"strategic_fit_score": scoreSchema(),
			"final_score":         scoreSchema(),
			"confidence":          scoreSchema(),
			"signals":             scoutSignalsSchema(),
			"explanation":         scoutExplanationSchema(),
		},
		"required":             []string{"scout_key", "scout_label", "recommendation", "rationale", "relevance_score", "novelty_score", "urgency_score", "bridging_score", "tractability_score", "impact_score", "community_score", "strategic_fit_score", "final_score", "confidence", "signals", "explanation"},
		"additionalProperties": false,
	}
}

func proposalDraftStructuredSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"thread_title":     map[string]any{"type": "string"},
			"thread_goal":      map[string]any{"type": "string"},
			"proposal_title":   map[string]any{"type": "string"},
			"proposal_summary": map[string]any{"type": "string"},
			"hypothesis":       map[string]any{"type": "string"},
			"execution_phases": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"name":  map[string]any{"type": "string"},
						"goal":  map[string]any{"type": "string"},
						"needs": stringArraySchema(),
					},
					"required":             []string{"name", "goal", "needs"},
					"additionalProperties": false,
				},
			},
			"inputs": stringArraySchema(),
			"baselines": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"name":   map[string]any{"type": "string"},
						"source": map[string]any{"type": "string"},
					},
					"required":             []string{"name", "source"},
					"additionalProperties": false,
				},
			},
			"evaluation_axes":  stringArraySchema(),
			"deliverables":     stringArraySchema(),
			"success_criteria": stringArraySchema(),
			"success_criteria_spec": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"name":                     map[string]any{"type": "string"},
						"threshold":                map[string]any{"type": "number"},
						"direction":                map[string]any{"type": "string", "enum": []string{"gte", "lte", "eq"}},
						"unit":                     map[string]any{"type": "string"},
						"baseline":                 map[string]any{"type": "string"},
						"negative_result_is_valid": map[string]any{"type": "boolean"},
						"notes":                    map[string]any{"type": "string"},
					},
					"required":             []string{"name"},
					"additionalProperties": false,
				},
			},
			"compute_tier":     map[string]any{"type": "string"},
			"expected_runtime": map[string]any{"type": "string"},
			"gpu_class":        map[string]any{"type": "string"},
			"risks":            stringArraySchema(),
		},
		"required":             []string{"thread_title", "thread_goal", "proposal_title", "proposal_summary", "hypothesis", "execution_phases", "inputs", "baselines", "evaluation_axes", "deliverables", "success_criteria", "compute_tier", "expected_runtime", "gpu_class", "risks"},
		"additionalProperties": false,
	}
}

func proposalReviewStructuredSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"recommendation":     map[string]any{"type": "string", "enum": []string{"approve", "revise", "reject", "veto"}},
			"axis_score":         scoreSchema(),
			"summary":            map[string]any{"type": "string"},
			"checks":             stringArraySchema(),
			"disagreement_flags": reviewDisagreementSchema(),
			"scores":             reviewScoresSchema(),
			"reasoning":          reviewReasoningSchema(),
		},
		"required":             []string{"recommendation", "axis_score", "summary", "checks", "disagreement_flags", "scores", "reasoning"},
		"additionalProperties": false,
	}
}

func manifestStructuredSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary":          map[string]any{"type": "string"},
			"key_facts":        stringArraySchema(),
			"risks":            stringArraySchema(),
			"open_questions":   stringArraySchema(),
			"recent_learnings": stringArraySchema(),
			"next_actions":     stringArraySchema(),
		},
		"required":             []string{"summary", "key_facts", "risks", "open_questions", "recent_learnings", "next_actions"},
		"additionalProperties": false,
	}
}

func strategicCouncilStructuredSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"recommendation":      map[string]any{"type": "string", "enum": []string{"accelerate", "maintain", "deprioritize", "hold", "pause", "archive"}},
			"confidence":          scoreSchema(),
			"hard_veto":           map[string]any{"type": "boolean"},
			"summary":             map[string]any{"type": "string"},
			"axis_scores":         strategicAxisScoresSchema(),
			"cross_axis_tensions": stringArraySchema(),
			"proposed_actions":    strategicActionsSchema(),
			"reasoning":           strategicReasoningSchema(),
		},
		"required":             []string{"recommendation", "confidence", "hard_veto", "summary", "axis_scores", "cross_axis_tensions", "proposed_actions", "reasoning"},
		"additionalProperties": false,
	}
}

func scoutSignalsSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"novelty":        map[string]any{"type": "string"},
			"tractability":   map[string]any{"type": "string"},
			"impact":         map[string]any{"type": "string"},
			"community":      map[string]any{"type": "string"},
			"strategic_fit":  map[string]any{"type": "string"},
			"document_basis": map[string]any{"type": "string"},
			"notes":          stringArraySchema(),
		},
		"required":             []string{"novelty", "tractability", "impact", "community", "strategic_fit", "document_basis", "notes"},
		"additionalProperties": false,
	}
}

func scoutExplanationSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary":        map[string]any{"type": "string"},
			"why_now":        map[string]any{"type": "string"},
			"biggest_risk":   map[string]any{"type": "string"},
			"next_best_step": map[string]any{"type": "string"},
		},
		"required":             []string{"summary", "why_now", "biggest_risk", "next_best_step"},
		"additionalProperties": false,
	}
}

func reviewDisagreementSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"needs_human_check": map[string]any{"type": "boolean"},
			"axis":              map[string]any{"type": "string"},
			"concerns":          stringArraySchema(),
		},
		"required":             []string{"needs_human_check", "axis", "concerns"},
		"additionalProperties": false,
	}
}

func reviewScoresSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"axis_score":         scoreSchema(),
			"taste_score":        scoreSchema(),
			"taste_confidence":   scoreSchema(),
			"document_readiness": scoreSchema(),
		},
		"required":             []string{"axis_score", "taste_score", "taste_confidence", "document_readiness"},
		"additionalProperties": false,
	}
}

func reviewReasoningSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary":       map[string]any{"type": "string"},
			"main_tradeoff": map[string]any{"type": "string"},
			"checks":        stringArraySchema(),
		},
		"required":             []string{"summary", "main_tradeoff", "checks"},
		"additionalProperties": false,
	}
}

func strategicAxisScoresSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"novelty":          scoreSchema(),
			"pragmatism":       scoreSchema(),
			"bridge_potential": scoreSchema(),
			"skepticism":       scoreSchema(),
			"strategy":         scoreSchema(),
		},
		"required":             []string{"novelty", "pragmatism", "bridge_potential", "skepticism", "strategy"},
		"additionalProperties": false,
	}
}

func strategicActionsSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"portfolio_tier":           map[string]any{"type": "string", "enum": []string{"moonshot", "core", "micro"}},
			"queue_priority":           map[string]any{"type": "integer", "minimum": 0, "maximum": 100},
			"dispatch_policy":          map[string]any{"type": "string", "enum": []string{"eligible", "hold"}},
			"target_budget_cents":      map[string]any{"type": "integer", "minimum": 0},
			"max_parallel_experiments": map[string]any{"type": "integer", "minimum": 0, "maximum": 10},
			"lifecycle_action":         map[string]any{"type": "string", "enum": []string{"none", "pause", "archive", "complete"}},
		},
		"required":             []string{"portfolio_tier", "queue_priority", "dispatch_policy", "target_budget_cents", "max_parallel_experiments", "lifecycle_action"},
		"additionalProperties": false,
	}
}

func strategicReasoningSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary":           map[string]any{"type": "string"},
			"thesis":            map[string]any{"type": "string"},
			"main_tradeoffs":    stringArraySchema(),
			"action_rationale":  map[string]any{"type": "string"},
			"blocking_concerns": stringArraySchema(),
		},
		"required":             []string{"summary", "thesis", "main_tradeoffs", "action_rationale", "blocking_concerns"},
		"additionalProperties": false,
	}
}

func scoreSchema() map[string]any {
	return map[string]any{
		"type":    "number",
		"minimum": 0,
		"maximum": 100,
	}
}

func stringArraySchema() map[string]any {
	return map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "string",
		},
	}
}

func marshalScopeRef(scopeRef map[string]string) string {
	keys := make([]string, 0, len(scopeRef))
	for key := range scopeRef {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", key, scopeRef[key]))
	}
	return strings.Join(parts, ", ")
}

func looseObjectSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": true,
	}
}
