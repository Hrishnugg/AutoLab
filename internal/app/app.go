package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/Hrishnugg/AutoLab/internal/council"
	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Hrishnugg/AutoLab/internal/api"
	"github.com/Hrishnugg/AutoLab/internal/automation"
	"github.com/Hrishnugg/AutoLab/internal/config"
	"github.com/Hrishnugg/AutoLab/internal/discoverymesh"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	githubsource "github.com/Hrishnugg/AutoLab/internal/discoverysources/github"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/huggingface"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/openalex"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/paperswithcode"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/releasefeeds"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/semanticscholar"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/socialnews"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/websearch"
	"github.com/Hrishnugg/AutoLab/internal/embeddings"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/engineer2"
	"github.com/Hrishnugg/AutoLab/internal/fulltext"
	"github.com/Hrishnugg/AutoLab/internal/httpserver"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/ingest/arxiv"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/live"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/postgres"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/reviewer"
	"github.com/Hrishnugg/AutoLab/internal/scout"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
	"github.com/Hrishnugg/AutoLab/internal/taste"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type App struct {
	cfg             config.Config
	logger          *slog.Logger
	db              *pgxpool.Pool
	server          *http.Server
	critic          *critic.Service
	engineerSignals *mcpserver.SignalBus
	engineerRuntime *engineerRuntime
	backgroundJobs  []func(context.Context)
}

type opencodeProcess interface {
	Start(ctx context.Context) error
	Stop() error
	BaseURL() string
	BasicAuth() (string, string)
}

type engineerRuntime struct {
	opencodeSupervisor opencodeProcess
	opencodeClient     *opencode.Client
	opencodeIngest     *opencode.Ingest
	workspace          engineer2.WorkspaceManager
	supervisor         *engineer2.Supervisor
	dispatcher         *engineer2.Dispatcher
}

