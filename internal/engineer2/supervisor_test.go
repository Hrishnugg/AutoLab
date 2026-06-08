package engineer2

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

type fakeEventStream struct {
	events    chan opencode.Event
	current   opencode.Event
	err       error
	closeOnce sync.Once
	closed    chan struct{}
}

func newFakeEventStream() *fakeEventStream {
	return &fakeEventStream{
		events: make(chan opencode.Event, 16),
		closed: make(chan struct{}),
	}
}

func (s *fakeEventStream) Next() bool {
	select {
	case <-s.closed:
		return false
	case event, ok := <-s.events:
		if !ok {
			return false
		}
		s.current = event
		return true
	}
}

func (s *fakeEventStream) Current() opencode.Event { return s.current }
func (s *fakeEventStream) Err() error              { return s.err }

func (s *fakeEventStream) Close() error {
	s.closeOnce.Do(func() {
		close(s.closed)
	})
	return nil
}

type fakeSubscriber struct {
	stream EventStream
	err    error
}

func (s fakeSubscriber) Subscribe(context.Context, string) (EventStream, error) {
	return s.stream, s.err
}

type supervisorLaunchHandler struct {
	mu       sync.Mutex
	requests []LaunchFullRequest
	err      error
}

func (h *supervisorLaunchHandler) HandleLaunchFull(_ context.Context, req LaunchFullRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.requests = append(h.requests, req)
	return h.err
}

type supervisorCriticProvider struct {
	mu       sync.Mutex
	requests []providers.CritiqueRequest
	results  []providers.CritiqueResult
	result   providers.CritiqueResult
	err      error
}

func (p *supervisorCriticProvider) Name() string { return "supervisor-critic-test" }
func (p *supervisorCriticProvider) AnalyzeResearchItem(context.Context, providers.ScoutAnalysisRequest) (providers.ScoutAssessment, error) {
	return providers.ScoutAssessment{}, nil
}
func (p *supervisorCriticProvider) PlanDiscoveryAgenda(context.Context, providers.DiscoveryAgendaRequest) (providers.DiscoveryAgendaResult, error) {
	return providers.DiscoveryAgendaResult{}, nil
}
func (p *supervisorCriticProvider) DraftProposal(context.Context, providers.ProposalDraftRequest) (providers.ProposalDraft, error) {
	return providers.ProposalDraft{}, nil
}
func (p *supervisorCriticProvider) PlanThreadProgram(context.Context, providers.ThreadProgramRequest) (providers.ThreadProgramPlan, error) {
	return providers.ThreadProgramPlan{}, nil
}
func (p *supervisorCriticProvider) ReviewProposal(context.Context, providers.ProposalReviewRequest) (providers.ProposalReviewResult, error) {
	return providers.ProposalReviewResult{}, nil
}
func (p *supervisorCriticProvider) ComposeManifest(context.Context, providers.ManifestComposeRequest) (providers.ManifestComposition, error) {
	return providers.ManifestComposition{}, nil
}
func (p *supervisorCriticProvider) ReviewStrategicCouncil(context.Context, providers.StrategicCouncilRequest) (providers.StrategicCouncilResult, error) {
	return providers.StrategicCouncilResult{}, nil
}
func (p *supervisorCriticProvider) ReviewCritique(_ context.Context, req providers.CritiqueRequest) (providers.CritiqueResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests = append(p.requests, req)
	if len(p.results) == 0 {
		return p.result, p.err
	}
	idx := len(p.requests) - 1
	if idx >= len(p.results) {
		idx = len(p.results) - 1
	}
	return p.results[idx], p.err
}

func (p *supervisorCriticProvider) lastRequest() providers.CritiqueRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.requests) == 0 {
		return providers.CritiqueRequest{}
	}
	return p.requests[len(p.requests)-1]
}

type supervisorHarness struct {
	db           *testdb.DB
	session      *Session
	client       *fakeClient
	signals      *mcpserver.SignalBus
	stream       *fakeEventStream
	researchRoot string
}

