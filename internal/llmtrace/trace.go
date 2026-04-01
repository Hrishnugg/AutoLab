package llmtrace

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Store interface {
	EnsurePromptVersion(context.Context, research.EnsurePromptVersionParams) (research.PromptVersion, error)
	CreateLLMRun(context.Context, research.CreateLLMRunParams) (string, error)
}

func Persist(ctx context.Context, store Store, prompt research.EnsurePromptVersionParams, call *providers.AnalysisCall) (*string, error) {
	if store == nil || call == nil {
		return nil, nil
	}

	promptVersion, err := store.EnsurePromptVersion(ctx, prompt)
	if err != nil {
		return nil, err
	}

	requestPayloadJSON, err := json.Marshal(call.RequestPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal llm request payload: %w", err)
	}
	responsePayloadJSON, err := json.Marshal(call.ResponsePayload)
	if err != nil {
		return nil, fmt.Errorf("marshal llm response payload: %w", err)
	}
	structuredOutputJSON, err := json.Marshal(call.StructuredOutput)
	if err != nil {
		return nil, fmt.Errorf("marshal llm structured output: %w", err)
	}

	var errorValue *string
	if call.Error != "" {
		errorValue = &call.Error
	}

	llmRunID, err := store.CreateLLMRun(ctx, research.CreateLLMRunParams{
		WorkflowRunID:        workflowRunIDPointer(ctx),
		PromptVersionID:      &promptVersion.ID,
		ModelProvider:        call.ModelProvider,
		ModelName:            call.ModelName,
		InputTokens:          call.InputTokens,
		OutputTokens:         call.OutputTokens,
		LatencyMS:            call.LatencyMs,
		RequestPayloadJSON:   requestPayloadJSON,
		ResponsePayloadJSON:  responsePayloadJSON,
		StructuredOutputJSON: structuredOutputJSON,
		Status:               defaultStatus(call.Status),
		Error:                errorValue,
	})
	if err != nil {
		return nil, err
	}

	return &llmRunID, nil
}

func workflowRunIDPointer(ctx context.Context) *string {
	workflowRunID := jobs.WorkflowRunID(ctx)
	if workflowRunID == "" {
		return nil
	}
	return &workflowRunID
}

func defaultStatus(status string) string {
	switch status {
	case "failed", "timed_out":
		return status
	default:
		return "succeeded"
	}
}
