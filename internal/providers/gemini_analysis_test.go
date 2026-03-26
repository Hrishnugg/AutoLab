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

func TestGeminiAnalysisProviderReviewProposal(t *testing.T) {
	tempDir := t.TempDir()
	pdfPath := filepath.Join(tempDir, "paper.pdf")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4 fake"), 0o644); err != nil {
		t.Fatalf("write temp pdf: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/models/gemini-2.5-pro:generateContent") {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("key"); got != "test-key" {
			t.Fatalf("unexpected api key %q", got)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		generationConfig := payload["generationConfig"].(map[string]any)
		if generationConfig["responseMimeType"] != "application/json" {
			t.Fatalf("unexpected response mime %v", generationConfig["responseMimeType"])
		}
		if generationConfig["responseSchema"] == nil {
			t.Fatal("expected response schema")
		}
		schema := generationConfig["responseSchema"].(map[string]any)
		if _, ok := schema["additionalProperties"]; ok {
			t.Fatal("did not expect additionalProperties at schema root")
		}
		properties := schema["properties"].(map[string]any)
		disagreement := properties["disagreement_flags"].(map[string]any)
		if _, ok := disagreement["additionalProperties"]; ok {
			t.Fatal("did not expect nested additionalProperties in gemini schema")
		}

		contents := payload["contents"].([]any)
		parts := contents[0].(map[string]any)["parts"].([]any)
		inlineData := parts[0].(map[string]any)["inlineData"].(map[string]any)
		if inlineData["mimeType"] != "application/pdf" {
			t.Fatalf("unexpected mime type %v", inlineData["mimeType"])
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates":[
				{
					"content":{
						"parts":[
							{"text":"{\"recommendation\":\"reject\",\"axis_score\":41,\"summary\":\"Gemini rejects.\",\"checks\":[\"budget too high\"],\"disagreement_flags\":{\"needs_human_check\":true},\"scores\":{\"confidence\":41},\"reasoning\":{\"provider\":\"gemini\"}}"}
						]
					}
				}
			],
			"usageMetadata":{"promptTokenCount":95,"candidatesTokenCount":31}
		}`))
	}))
	defer server.Close()

	provider := NewGeminiAnalysisProvider("test-key", server.URL, "gemini-2.5-pro", 5*time.Second, GeminiAnalysisPolicy{
		ThinkingLevel:   "high",
		ThinkingBudget:  2048,
		MaxOutputTokens: 2800,
	})
	result, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:        "proposal-1",
		ProposalTitle:     "Proposal",
		ReviewerRole:      "resource_governor",
		PrimaryAxis:       "resource_allocation",
		DeliberationStage: "council_round_2",
		PDF:               &DocumentAttachment{URI: "file://" + pdfPath, ContentType: "application/pdf"},
	})
	if err != nil {
		t.Fatalf("ReviewProposal returned error: %v", err)
	}
	if result.Recommendation != "reject" {
		t.Fatalf("expected reject, got %q", result.Recommendation)
	}
	if result.Call == nil || result.Call.InputTokens != 95 || result.Call.OutputTokens != 31 {
		t.Fatalf("unexpected call metadata: %#v", result.Call)
	}
}
