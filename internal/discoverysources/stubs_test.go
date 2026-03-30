package discoverysources_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	githubsource "github.com/Hrishnugg/AutoLab/internal/discoverysources/github"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/huggingface"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/paperswithcode"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/semanticscholar"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/socialnews"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/websearch"
)

func TestWebSearchSourceReturnsNotImplemented(t *testing.T) {
	source := websearch.NewClient("python3", "", "DuckDuckGo", "", "", time.Second, 5)
	result, err := source.Discover(context.Background(), discoverysources.DiscoverRequest{})
	if !errors.Is(err, discoverysources.ErrNotImplemented) {
		t.Fatalf("expected ErrNotImplemented for %s, got %v", source.Name(), err)
	}
	if result.Source != source.Name() {
		t.Fatalf("expected source name %q, got %q", source.Name(), result.Source)
	}
}

func TestSocialNewsSourceReturnsNotImplemented(t *testing.T) {
	source := socialnews.NewClient("python3", "", "DuckDuckGo", time.Second, 3)
	result, err := source.Discover(context.Background(), discoverysources.DiscoverRequest{})
	if !errors.Is(err, discoverysources.ErrNotImplemented) {
		t.Fatalf("expected ErrNotImplemented for %s, got %v", source.Name(), err)
	}
	if result.Source != source.Name() {
		t.Fatalf("expected source name %q, got %q", source.Name(), result.Source)
	}
}

func TestHTTPDiscoverySourcesConstructAndRespond(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/github":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[]}`))
		case "/hf":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[]`))
		case "/s2":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[]}`))
		case "/pwc":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<div data-target="DailyPapers" data-props="{&quot;dailyPapers&quot;:[]}"></div>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	sources := []discoverysources.Source{
		githubsource.NewClient(server.URL+"/github", "", time.Second),
		huggingface.NewClient(server.URL+"/hf", "", time.Second),
		paperswithcode.NewClient(server.URL+"/pwc", time.Second),
		semanticscholar.NewClient(server.URL+"/s2", "", time.Second),
	}

	for _, source := range sources {
		result, err := source.Discover(context.Background(), discoverysources.DiscoverRequest{Query: "agents"})
		if err != nil {
			t.Fatalf("expected %s discover to succeed, got %v", source.Name(), err)
		}
		if result.Source != source.Name() {
			t.Fatalf("expected source name %q, got %q", source.Name(), result.Source)
		}
	}
}
