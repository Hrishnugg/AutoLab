package discoverymesh

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

func TestBuildDirectionAgendaPlanExpandsCrossSourceCoverage(t *testing.T) {
	sourceService := discoverysources.NewService(
		nil,
		nil,
		"paper",
		"ai_ml",
		[]string{"agents"},
		nil,
		fakeSource{name: "semanticscholar"},
		fakeSource{name: "openalex"},
		fakeSource{name: "github"},
		fakeSource{name: "huggingface"},
		fakeSource{name: "websearch"},
	)
	service := NewService(nil, nil, sourceService, nil, nil, Config{})

	plan := service.buildDirectionAgendaPlan(
		research.ScoutCandidate{
			ID:      "item-1",
			Kind:    "paper",
			Source:  "arxiv",
			Title:   "Planning-Driven Agent Discovery",
			Summary: "A planner-centered research workflow for agents.",
		},
		scout.MergeOutput{
			DirectionKey:     "agents::planner-driven-agent-discovery",
			DirectionSummary: "planner-driven agent discovery",
			Recommendation:   "propose",
		},
		[]scout.ObservationEvidence{{
			Source:     "arxiv",
			TopicShard: "agents",
		}},
		nil,
	)

	if plan.TopicShard != "agents" {
		t.Fatalf("expected agents topic shard, got %q", plan.TopicShard)
	}
	if len(plan.Tasks) != 5 {
		t.Fatalf("expected 5 planner tasks, got %d", len(plan.Tasks))
	}
	if strings.Join(plan.Sources, ",") != "semanticscholar,openalex,github,huggingface,websearch" {
		t.Fatalf("unexpected agenda sources: %#v", plan.Sources)
	}

	queriesBySource := make(map[string]string, len(plan.Tasks))
	runModesBySource := make(map[string]string, len(plan.Tasks))
	for _, task := range plan.Tasks {
		queriesBySource[task.Source] = task.Query
		runModesBySource[task.Source] = task.RunMode
	}

	if !strings.Contains(queriesBySource["github"], "implementation benchmark") {
		t.Fatalf("expected github query to include implementation context, got %q", queriesBySource["github"])
	}
	if !strings.Contains(queriesBySource["huggingface"], "model release checkpoint benchmark") {
		t.Fatalf("expected huggingface query to include model-release context, got %q", queriesBySource["huggingface"])
	}
	if !strings.Contains(queriesBySource["semanticscholar"], "research paper benchmark citation") {
		t.Fatalf("expected semanticscholar query to include citation context, got %q", queriesBySource["semanticscholar"])
	}
	if runModesBySource["websearch"] != "interactive_web" {
		t.Fatalf("expected websearch planner task to use interactive_web, got %q", runModesBySource["websearch"])
	}
}

func TestBuildDirectionAgendaPlanPrefersExecutionSurfacesForModels(t *testing.T) {
	sourceService := discoverysources.NewService(
		nil,
		nil,
		"paper",
		"ai_ml",
		[]string{"model_releases"},
		nil,
		fakeSource{name: "semanticscholar"},
		fakeSource{name: "openalex"},
		fakeSource{name: "github"},
		fakeSource{name: "huggingface"},
		fakeSource{name: "websearch"},
	)
	service := NewService(nil, nil, sourceService, nil, nil, Config{})

	plan := service.buildDirectionAgendaPlan(
		research.ScoutCandidate{
			ID:      "item-2",
			Kind:    "model",
			Source:  "huggingface",
			Title:   "Autonomy-2",
			Summary: "A new model release tuned for long-running agents.",
		},
		scout.MergeOutput{
			DirectionKey:     "model_releases::autonomy-2",
			DirectionSummary: "long-running agent model releases",
			Recommendation:   "watch",
		},
		[]scout.ObservationEvidence{{
			Source:     "huggingface",
			TopicShard: "model_releases",
		}},
		nil,
	)

	if len(plan.Sources) < 3 {
		t.Fatalf("expected model agenda to cover multiple sources, got %#v", plan.Sources)
	}
	if plan.Sources[0] != "huggingface" {
		t.Fatalf("expected huggingface to lead model agenda, got %#v", plan.Sources)
	}

	queriesBySource := make(map[string]string, len(plan.Tasks))
	for _, task := range plan.Tasks {
		queriesBySource[task.Source] = task.Query
	}

	if !strings.Contains(queriesBySource["github"], "inference repo implementation benchmark") {
		t.Fatalf("expected github model query to emphasize implementation, got %q", queriesBySource["github"])
	}
}

func TestPlannerAgendaDelayUsesDirectionUrgency(t *testing.T) {
	delay := plannerAgendaDelay(
		14*24*time.Hour,
		research.ScoutCandidate{
			Kind:   "paper",
			Source: "openalex",
		},
		scout.MergeOutput{
			Recommendation:       "watch",
			PredictedHorizonDays: 6,
		},
		[]scout.ObservationEvidence{{Source: "openalex"}},
		nil,
	)

	if delay != 6*24*time.Hour {
		t.Fatalf("expected predicted horizon to cap delay at 6 days, got %s", delay)
	}
}

func TestPlannerAgendaDelayAcceleratesExecutionReadyDirections(t *testing.T) {
	delay := plannerAgendaDelay(
		14*24*time.Hour,
		research.ScoutCandidate{
			Kind:   "model",
			Source: "huggingface",
		},
		scout.MergeOutput{
			Recommendation: "propose",
		},
		[]scout.ObservationEvidence{
			{Source: "huggingface"},
			{Source: "github"},
			{Source: "websearch"},
		},
		nil,
	)

	if delay >= 5*24*time.Hour {
		t.Fatalf("expected execution-ready model direction to revisit in under 5 days, got %s", delay)
	}
	if delay < 3*24*time.Hour {
		t.Fatalf("expected delay clamp to stay above 3 days, got %s", delay)
	}
}

