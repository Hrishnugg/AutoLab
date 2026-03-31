package providers

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type ThreadProgramRequest struct {
	Thread         research.ThreadDetail             `json:"thread"`
	TriggerKind    string                            `json:"trigger_kind"`
	Proposals      []research.ThreadPlanningProposal `json:"proposals"`
	Discoveries    []research.DiscoveryEntry         `json:"discoveries"`
	WorkingContext string                            `json:"working_context"`
}

type ThreadProgramObjective struct {
	Title     string `json:"title"`
	Rationale string `json:"rationale"`
}

type ThreadProgramMilestone struct {
	Title         string `json:"title"`
	Status        string `json:"status"`
	SuccessSignal string `json:"success_signal"`
}

type ThreadProgramBacklogDraft struct {
	Kind               string   `json:"kind"`
	Title              string   `json:"title"`
	Objective          string   `json:"objective"`
	Rationale          string   `json:"rationale"`
	Priority           int      `json:"priority"`
	Status             string   `json:"status"`
	DependsOn          []string `json:"depends_on"`
	SourceProposalID   string   `json:"source_proposal_id"`
	SourceExperimentID string   `json:"source_experiment_id"`
	SourceReportID     string   `json:"source_report_id"`
}

type ThreadProgramProposalRevision struct {
	SourceProposalID string          `json:"source_proposal_id"`
	RevisionReason   string          `json:"revision_reason"`
	ProposalTitle    string          `json:"proposal_title"`
	ProposalSummary  string          `json:"proposal_summary"`
	Hypothesis       string          `json:"hypothesis"`
	ExecutionPhases  []ProposalPhase `json:"execution_phases"`
	Inputs           []string        `json:"inputs"`
	Baselines        []BaselineRef   `json:"baselines"`
	EvaluationAxes   []string        `json:"evaluation_axes"`
	Deliverables     []string        `json:"deliverables"`
	SuccessCriteria  []string        `json:"success_criteria"`
	ComputeTier      string          `json:"compute_tier"`
	ExpectedRuntime  string          `json:"expected_runtime"`
	GPUClass         string          `json:"gpu_class"`
	Risks            []string        `json:"risks"`
}

type ThreadProgramPlan struct {
	Summary           string                          `json:"summary"`
	Objectives        []ThreadProgramObjective        `json:"objectives"`
	Milestones        []ThreadProgramMilestone        `json:"milestones"`
	ContinueCriteria  []string                        `json:"continue_criteria"`
	StopCriteria      []string                        `json:"stop_criteria"`
	BacklogItems      []ThreadProgramBacklogDraft     `json:"backlog_items"`
	ProposalRevisions []ThreadProgramProposalRevision `json:"proposal_revisions"`
	Call              *AnalysisCall                   `json:"call"`
}

type threadProgramPlannerOutput struct {
	Summary           string                          `json:"summary"`
	Objectives        []ThreadProgramObjective        `json:"objectives"`
	Milestones        []ThreadProgramMilestone        `json:"milestones"`
	ContinueCriteria  []string                        `json:"continue_criteria"`
	StopCriteria      []string                        `json:"stop_criteria"`
	BacklogItems      []ThreadProgramBacklogDraft     `json:"backlog_items"`
	ProposalRevisions []ThreadProgramProposalRevision `json:"proposal_revisions"`
}

