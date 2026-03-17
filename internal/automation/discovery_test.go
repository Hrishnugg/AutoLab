package automation

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

func TestDiscoveryLoopRunCycle(t *testing.T) {
	arxiv := &fakeArxivSyncer{}
	scoutRunner := &fakeScoutRunner{}
	architectRunner := &fakeArchitectRunner{}
	engineerDispatcher := &fakeEngineerDispatcher{}
	engineerSyncer := &fakeEngineerSyncer{}
	chroniclerRunner := &fakeChroniclerRunner{}
	manifestRebuilder := &fakeManifestRebuilder{}
	memoryEmbedder := &fakeMemoryEmbedder{}

	loop := NewDiscoveryLoop(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		arxiv,
		nil,
		scoutRunner,
		architectRunner,
		engineerDispatcher,
		engineerSyncer,
		chroniclerRunner,
		manifestRebuilder,
		memoryEmbedder,
		0,
		false,
		10,
		5,
		3,
		7,
		11,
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
	if engineerDispatcher.calls != 1 {
		t.Fatalf("expected engineer dispatcher to be called once, got %d", engineerDispatcher.calls)
	}
	if engineerSyncer.calls != 1 {
		t.Fatalf("expected engineer syncer to be called once, got %d", engineerSyncer.calls)
	}
	if chroniclerRunner.calls != 1 {
		t.Fatalf("expected chronicler runner to be called once, got %d", chroniclerRunner.calls)
	}
	if manifestRebuilder.calls != 1 {
		t.Fatalf("expected manifest rebuilder to be called once, got %d", manifestRebuilder.calls)
	}
	if memoryEmbedder.calls != 1 {
		t.Fatalf("expected memory embedder to be called once, got %d", memoryEmbedder.calls)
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

type fakeEngineerDispatcher struct {
	calls int
}

func (f *fakeEngineerDispatcher) Dispatch(context.Context, engineer.DispatchRequest) (engineer.DispatchResult, error) {
	f.calls++
	return engineer.DispatchResult{Processed: 1, Dispatched: 1}, nil
}

type fakeEngineerSyncer struct {
	calls int
}

func (f *fakeEngineerSyncer) Sync(context.Context, engineer.SyncRequest) (engineer.SyncResult, error) {
	f.calls++
	return engineer.SyncResult{Processed: 1, Succeeded: 1}, nil
}

type fakeChroniclerRunner struct {
	calls int
}

func (f *fakeChroniclerRunner) Run(context.Context, chronicler.RunRequest) (chronicler.RunResult, error) {
	f.calls++
	return chronicler.RunResult{Processed: 1, Published: 1}, nil
}

type fakeManifestRebuilder struct {
	calls int
}

func (f *fakeManifestRebuilder) Rebuild(context.Context, manifests.RebuildRequest) (manifests.RebuildResult, error) {
	f.calls++
	return manifests.RebuildResult{Published: true}, nil
}

type fakeMemoryEmbedder struct {
	calls int
}

func (f *fakeMemoryEmbedder) Run(context.Context, memory.RunRequest) (memory.RunResult, error) {
	f.calls++
	return memory.RunResult{Processed: 1, EmbeddedDocuments: 1}, nil
}
