package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAnthropicAnalysisProviderReviewProposal(t *testing.T) {
	tempDir := t.TempDir()
	pdfPath := filepath.Join(tempDir, "paper.pdf")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4 fake"), 0o644); err != nil {
		t.Fatalf("write temp pdf: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/messages" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("x-api-key"); got != "test-key" {
			t.Fatalf("unexpected x-api-key %q", got)
		}
		if got := r.Header.Get("anthropic-version"); got != "2023-06-01" {
			t.Fatalf("unexpected anthropic-version %q", got)
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}

		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if payload["model"] != "claude-sonnet-4-5" {
			t.Fatalf("unexpected model %v", payload["model"])
		}
		if payload["max_tokens"] != float64(3200) {
			t.Fatalf("unexpected max_tokens %v", payload["max_tokens"])
		}

		outputConfig := payload["output_config"].(map[string]any)
		format := outputConfig["format"].(map[string]any)
		if format["type"] != "json_schema" {
			t.Fatalf("unexpected format type %v", format["type"])
		}
		schema := format["schema"].(map[string]any)
		properties := schema["properties"].(map[string]any)
		axisScore := properties["axis_score"].(map[string]any)
		if _, ok := axisScore["minimum"]; ok {
			t.Fatal("did not expect minimum in anthropic schema")
		}
		if _, ok := axisScore["maximum"]; ok {
			t.Fatal("did not expect maximum in anthropic schema")
		}

		messages := payload["messages"].([]any)
		content := messages[0].(map[string]any)["content"].([]any)
		document := content[0].(map[string]any)
		if document["type"] != "document" {
			t.Fatalf("unexpected content type %v", document["type"])
		}
		source := document["source"].(map[string]any)
		if source["type"] != "base64" {
			t.Fatalf("unexpected source type %v", source["type"])
		}
		if source["media_type"] != "application/pdf" {
			t.Fatalf("unexpected media type %v", source["media_type"])
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"msg_123",
			"model":"claude-sonnet-4-5",
			"usage":{"input_tokens":87,"output_tokens":22},
			"content":[
				{"type":"text","text":"{\"recommendation\":\"approve\",\"axis_score\":84,\"summary\":\"Anthropic approves.\",\"checks\":[\"risk reviewed\"],\"disagreement_flags\":{\"needs_human_check\":false},\"scores\":{\"confidence\":84},\"reasoning\":{\"provider\":\"anthropic\"}}"}
			]
		}`))
	}))
	defer server.Close()

	provider := NewAnthropicAnalysisProvider("test-key", server.URL, "claude-sonnet-4-5", 5*time.Second, AnthropicAnalysisPolicy{
		ThinkingType:    "adaptive",
		ThinkingBudget:  1024,
		MaxOutputTokens: 3200,
	})
	result, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:        "proposal-1",
		ProposalTitle:     "Proposal",
		ReviewerRole:      "contrarian_councilor",
		PrimaryAxis:       "failure_modes",
		DeliberationStage: "council_round_1",
		PDF:               &DocumentAttachment{URI: "file://" + pdfPath, ContentType: "application/pdf"},
	})
	if err != nil {
		t.Fatalf("ReviewProposal returned error: %v", err)
	}
	if result.Recommendation != "approve" {
		t.Fatalf("expected approve, got %q", result.Recommendation)
	}
	if result.Call == nil || result.Call.InputTokens != 87 || result.Call.OutputTokens != 22 {
		t.Fatalf("unexpected call metadata: %#v", result.Call)
	}
}
