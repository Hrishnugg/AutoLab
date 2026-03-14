package automation

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

func TestDiscoveryLoopRunCycle(t *testing.T) {
	arxiv := &fakeArxivSyncer{}
	scoutRunner := &fakeScoutRunner{}
	architectRunner := &fakeArchitectRunner{}

	loop := NewDiscoveryLoop(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		arxiv,
		scoutRunner,
		architectRunner,
		0,
		false,
		10,
		5,
	)

	if err := loop.RunCycle(context.Background()); err != nil {
		t.Fatalf("RunCycle returned error: %v", err)
	}

	if arxiv.calls != 1 {
		t.Fatalf("expected arxiv sync to be called once, got %d", arxiv.calls)
	}
	if scoutRunner.calls != 1 {
		t.Fatalf("expected scout runner to be called once, got %d", scoutRunner.calls)
	}
	if architectRunner.calls != 1 {
		t.Fatalf("expected architect runner to be called once, got %d", architectRunner.calls)
	}
}

type fakeArxivSyncer struct {
	calls int
}

func (f *fakeArxivSyncer) SyncArxiv(context.Context, ingest.SyncRequest) (ingest.SyncResult, error) {
	f.calls++
	return ingest.SyncResult{Fetched: 1, Persisted: 1}, nil
}

type fakeScoutRunner struct {
	calls int
}

func (f *fakeScoutRunner) Run(context.Context, scout.RunRequest) (scout.RunResult, error) {
	f.calls++
	return scout.RunResult{Processed: 1, Triaged: 1}, nil
}

type fakeArchitectRunner struct {
	calls int
}

func (f *fakeArchitectRunner) Run(context.Context, architect.RunRequest) (architect.RunResult, error) {
	f.calls++
	return architect.RunResult{Processed: 1, Proposed: 1}, nil
}