func TestSupervisorReadyForReviewReviseCreatesNextIterationAndPersistsCriticReview(t *testing.T) {
	ctx := context.Background()
	h := newSupervisorHarness(t, Budget{
		IterationCap:   4,
		TotalTurnsCap:  10,
		TotalCostCents: 1_000,
		WallClock:      time.Hour,
		DiskHardBytes:  1 << 20,
	})

	provider := &supervisorCriticProvider{
		result: providers.CritiqueResult{
			Verdict:            "revise",
			Confidence:         0.82,
			Summary:            "Add one more regression test and tighten the result summary.",
			SuggestedNextSteps: []string{"add a regression test", "clarify the outputs summary"},
			FlaggedIssues: []providers.CritiqueIssue{
				{Severity: "major", Category: "evaluation", Message: "Regression coverage is missing for the ready path."},
			},
			Call: &providers.AnalysisCall{
				ModelProvider:    "openai",
				ModelName:        "gpt-5.4",
				RequestPayload:   map[string]any{"kind": "critic"},
				ResponsePayload:  map[string]any{"verdict": "revise"},
				StructuredOutput: map[string]any{"summary": "Add one more regression test and tighten the result summary."},
				Status:           "succeeded",
			},
		},
	}
	criticService := critic.NewService(nil, h.db.Store, provider)
	supervisor := NewSupervisor(nil, SupervisorDependencies{
		Subscriber:   fakeSubscriber{stream: h.stream},
		Ingest:       opencode.NewIngest(nil, h.db.Store),
		Critic:       criticService,
		ResearchRoot: h.researchRoot,
	})

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- supervisor.Run(runCtx, h.session)
	}()

	if err := h.signals.Publish(mcpserver.Signal{
		Type:      mcpserver.SignalReadyForReview,
		SessionID: h.session.ID,
		Summary:   "ready for critique after targeted checks",
	}); err != nil {
		t.Fatalf("publish ready_for_review: %v", err)
	}

	waitFor(t, 5*time.Second, func() bool {
		iterations, err := h.db.Store.ListEngineerIterationsBySession(ctx, h.session.ID)
		if err != nil {
			return false
		}
		return len(iterations) == 2
	})

	iterations, err := h.db.Store.ListEngineerIterationsBySession(ctx, h.session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations before cancel: %v", err)
	}
	if len(iterations) != 2 {
		t.Fatalf("expected 2 iterations after revise, got %+v", iterations)
	}
	if iterations[0].Status != "reviewed" || iterations[0].CriticVerdict != "revise" {
		t.Fatalf("unexpected reviewed iteration: %+v", iterations[0])
	}
	if iterations[1].Status != "authoring" || iterations[1].IterationNumber != 2 {
		t.Fatalf("unexpected resumed iteration before cancel: %+v", iterations[1])
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("supervisor returned error: %v", err)
	}

	if len(h.client.prompts) != 2 {
		t.Fatalf("expected 2 prompt calls, got %+v", h.client.prompts)
	}
	if !strings.Contains(h.client.prompts[1].Input.Text, "Add one more regression test") {
		t.Fatalf("resume prompt missing critic summary: %q", h.client.prompts[1].Input.Text)
	}
	if !strings.Contains(h.client.prompts[1].Input.Text, "add a regression test") {
		t.Fatalf("resume prompt missing next steps: %q", h.client.prompts[1].Input.Text)
	}

	reviews, err := h.db.Store.ListCriticReviewsByIteration(ctx, iterations[0].ID)
	if err != nil {
		t.Fatalf("list critic reviews: %v", err)
	}
	if len(reviews) != 1 || reviews[0].Verdict != "revise" {
		t.Fatalf("unexpected critic reviews: %+v", reviews)
	}
	if reviews[0].WorkflowRunID == nil || strings.TrimSpace(*reviews[0].WorkflowRunID) == "" {
		t.Fatalf("expected critic workflow run id: %+v", reviews[0])
	}

	workflowRun, ok, err := h.db.Store.GetWorkflowRun(ctx, *reviews[0].WorkflowRunID)
	if err != nil {
		t.Fatalf("get critic workflow run: %v", err)
	}
	if !ok || workflowRun.WorkflowKind != "critic_review" || workflowRun.Status != "succeeded" {
		t.Fatalf("unexpected critic workflow run: %+v ok=%v", workflowRun, ok)
	}

	req := provider.lastRequest()
	if req.ProposalTitle == "" || req.Hypothesis == "" {
		t.Fatalf("expected proposal context in critique request, got %+v", req)
	}
	if len(req.SuccessCriteria) == 0 {
		t.Fatalf("expected success criteria JSON in critique request, got %+v", req)
	}
	if !strings.Contains(req.AGENTSMDBody, "Use MCP tools") {
		t.Fatalf("expected AGENTS.md body in critique request, got %q", req.AGENTSMDBody)
	}
	if !strings.Contains(req.OutputsSummary, "ready for critique after targeted checks") || !strings.Contains(req.OutputsSummary, "ready") {
		t.Fatalf("expected ready summary and output excerpt, got %q", req.OutputsSummary)
	}
	if !strings.Contains(req.CurrentFileTree, "outputs/result.txt") {
		t.Fatalf("expected workspace tree in critique request, got %q", req.CurrentFileTree)
	}
	if !strings.Contains(req.GitDiff, "result.txt") {
		t.Fatalf("expected git diff in critique request, got %q", req.GitDiff)
	}

	events, _, err := h.db.Store.ListAuditEvents(ctx, research.ListAuditEventsParams{
		TargetKind: "experiment",
		TargetID:   h.session.ExperimentID,
		Limit:      50,
	})
	if err != nil {
		t.Fatalf("list audit events: %v", err)
	}
	seen := make(map[string]bool)
	for _, event := range events {
		seen[event.EventType] = true
	}
	for _, eventType := range []string{"engineer_ready_for_review", "critic_verdict_recorded", "engineer_iteration_resumed"} {
		if !seen[eventType] {
			t.Fatalf("expected audit event %q, got %+v", eventType, events)
		}
	}
}