func (r *engineerRuntime) Stop(ctx context.Context) error {
	if r == nil {
		return nil
	}
	var firstErr error
	if r.dispatcher != nil {
		if err := r.dispatcher.Stop(ctx); err != nil {
			firstErr = err
		}
	}
	if r.opencodeSupervisor != nil {
		if err := r.opencodeSupervisor.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

var (
	newOpenCodeProcess = func(logger *slog.Logger, cfg opencode.Config) opencodeProcess {
		return opencode.NewSupervisor(logger, cfg)
	}
	newOpenCodeClient = func(cfg opencode.ClientConfig) *opencode.Client {
		return opencode.NewClient(cfg)
	}
	newOpenCodeIngest = func(logger *slog.Logger, store *research.Store) *opencode.Ingest {
		return opencode.NewIngest(logger, store)
	}
	newWorkspaceScaffolder = func(logger *slog.Logger, cfg workspace.ScaffolderConfig) *workspace.Scaffolder {
		return workspace.NewScaffolder(logger, cfg)
	}
	newEngineerSupervisor = func(logger *slog.Logger, deps engineer2.SupervisorDependencies) *engineer2.Supervisor {
		return engineer2.NewSupervisor(logger, deps)
	}
)

func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*App, error) {
	var db *pgxpool.Pool
	if cfg.DatabaseURL != "" {
		pool, err := postgres.Open(ctx, cfg.DatabaseURL, postgres.PoolOptions{
			MaxConns: int32(cfg.DBMaxConns),
			MinConns: int32(cfg.DBMinConns),
		})
		if err != nil {
			return nil, err
		}
		db = pool
	}

	var arxivSyncer ingest.ArxivSyncer
	var fullTextHydrator fulltext.Hydrator
	var researchStore *research.Store
	var discoveryMesh discoverymesh.Planner
	var discoverySourceSyncer discoverysources.DefaultSyncer
	var scoutRunner scout.Runner
	var architectRunner architect.Runner
	var reviewerRunner reviewer.Runner
	var criticService *critic.Service
	var councilRunner council.Runner
	var strategicRunner strategic.Runner
	var strategicScheduler strategic.Scheduler
	var engineerDispatcher engineer.Dispatcher
	var engineerSyncer engineer.Syncer
	var engineerReader engineer.Reader
	var engineerController engineer.Controller
	var engineerService *engineer.Service
	var chroniclerRunner chronicler.Runner
	var manifestRebuilder manifests.Rebuilder
	var memoryEmbedder memory.Embedder
	var memorySearcher memory.Searcher
	var tasteBacktester taste.Backtester
	var tasteComparator taste.Comparator
	var tasteConvergenceRunner taste.ConvergenceRunner
	var tasteInternalConsistencyRunner taste.InternalConsistencyRunner
	var tasteOutcomeBackfiller taste.OutcomeBackfiller
	var tasteRollupRefresher taste.RollupRefresher
	var jobManager *jobs.Manager
	var artifactStore *storage.LocalStore
	var engineerSignals *mcpserver.SignalBus
	var engineerRuntime *engineerRuntime
	liveBroker := live.NewBroker()
	liveBroker.SetDropHandler(func(subscriberID uint64, dropped uint64) {
		logger.Debug("live broker dropped event",
			"subscriber_id", subscriberID,
			"dropped_total_for_subscriber", dropped,
		)
	})
	backgroundJobs := make([]func(context.Context), 0)
	if db != nil {
		researchStore = research.NewStore(db).WithLiveBroker(liveBroker)
		artifactStore = storage.NewLocalStore(cfg.ArtifactsDir)
		analysisProviders := []providers.AnalysisProvider{
			providers.NewMockAnalysisProvider(),
		}
		if cfg.OpenAIAPIKey != "" {
			analysisProviders = append(analysisProviders, providers.NewOpenAIAnalysisProvider(
				cfg.OpenAIAPIKey,
				cfg.OpenAIAPIBaseURL,
				cfg.OpenAIAnalysisModel,
				cfg.OpenAIAnalysisTimeout,
				providers.OpenAIAnalysisPolicy{
					ScoutReasoningEffort:     cfg.OpenAIScoutReasoningEffort,
					ArchitectReasoningEffort: cfg.OpenAIArchitectReasoningEffort,
					ReviewerReasoningEffort:  cfg.OpenAIReviewerReasoningEffort,
				},
			))
		}
		if cfg.AnthropicAPIKey != "" {
			analysisProviders = append(analysisProviders, providers.NewAnthropicAnalysisProvider(
				cfg.AnthropicAPIKey,
				cfg.AnthropicAPIBaseURL,
				cfg.AnthropicCouncilModel,
				cfg.AnthropicAnalysisTimeout,
				providers.AnthropicAnalysisPolicy{
					ThinkingType:   cfg.AnthropicCouncilThinkingType,
					ThinkingEffort: cfg.AnthropicCouncilThinkingEffort,
					ThinkingBudget: cfg.AnthropicCouncilThinkingBudget,
				},
			))
		}
		if cfg.GeminiAPIKey != "" {
			analysisProviders = append(analysisProviders, providers.NewGeminiAnalysisProvider(
				cfg.GeminiAPIKey,
				cfg.GeminiAPIBaseURL,
				cfg.GeminiCouncilModel,
				cfg.GeminiAnalysisTimeout,
				providers.GeminiAnalysisPolicy{
					ThinkingLevel:  cfg.GeminiCouncilThinkingLevel,
					ThinkingBudget: cfg.GeminiCouncilThinkingBudget,
				},
			))
		}
		if cfg.DeepSeekAPIKey != "" {
			analysisProviders = append(analysisProviders, providers.NewDeepSeekAnalysisProvider(
				cfg.DeepSeekAPIKey,
				cfg.DeepSeekAPIBaseURL,
				cfg.DeepSeekStrategicModel,
				cfg.DeepSeekAnalysisTimeout,
				providers.OpenAIAnalysisPolicy{
					ReviewerReasoningEffort: cfg.OpenAIReviewerReasoningEffort,
				},
			))
		}
		if cfg.KimiAPIKey != "" {
			analysisProviders = append(analysisProviders, providers.NewKimiAnalysisProvider(
				cfg.KimiAPIKey,
				cfg.KimiAPIBaseURL,
				cfg.KimiStrategicModel,
				cfg.KimiAnalysisTimeout,
				providers.OpenAIAnalysisPolicy{
					ReviewerReasoningEffort: cfg.OpenAIReviewerReasoningEffort,
				},
			))
		}
		analysisRegistry := providers.NewAnalysisRegistry(analysisProviders...)
		providerRegistry := providers.NewRegistry(
			providers.NewMockProvider(),
			providers.NewLocalPythonProvider(cfg.LocalPythonBin, cfg.LocalExecTimeout),
			providers.NewModalProviderWithRunStateStore(providers.ModalConfig{
				TokenID:     cfg.ModalTokenID,
				TokenSecret: cfg.ModalTokenSecret,
				Environment: cfg.ModalEnvironment,
				AppName:     cfg.ModalAppName,
				BaseImage:   cfg.ModalBaseImage,
				CPU:         cfg.ModalCPU,
				MemoryMiB:   cfg.ModalMemoryMiB,
			}, researchStore),
		)
		analysisProvider, err := analysisRegistry.Get(cfg.DefaultAnalysisProvider)
		if err != nil {
			return nil, err
		}
		criticBootstrap := buildCriticBootstrap(cfg, analysisProvider)
		if criticBootstrap.Warning != "" && logger != nil {
			logger.Warn("critic provider bootstrap fallback",
				"warning", criticBootstrap.Warning,
				"configured_provider", cfg.CriticProvider,
				"configured_model", cfg.CriticModel,
				"fallback_provider", criticBootstrap.Analyzer.Name(),
			)
		}
		criticService = critic.NewService(logger, researchStore, criticBootstrap.Analyzer)
		arxivClient := arxiv.NewClient(cfg.ArxivAPIURL, cfg.ArxivHTTPTimeout)
		arxivSyncer = ingest.NewService(
			logger,
			arxivClient,
			researchStore,
			cfg.ArxivCategories,
			cfg.ArxivMaxResults,
		)
		fullTextService := fulltext.NewService(
			logger,
			researchStore,
			artifactStore,
			cfg.PDFHTTPTimeout,
			cfg.PDFMaxBytes,
		)
		memoryVectorizer, err := buildMemoryEmbeddingProvider(cfg)
		if err != nil {
			return nil, err
		}
		if memoryVectorizer != nil {
			memoryService := memory.NewService(researchStore, memoryVectorizer)
			memoryEmbedder = memoryService
			memorySearcher = memoryService
		} else if logger != nil {
			logger.Warn("memory embedding provider disabled",
				"provider", cfg.MemoryEmbeddingProvider,
				"model", cfg.MemoryEmbeddingModel,
				"reason", "GEMINI_API_KEY not configured",
			)
		}
		tasteScheduler := taste.NewPersistedScheduler(researchStore)
		tasteService := taste.NewService(
			logger,
			researchStore,
			artifactStore,
			analysisRegistry,
			cfg.DefaultAnalysisProvider,
			openalex.NewClient(cfg.OpenAlexAPIURL, cfg.OpenAlexHTTPTimeout),
			taste.Config{
				DefaultTopicShards:            cfg.DiscoveryTopicShards,
				BacktestSampleLimit:           cfg.TasteBacktestSampleLimit,
				HighScoreThreshold:            cfg.TasteHighThreshold,
				HighConfidenceThreshold:       cfg.TasteHighConfidenceThreshold,
				HighOutcomeThreshold:          cfg.TasteOutcomeHighThreshold,
				ConvergenceWindowDays:         cfg.TasteConvergenceWindowDays,
				ConvergenceMinMatches:         cfg.TasteConvergenceMinMatches,
				InternalConsistencyWindowDays: cfg.TasteInternalConsistencyDays,
			},
		).WithScheduler(tasteScheduler)
		tasteBacktester = tasteService
		tasteComparator = tasteService
		tasteConvergenceRunner = tasteService
		tasteInternalConsistencyRunner = tasteService
		tasteOutcomeBackfiller = tasteService
		tasteRollupRefresher = tasteService
		manifestService := manifests.NewService(logger, researchStore, artifactStore, analysisProvider, memorySearcher)
		manifestRebuilder = manifestService
		manifestRefresher := manifests.NewPersistedRefresher(researchStore)
		architectScheduler := architect.NewPersistedScheduler(researchStore)
		strategicScheduler = strategic.NewPersistedScheduler(researchStore)
		fullTextHydrator = fullTextService.WithManifestRefresher(manifestRefresher)
		scoutService := scout.NewService(logger, researchStore, analysisProvider).WithManifestRefresher(manifestRefresher)
		scoutRunner = scoutService
		architectRunner = architect.NewService(logger, researchStore, analysisProvider).WithManifestRefresher(manifestRefresher).WithStrategicScheduler(strategicScheduler).WithScheduler(architectScheduler).WithContextBuilder(manifestService)
		reviewerRunner = reviewer.NewService(logger, researchStore, analysisProvider).WithManifestRefresher(manifestRefresher).WithContextBuilder(manifestService).WithArchitectScheduler(architectScheduler)
		councilRunner = newCouncilService(logger, researchStore, cfg).WithManifestRefresher(manifestRefresher).WithContextBuilder(manifestService).WithArchitectScheduler(architectScheduler)
		strategicRunner = newStrategicService(logger, researchStore, cfg).WithManifestRefresher(manifestRefresher).WithContextBuilder(manifestService).WithTasteScheduler(tasteScheduler)
		engineerService = engineer.NewService(logger, researchStore, providerRegistry, artifactStore, engineer.ServiceConfig{
			WorkspacesDir:                cfg.WorkspacesDir,
			DefaultProvider:              cfg.DefaultComputeProvider,
			DefaultModalBaseImage:        cfg.ModalBaseImage,
			DefaultNetworkPolicy:         engineer.NetworkPolicyRestricted,
			LocalExecTimeout:             cfg.LocalExecTimeout,
			LocalPromotionMaxRuntime:     cfg.LocalPromotionMaxRuntime,
			LocalPromotionMaxBudgetCents: cfg.LocalPromotionMaxBudgetCents,
			LocalCapabilityOverride: engineer.LocalCapabilityOverride{
				AutoDetect:     cfg.LocalCapabilityAutoDetect,
				AutoDetectSet:  cfg.LocalCapabilityAutoDetectSet,
				MaxCPU:         cfg.LocalCapabilityMaxCPU,
				MaxMemoryMiB:   cfg.LocalCapabilityMaxMemoryMiB,
				GPUClasses:     cfg.LocalCapabilityGPUClasses,
				GPUClassesSet:  cfg.LocalCapabilityGPUClassesSet,
				MaxRuntime:     cfg.LocalCapabilityMaxRuntime,
				MaxBudgetCents: cfg.LocalCapabilityMaxBudgetCents,
			},
		})
		engineerService = engineerService.WithManifestRefresher(manifestRefresher).WithStrategicScheduler(strategicScheduler).WithArchitectScheduler(architectScheduler).WithTasteScheduler(tasteScheduler)
		engineerDispatcher = engineerService
		engineerSyncer = engineerService
		engineerReader = engineerService
		engineerController = engineerService
		chroniclerService := chronicler.NewService(logger, researchStore, artifactStore).WithManifestRefresher(manifestRefresher).WithTasteScheduler(tasteScheduler).WithStrategicScheduler(strategicScheduler).WithArchitectScheduler(architectScheduler)
		if reportComposer, ok := analysisProvider.(providers.ReportComposer); ok {
			chroniclerService = chroniclerService.WithReportComposer(reportComposer)
		}
		chroniclerRunner = chroniclerService
		discoverySourceService := buildDiscoverySourceSyncer(logger, researchStore, cfg)
		if discoverySourceService != nil {
			discoverySourceSyncer = discoverySourceService
			meshService := discoverymesh.NewService(logger, researchStore, discoverySourceService, scoutService, analysisProvider, fullTextHydrator, discoverymesh.Config{}).WithManifestRefresher(manifestRefresher)
			discoveryMesh = meshService
			if err := meshService.RequeueRunningTasks(ctx); err != nil && logger != nil {
				logger.Error("requeue running discovery mesh tasks", "error", err)
			}
		}
		jobManager = jobs.NewManager(logger, researchStore).WithLiveBroker(liveBroker)
		if scoutRunner != nil {
			jobManager.Register("scout", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request scout.RunRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return scoutRunner.Run(ctx, request)
			})
		}
		if discoverySourceSyncer != nil {
			jobManager.Register("discovery_sync", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request struct {
					Source     string   `json:"source"`
					Query      string   `json:"query"`
					Topics     []string `json:"topics"`
					TopicShard string   `json:"topic_shard"`
					MaxResults int      `json:"max_results"`
				}
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				if strings.TrimSpace(request.Source) != "" {
					return discoverySourceSyncer.SyncSource(ctx, strings.TrimSpace(request.Source), discoverysources.DiscoverRequest{
						Query:      strings.TrimSpace(request.Query),
						Topics:     request.Topics,
						TopicShard: strings.TrimSpace(request.TopicShard),
						MaxResults: request.MaxResults,
					})
				}
				return discoverySourceSyncer.SyncDefaults(ctx)
			})
			jobManager.Register("web_discovery", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request struct {
					Source     string `json:"source"`
					Query      string `json:"query"`
					TopicShard string `json:"topic_shard"`
					MaxResults int    `json:"max_results"`
				}
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				if strings.TrimSpace(request.Source) != "" {
					return discoverySourceSyncer.SyncSource(ctx, strings.TrimSpace(request.Source), discoverysources.DiscoverRequest{
						Query:      strings.TrimSpace(request.Query),
						TopicShard: strings.TrimSpace(request.TopicShard),
						MaxResults: request.MaxResults,
						RunMode:    "interactive_web",
					})
				}
				return discoverySourceSyncer.SyncWebDefaults(ctx)
			})
		}
		if discoveryMesh != nil {
			for _, kind := range []string{"scout_source_scan", "scout_corroborate", "scout_hydrate", "scout_merge"} {
				jobManager.Register(kind, func(ctx context.Context, payload json.RawMessage) (any, error) {
					return discoveryMesh.ExecuteWorkflowTask(ctx)
				})
			}
		}
		if architectRunner != nil {
			jobManager.Register("architect", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request architect.RunRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return architectRunner.Run(ctx, request)
			})
			jobManager.Register("architect_thread_plan", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request architect.RunRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				request.Mode = architect.RunModeThreadPlan
				return architectRunner.Run(ctx, request)
			})
		}
		if strategicRunner != nil {
			jobManager.Register("strategic_council", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request strategic.RunRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return strategicRunner.Run(ctx, request)
			})
		}
		if reviewerRunner != nil {
			jobManager.Register("review", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request reviewer.RunRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return reviewerRunner.Run(ctx, request)
			})
		}
		if councilRunner != nil {
			jobManager.Register("council", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request council.RunRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return councilRunner.Run(ctx, request)
			})
		}
		if manifestRebuilder != nil {
			jobManager.Register("manifest_refresh", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request manifests.RebuildRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return manifestRebuilder.Rebuild(ctx, request)
			})
		}
		if tasteBacktester != nil {
			jobManager.Register("taste_backtest", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request taste.BacktestRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return tasteBacktester.RunBacktest(ctx, request)
			})
		}
		if tasteComparator != nil {
			jobManager.Register("taste_compare", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request taste.ComparisonRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return tasteComparator.RunComparison(ctx, request)
			})
		}
		if tasteConvergenceRunner != nil {
			jobManager.Register("taste_convergence", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request taste.ConvergenceRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return tasteConvergenceRunner.RunConvergence(ctx, request)
			})
		}
		if tasteInternalConsistencyRunner != nil {
			jobManager.Register("taste_internal_consistency", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request taste.InternalConsistencyRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return tasteInternalConsistencyRunner.RunInternalConsistency(ctx, request)
			})
		}
		if tasteOutcomeBackfiller != nil {
			jobManager.Register("taste_outcome_backfill", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request taste.OutcomeBackfillRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return tasteOutcomeBackfiller.RunOutcomeBackfill(ctx, request)
			})
		}
		if tasteRollupRefresher != nil {
			jobManager.Register("taste_rollup_refresh", func(ctx context.Context, payload json.RawMessage) (any, error) {
				var request taste.RollupRefreshRequest
				if len(payload) > 0 {
					if err := json.Unmarshal(payload, &request); err != nil {
						return nil, err
					}
				}
				return tasteRollupRefresher.RefreshRollups(ctx, request)
			})
		}
		engineerSignals = buildSignalBus(cfg, researchStore)
		var runtimeErr error
		engineerRuntime, runtimeErr = buildEngineerRuntime(ctx, logger, cfg, researchStore, criticService, engineerSignals, engineerService, artifactStore)
		if runtimeErr != nil {
			return nil, runtimeErr
		}
		if engineerRuntime != nil && engineerRuntime.dispatcher != nil {
			engineerService.WithPostRunCritic(engineerRuntime.dispatcher.HandlePostRun)
		}
		backgroundJobs = append(backgroundJobs, jobManager.Run)
		if cfg.EnableBackgroundJobs {
			var engineer2Dispatcher engineer.Dispatcher
			if engineerRuntime != nil {
				engineer2Dispatcher = engineerRuntime.dispatcher
			}
			discoveryLoop := automation.NewDiscoveryLoop(
				logger,
				arxivSyncer,
				discoverySourceSyncer,
				discoveryMesh,
				scoutRunner,
				architectRunner,
				reviewerRunner,
				councilRunner,
				engineerDispatcher,
				engineer2Dispatcher,
				engineerSyncer,
				chroniclerRunner,
				manifestRebuilder,
				memoryEmbedder,
				cfg.DiscoveryInterval,
				cfg.WebDiscoveryInterval,
				cfg.DiscoveryRunOnStartup,
				cfg.ScoutRunLimit,
				cfg.ArchitectRunLimit,
				cfg.ReviewRunLimit,
				cfg.CouncilRunLimit,
				cfg.EngineerDispatchLimit,
				cfg.EngineerSyncLimit,
				cfg.MemoryEmbedLimit,
			)
			backgroundJobs = append(backgroundJobs, discoveryLoop.Run)
			if tasteConvergenceRunner != nil {
				backgroundJobs = append(backgroundJobs, func(ctx context.Context) {
					ticker := time.NewTicker(cfg.TasteConvergenceInterval)
					defer ticker.Stop()
					for {
						select {
						case <-ctx.Done():
							return
						case <-ticker.C:
							if err := tasteScheduler.ScheduleConvergence(ctx, taste.ConvergenceRequest{
								SinceDays:     cfg.TasteConvergenceWindowDays,
								MinScore:      cfg.TasteHighThreshold,
								MinConfidence: cfg.TasteHighConfidenceThreshold,
							}); err != nil && logger != nil && ctx.Err() == nil {
								logger.Error("schedule daily taste convergence", "error", err)
							}
						}
					}
				})
			}
			if tasteOutcomeBackfiller != nil {
				backgroundJobs = append(backgroundJobs, func(ctx context.Context) {
					ticker := time.NewTicker(cfg.TasteOutcomeBackfillInterval)
					defer ticker.Stop()
					for {
						select {
						case <-ctx.Done():
							return
						case <-ticker.C:
							if err := tasteScheduler.ScheduleOutcomeBackfill(ctx, taste.OutcomeBackfillRequest{}); err != nil && logger != nil && ctx.Err() == nil {
								logger.Error("schedule daily taste outcome backfill", "error", err)
							}
						}
					}
				})
			}
			if strategicScheduler != nil {
				backgroundJobs = append(backgroundJobs, func(ctx context.Context) {
					ticker := time.NewTicker(cfg.StrategicCouncilInterval)
					defer ticker.Stop()
					for {
						select {
						case <-ctx.Done():
							return
						case <-ticker.C:
							if err := strategicScheduler.Schedule(ctx, strategic.RunRequest{
								Limit:       cfg.StrategicCouncilLimit,
								TriggerKind: "background",
							}); err != nil && logger != nil && ctx.Err() == nil {
								logger.Error("schedule strategic council run", "error", err)
							}
						}
					}
				})
			}
		}
	}

	handler := api.NewHandler(logger, func(ctx context.Context) error {
		return postgres.Ready(ctx, db)
	}, db, arxivSyncer, discoverySourceSyncer, discoveryMesh, fullTextHydrator, researchStore, scoutRunner, architectRunner, reviewerRunner, councilRunner, strategicRunner, engineerDispatcher, engineerSyncer, engineerReader, engineerController, chroniclerRunner, manifestRebuilder, memoryEmbedder, memorySearcher, tasteBacktester, tasteConvergenceRunner, tasteInternalConsistencyRunner, jobManager).
		WithArtifactStore(artifactStore).
		WithLiveBroker(liveBroker).
		WithCriticReviseRateAlert(cfg.CriticReviseRateAlert)

	// Invalidate the overview cache the moment a relevant broker event fires;
	// without this, the dashboard serves up to 15s-stale data after a pipeline
	// transition even though clients already invalidated their React Query
	// cache via the live WebSocket.
	handler.StartOverviewCacheInvalidator(ctx, liveBroker)

	mcpHandler := buildMCPHandler(logger, cfg, researchStore, memorySearcher, artifactStore, engineerSignals)

	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpserver.NewRouterWithOptions(handler, httpserver.RouterOptions{
			Timeout:      cfg.HTTPRequestTimeout,
			AdminToken:   cfg.OperatorAdminToken,
			MCPHandler:   mcpHandler,
			MCPMountPath: cfg.AutoLabMCPMountPath,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	return &App{
		cfg:             cfg,
		logger:          logger,
		db:              db,
		server:          server,
		critic:          criticService,
		engineerSignals: engineerSignals,
		engineerRuntime: engineerRuntime,
		backgroundJobs:  backgroundJobs,
	}, nil
}

type criticBootstrap struct {
	Analyzer     providers.AnalysisProvider
	ProviderName string
	ModelName    string
	Warning      string
}

func buildMCPHandler(
	logger *slog.Logger,
	cfg config.Config,
	store *research.Store,
	searcher memory.Searcher,
	artifactStore *storage.LocalStore,
	signalBus *mcpserver.SignalBus,
) http.Handler {
	if !cfg.AutoLabMCPEnabled || store == nil || searcher == nil {
		return nil
	}

	srv := mcpserver.New(logger, mcpserver.Options{
		Name:    "autolab-engineer",
		Version: "1.0.0",
	})
	readOnly := mcpserver.NewReadOnlyHandlers(logger, store, searcher, artifactStore, cfg.AutoLabResearchRoot)
	readOnly.RegisterOn(srv)
	if signalBus != nil {
		signals := mcpserver.NewSignalHandlers(logger, store, signalBus)
		signals.RegisterOn(srv)
	}
	return srv.HTTPHandler()
}

func buildMemoryEmbeddingProvider(cfg config.Config) (embeddings.Provider, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.MemoryEmbeddingProvider)) {
	case "", "gemini":
		if strings.TrimSpace(cfg.GeminiAPIKey) == "" {
			return nil, nil
		}
		return providers.NewGeminiEmbeddingProvider(
			cfg.GeminiAPIKey,
			cfg.GeminiAPIBaseURL,
			cfg.MemoryEmbeddingModel,
			cfg.MemoryEmbeddingDimensions,
			cfg.MemoryEmbeddingTimeout,
			cfg.MemoryEmbeddingVersion,
		), nil
	case "mock":
		return embeddings.NewMockProvider(cfg.MemoryEmbeddingDimensions), nil
	default:
		return nil, fmt.Errorf("unsupported MEMORY_EMBEDDING_PROVIDER %q", cfg.MemoryEmbeddingProvider)
	}
}

