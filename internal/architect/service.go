package architect

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/llmtrace"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

const (
	RunModeSeed       = "seed"
	RunModeThreadPlan = "thread_plan"

	workflowKindThreadPlan = "architect_thread_plan"
)

type RunRequest struct {
	Limit       int    `json:"limit"`
	Mode        string `json:"mode,omitempty"`
	ThreadID    string `json:"thread_id,omitempty"`
	TriggerKind string `json:"trigger_kind,omitempty"`
}

type RunResult struct {
	Processed         int      `json:"processed"`
	Proposed          int      `json:"proposed"`
	CreatedThreads    int      `json:"created_threads"`
	ReusedThreads     int      `json:"reused_threads"`
	ExistingProposals int      `json:"existing_proposals"`
	PlannedThreads    int      `json:"planned_threads"`
	ProgramPlanIDs    []string `json:"program_plan_ids"`
	BacklogItemIDs    []string `json:"backlog_item_ids"`
	SkippedUnchanged  int      `json:"skipped_unchanged"`
	ThreadIDs         []string `json:"thread_ids"`
	ProposalIDs       []string `json:"proposal_ids"`
	Failed            int      `json:"failed,omitempty"`
	Errors            []string `json:"errors,omitempty"`
}

type Service struct {
	logger         *slog.Logger
	research       *research.Store
	analyzer       providers.AnalysisProvider
	ownerRef       string
	createdBy      string
	goalPrefix     string
	maxTitleLength int
	refresher      manifests.RefreshScheduler
	strategic      strategic.Scheduler
	scheduler      Scheduler
	contexts       manifests.ContextBuilder
}

func NewService(logger *slog.Logger, researchStore *research.Store, analyzers ...providers.AnalysisProvider) *Service {
	var analyzer providers.AnalysisProvider
	if len(analyzers) > 0 {
		analyzer = analyzers[0]
	}

	return &Service{
		logger:         logger,
		research:       researchStore,
		analyzer:       analyzer,
		ownerRef:       "architect-v1",
		createdBy:      "architect",
		goalPrefix:     "Validate, reproduce, and extend the core claims of",
		maxTitleLength: 96,
	}
}

func (s *Service) WithManifestRefresher(refresher manifests.RefreshScheduler) *Service {
	s.refresher = refresher
	return s
}

func (s *Service) WithScheduler(scheduler Scheduler) *Service {
	s.scheduler = scheduler
	return s
}

func (s *Service) WithStrategicScheduler(scheduler strategic.Scheduler) *Service {
	s.strategic = scheduler
	return s
}

func (s *Service) WithContextBuilder(builder manifests.ContextBuilder) *Service {
	s.contexts = builder
	return s
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("architect service not configured")
	}

	switch normalizeRunMode(req.Mode) {
	case RunModeThreadPlan:
		return s.runThreadPlanMode(ctx, req)
	default:
		return s.runSeedMode(ctx, req)
	}
}

func (s *Service) runSeedMode(ctx context.Context, req RunRequest) (RunResult, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	candidates, err := s.research.ListArchitectCandidates(ctx, limit)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:      len(candidates),
		ProgramPlanIDs: make([]string, 0),
		BacklogItemIDs: make([]string, 0),
		ThreadIDs:      make([]string, 0, len(candidates)),
		ProposalIDs:    make([]string, 0, len(candidates)),
	}

	// One bad candidate (LLM draft failure, persistence error) is recorded and
	// skipped instead of aborting the whole batch.
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := s.seedCandidate(ctx, candidate, &result); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("candidate %s: %v", candidate.ResearchItemID, err))
			if s.logger != nil {
				s.logger.Error("architect seed candidate failed", "research_item_id", candidate.ResearchItemID, "error", err)
			}
		}
	}

	return result, nil
}

