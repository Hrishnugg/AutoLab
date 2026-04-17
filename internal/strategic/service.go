package strategic

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"

	confidencepkg "github.com/Hrishnugg/AutoLab/internal/confidence"
	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/taste"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
	Resolve(context.Context, ResolveRequest) error
}

type Scheduler interface {
	Schedule(context.Context, RunRequest) error
	ScheduleThreadReview(context.Context, string, string) error
	SchedulePortfolioReview(context.Context, string) error
}

type RunRequest struct {
	Limit       int    `json:"limit"`
	SessionKind string `json:"session_kind,omitempty"`
	ThreadID    string `json:"thread_id,omitempty"`
	TriggerKind string `json:"trigger_kind,omitempty"`
}

type ResolveRequest struct {
	SessionID string `json:"session_id"`
	Decision  string `json:"decision"`
	Summary   string `json:"summary,omitempty"`
}

type RunResult struct {
	Processed                 int      `json:"processed"`
	SessionsCreated           int      `json:"sessions_created"`
	Resolved                  int      `json:"resolved"`
	HumanGateCount            int      `json:"human_gate_count"`
	BlockedConfigurationCount int      `json:"blocked_configuration_count"`
	RoundTwoCount             int      `json:"round_two_count"`
	SessionIDs                []string `json:"session_ids"`
	ThreadIDs                 []string `json:"thread_ids"`
}

type Member struct {
	Role        string
	PrimaryAxis string
	Analyzer    providers.AnalysisProvider
}

type Config struct {
	PrimaryAxisWeight     float64
	DisagreementThreshold float64
}

type researchStore interface {
	llmtrace.Store
	GetActivePortfolioPolicy(context.Context) (research.PortfolioPolicy, bool, error)
	ListStrategicThreadCandidates(context.Context, research.ListStrategicThreadCandidatesParams) ([]research.StrategicThreadCandidate, error)
	CreateStrategicCouncilSession(context.Context, research.CreateStrategicCouncilSessionParams) (research.StrategicCouncilSession, error)
	UpdateStrategicCouncilSession(context.Context, research.UpdateStrategicCouncilSessionParams) error
	GetStrategicCouncilSession(context.Context, string) (research.StrategicCouncilSession, bool, error)
	ResolveStrategicCouncilSessionByHuman(context.Context, research.ResolveStrategicCouncilSessionParams) error
	UpsertStrategicCouncilVote(context.Context, research.UpsertStrategicCouncilVoteParams) error
	UpsertThreadAllocation(context.Context, research.UpsertThreadAllocationParams) error
	InsertDiscoveryEntry(context.Context, research.InsertDiscoveryEntryParams) error
}

type Service struct {
	logger                           *slog.Logger
	research                         researchStore
	members                          []Member
	requiredDistinctNonMockProviders int
	configurationError               string
	refresher                        manifests.RefreshScheduler
	contexts                         manifests.ContextBuilder
	tasteScheduler                   taste.Scheduler
	config                           Config
}

type memberVote struct {
	SeatRole              string
	ModelProvider         string
	ModelName             string
	PrimaryAxis           string
	Recommendation        string
	Confidence            float64
	HardVeto              bool
	Summary               string
	AxisScores            map[string]float64
	CrossAxisTensions     []string
	ProposedActions       providers.StrategicActions
	ReasoningJSON         json.RawMessage
	AxisScoresJSON        json.RawMessage
	CrossAxisTensionsJSON json.RawMessage
	ActionProposalJSON    json.RawMessage
	LLMRunID              *string
	Round                 int
}

type strategicVoteBuild struct {
	vote memberVote
	call *providers.AnalysisCall
}

type strategicVoteBuildResult struct {
	index    int
	role     string
	provider string
	build    strategicVoteBuild
	err      error
}

type strategicRoundSeatSuccess struct {
	Role     string `json:"role"`
	Provider string `json:"provider"`
}

type strategicRoundSeatFailure struct {
	Role     string `json:"role"`
	Provider string `json:"provider"`
	Error    string `json:"error"`
}

type strategicRoundError struct {
	round     int
	successes []strategicRoundSeatSuccess
	failures  []strategicRoundSeatFailure
}

func (e *strategicRoundError) Error() string {
	if e == nil {
		return ""
	}
	parts := make([]string, 0, len(e.failures))
	for _, failure := range e.failures {
		parts = append(parts, fmt.Sprintf("%s (%s): %s", failure.Role, failure.Provider, failure.Error))
	}
	return fmt.Sprintf("strategic council round %d requires retry after seat failures: %s", e.round, strings.Join(parts, "; "))
}

func (e *strategicRoundError) RetryEvidence() map[string]any {
	if e == nil {
		return map[string]any{}
	}
	return map[string]any{
		"partial_round_failure": true,
		"failed_seats":          e.failures,
		"successful_seats":      e.successes,
		"retry_summary":         e.RetrySummary(),
		"failure_round":         e.round,
	}
}

func (e *strategicRoundError) RetrySummary() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("Strategic council round %d requires retry after partial seat failures.", e.round)
}

func (e *strategicRoundError) RetryRound() int {
	if e == nil {
		return 0
	}
	return e.round
}

type sessionDecision struct {
	Recommendation string
	Summary        string
	AverageScore   float64
	AxisVariance   map[string]float64
	AutoActions    providers.StrategicActions
	HumanActions   providers.StrategicActions
	HumanGate      bool
	RoundTwo       bool
	Evidence       map[string]any
}

func NewService(logger *slog.Logger, researchStore researchStore, config Config, members ...Member) *Service {
	if config.PrimaryAxisWeight <= 0 {
		config.PrimaryAxisWeight = 2
	}
	if config.DisagreementThreshold <= 0 {
		config.DisagreementThreshold = 25
	}

	configured := make([]Member, 0, len(members))
	for _, member := range members {
		if member.Analyzer == nil || strings.TrimSpace(member.Role) == "" {
			continue
		}
		if strings.TrimSpace(member.PrimaryAxis) == "" {
			member.PrimaryAxis = "strategy"
		}
		configured = append(configured, member)
	}

	return &Service{
		logger:   logger,
		research: researchStore,
		members:  configured,
		config:   config,
	}
}

func (s *Service) WithProviderPolicy(requiredDistinct int) *Service {
	s.requiredDistinctNonMockProviders = requiredDistinct
	return s
}

func (s *Service) WithConfigurationError(message string) *Service {
	s.configurationError = strings.TrimSpace(message)
	return s
}

func (s *Service) WithManifestRefresher(refresher manifests.RefreshScheduler) *Service {
	s.refresher = refresher
	return s
}

func (s *Service) WithContextBuilder(builder manifests.ContextBuilder) *Service {
	s.contexts = builder
	return s
}