func buildSignalBus(cfg config.Config, store *research.Store) *mcpserver.SignalBus {
	if !cfg.AutoLabMCPEnabled || store == nil {
		return nil
	}
	return mcpserver.NewSignalBus(8)
}

func buildEngineerRuntime(
	ctx context.Context,
	logger *slog.Logger,
	cfg config.Config,
	store *research.Store,
	criticService *critic.Service,
	signalBus *mcpserver.SignalBus,
	engineerService *engineer.Service,
	artifactStore *storage.LocalStore,
) (*engineerRuntime, error) {
	if !cfg.EngineerSessionsEnabled || store == nil {
		return nil, nil
	}
	if criticService == nil {
		return nil, fmt.Errorf("engineer runtime requires a critic service")
	}
	if signalBus == nil {
		return nil, fmt.Errorf("engineer runtime requires the MCP signal bus")
	}
	if engineerService == nil {
		return nil, fmt.Errorf("engineer runtime requires the v1 engineer launch service")
	}

	process := newOpenCodeProcess(logger, opencode.Config{
		Binary:       cfg.OpencodeBinary,
		Host:         cfg.OpencodeServerHost,
		Port:         cfg.OpencodeServerPort,
		Username:     cfg.OpencodeServerUsername,
		Password:     cfg.OpencodeServerPassword,
		ReadyTimeout: 30 * time.Second,
	})
	if err := process.Start(ctx); err != nil {
		return nil, fmt.Errorf("start opencode supervisor: %w", err)
	}

	username, password := process.BasicAuth()
	client := newOpenCodeClient(opencode.ClientConfig{
		BaseURL:  process.BaseURL(),
		Username: username,
		Password: password,
	})
	ingest := newOpenCodeIngest(logger, store)
	scaffolder := newWorkspaceScaffolder(logger, workspace.ScaffolderConfig{
		ResearchRoot: cfg.AutoLabResearchRoot,
	})
	workspaceManager := engineer2.NewHydratingWorkspaceManager(scaffolder, store, artifactStore, workspace.GitRepoCloner{GitBinary: "git"}, engineer2.HydratingWorkspaceManagerConfig{
		EnsureVenv: false,
	})
	supervisor := newEngineerSupervisor(logger, engineer2.SupervisorDependencies{
		Logger:             logger,
		Subscriber:         engineer2.NewEventSubscriber(client),
		Ingest:             ingest,
		Critic:             criticService,
		LaunchFull:         engineerLaunchFullHandler{service: engineerService},
		ResearchRoot:       cfg.AutoLabResearchRoot,
		DiskSampleInterval: 15 * time.Second,
	})
	dispatcher := engineer2.NewDispatcher(engineer2.DispatcherDependencies{
		Logger:         logger,
		Store:          store,
		Audit:          store,
		Workspace:      workspaceManager,
		ArtifactReader: artifactStore,
		RepoCloner:     workspace.GitRepoCloner{GitBinary: "git"},
		Client:         client,
		Signals:        signalBus,
		Supervisor:     supervisor,
		Config: engineer2.DispatcherConfig{
			ResearchRoot:                 cfg.AutoLabResearchRoot,
			MCPBaseURL:                   engineerMCPBaseURL(cfg),
			OpenCodeVersion:              cfg.OpencodeVersionPin,
			EngineerPlanProvider:         cfg.EngineerPlanProvider,
			EngineerPlanModel:            cfg.EngineerPlanModel,
			EngineerBuildProvider:        cfg.EngineerBuildProvider,
			EngineerBuildModel:           cfg.EngineerBuildModel,
			EngineerIterationCap:         cfg.EngineerIterationCap,
			EngineerTurnsPerIteration:    cfg.EngineerTurnsPerIteration,
			EngineerTokensPerIteration:   cfg.EngineerTokensPerIteration,
			EngineerDollarsPerExperiment: cfg.EngineerDollarsPerExperimentCents,
			EngineerSessionTimeout:       cfg.EngineerSessionTimeout,
			EngineerDiskHardQuotaMB:      cfg.EngineerDiskHardQuotaMB,
			EngineerTotalTurnsCap:        cfg.EngineerIterationCap * cfg.EngineerTurnsPerIteration,
			EngineerTotalCostCents:       cfg.EngineerDollarsPerExperimentCents,
		},
	})

	return &engineerRuntime{
		opencodeSupervisor: process,
		opencodeClient:     client,
		opencodeIngest:     ingest,
		workspace:          workspaceManager,
		supervisor:         supervisor,
		dispatcher:         dispatcher,
	}, nil
}

