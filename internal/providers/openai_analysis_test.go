package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOpenAIAnalysisProviderAnalyzeResearchItem(t *testing.T) {
	tempDir := t.TempDir()
	pdfPath := filepath.Join(tempDir, "paper.pdf")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4 fake"), 0o644); err != nil {
		t.Fatalf("write temp pdf: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Fatalf("unexpected authorization header %q", got)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if payload["model"] != "gpt-5.4" {
			t.Fatalf("unexpected model %v", payload["model"])
		}
		reasoning := payload["reasoning"].(map[string]any)
		if reasoning["effort"] != "medium" {
			t.Fatalf("unexpected reasoning effort %v", reasoning["effort"])
		}
		if payload["max_output_tokens"] != float64(1500) {
			t.Fatalf("unexpected max_output_tokens %v", payload["max_output_tokens"])
		}

		input := payload["input"].([]any)
		message := input[0].(map[string]any)
		content := message["content"].([]any)
		filePart := content[0].(map[string]any)
		if filePart["type"] != "input_file" {
			t.Fatalf("expected input_file part, got %v", filePart["type"])
		}
		fileData := filePart["file_data"].(string)
		if !strings.HasPrefix(fileData, "data:application/pdf;base64,") {
			t.Fatalf("unexpected file_data prefix %q", fileData)
		}

		format := payload["text"].(map[string]any)["format"].(map[string]any)
		if format["type"] != "json_schema" {
			t.Fatalf("unexpected text format type %v", format["type"])
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("openai-processing-ms", "321")
		_, _ = w.Write([]byte(`{
			"id":"resp_123",
			"model":"gpt-5.4",
			"usage":{"input_tokens":111,"output_tokens":27},
			"output":[
				{
					"type":"message",
					"content":[
						{
							"type":"output_text",
							"text":"{\"scout_key\":\"agents\",\"scout_label\":\"Agents Scout\",\"recommendation\":\"propose\",\"rationale\":\"Strong fit.\",\"relevance_score\":91,\"novelty_score\":82,\"urgency_score\":74,\"bridging_score\":66,\"tractability_score\":80,\"impact_score\":88,\"community_score\":71,\"strategic_fit_score\":90,\"final_score\":84,\"confidence\":79,\"signals\":{\"source\":\"pdf\"},\"explanation\":{\"provider\":\"openai\"}}"
						}
					]
				}
			]
		}`))
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-5.4", 5*time.Second, OpenAIAnalysisPolicy{
		ScoutReasoningEffort:     "medium",
		ArchitectReasoningEffort: "xhigh",
		ReviewerReasoningEffort:  "xhigh",
		ScoutMaxOutputTokens:     1500,
		ArchitectMaxOutputTokens: 8000,
		ReviewerMaxOutputTokens:  3000,
	})
	assessment, err := provider.AnalyzeResearchItem(context.Background(), ScoutAnalysisRequest{
		ResearchItemID:  "item-1",
		Source:          "arxiv",
		Title:           "Agent paper",
		Summary:         "Paper summary",
		Domain:          "ai_ml",
		CanonicalURL:    "https://arxiv.org/abs/1234.5678",
		PDF:             &DocumentAttachment{URI: "file://" + pdfPath, ContentType: "application/pdf"},
		FullTextSnippet: "excerpt",
	})
	if err != nil {
		t.Fatalf("AnalyzeResearchItem returned error: %v", err)
	}
	if assessment.Recommendation != "propose" {
		t.Fatalf("expected propose, got %s", assessment.Recommendation)
	}
	if assessment.Call == nil {
		t.Fatal("expected call metadata")
	}
	if assessment.Call.InputTokens != 111 || assessment.Call.OutputTokens != 27 || assessment.Call.LatencyMs != 321 {
		t.Fatalf("unexpected call metadata: %#v", assessment.Call)
	}
}

