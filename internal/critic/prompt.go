package critic

import (
	"encoding/json"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func promptVersionParams() research.EnsurePromptVersionParams {
	schema, _ := json.Marshal(map[string]any{
		"type":   "critic_verdict",
		"fields": []string{"verdict", "confidence", "summary", "flagged_issues", "suggested_next_steps"},
	})
	return research.EnsurePromptVersionParams{
		Name:             "critic-iteration-review",
		Role:             "critic",
		Version:          "v1",
		Template:         "Review engineer iteration code and outputs against pre-registered success criteria and return a structured verdict.",
		OutputSchemaJSON: schema,
		Status:           "active",
	}
}