func (s *Service) WithTasteScheduler(scheduler taste.Scheduler) *Service {
	s.tasteScheduler = scheduler
	return s
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("strategic service not configured")
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}
	triggerKind := strings.TrimSpace(req.TriggerKind)
	if triggerKind == "" {
		triggerKind = "manual"
	}

	policy, ok, err := s.research.GetActivePortfolioPolicy(ctx)
	if err != nil {
		return RunResult{}, err
	}
	if !ok {
		return RunResult{}, fmt.Errorf("active portfolio policy not configured")
	}

	threadCandidates, err := s.research.ListStrategicThreadCandidates(ctx, research.ListStrategicThreadCandidatesParams{
		Limit:    limit,
		ThreadID: strings.TrimSpace(req.ThreadID),
	})
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		SessionIDs: make([]string, 0, len(threadCandidates)+1),
		ThreadIDs:  make([]string, 0, len(threadCandidates)),
	}

	if s.shouldRunPortfolio(req) {
		session, decision, blocked, err := s.runPortfolioSession(ctx, triggerKind, policy, threadCandidates)
		if err != nil {
			return result, err
		}
		result.SessionIDs = append(result.SessionIDs, session.ID)
		result.Processed++
		result.SessionsCreated++
		if blocked {
			result.BlockedConfigurationCount++
		} else {
			if decision.RoundTwo {
				result.RoundTwoCount++
			}
			if decision.HumanGate {
				result.HumanGateCount++
			} else {
				result.Resolved++
			}
		}
	}

	threadDecisions := make([]threadDecisionRecord, 0, len(threadCandidates))
	if s.shouldRunThreads(req) {
		for _, candidate := range threadCandidates {
			session, decision, blocked, err := s.runThreadSession(ctx, triggerKind, policy, candidate, threadCandidates)
			if err != nil {
				return result, err
			}
			result.SessionIDs = append(result.SessionIDs, session.ID)
			result.ThreadIDs = append(result.ThreadIDs, candidate.ThreadID)
			result.Processed++
			result.SessionsCreated++
			if blocked {
				result.BlockedConfigurationCount++
				continue
			}
			if decision.RoundTwo {
				result.RoundTwoCount++
			}
			if decision.HumanGate {
				result.HumanGateCount++
			} else {
				result.Resolved++
			}
			threadDecisions = append(threadDecisions, threadDecisionRecord{
				Candidate: candidate,
				SessionID: session.ID,
				Decision:  decision,
			})
		}
		if len(threadDecisions) > 0 {
			if err := s.rebalanceThreadAllocations(ctx, policy, threadDecisions); err != nil {
				return result, err
			}
			if s.tasteScheduler != nil {
				if err := s.tasteScheduler.ScheduleRollupRefresh(ctx, taste.RollupRefreshRequest{
					Reason: "strategic_portfolio_rebalance",
				}); err != nil {
					return result, err
				}
			}
		}
	}

	return result, nil
}

func (s *Service) Resolve(ctx context.Context, req ResolveRequest) error {
	if s.research == nil {
		return fmt.Errorf("strategic service not configured")
	}
	session, ok, err := s.research.GetStrategicCouncilSession(ctx, req.SessionID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("strategic session %s not found", req.SessionID)
	}
	if err := s.research.ResolveStrategicCouncilSessionByHuman(ctx, research.ResolveStrategicCouncilSessionParams{
		SessionID:  req.SessionID,
		Decision:   req.Decision,
		Summary:    req.Summary,
		ResolvedBy: "human",
	}); err != nil {
		return err
	}
	if s.refresher != nil {
		switch session.ScopeKind {
		case "thread":
			if session.ScopeRef != nil {
				if err := s.refresher.ScheduleThread(ctx, *session.ScopeRef, "strategic_human_resolution"); err != nil {
					return err
				}
			}
		default:
			if err := s.refresher.ScheduleGlobal(ctx, "strategic_human_resolution"); err != nil {
				return err
			}
		}
	}
	if s.tasteScheduler != nil && session.ScopeKind == "thread" && session.ScopeRef != nil {
		if err := s.tasteScheduler.ScheduleRollupRefresh(ctx, taste.RollupRefreshRequest{
			ThreadID: *session.ScopeRef,
			Reason:   "strategic_human_resolution",
		}); err != nil {
			return err
		}
	}
	return s.insertDiscoveryEntry(ctx, session.ScopeRef, nil, "warning", "Strategic human resolution applied", firstNonEmpty(strings.TrimSpace(req.Summary), "Operator resolved a strategic council session."), map[string]any{
		"session_id": req.SessionID,
		"decision":   req.Decision,
	})
}

type threadDecisionRecord struct {
	Candidate research.StrategicThreadCandidate
	SessionID string
	Decision  sessionDecision
}

func (s *Service) runPortfolioSession(ctx context.Context, triggerKind string, policy research.PortfolioPolicy, threads []research.StrategicThreadCandidate) (research.StrategicCouncilSession, sessionDecision, bool, error) {
	scopeKind := "portfolio"
	session, err := s.research.CreateStrategicCouncilSession(ctx, research.CreateStrategicCouncilSessionParams{
		SessionKind: "portfolio_review",
		ScopeKind:   scopeKind,
		TriggerKind: triggerKind,
		Status:      "under_review",
	})
	if err != nil {
		return research.StrategicCouncilSession{}, sessionDecision{}, false, err
	}
	if policyErr := s.providerPolicyError(); policyErr != "" {
		if err := s.blockConfiguration(ctx, session.ID, "portfolio_review", scopeKind, nil, policyErr); err != nil {
			return session, sessionDecision{}, true, err
		}
		fresh, _, getErr := s.research.GetStrategicCouncilSession(ctx, session.ID)
		return fresh, sessionDecision{}, true, getErr
	}

	decision, err := s.deliberateSession(ctx, session.ID, "portfolio_review", scopeKind, nil, triggerKind, policy, nil, threads)
	if err != nil {
		if retryErr := s.recordRetryState(ctx, session.ID, "portfolio_review", scopeKind, nil, err); retryErr != nil {
			return session, sessionDecision{}, false, fmt.Errorf("%w; failed to persist strategic retry state: %v", err, retryErr)
		}
		return session, sessionDecision{}, false, err
	}
	if err := s.research.UpdateStrategicCouncilSession(ctx, research.UpdateStrategicCouncilSessionParams{
		ID:                     session.ID,
		Status:                 strategicSessionStatus(decision.HumanGate),
		Summary:                decision.Summary,
		EvidenceJSON:           mustJSON(decision.Evidence),
		CurrentRound:           roundCount(decision.RoundTwo),
		FinalRecommendation:    decision.Recommendation,
		ResolvedBy:             strategicResolvedBy(decision.HumanGate),
		AutoAppliedActionsJSON: mustJSON(map[string]any{}),
		HumanGateActionsJSON:   mustJSON(decision.HumanActions),
		Finished:               true,
	}); err != nil {
		return session, decision, false, err
	}
	if s.refresher != nil {
		if err := s.refresher.ScheduleGlobal(ctx, "strategic_portfolio_review"); err != nil {
			return session, decision, false, err
		}
	}
	if err := s.insertDiscoveryEntry(ctx, nil, nil, "insight", "Strategic portfolio review completed", decision.Summary, map[string]any{
		"session_id":        session.ID,
		"session_kind":      "portfolio_review",
		"recommendation":    decision.Recommendation,
		"human_gate":        decision.HumanGate,
		"average_score":     decision.AverageScore,
		"auto_actions":      map[string]any{},
		"human_actions":     decision.HumanActions,
		"decision_evidence": decision.Evidence,
	}); err != nil && s.logger != nil {
		s.logger.Warn("insert strategic portfolio discovery entry", "session_id", session.ID, "error", err)
	}
	fresh, _, getErr := s.research.GetStrategicCouncilSession(ctx, session.ID)
	return fresh, decision, false, getErr
}