func TestOpenAIAnalysisProviderPlanDiscoveryAgenda(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if payload["model"] != "gpt-5.4" {
			t.Fatalf("unexpected model %v", payload["model"])
		}
		if payload["max_output_tokens"] != float64(4096) {
			t.Fatalf("unexpected max_output_tokens %v", payload["max_output_tokens"])
		}
		reasoning := payload["reasoning"].(map[string]any)
		if reasoning["effort"] != "high" {
			t.Fatalf("unexpected reasoning effort %v", reasoning["effort"])
		}

		input := payload["input"].([]any)
		message := input[0].(map[string]any)
		content := message["content"].([]any)
		userPart := content[0].(map[string]any)
		if !strings.Contains(userPart["text"].(string), "Direction key: dir-agent-memory") {
			t.Fatalf("expected direction key in prompt text, got %q", userPart["text"])
		}
		if !strings.Contains(payload["instructions"].(string), DiscoveryAgendaPlannerPromptName) {
			t.Fatalf("expected planner contract name in instructions, got %q", payload["instructions"])
		}

		format := payload["text"].(map[string]any)["format"].(map[string]any)
		if format["type"] != "json_schema" {
			t.Fatalf("unexpected text format type %v", format["type"])
		}
		if format["name"] != "discovery_agenda_plan" {
			t.Fatalf("unexpected schema name %v", format["name"])
		}
		schema := format["schema"].(map[string]any)
		candidatesSchema := schema["properties"].(map[string]any)["candidates"].(map[string]any)
		if candidatesSchema["maxItems"] != float64(8) {
			t.Fatalf("unexpected candidates maxItems %v", candidatesSchema["maxItems"])
		}
		candidateProps := candidatesSchema["items"].(map[string]any)["properties"].(map[string]any)
		noveltyEnum := candidateProps["novelty_class"].(map[string]any)["enum"].([]any)
		if len(noveltyEnum) != 6 {
			t.Fatalf("expected 6 novelty classes, got %d", len(noveltyEnum))
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("openai-processing-ms", "210")
		_, _ = w.Write([]byte(`{
			"id":"resp_plan",
			"model":"gpt-5.4",
			"usage":{"input_tokens":144,"output_tokens":66},
			"output":[
				{
					"type":"message",
					"content":[
						{
							"type":"output_text",
							"text":"{\"summary\":\"Broaden direction coverage with repo, feed, and community follow-ups.\",\"candidates\":[{\"source\":\"github\",\"query\":\"agent memory implementation benchmark\",\"novelty_class\":\"coverage_gap\",\"rationale\":\"Need implementation corroboration.\",\"confidence\":88,\"signal_family\":\"core\",\"preferred_mode\":\"auto\",\"max_results\":6},{\"source\":\"socialnews\",\"query\":\"agent memory benchmark discussion launch\",\"novelty_class\":\"community_signal\",\"rationale\":\"Track early community reaction in shadow mode.\",\"confidence\":63,\"signal_family\":\"social_news\",\"preferred_mode\":\"shadow\",\"max_results\":null}]}"
						}
					]
				}
			]
		}`))
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-5.4", 5*time.Second, OpenAIAnalysisPolicy{
		PlannerReasoningEffort: "high",
		PlannerMaxOutputTokens: 4096,
	})

	result, err := provider.PlanDiscoveryAgenda(context.Background(), DiscoveryAgendaRequest{
		DirectionKey:         "dir-agent-memory",
		Summary:              "Agent memory benchmark direction",
		TopicShard:           "agents",
		CandidateKind:        "paper",
		CandidateSource:      "openalex",
		CandidateTitle:       "Agent memory benchmarks",
		CandidateSummary:     "Benchmark-heavy direction around agent memory quality.",
		MergedRecommendation: "revisit",
		PredictedHorizon:     "near_term",
		StrongestScore:       84,
		StrongestConfidence:  79,
		WatchStatus:          "active",
		MergedCount:          3,
		SupportSources:       []string{"openalex", "github"},
		PriorAgendaSources:   []string{"openalex"},
		EnabledSources:       []string{"github", "openalex", "releasefeeds", "socialnews"},
		BaselineCandidates: []DiscoveryAgendaCandidate{
			{Source: "openalex", Query: "agent memory benchmark"},
		},
	})
	if err != nil {
		t.Fatalf("PlanDiscoveryAgenda returned error: %v", err)
	}
	if result.Summary == "" {
		t.Fatal("expected non-empty summary")
	}
	if len(result.Candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(result.Candidates))
	}
	if result.Candidates[0].Source != "github" {
		t.Fatalf("expected normalized github source, got %q", result.Candidates[0].Source)
	}
	if result.Candidates[0].MaxResults == nil || *result.Candidates[0].MaxResults != 6 {
		t.Fatalf("unexpected max_results %#v", result.Candidates[0].MaxResults)
	}
	if result.Candidates[1].PreferredMode != "shadow" {
		t.Fatalf("expected shadow preferred mode, got %q", result.Candidates[1].PreferredMode)
	}
	if result.Call == nil {
		t.Fatal("expected call metadata")
	}
	if result.Call.InputTokens != 144 || result.Call.OutputTokens != 66 || result.Call.LatencyMs != 210 {
		t.Fatalf("unexpected call metadata %#v", result.Call)
	}
}

