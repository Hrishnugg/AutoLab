package workspace

import (
	"encoding/json"
	"fmt"
	"strings"
)

type OpenCodeConfigInput struct {
	MCPBaseURL       string
	MCPAuthToken     string
	MCPAuthTokenEnv  string
	PlanProvider     string
	PlanModel        string
	BuildProvider    string
	BuildModel       string
	DenyExternalDir  bool
	DenyNetworkTools bool
}

func GenerateOpenCodeConfig(in OpenCodeConfigInput) ([]byte, error) {
	mcpBaseURL := strings.TrimSpace(in.MCPBaseURL)
	if mcpBaseURL == "" {
		return nil, fmt.Errorf("mcp base url is required")
	}
	planProvider := strings.TrimSpace(in.PlanProvider)
	planModel := strings.TrimSpace(in.PlanModel)
	buildProvider := strings.TrimSpace(in.BuildProvider)
	buildModel := strings.TrimSpace(in.BuildModel)
	if planProvider == "" || planModel == "" || buildProvider == "" || buildModel == "" {
		return nil, fmt.Errorf("plan and build model settings are required")
	}

	permissions := map[string]any{
		"*": "allow",
		"bash": map[string]any{
			"cd *": "deny",
			"*":    "allow",
		},
	}
	if in.DenyNetworkTools {
		permissions["webfetch"] = "deny"
		permissions["websearch"] = "deny"
	}
	if in.DenyExternalDir {
		permissions["external_directory"] = "deny"
	}

	autolabMCP := map[string]any{
		"type":    "remote",
		"url":     mcpBaseURL,
		"enabled": true,
	}
	if token := strings.TrimSpace(in.MCPAuthToken); token != "" {
		autolabMCP["headers"] = map[string]any{
			"Authorization": "Bearer " + token,
		}
	} else if tokenEnv := strings.TrimSpace(in.MCPAuthTokenEnv); tokenEnv != "" {
		autolabMCP["headers"] = map[string]any{
			"Authorization": "Bearer {env:" + tokenEnv + "}",
		}
	}

	payload := map[string]any{
		"$schema":    "https://opencode.ai/config.json",
		"model":      buildProvider + "/" + buildModel,
		"permission": permissions,
		"mcp": map[string]any{
			"autolab": autolabMCP,
		},
		"agent": map[string]any{
			"build": map[string]any{
				"model": buildProvider + "/" + buildModel,
			},
			"plan": map[string]any{
				"model": planProvider + "/" + planModel,
			},
		},
	}
	return json.MarshalIndent(payload, "", "  ")
}
