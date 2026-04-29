package engineer2

import (
	"context"
	"errors"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/engineer"
)

func TestDispatcherHandlePostRunEnqueuesForInFlightSession(t *testing.T) {
	session := &Session{ExperimentID: "experiment-1"}
	session.attachPostRunChannel(1)
	dispatcher := &Dispatcher{
		inFlight: map[string]*dispatchedSession{
			"experiment-1": {session: session},
		},
	}

	err := dispatcher.HandlePostRun(context.Background(), engineer.PostRunCriticInput{
		ExperimentID:         " experiment-1 ",
		RunID:                "full-run-1",
		ParentRunID:          "authoring-run-1",
		ProviderName:         "modal",
		ProviderRunID:        "provider-run-1",
		Status:               "succeeded",
		GitSHA:               "abc123",
		IterationNumber:      1,
		MetricsJSON:          []byte(`{"accuracy":0.9}`),
		LogPayloadJSON:       []byte(`{"stdout":"ok"}`),
		FailureSummary:       " ",
		ProviderMetadataJSON: []byte(`{"reviewed_workspace":true}`),
	})
	if err != nil {
		t.Fatalf("HandlePostRun returned error: %v", err)
	}

	select {
	case input := <-session.postRuns():
		if input.ExperimentID != "experiment-1" || input.RunID != "full-run-1" || input.IterationNumber != 1 {
			t.Fatalf("unexpected enqueued input: %+v", input)
		}
	default:
		t.Fatal("expected post-run input to be enqueued")
	}
}

func TestDispatcherHandlePostRunRequiresSupervisedSession(t *testing.T) {
	dispatcher := &Dispatcher{inFlight: map[string]*dispatchedSession{}}
	err := dispatcher.HandlePostRun(context.Background(), engineer.PostRunCriticInput{ExperimentID: "missing-experiment"})
	if !errors.Is(err, ErrSessionNotSupervised) {
		t.Fatalf("expected ErrSessionNotSupervised, got %v", err)
	}
}