func TestOpenAIAnalysisProviderPlanDiscoveryAgendaUsesPlannerDefaults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if payload["max_output_tokens"] != float64(1200) {
			t.Fatalf("expected planner default max_output_tokens 1200, got %v", payload["max_output_tokens"])
		}
		reasoning := payload["reasoning"].(map[string]any)
		if reasoning["effort"] != "low" {
			t.Fatalf("expected planner default low reasoning, got %v", reasoning["effort"])
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"resp_plan_defaults",
			"model":"gpt-5.4",
			"usage":{"input_tokens":50,"output_tokens":20},
			"output":[
				{
					"type":"message",
					"content":[
						{
							"type":"output_text",
							"text":"{\"summary\":\"Use compact planner defaults.\",\"candidates\":[]}"
						}
					]
				}
			]
		}`))
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-5.4", 5*time.Second, OpenAIAnalysisPolicy{})
	_, err := provider.PlanDiscoveryAgenda(context.Background(), DiscoveryAgendaRequest{
		DirectionKey: "dir-defaults",
		Summary:      "Default planner request",
		TopicShard:   "agents",
	})
	if err != nil {
		t.Fatalf("PlanDiscoveryAgenda returned error: %v", err)
	}
}

func TestOpenAIAnalysisProviderPlanDiscoveryAgendaFallsBackToPlannerModelOnTimeout(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}

		model := payload["model"].(string)
		mu.Lock()
		requests = append(requests, model)
		mu.Unlock()

		if model == "gpt-5.4" {
			time.Sleep(40 * time.Millisecond)
			return
		}
		if model != "gpt-5.4-mini" {
			t.Fatalf("unexpected fallback model %q", model)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"resp_plan_fallback",
			"model":"gpt-5.4-mini",
			"usage":{"input_tokens":80,"output_tokens":30},
			"output":[
				{
					"type":"message",
					"content":[
						{
							"type":"output_text",
							"text":"{\"summary\":\"Fallback planner succeeded.\",\"candidates\":[]}"
						}
					]
				}
			]
		}`))
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-5.4", 15*time.Millisecond, OpenAIAnalysisPolicy{})
	result, err := provider.PlanDiscoveryAgenda(context.Background(), DiscoveryAgendaRequest{
		DirectionKey: "dir-timeout-fallback",
		Summary:      "Planner timeout fallback",
		TopicShard:   "agents",
	})
	if err != nil {
		t.Fatalf("PlanDiscoveryAgenda returned error: %v", err)
	}
	if result.Call == nil || result.Call.ModelName != "gpt-5.4-mini" {
		t.Fatalf("expected fallback model call metadata, got %#v", result.Call)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 3 {
		t.Fatalf("expected 3 requests (2 primary retries + 1 fallback), got %d (%v)", len(requests), requests)
	}
	if requests[0] != "gpt-5.4" || requests[1] != "gpt-5.4" || requests[2] != "gpt-5.4-mini" {
		t.Fatalf("unexpected request sequence %v", requests)
	}
}

func TestOpenAIAnalysisProviderAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("bad-key", server.URL, "gpt-5.4", 5*time.Second, OpenAIAnalysisPolicy{
		ScoutReasoningEffort:     "medium",
		ArchitectReasoningEffort: "xhigh",
		ReviewerReasoningEffort:  "xhigh",
		ScoutMaxOutputTokens:     1500,
		ArchitectMaxOutputTokens: 8000,
		ReviewerMaxOutputTokens:  3000,
	})
	_, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:    "proposal-1",
		ProposalTitle: "Proposal",
		PrimaryAxis:   "feasibility",
	})
	if err == nil || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("expected api key error, got %v", err)
	}
	call := AnalysisCallFromError(err)
	if call == nil {
		t.Fatal("expected api error to carry analysis call")
	}
	if call.Status != "failed" {
		t.Fatalf("expected failed call status, got %q", call.Status)
	}
	if call.Error != "invalid api key" {
		t.Fatalf("expected invalid api key in call, got %q", call.Error)
	}
	if call.ModelProvider != "openai" {
		t.Fatalf("expected openai provider, got %q", call.ModelProvider)
	}
}

