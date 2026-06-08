package providers

import (
	"fmt"
	"sort"
	"strings"
)

type critiqueRawOutput struct {
	Verdict            string          `json:"verdict"`
	Confidence         float64         `json:"confidence"`
	Summary            string          `json:"summary"`
	FlaggedIssues      []CritiqueIssue `json:"flagged_issues"`
	SuggestedNextSteps []string        `json:"suggested_next_steps"`
}

func criticPromptInstructions() string {
	return "You are a paired engineer reviewing an in-progress research experiment for correctness, methodology, and fidelity to pre-registered success criteria. You are not the author. Read the diff, outputs, and success criteria from the outside and return structured JSON that exactly matches the schema. Verdict must be one of launch_full, revise, block, escalate_to_architect, or conclusive. A failed reproduction can be a valid conclusive outcome. Prefer concrete file:line citations and never invent issues just to justify a revise verdict."
}

func buildCritiqueInput(req CritiqueRequest) string {
	var builder strings.Builder

	fmt.Fprintf(&builder, "Review stage: %s\n", defaultPromptString(req.ReviewStage, "pre_launch"))
	if req.IterationID != "" {
		fmt.Fprintf(&builder, "Iteration ID: %s\n", req.IterationID)
	}
	if req.ExperimentID != "" {
		fmt.Fprintf(&builder, "Experiment ID: %s\n", req.ExperimentID)
	}
	if req.ProposalID != "" {
		fmt.Fprintf(&builder, "Proposal ID: %s\n", req.ProposalID)
	}
	if req.ThreadID != "" {
		fmt.Fprintf(&builder, "Thread ID: %s\n", req.ThreadID)
	}
	fmt.Fprintf(&builder, "\n## Proposal\n%s\n\n## Hypothesis\n%s\n\n", req.ProposalTitle, req.Hypothesis)

	if len(req.SuccessCriteria) > 0 {
		fmt.Fprintf(&builder, "## Success criteria\n```json\n%s\n```\n\n", truncatePromptText(string(req.SuccessCriteria), 12000))
	}
	if strings.TrimSpace(req.AGENTSMDBody) != "" {
		fmt.Fprintf(&builder, "## AGENTS.md\n%s\n\n", truncatePromptText(req.AGENTSMDBody, 16000))
	}
	if strings.TrimSpace(req.CurrentFileTree) != "" {
		fmt.Fprintf(&builder, "## File tree\n```\n%s\n```\n\n", truncatePromptText(req.CurrentFileTree, 12000))
	}
	if len(req.KeyFiles) > 0 {
		builder.WriteString("## Key file contents\n")
		names := make([]string, 0, len(req.KeyFiles))
		for name := range req.KeyFiles {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Fprintf(&builder, "### %s\n```\n%s\n```\n\n", name, truncatePromptText(req.KeyFiles[name], 12000))
		}
	}
	if strings.TrimSpace(req.GitDiff) != "" {
		fmt.Fprintf(&builder, "## Git diff\n```diff\n%s\n```\n\n", truncatePromptText(req.GitDiff, 20000))
	}
	if strings.TrimSpace(req.OutputsSummary) != "" {
		fmt.Fprintf(&builder, "## Outputs summary\n%s\n\n", truncatePromptText(req.OutputsSummary, 12000))
	}
	if len(req.PriorVerdictJSON) > 0 {
		fmt.Fprintf(&builder, "## Prior verdict JSON\n```json\n%s\n```\n\n", truncatePromptText(string(req.PriorVerdictJSON), 12000))
	}
	if strings.TrimSpace(req.WorkingContext) != "" {
		fmt.Fprintf(&builder, "## Working context\n%s\n\n", truncatePromptText(req.WorkingContext, 12000))
	}

	return strings.TrimSpace(builder.String())
}

func critiqueStructuredSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"verdict", "confidence", "summary", "flagged_issues", "suggested_next_steps"},
		"properties": map[string]any{
			"verdict": map[string]any{
				"type": "string",
				"enum": []string{"launch_full", "revise", "block", "escalate_to_architect", "conclusive"},
			},
			"confidence": map[string]any{
				"type":    "number",
				"minimum": 0,
				"maximum": 1,
			},
			"summary": map[string]any{"type": "string"},
			"flagged_issues": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"severity", "category", "message"},
					"properties": map[string]any{
						"file": map[string]any{"type": "string"},
						"line": map[string]any{
							"type":    "integer",
							"minimum": 0,
						},
						"severity": map[string]any{
							"type": "string",
							"enum": []string{"critical", "major", "minor"},
						},
						"category": map[string]any{
							"type": "string",
							"enum": []string{"correctness", "methodology", "evaluation", "reward_hack", "other"},
						},
						"message": map[string]any{"type": "string"},
					},
				},
			},
			"suggested_next_steps": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
		},
	}
}

func critiqueResultFromOutput(output critiqueRawOutput, call *AnalysisCall) CritiqueResult {
	issues := output.FlaggedIssues
	if issues == nil {
		issues = []CritiqueIssue{}
	}
	nextSteps := output.SuggestedNextSteps
	if nextSteps == nil {
		nextSteps = []string{}
	}
	return CritiqueResult{
		Verdict:            normalizeCritiqueVerdict(output.Verdict),
		Confidence:         output.Confidence,
		Summary:            strings.TrimSpace(output.Summary),
		FlaggedIssues:      issues,
		SuggestedNextSteps: nextSteps,
		Call:               call,
	}
}

func normalizeCritiqueVerdict(verdict string) string {
	switch strings.TrimSpace(verdict) {
	case "launch_full", "revise", "block", "escalate_to_architect", "conclusive":
		return strings.TrimSpace(verdict)
	default:
		return "revise"
	}
}
