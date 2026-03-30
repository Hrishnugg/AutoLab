package paperswithcode

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

func TestDiscoverParsesDailyPapersPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<html>
				<body>
					<div
						data-target="DailyPapers"
						data-props="{&quot;dailyPapers&quot;:[{&quot;publishedAt&quot;:&quot;2026-03-30T12:00:00Z&quot;,&quot;title&quot;:&quot;Planner Agents&quot;,&quot;summary&quot;:&quot;Fallback summary&quot;,&quot;paper&quot;:{&quot;id&quot;:&quot;2603.12345&quot;,&quot;title&quot;:&quot;Planner Agents&quot;,&quot;summary&quot;:&quot;A new benchmark paper&quot;,&quot;ai_summary&quot;:&quot;Benchmarks planner agents against strong baselines.&quot;,&quot;projectPage&quot;:&quot;https://example.org/project&quot;,&quot;githubRepo&quot;:&quot;https://github.com/example/planner-agents&quot;,&quot;githubStars&quot;:321,&quot;upvotes&quot;:42,&quot;ai_keywords&quot;:[&quot;benchmark&quot;,&quot;agents&quot;],&quot;authors&quot;:[{&quot;name&quot;:&quot;Alice&quot;},{&quot;name&quot;:&quot;Bob&quot;}],&quot;submittedBy&quot;:{&quot;name&quot;:&quot;maintainer&quot;},&quot;organization&quot;:{&quot;name&quot;:&quot;ExampleLab&quot;}}}]}"
					></div>
				</body>
			</html>
		`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 2*time.Second)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Query:      "benchmark planner",
		MaxResults: 5,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if result.Source != "paperswithcode" {
		t.Fatalf("unexpected source: %q", result.Source)
	}
	if len(result.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result.Items))
	}

	item := result.Items[0]
	if item.ExternalID != "2603.12345" {
		t.Fatalf("unexpected external id: %q", item.ExternalID)
	}
	if item.Title != "Planner Agents" {
		t.Fatalf("unexpected title: %q", item.Title)
	}
	if item.Summary != "Benchmarks planner agents against strong baselines." {
		t.Fatalf("unexpected summary: %q", item.Summary)
	}
	if item.CanonicalURL != "https://huggingface.co/papers/2603.12345" {
		t.Fatalf("unexpected canonical url: %q", item.CanonicalURL)
	}
	if item.PDFURL != "https://arxiv.org/pdf/2603.12345.pdf" {
		t.Fatalf("unexpected pdf url: %q", item.PDFURL)
	}
	if item.PublishedAt == nil || item.PublishedAt.Format(time.RFC3339) != "2026-03-30T12:00:00Z" {
		t.Fatalf("unexpected published_at: %#v", item.PublishedAt)
	}
	if got := item.Metadata["github_stars"]; got != 321 {
		t.Fatalf("unexpected github_stars: %#v", got)
	}
}

func TestDiscoverReturnsTrendingPapersWhenQueryEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<div
				data-target="DailyPapers"
				data-props="{&quot;dailyPapers&quot;:[
					{&quot;publishedAt&quot;:&quot;2026-03-30T12:00:00Z&quot;,&quot;paper&quot;:{&quot;id&quot;:&quot;2603.12345&quot;,&quot;title&quot;:&quot;Planner Agents&quot;,&quot;summary&quot;:&quot;A paper&quot;,&quot;upvotes&quot;:10}},
					{&quot;publishedAt&quot;:&quot;2026-03-29T12:00:00Z&quot;,&quot;paper&quot;:{&quot;id&quot;:&quot;2603.12346&quot;,&quot;title&quot;:&quot;Benchmark Models&quot;,&quot;summary&quot;:&quot;Another paper&quot;,&quot;upvotes&quot;:20}}
				]}"
			></div>
		`))
	}))
	defer server.Close()

	client := NewClient(server.URL, 2*time.Second)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{MaxResults: 1})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}

	if len(result.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result.Items))
	}
	if result.Items[0].ExternalID != "2603.12346" {
		t.Fatalf("expected highest-upvote item first, got %q", result.Items[0].ExternalID)
	}
}