func TestOpenAIAnalysisProviderTransportErrorCarriesAnalysisCall(t *testing.T) {
	provider := NewOpenAIAnalysisProvider("test-key", "http://127.0.0.1:1", "gpt-5.4", 200*time.Millisecond, OpenAIAnalysisPolicy{
		ScoutReasoningEffort: "medium",
		ScoutMaxOutputTokens: 1200,
	})

	_, err := provider.AnalyzeResearchItem(context.Background(), ScoutAnalysisRequest{
		ResearchItemID: "item-1",
		Source:         "openalex",
		Title:          "Trace transport failure",
		Summary:        "This request should fail before any response is returned.",
	})
	if err == nil {
		t.Fatal("expected transport error")
	}
	call := AnalysisCallFromError(err)
	if call == nil {
		t.Fatal("expected transport error to carry analysis call")
	}
	if call.Status != "failed" {
		t.Fatalf("expected failed call status, got %q", call.Status)
	}
	if !strings.Contains(call.Error, "openai request failed") {
		t.Fatalf("expected wrapped transport error, got %q", call.Error)
	}
	if call.RequestPayload == nil || call.RequestPayload["model"] != "gpt-5.4" {
		t.Fatalf("expected request payload to be captured, got %#v", call.RequestPayload)
	}
}