func normalizeThreadProgramPlan(plan ThreadProgramPlan) ThreadProgramPlan {
	plan.Summary = strings.TrimSpace(plan.Summary)
	if plan.Objectives == nil {
		plan.Objectives = []ThreadProgramObjective{}
	}
	if plan.Milestones == nil {
		plan.Milestones = []ThreadProgramMilestone{}
	}
	if plan.ContinueCriteria == nil {
		plan.ContinueCriteria = []string{}
	}
	if plan.StopCriteria == nil {
		plan.StopCriteria = []string{}
	}
	if plan.BacklogItems == nil {
		plan.BacklogItems = []ThreadProgramBacklogDraft{}
	}
	if plan.ProposalRevisions == nil {
		plan.ProposalRevisions = []ThreadProgramProposalRevision{}
	}
	for i := range plan.Objectives {
		plan.Objectives[i].Title = strings.TrimSpace(plan.Objectives[i].Title)
		plan.Objectives[i].Rationale = strings.TrimSpace(plan.Objectives[i].Rationale)
	}
	for i := range plan.Milestones {
		plan.Milestones[i].Title = strings.TrimSpace(plan.Milestones[i].Title)
		plan.Milestones[i].Status = normalizeMilestoneStatus(plan.Milestones[i].Status)
		plan.Milestones[i].SuccessSignal = strings.TrimSpace(plan.Milestones[i].SuccessSignal)
	}
	for i := range plan.ContinueCriteria {
		plan.ContinueCriteria[i] = strings.TrimSpace(plan.ContinueCriteria[i])
	}
	for i := range plan.StopCriteria {
		plan.StopCriteria[i] = strings.TrimSpace(plan.StopCriteria[i])
	}
	for i := range plan.BacklogItems {
		plan.BacklogItems[i].Kind = normalizeBacklogKind(plan.BacklogItems[i].Kind)
		plan.BacklogItems[i].Title = strings.TrimSpace(plan.BacklogItems[i].Title)
		plan.BacklogItems[i].Objective = strings.TrimSpace(plan.BacklogItems[i].Objective)
		plan.BacklogItems[i].Rationale = strings.TrimSpace(plan.BacklogItems[i].Rationale)
		plan.BacklogItems[i].Priority = normalizeBacklogPriority(plan.BacklogItems[i].Priority)
		plan.BacklogItems[i].Status = normalizeBacklogStatus(plan.BacklogItems[i].Status)
		plan.BacklogItems[i].SourceProposalID = strings.TrimSpace(plan.BacklogItems[i].SourceProposalID)
		plan.BacklogItems[i].SourceExperimentID = strings.TrimSpace(plan.BacklogItems[i].SourceExperimentID)
		plan.BacklogItems[i].SourceReportID = strings.TrimSpace(plan.BacklogItems[i].SourceReportID)
		if plan.BacklogItems[i].DependsOn == nil {
			plan.BacklogItems[i].DependsOn = []string{}
		}
		for j := range plan.BacklogItems[i].DependsOn {
			plan.BacklogItems[i].DependsOn[j] = strings.TrimSpace(plan.BacklogItems[i].DependsOn[j])
		}
	}
	for i := range plan.ProposalRevisions {
		plan.ProposalRevisions[i].SourceProposalID = strings.TrimSpace(plan.ProposalRevisions[i].SourceProposalID)
		plan.ProposalRevisions[i].RevisionReason = strings.TrimSpace(plan.ProposalRevisions[i].RevisionReason)
		plan.ProposalRevisions[i].ProposalTitle = strings.TrimSpace(plan.ProposalRevisions[i].ProposalTitle)
		plan.ProposalRevisions[i].ProposalSummary = strings.TrimSpace(plan.ProposalRevisions[i].ProposalSummary)
		plan.ProposalRevisions[i].Hypothesis = strings.TrimSpace(plan.ProposalRevisions[i].Hypothesis)
		plan.ProposalRevisions[i].ComputeTier = strings.TrimSpace(plan.ProposalRevisions[i].ComputeTier)
		plan.ProposalRevisions[i].ExpectedRuntime = strings.TrimSpace(plan.ProposalRevisions[i].ExpectedRuntime)
		plan.ProposalRevisions[i].GPUClass = normalizeProposalGPUClass(plan.ProposalRevisions[i].GPUClass)
		if plan.ProposalRevisions[i].ExecutionPhases == nil {
			plan.ProposalRevisions[i].ExecutionPhases = []ProposalPhase{}
		}
		if plan.ProposalRevisions[i].Inputs == nil {
			plan.ProposalRevisions[i].Inputs = []string{}
		}
		if plan.ProposalRevisions[i].Baselines == nil {
			plan.ProposalRevisions[i].Baselines = []BaselineRef{}
		}
		if plan.ProposalRevisions[i].EvaluationAxes == nil {
			plan.ProposalRevisions[i].EvaluationAxes = []string{}
		}
		if plan.ProposalRevisions[i].Deliverables == nil {
			plan.ProposalRevisions[i].Deliverables = []string{}
		}
		if plan.ProposalRevisions[i].SuccessCriteria == nil {
			plan.ProposalRevisions[i].SuccessCriteria = []string{}
		}
		if plan.ProposalRevisions[i].Risks == nil {
			plan.ProposalRevisions[i].Risks = []string{}
		}
	}
	return plan
}

