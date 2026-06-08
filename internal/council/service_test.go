package council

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

type councilTestProvider struct {
	name             string
	reviewProposalFn func(context.Context, providers.ProposalReviewRequest) (providers.ProposalReviewResult, error)
}

func (p councilTestProvider) Name() string { return p.name }

func (p councilTestProvider) AnalyzeResearchItem(context.Context, providers.ScoutAnalysisRequest) (providers.ScoutAssessment, error) {
	return providers.ScoutAssessment{}, nil
}

func (p councilTestProvider) PlanDiscoveryAgenda(context.Context, providers.DiscoveryAgendaRequest) (providers.DiscoveryAgendaResult, error) {
	return providers.DiscoveryAgendaResult{}, nil
}

func (p councilTestProvider) DraftProposal(context.Context, providers.ProposalDraftRequest) (providers.ProposalDraft, error) {
	return providers.ProposalDraft{}, nil
}

func (p councilTestProvider) PlanThreadProgram(context.Context, providers.ThreadProgramRequest) (providers.ThreadProgramPlan, error) {
	return providers.ThreadProgramPlan{}, nil
}

func (p councilTestProvider) ReviewProposal(ctx context.Context, req providers.ProposalReviewRequest) (providers.ProposalReviewResult, error) {
	if p.reviewProposalFn == nil {
		return providers.ProposalReviewResult{}, nil
	}
	return p.reviewProposalFn(ctx, req)
}

func (p councilTestProvider) ReviewCritique(context.Context, providers.CritiqueRequest) (providers.CritiqueResult, error) {
	return providers.CritiqueResult{}, nil
}

func (p councilTestProvider) ComposeManifest(context.Context, providers.ManifestComposeRequest) (providers.ManifestComposition, error) {
	return providers.ManifestComposition{}, nil
}

func (p councilTestProvider) ReviewStrategicCouncil(context.Context, providers.StrategicCouncilRequest) (providers.StrategicCouncilResult, error) {
	return providers.StrategicCouncilResult{}, nil
}

type councilTestStore struct {
	mu                  sync.Mutex
	candidates          []research.CouncilCandidate
	promptVersions      []research.EnsurePromptVersionParams
	llmRuns             []research.CreateLLMRunParams
	escalationUpdates   []research.UpdateCouncilEscalationStatusParams
	voteUpserts         []research.UpsertCouncilVoteParams
	proposalStatusCalls []proposalStatusCall
	discoveryEntries    []research.InsertDiscoveryEntryParams
}

type proposalStatusCall struct {
	ProposalID string
	Status     string
	ApprovedBy *string
}

func (s *councilTestStore) EnsurePromptVersion(_ context.Context, params research.EnsurePromptVersionParams) (research.PromptVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.promptVersions = append(s.promptVersions, params)
	return research.PromptVersion{ID: fmt.Sprintf("prompt-%d", len(s.promptVersions))}, nil
}

func (s *councilTestStore) CreateLLMRun(_ context.Context, params research.CreateLLMRunParams) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.llmRuns = append(s.llmRuns, params)
	return fmt.Sprintf("llm-run-%d", len(s.llmRuns)), nil
}

func (s *councilTestStore) ListCouncilCandidates(context.Context, int) ([]research.CouncilCandidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]research.CouncilCandidate, len(s.candidates))
	copy(out, s.candidates)
	return out, nil
}

func (s *councilTestStore) UpdateCouncilEscalationStatus(_ context.Context, params research.UpdateCouncilEscalationStatusParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.escalationUpdates = append(s.escalationUpdates, params)
	return nil
}

func (s *councilTestStore) UpsertCouncilVote(_ context.Context, params research.UpsertCouncilVoteParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.voteUpserts = append(s.voteUpserts, params)
	return nil
}

func (s *councilTestStore) UpdateProposalStatus(_ context.Context, proposalID, status string, approvedBy *string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.proposalStatusCalls = append(s.proposalStatusCalls, proposalStatusCall{
		ProposalID: proposalID,
		Status:     status,
		ApprovedBy: approvedBy,
	})
	return nil
}