func (s *Service) seedCandidate(ctx context.Context, candidate research.ArchitectCandidate, result *RunResult) error {
	var threadParams research.EnsureThreadForResearchItemParams
	var proposalParams research.CreateProposalParams
	var draft *providers.ProposalDraft

	if s.analyzer != nil {
		draftValue, err := s.buildDraft(ctx, candidate)
		if err != nil {
			return err
		}
		draft = &draftValue
		threadParams, err = s.buildThreadFromDraft(candidate, draftValue)
		if err != nil {
			return err
		}
		proposalParams, err = s.buildProposalFromDraft(candidate, draftValue, "")
		if err != nil {
			return err
		}
	} else {
		var err error
		threadParams, err = s.buildThread(candidate)
		if err != nil {
			return err
		}

		proposalParams, err = s.buildProposal(candidate, "")
		if err != nil {
			return err
		}
	}

	thread, createdThread, err := s.research.EnsureThreadForResearchItem(ctx, threadParams)
	if err != nil {
		return fmt.Errorf("ensure thread for research item %s: %w", candidate.ResearchItemID, err)
	}
	if createdThread {
		result.CreatedThreads++
	} else {
		result.ReusedThreads++
	}
	result.ThreadIDs = append(result.ThreadIDs, thread.ID)

	proposalParams.ThreadID = thread.ID

	proposal, createdProposal, err := s.research.CreateProposal(ctx, proposalParams)
	if err != nil {
		return fmt.Errorf("create proposal for research item %s: %w", candidate.ResearchItemID, err)
	}
	if createdProposal {
		var criteriaSpecs []providers.CriterionSpec
		var criteriaHuman []string
		if draft != nil {
			criteriaHuman = draft.SuccessCriteria
			criteriaSpecs = draft.SuccessCriteriaSpec
		}
		if err := s.persistProposalSuccessCriteria(ctx, proposal.ID, criteriaHuman, criteriaSpecs, proposalParams.EvaluationPlanJSON); err != nil {
			return fmt.Errorf("persist success criteria for proposal %s: %w", proposal.ID, err)
		}
		result.Proposed++
		result.ProposalIDs = append(result.ProposalIDs, proposal.ID)
	} else {
		result.ExistingProposals++
	}

	if s.refresher != nil {
		if err := s.refresher.ScheduleProposalAndThread(ctx, proposal.ID, thread.ID, "architect_created_or_updated_proposal"); err != nil {
			return fmt.Errorf("schedule manifest refresh from architect: %w", err)
		}
	}
	if createdThread && s.strategic != nil {
		if err := s.strategic.ScheduleThreadReview(ctx, thread.ID, "thread_created"); err != nil {
			return fmt.Errorf("schedule strategic thread review from architect: %w", err)
		}
	}
	if createdThread && s.scheduler != nil {
		if err := s.scheduler.ScheduleThreadPlan(ctx, thread.ID, "thread_created"); err != nil {
			return fmt.Errorf("schedule thread plan from architect seed path: %w", err)
		}
	}

	return nil
}

func (s *Service) buildDraft(ctx context.Context, candidate research.ArchitectCandidate) (providers.ProposalDraft, error) {
	draft, err := s.analyzer.DraftProposal(ctx, providers.ProposalDraftRequest{
		ResearchItemID:  candidate.ResearchItemID,
		Source:          candidate.Source,
		Title:           candidate.Title,
		Summary:         candidate.Summary,
		CanonicalURL:    candidate.CanonicalURL,
		Domain:          candidate.Domain,
		Tags:            candidate.Tags,
		ScoutKey:        candidate.ScoutKey,
		ScoutLabel:      scoutLabelForKey(candidate.ScoutKey),
		TasteVersion:    candidate.TasteVersion,
		TasteScore:      candidate.TasteScore,
		TasteConfidence: candidate.TasteConfidence,
		HasPDFArtifact:  candidate.HasPDFArtifact,
		HasFullText:     candidate.HasFullText,
		FullTextSnippet: candidate.FullTextSnippet,
		PDF:             analysisDocument(candidate.PDFStorageURI, "source_pdf", "application/pdf", "Seed paper PDF"),
	})
	if err != nil {
		return providers.ProposalDraft{}, fmt.Errorf("draft proposal: %w", err)
	}

	if _, err := llmtrace.Persist(ctx, s.research, architectPromptVersionParams(), draft.Call); err != nil {
		return providers.ProposalDraft{}, fmt.Errorf("persist architect llm trace: %w", err)
	}

	return draft, nil
}

