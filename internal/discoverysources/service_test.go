package discoverysources

import "testing"

func TestDefaultTasksForSourceGeneratesTopicShards(t *testing.T) {
	service := NewService(nil, nil, "paper", "ai_ml", []string{"agents", "open_source_repos"}, map[string]DiscoverRequest{
		"github": {Query: "llm agents"},
	})

	tasks := service.defaultTasksForSource("github", DiscoverRequest{
		Query:      "llm agents",
		MaxResults: 5,
	})
	if len(tasks) != 2 {
		t.Fatalf("expected 2 tasks, got %d", len(tasks))
	}
	if tasks[0].TopicShard == "" || tasks[1].TopicShard == "" {
		t.Fatalf("expected topic shard on generated tasks, got %#v", tasks)
	}
	if tasks[0].Query == tasks[1].Query {
		t.Fatalf("expected shard-specific queries, got %#v", tasks)
	}
}

func TestAggregateSyncResults(t *testing.T) {
	result := aggregateSyncResults("github", []SyncResult{
		{Fetched: 2, Persisted: 1, Failed: 1, ResearchItemIDs: []string{"a"}, Errors: []string{"boom"}},
		{Fetched: 3, Persisted: 2, Failed: 0, ResearchItemIDs: []string{"b", "c"}},
	})

	if result.Source != "github" {
		t.Fatalf("expected source github, got %q", result.Source)
	}
	if result.Fetched != 5 || result.Persisted != 3 || result.Failed != 1 {
		t.Fatalf("unexpected aggregate counts: %#v", result)
	}
	if len(result.ResearchItemIDs) != 3 {
		t.Fatalf("expected three research item ids, got %#v", result.ResearchItemIDs)
	}
}

func TestNilServiceSyncDefaultsReturnsError(t *testing.T) {
	var service *Service

	results, err := service.SyncDefaults(nil)
	if err == nil {
		t.Fatalf("expected error from nil service")
	}
	if len(results) != 0 {
		t.Fatalf("expected no results from nil service, got %#v", results)
	}
}
