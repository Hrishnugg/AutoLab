package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/discoverymesh"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/scout"
	"github.com/Hrishnugg/AutoLab/internal/taste"
	"github.com/go-chi/chi/v5"
)

func TestHealthz(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()

	handler.Healthz(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
}

func TestLogCriticReviseRateAlertWarnsBelowThreshold(t *testing.T) {
	var logs bytes.Buffer
	handler := &Handler{
		logger:                slog.New(slog.NewTextHandler(&logs, nil)),
		criticReviseRateAlert: 0.3,
	}

	handler.logCriticReviseRateAlert(research.ControlPlaneMetrics{
		CriticReviseRate24h:  0.2,
		CriticReviewCount24h: 10,
	})

	output := logs.String()
	if !strings.Contains(output, "critic revise-rate below threshold") || !strings.Contains(output, "rate=0.2") || !strings.Contains(output, "threshold=0.3") {
		t.Fatalf("expected critic revise-rate warning, got %q", output)
	}
}

func TestLogCriticReviseRateAlertSuppressesHealthyOrLowSample(t *testing.T) {
	tests := []research.ControlPlaneMetrics{
		{CriticReviseRate24h: 0.3, CriticReviewCount24h: 10},
		{CriticReviseRate24h: 0.1, CriticReviewCount24h: 9},
	}

	for _, metrics := range tests {
		var logs bytes.Buffer
		handler := &Handler{
			logger:                slog.New(slog.NewTextHandler(&logs, nil)),
			criticReviseRateAlert: 0.3,
		}

		handler.logCriticReviseRateAlert(metrics)
		if logs.Len() != 0 {
			t.Fatalf("expected no warning for metrics %+v, got %q", metrics, logs.String())
		}
	}
}

func TestReadyzReturnsServiceUnavailableWhenCheckFails(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		func(context.Context) error {
			return context.DeadlineExceeded
		},
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil, nil,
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
	rerunErr  error
	rerunRun  research.ExperimentRunDetail
}

func (s stubEngineerController) Cancel(context.Context, string) error {
	return s.cancelErr
}

func (s stubEngineerController) Pause(context.Context, string) error {
	return s.pauseErr
}

func (s stubEngineerController) Rerun(context.Context, string) (research.ExperimentRunDetail, error) {
	return s.rerunRun, s.rerunErr
}

type stubArchitectRunner struct {
	result      architect.RunResult
	err         error
	lastRequest architect.RunRequest
}

func (s *stubArchitectRunner) Run(_ context.Context, req architect.RunRequest) (architect.RunResult, error) {
	s.lastRequest = req
	return s.result, s.err
}

type stubTasteService struct {
	comparisonResult      taste.ComparisonResult
	outcomeBackfillResult taste.OutcomeBackfillResult
	lastComparisonRequest taste.ComparisonRequest
	lastOutcomeRequest    taste.OutcomeBackfillRequest
}

func (s *stubTasteService) RunBacktest(context.Context, taste.BacktestRequest) (taste.BacktestResult, error) {
	return taste.BacktestResult{}, nil
}

func (s *stubTasteService) RunComparison(_ context.Context, req taste.ComparisonRequest) (taste.ComparisonResult, error) {
	s.lastComparisonRequest = req
	return s.comparisonResult, nil
}

func (s *stubTasteService) RunConvergence(context.Context, taste.ConvergenceRequest) (taste.ConvergenceResult, error) {
	return taste.ConvergenceResult{}, nil
}

func (s *stubTasteService) RunInternalConsistency(context.Context, taste.InternalConsistencyRequest) (taste.InternalConsistencyResult, error) {
	return taste.InternalConsistencyResult{}, nil
}

func (s *stubTasteService) RunOutcomeBackfill(_ context.Context, req taste.OutcomeBackfillRequest) (taste.OutcomeBackfillResult, error) {
	s.lastOutcomeRequest = req
	return s.outcomeBackfillResult, nil
}

func TestGetExperimentReturnsDetail(t *testing.T) {
	now := time.Now().UTC()
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil,
		nil, nil, nil,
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
		nil, nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/experiments/exp-1", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", "exp-1")))
	recorder := httptest.NewRecorder()

	handler.GetExperiment(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestRunTasteComparisonRunsComparator(t *testing.T) {
	tasteService := &stubTasteService{
		comparisonResult: taste.ComparisonResult{ComparisonRunID: "cmp-1", Status: "succeeded"},
	}
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, tasteService, nil, nil, nil,
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/taste/compare", strings.NewReader(`{
		"baseline_version_id":"v1",
		"candidate_version_id":"v2",
		"sample_limit":25
	}`))
	recorder := httptest.NewRecorder()

	handler.RunTasteComparison(recorder, request)

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d", recorder.Code)
	}
	if tasteService.lastComparisonRequest.BaselineVersionID != "v1" || tasteService.lastComparisonRequest.CandidateVersionID != "v2" {
		t.Fatalf("unexpected comparison request: %+v", tasteService.lastComparisonRequest)
	}
}

func TestRunTasteOutcomeBackfillRunsBackfiller(t *testing.T) {
	tasteService := &stubTasteService{
		outcomeBackfillResult: taste.OutcomeBackfillResult{Processed: 4, Updated: 3},
	}
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, tasteService, nil, nil, nil,
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/taste/outcomes/backfill", strings.NewReader(`{"limit":10,"async":false}`))
	recorder := httptest.NewRecorder()

	handler.RunTasteOutcomeBackfill(recorder, request)

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d", recorder.Code)
	}
	if tasteService.lastOutcomeRequest.Limit != 10 {
		t.Fatalf("unexpected backfill request: %+v", tasteService.lastOutcomeRequest)
	}
}

func TestPauseExperimentReturnsConflictWhenUnsupported(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil,
		nil, nil, nil, nil,
		stubEngineerController{pauseErr: providers.ErrPauseUnsupported},
		nil, nil, nil, nil, nil, nil, nil, nil,
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/experiments/exp-1/pause", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", "exp-1")))
	recorder := httptest.NewRecorder()

	handler.PauseExperiment(recorder, request)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d", recorder.Code)
	}
}

func TestUpdateDiscoveryDirectionWatchStatusRejectsInvalidStatus(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, research.NewStore(nil),
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/discovery/directions/dir-1/status", strings.NewReader(`{"status":"unknown"}`))
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("direction_key", "dir-1")))
	recorder := httptest.NewRecorder()

	handler.UpdateDiscoveryDirectionWatchStatus(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}
}

func TestUpdateDiscoveryDirectionWatchStatusRequiresDirectionKey(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, research.NewStore(nil),
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/discovery/directions//status", strings.NewReader(`{"status":"paused"}`))
	recorder := httptest.NewRecorder()

	handler.UpdateDiscoveryDirectionWatchStatus(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}
}

func TestGetDiscoveryDirectionDetailRequiresDirectionKey(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, research.NewStore(nil),
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/discovery/directions/", nil)
	recorder := httptest.NewRecorder()

	handler.GetDiscoveryDirectionDetail(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}
}

func TestListDiscoveryDirectionPlansRequiresDirectionKey(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, research.NewStore(nil),
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/discovery/directions//plans", nil)
	recorder := httptest.NewRecorder()

	handler.ListDiscoveryDirectionPlans(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}
}

func TestGetDiscoveryDirectionPlanRequiresID(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, research.NewStore(nil),
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/discovery/plans/", nil)
	recorder := httptest.NewRecorder()

	handler.GetDiscoveryDirectionPlan(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}
}

func routeContext(key, value string) *chi.Context {
	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add(key, value)
	return routeCtx
}

type stubScoutRunner struct {
	result scout.RunResult
	err    error
}

type stubDiscoveryPlanner struct {
	lastListTasksParams research.ListDiscoveryTasksParams
	listTasks           []research.DiscoveryTask
	listTasksErr        error
}

func (s *stubDiscoveryPlanner) PlanBatch(context.Context, discoverymesh.BatchRequest) (discoverymesh.BatchResult, error) {
	return discoverymesh.BatchResult{}, nil
}

func (s *stubDiscoveryPlanner) WaitBatch(context.Context, string) (discoverymesh.BatchResult, error) {
	return discoverymesh.BatchResult{}, nil
}

func (s *stubDiscoveryPlanner) RunMerge(context.Context, discoverymesh.MergeRequest) (discoverymesh.MergeResult, error) {
	return discoverymesh.MergeResult{}, nil
}

func (s *stubDiscoveryPlanner) ExecuteWorkflowTask(context.Context) (any, error) {
	return nil, nil
}

func (s *stubDiscoveryPlanner) GetBatch(context.Context, string) (research.DiscoveryBatch, bool, error) {
	return research.DiscoveryBatch{}, false, nil
}

func (s *stubDiscoveryPlanner) ListTasks(_ context.Context, params research.ListDiscoveryTasksParams) ([]research.DiscoveryTask, error) {
	s.lastListTasksParams = params
	return s.listTasks, s.listTasksErr
}

func (s *stubDiscoveryPlanner) GetTask(context.Context, string) (research.DiscoveryTask, bool, error) {
	return research.DiscoveryTask{}, false, nil
}

func (s *stubDiscoveryPlanner) ListScoutEvidence(context.Context, research.ListScoutEvidenceParams) ([]research.ScoutEvidence, error) {
	return nil, nil
}

func (s *stubDiscoveryPlanner) RequeueRunningTasks(context.Context) error {
	return nil
}

func (s stubScoutRunner) Run(context.Context, scout.RunRequest) (scout.RunResult, error) {
	return s.result, s.err
}

func TestRunScoutReturnsAsyncJob(t *testing.T) {
	jobManager := jobs.NewManager(testLogger())
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil,
		stubScoutRunner{result: scout.RunResult{Processed: 1, Triaged: 1}},
		nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		jobManager,
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scout/run", strings.NewReader(`{"limit":1,"async":true}`))
	recorder := httptest.NewRecorder()

	handler.RunScout(recorder, request)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d", recorder.Code)
	}

	var response struct {
		Job jobs.Snapshot `json:"job"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Job.ID == "" {
		t.Fatal("expected job id")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		job, ok := jobManager.Get(response.Job.ID)
		if !ok {
			t.Fatal("expected job to exist")
		}
		if job.Status == jobs.StatusSucceeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish, last status=%s", job.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestListDiscoveryTasksPassesDirectionKeyFilter(t *testing.T) {
	planner := &stubDiscoveryPlanner{}
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, planner, nil, nil,
		nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		nil,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/discovery/tasks?direction_key=agents::planner", nil)
	recorder := httptest.NewRecorder()

	handler.ListDiscoveryTasks(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
	if planner.lastListTasksParams.DirectionKey != "agents::planner" {
		t.Fatalf("expected direction_key filter to be forwarded, got %#v", planner.lastListTasksParams)
	}
}

func TestRunScoutDefaultsToSynchronousExecution(t *testing.T) {
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil,
		stubScoutRunner{result: scout.RunResult{Processed: 1, Triaged: 1}},
		nil, nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		jobs.NewManager(testLogger()),
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scout/run", strings.NewReader(`{"limit":1}`))
	recorder := httptest.NewRecorder()

	handler.RunScout(recorder, request)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d", recorder.Code)
	}

	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if _, ok := response["job"]; ok {
		t.Fatalf("expected synchronous response without job handle, got %v", response)
	}
	if processed, ok := response["processed"].(float64); !ok || processed != 1 {
		t.Fatalf("expected processed=1, got %v", response["processed"])
	}
}

func TestRunArchitectThreadPlanDefaultsToThreadPlanMode(t *testing.T) {
	architectRunner := &stubArchitectRunner{
		result: architect.RunResult{Processed: 1, PlannedThreads: 1},
	}
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil,
		nil,
		architectRunner,
		nil, nil,
		nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		jobs.NewManager(testLogger()),
	)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/architect/threads/run", strings.NewReader(`{"thread_id":"thread-1","trigger_kind":"report_published"}`))
	recorder := httptest.NewRecorder()

	handler.RunArchitectThreadPlan(recorder, request)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d", recorder.Code)
	}
	if architectRunner.lastRequest.Mode != architect.RunModeThreadPlan {
		t.Fatalf("expected thread plan mode, got %#v", architectRunner.lastRequest)
	}
	if architectRunner.lastRequest.ThreadID != "thread-1" {
		t.Fatalf("expected thread_id to be forwarded, got %#v", architectRunner.lastRequest)
	}
	if architectRunner.lastRequest.TriggerKind != "report_published" {
		t.Fatalf("expected trigger_kind to be forwarded, got %#v", architectRunner.lastRequest)
	}
}