func TestSupervisorFailsFastOnAssistantMessageError(t *testing.T) {
	ctx := context.Background()
	h := newSupervisorHarness(t, Budget{
		IterationCap:   4,
		TotalTurnsCap:  10,
		TotalCostCents: 1_000,
		WallClock:      time.Hour,
		DiskHardBytes:  1 << 20,
	})

	supervisor := NewSupervisor(nil, SupervisorDependencies{
		Subscriber:   fakeSubscriber{stream: h.stream},
		Ingest:       opencode.NewIngest(nil, h.db.Store),
		Critic:       critic.NewService(nil, h.db.Store, &supervisorCriticProvider{}),
		ResearchRoot: h.researchRoot,
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- supervisor.Run(ctx, h.session)
	}()

	h.stream.events <- opencode.Event{
		Type: "message.updated",
		Properties: []byte(`{
			"info": {
				"id": "msg_auth_failed",
				"role": "assistant",
				"sessionID": "oc-session-supervisor",
				"providerID": "openai",
				"modelID": "gpt-5.4",
				"time": {"created": 1, "completed": 2},
				"error": {
					"name": "APIError",
					"data": {
						"message": "Your authentication token has been invalidated. Please try signing in again."
					}
				}
			}
		}`),
	}

	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "authentication token has been invalidated") {
			t.Fatalf("expected assistant auth error, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for supervisor to surface assistant message error")
	}

	sessionRow, ok, err := h.db.Store.GetEngineerSession(ctx, h.session.ID)
	if err != nil {
		t.Fatalf("get engineer session: %v", err)
	}
	if !ok || sessionRow.Status != "killed" || sessionRow.TerminalReason != "killed:supervisor_error" {
		t.Fatalf("unexpected terminated session after assistant error: %+v ok=%v", sessionRow, ok)
	}
}