func (s *Service) runThreadSession(ctx context.Context, triggerKind string, policy research.PortfolioPolicy, candidate research.StrategicThreadCandidate, portfolioThreads []research.StrategicThreadCandidate) (research.StrategicCouncilSession, sessionDecision, bool, error) {
	scopeRef := candidate.ThreadID
	session, err := s.research.CreateStrategicCouncilSession(ctx, research.CreateStrategicCouncilSessionParams{
		SessionKind: "thread_review",
		ScopeKind:   "thread",
		ScopeRef:    &scopeRef,
		TriggerKind: triggerKind,
		Status:      "under_review",
	})
	if err != nil {
		return research.StrategicCouncilSession{}, sessionDecision{}, false, err
	}
	if policyErr := s.providerPolicyError(); policyErr != "" {
		if err := s.blockConfiguration(ctx, session.ID, "thread_review", "thread", &scopeRef, policyErr); err != nil {
			return session, sessionDecision{}, true, err
		}
		fresh, _, getErr := s.research.GetStrategicCouncilSession(ctx, session.ID)
		return fresh, sessionDecision{}, true, getErr
	}

	decision, err := s.deliberateSession(ctx, session.ID, "thread_review", "thread", &scopeRef, triggerKind, policy, &candidate, portfolioThreads)
	if err != nil {
		if retryErr := s.recordRetryState(ctx, session.ID, "thread_review", "thread", &scopeRef, err); retryErr != nil {
			return session, sessionDecision{}, false, fmt.Errorf("%w; failed to persist strategic retry state: %v", err, retryErr)
		}
		return session, sessionDecision{}, false, err
	}
	s.applyTasteRollup(candidate, &decision)

	if err := s.applyThreadAutoActions(ctx, candidate.ThreadID, session.ID, candidate.Title, decision.AutoActions); err != nil {
		return session, decision, false, err
	}

	if err := s.research.UpdateStrategicCouncilSession(ctx, research.UpdateStrategicCouncilSessionParams{
		ID:                     session.ID,
		Status:                 strategicSessionStatus(decision.HumanGate),
		Summary:                decision.Summary,
		EvidenceJSON:           mustJSON(decision.Evidence),
		CurrentRound:           roundCount(decision.RoundTwo),
		FinalRecommendation:    decision.Recommendation,
		ResolvedBy:             strategicResolvedBy(decision.HumanGate),
		AutoAppliedActionsJSON: mustJSON(decision.AutoActions),
		HumanGateActionsJSON:   mustJSON(decision.HumanActions),
		Finished:               true,
	}); err != nil {
		return session, decision, false, err
	}

	if s.refresher != nil {
		if err := s.refresher.ScheduleThread(ctx, candidate.ThreadID, "strategic_thread_review"); err != nil {
			return session, decision, false, err
		}
		if err := s.refresher.ScheduleGlobal(ctx, "strategic_thread_review"); err != nil {
			return session, decision, false, err
		}
	}
	if s.tasteScheduler != nil {
		if err := s.tasteScheduler.ScheduleRollupRefresh(ctx, taste.RollupRefreshRequest{
			ThreadID: candidate.ThreadID,
			Reason:   "strategic_thread_review",
		}); err != nil {
			return session, decision, false, err
		}
	}

	entryType := "insight"
	if decision.HumanGate {
		entryType = "warning"
	}
	if err := s.insertDiscoveryEntry(ctx, &candidate.ThreadID, nil, entryType, fmt.Sprintf("Strategic %s for %s", decision.Recommendation, candidate.Title), decision.Summary, map[string]any{
		"session_id":        session.ID,
		"session_kind":      "thread_review",
		"recommendation":    decision.Recommendation,
		"human_gate":        decision.HumanGate,
		"auto_actions":      decision.AutoActions,
		"human_actions":     decision.HumanActions,
		"decision_evidence": decision.Evidence,
	}); err != nil && s.logger != nil {
		s.logger.Warn("insert strategic thread discovery entry", "session_id", session.ID, "thread_id", candidate.ThreadID, "error", err)
	}

	fresh, _, getErr := s.research.GetStrategicCouncilSession(ctx, session.ID)
	return fresh, decision, false, getErr
}

func (s *Service) deliberateSession(ctx context.Context, sessionID, sessionKind, scopeKind string, scopeRef *string, triggerKind string, policy research.PortfolioPolicy, candidate *research.StrategicThreadCandidate, portfolioThreads []research.StrategicThreadCandidate) (sessionDecision, error) {
	workingContext := s.buildWorkingContext(ctx, sessionKind, candidate)
	threadSnapshotJSON := mustJSON(candidate)
	portfolioSnapshotJSON := mustJSON(map[string]any{
		"threads": portfolioThreads,
	})
	policyJSON := mustJSON(policy)
	recentSignalsJSON := mustJSON(buildRecentSignals(candidate, portfolioThreads))

	roundOne, err := s.collectVotes(ctx, sessionID, sessionKind, scopeKind, scopeRef, 1, workingContext, threadSnapshotJSON, portfolioSnapshotJSON, policyJSON, recentSignalsJSON, "", nil)
	if err != nil {
		return sessionDecision{}, err
	}
	triggerReasons, variances := s.secondRoundTriggers(roundOne)
	if len(triggerReasons) == 0 {
		return s.resolveDecision(roundOne, nil, variances), nil
	}

	roundOneSummary := summarizeStrategicVotes(roundOne)
	roundTwo, err := s.collectVotes(ctx, sessionID, sessionKind, scopeKind, scopeRef, 2, workingContext, threadSnapshotJSON, portfolioSnapshotJSON, policyJSON, recentSignalsJSON, roundOneSummary, roundOne)
	if err != nil {
		return sessionDecision{}, err
	}
	decision := s.resolveDecision(roundOne, roundTwo, variances)
	decision.RoundTwo = true
	if decision.Evidence == nil {
		decision.Evidence = map[string]any{}
	}
	decision.Evidence["round_two_trigger_reasons"] = triggerReasons
	decision.Evidence["trigger_kind"] = triggerKind
	return decision, nil
}

