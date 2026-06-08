package strategic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type strategicTestProvider struct {
	name              string
	reviewStrategicFn func(context.Context, providers.StrategicCouncilRequest) (providers.StrategicCouncilResult, error)
}

func (p strategicTestProvider) Name() string { return p.name }

func (p strategicTestProvider) AnalyzeResearchItem(context.Context, providers.ScoutAnalysisRequest) (providers.ScoutAssessment, error) {
	return providers.ScoutAssessment{}, nil
}

func (p strategicTestProvider) PlanDiscoveryAgenda(context.Context, providers.DiscoveryAgendaRequest) (providers.DiscoveryAgendaResult, error) {
	return providers.DiscoveryAgendaResult{}, nil
}

func (p strategicTestProvider) DraftProposal(context.Context, providers.ProposalDraftRequest) (providers.ProposalDraft, error) {
	return providers.ProposalDraft{}, nil
}

func (p strategicTestProvider) PlanThreadProgram(context.Context, providers.ThreadProgramRequest) (providers.ThreadProgramPlan, error) {
	return providers.ThreadProgramPlan{}, nil
}

func (p strategicTestProvider) ReviewProposal(context.Context, providers.ProposalReviewRequest) (providers.ProposalReviewResult, error) {
	return providers.ProposalReviewResult{}, nil
}

func (p strategicTestProvider) ReviewCritique(context.Context, providers.CritiqueRequest) (providers.CritiqueResult, error) {
	return providers.CritiqueResult{}, nil
}

func (p strategicTestProvider) ComposeManifest(context.Context, providers.ManifestComposeRequest) (providers.ManifestComposition, error) {
	return providers.ManifestComposition{}, nil
}

func (p strategicTestProvider) ReviewStrategicCouncil(ctx context.Context, req providers.StrategicCouncilRequest) (providers.StrategicCouncilResult, error) {
	if p.reviewStrategicFn == nil {
		return providers.StrategicCouncilResult{}, nil
	}
	return p.reviewStrategicFn(ctx, req)
}

type strategicTestStore struct {
	mu               sync.Mutex
	policy           research.PortfolioPolicy
	candidates       []research.StrategicThreadCandidate
	sessions         map[string]research.StrategicCouncilSession
	sessionCounter   int
	promptVersions   []research.EnsurePromptVersionParams
	llmRuns          []research.CreateLLMRunParams
	sessionUpdates   []research.UpdateStrategicCouncilSessionParams
	voteUpserts      []research.UpsertStrategicCouncilVoteParams
	allocations      []research.UpsertThreadAllocationParams
	discoveryEntries []research.InsertDiscoveryEntryParams
}

func (s *strategicTestStore) EnsurePromptVersion(_ context.Context, params research.EnsurePromptVersionParams) (research.PromptVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.promptVersions = append(s.promptVersions, params)
	return research.PromptVersion{ID: fmt.Sprintf("prompt-%d", len(s.promptVersions))}, nil
}

func (s *strategicTestStore) CreateLLMRun(_ context.Context, params research.CreateLLMRunParams) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.llmRuns = append(s.llmRuns, params)
	return fmt.Sprintf("llm-run-%d", len(s.llmRuns)), nil
}

func (s *strategicTestStore) GetActivePortfolioPolicy(context.Context) (research.PortfolioPolicy, bool, error) {
	return s.policy, true, nil
}

func (s *strategicTestStore) ListStrategicThreadCandidates(context.Context, research.ListStrategicThreadCandidatesParams) ([]research.StrategicThreadCandidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]research.StrategicThreadCandidate, len(s.candidates))
	copy(out, s.candidates)
	return out, nil
}

func (s *strategicTestStore) CreateStrategicCouncilSession(_ context.Context, params research.CreateStrategicCouncilSessionParams) (research.StrategicCouncilSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions == nil {
		s.sessions = map[string]research.StrategicCouncilSession{}
	}
	s.sessionCounter++
	id := fmt.Sprintf("session-%d", s.sessionCounter)
	session := research.StrategicCouncilSession{
		ID:           id,
		SessionKind:  params.SessionKind,
		ScopeKind:    params.ScopeKind,
		ScopeRef:     params.ScopeRef,
		TriggerKind:  params.TriggerKind,
		Status:       params.Status,
		Summary:      params.Summary,
		EvidenceJSON: params.EvidenceJSON,
	}
	s.sessions[id] = session
	return session, nil
}