func normalizeProposalGPUClass(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "default", "standard":
		return ""
	case "none", "cpu", "cpu_only", "cpu-only", "cpu_or_equivalent", "cpu-equivalent":
		return "cpu"
	case "t4":
		return "T4"
	case "t4_or_equivalent", "t4-equivalent":
		return "T4_or_equivalent"
	case "l4":
		return "L4"
	case "l40s", "l40s_or_equivalent", "l40s-equivalent":
		return "L40S_or_equivalent"
	case "a10g":
		return "A10G"
	case "a100":
		return "A100"
	case "a100_or_equivalent", "a100-equivalent":
		return "A100_or_equivalent"
	default:
		return strings.TrimSpace(value)
	}
}

func buildThreadProgramInput(req ThreadProgramRequest) string {
	threadJSON, _ := json.MarshalIndent(req.Thread, "", "  ")
	proposalsJSON, _ := json.MarshalIndent(req.Proposals, "", "  ")
	discoveriesJSON, _ := json.MarshalIndent(req.Discoveries, "", "  ")
	return fmt.Sprintf(
		"Trigger kind: %s\nThread detail:\n%s\nRecent proposals:\n%s\nRecent discovery entries:\n%s\nWorking context:\n%s",
		defaultPromptString(req.TriggerKind, "manual"),
		truncatePromptText(string(threadJSON), 24000),
		truncatePromptText(string(proposalsJSON), 20000),
		truncatePromptText(string(discoveriesJSON), 12000),
		truncatePromptText(req.WorkingContext, 16000),
	)
}

func threadProgramPlannerInstructions() string {
	return "You are Architect, the thread-program planning layer for an autonomous AI/ML research lab. Given the full state of one research thread, produce a durable program revision: summarize the thread, define objectives and milestones, decide continue and stop criteria, propose a backlog of ready or blocked work units, and draft successor proposals for any proposal explicitly marked revision_requested. Keep the governance boundary at proposals. Return JSON that exactly matches the schema. If the thread already has an active plan, preserve continuity unless there is concrete new evidence."
}

func threadProgramStructuredSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary":            map[string]any{"type": "string"},
			"objectives":         threadProgramObjectivesSchema(),
			"milestones":         threadProgramMilestonesSchema(),
			"continue_criteria":  stringArraySchema(),
			"stop_criteria":      stringArraySchema(),
			"backlog_items":      threadProgramBacklogSchema(),
			"proposal_revisions": threadProgramProposalRevisionsSchema(),
		},
		"required":             []string{"summary", "objectives", "milestones", "continue_criteria", "stop_criteria", "backlog_items", "proposal_revisions"},
		"additionalProperties": false,
	}
}

func threadProgramObjectivesSchema() map[string]any {
	return map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"title":     map[string]any{"type": "string"},
				"rationale": map[string]any{"type": "string"},
			},
			"required":             []string{"title", "rationale"},
			"additionalProperties": false,
		},
	}
}