func (s *councilTestStore) InsertDiscoveryEntry(_ context.Context, params research.InsertDiscoveryEntryParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.discoveryEntries = append(s.discoveryEntries, params)
	return nil
}

type councilStartGate struct {
	total   int
	mu      sync.Mutex
	started int
	release chan struct{}
}

func newCouncilStartGate(total int) *councilStartGate {
	return &councilStartGate{
		total:   total,
		release: make(chan struct{}),
	}
}

func (g *councilStartGate) start() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.started++
	if g.started == g.total {
		close(g.release)
	}
}

func (g *councilStartGate) startedCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.started
}

func councilApproveProvider(name string, gate *councilStartGate, rounds *[]int, delay time.Duration) councilTestProvider {
	var mu sync.Mutex
	return councilTestProvider{
		name: name,
		reviewProposalFn: func(ctx context.Context, req providers.ProposalReviewRequest) (providers.ProposalReviewResult, error) {
			if gate != nil {
				gate.start()
				select {
				case <-gate.release:
				case <-ctx.Done():
					return providers.ProposalReviewResult{}, ctx.Err()
				}
			}
			if delay > 0 {
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return providers.ProposalReviewResult{}, ctx.Err()
				}
			}
			if rounds != nil {
				mu.Lock()
				*rounds = append(*rounds, req.CouncilRound)
				mu.Unlock()
			}
			return providers.ProposalReviewResult{
				Recommendation: "approve",
				AxisScore:      82,
				Summary:        fmt.Sprintf("%s approved", req.ReviewerRole),
				Scores:         map[string]any{"confidence": 82.0},
				Call: &providers.AnalysisCall{
					ModelProvider:    name,
					ModelName:        name + "-model",
					RequestPayload:   map[string]any{"round": req.CouncilRound},
					ResponsePayload:  map[string]any{"recommendation": "approve"},
					StructuredOutput: map[string]any{"role": req.ReviewerRole},
					Status:           "succeeded",
				},
			}, nil
		},
	}
}

func councilFailureProvider(name string, rounds *[]int, failRounds map[int]error) councilTestProvider {
	var mu sync.Mutex
	return councilTestProvider{
		name: name,
		reviewProposalFn: func(ctx context.Context, req providers.ProposalReviewRequest) (providers.ProposalReviewResult, error) {
			if rounds != nil {
				mu.Lock()
				*rounds = append(*rounds, req.CouncilRound)
				mu.Unlock()
			}
			if err := failRounds[req.CouncilRound]; err != nil {
				return providers.ProposalReviewResult{}, err
			}
			return providers.ProposalReviewResult{
				Recommendation: "approve",
				AxisScore:      75,
				Summary:        fmt.Sprintf("%s approved", req.ReviewerRole),
				Scores:         map[string]any{"confidence": 75.0},
				Call: &providers.AnalysisCall{
					ModelProvider:    name,
					ModelName:        name + "-model",
					RequestPayload:   map[string]any{"round": req.CouncilRound},
					ResponsePayload:  map[string]any{"recommendation": "approve"},
					StructuredOutput: map[string]any{"role": req.ReviewerRole},
					Status:           "succeeded",
				},
			}, nil
		},
	}
}

func testCouncilCandidate() research.CouncilCandidate {
	return research.CouncilCandidate{
		EscalationID:          "escalation-1",
		ProposalID:            "proposal-1",
		ThreadID:              "thread-1",
		ProposalTitle:         "Proposal",
		ProposalSummary:       "Summary",
		Hypothesis:            "Hypothesis",
		Status:                "council_required",
		SourceTitle:           "Source",
		TasteConfidence:       64,
		EscalationSummary:     "Needs council review",
		EscalationReasonsJSON: json.RawMessage(`["disagreement"]`),
		PriorReviewsJSON:      json.RawMessage(`[]`),
	}
}

