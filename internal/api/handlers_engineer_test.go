package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestListCriticReviewsForIterationRequiresDatabase(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, research.NewStore(nil),
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/engineer-iterations/iteration-1/critic-reviews", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("iterationId", "iteration-1")))
	recorder := httptest.NewRecorder()

	handler.ListCriticReviewsForIteration(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", recorder.Code)
	}
}

func TestListCriticReviewsForIterationReturnsReviewsEnvelope(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}
	if _, err := db.Store.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:       iteration.ID,
		ReviewedGitSHA:    "deadbeef",
		ReviewStage:       "pre_launch",
		Verdict:           "launch_full",
		FeedbackJSON:      []byte(`{"summary":"ok"}`),
		Confidence:        0.91,
		FlaggedIssuesJSON: []byte(`[]`),
	}); err != nil {
		t.Fatalf("create critic review: %v", err)
	}

	handler := NewHandler(
		testLogger(),
		nil,
		db.Pool, nil, nil, nil, nil, db.Store,
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/engineer-iterations/"+iteration.ID+"/critic-reviews", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("iterationId", iteration.ID)))
	recorder := httptest.NewRecorder()

	handler.ListCriticReviewsForIteration(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if body := recorder.Body.String(); body == "" || !strings.Contains(body, "\"reviews\"") || !strings.Contains(body, "\"launch_full\"") {
		t.Fatalf("unexpected response body %q", body)
	}
}
