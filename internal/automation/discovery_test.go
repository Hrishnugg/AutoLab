package automation

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/Hrishnugg/AutoLab/internal/council"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/reviewer"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

func TestDiscoveryLoopRunCycle(t *testing.T) {
	arxiv := &fakeArxivSyncer{}
	scoutRunner := &fakeScoutRunner{}
	architectRunner := &fakeArchitectRunner{}
	reviewerRunner := &fakeReviewerRunner{}
	councilRunner := &fakeCouncilRunner{}
	engineerDispatcher := &fakeEngineerDispatcher{}
	engineerSyncer := &fakeEngineerSyncer{}
	chroniclerRunner := &fakeChroniclerRunner{}
	manifestRebuilder := &fakeManifestRebuilder{}
	memoryEmbedder := &fakeMemoryEmbedder{}

	loop := NewDiscoveryLoop(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		arxiv,
		nil,
		nil,
		scoutRunner,
		architectRunner,
		reviewerRunner,
		councilRunner,
		engineerDispatcher,
		engineerSyncer,
		chroniclerRunner,
		manifestRebuilder,
		memoryEmbedder,
		0,
		0,
		false,
		10,
		5,
		4,
		3,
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
	if reviewerRunner.calls != 1 {
		t.Fatalf("expected reviewer runner to be called once, got %d", reviewerRunner.calls)
	}
	if councilRunner.calls != 1 {
		t.Fatalf("expected council runner to be called once, got %d", councilRunner.calls)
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
	if manifestRebuilder.calls != 0 {
		t.Fatalf("expected manifest rebuilder to be unused during event-driven refresh, got %d", manifestRebuilder.calls)
	}
	if memoryEmbedder.calls != 1 {
		t.Fatalf("expected memory embedder to be called once, got %d", memoryEmbedder.calls)
	}
}

func TestDiscoveryLoopRunCycleIgnoresTypedNilSourceSyncer(t *testing.T) {
	arxiv := &fakeArxivSyncer{}
	var sourceSyncer discoverysources.DefaultSyncer = (*discoverysources.Service)(nil)
	scoutRunner := &fakeScoutRunner{}
	architectRunner := &fakeArchitectRunner{}
	reviewerRunner := &fakeReviewerRunner{}
	councilRunner := &fakeCouncilRunner{}
	engineerDispatcher := &fakeEngineerDispatcher{}
	engineerSyncer := &fakeEngineerSyncer{}
	chroniclerRunner := &fakeChroniclerRunner{}
	manifestRebuilder := &fakeManifestRebuilder{}
	memoryEmbedder := &fakeMemoryEmbedder{}

	loop := NewDiscoveryLoop(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		arxiv,
		sourceSyncer,
		nil,
		scoutRunner,
		architectRunner,
		reviewerRunner,
		councilRunner,
		engineerDispatcher,
		engineerSyncer,
		chroniclerRunner,
		manifestRebuilder,
		memoryEmbedder,
		0,
		0,
		false,
		10,
		5,
		4,
		3,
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

type fakeReviewerRunner struct {
	calls int
}

func (f *fakeReviewerRunner) Run(context.Context, reviewer.RunRequest) (reviewer.RunResult, error) {
	f.calls++
	return reviewer.RunResult{Processed: 1, ReviewsCreated: 3}, nil
}

type fakeCouncilRunner struct {
	calls int
}

func (f *fakeCouncilRunner) Run(context.Context, council.RunRequest) (council.RunResult, error) {
	f.calls++
	return council.RunResult{Processed: 1, Resolved: 1}, nil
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