func TestCollectVotesRunsCouncilSeatsInParallel(t *testing.T) {
	store := &councilTestStore{}
	candidate := testCouncilCandidate()
	gate := newCouncilStartGate(3)
	service := NewService(nil, store,
		Member{Role: "council_chair", Analyzer: councilApproveProvider("openai-council-chair", gate, nil, 0)},
		Member{Role: "contrarian_councilor", Analyzer: councilApproveProvider("anthropic-council-contrarian", gate, nil, 0)},
		Member{Role: "resource_governor", Analyzer: councilApproveProvider("gemini-council-resource", gate, nil, 0)},
	)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	votes, err := service.collectVotes(ctx, candidate, 1, nil, nil)
	if err != nil {
		t.Fatalf("collectVotes returned error: %v", err)
	}
	if len(votes) != 3 {
		t.Fatalf("expected 3 votes, got %d", len(votes))
	}
	if gate.startedCount() != 3 {
		t.Fatalf("expected all 3 seats to start, got %d", gate.startedCount())
	}
}

func TestCollectVotesPreservesConfiguredSeatOrder(t *testing.T) {
	store := &councilTestStore{}
	candidate := testCouncilCandidate()
	service := NewService(nil, store,
		Member{Role: "council_chair", Analyzer: councilApproveProvider("openai-council-chair", nil, nil, 40*time.Millisecond)},
		Member{Role: "contrarian_councilor", Analyzer: councilApproveProvider("anthropic-council-contrarian", nil, nil, 5*time.Millisecond)},
		Member{Role: "resource_governor", Analyzer: councilApproveProvider("gemini-council-resource", nil, nil, 20*time.Millisecond)},
	)

	votes, err := service.collectVotes(context.Background(), candidate, 1, nil, nil)
	if err != nil {
		t.Fatalf("collectVotes returned error: %v", err)
	}

	roles := []string{
		votes[0].CouncilRole,
		votes[1].CouncilRole,
		votes[2].CouncilRole,
	}
	want := []string{"council_chair", "contrarian_councilor", "resource_governor"}
	for i := range want {
		if roles[i] != want[i] {
			t.Fatalf("vote role at index %d = %q, want %q", i, roles[i], want[i])
		}
	}
	if got := store.voteUpserts[2].CouncilRole; got != "resource_governor" {
		t.Fatalf("expected deterministic persistence order, got final role %q", got)
	}
}

func TestRunSuccessfulParallelRoundPreservesDeliberation(t *testing.T) {
	store := &councilTestStore{
		candidates: []research.CouncilCandidate{testCouncilCandidate()},
	}
	service := NewService(nil, store,
		Member{Role: "council_chair", Analyzer: councilApproveProvider("openai-council-chair", nil, nil, 15*time.Millisecond)},
		Member{Role: "contrarian_councilor", Analyzer: councilApproveProvider("anthropic-council-contrarian", nil, nil, 0)},
		Member{Role: "resource_governor", Analyzer: councilApproveProvider("gemini-council-resource", nil, nil, 5*time.Millisecond)},
	)

	result, err := service.Run(context.Background(), RunRequest{Limit: 1})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if result.Resolved != 1 || result.Approved != 1 {
		t.Fatalf("unexpected result counts: %+v", result)
	}
	if result.VotesCreated != 3 {
		t.Fatalf("expected 3 votes created, got %d", result.VotesCreated)
	}
	if len(store.proposalStatusCalls) != 1 || store.proposalStatusCalls[0].Status != "approved" {
		t.Fatalf("expected proposal approval, got %+v", store.proposalStatusCalls)
	}
}