type engineerLaunchFullHandler struct {
	service *engineer.Service
}

func (h engineerLaunchFullHandler) HandleLaunchFull(ctx context.Context, req engineer2.LaunchFullRequest) error {
	if h.service == nil {
		return fmt.Errorf("engineer launch service not configured")
	}
	_, err := h.service.LaunchReviewedWorkspace(ctx, engineer.ReviewedWorkspaceLaunchInput{
		ExperimentID:     req.ExperimentID,
		ProposalID:       req.ProposalID,
		ThreadID:         req.ThreadID,
		AuthoringRunID:   req.AuthoringRunID,
		SessionID:        req.SessionID,
		WorkspaceRoot:    req.WorkspaceRoot,
		ReviewedGitSHA:   req.ReviewedGitSHA,
		IterationNumber:  req.IterationNumber,
		ReviewID:         req.ReviewID,
		WorkflowRunID:    req.WorkflowRunID,
		Verdict:          req.Verdict,
		Summary:          req.Summary,
		Confidence:       req.Confidence,
		NextSteps:        req.NextSteps,
		ReadySummary:     req.ReadySummary,
		AdditionalFields: req.AdditionalFields,
	})
	return err
}

func engineerMCPBaseURL(cfg config.Config) string {
	addr := strings.TrimSpace(cfg.HTTPAddr)
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	if strings.HasPrefix(addr, "0.0.0.0:") {
		addr = "127.0.0.1:" + strings.TrimPrefix(addr, "0.0.0.0:")
	}
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	return strings.TrimRight(addr, "/") + "/" + strings.TrimLeft(strings.TrimSpace(cfg.AutoLabMCPMountPath), "/")
}

