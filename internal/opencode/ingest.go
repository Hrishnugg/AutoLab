package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

const maxToolOutputBytes = 16 * 1024

type IterationRef struct {
	SessionID         string
	IterationID       string
	WorkflowRunID     *string
	PromptVersionID   *string
	OpencodeSessionID string
}

type Ingest struct {
	logger   *slog.Logger
	research *research.Store

	mu                sync.Mutex
	assistantMessages map[string]assistantMessageSnapshot
}

type assistantMessageSnapshot struct {
	MessageID    string
	SessionID    string
	ProviderID   string
	ModelID      string
	Mode         string
	CostDollars  float64
	InputTokens  float64
	OutputTokens float64
	CreatedAt    float64
	CompletedAt  float64
	Raw          json.RawMessage
}

type messageUpdatedPayload struct {
	Info struct {
		ID         string  `json:"id"`
		Role       string  `json:"role"`
		SessionID  string  `json:"sessionID"`
		ProviderID string  `json:"providerID"`
		ModelID    string  `json:"modelID"`
		Mode       string  `json:"mode"`
		Cost       float64 `json:"cost"`
		Tokens     struct {
			Input  float64 `json:"input"`
			Output float64 `json:"output"`
		} `json:"tokens"`
		Time struct {
			Created   float64 `json:"created"`
			Completed float64 `json:"completed"`
		} `json:"time"`
	} `json:"info"`
}

type sessionIdlePayload struct {
	SessionID string `json:"sessionID"`
}

type partUpdatedPayload struct {
	Part struct {
		ID        string          `json:"id"`
		MessageID string          `json:"messageID"`
		SessionID string          `json:"sessionID"`
		Type      string          `json:"type"`
		Tool      string          `json:"tool"`
		State     json.RawMessage `json:"state"`
	} `json:"part"`
}

type toolStatePayload struct {
	Status string          `json:"status"`
	Input  json.RawMessage `json:"input"`
	Output string          `json:"output"`
	Error  string          `json:"error"`
	Time   struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
	} `json:"time"`
}

func NewIngest(logger *slog.Logger, store *research.Store) *Ingest {
	if logger == nil {
		logger = slog.Default()
	}
	return &Ingest{
		logger:            logger,
		research:          store,
		assistantMessages: make(map[string]assistantMessageSnapshot),
	}
}

func (i *Ingest) Handle(ctx context.Context, event Event, ref IterationRef) error {
	switch event.Type {
	case "message.updated":
		return i.handleMessageUpdated(event, ref)
	case "message.part.updated":
		return i.handlePartUpdated(ctx, event, ref)
	case "session.idle":
		return i.handleSessionIdle(ctx, event, ref)
	case "server.connected", "session.created", "session.updated", "session.deleted", "session.error", "permission.updated", "permission.replied", "file.edited", "todo.updated":
		return nil
	default:
		return nil
	}
}

func (i *Ingest) handleMessageUpdated(event Event, ref IterationRef) error {
	var payload messageUpdatedPayload
	if err := json.Unmarshal(event.Properties, &payload); err != nil {
		return nil
	}
	if !strings.EqualFold(payload.Info.Role, "assistant") {
		return nil
	}
	if strings.TrimSpace(payload.Info.SessionID) != strings.TrimSpace(ref.OpencodeSessionID) {
		return nil
	}

	i.mu.Lock()
	i.assistantMessages[payload.Info.ID] = assistantMessageSnapshot{
		MessageID:    payload.Info.ID,
		SessionID:    payload.Info.SessionID,
		ProviderID:   payload.Info.ProviderID,
		ModelID:      payload.Info.ModelID,
		Mode:         payload.Info.Mode,
		CostDollars:  payload.Info.Cost,
		InputTokens:  payload.Info.Tokens.Input,
		OutputTokens: payload.Info.Tokens.Output,
		CreatedAt:    payload.Info.Time.Created,
		CompletedAt:  payload.Info.Time.Completed,
		Raw:          append(json.RawMessage(nil), event.Properties...),
	}
	i.mu.Unlock()
	return nil
}