func (s *strategicTestStore) UpdateStrategicCouncilSession(_ context.Context, params research.UpdateStrategicCouncilSessionParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessionUpdates = append(s.sessionUpdates, params)
	session := s.sessions[params.ID]
	session.ID = params.ID
	session.Status = params.Status
	session.CurrentRound = params.CurrentRound
	session.Summary = params.Summary
	session.EvidenceJSON = params.EvidenceJSON
	session.FinalRecommendation = params.FinalRecommendation
	session.ResolvedBy = params.ResolvedBy
	session.AutoAppliedActionsJSON = params.AutoAppliedActionsJSON
	session.HumanGateActionsJSON = params.HumanGateActionsJSON
	s.sessions[params.ID] = session
	return nil
}

func (s *strategicTestStore) GetStrategicCouncilSession(_ context.Context, id string) (research.StrategicCouncilSession, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	return session, ok, nil
}

func (s *strategicTestStore) ResolveStrategicCouncilSessionByHuman(context.Context, research.ResolveStrategicCouncilSessionParams) error {
	return nil
}

func (s *strategicTestStore) UpsertStrategicCouncilVote(_ context.Context, params research.UpsertStrategicCouncilVoteParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.voteUpserts = append(s.voteUpserts, params)
	return nil
}

func (s *strategicTestStore) UpsertThreadAllocation(_ context.Context, params research.UpsertThreadAllocationParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allocations = append(s.allocations, params)
	return nil
}

func (s *strategicTestStore) InsertDiscoveryEntry(_ context.Context, params research.InsertDiscoveryEntryParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.discoveryEntries = append(s.discoveryEntries, params)
	return nil
}

type strategicStartGate struct {
	total   int
	mu      sync.Mutex
	started int
	release chan struct{}
}

func newStrategicStartGate(total int) *strategicStartGate {
	return &strategicStartGate{
		total:   total,
		release: make(chan struct{}),
	}
}

func (g *strategicStartGate) start() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.started++
	if g.started == g.total {
		close(g.release)
	}
}

func (g *strategicStartGate) startedCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.started
}

func strategicResultFor(name, role string) providers.StrategicCouncilResult {
	return providers.StrategicCouncilResult{
		Recommendation: "maintain",
		Confidence:     76,
		Summary:        fmt.Sprintf("%s reviewed %s", name, role),
		AxisScores: map[string]float64{
			"novelty":          60,
			"strategy":         68,
			"pragmatism":       72,
			"skepticism":       55,
			"bridge_potential": 64,
		},
		ProposedActions: providers.StrategicActions{
			PortfolioTier:          "core",
			QueuePriority:          60,
			DispatchPolicy:         "eligible",
			TargetBudgetCents:      500,
			MaxParallelExperiments: 1,
		},
		Call: &providers.AnalysisCall{
			ModelProvider:    name,
			ModelName:        name + "-model",
			RequestPayload:   map[string]any{"role": role},
			ResponsePayload:  map[string]any{"recommendation": "maintain"},
			StructuredOutput: map[string]any{"role": role},
			Status:           "succeeded",
		},
	}
}

func strategicApproveProvider(name string, gate *strategicStartGate, delay time.Duration) strategicTestProvider {
	return strategicTestProvider{
		name: name,
		reviewStrategicFn: func(ctx context.Context, req providers.StrategicCouncilRequest) (providers.StrategicCouncilResult, error) {
			if gate != nil {
				gate.start()
				select {
				case <-gate.release:
				case <-ctx.Done():
					return providers.StrategicCouncilResult{}, ctx.Err()
				}
			}
			if delay > 0 {
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return providers.StrategicCouncilResult{}, ctx.Err()
				}
			}
			return strategicResultFor(name, req.SeatRole), nil
		},
	}
}

func strategicFailureProvider(name string, err error) strategicTestProvider {
	return strategicTestProvider{
		name: name,
		reviewStrategicFn: func(context.Context, providers.StrategicCouncilRequest) (providers.StrategicCouncilResult, error) {
			return providers.StrategicCouncilResult{}, err
		},
	}
}

func testStrategicCandidate() research.StrategicThreadCandidate {
	return research.StrategicThreadCandidate{
		ThreadID: "thread-1",
		Title:    "Thread",
		Status:   "active",
		Allocation: research.ThreadAllocation{
			ThreadID:               "thread-1",
			PortfolioTier:          "core",
			QueuePriority:          50,
			DispatchPolicy:         "eligible",
			TargetBudgetCents:      500,
			MaxParallelExperiments: 1,
		},
	}
}