func buildCriticBootstrap(cfg config.Config, fallback providers.AnalysisProvider) criticBootstrap {
	if fallback == nil {
		fallback = providers.NewMockAnalysisProvider()
	}

	providerName := strings.TrimSpace(cfg.CriticProvider)
	if providerName == "" {
		providerName = strings.TrimSpace(cfg.DefaultAnalysisProvider)
	}
	if providerName == "" {
		providerName = fallback.Name()
	}

	fallbackBootstrap := func(warning string) criticBootstrap {
		modelName := strings.TrimSpace(cfg.CriticModel)
		if modelName == "" {
			modelName = fallback.Name()
		}
		return criticBootstrap{
			Analyzer:     fallback,
			ProviderName: fallback.Name(),
			ModelName:    modelName,
			Warning:      warning,
		}
	}

	switch providerName {
	case "mock":
		modelName := strings.TrimSpace(cfg.CriticModel)
		if modelName == "" {
			modelName = "mock-critic-v1"
		}
		analyzer := providers.NewNamedMockAnalysisProvider("mock")
		return criticBootstrap{Analyzer: analyzer, ProviderName: analyzer.Name(), ModelName: modelName}
	case "openai":
		if strings.TrimSpace(cfg.OpenAIAPIKey) == "" {
			return fallbackBootstrap("critic provider openai could not be built: missing OPENAI_API_KEY")
		}
		modelName := strings.TrimSpace(cfg.CriticModel)
		if modelName == "" {
			modelName = strings.TrimSpace(cfg.OpenAIAnalysisModel)
		}
		analyzer := providers.NewOpenAIAnalysisProvider(
			cfg.OpenAIAPIKey,
			cfg.OpenAIAPIBaseURL,
			modelName,
			cfg.OpenAIAnalysisTimeout,
			providers.OpenAIAnalysisPolicy{ReviewerReasoningEffort: cfg.OpenAIReviewerReasoningEffort},
		)
		return criticBootstrap{Analyzer: analyzer, ProviderName: analyzer.Name(), ModelName: modelName}
	case "anthropic":
		if strings.TrimSpace(cfg.AnthropicAPIKey) == "" {
			return fallbackBootstrap("critic provider anthropic could not be built: missing ANTHROPIC_API_KEY")
		}
		modelName := strings.TrimSpace(cfg.CriticModel)
		if modelName == "" {
			modelName = strings.TrimSpace(cfg.AnthropicCouncilModel)
		}
		analyzer := providers.NewAnthropicAnalysisProvider(
			cfg.AnthropicAPIKey,
			cfg.AnthropicAPIBaseURL,
			modelName,
			cfg.AnthropicAnalysisTimeout,
			providers.AnthropicAnalysisPolicy{
				ThinkingType:   cfg.AnthropicCouncilThinkingType,
				ThinkingEffort: cfg.AnthropicCouncilThinkingEffort,
				ThinkingBudget: cfg.AnthropicCouncilThinkingBudget,
			},
		)
		return criticBootstrap{Analyzer: analyzer, ProviderName: analyzer.Name(), ModelName: modelName}
	case "gemini":
		if strings.TrimSpace(cfg.GeminiAPIKey) == "" {
			return fallbackBootstrap("critic provider gemini could not be built: missing GEMINI_API_KEY")
		}
		modelName := strings.TrimSpace(cfg.CriticModel)
		if modelName == "" {
			modelName = strings.TrimSpace(cfg.GeminiCouncilModel)
		}
		analyzer := providers.NewGeminiAnalysisProvider(
			cfg.GeminiAPIKey,
			cfg.GeminiAPIBaseURL,
			modelName,
			cfg.GeminiAnalysisTimeout,
			providers.GeminiAnalysisPolicy{
				ThinkingLevel:  cfg.GeminiCouncilThinkingLevel,
				ThinkingBudget: cfg.GeminiCouncilThinkingBudget,
			},
		)
		return criticBootstrap{Analyzer: analyzer, ProviderName: analyzer.Name(), ModelName: modelName}
	case "deepseek":
		if strings.TrimSpace(cfg.DeepSeekAPIKey) == "" {
			return fallbackBootstrap("critic provider deepseek could not be built: missing DEEPSEEK_API_KEY")
		}
		modelName := strings.TrimSpace(cfg.CriticModel)
		if modelName == "" {
			modelName = strings.TrimSpace(cfg.DeepSeekStrategicModel)
		}
		analyzer := providers.NewDeepSeekAnalysisProvider(
			cfg.DeepSeekAPIKey,
			cfg.DeepSeekAPIBaseURL,
			modelName,
			cfg.DeepSeekAnalysisTimeout,
			providers.OpenAIAnalysisPolicy{ReviewerReasoningEffort: cfg.OpenAIReviewerReasoningEffort},
		)
		return criticBootstrap{Analyzer: analyzer, ProviderName: analyzer.Name(), ModelName: modelName}
	case "kimi":
		if strings.TrimSpace(cfg.KimiAPIKey) == "" {
			return fallbackBootstrap("critic provider kimi could not be built: missing KIMI_API_KEY")
		}
		modelName := strings.TrimSpace(cfg.CriticModel)
		if modelName == "" {
			modelName = strings.TrimSpace(cfg.KimiStrategicModel)
		}
		analyzer := providers.NewKimiAnalysisProvider(
			cfg.KimiAPIKey,
			cfg.KimiAPIBaseURL,
			modelName,
			cfg.KimiAnalysisTimeout,
			providers.OpenAIAnalysisPolicy{ReviewerReasoningEffort: cfg.OpenAIReviewerReasoningEffort},
		)
		return criticBootstrap{Analyzer: analyzer, ProviderName: analyzer.Name(), ModelName: modelName}
	default:
		return fallbackBootstrap(fmt.Sprintf("critic provider %q is not supported", providerName))
	}
}

