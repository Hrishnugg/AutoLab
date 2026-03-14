package architect

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type Runner interface {
	Run(context.Context, RunRequest) (RunResult, error)
}

type RunRequest struct {
	Limit int `json:"limit"`
}

type RunResult struct {
	Processed         int      `json:"processed"`
	Proposed          int      `json:"proposed"`
	CreatedThreads    int      `json:"created_threads"`
	ReusedThreads     int      `json:"reused_threads"`
	ExistingProposals int      `json:"existing_proposals"`
	ThreadIDs         []string `json:"thread_ids"`
	ProposalIDs       []string `json:"proposal_ids"`
}

type Service struct {
	logger         *slog.Logger
	research       *research.Store
	ownerRef       string
	createdBy      string
	goalPrefix     string
	maxTitleLength int
}

func NewService(logger *slog.Logger, researchStore *research.Store) *Service {
	return &Service{
		logger:         logger,
		research:       researchStore,
		ownerRef:       "architect-v1",
		createdBy:      "architect",
		goalPrefix:     "Validate, reproduce, and extend the core claims of",
		maxTitleLength: 96,
	}
}

func (s *Service) Run(ctx context.Context, req RunRequest) (RunResult, error) {
	if s.research == nil {
		return RunResult{}, fmt.Errorf("architect service not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 10
	}

	candidates, err := s.research.ListArchitectCandidates(ctx, limit)
	if err != nil {
		return RunResult{}, err
	}

	result := RunResult{
		Processed:   len(candidates),
		ThreadIDs:   make([]string, 0, len(candidates)),
		ProposalIDs: make([]string, 0, len(candidates)),
	}

	for _, candidate := range candidates {
		threadParams, err := s.buildThread(candidate)
		if err != nil {
			return RunResult{}, err
		}

		thread, createdThread, err := s.research.EnsureThreadForResearchItem(ctx, threadParams)
		if err != nil {
			return RunResult{}, fmt.Errorf("ensure thread for research item %s: %w", candidate.ResearchItemID, err)
		}
		if createdThread {
			result.CreatedThreads++
		} else {
			result.ReusedThreads++
		}
		result.ThreadIDs = append(result.ThreadIDs, thread.ID)

		proposalParams, err := s.buildProposal(candidate, thread.ID)
		if err != nil {
			return RunResult{}, err
		}

		proposal, createdProposal, err := s.research.CreateProposal(ctx, proposalParams)
		if err != nil {
			return RunResult{}, fmt.Errorf("create proposal for research item %s: %w", candidate.ResearchItemID, err)
		}
		if createdProposal {
			result.Proposed++
			result.ProposalIDs = append(result.ProposalIDs, proposal.ID)
		} else {
			result.ExistingProposals++
		}
	}

	return result, nil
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
