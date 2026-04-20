package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/config"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestBuildCouncilMembersRequiresAllThreeProviders(t *testing.T) {
	members, message := buildCouncilMembers(config.Config{
		OpenAIAPIKey: "openai-key",
	})

	if len(members) != 1 {
		t.Fatalf("expected 1 configured member, got %d", len(members))
	}
	if message == "" {
		t.Fatal("expected configuration error")
	}
}

func TestBuildCouncilMembersUsesThreeDistinctProviders(t *testing.T) {
	members, message := buildCouncilMembers(config.Config{
		OpenAIAPIKey:              "openai-key",
		OpenAIAPIBaseURL:          "https://api.openai.com/v1",
		OpenAICouncilPrimaryModel: "gpt-5.4",
		AnthropicAPIKey:           "anthropic-key",
		AnthropicAPIBaseURL:       "https://api.anthropic.com/v1",
		AnthropicCouncilModel:     "claude-sonnet-4-5",
		GeminiAPIKey:              "gemini-key",
		GeminiAPIBaseURL:          "https://generativelanguage.googleapis.com/v1beta",
		GeminiCouncilModel:        "gemini-2.5-pro",
	})

	if message != "" {
		t.Fatalf("unexpected configuration error: %s", message)
	}
	if len(members) != 3 {
		t.Fatalf("expected 3 configured members, got %d", len(members))
	}

	gotProviders := []string{
		members[0].Analyzer.Name(),
		members[1].Analyzer.Name(),
		members[2].Analyzer.Name(),
	}
	wantProviders := []string{
		"openai-council-chair",
		"anthropic-council-contrarian",
		"gemini-council-resource",
	}
	for i := range wantProviders {
		if gotProviders[i] != wantProviders[i] {
			t.Fatalf("provider %d mismatch: got %q want %q", i, gotProviders[i], wantProviders[i])
		}
	}
}

func TestBuildCriticBootstrapUsesDedicatedConfiguredProvider(t *testing.T) {
	bootstrap := buildCriticBootstrap(config.Config{
		CriticProvider:                "openai",
		CriticModel:                   "gpt-5.4",
		OpenAIAPIKey:                  "openai-key",
		OpenAIAPIBaseURL:              "https://api.openai.com/v1",
		OpenAIAnalysisTimeout:         0,
		OpenAIReviewerReasoningEffort: "high",
	}, providers.NewMockAnalysisProvider())

	if bootstrap.Warning != "" {
		t.Fatalf("unexpected warning: %s", bootstrap.Warning)
	}
	if bootstrap.ProviderName != "openai" || bootstrap.ModelName != "gpt-5.4" {
		t.Fatalf("unexpected critic bootstrap: %+v", bootstrap)
	}
	if bootstrap.Analyzer == nil || bootstrap.Analyzer.Name() != "openai" {
		t.Fatalf("expected dedicated openai analyzer, got %+v", bootstrap.Analyzer)
	}
}

func TestBuildCriticBootstrapFallsBackWhenConfiguredProviderUnavailable(t *testing.T) {
	fallback := providers.NewNamedMockAnalysisProvider("fallback-analyzer")
	bootstrap := buildCriticBootstrap(config.Config{
		CriticProvider: "anthropic",
		CriticModel:    "claude-sonnet-4-6",
	}, fallback)

	if bootstrap.Warning == "" {
		t.Fatal("expected fallback warning")
	}
	if bootstrap.Analyzer == nil || bootstrap.Analyzer.Name() != "fallback-analyzer" {
		t.Fatalf("expected fallback analyzer, got %+v", bootstrap.Analyzer)
	}
}

type stubMemorySearcher struct{}

func (stubMemorySearcher) Search(context.Context, memory.SearchRequest) (memory.SearchResult, error) {
	return memory.SearchResult{}, nil
}

func TestBuildMCPHandlerReturnsNilWhenDisabled(t *testing.T) {
	handler := buildMCPHandler(slog.Default(), config.Config{
		AutoLabMCPEnabled: false,
	}, nil, nil, nil, nil)
	if handler != nil {
		t.Fatalf("expected nil MCP handler when disabled, got %#v", handler)
	}
}

func TestBuildMCPHandlerReturnsNilWithoutStore(t *testing.T) {
	handler := buildMCPHandler(slog.Default(), config.Config{
		AutoLabMCPEnabled: true,
	}, nil, stubMemorySearcher{}, nil, nil)
	if handler != nil {
		t.Fatalf("expected nil MCP handler without store, got %#v", handler)
	}
}

func TestBuildMCPHandlerReturnsHandlerWhenEnabled(t *testing.T) {
	signalBus := buildSignalBus(config.Config{AutoLabMCPEnabled: true}, &research.Store{})
	handler := buildMCPHandler(slog.Default(), config.Config{
		AutoLabMCPEnabled:   true,
		AutoLabResearchRoot: t.TempDir(),
	}, &research.Store{}, stubMemorySearcher{}, nil, signalBus)
	if handler == nil {
		t.Fatal("expected MCP handler when enabled")
	}
}

func TestBuildSignalBusHonorsMCPGate(t *testing.T) {
	if bus := buildSignalBus(config.Config{AutoLabMCPEnabled: false}, &research.Store{}); bus != nil {
		t.Fatalf("expected nil signal bus when MCP disabled, got %#v", bus)
	}
	if bus := buildSignalBus(config.Config{AutoLabMCPEnabled: true}, nil); bus != nil {
		t.Fatalf("expected nil signal bus without store, got %#v", bus)
	}
	if bus := buildSignalBus(config.Config{AutoLabMCPEnabled: true}, &research.Store{}); bus == nil {
		t.Fatal("expected signal bus when MCP enabled and store present")
	}
}

func TestBuildMCPHandlerRegistersSignalTools(t *testing.T) {
	handler := buildMCPHandler(slog.Default(), config.Config{
		AutoLabMCPEnabled:   true,
		AutoLabResearchRoot: t.TempDir(),
	}, &research.Store{}, stubMemorySearcher{}, nil, buildSignalBus(config.Config{
		AutoLabMCPEnabled: true,
	}, &research.Store{}))
	if handler == nil {
		t.Fatal("expected handler")
	}

	reqBody, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
	})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	var resp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode tools/list response: %v", err)
	}

	found := make(map[string]bool)
	for _, tool := range resp.Result.Tools {
		found[tool.Name] = true
	}
	for _, name := range []string{
		"autolab_declare_ready_for_review",
		"autolab_declare_blocked",
		"autolab_request_architect_revision",
	} {
		if !found[name] {
			t.Fatalf("expected tool %q in tools/list, got %+v", name, resp.Result.Tools)
		}
	}
}

func TestAppWithoutDBDoesNotMountMCP(t *testing.T) {
	app, err := New(context.Background(), config.Config{
		HTTPAddr:          "127.0.0.1:0",
		AutoLabMCPEnabled: true,
	}, slog.Default())
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/mcp/engineer", nil)
	recorder := httptest.NewRecorder()
	app.server.Handler.ServeHTTP(recorder, req)
	if recorder.Code == http.StatusOK || recorder.Code == http.StatusNoContent {
		t.Fatalf("expected MCP path to be unmounted without DB, got %d", recorder.Code)
	}
}