func buildDiscoverySourceSyncer(logger *slog.Logger, researchStore *research.Store, cfg config.Config) *discoverysources.Service {
	sources := make([]discoverysources.Source, 0, 8)
	defaultRequests := map[string]discoverysources.DiscoverRequest{}

	if cfg.EnableOpenAlexDiscovery {
		sources = append(sources, openalex.NewClient(cfg.OpenAlexAPIURL, cfg.OpenAlexHTTPTimeout))
		defaultRequests["openalex"] = discoverysources.DiscoverRequest{
			Query:      cfg.OpenAlexQuery,
			MaxResults: cfg.OpenAlexMaxResults,
		}
	}
	if cfg.EnableSemanticScholarDiscovery {
		sources = append(sources, semanticscholar.NewClient(cfg.SemanticScholarAPIURL, cfg.SemanticScholarAPIKey, cfg.SemanticScholarHTTPTimeout))
		defaultRequests["semanticscholar"] = discoverysources.DiscoverRequest{
			Query:      cfg.SemanticScholarQuery,
			MaxResults: cfg.SemanticScholarMaxResults,
		}
	}
	if cfg.EnablePapersWithCodeDiscovery {
		sources = append(sources, paperswithcode.NewClient(cfg.PapersWithCodeAPIURL, cfg.PapersWithCodeHTTPTimeout))
		defaultRequests["paperswithcode"] = discoverysources.DiscoverRequest{
			Query:      cfg.PapersWithCodeQuery,
			MaxResults: cfg.PapersWithCodeMaxResults,
		}
	}
	if cfg.EnableGitHubDiscovery {
		sources = append(sources, githubsource.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken, cfg.GitHubHTTPTimeout))
		defaultRequests["github"] = discoverysources.DiscoverRequest{
			Query:      cfg.GitHubQuery,
			MaxResults: cfg.GitHubMaxResults,
		}
	}
	if cfg.EnableHuggingFaceDiscovery {
		sources = append(sources, huggingface.NewClient(cfg.HuggingFaceAPIURL, cfg.HuggingFaceToken, cfg.HuggingFaceHTTPTimeout))
		defaultRequests["huggingface"] = discoverysources.DiscoverRequest{
			Query:               cfg.HuggingFaceQuery,
			MaxResults:          cfg.HuggingFaceMaxResults,
			DisableDefaultSince: true,
		}
	}
	if cfg.EnableReleaseFeedsDiscovery {
		sources = append(sources, releasefeeds.NewClient(cfg.ReleaseFeedsHTTPTimeout))
		defaultRequests["releasefeeds"] = discoverysources.DiscoverRequest{
			Query:      cfg.ReleaseFeedsQuery,
			MaxResults: cfg.ReleaseFeedsMaxResults,
		}
	}
	if cfg.EnableWebDiscovery {
		sources = append(sources, websearch.NewClient(
			cfg.BrowserUsePythonBin,
			cfg.BrowserUseWorkerPath,
			cfg.BrowserUseSearchEngine,
			cfg.BrowserUseAllowlistProfilePath,
			cfg.BrowserUseAuthProfileDir,
			cfg.BrowserUseTaskTimeout,
			cfg.BrowserUseMaxPagesPerTask,
		))
		defaultRequests["websearch"] = discoverysources.DiscoverRequest{
			Query:               cfg.WebSearchQuery,
			MaxResults:          cfg.WebSearchMaxResults,
			RunMode:             "interactive_web",
			DisableDefaultSince: true,
			SearchEngine:        cfg.BrowserUseSearchEngine,
			AuthProfile:         cfg.BrowserUseAuthProfileDir,
			AllowlistProfile:    cfg.BrowserUseAllowlistProfilePath,
			MaxPages:            cfg.BrowserUseMaxPagesPerTask,
		}
	}
	if cfg.EnableSocialNewsDiscovery {
		sources = append(sources, socialnews.NewClient(
			cfg.BrowserUsePythonBin,
			cfg.BrowserUseWorkerPath,
			cfg.BrowserUseSearchEngine,
			cfg.BrowserUseTaskTimeout,
			cfg.BrowserUseMaxPagesPerTask,
		))
		defaultRequests["socialnews"] = discoverysources.DiscoverRequest{
			Query:               cfg.SocialNewsQuery,
			MaxResults:          cfg.SocialNewsMaxResults,
			RunMode:             "interactive_web",
			DisableDefaultSince: true,
			SearchEngine:        cfg.BrowserUseSearchEngine,
			MaxPages:            cfg.BrowserUseMaxPagesPerTask,
		}
	}
	if len(sources) == 0 {
		return nil
	}

	return discoverysources.NewService(logger, researchStore, "paper", "ai_ml", cfg.DiscoveryTopicShards, defaultRequests, sources...)
}