func (s *Service) collectVotes(ctx context.Context, sessionID, sessionKind, scopeKind string, scopeRef *string, round int, workingContext string, threadSnapshotJSON, portfolioSnapshotJSON, policyJSON, recentSignalsJSON json.RawMessage, priorSummary string, priorVotes []memberVote) ([]memberVote, error) {
	builds := s.collectVoteBuilds(ctx, sessionKind, scopeKind, scopeRef, round, workingContext, threadSnapshotJSON, portfolioSnapshotJSON, policyJSON, recentSignalsJSON, priorSummary, priorVotes)
	votes := make([]memberVote, 0, len(s.members))
	successes := make([]strategicRoundSeatSuccess, 0, len(builds))
	failures := make([]strategicRoundSeatFailure, 0)
	for _, result := range builds {
		if result.err != nil {
			failures = append(failures, strategicRoundSeatFailure{
				Role:     result.role,
				Provider: result.provider,
				Error:    result.err.Error(),
			})
			continue
		}

		llmRunID, err := llmtrace.Persist(ctx, s.research, strategicPromptVersionParams(), result.build.call)
		if err != nil {
			failures = append(failures, strategicRoundSeatFailure{
				Role:     result.role,
				Provider: result.provider,
				Error:    fmt.Sprintf("persist strategic llm trace: %v", err),
			})
			continue
		}

		vote := result.build.vote
		vote.LLMRunID = llmRunID
		if err := s.research.UpsertStrategicCouncilVote(ctx, research.UpsertStrategicCouncilVoteParams{
			SessionID:             sessionID,
			Round:                 round,
			SeatRole:              vote.SeatRole,
			ModelProvider:         vote.ModelProvider,
			ModelName:             vote.ModelName,
			PrimaryAxis:           vote.PrimaryAxis,
			AxisScoresJSON:        vote.AxisScoresJSON,
			Recommendation:        vote.Recommendation,
			Confidence:            vote.Confidence,
			ReasoningJSON:         vote.ReasoningJSON,
			HardVeto:              vote.HardVeto,
			CrossAxisTensionsJSON: vote.CrossAxisTensionsJSON,
			ActionProposalJSON:    vote.ActionProposalJSON,
			LLMRunID:              vote.LLMRunID,
		}); err != nil {
			failures = append(failures, strategicRoundSeatFailure{
				Role:     result.role,
				Provider: result.provider,
				Error:    fmt.Sprintf("upsert strategic council vote: %v", err),
			})
			continue
		}
		votes = append(votes, vote)
		successes = append(successes, strategicRoundSeatSuccess{
			Role:     vote.SeatRole,
			Provider: vote.ModelProvider,
		})
	}

	if len(failures) > 0 {
		return votes, &strategicRoundError{
			round:     round,
			successes: successes,
			failures:  failures,
		}
	}

	return votes, nil
}

func (s *Service) collectVoteBuilds(ctx context.Context, sessionKind, scopeKind string, scopeRef *string, round int, workingContext string, threadSnapshotJSON, portfolioSnapshotJSON, policyJSON, recentSignalsJSON json.RawMessage, priorSummary string, priorVotes []memberVote) []strategicVoteBuildResult {
	results := make([]strategicVoteBuildResult, len(s.members))
	var wg sync.WaitGroup
	for index, member := range s.members {
		wg.Add(1)
		go func(index int, member Member) {
			defer wg.Done()
			build, err := s.reviewStrategicVote(ctx, member, sessionKind, scopeKind, scopeRef, round, workingContext, threadSnapshotJSON, portfolioSnapshotJSON, policyJSON, recentSignalsJSON, priorSummary, priorVotes)
			provider := ""
			if member.Analyzer != nil {
				provider = member.Analyzer.Name()
			}
			results[index] = strategicVoteBuildResult{
				index:    index,
				role:     member.Role,
				provider: provider,
				build:    build,
				err:      err,
			}
		}(index, member)
	}
	wg.Wait()
	return results
}

func (s *Service) reviewStrategicVote(ctx context.Context, member Member, sessionKind, scopeKind string, scopeRef *string, round int, workingContext string, threadSnapshotJSON, portfolioSnapshotJSON, policyJSON, recentSignalsJSON json.RawMessage, priorSummary string, priorVotes []memberVote) (strategicVoteBuild, error) {
	if member.Analyzer == nil {
		return strategicVoteBuild{}, fmt.Errorf("member %s analyzer not configured", member.Role)
	}
	result, err := member.Analyzer.ReviewStrategicCouncil(ctx, providers.StrategicCouncilRequest{
		SessionKind:           sessionKind,
		ScopeKind:             scopeKind,
		ScopeRef:              deref(scopeRef),
		SeatRole:              member.Role,
		PrimaryAxis:           member.PrimaryAxis,
		DeliberationStage:     fmt.Sprintf("strategic_round_%d", round),
		CouncilRound:          round,
		ThreadSnapshotJSON:    threadSnapshotJSON,
		PortfolioSnapshotJSON: portfolioSnapshotJSON,
		AllocationPolicyJSON:  policyJSON,
		RecentSignalsJSON:     recentSignalsJSON,
		WorkingContext:        workingContext,
		PriorSessionSummary:   priorSummary,
		PriorVotes:            toStrategicVoteContexts(priorVotes),
	})
	if err != nil {
		return strategicVoteBuild{}, err
	}
	modelProvider := member.Analyzer.Name()
	modelName := ""
	if result.Call != nil {
		modelProvider = firstNonEmpty(result.Call.ModelProvider, modelProvider)
		modelName = result.Call.ModelName
	}
	reasoningJSON := mustJSON(result.Reasoning)
	axisScoresJSON := mustJSON(result.AxisScores)
	crossAxisJSON := mustJSON(result.CrossAxisTensions)
	actionProposalJSON := mustJSON(result.ProposedActions)
	return strategicVoteBuild{
		vote: memberVote{
			SeatRole:              member.Role,
			ModelProvider:         modelProvider,
			ModelName:             modelName,
			PrimaryAxis:           member.PrimaryAxis,
			Recommendation:        strings.ToLower(strings.TrimSpace(result.Recommendation)),
			Confidence:            result.Confidence,
			HardVeto:              result.HardVeto,
			Summary:               result.Summary,
			AxisScores:            cloneFloatMap(result.AxisScores),
			CrossAxisTensions:     append([]string(nil), result.CrossAxisTensions...),
			ProposedActions:       result.ProposedActions,
			ReasoningJSON:         reasoningJSON,
			AxisScoresJSON:        axisScoresJSON,
			CrossAxisTensionsJSON: crossAxisJSON,
			ActionProposalJSON:    actionProposalJSON,
			Round:                 round,
		},
		call: result.Call,
	}, nil
}

func (s *Service) secondRoundTriggers(votes []memberVote) ([]string, map[string]float64) {
	if len(votes) == 0 {
		return nil, map[string]float64{}
	}
	reasons := make([]string, 0, 3)
	variances := axisVariances(votes)
	if hasHardVeto(votes) {
		reasons = append(reasons, "hard_veto")
	}
	for axis, variance := range variances {
		if variance >= s.config.DisagreementThreshold {
			reasons = append(reasons, axis+"_variance")
			break
		}
	}
	if materiallyConflictingActions(votes) {
		reasons = append(reasons, "action_conflict")
	}
	return reasons, variances
}