func TestGetJobReturnsSnapshot(t *testing.T) {
	jobManager := jobs.NewManager(testLogger())
	job := jobManager.Submit("scout.run", func(context.Context) (any, error) {
		return map[string]any{"processed": 1}, nil
	})

	deadline := time.Now().Add(2 * time.Second)
	for {
		snapshot, ok := jobManager.Get(job.ID)
		if !ok {
			t.Fatal("expected job to exist")
		}
		if snapshot.Status == jobs.StatusSucceeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish, last status=%s", snapshot.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}

	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		jobManager,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/jobs/"+job.ID, nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", job.ID)))
	recorder := httptest.NewRecorder()

	handler.GetJob(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestGetJobReturnsServerErrorWhenPersistentStoreFails(t *testing.T) {
	jobManager := jobs.NewManager(testLogger(), &research.Store{})
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		jobManager,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/jobs/job-1", nil)
	request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeContext("id", "job-1")))
	recorder := httptest.NewRecorder()

	handler.GetJob(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", recorder.Code)
	}
}

func TestListJobsReturnsServerErrorWhenPersistentStoreFails(t *testing.T) {
	jobManager := jobs.NewManager(testLogger(), &research.Store{})
	handler := NewHandler(
		testLogger(),
		nil,
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil, nil, nil,
		jobManager,
	)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/jobs", nil)
	recorder := httptest.NewRecorder()

	handler.ListJobs(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", recorder.Code)
	}
}