func TestSupervisorReadyForReviewTerminalVerdicts(t *testing.T) {
	cases := []struct {
		name           string
		verdict        string
		wantStatus     string
		wantReasonLike string
		wantLaunch     bool
	}{
		{name: "block", verdict: "block", wantStatus: "blocked", wantReasonLike: "blocked:critic_block"},
		{name: "architect", verdict: "escalate_to_architect", wantStatus: "blocked", wantReasonLike: "architect_revision:critic_escalated"},
		{name: "conclusive", verdict: "conclusive", wantStatus: "completed", wantReasonLike: "completed:conclusive"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			h := newSupervisorHarness(t, Budget{
				IterationCap:   4,
				TotalTurnsCap:  10,
				TotalCostCents: 1_000,
				WallClock:      time.Hour,
				DiskHardBytes:  1 << 20,
			})

			provider := &supervisorCriticProvider{
				result: providers.CritiqueResult{
					Verdict:            tc.verdict,
					Confidence:         0.91,
					Summary:            "terminal verdict",
					SuggestedNextSteps: []string{"record the verdict"},
					Call: &providers.AnalysisCall{
						ModelProvider:    "anthropic",
						ModelName:        "claude-sonnet-4-6",
						RequestPayload:   map[string]any{"kind": "critic"},
						ResponsePayload:  map[string]any{"verdict": tc.verdict},
						StructuredOutput: map[string]any{"summary": "terminal verdict"},
						Status:           "succeeded",
					},
				},
			}
			criticService := critic.NewService(nil, h.db.Store, provider)
			launch := &supervisorLaunchHandler{}
			supervisor := NewSupervisor(nil, SupervisorDependencies{
				Subscriber:   fakeSubscriber{stream: h.stream},
				Ingest:       opencode.NewIngest(nil, h.db.Store),
				Critic:       criticService,
				LaunchFull:   launch,
				ResearchRoot: h.researchRoot,
			})

			errCh := make(chan error, 1)
			go func() {
				errCh <- supervisor.Run(ctx, h.session)
			}()

			if err := h.signals.Publish(mcpserver.Signal{
				Type:      mcpserver.SignalReadyForReview,
				SessionID: h.session.ID,
				Summary:   "terminal review requested",
			}); err != nil {
				t.Fatalf("publish ready_for_review: %v", err)
			}

			if err := <-errCh; err != nil {
				t.Fatalf("supervisor returned error: %v", err)
			}

			sessionRow, ok, err := h.db.Store.GetEngineerSession(ctx, h.session.ID)
			if err != nil {
				t.Fatalf("get engineer session: %v", err)
			}
			if !ok || sessionRow.Status != tc.wantStatus || !strings.Contains(sessionRow.TerminalReason, tc.wantReasonLike) {
				t.Fatalf("unexpected terminal session state: %+v ok=%v", sessionRow, ok)
			}

			if tc.wantLaunch {
				if len(launch.requests) != 1 || launch.requests[0].Verdict != "launch_full" {
					t.Fatalf("expected launch_full handoff request, got %+v", launch.requests)
				}
			} else if len(launch.requests) != 0 {
				t.Fatalf("expected no launch handoff, got %+v", launch.requests)
			}
		})
	}
}

