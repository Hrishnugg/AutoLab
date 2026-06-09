package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/config"
	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/engineer2"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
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

func TestBuildMemoryEmbeddingProviderUsesGeminiWhenKeyConfigured(t *testing.T) {
	provider, err := buildMemoryEmbeddingProvider(config.Config{
		MemoryEmbeddingProvider:   "gemini",
		MemoryEmbeddingModel:      "gemini-embeddings-2",
		MemoryEmbeddingDimensions: 1536,
		MemoryEmbeddingVersion:    "text-chunk-v1",
		MemoryEmbeddingTimeout:    2 * time.Minute,
		GeminiAPIKey:              "gemini-key",
		GeminiAPIBaseURL:          "https://example.test/v1beta",
	})
	if err != nil {
		t.Fatalf("buildMemoryEmbeddingProvider returned error: %v", err)
	}
	if provider == nil {
		t.Fatal("expected provider")
	}
	identity := provider.Identity()
	if identity.Provider != "gemini" || identity.Model != "gemini-embeddings-2" || identity.Dimensions != 1536 || identity.Version != "text-chunk-v1" {
		t.Fatalf("unexpected identity: %+v", identity)
	}
}

func TestBuildMemoryEmbeddingProviderDisablesGeminiWithoutKey(t *testing.T) {
	provider, err := buildMemoryEmbeddingProvider(config.Config{
		MemoryEmbeddingProvider:   "gemini",
		MemoryEmbeddingModel:      "gemini-embeddings-2",
		MemoryEmbeddingDimensions: 1536,
		MemoryEmbeddingVersion:    "text-chunk-v1",
	})
	if err != nil {
		t.Fatalf("buildMemoryEmbeddingProvider returned error: %v", err)
	}
	if provider != nil {
		t.Fatalf("expected nil provider without key, got %+v", provider.Identity())
	}
}

func TestBuildMemoryEmbeddingProviderAllowsExplicitMock(t *testing.T) {
	provider, err := buildMemoryEmbeddingProvider(config.Config{
		MemoryEmbeddingProvider:   "mock",
		MemoryEmbeddingDimensions: 7,
	})
	if err != nil {
		t.Fatalf("buildMemoryEmbeddingProvider returned error: %v", err)
	}
	if provider == nil {
		t.Fatal("expected provider")
	}
	identity := provider.Identity()
	if identity.Provider != "mock" || identity.Dimensions != 7 {
		t.Fatalf("unexpected identity: %+v", identity)
	}
}