func (i *Ingest) handleSessionIdle(ctx context.Context, event Event, ref IterationRef) error {
	var payload sessionIdlePayload
	if err := json.Unmarshal(event.Properties, &payload); err != nil {
		return nil
	}
	if strings.TrimSpace(payload.SessionID) != strings.TrimSpace(ref.OpencodeSessionID) {
		return nil
	}
	if strings.TrimSpace(ref.SessionID) == "" || strings.TrimSpace(ref.IterationID) == "" || strings.TrimSpace(ref.OpencodeSessionID) == "" {
		return fmt.Errorf("opencode ingest: session_id, iteration_id, and opencode_session_id are required")
	}
	if ref.WorkflowRunID == nil || strings.TrimSpace(*ref.WorkflowRunID) == "" {
		return fmt.Errorf("opencode ingest: workflow_run_id is required for assistant-turn persistence")
	}
	if ref.PromptVersionID == nil || strings.TrimSpace(*ref.PromptVersionID) == "" {
		return fmt.Errorf("opencode ingest: prompt_version_id is required for assistant-turn persistence")
	}

	i.mu.Lock()
	snapshots := make([]assistantMessageSnapshot, 0, len(i.assistantMessages))
	for _, snapshot := range i.assistantMessages {
		if strings.TrimSpace(snapshot.SessionID) == strings.TrimSpace(ref.OpencodeSessionID) {
			snapshots = append(snapshots, snapshot)
		}
	}
	i.mu.Unlock()

	sort.Slice(snapshots, func(a, b int) bool {
		if snapshots[a].CreatedAt == snapshots[b].CreatedAt {
			return snapshots[a].MessageID < snapshots[b].MessageID
		}
		return snapshots[a].CreatedAt < snapshots[b].CreatedAt
	})

	for _, snapshot := range snapshots {
		if err := i.flushAssistantMessage(ctx, snapshot, ref); err != nil {
			return err
		}
	}

	i.mu.Lock()
	for _, snapshot := range snapshots {
		delete(i.assistantMessages, snapshot.MessageID)
	}
	i.mu.Unlock()
	return nil
}

func (i *Ingest) flushAssistantMessage(ctx context.Context, snapshot assistantMessageSnapshot, ref IterationRef) error {
	latencyMS := 0
	if snapshot.CompletedAt > 0 && snapshot.CompletedAt >= snapshot.CreatedAt {
		latencyMS = int(math.Round((snapshot.CompletedAt - snapshot.CreatedAt) * 1000))
	}

	requestPayload, err := json.Marshal(map[string]any{
		"opencode_message_id": snapshot.MessageID,
		"opencode_session_id": snapshot.SessionID,
		"mode":                snapshot.Mode,
	})
	if err != nil {
		return fmt.Errorf("marshal opencode request payload: %w", err)
	}

	if _, err := i.research.CreateLLMRun(ctx, research.CreateLLMRunParams{
		WorkflowRunID:        ref.WorkflowRunID,
		PromptVersionID:      ref.PromptVersionID,
		ModelProvider:        strings.TrimSpace(snapshot.ProviderID),
		ModelName:            strings.TrimSpace(snapshot.ModelID),
		InputTokens:          int(math.Round(snapshot.InputTokens)),
		OutputTokens:         int(math.Round(snapshot.OutputTokens)),
		LatencyMS:            latencyMS,
		RequestPayloadJSON:   requestPayload,
		ResponsePayloadJSON:  snapshot.Raw,
		StructuredOutputJSON: json.RawMessage(`{}`),
		Status:               "succeeded",
	}); err != nil {
		return fmt.Errorf("persist opencode llm run: %w", err)
	}

	costCents := int64(math.Round(snapshot.CostDollars * 100))
	if err := i.research.AddEngineerSessionUsage(ctx, research.AddEngineerSessionUsageParams{
		ID:        ref.SessionID,
		TokensIn:  int64(math.Round(snapshot.InputTokens)),
		TokensOut: int64(math.Round(snapshot.OutputTokens)),
		CostCents: costCents,
	}); err != nil {
		return fmt.Errorf("roll up engineer session usage: %w", err)
	}
	if err := i.research.AddEngineerIterationUsage(ctx, research.AddEngineerIterationUsageParams{
		ID:        ref.IterationID,
		TokensIn:  int64(math.Round(snapshot.InputTokens)),
		TokensOut: int64(math.Round(snapshot.OutputTokens)),
		CostCents: costCents,
		TurnCount: 1,
	}); err != nil {
		return fmt.Errorf("roll up engineer iteration usage: %w", err)
	}
	return nil
}

