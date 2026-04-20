package opencode

import (
	"context"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestIngestAssistantMessagesFlushOncePerIdle(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	workflowRun, err := db.Store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind: "engineer_iteration",
		TargetKind:   "experiment",
		TargetID:     &experiment.ID,
	})
	if err != nil {
		t.Fatalf("create workflow run: %v", err)
	}
	promptVersion, err := db.Store.EnsurePromptVersion(ctx, PromptVersionParams("build"))
	if err != nil {
		t.Fatalf("ensure engineer prompt version: %v", err)
	}
	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		WorkflowRunID:   &workflowRun.ID,
		IterationNumber: 1,
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}

	ingest := NewIngest(nil, db.Store)
	ref := IterationRef{
		SessionID:         session.ID,
		IterationID:       iteration.ID,
		WorkflowRunID:     &workflowRun.ID,
		PromptVersionID:   &promptVersion.ID,
		OpencodeSessionID: "ses-1",
	}

	firstUpdate := Event{
		Type:       "message.updated",
		Properties: []byte(`{"info":{"id":"msg-1","role":"assistant","sessionID":"ses-1","providerID":"anthropic","modelID":"claude-sonnet-4-6","mode":"build","tokens":{"input":10,"output":20},"cost":0.01,"time":{"created":1,"completed":1.5}}}`),
	}
	secondUpdate := Event{
		Type:       "message.updated",
		Properties: []byte(`{"info":{"id":"msg-1","role":"assistant","sessionID":"ses-1","providerID":"anthropic","modelID":"claude-sonnet-4-6","mode":"build","tokens":{"input":11,"output":22},"cost":0.02,"time":{"created":1,"completed":2}}}`),
	}
	idle := Event{
		Type:       "session.idle",
		Properties: []byte(`{"sessionID":"ses-1"}`),
	}

	if err := ingest.Handle(ctx, firstUpdate, ref); err != nil {
		t.Fatalf("handle first message.updated: %v", err)
	}
	if err := ingest.Handle(ctx, secondUpdate, ref); err != nil {
		t.Fatalf("handle second message.updated: %v", err)
	}
	if err := ingest.Handle(ctx, idle, ref); err != nil {
		t.Fatalf("handle session.idle: %v", err)
	}

	runs, _, err := db.Store.ListLLMRuns(ctx, research.ListLLMRunsParams{Limit: 10})
	if err != nil {
		t.Fatalf("list llm runs: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected 1 llm run after idle flush, got %d", len(runs))
	}
	if runs[0].InputTokens != 11 || runs[0].OutputTokens != 22 {
		t.Fatalf("expected latest assistant snapshot to persist, got %+v", runs[0])
	}

	gotSession, ok, err := db.Store.GetEngineerSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("get engineer session: %v", err)
	}
	if !ok {
		t.Fatal("expected engineer session to exist")
	}
	if gotSession.TotalTokensIn != 11 || gotSession.TotalTokensOut != 22 || gotSession.TotalCostCents != 2 {
		t.Fatalf("unexpected engineer session rollup: %+v", gotSession)
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations: %v", err)
	}
	if len(iterations) != 1 {
		t.Fatalf("expected 1 engineer iteration, got %d", len(iterations))
	}
	if iterations[0].TokensIn != 11 || iterations[0].TokensOut != 22 || iterations[0].CostCents != 2 || iterations[0].TurnCount != 1 {
		t.Fatalf("unexpected engineer iteration rollup: %+v", iterations[0])
	}
}

func TestIngestToolPartsDoNotDoubleCountTerminalTransitions(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}

	ingest := NewIngest(nil, db.Store)
	ref := IterationRef{
		SessionID:         session.ID,
		IterationID:       iteration.ID,
		OpencodeSessionID: "ses-1",
	}
	event := Event{
		Type:       "message.part.updated",
		Properties: []byte(`{"part":{"id":"part-1","messageID":"msg-1","sessionID":"ses-1","type":"tool","tool":"bash","state":{"status":"completed","input":{"command":"pytest -q"},"output":"ok\n","time":{"start":1,"end":2}}}}`),
	}

	if err := ingest.Handle(ctx, event, ref); err != nil {
		t.Fatalf("handle first tool event: %v", err)
	}
	if err := ingest.Handle(ctx, event, ref); err != nil {
		t.Fatalf("handle repeated tool event: %v", err)
	}

	calls, err := db.Store.ListEngineerToolCallsByIteration(ctx, iteration.ID, 10)
	if err != nil {
		t.Fatalf("list engineer tool calls: %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected 1 engineer tool call row, got %d", len(calls))
	}
	if calls[0].ToolSource != "builtin" || calls[0].Status != "completed" {
		t.Fatalf("unexpected engineer tool call row: %+v", calls[0])
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations: %v", err)
	}
	if len(iterations) != 1 || iterations[0].ToolCallCount != 1 {
		t.Fatalf("expected tool call count to increment once, got %+v", iterations)
	}
}

func TestIngestIgnoresWrongSessionAndMalformedPayloads(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}

	ingest := NewIngest(nil, db.Store)
	ref := IterationRef{
		SessionID:         session.ID,
		IterationID:       iteration.ID,
		OpencodeSessionID: "ses-1",
	}

	if err := ingest.Handle(ctx, Event{
		Type:       "message.updated",
		Properties: []byte(`{not-json}`),
	}, ref); err != nil {
		t.Fatalf("expected malformed assistant payload to be ignored, got %v", err)
	}
	if err := ingest.Handle(ctx, Event{
		Type:       "message.part.updated",
		Properties: []byte(`{"part":{"id":"part-1","messageID":"msg-1","sessionID":"ses-2","type":"tool","tool":"bash","state":{"status":"completed"}}}`),
	}, ref); err != nil {
		t.Fatalf("expected wrong-session tool event to be ignored, got %v", err)
	}

	calls, err := db.Store.ListEngineerToolCallsByIteration(ctx, iteration.ID, 10)
	if err != nil {
		t.Fatalf("list engineer tool calls: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("expected no persisted tool calls, got %+v", calls)
	}
}