func threadProgramMilestonesSchema() map[string]any {
	return map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"title":          map[string]any{"type": "string"},
				"status":         map[string]any{"type": "string", "enum": []string{"planned", "active", "at_risk", "complete", "blocked"}},
				"success_signal": map[string]any{"type": "string"},
			},
			"required":             []string{"title", "status", "success_signal"},
			"additionalProperties": false,
		},
	}
}

func threadProgramBacklogSchema() map[string]any {
	return map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"kind":                 map[string]any{"type": "string", "enum": []string{"proposal", "ablation", "follow_up", "milestone", "investigation", "rerun"}},
				"title":                map[string]any{"type": "string"},
				"objective":            map[string]any{"type": "string"},
				"rationale":            map[string]any{"type": "string"},
				"priority":             map[string]any{"type": "integer", "minimum": 0, "maximum": 100},
				"status":               map[string]any{"type": "string", "enum": []string{"planned", "ready", "blocked", "in_progress", "done", "cancelled"}},
				"depends_on":           stringArraySchema(),
				"source_proposal_id":   map[string]any{"type": "string"},
				"source_experiment_id": map[string]any{"type": "string"},
				"source_report_id":     map[string]any{"type": "string"},
			},
			"required":             []string{"kind", "title", "objective", "rationale", "priority", "status", "depends_on", "source_proposal_id", "source_experiment_id", "source_report_id"},
			"additionalProperties": false,
		},
	}
}

func threadProgramProposalRevisionsSchema() map[string]any {
	return map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"source_proposal_id": map[string]any{"type": "string"},
				"revision_reason":    map[string]any{"type": "string"},
				"proposal_title":     map[string]any{"type": "string"},
				"proposal_summary":   map[string]any{"type": "string"},
				"hypothesis":         map[string]any{"type": "string"},
				"execution_phases":   proposalDraftStructuredSchema()["properties"].(map[string]any)["execution_phases"],
				"inputs":             stringArraySchema(),
				"baselines":          proposalDraftStructuredSchema()["properties"].(map[string]any)["baselines"],
				"evaluation_axes":    stringArraySchema(),
				"deliverables":       stringArraySchema(),
				"success_criteria":   stringArraySchema(),
				"compute_tier":       map[string]any{"type": "string"},
				"expected_runtime":   map[string]any{"type": "string"},
				"gpu_class":          map[string]any{"type": "string"},
				"risks":              stringArraySchema(),
			},
			"required":             []string{"source_proposal_id", "revision_reason", "proposal_title", "proposal_summary", "hypothesis", "execution_phases", "inputs", "baselines", "evaluation_axes", "deliverables", "success_criteria", "compute_tier", "expected_runtime", "gpu_class", "risks"},
			"additionalProperties": false,
		},
	}
}

func normalizeMilestoneStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "planned", "active", "at_risk", "complete", "blocked":
		return strings.TrimSpace(value)
	default:
		return "planned"
	}
}

func normalizeBacklogKind(value string) string {
	switch strings.TrimSpace(value) {
	case "proposal", "ablation", "follow_up", "milestone", "investigation", "rerun":
		return strings.TrimSpace(value)
	default:
		return "proposal"
	}
}

func normalizeBacklogStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "ready", "blocked", "in_progress", "done", "cancelled":
		return strings.TrimSpace(value)
	default:
		return "planned"
	}
}

func normalizeBacklogPriority(value int) int {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	if value == 0 {
		return 50
	}
	return value
}

func planFromPlannerOutput(output threadProgramPlannerOutput, call *AnalysisCall) ThreadProgramPlan {
	return normalizeThreadProgramPlan(ThreadProgramPlan{
		Summary:           output.Summary,
		Objectives:        output.Objectives,
		Milestones:        output.Milestones,
		ContinueCriteria:  output.ContinueCriteria,
		StopCriteria:      output.StopCriteria,
		BacklogItems:      output.BacklogItems,
		ProposalRevisions: output.ProposalRevisions,
		Call:              call,
	})
}