func (i *Ingest) handlePartUpdated(ctx context.Context, event Event, ref IterationRef) error {
	var payload partUpdatedPayload
	if err := json.Unmarshal(event.Properties, &payload); err != nil {
		return nil
	}
	if payload.Part.Type != "tool" {
		return nil
	}
	if strings.TrimSpace(payload.Part.SessionID) != strings.TrimSpace(ref.OpencodeSessionID) {
		return nil
	}
	if strings.TrimSpace(ref.IterationID) == "" {
		return fmt.Errorf("opencode ingest: iteration_id is required for tool call persistence")
	}

	var state toolStatePayload
	if err := json.Unmarshal(payload.Part.State, &state); err != nil {
		return nil
	}
	if strings.TrimSpace(state.Status) == "" {
		return nil
	}

	var startedAt *time.Time
	if state.Time.Start > 0 {
		value := unixFloatToTime(state.Time.Start)
		startedAt = &value
	}
	var finishedAt *time.Time
	if state.Time.End > 0 {
		value := unixFloatToTime(state.Time.End)
		finishedAt = &value
	}

	durationMS := 0
	if state.Time.Start > 0 && state.Time.End >= state.Time.Start {
		durationMS = int(math.Round((state.Time.End - state.Time.Start) * 1000))
	}

	output := state.Output
	outputBytesTotal := int64(len(output))
	if outputBytesTotal > maxToolOutputBytes {
		output = output[:maxToolOutputBytes]
	}

	call, firstTerminal, err := i.research.UpsertEngineerToolCall(ctx, research.UpsertEngineerToolCallParams{
		IterationID:       ref.IterationID,
		OpencodeMessageID: payload.Part.MessageID,
		OpencodePartID:    payload.Part.ID,
		ToolName:          payload.Part.Tool,
		ToolSource:        toolSourceForName(payload.Part.Tool),
		Status:            state.Status,
		InputJSON:         state.Input,
		OutputTruncated:   output,
		OutputBytesTotal:  outputBytesTotal,
		ErrorMessage:      state.Error,
		DurationMS:        durationMS,
		StartedAt:         startedAt,
		FinishedAt:        finishedAt,
	})
	if err != nil {
		return fmt.Errorf("persist engineer tool call: %w", err)
	}
	if firstTerminal {
		if err := i.research.IncrementEngineerIterationToolCallCount(ctx, ref.IterationID); err != nil {
			return fmt.Errorf("increment engineer iteration tool call count: %w", err)
		}
	}
	if i.logger != nil {
		i.logger.Debug("persisted engineer tool call", "tool", call.ToolName, "status", call.Status, "iteration_id", call.IterationID)
	}
	return nil
}

func unixFloatToTime(value float64) time.Time {
	seconds, frac := math.Modf(value)
	return time.Unix(int64(seconds), int64(frac*float64(time.Second))).UTC()
}

func toolSourceForName(name string) string {
	name = strings.TrimSpace(name)
	switch {
	case strings.HasPrefix(name, "autolab_"):
		return "mcp_autolab"
	case name == "" || isBuiltinToolName(name):
		return "builtin"
	default:
		return "mcp_other"
	}
}

func isBuiltinToolName(name string) bool {
	switch strings.TrimSpace(name) {
	case "bash", "read", "write", "edit", "glob", "grep", "webfetch", "websearch", "todowrite":
		return true
	default:
		return false
	}
}
