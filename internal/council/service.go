package council

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	confidencepkg "github.com/Hrishnugg/AutoLab/internal/confidence"
	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

type RunRequest struct {
	Limit int `json:"limit"`
}

type RunResult struct {
	Processed                 int      `json:"processed"`
	Resolved                  int      `json:"resolved"`
	Approved                  int      `json:"approved"`
	ReviseCount               int      `json:"revise_count"`
	Rejected                  int      `json:"rejected"`
	VotesCreated              int      `json:"votes_created"`
	HumanGateCount            int      `json:"human_gate_count"`
	BlockedConfigurationCount int      `json:"blocked_configuration_count"`
	RoundTwoCount             int      `json:"round_two_count"`
	ProposalIDs               []string `json:"proposal_ids"`
	EscalationIDs             []string `json:"escalation_ids"`
}

type Member struct {
	Role        string
	PrimaryAxis string
	Analyzer    providers.AnalysisProvider
}

type researchStore interface {
	llmtrace.Store
	ListCouncilCandidates(context.Context, int) ([]research.CouncilCandidate, error)
	UpdateCouncilEscalationStatus(context.Context, research.UpdateCouncilEscalationStatusParams) error
	UpsertCouncilVote(context.Context, research.UpsertCouncilVoteParams) error
	UpdateProposalStatus(context.Context, string, string, *string) error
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
	scheduler                        architect.Scheduler
}

type candidateOutcome struct {
	VotesCreated   int
	RoundTwo       bool
	HumanGate      bool
	Resolved       bool
	Recommendation string
}

type councilVoteBuild struct {
	vote MemberVote
	call *providers.AnalysisCall
}

type councilVoteBuildResult struct {
	index    int
	role     string
	provider string
	build    councilVoteBuild
	err      error
}

type councilRoundSeatSuccess struct {
	Role     string `json:"role"`
	Provider string `json:"provider"`
}

type councilRoundSeatFailure struct {
	Role     string `json:"role"`
	Provider string `json:"provider"`
	Error    string `json:"error"`
}

type councilRoundError struct {
	proposalID string
	round      int
	successes  []councilRoundSeatSuccess
	failures   []councilRoundSeatFailure
}

func (e *councilRoundError) Error() string {
	if e == nil {
		return ""
	}
	parts := make([]string, 0, len(e.failures))
	for _, failure := range e.failures {
		parts = append(parts, fmt.Sprintf("%s (%s): %s", failure.Role, failure.Provider, failure.Error))
	}
	return fmt.Sprintf("council round %d for proposal %s requires retry after seat failures: %s", e.round, e.proposalID, strings.Join(parts, "; "))
}

func (e *councilRoundError) RetryEvidence() map[string]any {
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

func (e *councilRoundError) RetrySummary() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("Council round %d requires retry after partial seat failures.", e.round)
}

func (e *councilRoundError) RetryRound() int {
	if e == nil {
		return 0
	}
	return e.round
}

