package opencode

import (
	"encoding/json"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func normalizePromptMode(mode string) string {
	switch strings.TrimSpace(mode) {
	case "plan":
		return "plan"
	default:
		return "build"
	}
}

func PromptVersionParams(mode string) research.EnsurePromptVersionParams {
	mode = normalizePromptMode(mode)
	schema, _ := json.Marshal(map[string]any{
		"type":                 "object",
		"additionalProperties": true,
		"description":          "Freeform OpenCode assistant turn payload persisted from the Engineer event stream.",
	})

	return research.EnsurePromptVersionParams{
		Name:             "engineer-opencode-" + mode,
		Role:             "engineer",
		Version:          "v1",
		Template:         "Engineer OpenCode " + mode + " mode assistant turn persisted from the v2 harness event stream.",
		OutputSchemaJSON: schema,
		Status:           "active",
	}
}