func TestSupervisorLaunchFullParksSessionForPostRunCritic(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	h := newSupervisorHarness(t, Budget{
		IterationCap:   4,
		TotalTurnsCap:  10,
		TotalCostCents: 1_000,
		WallClock:      time.Hour,
		DiskHardBytes:  1 << 20,
	})
	provider := &supervisorCriticProvider{
		result: providers.CritiqueResult{
			Verdict:            "launch_full",
			Confidence:         0.91,
			Summary:            "launch it",
			SuggestedNextSteps: []string{"run full"},
			Call: &providers.AnalysisCall{
				ModelProvider:    "anthropic",
				ModelName:        "claude-sonnet-4-6",
				RequestPayload:   map[string]any{"kind": "critic"},
				ResponsePayload:  map[string]any{"verdict": "launch_full"},
				StructuredOutput: map[string]any{"summary": "launch it"},
				Status:           "succeeded",
			},
		},
	}
	criticService := critic.NewService(nil, h.db.Store, provider)
	launch := &supervisorLaunchHandler{}
	supervisor := NewSupervisor(nil, SupervisorDependencies{
		Subscriber:   fakeSubscriber{stream: h.stream},
		Ingest:       opencode.NewIngest(nil, h.db.Store),
		Critic:       criticService,
		LaunchFull:   launch,
		ResearchRoot: h.researchRoot,
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- supervisor.Run(ctx, h.session)
	}()

	if err := h.signals.Publish(mcpserver.Signal{
		Type:      mcpserver.SignalReadyForReview,
		SessionID: h.session.ID,
		Summary:   "launch review requested",
	}); err != nil {
		t.Fatalf("publish ready_for_review: %v", err)
	}

	deadline := time.After(5 * time.Second)
	for {
		launch.mu.Lock()
		count := len(launch.requests)
		launch.mu.Unlock()
		if count == 1 {
			break
		}
		select {
		case err := <-errCh:
			t.Fatalf("supervisor returned before parking: %v", err)
		case <-deadline:
			t.Fatal("timed out waiting for launch_full handoff")
		case <-time.After(10 * time.Millisecond):
		}
	}

	if h.session.IsClosed() || !h.session.AwaitingFullRun() {
		t.Fatalf("expected session parked awaiting full run, closed=%v awaiting=%v", h.session.IsClosed(), h.session.AwaitingFullRun())
	}
	sessionRow, ok, err := h.db.Store.GetEngineerSession(ctx, h.session.ID)
	if err != nil {
		t.Fatalf("get engineer session: %v", err)
	}
	if !ok || sessionRow.Status != "running" {
		t.Fatalf("expected running session while parked, got %+v ok=%v", sessionRow, ok)
	}
	cancel()
	<-errCh
}

func TestSupervisorPostRunCriticReviseResumesEngineer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	h := newSupervisorHarness(t, Budget{
		IterationCap:   4,
		TotalTurnsCap:  10,
		TotalCostCents: 1_000,
		WallClock:      time.Hour,
		DiskHardBytes:  1 << 20,
	})
	provider := &supervisorCriticProvider{
		results: []providers.CritiqueResult{
			{
				Verdict:            "launch_full",
				Confidence:         0.91,
				Summary:            "launch it",
				SuggestedNextSteps: []string{"run full"},
				Call: &providers.AnalysisCall{
					ModelProvider:    "anthropic",
					ModelName:        "claude-sonnet-4-6",
					RequestPayload:   map[string]any{"kind": "critic"},
					ResponsePayload:  map[string]any{"verdict": "launch_full"},
					StructuredOutput: map[string]any{"summary": "launch it"},
					Status:           "succeeded",
				},
			},
			{
				Verdict:            "revise",
				Confidence:         0.87,
				Summary:            "The full run missed the target accuracy.",
				SuggestedNextSteps: []string{"inspect the metric calculation", "tighten the evaluation script"},
				Call: &providers.AnalysisCall{
					ModelProvider:    "anthropic",
					ModelName:        "claude-sonnet-4-6",
					RequestPayload:   map[string]any{"kind": "critic", "stage": "post_run"},
					ResponsePayload:  map[string]any{"verdict": "revise"},
					StructuredOutput: map[string]any{"summary": "The full run missed the target accuracy."},
					Status:           "succeeded",
				},
			},
		},
	}
	criticService := critic.NewService(nil, h.db.Store, provider)
	launch := &supervisorLaunchHandler{}
	supervisor := NewSupervisor(nil, SupervisorDependencies{
		Subscriber:   fakeSubscriber{stream: h.stream},
		Ingest:       opencode.NewIngest(nil, h.db.Store),
		Critic:       criticService,
		LaunchFull:   launch,
		ResearchRoot: h.researchRoot,
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- supervisor.Run(ctx, h.session)
	}()

	if err := h.signals.Publish(mcpserver.Signal{
		Type:      mcpserver.SignalReadyForReview,
		SessionID: h.session.ID,
		Summary:   "launch review requested",
	}); err != nil {
		t.Fatalf("publish ready_for_review: %v", err)
	}

	waitFor(t, 5*time.Second, func() bool {
		launch.mu.Lock()
		defer launch.mu.Unlock()
		return len(launch.requests) == 1
	})
	launch.mu.Lock()
	readySHA := launch.requests[0].ReviewedGitSHA
	iterationNumber := launch.requests[0].IterationNumber
	launch.mu.Unlock()

	if err := h.session.submitPostRun(PostRunInput{
		ExperimentID:    h.session.ExperimentID,
		ProposalID:      h.session.ProposalID,
		ThreadID:        h.session.ThreadID,
		RunID:           "00000000-0000-0000-0000-000000000101",
		ParentRunID:     h.session.ExperimentRunID,
		ProviderName:    "modal",
		ProviderRunID:   "modal-run-1",
		Status:          "succeeded",
		GitSHA:          readySHA,
		IterationNumber: iterationNumber,
		MetricsJSON:     []byte(`{"accuracy":0.41}`),
		CostCents:       321,
		Summary:         "full run completed below target",
	}); err != nil {
		t.Fatalf("submit post-run input: %v", err)
	}

	waitFor(t, 5*time.Second, func() bool {
		iterations, err := h.db.Store.ListEngineerIterationsBySession(ctx, h.session.ID)
		if err != nil {
			return false
		}
		return len(iterations) == 2
	})

	iterations, err := h.db.Store.ListEngineerIterationsBySession(ctx, h.session.ID)
	if err != nil {
		t.Fatalf("list iterations: %v", err)
	}
	if iterations[0].CriticVerdict != "revise" || iterations[1].Status != "authoring" {
		t.Fatalf("unexpected post-run revise state: %+v", iterations)
	}
	if h.session.AwaitingFullRun() {
		t.Fatal("expected awaiting_full_run to clear after post-run callback")
	}

	req := provider.lastRequest()
	if req.ReviewStage != "post_run" {
		t.Fatalf("expected post-run critique request, got stage %q", req.ReviewStage)
	}
	if !strings.Contains(req.OutputsSummary, `"accuracy":0.41`) || !strings.Contains(req.WorkingContext, "Review stage: post_run") {
		t.Fatalf("post-run critique request missing run context: %+v", req)
	}

	if len(h.client.prompts) != 2 {
		t.Fatalf("expected initial and post-run resume prompts, got %+v", h.client.prompts)
	}
	if !strings.Contains(h.client.prompts[1].Input.Text, "Post-run Critic verdict: revise") ||
		!strings.Contains(h.client.prompts[1].Input.Text, "The full run missed the target accuracy") {
		t.Fatalf("resume prompt missing post-run feedback: %q", h.client.prompts[1].Input.Text)
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("supervisor returned error: %v", err)
	}
}

func TestSupervisorPostRunCriticTerminalVerdicts(t *testing.T) {
	cases := []struct {
		name           string
		verdict        string
		runID          string
		wantStatus     string
		wantReasonLike string
	}{
		{name: "conclusive", verdict: "conclusive", runID: "00000000-0000-0000-0000-000000000201", wantStatus: "completed", wantReasonLike: "completed:conclusive"},
		{name: "block", verdict: "block", runID: "00000000-0000-0000-0000-000000000202", wantStatus: "blocked", wantReasonLike: "blocked:critic_block"},
		{name: "architect", verdict: "escalate_to_architect", runID: "00000000-0000-0000-0000-000000000203", wantStatus: "blocked", wantReasonLike: "architect_revision:critic_escalated"},
		{name: "launch full normalized", verdict: "launch_full", runID: "00000000-0000-0000-0000-000000000204", wantStatus: "completed", wantReasonLike: "completed:conclusive_post_run_launch_full"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			h := newSupervisorHarness(t, Budget{
				IterationCap:   4,
				TotalTurnsCap:  10,
				TotalCostCents: 1_000,
				WallClock:      time.Hour,
				DiskHardBytes:  1 << 20,
			})
			snapshot, err := h.session.SnapshotReady(ctx, "ready for full run")
			if err != nil {
				t.Fatalf("snapshot ready: %v", err)
			}
			h.session.setAwaitingFullRun(true)
			h.session.attachPostRunChannel(4)

			provider := &supervisorCriticProvider{
				result: providers.CritiqueResult{
					Verdict:            tc.verdict,
					Confidence:         0.9,
					Summary:            "post-run terminal verdict",
					SuggestedNextSteps: []string{"record the terminal outcome"},
					Call: &providers.AnalysisCall{
						ModelProvider:    "mock",
						ModelName:        "mock-critic",
						RequestPayload:   map[string]any{"kind": "critic", "stage": "post_run"},
						ResponsePayload:  map[string]any{"verdict": tc.verdict},
						StructuredOutput: map[string]any{"summary": "post-run terminal verdict"},
						Status:           "succeeded",
					},
				},
			}
			supervisor := NewSupervisor(nil, SupervisorDependencies{
				Subscriber:   fakeSubscriber{stream: h.stream},
				Ingest:       opencode.NewIngest(nil, h.db.Store),
				Critic:       critic.NewService(nil, h.db.Store, provider),
				ResearchRoot: h.researchRoot,
			})

			errCh := make(chan error, 1)
			go func() {
				errCh <- supervisor.Run(ctx, h.session)
			}()

			if err := h.session.submitPostRun(PostRunInput{
				ExperimentID:    h.session.ExperimentID,
				ProposalID:      h.session.ProposalID,
				ThreadID:        h.session.ThreadID,
				RunID:           tc.runID,
				ParentRunID:     h.session.ExperimentRunID,
				ProviderName:    "local_python",
				ProviderRunID:   "provider-terminal-" + tc.verdict,
				Status:          "succeeded",
				GitSHA:          snapshot.GitSHA,
				IterationNumber: snapshot.IterationNumber,
				MetricsJSON:     []byte(`{"loss":0.12}`),
				Summary:         "full run completed",
			}); err != nil {
				t.Fatalf("submit post-run input: %v", err)
			}

			if err := <-errCh; err != nil {
				t.Fatalf("supervisor returned error: %v", err)
			}
			sessionRow, ok, err := h.db.Store.GetEngineerSession(ctx, h.session.ID)
			if err != nil {
				t.Fatalf("get engineer session: %v", err)
			}
			if !ok || sessionRow.Status != tc.wantStatus || !strings.Contains(sessionRow.TerminalReason, tc.wantReasonLike) {
				t.Fatalf("unexpected post-run terminal session state: %+v ok=%v", sessionRow, ok)
			}
			req := provider.lastRequest()
			if req.ReviewStage != "post_run" {
				t.Fatalf("expected post-run critique request, got stage %q", req.ReviewStage)
			}
		})
	}
}