func NewService(logger *slog.Logger, researchStore researchStore, members ...Member) *Service {
	configured := make([]Member, 0, len(members))
	for _, member := range members {
		if member.Analyzer == nil {
			continue
		}
		if strings.TrimSpace(member.Role) == "" {
			continue
		}
		if strings.TrimSpace(member.PrimaryAxis) == "" {
			member.PrimaryAxis = "governance"
		}
		configured = append(configured, member)
	}

	return &Service{
		logger:   logger,
		research: researchStore,
		members:  configured,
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

func (s *Service) WithArchitectScheduler(scheduler architect.Scheduler) *Service {
	s.scheduler = scheduler
	return s
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("council service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	candidates, err := s.research.ListCouncilCandidates(ctx, limit)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:     len(candidates),
		ProposalIDs:   make([]string, 0, len(candidates)),
		EscalationIDs: make([]string, 0, len(candidates)),
	}
	if len(candidates) == 0 {
		return result, nil
	}

	if policyErr := s.providerPolicyError(); policyErr != "" {
		for _, candidate := range candidates {
			result.ProposalIDs = append(result.ProposalIDs, candidate.ProposalID)
			result.EscalationIDs = append(result.EscalationIDs, candidate.EscalationID)
			if err := s.blockConfiguration(ctx, candidate, policyErr); err != nil && s.logger != nil {
				s.logger.Error("failed to block council escalation for configuration", "proposal_id", candidate.ProposalID, "escalation_id", candidate.EscalationID, "error", err)
			}
			result.BlockedConfigurationCount++
		}
		return result, nil
	}

	for _, candidate := range candidates {
		outcome, err := s.processCandidate(ctx, candidate)
		result.VotesCreated += outcome.VotesCreated
		if err != nil {
			if s.logger != nil {
				s.logger.Error("council candidate failed", "proposal_id", candidate.ProposalID, "escalation_id", candidate.EscalationID, "error", err)
			}
			if retryErr := s.markCandidateForRetry(ctx, candidate, err); retryErr != nil && s.logger != nil {
				s.logger.Error("failed to mark council candidate for retry", "proposal_id", candidate.ProposalID, "escalation_id", candidate.EscalationID, "error", retryErr)
			}
			continue
		}

		result.ProposalIDs = append(result.ProposalIDs, candidate.ProposalID)
		result.EscalationIDs = append(result.EscalationIDs, candidate.EscalationID)
		if outcome.RoundTwo {
			result.RoundTwoCount++
		}
		if outcome.HumanGate {
			result.HumanGateCount++
			continue
		}
		if outcome.Resolved {
			result.Resolved++
			switch outcome.Recommendation {
			case "approve":
				result.Approved++
			case "reject":
				result.Rejected++
			default:
				result.ReviseCount++
			}
		}
	}

	return result, nil
}

func (s *Service) processCandidate(ctx context.Context, candidate research.CouncilCandidate) (candidateOutcome, error) {
	roundOneNumber := 1
	if err := s.research.UpdateCouncilEscalationStatus(ctx, research.UpdateCouncilEscalationStatusParams{
		EscalationID: candidate.EscalationID,
		Status:       "under_review",
		CurrentRound: &roundOneNumber,
	}); err != nil {
		return candidateOutcome{}, fmt.Errorf("mark escalation under_review: %w", err)
	}

	roundOneVotes, err := s.collectVotes(ctx, candidate, 1, nil, nil)
	outcome := candidateOutcome{
		VotesCreated: len(roundOneVotes),
	}
	if err != nil {
		return outcome, err
	}

	triggerReasons := ShouldRunSecondRound(decodeStringList(candidate.EscalationReasonsJSON), EvaluateVotes(roundOneVotes))
	var deliberation Deliberation
	if len(triggerReasons) == 0 {
		deliberation = ResolveAfterRoundOne(candidate.ProposalTitle, candidate.EscalationSummary, candidate.EscalationReasonsJSON, roundOneVotes)
	} else {
		outcome.RoundTwo = true
		if err := s.insertRoundTwoDiscoveryEntry(ctx, candidate, triggerReasons, roundOneVotes); err != nil && s.logger != nil {
			s.logger.Warn("failed to insert round-two council discovery entry", "proposal_id", candidate.ProposalID, "escalation_id", candidate.EscalationID, "error", err)
		}

		roundTwoNumber := 2
		roundOneEval := EvaluateVotes(roundOneVotes)
		roundTwoStatusEvidence, err := json.Marshal(map[string]any{
			"round_count":                     1,
			"round_trigger_reasons":           triggerReasons,
			"round_one_recommendation_counts": roundOneEval.RecommendationCounts,
			"seat_providers":                  seatProviders(roundOneVotes),
		})
		if err != nil {
			return candidateOutcome{}, fmt.Errorf("marshal round-two status evidence: %w", err)
		}
		if err := s.research.UpdateCouncilEscalationStatus(ctx, research.UpdateCouncilEscalationStatusParams{
			EscalationID: candidate.EscalationID,
			Status:       "under_review",
			Summary:      fmt.Sprintf("Council advanced %q to round 2 due to: %s.", candidate.ProposalTitle, strings.Join(triggerReasons, ", ")),
			EvidenceJSON: roundTwoStatusEvidence,
			CurrentRound: &roundTwoNumber,
		}); err != nil {
			return candidateOutcome{}, fmt.Errorf("mark escalation round two: %w", err)
		}

		roundTwoVotes, err := s.collectVotes(ctx, candidate, 2, roundOneVotes, roundOneEval.RecommendationCounts)
		outcome.VotesCreated += len(roundTwoVotes)
		if err != nil {
			return outcome, err
		}
		deliberation = ResolveAfterRoundTwo(candidate.ProposalTitle, candidate.EscalationSummary, candidate.EscalationReasonsJSON, roundOneVotes, roundTwoVotes, triggerReasons)
	}

	if err := s.applyDeliberation(ctx, candidate, deliberation); err != nil {
		return candidateOutcome{}, err
	}

	outcome.Recommendation = deliberation.Recommendation
	outcome.HumanGate = deliberation.HumanGate
	outcome.Resolved = !deliberation.HumanGate
	return outcome, nil
}

func (s *Service) collectVotes(ctx context.Context, candidate research.CouncilCandidate, round int, priorVotes []MemberVote, priorCounts map[string]int) ([]MemberVote, error) {
	workingContext := ""
	if s.contexts != nil {
		if contextResult, err := s.contexts.AssembleContext(ctx, manifests.ContextRequest{
			Scope:      "proposal",
			ThreadID:   &candidate.ThreadID,
			ProposalID: &candidate.ProposalID,
			Query:      strings.TrimSpace(candidate.ProposalTitle + " " + candidate.SourceTitle),
		}); err == nil {
			workingContext = contextResult.AssembledText
		}
	}

	builds := s.collectVoteBuilds(ctx, candidate, round, priorVotes, priorCounts, workingContext)
	votes := make([]MemberVote, 0, len(s.members))
	successes := make([]councilRoundSeatSuccess, 0, len(builds))
	failures := make([]councilRoundSeatFailure, 0)
	for _, result := range builds {
		if result.err != nil {
			failures = append(failures, councilRoundSeatFailure{
				Role:     result.role,
				Provider: result.provider,
				Error:    result.err.Error(),
			})
			continue
		}

		llmRunID, err := llmtrace.Persist(ctx, s.research, councilPromptVersionParams(), result.build.call)
		if err != nil {
			failures = append(failures, councilRoundSeatFailure{
				Role:     result.role,
				Provider: result.provider,
				Error:    fmt.Sprintf("persist council llm trace: %v", err),
			})
			continue
		}

		vote := result.build.vote
		vote.LLMRunID = llmRunID
		if err := s.research.UpsertCouncilVote(ctx, vote.ToParams(candidate)); err != nil {
			failures = append(failures, councilRoundSeatFailure{
				Role:     result.role,
				Provider: result.provider,
				Error:    fmt.Sprintf("upsert council vote: %v", err),
			})
			continue
		}
		votes = append(votes, vote)
		successes = append(successes, councilRoundSeatSuccess{
			Role:     vote.CouncilRole,
			Provider: vote.ModelProvider,
		})
	}

	if len(failures) > 0 {
		return votes, &councilRoundError{
			proposalID: candidate.ProposalID,
			round:      round,
			successes:  successes,
			failures:   failures,
		}
	}

	return votes, nil
}

func (s *Service) applyDeliberation(ctx context.Context, candidate research.CouncilCandidate, deliberation Deliberation) error {
	evidenceJSON, err := json.Marshal(deliberation.Evidence)
	if err != nil {
		return fmt.Errorf("marshal council evidence: %w", err)
	}

	currentRound := deliberation.Evidence.RoundCount
	if deliberation.HumanGate {
		if err := s.research.UpdateCouncilEscalationStatus(ctx, research.UpdateCouncilEscalationStatusParams{
			EscalationID:        candidate.EscalationID,
			Status:              "human_gate_required",
			Summary:             deliberation.Summary,
			EvidenceJSON:        evidenceJSON,
			CurrentRound:        &currentRound,
			FinalRecommendation: deliberation.Recommendation,
		}); err != nil {
			return fmt.Errorf("update escalation to human gate required: %w", err)
		}
		if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, "human_gate_required", nil); err != nil {
			return fmt.Errorf("update proposal to human_gate_required: %w", err)
		}
		if err := s.insertHumanGateDiscoveryEntry(ctx, candidate, deliberation); err != nil && s.logger != nil {
			s.logger.Warn("failed to insert human-gate discovery entry", "proposal_id", candidate.ProposalID, "escalation_id", candidate.EscalationID, "error", err)
		}
		if s.refresher != nil {
			if err := s.refresher.ScheduleProposalAndThread(ctx, candidate.ProposalID, candidate.ThreadID, "council_human_gate_required"); err != nil {
				return fmt.Errorf("schedule manifest refresh from council human gate: %w", err)
			}
		}
		return nil
	}

	if err := s.research.UpdateCouncilEscalationStatus(ctx, research.UpdateCouncilEscalationStatusParams{
		EscalationID:        candidate.EscalationID,
		Status:              "resolved",
		Summary:             deliberation.Summary,
		EvidenceJSON:        evidenceJSON,
		CurrentRound:        &currentRound,
		FinalRecommendation: deliberation.Recommendation,
		ResolvedBy:          "council",
	}); err != nil {
		return fmt.Errorf("resolve council escalation: %w", err)
	}

	switch deliberation.Recommendation {
	case "approve":
		approvedBy := "council"
		if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, "approved", &approvedBy); err != nil {
			return fmt.Errorf("update proposal approved: %w", err)
		}
	case "reject":
		if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, "rejected", nil); err != nil {
			return fmt.Errorf("update proposal rejected: %w", err)
		}
	default:
		if err := s.research.UpdateProposalStatus(ctx, candidate.ProposalID, "revision_requested", nil); err != nil {
			return fmt.Errorf("update proposal revision_requested: %w", err)
		}
	}

	if err := s.insertResolutionDiscoveryEntry(ctx, candidate, deliberation); err != nil && s.logger != nil {
		s.logger.Warn("failed to insert council resolution discovery entry", "proposal_id", candidate.ProposalID, "escalation_id", candidate.EscalationID, "error", err)
	}
	if s.refresher != nil {
		if err := s.refresher.ScheduleProposalAndThread(ctx, candidate.ProposalID, candidate.ThreadID, "council_updated_proposal_state"); err != nil {
			return fmt.Errorf("schedule manifest refresh from council: %w", err)
		}
	}
	if deliberation.Recommendation == "revise" && s.scheduler != nil {
		if err := s.scheduler.ScheduleThreadPlan(ctx, candidate.ThreadID, "revision_requested"); err != nil {
			return fmt.Errorf("schedule architect thread plan from council revise decision: %w", err)
		}
	}
	return nil
}

