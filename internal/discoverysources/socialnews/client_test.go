package socialnews

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

func TestClientReturnsNotImplementedWithoutWorker(t *testing.T) {
	client := NewClient("python3", "", "DuckDuckGo", time.Second, 2)
	_, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{})
	if err != discoverysources.ErrNotImplemented {
		t.Fatalf("expected ErrNotImplemented, got %v", err)
	}
}

func TestClientDiscoverAggregatesQueryPacks(t *testing.T) {
	dir := t.TempDir()
	workerPath := filepath.Join(dir, "worker.py")
	script := `#!/usr/bin/env python3
import hashlib, json, sys
request = json.load(sys.stdin)
qid = hashlib.sha256(request["query"].encode("utf-8")).hexdigest()[:8]
kind = "paper" if "reddit.com/r/MachineLearning" in request["query"] else "blog_post"
url = "https://news.ycombinator.com/item?id=" + qid
if "reddit.com/r/MachineLearning" in request["query"]:
    url = "https://arxiv.org/abs/2501.00001"
json.dump({
  "items": [{
    "kind": kind,
    "source": "websearch",
    "external_id": qid,
    "title": request["query"],
    "summary": "social result",
    "canonical_url": url,
    "metadata": {"rank_within_source": 1}
  }]
}, sys.stdout)
`
	if err := os.WriteFile(workerPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write worker: %v", err)
	}

	client := NewClient("python3", workerPath, "DuckDuckGo", 5*time.Second, 2)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Query:      "agents benchmark",
		TopicShard: "agents",
		MaxResults: 4,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}
	if result.Source != "socialnews" {
		t.Fatalf("unexpected source: %q", result.Source)
	}
	if len(result.Items) == 0 {
		t.Fatal("expected aggregated items")
	}
	foundReddit := false
	for _, item := range result.Items {
		if item.Source != "socialnews" {
			t.Fatalf("expected normalized source, got %#v", item)
		}
		if item.Metadata["signal_family"] != "social_news" {
			t.Fatalf("expected social_news metadata, got %#v", item.Metadata)
		}
		if strings.Contains(item.CanonicalURL, "arxiv.org") {
			foundReddit = true
			if item.Kind != "paper" {
				t.Fatalf("expected arxiv social item to normalize as paper, got %q", item.Kind)
			}
		}
	}
	if !foundReddit {
		t.Fatalf("expected reddit/arxiv pack result, got %#v", result.Items)
	}
}
