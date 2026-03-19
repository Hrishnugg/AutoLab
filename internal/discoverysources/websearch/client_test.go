package websearch

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

func TestClientDiscoverUsesWorkerOutput(t *testing.T) {
	dir := t.TempDir()
	workerPath := filepath.Join(dir, "worker.py")
	script := `#!/usr/bin/env python3
import json, sys
request = json.load(sys.stdin)
json.dump({
  "items": [{
    "kind": "blog_post",
    "source": "websearch",
    "external_id": "item-1",
    "title": request.get("query", ""),
    "summary": "Read-only worker result",
    "canonical_url": "https://example.com/post",
    "tags": [request.get("topic_shard", "")]
  }]
}, sys.stdout)
`
	if err := os.WriteFile(workerPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write worker: %v", err)
	}

	client := NewClient("python3", workerPath, "DuckDuckGo", "", "", 5*time.Second, 3)
	result, err := client.Discover(context.Background(), discoverysources.DiscoverRequest{
		Query:      "agents research",
		TopicShard: "agents",
		MaxResults: 1,
	})
	if err != nil {
		t.Fatalf("Discover returned error: %v", err)
	}
	if result.Source != "websearch" {
		t.Fatalf("unexpected source: %q", result.Source)
	}
	if len(result.Items) != 1 || result.Items[0].Title != "agents research" {
		t.Fatalf("unexpected items: %#v", result.Items)
	}
}