func (s *Service) blockConfiguration(ctx context.Context, candidate research.CouncilCandidate, message string) error {
	evidenceJSON, err := json.Marshal(map[string]any{
		"configuration_error": message,
		"seat_providers":      s.configuredSeatProviders(),
	})
	if err != nil {
		return fmt.Errorf("marshal blocked configuration evidence: %w", err)
	}

	if err := s.research.UpdateCouncilEscalationStatus(ctx, research.UpdateCouncilEscalationStatusParams{
		EscalationID: candidate.EscalationID,
		Status:       "blocked_configuration",
		Summary:      message,
		EvidenceJSON: evidenceJSON,
	}); err != nil {
		return fmt.Errorf("update blocked configuration escalation: %w", err)
	}

	payload := map[string]any{
		"proposal_id":    candidate.ProposalID,
		"escalation_id":  candidate.EscalationID,
		"reason":         message,
		"seat_providers": s.configuredSeatProviders(),
	}
	return s.insertDiscoveryEntry(ctx, candidate, "warning", fmt.Sprintf("Council blocked for %s", candidate.ProposalTitle), message, payload)
}

func (s *Service) markCandidateForRetry(ctx context.Context, candidate research.CouncilCandidate, cause error) error {
	evidenceJSON, err := mergeCouncilRetryEvidence(candidate.EscalationEvidenceJSON, cause)
	if err != nil {
		return fmt.Errorf("marshal retry evidence: %w", err)
	}
	currentRound := retryRound(cause)
	if err := s.research.UpdateCouncilEscalationStatus(ctx, research.UpdateCouncilEscalationStatusParams{
		EscalationID: candidate.EscalationID,
		Status:       "pending",
		Summary:      retrySummary(cause),
		EvidenceJSON: evidenceJSON,
		CurrentRound: currentRound,
	}); err != nil {
		return fmt.Errorf("update escalation for retry: %w", err)
	}
	return s.insertDiscoveryEntry(ctx, candidate, "warning", fmt.Sprintf("Council retry required for %s", candidate.ProposalTitle), cause.Error(), map[string]any{
		"proposal_id":   candidate.ProposalID,
		"escalation_id": candidate.EscalationID,
		"error":         cause.Error(),
	})
}

