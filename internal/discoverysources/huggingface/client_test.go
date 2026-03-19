package huggingface

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

func TestClientDiscover(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("search"); !strings.Contains(got, "agents") {
			t.Fatalf("expected search query to include topic, got %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer hf-token" {
			t.Fatalf("expected bearer token, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{
				"id": "openai/autolab-model",
				"author": "openai",
				"pipeline_tag": "text-generation",
				"downloads": 1200,
				"likes": 88,
				"sha": "abc123",
				"gated": false,
				"createdAt": "2026-03-01T12:00:00Z",
				"lastModified": "2026-03-10T12:00:00Z",
				"tags": ["agents", "reasoning"],
				"cardData": {"summary": "A model for agentic reasoning."}
			}
		]`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "hf-token", time.Second)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Topics:     []string{"agents"},
		MaxResults: 5,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if result.Source != "huggingface" {
		t.Fatalf("unexpected source: %q", result.Source)
	}
	if len(result.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result.Items))
	}
	item := result.Items[0]
	if item.Kind != "model" {
		t.Fatalf("unexpected kind: %q", item.Kind)
	}
	if item.ExternalID != "openai/autolab-model" {
		t.Fatalf("unexpected external id: %q", item.ExternalID)
	}
	if item.Title != "openai/autolab-model" {
		t.Fatalf("unexpected title: %q", item.Title)
	}
	if item.Metadata["pipeline_tag"] != "text-generation" {
		t.Fatalf("unexpected metadata: %#v", item.Metadata)
	}
}