func newCouncilService(logger *slog.Logger, researchStore *research.Store, cfg config.Config) *council.Service {
	members, configurationError := buildCouncilMembers(cfg)
	return council.NewService(logger, researchStore, members...).
		WithProviderPolicy(3).
		WithConfigurationError(configurationError)
}

func newStrategicService(logger *slog.Logger, researchStore *research.Store, cfg config.Config) *strategic.Service {
	members, configurationError := buildStrategicMembers(cfg)
	return strategic.NewService(logger, researchStore, strategic.Config{
		PrimaryAxisWeight:     cfg.StrategicPrimaryAxisWeight,
		DisagreementThreshold: cfg.StrategicDisagreementThreshold,
	}, members...).WithProviderPolicy(5).WithConfigurationError(configurationError)
}

func buildCouncilMembers(cfg config.Config) ([]council.Member, string) {
	members := make([]council.Member, 0, 3)
	missing := make([]string, 0, 3)

	if cfg.OpenAIAPIKey == "" {
		missing = append(missing, "openai")
	} else {
		members = append(members, council.Member{
			Role:        "council_chair",
			PrimaryAxis: "governance",
			Analyzer: providers.NewNamedOpenAIAnalysisProvider(
				"openai-council-chair",
				cfg.OpenAIAPIKey,
				cfg.OpenAIAPIBaseURL,
				cfg.OpenAICouncilPrimaryModel,
				cfg.OpenAIAnalysisTimeout,
				providers.OpenAIAnalysisPolicy{
					ReviewerReasoningEffort:  cfg.OpenAICouncilPrimaryReasoning,
					ScoutReasoningEffort:     cfg.OpenAIScoutReasoningEffort,
					ArchitectReasoningEffort: cfg.OpenAIArchitectReasoningEffort,
				},
			),
		})
	}

	if cfg.AnthropicAPIKey == "" {
		missing = append(missing, "anthropic")
	} else {
		members = append(members, council.Member{
			Role:        "contrarian_councilor",
			PrimaryAxis: "failure_modes",
			Analyzer: providers.NewNamedAnthropicAnalysisProvider(
				"anthropic-council-contrarian",
				cfg.AnthropicAPIKey,
				cfg.AnthropicAPIBaseURL,
				cfg.AnthropicCouncilModel,
				cfg.AnthropicAnalysisTimeout,
				providers.AnthropicAnalysisPolicy{
					ThinkingType:   cfg.AnthropicCouncilThinkingType,
					ThinkingEffort: cfg.AnthropicCouncilThinkingEffort,
					ThinkingBudget: cfg.AnthropicCouncilThinkingBudget,
				},
			),
		})
	}

	if cfg.GeminiAPIKey == "" {
		missing = append(missing, "gemini")
	} else {
		members = append(members, council.Member{
			Role:        "resource_governor",
			PrimaryAxis: "resource_allocation",
			Analyzer: providers.NewNamedGeminiAnalysisProvider(
				"gemini-council-resource",
				cfg.GeminiAPIKey,
				cfg.GeminiAPIBaseURL,
				cfg.GeminiCouncilModel,
				cfg.GeminiAnalysisTimeout,
				providers.GeminiAnalysisPolicy{
					ThinkingLevel:  cfg.GeminiCouncilThinkingLevel,
					ThinkingBudget: cfg.GeminiCouncilThinkingBudget,
				},
			),
		})
	}

	if len(missing) == 0 {
		return members, ""
	}
	sort.Strings(missing)
	return members, "council requires distinct OpenAI, Anthropic, and Gemini providers; missing: " + strings.Join(missing, ", ")
}

