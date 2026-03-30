package releasefeeds

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

func TestClientDiscoverParsesFeedAndSitemapEntries(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/openai.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <item>
      <guid>openai-1</guid>
      <title>OpenAI benchmark release</title>
      <link>https://openai.com/news/benchmark-release</link>
      <description><![CDATA[Ships a new leaderboard with repo https://github.com/openai/evals and paper https://arxiv.org/abs/2501.00001]]></description>
      <pubDate>Mon, 30 Mar 2026 12:00:00 GMT</pubDate>
      <category>benchmark</category>
    </item>
  </channel>
</rss>`))
	})
	mux.HandleFunc("/anthropic/news/claude-ops", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head>
<title>Anthropic Claude Ops</title>
<meta name="description" content="A Claude Ops release with benchmark notes and model links." />
<meta property="article:published_time" content="2026-03-29T10:15:00Z" />
</head><body>
<a href="https://huggingface.co/anthropic/claude-ops">model</a>
<a href="https://arena.ai/blog/claude-ops-benchmark">benchmark</a>
</body></html>`))
	})

	server := httptest.NewServer(mux)
	defer server.Close()

	mux.HandleFunc("/anthropic-sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(strings.ReplaceAll(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url>
    <loc>__BASE__/anthropic/news/claude-ops</loc>
    <lastmod>2026-03-29T10:15:00Z</lastmod>
  </url>
</urlset>`, "__BASE__", server.URL)))
	})

	client := &Client{
		httpClient: server.Client(),
		catalog: []catalogEntry{
			{
				Publisher:     "OpenAI",
				PublisherKind: "lab",
				FeedURL:       server.URL + "/openai.xml",
				FeedKind:      formatRSS,
				URLPrefix:     "https://openai.com/news/",
				DefaultTags:   []string{"openai", "release"},
			},
			{
				Publisher:     "Anthropic",
				PublisherKind: "lab",
				FeedURL:       server.URL + "/anthropic-sitemap.xml",
				FeedKind:      formatSitemap,
				URLPrefix:     server.URL + "/anthropic/news/",
				DefaultTags:   []string{"anthropic", "release"},
			},
		},
	}

	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Query:      "benchmark",
		TopicShard: "model_releases",
		MaxResults: 5,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}
	if result.Source != "releasefeeds" {
		t.Fatalf("unexpected source: %q", result.Source)
	}
	if len(result.Items) != 2 {
		t.Fatalf("expected two items, got %d", len(result.Items))
	}

	first := result.Items[0]
	if first.Metadata["publisher"] == "" || first.Metadata["feed_kind"] == "" {
		t.Fatalf("expected publisher metadata, got %#v", first.Metadata)
	}
	if !strings.Contains(strings.Join(first.Tags, " "), "model_releases") {
		t.Fatalf("expected topic shard tag, got %#v", first.Tags)
	}
	if len(stringSliceMetadata(first.Metadata, "paper_links")) == 0 {
		t.Fatalf("expected paper link extraction, got %#v", first.Metadata)
	}
}

func TestClientSkipsBrokenCatalogEntriesWhenOthersSucceed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/good.atom", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <entry>
    <id>tag:example,2026:1</id>
    <title>vLLM 0.18</title>
    <updated>2026-03-21T09:29:43Z</updated>
    <link rel="alternate" href="https://github.com/vllm-project/vllm/releases/tag/v0.18.1" />
    <summary>Release notes for vLLM.</summary>
  </entry>
</feed>`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := &Client{
		httpClient: server.Client(),
		catalog: []catalogEntry{
			{Publisher: "Broken", PublisherKind: "lab", FeedURL: server.URL + "/missing.xml", FeedKind: formatRSS},
			{Publisher: "vLLM", PublisherKind: "framework", FeedURL: server.URL + "/good.atom", FeedKind: formatAtom},
		},
	}

	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{MaxResults: 3})
	if err != nil {
		t.Fatalf("expected partial success, got error: %v", err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("expected one surviving item, got %d", len(result.Items))
	}
}

func TestClientFiltersBySince(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
  <item>
    <guid>old</guid>
    <title>Old entry</title>
    <link>https://example.com/old</link>
    <pubDate>Mon, 10 Mar 2025 12:00:00 GMT</pubDate>
  </item>
</channel></rss>`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := &Client{
		httpClient: server.Client(),
		catalog: []catalogEntry{
			{Publisher: "OpenAI", PublisherKind: "lab", FeedURL: server.URL + "/feed.xml", FeedKind: formatRSS},
		},
	}

	since := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Since:      &since,
		MaxResults: 3,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}
	if len(result.Items) != 0 {
		t.Fatalf("expected since filter to remove items, got %#v", result.Items)
	}
}