func TestOpenAIAnalysisProviderSkipsReasoningForNonGPT5Models(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if _, ok := payload["reasoning"]; ok {
			t.Fatal("did not expect reasoning block for non-gpt-5 model")
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"resp_123",
			"model":"gpt-4o-mini",
			"usage":{"input_tokens":11,"output_tokens":7},
			"output":[
				{
					"type":"message",
					"content":[
						{
							"type":"output_text",
							"text":"{\"recommendation\":\"approve\",\"axis_score\":82,\"summary\":\"Looks good.\",\"checks\":[\"ok\"],\"disagreement_flags\":{\"needs_human_check\":false},\"scores\":{\"axis_score\":82},\"reasoning\":{\"provider\":\"openai\"}}"
						}
					]
				}
			]
		}`))
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-4o-mini", 5*time.Second, OpenAIAnalysisPolicy{
		ScoutReasoningEffort:     "medium",
		ArchitectReasoningEffort: "xhigh",
		ReviewerReasoningEffort:  "xhigh",
		ScoutMaxOutputTokens:     1500,
		ArchitectMaxOutputTokens: 8000,
		ReviewerMaxOutputTokens:  3000,
	})
	_, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:    "proposal-1",
		ProposalTitle: "Proposal",
		PrimaryAxis:   "feasibility",
	})
	if err != nil {
		t.Fatalf("ReviewProposal returned error: %v", err)
	}
}

func TestOpenAIAnalysisProviderUsesRoleSpecificPolicy(t *testing.T) {
	call := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call++
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}

		reasoning := payload["reasoning"].(map[string]any)["effort"]
		maxTokens := payload["max_output_tokens"]

		switch call {
		case 1:
			if reasoning != "none" || maxTokens != float64(700) {
				t.Fatalf("scout policy mismatch reasoning=%v max_tokens=%v", reasoning, maxTokens)
			}
			_, _ = w.Write([]byte(`{
				"id":"resp_1",
				"model":"gpt-5.4",
				"usage":{"input_tokens":10,"output_tokens":10},
				"output":[{"type":"message","content":[{"type":"output_text","text":"{\"scout_key\":\"agents\",\"scout_label\":\"Agents Scout\",\"recommendation\":\"watch\",\"rationale\":\"ok\",\"relevance_score\":40,\"novelty_score\":40,\"urgency_score\":40,\"bridging_score\":40,\"tractability_score\":40,\"impact_score\":40,\"community_score\":40,\"strategic_fit_score\":40,\"final_score\":40,\"confidence\":60,\"signals\":{\"novelty\":\"n\",\"tractability\":\"t\",\"impact\":\"i\",\"community\":\"c\",\"strategic_fit\":\"s\",\"document_basis\":\"abstract\",\"notes\":[]},\"explanation\":{\"summary\":\"s\",\"why_now\":\"w\",\"biggest_risk\":\"r\",\"next_best_step\":\"n\"}}"}]}]
			}`))
		case 2:
			if reasoning != "high" || maxTokens != float64(4500) {
				t.Fatalf("architect policy mismatch reasoning=%v max_tokens=%v", reasoning, maxTokens)
			}
			_, _ = w.Write([]byte(`{
				"id":"resp_2",
				"model":"gpt-5.4",
				"usage":{"input_tokens":10,"output_tokens":10},
				"output":[{"type":"message","content":[{"type":"output_text","text":"{\"thread_title\":\"t\",\"thread_goal\":\"g\",\"proposal_title\":\"p\",\"proposal_summary\":\"s\",\"hypothesis\":\"h\",\"execution_phases\":[],\"inputs\":[],\"baselines\":[],\"evaluation_axes\":[],\"deliverables\":[],\"success_criteria\":[],\"compute_tier\":\"small\",\"expected_runtime\":\"30m\",\"gpu_class\":\"cpu\",\"risks\":[]}"}]}]
			}`))
		case 3:
			if reasoning != "xhigh" || maxTokens != float64(2500) {
				t.Fatalf("reviewer policy mismatch reasoning=%v max_tokens=%v", reasoning, maxTokens)
			}
			_, _ = w.Write([]byte(`{
				"id":"resp_3",
				"model":"gpt-5.4",
				"usage":{"input_tokens":10,"output_tokens":10},
				"output":[{"type":"message","content":[{"type":"output_text","text":"{\"recommendation\":\"approve\",\"axis_score\":90,\"summary\":\"ok\",\"checks\":[],\"disagreement_flags\":{\"needs_human_check\":false,\"axis\":\"feasibility\",\"concerns\":[]},\"scores\":{\"axis_score\":90,\"taste_score\":70,\"taste_confidence\":80,\"document_readiness\":90},\"reasoning\":{\"summary\":\"ok\",\"main_tradeoff\":\"none\",\"checks\":[]}}"}]}]
			}`))
		default:
			t.Fatalf("unexpected call %d", call)
		}
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-5.4", 5*time.Second, OpenAIAnalysisPolicy{
		ScoutReasoningEffort:     "none",
		ArchitectReasoningEffort: "high",
		ReviewerReasoningEffort:  "xhigh",
		ScoutMaxOutputTokens:     700,
		ArchitectMaxOutputTokens: 4500,
		ReviewerMaxOutputTokens:  2500,
	})

	if _, err := provider.AnalyzeResearchItem(context.Background(), ScoutAnalysisRequest{
		ResearchItemID: "item-1",
		Source:         "arxiv",
		Title:          "Scout title",
		Summary:        "Scout summary",
	}); err != nil {
		t.Fatalf("AnalyzeResearchItem returned error: %v", err)
	}

	if _, err := provider.DraftProposal(context.Background(), ProposalDraftRequest{
		ResearchItemID: "item-1",
		Title:          "Proposal title",
		Summary:        "Proposal summary",
	}); err != nil {
		t.Fatalf("DraftProposal returned error: %v", err)
	}

	if _, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:    "proposal-1",
		ProposalTitle: "Proposal title",
		PrimaryAxis:   "feasibility",
	}); err != nil {
		t.Fatalf("ReviewProposal returned error: %v", err)
	}

	if call != 3 {
		t.Fatalf("expected 3 calls, got %d", call)
	}
}

func TestOpenAIAnalysisProviderRetriesIncompleteWithoutTokenCap(t *testing.T) {
	call := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call++
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}

		switch call {
		case 1:
			if payload["max_output_tokens"] != float64(2500) {
				t.Fatalf("expected first request to include max_output_tokens, got %v", payload["max_output_tokens"])
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"id":"resp_incomplete",
				"model":"gpt-5.4",
				"status":"incomplete",
				"usage":{"input_tokens":10,"output_tokens":2500},
				"output":[]
			}`))
		case 2:
			if _, ok := payload["max_output_tokens"]; ok {
				t.Fatalf("did not expect retry request to include max_output_tokens")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"id":"resp_retry",
				"model":"gpt-5.4",
				"usage":{"input_tokens":12,"output_tokens":32},
				"output":[{"type":"message","content":[{"type":"output_text","text":"{\"recommendation\":\"approve\",\"axis_score\":90,\"summary\":\"ok\",\"checks\":[],\"disagreement_flags\":{\"needs_human_check\":false,\"axis\":\"feasibility\",\"concerns\":[]},\"scores\":{\"axis_score\":90},\"reasoning\":{\"summary\":\"ok\"}}"}]}]
			}`))
		default:
			t.Fatalf("unexpected call %d", call)
		}
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-5.4", 5*time.Second, OpenAIAnalysisPolicy{
		ReviewerReasoningEffort: "medium",
		ReviewerMaxOutputTokens: 2500,
	})

	result, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:    "proposal-1",
		ProposalTitle: "Proposal title",
		PrimaryAxis:   "feasibility",
	})
	if err != nil {
		t.Fatalf("ReviewProposal returned error: %v", err)
	}
	if result.Recommendation != "approve" {
		t.Fatalf("expected approve after retry, got %s", result.Recommendation)
	}
	if call != 2 {
		t.Fatalf("expected 2 calls, got %d", call)
	}
}
