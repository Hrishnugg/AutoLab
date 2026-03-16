package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/go-chi/chi/v5"
)

func TestHealthz(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil,
		nil, nil, nil, nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()

	handler.Healthz(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
}

func TestReadyzReturnsServiceUnavailableWhenCheckFails(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		func(context.Context) error {
			return context.DeadlineExceeded
		},
		nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil,
		nil, nil, nil, nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	recorder := httptest.NewRecorder()

	handler.Readyz(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d", http.StatusServiceUnavailable, recorder.Code)
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type stubEngineerReader struct {
	detail research.ExperimentDetail
	err    error
}

func (s stubEngineerReader) GetExperiment(context.Context, string) (research.ExperimentDetail, error) {
	return s.detail, s.err
}

type stubEngineerController struct {
	cancelErr error
	pauseErr  error
}

func (s stubEngineerController) Cancel(context.Context, string) error {
	return s.cancelErr
}

func (s stubEngineerController) Pause(context.Context, string) error {
	return s.pauseErr
}

func TestGetExperimentReturnsDetail(t *testing.T) {
	now := time.Now().UTC()
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil, nil,
		stubEngineerReader{
			detail: research.ExperimentDetail{
				Experiment: research.Experiment{
					ID:           "exp-1",
					ProposalID:   "proposal-1",
					ThreadID:     "thread-1",
					Name:         "Experiment",
					Objective:    "Objective",
					TemplateName: "paper_reproduction_v1",
					Status:       "running",
					BudgetCents:  2500,
				},
				Runs: []research.ExperimentRunDetail{{
					ID:               "run-1",
					ProviderName:     "local_python",
					Status:           "running",
					WorkspaceURI:     "file:///tmp/workspace",
					MetricsJSON:      json.RawMessage(`{"score":0.9}`),
					ProviderMetadata: json.RawMessage(`{"provider":"local_python"}`),
					CreatedAt:        now,
					UpdatedAt:        now,
				}},
			},
		},
		nil,
		nil, nil, nil, nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/experiments/exp-1", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", "exp-1")))
	recorder := httptest.NewRecorder()

	handler.GetExperiment(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestPauseExperimentReturnsConflictWhenUnsupported(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil,
		stubEngineerController{pauseErr: providers.ErrPauseUnsupported},
		nil, nil, nil, nil,
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/experiments/exp-1/pause", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", "exp-1")))
	recorder := httptest.NewRecorder()

	handler.PauseExperiment(recorder, request)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", recorder.Code)
	}
}

func routeContext(key, value string) *chi.Context {
	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add(key, value)
	return routeCtx
}