func TestBuildMemoryEmbeddingProviderRejectsUnknownProvider(t *testing.T) {
	_, err := buildMemoryEmbeddingProvider(config.Config{
		MemoryEmbeddingProvider: "bogus",
	})
	if err == nil || !strings.Contains(err.Error(), "MEMORY_EMBEDDING_PROVIDER") {
		t.Fatalf("expected provider error, got %v", err)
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

type stubOpenCodeProcess struct {
	startErr error
	started  bool
	stopped  bool
	baseURL  string
	username string
	password string
}

func (p *stubOpenCodeProcess) Start(context.Context) error {
	p.started = true
	return p.startErr
}

func (p *stubOpenCodeProcess) Stop() error {
	p.stopped = true
	return nil
}

func (p *stubOpenCodeProcess) BaseURL() string {
	if p.baseURL == "" {
		return "http://127.0.0.1:4096"
	}
	return p.baseURL
}

func (p *stubOpenCodeProcess) BasicAuth() (string, string) {
	if p.username == "" {
		p.username = "autolab"
	}
	return p.username, p.password
}

func TestBuildEngineerRuntimeSkipsWhenDisabled(t *testing.T) {
	runtime, err := buildEngineerRuntime(context.Background(), slog.Default(), config.Config{
		EngineerSessionsEnabled: false,
	}, &research.Store{}, critic.NewService(nil, &research.Store{}, providers.NewNamedMockAnalysisProvider("mock")), nil, nil, nil)
	if err != nil {
		t.Fatalf("buildEngineerRuntime returned error: %v", err)
	}
	if runtime != nil {
		t.Fatalf("expected nil runtime when feature disabled, got %+v", runtime)
	}
}

func TestBuildEngineerRuntimeBuildsDependenciesWhenEnabled(t *testing.T) {
	process := &stubOpenCodeProcess{
		baseURL:  "http://127.0.0.1:5050",
		username: "codex",
		password: "secret",
	}

	origProcess := newOpenCodeProcess
	origClient := newOpenCodeClient
	origIngest := newOpenCodeIngest
	origWorkspace := newWorkspaceScaffolder
	origSupervisor := newEngineerSupervisor
	t.Cleanup(func() {
		newOpenCodeProcess = origProcess
		newOpenCodeClient = origClient
		newOpenCodeIngest = origIngest
		newWorkspaceScaffolder = origWorkspace
		newEngineerSupervisor = origSupervisor
	})

	var clientCfg opencode.ClientConfig
	var supervisorDeps engineer2.SupervisorDependencies
	newOpenCodeProcess = func(*slog.Logger, opencode.Config) opencodeProcess { return process }
	newOpenCodeClient = func(cfg opencode.ClientConfig) *opencode.Client {
		clientCfg = cfg
		return &opencode.Client{}
	}
	newOpenCodeIngest = func(*slog.Logger, *research.Store) *opencode.Ingest { return &opencode.Ingest{} }
	newWorkspaceScaffolder = func(_ *slog.Logger, cfg workspace.ScaffolderConfig) *workspace.Scaffolder {
		return workspace.NewScaffolder(slog.Default(), cfg)
	}
	newEngineerSupervisor = func(_ *slog.Logger, deps engineer2.SupervisorDependencies) *engineer2.Supervisor {
		supervisorDeps = deps
		return &engineer2.Supervisor{}
	}

	store := &research.Store{}
	runtime, err := buildEngineerRuntime(context.Background(), slog.Default(), config.Config{
		EngineerSessionsEnabled: true,
		AutoLabResearchRoot:     t.TempDir(),
		AutoLabMCPMountPath:     "/api/v1/mcp/engineer",
		HTTPAddr:                "127.0.0.1:5055",
		OpencodeBinary:          "opencode",
		OpencodeServerHost:      "127.0.0.1",
		OpencodeServerPort:      5050,
		OpencodeServerUsername:  "codex",
		OpencodeServerPassword:  "secret",
		EngineerPlanProvider:    "anthropic",
		EngineerPlanModel:       "claude-haiku",
		EngineerBuildProvider:   "anthropic",
		EngineerBuildModel:      "claude-sonnet",
	}, store, critic.NewService(nil, store, providers.NewNamedMockAnalysisProvider("mock")), mcpserver.NewSignalBus(4), engineer.NewService(nil, store, providers.NewRegistry(providers.NewMockProvider()), nil, engineer.ServiceConfig{DefaultProvider: "local_python"}), nil)
	if err != nil {
		t.Fatalf("buildEngineerRuntime returned error: %v", err)
	}
	if runtime == nil || runtime.opencodeClient == nil || runtime.opencodeIngest == nil || runtime.workspace == nil || runtime.supervisor == nil || runtime.dispatcher == nil {
		t.Fatalf("expected runtime dependencies to be built, got %+v", runtime)
	}
	if !process.started {
		t.Fatal("expected opencode process to start")
	}
	if clientCfg.BaseURL != "http://127.0.0.1:5050" || clientCfg.Username != "codex" || clientCfg.Password != "secret" {
		t.Fatalf("unexpected opencode client config: %+v", clientCfg)
	}
	if supervisorDeps.Critic == nil || supervisorDeps.Ingest == nil || supervisorDeps.Subscriber == nil || supervisorDeps.ResearchRoot == "" {
		t.Fatalf("unexpected supervisor deps: %+v", supervisorDeps)
	}
	if supervisorDeps.LaunchFull == nil {
		t.Fatalf("expected launch_full handler in supervisor deps")
	}
}

func TestBuildEngineerRuntimeReturnsStartupError(t *testing.T) {
	origProcess := newOpenCodeProcess
	t.Cleanup(func() {
		newOpenCodeProcess = origProcess
	})

	newOpenCodeProcess = func(*slog.Logger, opencode.Config) opencodeProcess {
		return &stubOpenCodeProcess{startErr: errors.New("boom")}
	}

	_, err := buildEngineerRuntime(context.Background(), slog.Default(), config.Config{
		EngineerSessionsEnabled: true,
		AutoLabResearchRoot:     t.TempDir(),
		AutoLabMCPMountPath:     "/api/v1/mcp/engineer",
		EngineerPlanProvider:    "anthropic",
		EngineerPlanModel:       "claude-haiku",
		EngineerBuildProvider:   "anthropic",
		EngineerBuildModel:      "claude-sonnet",
	}, &research.Store{}, critic.NewService(nil, &research.Store{}, providers.NewNamedMockAnalysisProvider("mock")), mcpserver.NewSignalBus(4), engineer.NewService(nil, &research.Store{}, providers.NewRegistry(providers.NewMockProvider()), nil, engineer.ServiceConfig{DefaultProvider: "local_python"}), nil)
	if err == nil || !strings.Contains(err.Error(), "start opencode supervisor") {
		t.Fatalf("expected startup error, got %v", err)
	}
}