func TestListExperimentsQueryUsesLatestRunCreationOrdering(t *testing.T) {
	if !strings.Contains(listExperimentsBaseQuery, "ORDER BY er.created_at DESC, er.updated_at DESC") {
		t.Fatalf("expected list experiments query to order latest run by created_at, query=%s", listExperimentsBaseQuery)
	}
	if !strings.Contains(listExperimentsBaseQuery, "COALESCE(") || !strings.Contains(listExperimentsBaseQuery, "CASE latest_run.status") {
		t.Fatalf("expected list experiments query to derive experiment status from latest run, query=%s", listExperimentsBaseQuery)
	}
}

func TestBuildListResearchItemsQueryIncludesRequestedFilters(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/research-items?status=threaded&kind=paper&domain=ml&source=semantic_scholar&limit=10", nil)

	query, args := buildListResearchItemsQuery(request)
	for _, want := range []string{
		"research_items.status = $1",
		"research_items.kind = $2",
		"research_items.domain = $3",
		"research_items.source = $4",
		"LIMIT $5",
	} {
		if !strings.Contains(query, want) {
			t.Fatalf("expected query to contain %q, query=%s", want, query)
		}
	}

	if len(args) != 5 {
		t.Fatalf("expected 5 args, got %d", len(args))
	}
}