func TestWeightedVoteScoreUsesPrimaryAxisWeight(t *testing.T) {
	vote := memberVote{
		PrimaryAxis: "strategy",
		AxisScores: map[string]float64{
			"novelty":          40,
			"pragmatism":       50,
			"bridge_potential": 60,
			"skepticism":       70,
			"strategy":         90,
		},
	}

	score := weightedVoteScore(vote, 2)
	if score <= 62 || score >= 68 {
		t.Fatalf("expected strategy weighting to pull score upward, got %.2f", score)
	}
}

func TestSecondRoundTriggersOnVarianceAndActionConflict(t *testing.T) {
	service := NewService(nil, nil, Config{
		PrimaryAxisWeight:     2,
		DisagreementThreshold: 20,
	})
	votes := []memberVote{
		{
			SeatRole:       "a",
			PrimaryAxis:    "novelty",
			Recommendation: "accelerate",
			AxisScores: map[string]float64{
				"novelty":          90,
				"pragmatism":       70,
				"bridge_potential": 70,
				"skepticism":       40,
				"strategy":         75,
			},
			ProposedActions: providers.StrategicActions{DispatchPolicy: "eligible"},
		},
		{
			SeatRole:       "b",
			PrimaryAxis:    "skepticism",
			Recommendation: "hold",
			AxisScores: map[string]float64{
				"novelty":          55,
				"pragmatism":       68,
				"bridge_potential": 72,
				"skepticism":       85,
				"strategy":         45,
			},
			ProposedActions: providers.StrategicActions{DispatchPolicy: "hold"},
		},
	}

	reasons, variances := service.secondRoundTriggers(votes)
	if len(reasons) == 0 {
		t.Fatal("expected second-round triggers")
	}
	if variances["strategy"] < 20 {
		t.Fatalf("expected high strategy variance, got %.2f", variances["strategy"])
	}
}

func TestResolveDecisionSeparatesHumanGateLifecycleActions(t *testing.T) {
	service := NewService(nil, nil, Config{
		PrimaryAxisWeight:     2,
		DisagreementThreshold: 25,
	})
	votes := []memberVote{
		{
			SeatRole:       "strategist",
			PrimaryAxis:    "strategy",
			Recommendation: "pause",
			Confidence:     82,
			AxisScores: map[string]float64{
				"novelty":          72,
				"pragmatism":       45,
				"bridge_potential": 60,
				"skepticism":       88,
				"strategy":         62,
			},
			ProposedActions: providers.StrategicActions{
				PortfolioTier:          "micro",
				QueuePriority:          20,
				DispatchPolicy:         "hold",
				TargetBudgetCents:      200,
				MaxParallelExperiments: 1,
				LifecycleAction:        "pause",
			},
		},
		{
			SeatRole:       "skeptic",
			PrimaryAxis:    "skepticism",
			Recommendation: "hold",
			Confidence:     79,
			HardVeto:       true,
			AxisScores: map[string]float64{
				"novelty":          60,
				"pragmatism":       48,
				"bridge_potential": 58,
				"skepticism":       92,
				"strategy":         50,
			},
			ProposedActions: providers.StrategicActions{
				PortfolioTier:          "micro",
				QueuePriority:          15,
				DispatchPolicy:         "hold",
				TargetBudgetCents:      100,
				MaxParallelExperiments: 1,
				LifecycleAction:        "pause",
			},
		},
	}

	decision := service.resolveDecision(votes, nil, axisVariances(votes))
	if !decision.HumanGate {
		t.Fatal("expected human gate for pause/hard-veto path")
	}
	if decision.HumanActions.LifecycleAction != "pause" {
		t.Fatalf("expected pause human action, got %q", decision.HumanActions.LifecycleAction)
	}
	if decision.AutoActions.DispatchPolicy != "hold" {
		t.Fatalf("expected low-risk hold action to remain auto-applicable, got %q", decision.AutoActions.DispatchPolicy)
	}
}

