package research_test

import (
	"context"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestEngineerToolCallUpsertLifecycle(t *testing.T) {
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

	startedAt := time.Unix(1710000000, 0).UTC()
	call, firstTerminal, err := db.Store.UpsertEngineerToolCall(ctx, research.UpsertEngineerToolCallParams{
		IterationID:       iteration.ID,
		OpencodeMessageID: "msg-1",
		OpencodePartID:    "part-1",
		ToolName:          "bash",
		ToolSource:        "builtin",
		Status:            "running",
		InputJSON:         []byte(`{"command":"pytest -q"}`),
		StartedAt:         &startedAt,
	})
	if err != nil {
		t.Fatalf("upsert running tool call: %v", err)
	}
	if firstTerminal {
		t.Fatal("expected running tool call not to count as first terminal transition")
	}
	if call.Status != "running" || call.ToolName != "bash" {
		t.Fatalf("unexpected running tool call row: %+v", call)
	}

	finishedAt := startedAt.Add(1500 * time.Millisecond)
	call, firstTerminal, err = db.Store.UpsertEngineerToolCall(ctx, research.UpsertEngineerToolCallParams{
		IterationID:       iteration.ID,
		OpencodeMessageID: "msg-1",
		OpencodePartID:    "part-1",
		ToolName:          "bash",
		ToolSource:        "builtin",
		Status:            "completed",
		InputJSON:         []byte(`{"command":"pytest -q"}`),
		OutputTruncated:   "ok\n",
		OutputBytesTotal:  3,
		DurationMS:        1500,
		StartedAt:         &startedAt,
		FinishedAt:        &finishedAt,
	})
	if err != nil {
		t.Fatalf("upsert completed tool call: %v", err)
	}
	if !firstTerminal {
		t.Fatal("expected first completed update to report a terminal transition")
	}
	if call.Status != "completed" || call.DurationMS != 1500 || call.FinishedAt == nil {
		t.Fatalf("unexpected completed tool call row: %+v", call)
	}

	call, firstTerminal, err = db.Store.UpsertEngineerToolCall(ctx, research.UpsertEngineerToolCallParams{
		IterationID:       iteration.ID,
		OpencodeMessageID: "msg-1",
		OpencodePartID:    "part-1",
		ToolName:          "bash",
		ToolSource:        "builtin",
		Status:            "completed",
		InputJSON:         []byte(`{"command":"pytest -q"}`),
		OutputTruncated:   "ok\n",
		OutputBytesTotal:  3,
		DurationMS:        1500,
		StartedAt:         &startedAt,
		FinishedAt:        &finishedAt,
	})
	if err != nil {
		t.Fatalf("repeat upsert completed tool call: %v", err)
	}
	if firstTerminal {
		t.Fatal("expected repeated completed update not to report a second terminal transition")
	}

	calls, err := db.Store.ListEngineerToolCallsByIteration(ctx, iteration.ID, 10)
	if err != nil {
		t.Fatalf("list engineer tool calls: %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected 1 engineer tool call row, got %d", len(calls))
	}
	if calls[0].ToolName != "bash" || calls[0].Status != "completed" {
		t.Fatalf("unexpected listed tool call: %+v", calls[0])
	}
}

func TestEngineerIterationUsageHelpers(t *testing.T) {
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
		Mode:            "plan",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}

	if err := db.Store.AddEngineerIterationUsage(ctx, research.AddEngineerIterationUsageParams{
		ID:        iteration.ID,
		TokensIn:  125,
		TokensOut: 230,
		CostCents: 17,
		TurnCount: 1,
	}); err != nil {
		t.Fatalf("add engineer iteration usage: %v", err)
	}
	if err := db.Store.IncrementEngineerIterationToolCallCount(ctx, iteration.ID); err != nil {
		t.Fatalf("increment engineer iteration tool call count: %v", err)
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations: %v", err)
	}
	if len(iterations) != 1 {
		t.Fatalf("expected 1 engineer iteration, got %d", len(iterations))
	}
	got := iterations[0]
	if got.TokensIn != 125 || got.TokensOut != 230 || got.CostCents != 17 || got.TurnCount != 1 || got.ToolCallCount != 1 {
		t.Fatalf("unexpected iteration usage counters: %+v", got)
	}
}