func (s *Service) resolveDecision(roundOne []memberVote, roundTwo []memberVote, variances map[string]float64) sessionDecision {
	activeVotes := roundOne
	if len(roundTwo) > 0 {
		activeVotes = roundTwo
	}
	counts := map[string]int{}
	totalScore := 0.0
	totalConfidence := 0.0
	summaries := make([]string, 0, len(activeVotes))
	for _, vote := range activeVotes {
		counts[vote.Recommendation]++
		totalScore += weightedVoteScore(vote, s.config.PrimaryAxisWeight)
		// Normalize: LLM-emitted confidence may be 0..1 or 0..100.
		totalConfidence += confidencepkg.Normalize(vote.Confidence)
		if summary := strings.TrimSpace(vote.Summary); summary != "" {
			summaries = append(summaries, fmt.Sprintf("%s: %s", vote.SeatRole, summary))
		}
	}
	avgScore := 0.0
	avgConfidence := 0.0
	if len(activeVotes) > 0 {
		avgScore = totalScore / float64(len(activeVotes))
		avgConfidence = totalConfidence / float64(len(activeVotes))
	}

	autoActions := aggregateAutoActions(activeVotes, avgScore)
	humanActions := providers.StrategicActions{}
	humanGate := false
	if lifecycle := dominantLifecycleAction(activeVotes); lifecycle != "" {
		humanActions = autoActions
		humanActions.LifecycleAction = lifecycle
		humanGate = true
	}
	if hasHardVeto(activeVotes) {
		humanGate = true
		if humanActions.LifecycleAction == "" {
			humanActions = autoActions
		}
	}

	recommendation := aggregateRecommendation(activeVotes, avgScore, autoActions.DispatchPolicy, humanActions.LifecycleAction)
	summary := fmt.Sprintf("Strategic council reviewed %d seat votes with average weighted score %.2f and confidence %.2f, resulting in %s.", len(activeVotes), avgScore, avgConfidence, recommendation)
	if humanGate {
		summary = fmt.Sprintf("%s Human intervention is required before applying lifecycle changes.", summary)
	}

	return sessionDecision{
		Recommendation: recommendation,
		Summary:        summary,
		AverageScore:   round2(avgScore),
		AxisVariance:   variances,
		AutoActions:    autoActions,
		HumanActions:   humanActions,
		HumanGate:      humanGate,
		Evidence: map[string]any{
			"recommendation_counts": counts,
			"average_score":         round2(avgScore),
			"average_confidence":    round2(avgConfidence),
			"axis_variance":         variances,
			"member_summaries":      summaries,
			"seat_providers":        seatProviders(activeVotes),
			"round_count":           roundCount(len(roundTwo) > 0),
		},
	}
}

func (s *Service) applyThreadAutoActions(ctx context.Context, threadID, sessionID, title string, actions providers.StrategicActions) error {
	if actions.QueuePriority <= 0 {
		actions.QueuePriority = 50
	}
	if actions.MaxParallelExperiments <= 0 {
		actions.MaxParallelExperiments = 1
	}
	if actions.PortfolioTier == "" {
		actions.PortfolioTier = "core"
	}
	if actions.DispatchPolicy == "" {
		actions.DispatchPolicy = "eligible"
	}
	return s.research.UpsertThreadAllocation(ctx, research.UpsertThreadAllocationParams{
		ThreadID:                threadID,
		PortfolioTier:           actions.PortfolioTier,
		QueuePriority:           actions.QueuePriority,
		DispatchPolicy:          actions.DispatchPolicy,
		TargetBudgetCents:       actions.TargetBudgetCents,
		MaxParallelExperiments:  actions.MaxParallelExperiments,
		DecisionSourceSessionID: &sessionID,
		Rationale:               fmt.Sprintf("Strategic council auto-actions for %s.", title),
	})
}