func TestAllocatePortfolioTiersHonorsMoonshotMinimum(t *testing.T) {
	policy := research.PortfolioPolicy{
		MoonshotTargetPct:  15,
		CoreTargetPct:      65,
		MicroTargetPct:     20,
		MinActiveMoonshots: 1,
	}
	decisions := []threadDecisionRecord{
		{
			Candidate: research.StrategicThreadCandidate{ThreadID: "thread-a"},
			Decision:  sessionDecision{AutoActions: providers.StrategicActions{PortfolioTier: "core", QueuePriority: 90}},
		},
		{
			Candidate: research.StrategicThreadCandidate{ThreadID: "thread-b"},
			Decision:  sessionDecision{AutoActions: providers.StrategicActions{PortfolioTier: "core", QueuePriority: 70}},
		},
		{
			Candidate: research.StrategicThreadCandidate{ThreadID: "thread-c"},
			Decision:  sessionDecision{AutoActions: providers.StrategicActions{PortfolioTier: "micro", QueuePriority: 30}},
		},
	}

	assigned := allocatePortfolioTiers(policy, decisions)
	moonshots := 0
	for _, tier := range assigned {
		if tier == "moonshot" {
			moonshots++
		}
	}
	if moonshots < 1 {
		t.Fatalf("expected at least one moonshot, got %d", moonshots)
	}
	if assigned["thread-a"] != "moonshot" {
		t.Fatalf("expected highest-priority thread to be promoted to moonshot, got %q", assigned["thread-a"])
	}
}

func TestApplyTasteRollupAdjustsActionsAndHumanGatesTierChange(t *testing.T) {
	service := NewService(nil, nil, Config{})
	decision := sessionDecision{
		Summary: "Strategic council reviewed the thread.",
		AutoActions: providers.StrategicActions{
			PortfolioTier:          "core",
			QueuePriority:          60,
			DispatchPolicy:         "eligible",
			TargetBudgetCents:      1000,
			MaxParallelExperiments: 2,
		},
		Evidence: map[string]any{},
	}
	candidate := research.StrategicThreadCandidate{
		ThreadID: "thread-1",
		Allocation: research.ThreadAllocation{
			PortfolioTier:          "core",
			QueuePriority:          60,
			DispatchPolicy:         "eligible",
			TargetBudgetCents:      1000,
			MaxParallelExperiments: 2,
		},
		TasteRollup: &research.ThreadTasteRollup{
			VersionID:   "v2",
			VersionName: "build-4",
			AllocationHintJSON: json.RawMessage(`{
				"recommended_queue_priority": 88,
				"recommended_target_budget_cents": 1500,
				"suggested_portfolio_tier": "moonshot",
				"human_gate_required": true
			}`),
			PayloadJSON: json.RawMessage(`{
				"comparison_summary": {
					"delta": {"composite_delta": 0.12}
				}
			}`),
		},
	}

	service.applyTasteRollup(candidate, &decision)

	if !decision.HumanGate {
		t.Fatal("expected taste rollup tier change to require human gate")
	}
	if decision.AutoActions.QueuePriority != 74 {
		t.Fatalf("expected averaged queue priority 74, got %d", decision.AutoActions.QueuePriority)
	}
	if decision.AutoActions.TargetBudgetCents != 1250 {
		t.Fatalf("expected averaged budget 1250, got %d", decision.AutoActions.TargetBudgetCents)
	}
	if decision.HumanActions.PortfolioTier != "moonshot" {
		t.Fatalf("expected human-gated moonshot tier suggestion, got %q", decision.HumanActions.PortfolioTier)
	}
	if decision.AutoActions.PortfolioTier != "core" {
		t.Fatalf("expected auto-applied tier to remain current tier, got %q", decision.AutoActions.PortfolioTier)
	}
	if _, ok := decision.Evidence["taste_allocation_hint"]; !ok {
		t.Fatalf("expected taste allocation hint in evidence, got %+v", decision.Evidence)
	}
	if _, ok := decision.Evidence["taste_comparison_summary"]; !ok {
		t.Fatalf("expected comparison summary in evidence, got %+v", decision.Evidence)
	}
}

func TestCollectVotesRunsStrategicSeatsInParallel(t *testing.T) {
	store := &strategicTestStore{}
	threadID := "thread-1"
	gate := newStrategicStartGate(3)
	service := NewService(nil, store, Config{},
		Member{Role: "novelty_evaluator", PrimaryAxis: "novelty", Analyzer: strategicApproveProvider("anthropic", gate, 0)},
		Member{Role: "pragmatist", PrimaryAxis: "pragmatism", Analyzer: strategicApproveProvider("gemini", gate, 0)},
		Member{Role: "strategist", PrimaryAxis: "strategy", Analyzer: strategicApproveProvider("openai-strategist", gate, 0)},
	)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	votes, err := service.collectVotes(ctx, "session-1", "thread_review", "thread", &threadID, 1, "", nil, nil, nil, nil, "", nil)
	if err != nil {
		t.Fatalf("collectVotes returned error: %v", err)
	}
	if len(votes) != 3 {
		t.Fatalf("expected 3 votes, got %d", len(votes))
	}
	if gate.startedCount() != 3 {
		t.Fatalf("expected all 3 strategic seats to start, got %d", gate.startedCount())
	}
}

