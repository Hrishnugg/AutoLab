package llmtrace

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type stubStore struct {
	promptVersionParams research.EnsurePromptVersionParams
	createParams        research.CreateLLMRunParams
}

func (s *stubStore) EnsurePromptVersion(_ context.Context, params research.EnsurePromptVersionParams) (research.PromptVersion, error) {
	s.promptVersionParams = params
	return research.PromptVersion{ID: "prompt-1", Name: params.Name, Role: params.Role, Version: params.Version, Status: params.Status}, nil
}

func (s *stubStore) CreateLLMRun(_ context.Context, params research.CreateLLMRunParams) (string, error) {
	s.createParams = params
	return "llm-run-1", nil
}

func TestPersistCapturesWorkflowRunID(t *testing.T) {
	store := &stubStore{}
	ctx := jobs.WithWorkflowRunID(context.Background(), "workflow-123")

	llmRunID, err := Persist(ctx, store, research.EnsurePromptVersionParams{
		Name:    "taste-historical-analysis",
		Role:    "scout",
		Version: "v1",
		Status:  "active",
	}, &providers.AnalysisCall{
		ModelProvider:    "openai",
		ModelName:        "gpt-5.4",
		InputTokens:      120,
		OutputTokens:     45,
		LatencyMs:        890,
		RequestPayload:   map[string]any{"title": "Trace me"},
		ResponsePayload:  map[string]any{"id": "resp_123"},
		StructuredOutput: map[string]any{"final_score": 72.4},
		Status:           "succeeded",
	})
	if err != nil {
		t.Fatalf("persist trace: %v", err)
	}
	if llmRunID == nil || *llmRunID != "llm-run-1" {
		t.Fatalf("expected llm run id, got %v", llmRunID)
	}
	if store.createParams.WorkflowRunID == nil || *store.createParams.WorkflowRunID != "workflow-123" {
		t.Fatalf("expected workflow run id to be persisted, got %+v", store.createParams.WorkflowRunID)
	}
	if store.createParams.PromptVersionID == nil || *store.createParams.PromptVersionID != "prompt-1" {
		t.Fatalf("expected prompt version id, got %+v", store.createParams.PromptVersionID)
	}

	var requestPayload map[string]any
	if err := json.Unmarshal(store.createParams.RequestPayloadJSON, &requestPayload); err != nil {
		t.Fatalf("unmarshal request payload: %v", err)
	}
	if requestPayload["title"] != "Trace me" {
		t.Fatalf("expected request payload to round-trip, got %+v", requestPayload)
	}
}
