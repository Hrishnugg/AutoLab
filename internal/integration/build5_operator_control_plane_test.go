package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

type namedComputeProvider struct {
	name     string
	provider providers.ComputeProvider
}

func (p namedComputeProvider) Name() string {
	return p.name
}

func (p namedComputeProvider) Capabilities() providers.ProviderCapabilities {
	return p.provider.Capabilities()
}

func (p namedComputeProvider) LaunchRun(ctx context.Context, spec providers.MaterializedRunSpec) (providers.ProviderRun, error) {
	return p.provider.LaunchRun(ctx, spec)
}

func (p namedComputeProvider) GetRun(ctx context.Context, providerRunID string) (providers.ProviderRunStatus, error) {
	return p.provider.GetRun(ctx, providerRunID)
}

func (p namedComputeProvider) CancelRun(ctx context.Context, providerRunID string) error {
	return p.provider.CancelRun(ctx, providerRunID)
}

func (p namedComputeProvider) PauseRun(ctx context.Context, providerRunID string) error {
	return p.provider.PauseRun(ctx, providerRunID)
}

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
	mockProvider := providers.NewMockProvider()
	engineerService := engineer.NewService(
		logger,
		env.store,
		providers.NewRegistry(
			mockProvider,
			namedComputeProvider{name: "local_python", provider: mockProvider},
		),
		artifactStore,
		engineer.ServiceConfig{
			WorkspacesDir:   env.workspacesDir,
			DefaultProvider: "local_python",
		},
	)

	jobManager := jobs.NewManager(logger, env.store)
	jobManager.Register("architect_thread_plan", func(context.Context, json.RawMessage) (any, error) {
		return map[string]any{"planned_threads": 1}, nil
	})
	jobManager.Register("manifest_refresh", func(context.Context, json.RawMessage) (any, error) {
		return nil, errors.New("manifest rebuild timed out")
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

	server := httptest.NewServer(httpserver.NewRouterWithOptions(handler, httpserver.RouterOptions{
		AdminToken: integrationAdminToken,
	}))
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
		ComputeEstimateJSON:  json.RawMessage(`{"tier":"small","expected_runtime":"5m","gpu_class":"cpu","provider_hint":"local_python","execution_mode":"local_python"}`),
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

	report, _, err := env.store.CreateReport(ctx, research.CreateReportParams{
		ThreadID:                 thread.ID,
		ProposalID:               &proposal.ID,
		ExperimentID:             &experimentID,
		Title:                    "Build 5 Operator Report",
		Summary:                  "Published report for operator filtering coverage.",
		ConclusionsJSON:          json.RawMessage(`{"result":"stable"}`),
		OpenQuestionsJSON:        json.RawMessage(`["should operator feeds add more aggregation?"]`),
		RecommendedNextStepsJSON: json.RawMessage(`["inspect operator surfaces"]`),
		StorageURI:               "file:///tmp/build5-operator-report.md",
		Status:                   "published",
	})
	if err != nil {
		t.Fatalf("create report: %v", err)
	}

	if err := env.store.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:        &thread.ID,
		ProposalID:      &proposal.ID,
		ExperimentRunID: &initialRunID,
		SourceWorkflow:  "human",
		EntryType:       "insight",
		Title:           "Operator integration discovery note",
		Body:            "Seeded discovery entry to validate dashboard filter coverage.",
		PayloadJSON:     json.RawMessage(`{"source":"integration"}`),
	}); err != nil {
		t.Fatalf("insert discovery entry: %v", err)
	}

	globalManifest := seedManifestRecord(t, ctx, env.store, "global", nil, nil, 1, "Global manifest for integration coverage", map[string]any{
		"active_thread_count":    1,
		"recent_report_count":    1,
		"recent_discovery_count": 1,
	})
	time.Sleep(5 * time.Millisecond)
	_ = seedManifestRecord(t, ctx, env.store, "thread", &thread.ID, nil, 1, "Thread manifest v1", map[string]any{
		"proposal_count":          1,
		"report_count":            1,
		"active_escalation_count": 0,
	})
	time.Sleep(5 * time.Millisecond)
	latestThreadManifest := seedManifestRecord(t, ctx, env.store, "thread", &thread.ID, nil, 2, "Thread manifest v2", map[string]any{
		"proposal_count":          1,
		"report_count":            1,
		"active_escalation_count": 1,
	})
	time.Sleep(5 * time.Millisecond)
	proposalManifest := seedManifestRecord(t, ctx, env.store, "proposal", &thread.ID, &proposal.ID, 1, "Proposal manifest v1", map[string]any{
		"proposal_status":    "approved",
		"review_count":       1,
		"discovery_entries":  1,
		"thread_status":      "active",
		"has_full_text":      true,
		"council_vote_count": 0,
	})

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

	failedManifestJob, err := env.store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind:     "manifest_refresh",
		TargetKind:       "thread",
		TargetID:         &thread.ID,
		InputPayloadJSON: json.RawMessage(`{"scope":"thread"}`),
	})
	if err != nil {
		t.Fatalf("create manifest refresh job: %v", err)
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

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/manifests/current", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("current manifest status=%d payload=%v", statusCode, payload)
	}
	if payload["manifest"].(map[string]any)["id"] != globalManifest.ID {
		t.Fatalf("expected current global manifest %s, got %v", globalManifest.ID, payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/manifests?scope=thread", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("thread manifest list status=%d payload=%v", statusCode, payload)
	}
	threadManifestItems := payload["items"].([]any)
	if len(threadManifestItems) != 1 {
		t.Fatalf("expected one latest thread manifest, got %v", payload)
	}
	if threadManifestItems[0].(map[string]any)["id"] != latestThreadManifest.ID {
		t.Fatalf("expected latest thread manifest %s, got %v", latestThreadManifest.ID, threadManifestItems[0])
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/manifests?scope=thread&latest_only=false&limit=10", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("thread manifest history status=%d payload=%v", statusCode, payload)
	}
	if len(payload["items"].([]any)) != 2 {
		t.Fatalf("expected full thread manifest history, got %v", payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/threads/"+thread.ID+"/manifest", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("thread manifest detail status=%d payload=%v", statusCode, payload)
	}
	if payload["manifest"].(map[string]any)["id"] != latestThreadManifest.ID {
		t.Fatalf("expected latest thread manifest detail %s, got %v", latestThreadManifest.ID, payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/proposals/"+proposal.ID+"/manifest", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("proposal manifest detail status=%d payload=%v", statusCode, payload)
	}
	if payload["manifest"].(map[string]any)["id"] != proposalManifest.ID {
		t.Fatalf("expected proposal manifest detail %s, got %v", proposalManifest.ID, payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/manifests/"+proposalManifest.ID, nil)
	if statusCode != http.StatusOK {
		t.Fatalf("manifest detail status=%d payload=%v", statusCode, payload)
	}
	if payload["manifest"].(map[string]any)["id"] != proposalManifest.ID {
		t.Fatalf("expected manifest detail %s, got %v", proposalManifest.ID, payload)
	}

	waitForHTTPJobStatus(t, server, failedManifestJob.ID, jobs.StatusFailed)

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/jobs/"+failedManifestJob.ID, nil)
	if statusCode != http.StatusOK {
		t.Fatalf("failed manifest job detail status=%d payload=%v", statusCode, payload)
	}
	failedJob := payload["job"].(map[string]any)
	if failedJob["failure_class"] != "timeout" {
		t.Fatalf("expected timeout failure class, got %v", failedJob["failure_class"])
	}
	if failedJob["failure_stage"] != "manifest" {
		t.Fatalf("expected manifest failure stage, got %v", failedJob["failure_stage"])
	}
	if failedJob["retryable"] != true {
		t.Fatalf("expected retryable failed job, got %v", failedJob["retryable"])
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/research-items?status=threaded&kind=paper&domain=ml&source=semantic_scholar", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("research items status=%d payload=%v", statusCode, payload)
	}
	if len(payload["items"].([]any)) == 0 {
		t.Fatalf("expected filtered research items, got %v", payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/threads?status=active&dispatch_policy=eligible&portfolio_tier=core", nil)
	if statusCode != http.StatusOK {
		t.Fatalf("threads status=%d payload=%v", statusCode, payload)
	}
	if len(payload["items"].([]any)) == 0 {
		t.Fatalf("expected filtered threads, got %v", payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/experiments?thread_id="+thread.ID, nil)
	if statusCode != http.StatusOK {
		t.Fatalf("filtered experiments status=%d payload=%v", statusCode, payload)
	}
	if len(payload["items"].([]any)) == 0 {
		t.Fatalf("expected filtered experiments, got %v", payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/discovery?source_workflow=human&thread_id="+thread.ID+"&proposal_id="+proposal.ID+"&experiment_run_id="+initialRunID, nil)
	if statusCode != http.StatusOK {
		t.Fatalf("filtered discovery entries status=%d payload=%v", statusCode, payload)
	}
	if len(payload["items"].([]any)) == 0 {
		t.Fatalf("expected filtered discovery entries, got %v", payload)
	}

	statusCode, payload = apiJSON(t, server, http.MethodGet, "/api/v1/reports?status=published&thread_id="+thread.ID+"&proposal_id="+proposal.ID+"&experiment_id="+experimentID, nil)
	if statusCode != http.StatusOK {
		t.Fatalf("filtered reports status=%d payload=%v", statusCode, payload)
	}
	reportItems := payload["items"].([]any)
	if len(reportItems) == 0 {
		t.Fatalf("expected filtered reports, got %v", payload)
	}
	if reportItems[0].(map[string]any)["id"] != report.ID {
		t.Fatalf("expected report %s, got %v", report.ID, reportItems[0])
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

// integrationAdminToken is the env-fallback operator token configured on the
// test router; admin routes fail closed without one since the auth hardening.
const integrationAdminToken = "op_integration_build5_admin"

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
	req.Header.Set("X-Operator-Token", integrationAdminToken)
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
	req.Header.Set("X-Operator-Token", integrationAdminToken)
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
	waitForHTTPJobStatus(t, server, jobID, jobs.StatusSucceeded)
}

func waitForHTTPJobStatus(t *testing.T, server *httptest.Server, jobID, wantStatus string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		statusCode, payload := apiJSON(t, server, http.MethodGet, "/api/v1/jobs/"+jobID, nil)
		if statusCode != http.StatusOK {
			t.Fatalf("job detail status=%d payload=%v", statusCode, payload)
		}
		job := payload["job"].(map[string]any)
		status := strings.TrimSpace(job["status"].(string))
		if status == wantStatus {
			return
		}
		if wantStatus != jobs.StatusFailed && status == jobs.StatusFailed {
			t.Fatalf("job %s failed: %v", jobID, payload)
		}
		if wantStatus != jobs.StatusCancelled && status == jobs.StatusCancelled {
			t.Fatalf("job %s cancelled unexpectedly: %v", jobID, payload)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for job %s to reach %s", jobID, wantStatus)
}

func seedManifestRecord(
	t *testing.T,
	ctx context.Context,
	store *research.Store,
	scope string,
	threadID *string,
	proposalID *string,
	version int,
	summary string,
	statusSnapshot map[string]any,
) research.Manifest {
	t.Helper()

	payload := map[string]any{
		"scope":           scope,
		"scope_ref":       manifestScopeRef(scope, threadID, proposalID),
		"status_snapshot": statusSnapshot,
		"source_refs": []map[string]any{
			{"kind": "report", "id": uuid.NewString(), "title": "integration source", "status": "published"},
		},
		"summary":          summary,
		"key_facts":        []string{"integration key fact"},
		"risks":            []string{"integration risk"},
		"open_questions":   []string{"integration question"},
		"recent_learnings": []string{"integration learning"},
		"next_actions":     []string{"integration next action"},
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal manifest payload: %v", err)
	}

	sourceRefsJSON, err := json.Marshal(payload["source_refs"])
	if err != nil {
		t.Fatalf("marshal manifest source refs: %v", err)
	}

	manifest, err := store.CreateManifest(ctx, research.CreateManifestParams{
		Scope:          scope,
		ThreadID:       threadID,
		ProposalID:     proposalID,
		Version:        version,
		Status:         "published",
		Summary:        summary,
		StorageURI:     "file:///tmp/" + scope + "-manifest-" + uuid.NewString() + ".md",
		PayloadJSON:    payloadJSON,
		SourceRefsJSON: sourceRefsJSON,
		MetadataJSON:   json.RawMessage(`{"seed":"integration"}`),
	})
	if err != nil {
		t.Fatalf("create %s manifest: %v", scope, err)
	}
	return manifest
}

func manifestScopeRef(scope string, threadID, proposalID *string) map[string]string {
	switch scope {
	case "proposal":
		out := map[string]string{}
		if proposalID != nil {
			out["proposal_id"] = *proposalID
		}
		if threadID != nil {
			out["thread_id"] = *threadID
		}
		return out
	case "thread":
		if threadID != nil {
			return map[string]string{"thread_id": *threadID}
		}
	}
	return map[string]string{"scope": "global"}
}