func TestRunMarksProposalPendingAfterPartialCouncilRoundFailure(t *testing.T) {
	store := &councilTestStore{
		candidates: []research.CouncilCandidate{testCouncilCandidate()},
	}
	service := NewService(nil, store,
		Member{Role: "council_chair", Analyzer: councilApproveProvider("openai-council-chair", nil, nil, 0)},
		Member{Role: "contrarian_councilor", Analyzer: councilFailureProvider("anthropic-council-contrarian", nil, map[int]error{1: errors.New("provider timeout")})},
		Member{Role: "resource_governor", Analyzer: councilApproveProvider("gemini-council-resource", nil, nil, 0)},
	)

	result, err := service.Run(context.Background(), RunRequest{Limit: 1})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if result.VotesCreated != 2 {
		t.Fatalf("expected 2 successful votes to persist, got %d", result.VotesCreated)
	}
	if result.Resolved != 0 || result.Approved != 0 || result.RoundTwoCount != 0 {
		t.Fatalf("expected unresolved retry result, got %+v", result)
	}
	if len(store.voteUpserts) != 2 {
		t.Fatalf("expected 2 persisted council votes, got %d", len(store.voteUpserts))
	}
	if len(store.proposalStatusCalls) != 0 {
		t.Fatalf("expected proposal status to remain unchanged, got %+v", store.proposalStatusCalls)
	}
	lastUpdate := store.escalationUpdates[len(store.escalationUpdates)-1]
	if lastUpdate.Status != "pending" {
		t.Fatalf("expected escalation reset to pending, got %q", lastUpdate.Status)
	}
	if lastUpdate.CurrentRound == nil || *lastUpdate.CurrentRound != 1 {
		t.Fatalf("expected retry current round 1, got %+v", lastUpdate.CurrentRound)
	}
	if lastUpdate.Summary == "" {
		t.Fatalf("expected retry summary, got empty summary")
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

func TestRunSkipsRoundTwoUntilRoundOneFullySucceeds(t *testing.T) {
	store := &councilTestStore{
		candidates: []research.CouncilCandidate{testCouncilCandidate()},
	}
	var chairRounds []int
	var contrarianRounds []int
	var resourceRounds []int
	service := NewService(nil, store,
		Member{Role: "council_chair", Analyzer: councilApproveProvider("openai-council-chair", nil, &chairRounds, 0)},
		Member{Role: "contrarian_councilor", Analyzer: councilFailureProvider("anthropic-council-contrarian", &contrarianRounds, map[int]error{1: errors.New("provider timeout")})},
		Member{Role: "resource_governor", Analyzer: councilApproveProvider("gemini-council-resource", nil, &resourceRounds, 0)},
	)

	if _, err := service.Run(context.Background(), RunRequest{Limit: 1}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	rounds := append(append([]int{}, chairRounds...), contrarianRounds...)
	rounds = append(rounds, resourceRounds...)
	if len(rounds) != 3 {
		t.Fatalf("expected exactly one call per seat in round 1, got %v", rounds)
	}
	for _, round := range rounds {
		if round != 1 {
			t.Fatalf("expected no round 2 reviews after partial round 1 failure, got rounds %v", rounds)
		}
	}
}

func TestMergeCouncilRetryEvidencePreservesExistingContext(t *testing.T) {
	existing := json.RawMessage(`{
		"escalation_summary": "Original escalation summary",
		"recommendation_counts": {"revise": 3},
		"retry_count": 1
	}`)

	mergedRaw, err := mergeCouncilRetryEvidence(existing, errors.New("provider timeout"))
	if err != nil {
		t.Fatalf("mergeCouncilRetryEvidence returned error: %v", err)
	}

	var merged map[string]any
	if err := json.Unmarshal(mergedRaw, &merged); err != nil {
		t.Fatalf("decode merged evidence: %v", err)
	}

	if merged["escalation_summary"] != "Original escalation summary" {
		t.Fatalf("expected original escalation summary to be preserved, got %#v", merged["escalation_summary"])
	}
	if merged["last_retry_error"] != "provider timeout" {
		t.Fatalf("expected retry error to be recorded, got %#v", merged["last_retry_error"])
	}
	if merged["retry_count"] != float64(2) {
		t.Fatalf("expected retry_count 2, got %#v", merged["retry_count"])
	}
}