func buildStrategicMembers(cfg config.Config) ([]strategic.Member, string) {
	members := make([]strategic.Member, 0, 5)
	missing := make([]string, 0, 5)

	if cfg.AnthropicAPIKey == "" {
		missing = append(missing, "anthropic")
	} else {
		members = append(members, strategic.Member{
			Role:        "novelty_evaluator",
			PrimaryAxis: "novelty",
			Analyzer: providers.NewAnthropicAnalysisProvider(
				cfg.AnthropicAPIKey,
				cfg.AnthropicAPIBaseURL,
				cfg.AnthropicCouncilModel,
				cfg.AnthropicAnalysisTimeout,
				providers.AnthropicAnalysisPolicy{
					ThinkingType:   cfg.AnthropicCouncilThinkingType,
					ThinkingEffort: cfg.AnthropicCouncilThinkingEffort,
					ThinkingBudget: cfg.AnthropicCouncilThinkingBudget,
				},
			),
		})
	}

	if cfg.GeminiAPIKey == "" {
		missing = append(missing, "gemini")
	} else {
		members = append(members, strategic.Member{
			Role:        "pragmatist",
			PrimaryAxis: "pragmatism",
			Analyzer: providers.NewGeminiAnalysisProvider(
				cfg.GeminiAPIKey,
				cfg.GeminiAPIBaseURL,
				cfg.GeminiCouncilModel,
				cfg.GeminiAnalysisTimeout,
				providers.GeminiAnalysisPolicy{
					ThinkingLevel:  cfg.GeminiCouncilThinkingLevel,
					ThinkingBudget: cfg.GeminiCouncilThinkingBudget,
				},
			),
		})
	}

	if cfg.KimiAPIKey == "" {
		missing = append(missing, "kimi")
	} else {
		members = append(members, strategic.Member{
			Role:        "bridge_builder",
			PrimaryAxis: "bridge_potential",
			Analyzer: providers.NewKimiAnalysisProvider(
				cfg.KimiAPIKey,
				cfg.KimiAPIBaseURL,
				cfg.KimiStrategicModel,
				cfg.KimiAnalysisTimeout,
				providers.OpenAIAnalysisPolicy{
					ReviewerReasoningEffort: cfg.OpenAIReviewerReasoningEffort,
				},
			),
		})
	}

	if cfg.DeepSeekAPIKey == "" {
		missing = append(missing, "deepseek")
	} else {
		members = append(members, strategic.Member{
			Role:        "skeptic",
			PrimaryAxis: "skepticism",
			Analyzer: providers.NewDeepSeekAnalysisProvider(
				cfg.DeepSeekAPIKey,
				cfg.DeepSeekAPIBaseURL,
				cfg.DeepSeekStrategicModel,
				cfg.DeepSeekAnalysisTimeout,
				providers.OpenAIAnalysisPolicy{
					ReviewerReasoningEffort: cfg.OpenAIReviewerReasoningEffort,
				},
			),
		})
	}

	if cfg.OpenAIAPIKey == "" {
		missing = append(missing, "openai")
	} else {
		members = append(members, strategic.Member{
			Role:        "strategist",
			PrimaryAxis: "strategy",
			Analyzer: providers.NewNamedOpenAIAnalysisProvider(
				"openai-strategist",
				cfg.OpenAIAPIKey,
				cfg.OpenAIAPIBaseURL,
				cfg.OpenAICouncilPrimaryModel,
				cfg.OpenAIAnalysisTimeout,
				providers.OpenAIAnalysisPolicy{
					ReviewerReasoningEffort: cfg.OpenAICouncilPrimaryReasoning,
				},
			),
		})
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		return members, "missing strategic council providers: " + strings.Join(missing, ", ")
	}
	return members, ""
}

func (a *App) Run(ctx context.Context) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	var backgroundWG sync.WaitGroup

	for _, job := range a.backgroundJobs {
		job := job
		backgroundWG.Add(1)
		go func() {
			defer backgroundWG.Done()
			job(ctx)
		}()
	}

	go func() {
		a.logger.Info("starting http server", "addr", a.server.Addr)

		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}

		errCh <- nil
	}()

	select {
	case err := <-errCh:
		stop()
		backgroundWG.Wait()
		if shutdownErr := a.shutdown(context.Background()); shutdownErr != nil {
			if err != nil {
				return fmt.Errorf("%w (shutdown: %v)", err, shutdownErr)
			}
			return shutdownErr
		}
		return err
	case <-ctx.Done():
		a.logger.Info("shutdown signal received")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
		defer cancel()

		if err := a.server.Shutdown(shutdownCtx); err != nil {
			backgroundWG.Wait()
			if shutdownErr := a.shutdown(context.Background()); shutdownErr != nil {
				return fmt.Errorf("%w (shutdown: %v)", err, shutdownErr)
			}
			return err
		}

		backgroundWG.Wait()

		if err := a.shutdown(context.Background()); err != nil {
			return err
		}

		return <-errCh
	}
}

func (a *App) shutdown(ctx context.Context) error {
	var firstErr error

	if a != nil && a.engineerRuntime != nil {
		if err := a.engineerRuntime.Stop(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if a != nil && a.db != nil {
		a.db.Close()
	}

	return firstErr
}
