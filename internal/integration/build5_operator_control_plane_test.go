package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/api"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/httpserver"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/google/uuid"
)

func TestBuild5OperatorControlPlane(t *testing.T) {
	if os.Getenv("AUTOLAB_RUN_DB_INTEGRATION") == "" {
		t.Skip("set AUTOLAB_RUN_DB_INTEGRATION=1 to run the database-backed Build 5 integration harness")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	env := newIntegrationDB(t, ctx)
	t.Cleanup(func() {
		env.Close(context.Background())
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	artifactStore := storage.NewLocalStore(env.artifactsDir)
	engineerService := engineer.NewService(
		logger,
		env.store,
		providers.NewRegistry(providers.NewMockProvider()),
		artifactStore,
		engineer.ServiceConfig{
			WorkspacesDir:   env.workspacesDir,
			DefaultProvider: "mock",
		},
	)

	jobManager := jobs.NewManager(logger, env.store)
	jobManager.Register("architect_thread_plan", func(context.Context, json.RawMessage) (any, error) {
		return map[string]any{"planned_threads": 1}, nil
	})

	jobCtx, jobCancel := context.WithCancel(ctx)
	defer jobCancel()
	go jobManager.Run(jobCtx)

	handler := api.NewHandler(
		logger,
		nil,
		env.pool,
		nil,
		nil,
		nil,
		nil,
		env.store,
		nil,
		nil,
		nil,
		nil,
		nil,
		engineerService,
		engineerService,
		engineerService,
		engineerService,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		jobManager,
	).WithArtifactStore(artifactStore)

	server := httptest.NewServer(httpserver.NewRouter(handler, 0))
	defer server.Close()

	researchItemID := seedResearchItem(t, ctx, env.pool)
	thread, created, err := env.store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: researchItemID,
		Slug:           "build5-operator-thread",
		Title:          "Build 5 Operator Thread",
		Goal:           "Exercise the operator control plane against a migrated database.",
		Priority:       7,
		Domain:         "ml",
		OwnerKind:      "architect",
		OwnerRef:       "integration-build5",
		MetadataJSON:   json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("ensure thread: %v", err)
	}
	if !created {
		t.Fatal("expected fresh thread for Build 5 integration")
	}

	proposal, created, err := env.store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: researchItemID,
		Title:                "Build 5 Operator Proposal",
		Summary:              "Seed proposal for operator control plane coverage.",
		Hypothesis:           "Operator APIs should expose runs, artifacts, traces, and overrides coherently.",
		ExecutionPlanJSON:    json.RawMessage(`{"phases":[{"name":"setup","goal":"create durable experiment state"}]}`),
		BaselinesJSON:        json.RawMessage(`[]`),
		EvaluationPlanJSON:   json.RawMessage(`{"success_criteria":["operator endpoints respond","audit events persist"]}`),
		ComputeEstimateJSON:  json.RawMessage(`{"tier":"small","expected_runtime":"5m","provider_hint":"mock","execution_mode":"mock"}`),
		RiskAssessmentJSON:   json.RawMessage(`{"risks":["broken operator wiring"]}`),
		Status:               "approved",
		CreatedBy:            "integration-build5",
	})
	if err != nil {
		t.Fatalf("create proposal: %v", err)
	}
	if !created {
		t.Fatal("expected fresh proposal for Build 5 integration")
	}

	if err := env.store.UpsertThreadAllocation(ctx, research.UpsertThreadAllocationParams{
		ThreadID:               thread.ID,
		PortfolioTier:          "core",
		QueuePriority:          70,
		DispatchPolicy:         "eligible",
		TargetBudgetCents:      4200,
		MaxParallelExperiments: 1,
		Rationale:              "integration baseline",
	}); err != nil {
		t.Fatalf("upsert strategic allocation: %v", err)
	}

	dispatchResult, err := engineerService.Dispatch(ctx, engineer.DispatchRequest{Limit: 5})
	if err != nil {
		t.Fatalf("dispatch experiment: %v", err)
	}
	if dispatchResult.Dispatched != 1 || len(dispatchResult.ExperimentIDs) != 1 {
		t.Fatalf("expected one dispatched experiment, got %+v", dispatchResult)
	}

	if _, err := engineerService.Sync(ctx, engineer.SyncRequest{Limit: 5}); err != nil {
		t.Fatalf("sync experiment: %v", err)
	}

	experimentID := dispatchResult.ExperimentIDs[0]
	experimentDetail, err := env.store.GetExperimentDetail(ctx, experimentID)
	if err != nil {
		t.Fatalf("get experiment detail: %v", err)
	}
	if len(experimentDetail.Runs) == 0 {
		t.Fatal("expected at least one experiment run")
	}
	initialRunID := experimentDetail.Runs[0].ID

	promptVersion, err := env.store.EnsurePromptVersion(ctx, research.EnsurePromptVersionParams{
		Name:             "integration-build5-reviewer",
		Role:             "reviewer",
		Version:          "v1",
		Template:         "Review the proposal",
		OutputSchemaJSON: json.RawMessage(`{"type":"object"}`),
		Status:           "active",
	})
	if err != nil {
		t.Fatalf("ensure prompt version: %v", err)
	}

	workflowRun, err := env.store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind: "review",
		TargetKind:   "proposal",
		TargetID:     &proposal.ID,
	})
	if err != nil {
		t.Fatalf("create workflow run: %v", err)
	}
	if _, err := env.store.CreateLLMRun(ctx, research.CreateLLMRunParams{
		WorkflowRunID:        &workflowRun.ID,
		PromptVersionID:      &promptVersion.ID,
		ModelProvider:        "openai",
		ModelName:            "gpt-5.4",
		InputTokens:          125,
		OutputTokens:         38,
		LatencyMS:            950,
		RequestPayloadJSON:   json.RawMessage(`{"messages":[{"role":"user","content":"review"}]}`),
		ResponsePayloadJSON:  json.RawMessage(`{"status":"ok"}`),
		StructuredOutputJSON: json.RawMessage(`{"recommendation":"approve"}`),
		Status:               "succeeded",
	}); err != nil {
		t.Fatalf("create llm run: %v", err)
	}
	if err := env.store.CompleteWorkflowRun(ctx, research.CompleteWorkflowRunParams{
		ID:                        workflowRun.ID,
		Status:                    jobs.StatusFailed,
		OutputPayloadJSON:         json.RawMessage(`{"reviewed":1}`),
		Error:                     "synthetic review failure",
		FailureClass:              "analysis",
		FailureStage:              "review",
		Retryable:                 true,
		RecommendedOperatorAction: "inspect_prompt_and_rerun",
	}); err != nil {
		t.Fatalf("complete workflow run: %v", err)
	}

	var escapeArtifactID string
	if err := env.pool.QueryRow(ctx, `
		INSERT INTO artifacts (
			owner_kind,
			owner_id,
			artifact_kind,
			storage_uri,
			content_type,
			checksum,
			size_bytes,
			metadata
		) VALUES (
			'experiment_run',
			$1::uuid,
			'figure',
			'file:///tmp/autolab-build5-escape.txt',
			'text/plain',
			'escape',
			6,
			'{}'::jsonb
		)
		RETURNING id::text
	`, initialRunID).Scan(&escapeArtifactID); err != nil {
		t.Fatalf("insert escape artifact: %v", err)
	}

	statusCode, payload := apiJSON(t, server, http.MethodGet, "/api/v1/control-plane/overview", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("overview status=%d payload=%v", statusCode, payload)
	}
	overview := payload["overview"].(map[string]any)
	if overview["generated_at"] == nil {
		t.Fatalf("expected generated_at in overview, got %v", overview)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/prompt-versions?role=reviewer", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("prompt versions status=%d payload=%v", statusCode, payload)
	}
	if len(payload["items"].([]any)) == 0 {
		t.Fatalf("expected prompt versions, got %v", payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/llm-runs?workflow_kind=review", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("llm runs status=%d payload=%v", statusCode, payload)
	}
	llmRuns := payload["items"].([]any)
	if len(llmRuns) == 0 {
		t.Fatalf("expected llm run list items, got %v", payload)
	}
	llmRunID := llmRuns[0].(map[string]any)["id"].(string)

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/llm-runs/"+llmRunID, nil)
	if statusCode != http.StatusOK {
		t.Fatalf("llm run detail status=%d payload=%v", statusCode, payload)
	}
	if payload["llm_run"].(map[string]any)["request_payload"] == nil {
		t.Fatalf("expected llm run detail payloads, got %v", payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/jobs?workflow_kind=review&failure_class=analysis", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("jobs status=%d payload=%v", statusCode, payload)
	}
	jobItems := payload["items"].([]any)
	if len(jobItems) == 0 {
		t.Fatalf("expected job items, got %v", payload)
	}
	if got := jobItems[0].(map[string]any)["failure_class"]; got != "analysis" {
		t.Fatalf("expected failure_class=analysis, got %v", got)
	}

	statusCode, payload = apiJSON(t, server, http.MethodPut, "/api/v1/admin/allocations/threads/"+thread.ID+"/override", map[string]any{
		"portfolio_tier":           "moonshot",
		"queue_priority":           95,
		"dispatch_policy":          "hold",
		"target_budget_cents":      9000,
		"max_parallel_experiments": 2,
		"rationale":                "integration override",
		"updated_by":               "integration-build5",
	})
	if statusCode != http.StatusAccepted {
		t.Fatalf("put override status=%d payload=%v", statusCode, payload)
	}
	allocation := payload["allocation"].(map[string]any)
	if allocation["source_kind"] != "manual_override" {
		t.Fatalf("expected manual override source, got %v", allocation)
	}

	statusCode, payload = apiJSON(t, server, http.MethodDelete, "/api/v1/admin/allocations/threads/"+thread.ID+"/override", nil)
	if statusCode != http.StatusAccepted {
		t.Fatalf("delete override status=%d payload=%v", statusCode, payload)
	}
	effectiveAllocation := payload["effective_allocation"].(map[string]any)
	if effectiveAllocation["source_kind"] != "strategic" {
		t.Fatalf("expected strategic fallback after delete, got %v", effectiveAllocation)
	}

	statusCode, payload = apiJSON(t, server, http.MethodPost, "/api/v1/admin/threads/"+thread.ID+"/replan", nil)
	if statusCode != http.StatusAccepted {
		t.Fatalf("replan status=%d payload=%v", statusCode, payload)
	}
	replanJob := payload["job"].(map[string]any)
	replanJobID := replanJob["id"].(string)
	waitForHTTPJob(t, server, replanJobID)

	statusCode, payload = apiJSON(t, server, http.MethodPost, "/api/v1/experiments/"+experimentID+"/rerun", nil)
	if statusCode != http.StatusAccepted {
		t.Fatalf("rerun status=%d payload=%v", statusCode, payload)
	}
	rerunRunID := payload["run"].(map[string]any)["id"].(string)

	if _, err := engineerService.Sync(ctx, engineer.SyncRequest{Limit: 5}); err != nil {
		t.Fatalf("sync rerun: %v", err)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/artifacts?owner_kind=experiment_run", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("artifacts status=%d payload=%v", statusCode, payload)
	}
	if len(payload["items"].([]any)) == 0 {
		t.Fatalf("expected artifact items, got %v", payload)
	}

	artifactItems, _, err := env.store.ListArtifacts(ctx, research.ListArtifactsParams{
		Limit:     20,
		OwnerKind: "experiment_run",
		OwnerID:   rerunRunID,
	})
	if err != nil {
		t.Fatalf("list rerun artifacts: %v", err)
	}
	if len(artifactItems) == 0 {
		t.Fatal("expected rerun artifacts after sync")
	}
	artifactID := artifactItems[0].ID

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/artifacts/"+artifactID, nil)
	if statusCode != http.StatusOK {
		t.Fatalf("artifact detail status=%d payload=%v", statusCode, payload)
	}
	if payload["artifact"].(map[string]any)["storage_uri"] != nil {
		t.Fatalf("artifact detail should not expose storage_uri, got %v", payload)
	}

	contentStatus, contentBody := apiBytes(t, server, http.MethodGet, "/api/v1/artifacts/"+artifactID+"/content", nil)
	if contentStatus != http.StatusOK {
		t.Fatalf("artifact content status=%d body=%s", contentStatus, string(contentBody))
	}
	if len(contentBody) == 0 {
		t.Fatal("expected artifact content bytes")
	}

	contentStatus, _ = apiBytes(t, server, http.MethodGet, "/api/v1/artifacts/"+escapeArtifactID+"/content", nil)
	if contentStatus != http.StatusBadRequest {
		t.Fatalf("expected bad request for escaped artifact content, got %d", contentStatus)
	}

	contentStatus, _ = apiBytes(t, server, http.MethodGet, "/api/v1/artifacts/"+uuid.NewString()+"/content", nil)
	if contentStatus != http.StatusNotFound {
		t.Fatalf("expected not found for unknown artifact content, got %d", contentStatus)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/audit-events", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("audit events status=%d payload=%v", statusCode, payload)
	}
	auditItems := payload["items"].([]any)
	if len(auditItems) < 3 {
		t.Fatalf("expected audit events from operator mutations, got %v", payload)
	}
	eventTypes := make(map[string]bool)
	for _, raw := range auditItems {
		item := raw.(map[string]any)
		eventTypes[item["event_type"].(string)] = true
	}
	for _, eventType := range []string{
		"thread_allocation_override.upserted",
		"thread_allocation_override.deleted",
		"thread.replan_scheduled",
		"experiment.rerun_requested",
	} {
		if !eventTypes[eventType] {
			t.Fatalf("expected audit event %q, got %v", eventType, eventTypes)
		}
	}
}

func apiJSON(t *testing.T, server *httptest.Server, method, path string, payload any) (int, map[string]any) {
	t.Helper()

	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal request payload: %v", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, server.URL+path, body)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if len(raw) == 0 {
		return resp.StatusCode, map[string]any{}
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode json response: %v body=%s", err, string(raw))
	}
	return resp.StatusCode, decoded
}

func apiBytes(t *testing.T, server *httptest.Server, method, path string, payload any) (int, []byte) {
	t.Helper()

	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal request payload: %v", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, server.URL+path, body)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, path, err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return resp.StatusCode, raw
}

func waitForHTTPJob(t *testing.T, server *httptest.Server, jobID string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		statusCode, payload := apiJSON(t, server, http.MethodGet, "/api/v1/jobs/"+jobID, nil)
		if statusCode != http.StatusOK {
			t.Fatalf("job detail status=%d payload=%v", statusCode, payload)
		}
		job := payload["job"].(map[string]any)
		status := strings.TrimSpace(job["status"].(string))
		if status == jobs.StatusSucceeded {
			return
		}
		if status == jobs.StatusFailed {
			t.Fatalf("job %s failed: %v", jobID, payload)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for job %s", jobID)
}
