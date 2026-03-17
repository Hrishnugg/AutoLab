package discoverysources_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	githubsource "github.com/Hrishnugg/AutoLab/internal/discoverysources/github"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/huggingface"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/websearch"
)

func TestStubSourcesReturnNotImplemented(t *testing.T) {
	sources := []discoverysources.Source{
		githubsource.NewClient("", time.Second),
		huggingface.NewClient("", time.Second),
		websearch.NewClient("", time.Second),
	}

	for _, source := range sources {
		result, err := source.Discover(context.Background(), discoverysources.DiscoverRequest{})
		if !errors.Is(err, discoverysources.ErrNotImplemented) {
			t.Fatalf("expected ErrNotImplemented for %s, got %v", source.Name(), err)
		}
		if result.Source != source.Name() {
			t.Fatalf("expected source name %q, got %q", source.Name(), result.Source)
		}
	}
}