func (s *Service) rebalanceThreadAllocations(ctx context.Context, policy research.PortfolioPolicy, decisions []threadDecisionRecord) error {
	type tierDefaults struct {
		QueuePriority          int    `json:"queue_priority"`
		DispatchPolicy         string `json:"dispatch_policy"`
		TargetBudgetCents      int64  `json:"target_budget_cents"`
		MaxParallelExperiments int    `json:"max_parallel_experiments"`
	}
	tierPolicies := map[string]tierDefaults{}
	_ = json.Unmarshal(policy.TierDefaultsJSON, &tierPolicies)

	assigned := allocatePortfolioTiers(policy, decisions)

	for _, decision := range decisions {
		tier := assigned[decision.Candidate.ThreadID]
		actions := decision.Decision.AutoActions
		if decision.Decision.HumanGate {
			actions.PortfolioTier = defaultString(decision.Candidate.Allocation.PortfolioTier, tier)
		} else {
			actions.PortfolioTier = tier
		}
		if defaults, ok := tierPolicies[tier]; ok {
			if actions.QueuePriority <= 0 {
				actions.QueuePriority = defaults.QueuePriority
			}
			if actions.DispatchPolicy == "" {
				actions.DispatchPolicy = defaults.DispatchPolicy
			}
			if actions.TargetBudgetCents <= 0 {
				actions.TargetBudgetCents = defaults.TargetBudgetCents
			}
			if actions.MaxParallelExperiments <= 0 {
				actions.MaxParallelExperiments = defaults.MaxParallelExperiments
			}
		}
		if err := s.research.UpsertThreadAllocation(ctx, research.UpsertThreadAllocationParams{
			ThreadID:                decision.Candidate.ThreadID,
			PortfolioTier:           actions.PortfolioTier,
			QueuePriority:           actions.QueuePriority,
			DispatchPolicy:          defaultString(actions.DispatchPolicy, "eligible"),
			TargetBudgetCents:       actions.TargetBudgetCents,
			MaxParallelExperiments:  maxInt(actions.MaxParallelExperiments, 1),
			DecisionSourceSessionID: &decision.SessionID,
			Rationale:               fmt.Sprintf("Strategic portfolio rebalance applied after session %s.", decision.SessionID),
		}); err != nil {
			return err
		}

		humanActions := decision.Decision.HumanActions
		if decision.Decision.HumanGate {
			if humanActions.PortfolioTier == "" {
				humanActions.PortfolioTier = tier
			}
			if humanActions.QueuePriority <= 0 {
				humanActions.QueuePriority = actions.QueuePriority
			}
			if humanActions.DispatchPolicy == "" {
				humanActions.DispatchPolicy = defaultString(actions.DispatchPolicy, "eligible")
			}
			if humanActions.TargetBudgetCents <= 0 {
				humanActions.TargetBudgetCents = actions.TargetBudgetCents
			}
			if humanActions.MaxParallelExperiments <= 0 {
				humanActions.MaxParallelExperiments = maxInt(actions.MaxParallelExperiments, 1)
			}
		}

		evidence := cloneMap(decision.Decision.Evidence)
		evidence["final_thread_allocation"] = map[string]any{
			"portfolio_tier":           actions.PortfolioTier,
			"queue_priority":           actions.QueuePriority,
			"dispatch_policy":          defaultString(actions.DispatchPolicy, "eligible"),
			"target_budget_cents":      actions.TargetBudgetCents,
			"max_parallel_experiments": maxInt(actions.MaxParallelExperiments, 1),
		}

		if err := s.research.UpdateStrategicCouncilSession(ctx, research.UpdateStrategicCouncilSessionParams{
			ID:                     decision.SessionID,
			Status:                 strategicSessionStatus(decision.Decision.HumanGate),
			Summary:                decision.Decision.Summary,
			EvidenceJSON:           mustJSON(evidence),
			CurrentRound:           roundCount(decision.Decision.RoundTwo),
			FinalRecommendation:    decision.Decision.Recommendation,
			ResolvedBy:             strategicResolvedBy(decision.Decision.HumanGate),
			AutoAppliedActionsJSON: mustJSON(actions),
			HumanGateActionsJSON:   mustJSON(humanActions),
			Finished:               true,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) applyTasteRollup(candidate research.StrategicThreadCandidate, decision *sessionDecision) {
	if decision == nil || candidate.TasteRollup == nil {
		return
	}
	hint := decodeMap(candidate.TasteRollup.AllocationHintJSON)
	payload := decodeMap(candidate.TasteRollup.PayloadJSON)

	if decision.Evidence == nil {
		decision.Evidence = map[string]any{}
	}
	decision.Evidence["taste_rollup"] = map[string]any{
		"version_id":             candidate.TasteRollup.VersionID,
		"version_name":           candidate.TasteRollup.VersionName,
		"comparison_run_id":      candidate.TasteRollup.ComparisonRunID,
		"quality_score":          candidate.TasteRollup.QualityScore,
		"calibration_confidence": candidate.TasteRollup.CalibrationConfidence,
		"outcome_momentum":       candidate.TasteRollup.OutcomeMomentum,
		"evidence_breadth":       candidate.TasteRollup.EvidenceBreadth,
	}
	decision.Evidence["taste_allocation_hint"] = hint
	if comparisonSummary, ok := payload["comparison_summary"]; ok {
		decision.Evidence["taste_comparison_summary"] = comparisonSummary
	}

	recommendedPriority := intValue(hint["recommended_queue_priority"])
	if recommendedPriority > 0 {
		if decision.AutoActions.QueuePriority > 0 {
			decision.AutoActions.QueuePriority = clampInt(int(math.Round(float64(decision.AutoActions.QueuePriority+recommendedPriority)/2.0)), 0, 100)
		} else {
			decision.AutoActions.QueuePriority = clampInt(recommendedPriority, 0, 100)
		}
	}
	recommendedBudget := int64Value(hint["recommended_target_budget_cents"])
	if recommendedBudget > 0 {
		if decision.AutoActions.TargetBudgetCents > 0 {
			decision.AutoActions.TargetBudgetCents = int64(math.Round(float64(decision.AutoActions.TargetBudgetCents+recommendedBudget) / 2.0))
		} else {
			decision.AutoActions.TargetBudgetCents = recommendedBudget
		}
	}

	suggestedTier := strings.TrimSpace(stringValue(hint["suggested_portfolio_tier"]))
	if suggestedTier != "" && suggestedTier != candidate.Allocation.PortfolioTier && boolValue(hint["human_gate_required"]) {
		decision.HumanGate = true
		if decision.HumanActions.PortfolioTier == "" {
			decision.HumanActions.PortfolioTier = suggestedTier
		}
		if decision.HumanActions.QueuePriority <= 0 {
			decision.HumanActions.QueuePriority = decision.AutoActions.QueuePriority
		}
		if decision.HumanActions.TargetBudgetCents <= 0 {
			decision.HumanActions.TargetBudgetCents = decision.AutoActions.TargetBudgetCents
		}
		if decision.HumanActions.DispatchPolicy == "" {
			decision.HumanActions.DispatchPolicy = defaultString(decision.AutoActions.DispatchPolicy, candidate.Allocation.DispatchPolicy)
		}
		if decision.HumanActions.MaxParallelExperiments <= 0 {
			decision.HumanActions.MaxParallelExperiments = maxInt(decision.AutoActions.MaxParallelExperiments, candidate.Allocation.MaxParallelExperiments)
		}
		decision.AutoActions.PortfolioTier = defaultString(candidate.Allocation.PortfolioTier, "core")
		decision.Summary = fmt.Sprintf("%s Taste maturity suggests a portfolio tier change from %s to %s, which remains human-gated.", decision.Summary, defaultString(candidate.Allocation.PortfolioTier, "core"), suggestedTier)
	}
}

func allocatePortfolioTiers(policy research.PortfolioPolicy, decisions []threadDecisionRecord) map[string]string {
	sort.SliceStable(decisions, func(i, j int) bool {
		return decisions[i].Decision.AutoActions.QueuePriority > decisions[j].Decision.AutoActions.QueuePriority
	})

	total := len(decisions)
	targetMoonshot := maxInt(policy.MinActiveMoonshots, int(math.Round(float64(total*policy.MoonshotTargetPct)/100.0)))
	targetMicro := int(math.Round(float64(total*policy.MicroTargetPct) / 100.0))
	if targetMicro > total-targetMoonshot {
		targetMicro = maxInt(0, total-targetMoonshot)
	}

	assigned := map[string]string{}
	moonshots := 0
	micros := 0

	for _, decision := range decisions {
		if decision.Decision.AutoActions.PortfolioTier == "moonshot" && moonshots < targetMoonshot {
			assigned[decision.Candidate.ThreadID] = "moonshot"
			moonshots++
		}
	}
	for _, decision := range decisions {
		if assigned[decision.Candidate.ThreadID] != "" {
			continue
		}
		if decision.Decision.AutoActions.PortfolioTier == "micro" && micros < targetMicro {
			assigned[decision.Candidate.ThreadID] = "micro"
			micros++
		}
	}
	for _, decision := range decisions {
		if assigned[decision.Candidate.ThreadID] != "" {
			continue
		}
		if moonshots < targetMoonshot {
			assigned[decision.Candidate.ThreadID] = "moonshot"
			moonshots++
			continue
		}
		if micros < targetMicro {
			assigned[decision.Candidate.ThreadID] = "micro"
			micros++
			continue
		}
		assigned[decision.Candidate.ThreadID] = "core"
	}

	return assigned
}

func (s *Service) buildWorkingContext(ctx context.Context, sessionKind string, candidate *research.StrategicThreadCandidate) string {
	if s.contexts == nil {
		return ""
	}
	if sessionKind == "portfolio_review" {
		result, err := s.contexts.AssembleContext(ctx, manifests.ContextRequest{Scope: "global", Query: "strategic portfolio review"})
		if err == nil {
			return result.AssembledText
		}
		return ""
	}
	if candidate == nil {
		return ""
	}
	threadID := candidate.ThreadID
	result, err := s.contexts.AssembleContext(ctx, manifests.ContextRequest{
		Scope:    "thread",
		ThreadID: &threadID,
		Query:    strings.TrimSpace(candidate.Title + " " + candidate.Goal),
	})
	if err != nil {
		return ""
	}
	return result.AssembledText
}

func (s *Service) blockConfiguration(ctx context.Context, sessionID, sessionKind, scopeKind string, scopeRef *string, message string) error {
	evidence := map[string]any{
		"blocked_reason": message,
		"session_kind":   sessionKind,
		"scope_kind":     scopeKind,
	}
	if err := s.research.UpdateStrategicCouncilSession(ctx, research.UpdateStrategicCouncilSessionParams{
		ID:                     sessionID,
		Status:                 "blocked_configuration",
		Summary:                message,
		EvidenceJSON:           mustJSON(evidence),
		CurrentRound:           0,
		FinalRecommendation:    "blocked_configuration",
		ResolvedBy:             "system",
		AutoAppliedActionsJSON: mustJSON(map[string]any{}),
		HumanGateActionsJSON:   mustJSON(map[string]any{}),
		Finished:               true,
	}); err != nil {
		return err
	}
	return s.insertDiscoveryEntry(ctx, scopeRef, nil, "warning", "Strategic council blocked by configuration", message, evidence)
}

func (s *Service) recordRetryState(ctx context.Context, sessionID, sessionKind, scopeKind string, scopeRef *string, cause error) error {
	evidence := map[string]any{
		"session_kind":   sessionKind,
		"scope_kind":     scopeKind,
		"scope_ref":      deref(scopeRef),
		"retry_required": true,
		"retry_error":    cause.Error(),
	}
	if provider, ok := cause.(interface{ RetryEvidence() map[string]any }); ok {
		for key, value := range provider.RetryEvidence() {
			evidence[key] = value
		}
	}

	return s.research.UpdateStrategicCouncilSession(ctx, research.UpdateStrategicCouncilSessionParams{
		ID:                     sessionID,
		Status:                 "under_review",
		Summary:                retrySummary(cause),
		EvidenceJSON:           mustJSON(evidence),
		CurrentRound:           retryRound(cause),
		FinalRecommendation:    "",
		ResolvedBy:             "",
		AutoAppliedActionsJSON: mustJSON(map[string]any{}),
		HumanGateActionsJSON:   mustJSON(map[string]any{}),
		Finished:               false,
	})
}

func retrySummary(cause error) string {
	if provider, ok := cause.(interface{ RetrySummary() string }); ok {
		if summary := strings.TrimSpace(provider.RetrySummary()); summary != "" {
			return summary
		}
	}
	return "Strategic council retry required."
}

func retryRound(cause error) int {
	if provider, ok := cause.(interface{ RetryRound() int }); ok {
		if round := provider.RetryRound(); round > 0 {
			return round
		}
	}
	return 1
}

func (s *Service) insertDiscoveryEntry(ctx context.Context, threadID, proposalID *string, entryType, title, body string, payload map[string]any) error {
	if s.research == nil {
		return nil
	}
	return s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:       threadID,
		ProposalID:     proposalID,
		SourceWorkflow: "council",
		EntryType:      entryType,
		Title:          title,
		Body:           body,
		PayloadJSON:    mustJSON(payload),
	})
}

func (s *Service) shouldRunPortfolio(req RunRequest) bool {
	switch strings.TrimSpace(req.SessionKind) {
	case "", "portfolio_review":
		return true
	default:
		return false
	}
}

func (s *Service) shouldRunThreads(req RunRequest) bool {
	switch strings.TrimSpace(req.SessionKind) {
	case "", "thread_review":
		return true
	default:
		return false
	}
}

func (s *Service) providerPolicyError() string {
	if strings.TrimSpace(s.configurationError) != "" {
		return s.configurationError
	}
	if s.requiredDistinctNonMockProviders <= 0 {
		return ""
	}
	distinct := map[string]struct{}{}
	for _, member := range s.members {
		if member.Analyzer == nil {
			continue
		}
		name := strings.TrimSpace(member.Analyzer.Name())
		if name == "" || name == "mock" {
			continue
		}
		distinct[name] = struct{}{}
	}
	if len(distinct) < s.requiredDistinctNonMockProviders {
		return fmt.Sprintf("strategic council requires %d distinct non-mock providers, found %d", s.requiredDistinctNonMockProviders, len(distinct))
	}
	return ""
}

func strategicPromptVersionParams() research.EnsurePromptVersionParams {
	outputSchemaJSON, _ := json.Marshal(map[string]any{
		"type": "strategic_council_vote",
		"fields": []string{
			"recommendation",
			"confidence",
			"hard_veto",
			"summary",
			"axis_scores",
			"cross_axis_tensions",
			"proposed_actions",
			"reasoning",
		},
	})
	return research.EnsurePromptVersionParams{
		Name:             "strategic-council-analysis",
		Role:             "strategic_council",
		Version:          "v1",
		Template:         strategicSystemPromptSnapshot(),
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func strategicSystemPromptSnapshot() string {
	return "Evaluate thread and portfolio-level strategy through assigned seats, produce five-axis scores, and separate auto-applicable allocation controls from human-gated lifecycle actions."
}

func weightedVoteScore(vote memberVote, primaryAxisWeight float64) float64 {
	if primaryAxisWeight <= 0 {
		primaryAxisWeight = 2
	}
	total := 0.0
	count := 0.0
	for axis, value := range vote.AxisScores {
		weight := 1.0
		if axis == vote.PrimaryAxis {
			weight = primaryAxisWeight
		}
		total += value * weight
		count += weight
	}
	if count == 0 {
		return 0
	}
	return total / count
}

func aggregateAutoActions(votes []memberVote, avgScore float64) providers.StrategicActions {
	if len(votes) == 0 {
		return providers.StrategicActions{}
	}
	queuePriority := 0
	targetBudget := int64(0)
	maxParallel := 0
	dispatchCounts := map[string]int{}
	tierCounts := map[string]int{}
	lifecycleCounts := map[string]int{}
	for _, vote := range votes {
		queuePriority += vote.ProposedActions.QueuePriority
		targetBudget += vote.ProposedActions.TargetBudgetCents
		maxParallel += vote.ProposedActions.MaxParallelExperiments
		dispatchCounts[defaultString(vote.ProposedActions.DispatchPolicy, "eligible")]++
		tierCounts[defaultString(vote.ProposedActions.PortfolioTier, "core")]++
		lifecycleCounts[strings.TrimSpace(vote.ProposedActions.LifecycleAction)]++
	}
	queuePriority = int(math.Round(float64(queuePriority) / float64(len(votes))))
	targetBudget = int64(math.Round(float64(targetBudget) / float64(len(votes))))
	maxParallel = int(math.Round(float64(maxParallel) / float64(len(votes))))
	if queuePriority == 0 {
		queuePriority = int(math.Round(avgScore))
	}
	if maxParallel <= 0 {
		maxParallel = 1
	}
	tier := dominantKey(tierCounts)
	if tier == "" {
		switch {
		case avgScore >= 80:
			tier = "moonshot"
		case avgScore <= 55:
			tier = "micro"
		default:
			tier = "core"
		}
	}
	return providers.StrategicActions{
		PortfolioTier:          tier,
		QueuePriority:          clampInt(queuePriority, 0, 100),
		DispatchPolicy:         dominantDispatch(dispatchCounts),
		TargetBudgetCents:      maxInt64(targetBudget, 0),
		MaxParallelExperiments: clampInt(maxParallel, 1, 10),
		LifecycleAction:        dominantNonEmpty(lifecycleCounts),
	}
}

func aggregateRecommendation(votes []memberVote, avgScore float64, dispatchPolicy, lifecycleAction string) string {
	if lifecycleAction != "" {
		return lifecycleAction
	}
	if dispatchPolicy == "hold" {
		return "hold"
	}
	counts := map[string]int{}
	for _, vote := range votes {
		counts[vote.Recommendation]++
	}
	if counts["hold"] >= 2 {
		return "hold"
	}
	if counts["deprioritize"] >= 2 {
		return "deprioritize"
	}
	if counts["accelerate"] >= 2 {
		return "accelerate"
	}
	switch {
	case avgScore >= 78:
		return "accelerate"
	case avgScore >= 60:
		return "maintain"
	default:
		return "deprioritize"
	}
}

func axisVariances(votes []memberVote) map[string]float64 {
	axes := []string{"novelty", "pragmatism", "bridge_potential", "skepticism", "strategy"}
	out := make(map[string]float64, len(axes))
	for _, axis := range axes {
		minValue := 101.0
		maxValue := -1.0
		for _, vote := range votes {
			value := vote.AxisScores[axis]
			if value < minValue {
				minValue = value
			}
			if value > maxValue {
				maxValue = value
			}
		}
		if maxValue >= 0 {
			out[axis] = round2(maxValue - minValue)
		}
	}
	return out
}

func materiallyConflictingActions(votes []memberVote) bool {
	dispatches := map[string]struct{}{}
	lifecycles := map[string]struct{}{}
	for _, vote := range votes {
		dispatches[defaultString(vote.ProposedActions.DispatchPolicy, "eligible")] = struct{}{}
		if lifecycle := strings.TrimSpace(vote.ProposedActions.LifecycleAction); lifecycle != "" {
			lifecycles[lifecycle] = struct{}{}
		}
	}
	return len(dispatches) > 1 || len(lifecycles) > 1
}

func hasHardVeto(votes []memberVote) bool {
	for _, vote := range votes {
		if vote.HardVeto {
			return true
		}
	}
	return false
}

func dominantLifecycleAction(votes []memberVote) string {
	counts := map[string]int{}
	for _, vote := range votes {
		if lifecycle := strings.TrimSpace(vote.ProposedActions.LifecycleAction); lifecycle != "" {
			counts[lifecycle]++
		}
	}
	return dominantNonEmpty(counts)
}

func dominantDispatch(counts map[string]int) string {
	if counts["hold"] > counts["eligible"] {
		return "hold"
	}
	return "eligible"
}

func dominantNonEmpty(counts map[string]int) string {
	bestKey := ""
	bestCount := 0
	for key, count := range counts {
		if strings.TrimSpace(key) == "" {
			continue
		}
		if count > bestCount {
			bestKey = key
			bestCount = count
		}
	}
	return bestKey
}

func dominantKey(counts map[string]int) string {
	bestKey := ""
	bestCount := 0
	for key, count := range counts {
		if count > bestCount {
			bestKey = key
			bestCount = count
		}
	}
	return bestKey
}

func seatProviders(votes []memberVote) map[string]string {
	out := make(map[string]string, len(votes))
	for _, vote := range votes {
		out[vote.SeatRole] = vote.ModelProvider
	}
	return out
}

func toStrategicVoteContexts(votes []memberVote) []providers.StrategicVoteContext {
	out := make([]providers.StrategicVoteContext, 0, len(votes))
	for _, vote := range votes {
		out = append(out, providers.StrategicVoteContext{
			SeatRole:        vote.SeatRole,
			ModelProvider:   vote.ModelProvider,
			ModelName:       vote.ModelName,
			PrimaryAxis:     vote.PrimaryAxis,
			Recommendation:  vote.Recommendation,
			Confidence:      vote.Confidence,
			HardVeto:        vote.HardVeto,
			Summary:         vote.Summary,
			AxisScores:      cloneFloatMap(vote.AxisScores),
			ProposedActions: vote.ProposedActions,
			Round:           vote.Round,
		})
	}
	return out
}

func summarizeStrategicVotes(votes []memberVote) string {
	parts := make([]string, 0, len(votes))
	for _, vote := range votes {
		if summary := strings.TrimSpace(vote.Summary); summary != "" {
			parts = append(parts, fmt.Sprintf("%s=%s", vote.SeatRole, summary))
		}
	}
	return strings.Join(parts, " | ")
}

func buildRecentSignals(candidate *research.StrategicThreadCandidate, threads []research.StrategicThreadCandidate) map[string]any {
	if candidate == nil {
		return map[string]any{
			"thread_count": len(threads),
		}
	}
	return map[string]any{
		"proposal_count":          candidate.ProposalCount,
		"approved_proposal_count": candidate.ApprovedProposalCount,
		"active_experiment_count": candidate.ActiveExperimentCount,
		"succeeded_run_count":     candidate.SucceededRunCount,
		"failed_run_count":        candidate.FailedRunCount,
		"latest_report_summary":   candidate.LatestReportSummary,
	}
}

func strategicSessionStatus(humanGate bool) string {
	if humanGate {
		return "human_gate_required"
	}
	return "resolved"
}

func strategicResolvedBy(humanGate bool) string {
	if humanGate {
		return "system"
	}
	return "council"
}

func roundCount(roundTwo bool) int {
	if roundTwo {
		return 2
	}
	return 1
}

func cloneFloatMap(input map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func mustJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return data
}

func decodeMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func boolValue(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	default:
		return false
	}
}

func intValue(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(math.Round(typed))
	case float32:
		return int(math.Round(float64(typed)))
	case int:
		return typed
	case int64:
		return int(typed)
	default:
		return 0
	}
}

func int64Value(value any) int64 {
	switch typed := value.(type) {
	case float64:
		return int64(math.Round(typed))
	case float32:
		return int64(math.Round(float64(typed)))
	case int:
		return int64(typed)
	case int64:
		return typed
	default:
		return 0
	}
}

func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func defaultString(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	default:
		return ""
	}
}

func cloneMap(input map[string]any) map[string]any {
	if input == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}
