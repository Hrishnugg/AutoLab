package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func newEngineerTestHandler(db *testdb.DB) *Handler {
	return NewHandler(
		testLogger(),
		nil,
		db.Pool, nil, nil, nil, nil, db.Store,
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)
}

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

func TestGetEngineerSessionForExperimentRequiresDatabase(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, research.NewStore(nil),
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/experiments/experiment-1/engineer-session", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", "experiment-1")))
	recorder := httptest.NewRecorder()

	handler.GetEngineerSessionForExperiment(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", recorder.Code)
	}
}

func TestGetEngineerSessionForExperimentReturnsNullWhenAbsent(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)
	handler := newEngineerTestHandler(db)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/experiments/"+experiment.ID+"/engineer-session", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", experiment.ID)))
	recorder := httptest.NewRecorder()

	handler.GetEngineerSessionForExperiment(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `"session":null`) {
		t.Fatalf("expected null session envelope, got %q", body)
	}
}

func TestGetEngineerSessionForExperimentReturnsEnrichedSession(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)
	if err := db.Store.SetExperimentWorkspace(ctx, experiment.ID, "/tmp/autolab/thread/experiment", "/tmp/autolab/thread/experiment"); err != nil {
		t.Fatalf("set experiment workspace: %v", err)
	}
	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
		Status:          "running",
		MetadataJSON:    []byte(`{"seed":"api"}`),
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	handler := newEngineerTestHandler(db)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/experiments/"+experiment.ID+"/engineer-session", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", experiment.ID)))
	recorder := httptest.NewRecorder()

	handler.GetEngineerSessionForExperiment(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, session.ID) || !strings.Contains(body, `"workspace_path":"/tmp/autolab/thread/experiment"`) || !strings.Contains(body, `"opencode_version":"v1.4.11"`) {
		t.Fatalf("unexpected response body %q", body)
	}
}

func TestListEngineerIterationsForSessionReturnsEnvelope(t *testing.T) {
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
	if _, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Mode:            "build",
		CriticVerdict:   "launch_full",
	}); err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}
	handler := newEngineerTestHandler(db)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/engineer-sessions/"+session.ID+"/iterations", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("sessionId", session.ID)))
	recorder := httptest.NewRecorder()

	handler.ListEngineerIterationsForSession(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `"iterations"`) || !strings.Contains(body, `"critic_verdict":"launch_full"`) {
		t.Fatalf("unexpected response body %q", body)
	}
}

func TestListEngineerToolCallsForIterationReturnsEnvelope(t *testing.T) {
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
	started := time.Now().UTC()
	finished := started.Add(250 * time.Millisecond)
	if _, _, err := db.Store.UpsertEngineerToolCall(ctx, research.UpsertEngineerToolCallParams{
		IterationID:       iteration.ID,
		OpencodeMessageID: "msg-1",
		OpencodePartID:    "part-1",
		ToolName:          "autolab_fetch_proposal_context",
		ToolSource:        "mcp_autolab",
		Status:            "completed",
		InputJSON:         []byte(`{"query":"proposal"}`),
		OutputTruncated:   "ok",
		OutputBytesTotal:  2,
		DurationMS:        250,
		StartedAt:         &started,
		FinishedAt:        &finished,
	}); err != nil {
		t.Fatalf("upsert engineer tool call: %v", err)
	}
	handler := newEngineerTestHandler(db)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/engineer-iterations/"+iteration.ID+"/tool-calls?limit=5", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("iterationId", iteration.ID)))
	recorder := httptest.NewRecorder()

	handler.ListEngineerToolCallsForIteration(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	var envelope struct {
		ToolCalls []research.EngineerToolCall `json:"tool_calls"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(envelope.ToolCalls) != 1 || envelope.ToolCalls[0].ToolName != "autolab_fetch_proposal_context" || envelope.ToolCalls[0].ToolSource != "mcp_autolab" {
		t.Fatalf("unexpected tool-call response: %+v", envelope.ToolCalls)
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