func (s *Service) buildThread(candidate research.ArchitectCandidate) (research.EnsureThreadForResearchItemParams, error) {
	metadataJSON, err := json.Marshal(map[string]any{
		"source":                candidate.Source,
		"canonical_url":         candidate.CanonicalURL,
		"seed_research_item_id": candidate.ResearchItemID,
		"scout_key":             candidate.ScoutKey,
		"taste_version":         candidate.TasteVersion,
		"taste_score":           candidate.TasteScore,
		"taste_confidence":      candidate.TasteConfidence,
	})
	if err != nil {
		return research.EnsureThreadForResearchItemParams{}, fmt.Errorf("marshal thread metadata: %w", err)
	}

	return research.EnsureThreadForResearchItemParams{
		ResearchItemID: candidate.ResearchItemID,
		Slug:           threadSlug(candidate.Title, candidate.ResearchItemID),
		Title:          threadTitle(candidate.Title),
		Goal:           fmt.Sprintf("%s %q.", s.goalPrefix, candidate.Title),
		Priority:       clampPriority(int(candidate.TasteScore + 0.5)),
		Domain:         candidate.Domain,
		OwnerKind:      "architect",
		OwnerRef:       s.ownerRef,
		MetadataJSON:   metadataJSON,
	}, nil
}

