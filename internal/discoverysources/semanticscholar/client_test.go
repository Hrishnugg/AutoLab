package semanticscholar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

func TestDiscoverParsesPaperSearchResponse(t *testing.T) {
	var gotQuery string
	var gotLimit string
	var gotYear string
	var gotFields string
	var gotAPIKey string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("query")
		gotLimit = r.URL.Query().Get("limit")
		gotYear = r.URL.Query().Get("year")
		gotFields = r.URL.Query().Get("fields")
		gotAPIKey = r.Header.Get("x-api-key")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [
				{
					"paperId": "paper-123",
					"corpusId": 456,
					"title": "  Planner-Driven Agent Discovery  ",
					"abstract": "  A benchmark-heavy study of planning agents.  ",
					"url": "https://www.semanticscholar.org/paper/paper-123",
					"publicationDate": "2026-03-20",
					"year": 2026,
					"venue": "ICLR",
					"citationCount": 17,
					"publicationTypes": ["Conference"],
					"authors": [{"name": "Alice"}, {"name": "Bob"}],
					"externalIds": {"DOI": "10.1000/example", "ArXiv": "2603.12345"},
					"openAccessPdf": {"url": "https://example.org/paper.pdf"}
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "api-key-1", 2*time.Second)
	since := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Query:      "planner agents",
		MaxResults: 5,
		Since:      &since,
		Until:      &until,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if gotQuery != "planner agents" {
		t.Fatalf("expected query, got %q", gotQuery)
	}
	if gotLimit != "5" {
		t.Fatalf("expected limit=5, got %q", gotLimit)
	}
	if gotYear != "2024-2026" {
		t.Fatalf("expected year range, got %q", gotYear)
	}
	if gotAPIKey != "api-key-1" {
		t.Fatalf("expected x-api-key header, got %q", gotAPIKey)
	}
	if gotFields == "" {
		t.Fatal("expected fields parameter to be set")
	}

	if result.Source != "semanticscholar" {
		t.Fatalf("unexpected source: %q", result.Source)
	}
	if len(result.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result.Items))
	}

	item := result.Items[0]
	if item.ExternalID != "paper-123" {
		t.Fatalf("unexpected external id: %q", item.ExternalID)
	}
	if item.Title != "Planner-Driven Agent Discovery" {
		t.Fatalf("unexpected title: %q", item.Title)
	}
	if item.Summary != "A benchmark-heavy study of planning agents." {
		t.Fatalf("unexpected summary: %q", item.Summary)
	}
	if item.PDFURL != "https://example.org/paper.pdf" {
		t.Fatalf("unexpected pdf url: %q", item.PDFURL)
	}
	if item.PublishedAt == nil || item.PublishedAt.Format("2006-01-02") != "2026-03-20" {
		t.Fatalf("unexpected published_at: %#v", item.PublishedAt)
	}
	if len(item.Authors) != 2 {
		t.Fatalf("expected 2 authors, got %d", len(item.Authors))
	}
	if item.Metadata["doi"] != "10.1000/example" {
		t.Fatalf("unexpected doi metadata: %#v", item.Metadata["doi"])
	}
}

func TestDiscoverUsesTopicsWhenQueryEmpty(t *testing.T) {
	var gotQuery string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("query")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, "", 2*time.Second)
	_, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Topics:     []string{"agents", "reasoning"},
		MaxResults: 3,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if gotQuery != "agents reasoning" {
		t.Fatalf("unexpected topic query: %q", gotQuery)
	}
}
