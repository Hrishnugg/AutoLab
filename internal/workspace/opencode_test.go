package workspace

import (
	"encoding/json"
	"testing"
)

func TestGenerateOpenCodeConfig(t *testing.T) {
	body, err := GenerateOpenCodeConfig(OpenCodeConfigInput{
		MCPBaseURL:       "http://127.0.0.1:8080/api/v1/mcp/engineer",
		MCPAuthTokenEnv:  "AUTOLAB_MCP_TOKEN",
		PlanProvider:     "anthropic",
		PlanModel:        "claude-haiku-4-5-20251001",
		BuildProvider:    "anthropic",
		BuildModel:       "claude-sonnet-4-6",
		DenyExternalDir:  true,
		DenyNetworkTools: true,
	})
	if err != nil {
		t.Fatalf("GenerateOpenCodeConfig returned error: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}

	if parsed["$schema"] != "https://opencode.ai/config.json" {
		t.Fatalf("unexpected schema: %+v", parsed["$schema"])
	}
	if parsed["model"] != "anthropic/claude-sonnet-4-6" {
		t.Fatalf("unexpected default model: %+v", parsed["model"])
	}

	agent, ok := parsed["agent"].(map[string]any)
	if !ok {
		t.Fatalf("agent block missing: %+v", parsed["agent"])
	}
	build, ok := agent["build"].(map[string]any)
	if !ok || build["model"] != "anthropic/claude-sonnet-4-6" {
		t.Fatalf("unexpected build agent config: %+v", build)
	}
	plan, ok := agent["plan"].(map[string]any)
	if !ok || plan["model"] != "anthropic/claude-haiku-4-5-20251001" {
		t.Fatalf("unexpected plan agent config: %+v", plan)
	}

	mcp, ok := parsed["mcp"].(map[string]any)
	if !ok {
		t.Fatalf("mcp block missing: %+v", parsed["mcp"])
	}
	autolab, ok := mcp["autolab"].(map[string]any)
	if !ok {
		t.Fatalf("autolab mcp block missing: %+v", mcp)
	}
	if autolab["url"] != "http://127.0.0.1:8080/api/v1/mcp/engineer" {
		t.Fatalf("unexpected mcp url: %+v", autolab["url"])
	}

	headers, ok := autolab["headers"].(map[string]any)
	if !ok || headers["Authorization"] != "Bearer {env:AUTOLAB_MCP_TOKEN}" {
		t.Fatalf("unexpected mcp headers: %+v", headers)
	}

	permissions, ok := parsed["permission"].(map[string]any)
	if !ok {
		t.Fatalf("permission block missing: %+v", parsed["permission"])
	}
	if permissions["webfetch"] != "deny" || permissions["websearch"] != "deny" {
		t.Fatalf("expected network tools denied, got %+v", permissions)
	}
	if permissions["external_directory"] != "deny" {
		t.Fatalf("expected external_directory deny, got %+v", permissions["external_directory"])
	}
}

func TestGenerateOpenCodeConfigLiteralMCPTokenTakesPrecedence(t *testing.T) {
	body, err := GenerateOpenCodeConfig(OpenCodeConfigInput{
		MCPBaseURL:      "http://127.0.0.1:8080/api/v1/mcp/engineer",
		MCPAuthToken:    "session:abc:opaque",
		MCPAuthTokenEnv: "AUTOLAB_MCP_TOKEN",
		PlanProvider:    "anthropic",
		PlanModel:       "claude-haiku-4-5-20251001",
		BuildProvider:   "anthropic",
		BuildModel:      "claude-sonnet-4-6",
	})
	if err != nil {
		t.Fatalf("GenerateOpenCodeConfig returned error: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	mcp := parsed["mcp"].(map[string]any)
	autolab := mcp["autolab"].(map[string]any)
	headers := autolab["headers"].(map[string]any)
	if headers["Authorization"] != "Bearer session:abc:opaque" {
		t.Fatalf("expected literal token header, got %+v", headers)
	}
}

func TestGenerateOpenCodeConfigRejectsMissingMCPURL(t *testing.T) {
	_, err := GenerateOpenCodeConfig(OpenCodeConfigInput{
		PlanProvider:  "anthropic",
		PlanModel:     "claude-haiku-4-5-20251001",
		BuildProvider: "anthropic",
		BuildModel:    "claude-sonnet-4-6",
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}
