package github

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
		if got := r.URL.Query().Get("q"); !strings.Contains(got, "agents") {
			t.Fatalf("expected query to include topic, got %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Fatalf("expected bearer token, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [{
				"id": 123,
				"full_name": "openai/autolab",
				"html_url": "https://github.com/openai/autolab",
				"description": "Agentic research automation",
				"language": "Go",
				"default_branch": "main",
				"topics": ["agents", "research"],
				"stargazers_count": 42,
				"forks_count": 10,
				"watchers_count": 50,
				"open_issues_count": 2,
				"archived": false,
				"disabled": false,
				"created_at": "2026-03-01T12:00:00Z",
				"updated_at": "2026-03-10T12:00:00Z",
				"owner": {"login": "openai"},
				"license": {"key": "mit"}
			}]
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-token", time.Second)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Topics:     []string{"agents"},
		MaxResults: 5,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if result.Source != "github" {
		t.Fatalf("unexpected source: %q", result.Source)
	}
	if len(result.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result.Items))
	}
	item := result.Items[0]
	if item.Kind != "repo" {
		t.Fatalf("unexpected kind: %q", item.Kind)
	}
	if item.ExternalID != "123" {
		t.Fatalf("unexpected external id: %q", item.ExternalID)
	}
	if item.Title != "openai/autolab" {
		t.Fatalf("unexpected title: %q", item.Title)
	}
	if item.Metadata["full_name"] != "openai/autolab" {
		t.Fatalf("expected full_name metadata, got %#v", item.Metadata)
	}
}
