package research_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestGetCriticReviseRate(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
		Status:          "running",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Status:          "ready_for_review",
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}

	for _, review := range []struct {
		stage   string
		verdict string
	}{
		{stage: "pre_launch", verdict: "revise"},
		{stage: "pre_launch", verdict: "launch_full"},
		{stage: "pre_launch", verdict: "block"},
		{stage: "post_run", verdict: "revise"},
	} {
		if _, err := db.Store.CreateCriticReview(ctx, research.CreateCriticReviewParams{
			IterationID:       iteration.ID,
			ReviewedGitSHA:    "abc123",
			ReviewStage:       review.stage,
			Verdict:           review.verdict,
			FeedbackJSON:      []byte(`{"summary":"ok"}`),
			Confidence:        0.8,
			FlaggedIssuesJSON: []byte(`[]`),
		}); err != nil {
			t.Fatalf("create critic review %s/%s: %v", review.stage, review.verdict, err)
		}
	}

	rate, count, err := db.Store.GetCriticReviseRate(ctx, time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("get critic revise rate: %v", err)
	}
	if count != 3 || math.Abs(rate-(1.0/3.0)) > 0.000001 {
		t.Fatalf("unexpected rate=%v count=%d", rate, count)
	}
}

func TestGetCriticReviseRateNoReviews(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	rate, count, err := db.Store.GetCriticReviseRate(ctx, time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("get critic revise rate: %v", err)
	}
	if rate != 0 || count != 0 {
		t.Fatalf("expected zero rate and count, got rate=%v count=%d", rate, count)
	}
}