func TestPlannerAgendaDelayAcceleratesPersistentActiveDirections(t *testing.T) {
	candidate := research.ScoutCandidate{
		Kind:   "paper",
		Source: "openalex",
	}
	merged := scout.MergeOutput{
		Recommendation: "watch",
	}
	evidence := []scout.ObservationEvidence{
		{Source: "openalex"},
		{Source: "semanticscholar"},
		{Source: "github"},
	}
	watch := &research.DiscoveryDirectionWatch{
		Status:             "active",
		MergedCount:        4,
		LastMergedAt:       time.Now().UTC().Add(-7 * 24 * time.Hour),
		AgendaSourcesJSON:  mustJSON([]string{"github", "websearch", "huggingface"}),
		SupportSourcesJSON: mustJSON([]string{"openalex", "semanticscholar", "github"}),
	}

	withWatch := plannerAgendaDelay(14*24*time.Hour, candidate, merged, evidence, watch)
	withoutWatch := plannerAgendaDelay(14*24*time.Hour, candidate, merged, evidence, nil)
	if withWatch >= withoutWatch {
		t.Fatalf("expected persistent active watch to accelerate revisit delay, got with_watch=%s without_watch=%s", withWatch, withoutWatch)
	}
}

func TestPlannerAgendaDelaySlowsCoolingOffDirections(t *testing.T) {
	candidate := research.ScoutCandidate{
		Kind:   "paper",
		Source: "openalex",
	}
	merged := scout.MergeOutput{
		Recommendation: "watch",
	}
	evidence := []scout.ObservationEvidence{{Source: "openalex"}}
	watch := &research.DiscoveryDirectionWatch{
		Status:       "cooling_off",
		MergedCount:  2,
		LastMergedAt: time.Now().UTC().Add(-10 * 24 * time.Hour),
	}

	withWatch := plannerAgendaDelay(14*24*time.Hour, candidate, merged, evidence, watch)
	withoutWatch := plannerAgendaDelay(14*24*time.Hour, candidate, merged, evidence, nil)
	if withWatch <= withoutWatch {
		t.Fatalf("expected cooling-off watch to slow revisit delay, got with_watch=%s without_watch=%s", withWatch, withoutWatch)
	}
}

func TestBuildDirectionAgendaPlanShiftsPaperDirectionsTowardExecutionSurfacesAfterBroadCorroboration(t *testing.T) {
	sourceService := discoverysources.NewService(
		nil,
		nil,
		"paper",
		"ai_ml",
		[]string{"agents"},
		nil,
		fakeSource{name: "semanticscholar"},
		fakeSource{name: "openalex"},
		fakeSource{name: "github"},
		fakeSource{name: "huggingface"},
		fakeSource{name: "websearch"},
	)
	service := NewService(nil, nil, sourceService, nil, nil, Config{})

	plan := service.buildDirectionAgendaPlan(
		research.ScoutCandidate{
			ID:      "item-3",
			Kind:    "paper",
			Source:  "openalex",
			Title:   "Planning-Driven Agent Discovery",
			Summary: "A planner-centered research workflow for agents.",
		},
		scout.MergeOutput{
			DirectionKey:     "agents::planner-driven-agent-discovery",
			DirectionSummary: "planner-driven agent discovery",
			Recommendation:   "watch",
		},
		[]scout.ObservationEvidence{
			{Source: "openalex", TopicShard: "agents"},
			{Source: "semanticscholar", TopicShard: "agents"},
		},
		nil,
	)

	if len(plan.Sources) < 2 {
		t.Fatalf("expected multiple agenda sources, got %#v", plan.Sources)
	}
	if plan.Sources[0] != "github" || plan.Sources[1] != "websearch" {
		t.Fatalf("expected broad paper corroboration to prioritize execution surfaces, got %#v", plan.Sources)
	}
}

func TestDirectionWatchStatusPromotesStrongDirections(t *testing.T) {
	service := NewService(nil, nil, nil, nil, nil, Config{})

	if status := service.directionWatchStatus(scout.MergeOutput{
		Recommendation: "propose",
		Score:          research.UpsertTasteScoreParams{FinalScore: 82, Confidence: 78},
	}); status != "active" {
		t.Fatalf("expected propose direction to be active, got %q", status)
	}

	if status := service.directionWatchStatus(scout.MergeOutput{
		Recommendation: "watch",
		Score:          research.UpsertTasteScoreParams{FinalScore: 60, Confidence: 55},
	}); status != "cooling_off" {
		t.Fatalf("expected weaker watch direction to cool off, got %q", status)
	}
}

func TestDirectionWatchBlocksAutomationStatus(t *testing.T) {
	testCases := []struct {
		status  string
		blocked bool
	}{
		{status: "paused", blocked: true},
		{status: "dismissed", blocked: true},
		{status: " active ", blocked: false},
		{status: "cooling_off", blocked: false},
		{status: "", blocked: false},
	}

	for _, testCase := range testCases {
		if blocked := directionWatchBlocksAutomationStatus(testCase.status); blocked != testCase.blocked {
			t.Fatalf("status %q blocked=%t, want %t", testCase.status, blocked, testCase.blocked)
		}
	}
}

type fakeSource struct {
	name string
}

func (f fakeSource) Name() string {
	return f.name
}

func (f fakeSource) Discover(context.Context, discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	return discoverysources.DiscoverResult{Source: f.name}, nil
}