func mergeCouncilRetryEvidence(existing json.RawMessage, cause error) (json.RawMessage, error) {
	merged := map[string]any{}
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &merged); err != nil {
			merged = map[string]any{}
		}
	}

	retryCount := 0
	switch value := merged["retry_count"].(type) {
	case float64:
		retryCount = int(value)
	case int:
		retryCount = value
	}

	merged["retry_count"] = retryCount + 1
	merged["last_retry_error"] = cause.Error()
	if provider, ok := cause.(interface{ RetryEvidence() map[string]any }); ok {
		for key, value := range provider.RetryEvidence() {
			merged[key] = value
		}
	}

	return json.Marshal(merged)
}

func retrySummary(cause error) string {
	if provider, ok := cause.(interface{ RetrySummary() string }); ok {
		if summary := strings.TrimSpace(provider.RetrySummary()); summary != "" {
			return summary
		}
	}
	return "Council retry required."
}

func retryRound(cause error) *int {
	if provider, ok := cause.(interface{ RetryRound() int }); ok {
		if round := provider.RetryRound(); round > 0 {
			return &round
		}
	}
	return nil
}

func (s *Service) insertRoundTwoDiscoveryEntry(ctx context.Context, candidate research.CouncilCandidate, triggerReasons []string, roundOneVotes []MemberVote) error {
	eval := EvaluateVotes(roundOneVotes)
	return s.insertDiscoveryEntry(ctx, candidate, "insight", fmt.Sprintf("Council round two triggered for %s", candidate.ProposalTitle), fmt.Sprintf("Council advanced %q to round 2.", candidate.ProposalTitle), map[string]any{
		"proposal_id":                     candidate.ProposalID,
		"escalation_id":                   candidate.EscalationID,
		"round_trigger_reasons":           triggerReasons,
		"round_one_recommendation_counts": eval.RecommendationCounts,
		"round_one_average_confidence":    eval.AverageConfidence,
		"seat_providers":                  seatProviders(roundOneVotes),
	})
}