func TestSupervisorSignalTerminationPaths(t *testing.T) {
	cases := []struct {
		name           string
		signal         mcpserver.SignalType
		reason         string
		wantStatus     string
		wantReasonLike string
	}{
		{name: "blocked", signal: mcpserver.SignalBlocked, reason: "missing dataset", wantStatus: "blocked", wantReasonLike: "blocked:missing dataset"},
		{name: "architect revision", signal: mcpserver.SignalRequestArchitectReview, reason: "proposal changed", wantStatus: "blocked", wantReasonLike: "architect_revision:proposal changed"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			h := newSupervisorHarness(t, Budget{
				IterationCap:   4,
				TotalTurnsCap:  10,
				TotalCostCents: 1_000,
				WallClock:      time.Hour,
				DiskHardBytes:  1 << 20,
			})
			provider := &supervisorCriticProvider{
				result: providers.CritiqueResult{
					Verdict: "revise",
					Call: &providers.AnalysisCall{
						ModelProvider:    "mock",
						ModelName:        "mock-critic",
						RequestPayload:   map[string]any{},
						ResponsePayload:  map[string]any{"verdict": "revise"},
						StructuredOutput: map[string]any{"summary": "unused"},
						Status:           "succeeded",
					},
				},
			}
			supervisor := NewSupervisor(nil, SupervisorDependencies{
				Subscriber:   fakeSubscriber{stream: h.stream},
				Ingest:       opencode.NewIngest(nil, h.db.Store),
				Critic:       critic.NewService(nil, h.db.Store, provider),
				ResearchRoot: h.researchRoot,
			})

			errCh := make(chan error, 1)
			go func() {
				errCh <- supervisor.Run(ctx, h.session)
			}()

			if err := h.signals.Publish(mcpserver.Signal{
				Type:      tc.signal,
				SessionID: h.session.ID,
				Reason:    tc.reason,
			}); err != nil {
				t.Fatalf("publish signal: %v", err)
			}

			if err := <-errCh; err != nil {
				t.Fatalf("supervisor returned error: %v", err)
			}

			sessionRow, ok, err := h.db.Store.GetEngineerSession(ctx, h.session.ID)
			if err != nil {
				t.Fatalf("get engineer session: %v", err)
			}
			if !ok || sessionRow.Status != tc.wantStatus || !strings.Contains(sessionRow.TerminalReason, tc.wantReasonLike) {
				t.Fatalf("unexpected terminated session: %+v ok=%v", sessionRow, ok)
			}
		})
	}
}

