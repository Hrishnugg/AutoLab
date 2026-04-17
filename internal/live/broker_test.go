package live

import (
	"testing"
	"time"
)

func TestBrokerSubscribePublishAndUnsubscribe(t *testing.T) {
	broker := NewBroker()

	_, events, unsubscribe := broker.Subscribe()
	broker.Publish(NewUpdate("job_status_changed", []string{TopicJobs}, Ref{Kind: RefJob, ID: "job-1"}))

	select {
	case event := <-events:
		if event.Reason != "job_status_changed" {
			t.Fatalf("expected job_status_changed reason, got %q", event.Reason)
		}
	case <-time.After(time.Second):
		t.Fatal("expected published event")
	}

	unsubscribe()
	broker.Publish(NewUpdate("job_status_changed", []string{TopicJobs}, Ref{Kind: RefJob, ID: "job-2"}))

	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("expected channel to be closed after unsubscribe")
		}
	case <-time.After(time.Second):
		t.Fatal("expected closed subscription channel")
	}
}

func TestNormalizeTopicsAndRefs(t *testing.T) {
	topics := NormalizeTopics([]string{"jobs", " jobs ", "", "artifacts", "jobs"})
	if len(topics) != 2 || topics[0] != "artifacts" || topics[1] != "jobs" {
		t.Fatalf("unexpected normalized topics: %#v", topics)
	}

	refs := NormalizeRefs([]Ref{
		{Kind: RefJob, ID: " job-1 "},
		{Kind: RefJob, ID: "job-1"},
		{Kind: "", ID: "skip"},
		{Kind: RefArtifact, ID: "artifact-1"},
	})
	if len(refs) != 2 {
		t.Fatalf("expected 2 refs, got %d", len(refs))
	}
	if refs[0] != (Ref{Kind: RefArtifact, ID: "artifact-1"}) {
		t.Fatalf("unexpected first ref: %#v", refs[0])
	}
	if refs[1] != (Ref{Kind: RefJob, ID: "job-1"}) {
		t.Fatalf("unexpected second ref: %#v", refs[1])
	}
}

func TestSubscriptionMatchesByTopicAndRef(t *testing.T) {
	subscription := NewSubscription(
		[]string{TopicJobs},
		[]Ref{{Kind: RefExperiment, ID: "exp-1"}},
	)

	if !subscription.Matches(NewUpdate("job_status_changed", []string{TopicJobs})) {
		t.Fatal("expected topic match")
	}
	if !subscription.Matches(NewUpdate("experiment_run_synced", []string{TopicExperiments}, Ref{Kind: RefExperiment, ID: "exp-1"})) {
		t.Fatal("expected ref match")
	}
	if subscription.Matches(NewUpdate("artifact_updated", []string{TopicArtifacts}, Ref{Kind: RefArtifact, ID: "artifact-1"})) {
		t.Fatal("did not expect unrelated event to match")
	}
}