func (s *Service) buildProposal(candidate research.ArchitectCandidate, threadID string) (research.CreateProposalParams, error) {
	executionPlanJSON, err := json.Marshal(map[string]any{
		"phases": []map[string]any{
			{
				"name":  "paper_analysis",
				"goal":  "Extract the experimental setup, datasets, and implementation details from the seed paper.",
				"needs": []string{"source_pdf", "full_text"},
			},
			{
				"name":  "reproduction",
				"goal":  "Rebuild the main result on the closest tractable benchmark or reported configuration.",
				"needs": []string{"code_or_reimplementation", "baseline_metrics"},
			},
			{
				"name":  "extension",
				"goal":  "Probe one extension that tests generalization, robustness, or cost-quality tradeoffs.",
				"needs": []string{"reproducible_baseline", "evaluation_harness"},
			},
		},
		"inputs": []string{
			candidate.CanonicalURL,
			"stored_source_pdf",
			"stored_full_text",
		},
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal execution plan: %w", err)
	}

	baselinesJSON, err := json.Marshal([]map[string]any{
		{
			"name":   "paper_reported_baseline",
			"source": "seed_paper",
		},
		{
			"name":   "simple_reimplementation",
			"source": "autolab_engineer",
		},
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal baselines: %w", err)
	}

	evaluationPlanJSON, err := json.Marshal(map[string]any{
		"primary_axes": []string{"faithfulness", "performance", "cost", "reproducibility"},
		"deliverables": []string{"reproduction_report", "metric_table", "artifact_bundle"},
		"success_criteria": []string{
			"match or explain the core reported result",
			"identify the main implementation sensitivities",
			"document one credible extension experiment",
		},
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal evaluation plan: %w", err)
	}

	computeTier := "medium"
	if candidate.HasFullText {
		computeTier = "small"
	}
	computeEstimateJSON, err := json.Marshal(map[string]any{
		"tier":             computeTier,
		"expected_runtime": "4-12h",
		"gpu_class":        recommendedGPUClass(candidate),
		"notes":            "Initial estimate derived heuristically from Scout signals and paper metadata.",
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal compute estimate: %w", err)
	}

	riskAssessmentJSON, err := json.Marshal(map[string]any{
		"risks": []string{
			"paper may omit important implementation details",
			"reported benchmark or dataset may not be directly available",
			"costs may expand if reproduction requires larger-scale tuning than advertised",
		},
		"confidence": candidate.TasteConfidence,
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal risk assessment: %w", err)
	}

	return research.CreateProposalParams{
		ThreadID:             threadID,
		SourceResearchItemID: candidate.ResearchItemID,
		Title:                proposalTitle(candidate.Title, s.maxTitleLength),
		Summary:              proposalSummary(candidate),
		Hypothesis:           proposalHypothesis(candidate),
		ExecutionPlanJSON:    executionPlanJSON,
		BaselinesJSON:        baselinesJSON,
		EvaluationPlanJSON:   evaluationPlanJSON,
		ComputeEstimateJSON:  computeEstimateJSON,
		RiskAssessmentJSON:   riskAssessmentJSON,
		Status:               "draft",
		CreatedBy:            s.createdBy,
	}, nil
}

func (s *Service) buildThreadFromDraft(candidate research.ArchitectCandidate, draft providers.ProposalDraft) (research.EnsureThreadForResearchItemParams, error) {
	metadataJSON, err := json.Marshal(map[string]any{
		"source":                candidate.Source,
		"canonical_url":         candidate.CanonicalURL,
		"seed_research_item_id": candidate.ResearchItemID,
		"scout_key":             candidate.ScoutKey,
		"taste_version":         candidate.TasteVersion,
		"taste_score":           candidate.TasteScore,
		"taste_confidence":      candidate.TasteConfidence,
		"analysis_provider":     s.analyzer.Name(),
	})
	if err != nil {
		return research.EnsureThreadForResearchItemParams{}, fmt.Errorf("marshal thread metadata: %w", err)
	}

	title := strings.TrimSpace(draft.ThreadTitle)
	if title == "" {
		title = threadTitle(candidate.Title)
	}
	goal := strings.TrimSpace(draft.ThreadGoal)
	if goal == "" {
		goal = fmt.Sprintf("%s %q.", s.goalPrefix, candidate.Title)
	}

	return research.EnsureThreadForResearchItemParams{
		ResearchItemID: candidate.ResearchItemID,
		Slug:           threadSlug(candidate.Title, candidate.ResearchItemID),
		Title:          title,
		Goal:           goal,
		Priority:       clampPriority(int(candidate.TasteScore + 0.5)),
		Domain:         candidate.Domain,
		OwnerKind:      "architect",
		OwnerRef:       s.ownerRef,
		MetadataJSON:   metadataJSON,
	}, nil
}

func (s *Service) buildProposalFromDraft(candidate research.ArchitectCandidate, draft providers.ProposalDraft, threadID string) (research.CreateProposalParams, error) {
	executionPlanJSON, err := json.Marshal(map[string]any{
		"phases": draft.ExecutionPhases,
		"inputs": draft.Inputs,
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal execution plan: %w", err)
	}

	baselinesJSON, err := json.Marshal(draft.Baselines)
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal baselines: %w", err)
	}

	evaluationPlanJSON, err := json.Marshal(map[string]any{
		"primary_axes":     draft.EvaluationAxes,
		"deliverables":     draft.Deliverables,
		"success_criteria": draft.SuccessCriteria,
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal evaluation plan: %w", err)
	}

	computeEstimateJSON, err := json.Marshal(map[string]any{
		"tier":             draft.ComputeTier,
		"expected_runtime": draft.ExpectedRuntime,
		"gpu_class":        normalizePersistedGPUClass(draft.GPUClass),
		"notes":            "Initial estimate derived from provider-backed Architect drafting.",
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal compute estimate: %w", err)
	}

	riskAssessmentJSON, err := json.Marshal(map[string]any{
		"risks":      draft.Risks,
		"confidence": candidate.TasteConfidence,
		"provider":   s.analyzer.Name(),
	})
	if err != nil {
		return research.CreateProposalParams{}, fmt.Errorf("marshal risk assessment: %w", err)
	}

	title := strings.TrimSpace(draft.ProposalTitle)
	if title == "" {
		title = proposalTitle(candidate.Title, s.maxTitleLength)
	}
	summary := strings.TrimSpace(draft.ProposalSummary)
	if summary == "" {
		summary = proposalSummary(candidate)
	}
	hypothesis := strings.TrimSpace(draft.Hypothesis)
	if hypothesis == "" {
		hypothesis = proposalHypothesis(candidate)
	}

	return research.CreateProposalParams{
		ThreadID:             threadID,
		SourceResearchItemID: candidate.ResearchItemID,
		Title:                title,
		Summary:              summary,
		Hypothesis:           hypothesis,
		ExecutionPlanJSON:    executionPlanJSON,
		BaselinesJSON:        baselinesJSON,
		EvaluationPlanJSON:   evaluationPlanJSON,
		ComputeEstimateJSON:  computeEstimateJSON,
		RiskAssessmentJSON:   riskAssessmentJSON,
		Status:               "draft",
		CreatedBy:            s.createdBy,
	}, nil
}

func proposalTitle(title string, maxLen int) string {
	base := fmt.Sprintf("Reproduce and extend: %s", strings.TrimSpace(title))
	if len(base) <= maxLen {
		return base
	}
	return strings.TrimSpace(base[:maxLen-3]) + "..."
}

func threadTitle(title string) string {
	return fmt.Sprintf("Thread: %s", strings.TrimSpace(title))
}

func scoutLabelForKey(key string) string {
	switch key {
	case "agents":
		return "Agents Scout"
	case "foundation_models":
		return "Foundation Models Scout"
	case "multimodal_accessibility":
		return "Multimodal Scout"
	case "ml_systems":
		return "ML Systems Scout"
	default:
		return "General ML Scout"
	}
}

func analysisDocument(uri, kind, contentType, label string) *providers.DocumentAttachment {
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

func architectPromptVersionParams() research.EnsurePromptVersionParams {
	outputSchemaJSON, _ := json.Marshal(map[string]any{
		"type": "proposal_draft",
		"fields": []string{
			"thread_title",
			"thread_goal",
			"proposal_title",
			"proposal_summary",
			"hypothesis",
			"execution_phases",
			"inputs",
			"baselines",
			"evaluation_axes",
			"deliverables",
			"success_criteria",
			"success_criteria_spec",
			"compute_tier",
			"expected_runtime",
			"gpu_class",
			"risks",
		},
	})

	return research.EnsurePromptVersionParams{
		Name:             "architect-proposal-draft",
		Role:             "architect",
		Version:          "v1",
		Template:         "Draft a concrete internal proposal from a promising paper and return structured proposal JSON.",
		OutputSchemaJSON: outputSchemaJSON,
		Status:           "active",
	}
}

func proposalSummary(candidate research.ArchitectCandidate) string {
	return fmt.Sprintf(
		"Investigate %q as a proposal-worthy thread. Scout %q marked this item for proposal with taste score %.2f. The initial objective is to recover the core experimental claim, identify hidden implementation constraints, and define one extension worth running in-house.",
		candidate.Title,
		candidate.ScoutKey,
		candidate.TasteScore,
	)
}

func proposalHypothesis(candidate research.ArchitectCandidate) string {
	if candidate.HasFullText {
		return fmt.Sprintf(
			"If we reproduce the primary claim of %q using the extracted full paper context, we should be able to recover the headline result or isolate the exact dependency that blocks reproduction.",
			candidate.Title,
		)
	}
	return fmt.Sprintf(
		"If we hydrate the full paper context for %q and rebuild its main setup, we should be able to validate whether the reported gain is robust enough to justify a follow-on experiment.",
		candidate.Title,
	)
}

func recommendedGPUClass(candidate research.ArchitectCandidate) string {
	text := strings.ToLower(candidate.Title + " " + candidate.Summary + " " + strings.Join(candidate.Tags, " "))
	switch {
	case strings.Contains(text, "7b"), strings.Contains(text, "13b"), strings.Contains(text, "70b"), strings.Contains(text, "foundation"), strings.Contains(text, "language model"):
		return "A100_or_equivalent"
	case strings.Contains(text, "vision"), strings.Contains(text, "video"), strings.Contains(text, "multimodal"):
		return "L40S_or_equivalent"
	default:
		return "T4_or_equivalent"
	}
}

func clampPriority(value int) int {
	switch {
	case value < 0:
		return 0
	case value > 100:
		return 100
	default:
		return value
	}
}

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

func threadSlug(title, researchItemID string) string {
	base := strings.ToLower(strings.TrimSpace(title))
	base = nonSlugChars.ReplaceAllString(base, "-")
	base = strings.Trim(base, "-")
	if base == "" {
		base = "research-thread"
	}
	if len(base) > 48 {
		base = strings.Trim(base[:48], "-")
	}
	suffix := researchItemID
	if len(suffix) > 8 {
		suffix = suffix[:8]
	}
	return fmt.Sprintf("%s-%s", base, suffix)
}