func (s *Service) insertHumanGateDiscoveryEntry(ctx context.Context, candidate research.CouncilCandidate, deliberation Deliberation) error {
	return s.insertDiscoveryEntry(ctx, candidate, "warning", fmt.Sprintf("Council requires human gate for %s", candidate.ProposalTitle), deliberation.Summary, map[string]any{
		"proposal_id":          candidate.ProposalID,
		"escalation_id":        candidate.EscalationID,
		"recommendation":       deliberation.Recommendation,
		"deliberation_summary": deliberation.Summary,
		"evidence":             deliberation.Evidence,
	})
}

func (s *Service) insertResolutionDiscoveryEntry(ctx context.Context, candidate research.CouncilCandidate, deliberation Deliberation) error {
	entryType := "result"
	switch deliberation.Recommendation {
	case "reject":
		entryType = "warning"
	case "revise":
		entryType = "insight"
	}
	return s.insertDiscoveryEntry(ctx, candidate, entryType, fmt.Sprintf("Council %s for %s", deliberation.Recommendation, candidate.ProposalTitle), deliberation.Summary, map[string]any{
		"proposal_id":          candidate.ProposalID,
		"escalation_id":        candidate.EscalationID,
		"recommendation":       deliberation.Recommendation,
		"deliberation_summary": deliberation.Summary,
		"evidence":             deliberation.Evidence,
	})
}

func (s *Service) insertDiscoveryEntry(ctx context.Context, candidate research.CouncilCandidate, entryType, title, body string, payload map[string]any) error {
	if s.research == nil {
		return nil
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal council discovery payload: %w", err)
	}

	threadID := candidate.ThreadID
	proposalID := candidate.ProposalID
	return s.research.InsertDiscoveryEntry(ctx, research.InsertDiscoveryEntryParams{
		ThreadID:       &threadID,
		ProposalID:     &proposalID,
		SourceWorkflow: "council",
		EntryType:      entryType,
		Title:          title,
		Body:           body,
		PayloadJSON:    payloadJSON,
	})
}