func TestCollectVotesPersistsLaterSeatWhenMiddleSeatFails(t *testing.T) {
	store := &strategicTestStore{}
	threadID := "thread-1"
	service := NewService(nil, store, Config{},
		Member{Role: "novelty_evaluator", PrimaryAxis: "novelty", Analyzer: strategicApproveProvider("anthropic", nil, 20*time.Millisecond)},
		Member{Role: "skeptic", PrimaryAxis: "skepticism", Analyzer: strategicFailureProvider("deepseek", errors.New("provider timeout"))},
		Member{Role: "strategist", PrimaryAxis: "strategy", Analyzer: strategicApproveProvider("openai-strategist", nil, 0)},
	)

	votes, err := service.collectVotes(context.Background(), "session-1", "thread_review", "thread", &threadID, 1, "", nil, nil, nil, nil, "", nil)
	if err == nil {
		t.Fatal("expected partial-round error")
	}
	if len(votes) != 2 {
		t.Fatalf("expected 2 persisted votes, got %d", len(votes))
	}
	if votes[0].SeatRole != "novelty_evaluator" || votes[1].SeatRole != "strategist" {
		t.Fatalf("expected configured-order successes, got %+v", votes)
	}
	if len(store.voteUpserts) != 2 || store.voteUpserts[1].SeatRole != "strategist" {
		t.Fatalf("expected later seat to persist despite middle failure, got %+v", store.voteUpserts)
	}
}

func TestRunThreadSessionRecordsRetryStateAndSkipsAutoActions(t *testing.T) {
	store := &strategicTestStore{
		policy: research.PortfolioPolicy{MinActiveMoonshots: 1},
	}
	candidate := testStrategicCandidate()
	service := NewService(nil, store, Config{},
		Member{Role: "novelty_evaluator", PrimaryAxis: "novelty", Analyzer: strategicApproveProvider("anthropic", nil, 0)},
		Member{Role: "skeptic", PrimaryAxis: "skepticism", Analyzer: strategicFailureProvider("deepseek", errors.New("TLS handshake timeout"))},
		Member{Role: "strategist", PrimaryAxis: "strategy", Analyzer: strategicApproveProvider("openai-strategist", nil, 0)},
	)

	_, _, _, err := service.runThreadSession(context.Background(), "manual", store.policy, candidate, []research.StrategicThreadCandidate{candidate})
	if err == nil {
		t.Fatal("expected runThreadSession to return retryable partial-round error")
	}
	if len(store.voteUpserts) != 2 {
		t.Fatalf("expected 2 strategic votes to persist, got %d", len(store.voteUpserts))
	}
	if len(store.allocations) != 0 {
		t.Fatalf("expected no auto-actions to apply on retry path, got %+v", store.allocations)
	}
	if len(store.sessionUpdates) == 0 {
		t.Fatal("expected retry session update")
	}

	lastUpdate := store.sessionUpdates[len(store.sessionUpdates)-1]
	if lastUpdate.Status != "under_review" {
		t.Fatalf("expected session to remain under_review, got %q", lastUpdate.Status)
	}
	if lastUpdate.Finished {
		t.Fatal("expected partial retry session to remain unfinished")
	}
	if lastUpdate.CurrentRound != 1 {
		t.Fatalf("expected retry current round 1, got %d", lastUpdate.CurrentRound)
	}
	if lastUpdate.Summary == "" {
		t.Fatal("expected retry summary")
	}

	var evidence map[string]any
	if err := json.Unmarshal(lastUpdate.EvidenceJSON, &evidence); err != nil {
		t.Fatalf("unmarshal retry evidence: %v", err)
	}
	if evidence["partial_round_failure"] != true {
		t.Fatalf("expected partial_round_failure evidence, got %+v", evidence)
	}
	failedSeats, ok := evidence["failed_seats"].([]any)
	if !ok || len(failedSeats) != 1 {
		t.Fatalf("expected one failed seat, got %+v", evidence["failed_seats"])
	}
	successfulSeats, ok := evidence["successful_seats"].([]any)
	if !ok || len(successfulSeats) != 2 {
		t.Fatalf("expected two successful seats, got %+v", evidence["successful_seats"])
	}
}