func TestBuildListThreadsQueryIncludesRequestedFilters(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/threads?status=active&dispatch_policy=hold&portfolio_tier=moonshot&limit=15", nil)

	query, args := buildListThreadsQuery(request)
	for _, want := range []string{
		"t.status = $1",
		"COALESCE(ta.dispatch_policy, 'eligible') = $2",
		"COALESCE(ta.portfolio_tier, 'core') = $3",
		"LIMIT $4",
	} {
		if !strings.Contains(query, want) {
			t.Fatalf("expected query to contain %q, query=%s", want, query)
		}
	}

	if len(args) != 4 {
		t.Fatalf("expected 4 args, got %d", len(args))
	}
}

func TestBuildListExperimentsQueryIncludesRequestedFilters(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/experiments?status=succeeded&provider_name=mock&proposal_id=proposal-1&thread_id=thread-1&latest_run_status=succeeded&failure_class=timeout&limit=12", nil)

	query, args := buildListExperimentsQuery(request)
	for _, want := range []string{
		"experiment_list.status = $1",
		"experiment_list.provider_name = $2",
		"experiment_list.proposal_id = $3",
		"experiment_list.thread_id = $4",
		"experiment_list.latest_run_status = $5",
		"experiment_list.latest_run_failure_class = $6",
		"LIMIT $7",
	} {
		if !strings.Contains(query, want) {
			t.Fatalf("expected query to contain %q, query=%s", want, query)
		}
	}

	if len(args) != 7 {
		t.Fatalf("expected 7 args, got %d", len(args))
	}
}