func (s *Service) collectVoteBuilds(ctx context.Context, candidate research.CouncilCandidate, round int, priorVotes []MemberVote, priorCounts map[string]int, workingContext string) []councilVoteBuildResult {
	results := make([]councilVoteBuildResult, len(s.members))
	var wg sync.WaitGroup
	for index, member := range s.members {
		wg.Add(1)
		go func(index int, member Member) {
			defer wg.Done()
			build, err := s.reviewVote(ctx, candidate, member, round, priorVotes, priorCounts, workingContext)
			provider := ""
			if member.Analyzer != nil {
				provider = member.Analyzer.Name()
			}
			results[index] = councilVoteBuildResult{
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

func (s *Service) reviewVote(ctx context.Context, candidate research.CouncilCandidate, member Member, round int, priorVotes []MemberVote, priorCounts map[string]int, workingContext string) (councilVoteBuild, error) {
	if member.Analyzer == nil {
		return councilVoteBuild{}, fmt.Errorf("member %s analyzer not configured", member.Role)
	}

	review, err := member.Analyzer.ReviewProposal(ctx, providers.ProposalReviewRequest{
		ProposalID:                       candidate.ProposalID,
		ThreadID:                         candidate.ThreadID,
		SourceResearchItemID:             candidate.SourceResearchItemID,
		ProposalTitle:                    candidate.ProposalTitle,
		ProposalSummary:                  candidate.ProposalSummary,
		Hypothesis:                       candidate.Hypothesis,
		Status:                           candidate.Status,
		SourceTitle:                      candidate.SourceTitle,
		CanonicalURL:                     candidate.CanonicalURL,
		Domain:                           candidate.Domain,
		ScoutKey:                         candidate.ScoutKey,
		TasteScore:                       candidate.TasteScore,
		TasteConfidence:                  candidate.TasteConfidence,
		HasPDFArtifact:                   candidate.HasPDFArtifact,
		HasFullText:                      candidate.HasFullText,
		FullTextSnippet:                  candidate.FullTextSnippet,
		PDF:                              reviewDocument(candidate.PDFStorageURI, "source_pdf", "application/pdf", "Seed paper PDF"),
		ReviewerRole:                     member.Role,
		PrimaryAxis:                      member.PrimaryAxis,
		DeliberationStage:                fmt.Sprintf("council_round_%d", round),
		EscalationSummary:                candidate.EscalationSummary,
		EscalationReasons:                decodeStringList(candidate.EscalationReasonsJSON),
		PriorReviewSummary:               summarizePriorReviews(candidate.PriorReviewsJSON),
		WorkingContext:                   workingContext,
		CouncilRound:                     round,
		PriorCouncilVotes:                toCouncilVoteContexts(priorVotes),
		PriorCouncilRecommendationCounts: cloneRecommendationCounts(priorCounts),
	})
	if err != nil {
		return councilVoteBuild{}, err
	}

	reasoningJSON, err := json.Marshal(map[string]any{
		"summary":            review.Summary,
		"checks":             review.Checks,
		"reasoning":          review.Reasoning,
		"disagreement_flags": review.DisagreementFlags,
	})
	if err != nil {
		return councilVoteBuild{}, fmt.Errorf("marshal council reasoning: %w", err)
	}

	scores := map[string]any{}
	for key, value := range review.Scores {
		scores[key] = value
	}
	scores["axis_score"] = review.AxisScore
	scoresJSON, err := json.Marshal(scores)
	if err != nil {
		return councilVoteBuild{}, fmt.Errorf("marshal council scores: %w", err)
	}

	modelProvider := member.Analyzer.Name()
	modelName := modelProvider + "-council"
	if review.Call != nil {
		if value := strings.TrimSpace(review.Call.ModelProvider); value != "" {
			modelProvider = value
		}
		if value := strings.TrimSpace(review.Call.ModelName); value != "" {
			modelName = value
		}
	}

	confidence := review.AxisScore
	if value, ok := numericValue(review.Scores["confidence"]); ok {
		confidence = value
	}
	if confidence <= 0 {
		confidence = candidate.TasteConfidence
	}
	// Normalize at the emit boundary: LLMs return 0..1 or 0..100 depending
	// on model/prompt; the council/proposal UIs assume 0..1.
	confidence = confidencepkg.Normalize(confidence)

	return councilVoteBuild{
		vote: MemberVote{
			CouncilRole:    member.Role,
			ModelProvider:  modelProvider,
			ModelName:      modelName,
			Recommendation: review.Recommendation,
			Confidence:     confidence,
			Summary:        review.Summary,
			ReasoningJSON:  reasoningJSON,
			ScoresJSON:     scoresJSON,
			Round:          round,
		},
		call: review.Call,
	}, nil
}

func (s *Service) providerPolicyError() string {
	if message := strings.TrimSpace(s.configurationError); message != "" {
		return message
	}
	if s.research == nil {
		return "council service not configured"
	}
	if len(s.members) == 0 {
		return "council requires configured members"
	}
	if s.requiredDistinctNonMockProviders <= 0 {
		return ""
	}
	families := map[string]struct{}{}
	for _, member := range s.members {
		family := providerFamily(member.Analyzer.Name())
		if family == "" || family == "mock" {
			continue
		}
		families[family] = struct{}{}
	}
	if len(families) >= s.requiredDistinctNonMockProviders {
		return ""
	}

	names := make([]string, 0, len(families))
	for family := range families {
		names = append(names, family)
	}
	sort.Strings(names)
	configured := "none"
	if len(names) > 0 {
		configured = strings.Join(names, ", ")
	}
	return fmt.Sprintf("council requires %d distinct non-mock providers; configured: %s", s.requiredDistinctNonMockProviders, configured)
}

func (s *Service) configuredSeatProviders() map[string]string {
	out := make(map[string]string, len(s.members))
	for _, member := range s.members {
		if member.Analyzer == nil {
			continue
		}
		out[member.Role] = providerFamily(member.Analyzer.Name())
	}
	return out
}

func providerFamily(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	switch {
	case name == "":
		return ""
	case strings.HasPrefix(name, "openai"):
		return "openai"
	case strings.HasPrefix(name, "anthropic"), strings.HasPrefix(name, "claude"):
		return "anthropic"
	case strings.HasPrefix(name, "gemini"), strings.HasPrefix(name, "google"):
		return "gemini"
	case strings.HasPrefix(name, "mock"):
		return "mock"
	default:
		if index := strings.IndexByte(name, '-'); index > 0 {
			return name[:index]
		}
		return name
	}
}

func toCouncilVoteContexts(votes []MemberVote) []providers.CouncilVoteContext {
	if len(votes) == 0 {
		return nil
	}
	out := make([]providers.CouncilVoteContext, 0, len(votes))
	for _, vote := range votes {
		out = append(out, providers.CouncilVoteContext{
			CouncilRole:    vote.CouncilRole,
			ModelProvider:  vote.ModelProvider,
			ModelName:      vote.ModelName,
			Recommendation: normalizedRecommendation(vote.Recommendation),
			Confidence:     vote.Confidence,
			Summary:        vote.Summary,
			Round:          vote.Round,
		})
	}
	return out
}

func councilPromptVersionParams() research.EnsurePromptVersionParams {
	outputSchemaJSON, _ := json.Marshal(map[string]any{
		"type": "council_vote",
		"fields": []string{
			"recommendation",
			"axis_score",
			"summary",
			"checks",
			"disagreement_flags",
			"scores",
			"reasoning",
		},
	})

	return research.EnsurePromptVersionParams{
		Name:             "council-deliberation-analysis",
		Role:             "council",
		Version:          "v2",
		Template:         "Deliberate on an escalated proposal across one or two council rounds and return a structured council vote.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func summarizePriorReviews(raw json.RawMessage) string {
	var payload []map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil || len(payload) == 0 {
		return ""
	}

	lines := make([]string, 0, len(payload))
	for _, item := range payload {
		role, _ := item["reviewer_role"].(string)
		recommendation, _ := item["recommendation"].(string)
		axis, _ := item["primary_axis"].(string)
		line := strings.TrimSpace(strings.Join([]string{role, axis, recommendation}, " "))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "; ")
}

func decodeStringList(raw json.RawMessage) []string {
	var out []string
	_ = json.Unmarshal(raw, &out)
	return out
}

func numericValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	default:
		return 0, false
	}
}

func reviewDocument(uri, kind, contentType, label string) *providers.DocumentAttachment {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return nil
	}

	return &providers.DocumentAttachment{
		Kind:        kind,
		URI:         uri,
		ContentType: contentType,
		Label:       label,
	}
}
