package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestEnsureTasteScoreVersionRetiresPreviousActiveVersion(t *testing.T) {
	if os.Getenv("AUTOLAB_RUN_DB_INTEGRATION") == "" {
		t.Skip("set AUTOLAB_RUN_DB_INTEGRATION=1 to run the database-backed taste version activation test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	env := newIntegrationDB(t, ctx)
	t.Cleanup(func() {
		env.Close(context.Background())
	})

	v1, err := env.store.EnsureTasteScoreVersion(ctx, research.EnsureTasteScoreVersionParams{
		Name:              "scout-v1",
		Description:       "legacy baseline",
		WeightsJSON:       json.RawMessage(`{"novelty":0.22}`),
		NormalizationJSON: json.RawMessage(`{"type":"heuristic","scale":"0-100"}`),
		ScoringConfigJSON: json.RawMessage(`{"analysis_provider":"mock"}`),
		Status:            "active",
	})
	if err != nil {
		t.Fatalf("ensure v1: %v", err)
	}
	if v1.Status != "active" {
		t.Fatalf("expected v1 active on create, got %s", v1.Status)
	}

	v2, err := env.store.EnsureTasteScoreVersion(ctx, research.EnsureTasteScoreVersionParams{
		Name:              "scout-v2",
		Description:       "current source-specialized version",
		WeightsJSON:       json.RawMessage(`{"novelty":0.2}`),
		NormalizationJSON: json.RawMessage(`{"type":"source_specialized","scale":"0-100"}`),
		ScoringConfigJSON: json.RawMessage(`{"analysis_provider":"openai","prompt_version_ref":"scout-analysis:v2"}`),
		Status:            "active",
	})
	if err != nil {
		t.Fatalf("ensure v2: %v", err)
	}

	active, ok, err := env.store.GetActiveTasteScoreVersion(ctx)
	if err != nil {
		t.Fatalf("get active taste version: %v", err)
	}
	if !ok {
		t.Fatal("expected an active taste version")
	}
	if active.ID != v2.ID {
		t.Fatalf("expected v2 to be the sole active version, got %+v", active)
	}

	previous, ok, err := env.store.GetTasteScoreVersion(ctx, v1.ID)
	if err != nil {
		t.Fatalf("get retired v1: %v", err)
	}
	if !ok {
		t.Fatal("expected to still fetch v1 by id after retirement")
	}
	if previous.Status != "retired" {
		t.Fatalf("expected v1 to be retired, got %s", previous.Status)
	}
}