func TestSupervisorWallClockBudgetBreachKillsSession(t *testing.T) {
	ctx := context.Background()
	h := newSupervisorHarness(t, Budget{
		IterationCap:   4,
		TotalTurnsCap:  10,
		TotalCostCents: 1_000,
		WallClock:      10 * time.Millisecond,
		DiskHardBytes:  1 << 20,
	})

	provider := &supervisorCriticProvider{
		result: providers.CritiqueResult{
			Verdict: "revise",
			Call: &providers.AnalysisCall{
				ModelProvider:    "mock",
				ModelName:        "mock-critic",
				RequestPayload:   map[string]any{},
				ResponsePayload:  map[string]any{"verdict": "revise"},
				StructuredOutput: map[string]any{"summary": "unused"},
				Status:           "succeeded",
			},
		},
	}
	supervisor := NewSupervisor(nil, SupervisorDependencies{
		Subscriber:   fakeSubscriber{stream: h.stream},
		Ingest:       opencode.NewIngest(nil, h.db.Store),
		Critic:       critic.NewService(nil, h.db.Store, provider),
		ResearchRoot: h.researchRoot,
	})

	h.session.mu.Lock()
	h.session.state.StartedAt = time.Now().Add(-time.Second)
	h.session.mu.Unlock()

	if err := supervisor.Run(ctx, h.session); err != nil {
		t.Fatalf("supervisor returned error: %v", err)
	}

	sessionRow, ok, err := h.db.Store.GetEngineerSession(ctx, h.session.ID)
	if err != nil {
		t.Fatalf("get engineer session: %v", err)
	}
	if !ok || sessionRow.Status != "timeout" || !strings.HasPrefix(sessionRow.TerminalReason, "timeout:wall_clock") {
		t.Fatalf("unexpected budget termination: %+v ok=%v", sessionRow, ok)
	}
}

