package openalex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

func TestDiscoverParsesWorksResponse(t *testing.T) {
	var gotSearch string
	var gotPerPage string
	var gotFilter string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSearch = r.URL.Query().Get("search")
		gotPerPage = r.URL.Query().Get("per-page")
		gotFilter = r.URL.Query().Get("filter")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"results": [
				{
					"id": "https://openalex.org/W123456",
					"doi": "https://doi.org/10.1000/example",
					"display_name": "  OpenAlex Test Paper ",
					"abstract_inverted_index": {
						"Large": [0],
						"models": [2],
						"language": [1]
					},
					"publication_year": 2026,
					"publication_date": "2026-03-10",
					"updated_date": "2026-03-11T12:00:00Z",
					"type": "article",
					"cited_by_count": 9,
					"relevance_score": 0.73,
					"primary_location": {
						"landing_page_url": "https://example.org/paper",
						"pdf_url": ""
					},
					"best_oa_location": {
						"landing_page_url": "",
						"pdf_url": "https://example.org/paper.pdf"
					},
					"open_access": {
						"is_oa": true
					},
					"authorships": [
						{"author": {"display_name": "Alice"}},
						{"author": {"display_name": "Bob"}}
					],
					"concepts": [
						{"display_name": "Machine Learning"},
						{"display_name": "Agents"}
					],
					"primary_topic": {"display_name": "AI"}
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 2*time.Second)
	since := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Query:      "multi agent systems",
		MaxResults: 5,
		Since:      &since,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if gotSearch != "multi agent systems" {
		t.Fatalf("expected search query, got %q", gotSearch)
	}
	if gotPerPage != "5" {
		t.Fatalf("expected per-page=5, got %q", gotPerPage)
	}
	if gotFilter != "from_publication_date:2026-03-01" {
		t.Fatalf("unexpected filter: %q", gotFilter)
	}

	if result.Source != "openalex" {
		t.Fatalf("unexpected source: %q", result.Source)
	}
	if len(result.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result.Items))
	}

	item := result.Items[0]
	if item.ExternalID != "W123456" {
		t.Fatalf("unexpected external id: %q", item.ExternalID)
	}
	if item.Title != "OpenAlex Test Paper" {
		t.Fatalf("unexpected title: %q", item.Title)
	}
	if item.Summary != "Large language models" {
		t.Fatalf("unexpected summary: %q", item.Summary)
	}
	if item.PDFURL != "https://example.org/paper.pdf" {
		t.Fatalf("unexpected pdf url: %q", item.PDFURL)
	}
	if item.PublishedAt == nil || item.PublishedAt.Format("2006-01-02") != "2026-03-10" {
		t.Fatalf("unexpected published_at: %#v", item.PublishedAt)
	}
	if len(item.Authors) != 2 {
		t.Fatalf("expected 2 authors, got %d", len(item.Authors))
	}
	if len(item.Tags) != 2 {
		t.Fatalf("expected 2 tags, got %d", len(item.Tags))
	}
}

func TestDiscoverUsesTopicsWhenQueryEmpty(t *testing.T) {
	var gotSearch string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSearch = r.URL.Query().Get("search")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 2*time.Second)
	_, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Topics:     []string{"agents", "reasoning"},
		MaxResults: 3,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if gotSearch != "agents reasoning" {
		t.Fatalf("unexpected topic search query: %q", gotSearch)
	}
}
