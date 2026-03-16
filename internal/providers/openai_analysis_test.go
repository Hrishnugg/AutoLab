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

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-5.4", "medium", 5*time.Second)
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

func TestOpenAIAnalysisProviderAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	defer server.Close()

	provider := NewOpenAIAnalysisProvider("bad-key", server.URL, "gpt-5.4", "none", 5*time.Second)
	_, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:    "proposal-1",
		ProposalTitle: "Proposal",
		PrimaryAxis:   "feasibility",
	})
	if err == nil || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("expected api key error, got %v", err)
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

	provider := NewOpenAIAnalysisProvider("test-key", server.URL, "gpt-4o-mini", "high", 5*time.Second)
	_, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:    "proposal-1",
		ProposalTitle: "Proposal",
		PrimaryAxis:   "feasibility",
	})
	if err != nil {
		t.Fatalf("ReviewProposal returned error: %v", err)
	}
}