func newSupervisorHarness(t *testing.T, budget Budget) supervisorHarness {
	t.Helper()

	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)
	run, err := db.Store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:    experiment.ID,
		ProviderName:    "local_python",
		ProviderRunID:   "engineer2-supervisor-run",
		RunStatus:       "queued",
		CodeRef:         "refs/heads/main",
		DatasetRefsJSON: []byte(`[]`),
		EnvironmentRef:  "local",
		Seed:            1,
		RunConfigJSON:   []byte(`{"seed":"engineer2-supervisor"}`),
		WorkspaceURI:    "file:///tmp/autolab",
	})
	if err != nil {
		t.Fatalf("create experiment run: %v", err)
	}

	scaffolder := testScaffolder(t)
	client := &fakeClient{
		createSession: opencode.Session{
			ID:      "oc-session-supervisor",
			Version: "v1.4.11",
		},
	}
	signals := mcpserver.NewSignalBus(4)
	session, err := Start(ctx, Dependencies{
		Store:     db.Store,
		Audit:     db.Store,
		Workspace: scaffolder,
		Client:    client,
		Signals:   signals,
	}, StartInput{
		ExperimentID:           experiment.ID,
		ProposalID:             experiment.ProposalID,
		ThreadID:               experiment.ThreadID,
		ExperimentRunID:        run.ID,
		Budget:                 budget,
		AgentsFile:             []byte("# AGENTS\n\nUse MCP tools."),
		OpenCodeConfig:         []byte(`{"mcp_mount_path":"/api/v1/mcp/engineer"}`),
		ScratchpadFile:         []byte("# Scratchpad\n"),
		InitialContextManifest: []byte(`{"files":[]}`),
		InitialPrompt:          "Plan the change, then code it.",
		PlanModel:              opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-haiku"},
		BuildModel:             opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-sonnet"},
		OpenCodeVersion:        "v1.4.11",
	})
	if err != nil {
		t.Fatalf("start engineer session: %v", err)
	}

	outputFile := filepath.Join(session.Workspace.Layout.Outputs, "result.txt")
	if err := os.WriteFile(outputFile, []byte("ready"), 0o644); err != nil {
		t.Fatalf("write output file: %v", err)
	}

	return supervisorHarness{
		db:           db,
		session:      session,
		client:       client,
		signals:      signals,
		stream:       newFakeEventStream(),
		researchRoot: filepath.Dir(filepath.Dir(session.Workspace.Layout.Root)),
	}
}

func waitFor(t *testing.T, timeout time.Duration, check func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("timed out waiting for condition")
}
