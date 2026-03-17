package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Hrishnugg/AutoLab/internal/api"
	"github.com/Hrishnugg/AutoLab/internal/automation"
	"github.com/Hrishnugg/AutoLab/internal/config"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources/openalex"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/fulltext"
	"github.com/Hrishnugg/AutoLab/internal/httpserver"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/ingest/arxiv"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/postgres"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/reviewer"
	"github.com/Hrishnugg/AutoLab/internal/scout"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

type App struct {
	cfg            config.Config
	logger         *slog.Logger
	db             *pgxpool.Pool
	server         *http.Server
	backgroundJobs []func(context.Context)
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*App, error) {
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	var arxivSyncer ingest.ArxivSyncer
	var fullTextHydrator fulltext.Hydrator
	var researchStore *research.Store
	var discoverySourceSyncer discoverysources.DefaultSyncer
	var scoutRunner scout.Runner
	var architectRunner architect.Runner
	var reviewerRunner reviewer.Runner
	var engineerDispatcher engineer.Dispatcher
	var engineerSyncer engineer.Syncer
	var engineerReader engineer.Reader
	var engineerController engineer.Controller
	var chroniclerRunner chronicler.Runner
	var manifestRebuilder manifests.Rebuilder
	var memoryEmbedder memory.Embedder
	var memorySearcher memory.Searcher
	var jobManager *jobs.Manager
	backgroundJobs := make([]func(context.Context), 0)
	if db != nil {
		researchStore = research.NewStore(db)
		artifactStore := storage.NewLocalStore(cfg.ArtifactsDir)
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
					ScoutMaxOutputTokens:     cfg.OpenAIScoutMaxOutputTokens,
					ArchitectMaxOutputTokens: cfg.OpenAIArchitectMaxOutputTokens,
					ReviewerMaxOutputTokens:  cfg.OpenAIReviewerMaxOutputTokens,
				},
			))
		}
		analysisRegistry := providers.NewAnalysisRegistry(analysisProviders...)
		providerRegistry := providers.NewRegistry(
			providers.NewMockProvider(),
			providers.NewLocalPythonProvider(cfg.LocalPythonBin, cfg.LocalExecTimeout),
			providers.NewModalProvider(providers.ModalConfig{
				TokenID:     cfg.ModalTokenID,
				TokenSecret: cfg.ModalTokenSecret,
				Environment: cfg.ModalEnvironment,
				AppName:     cfg.ModalAppName,
				BaseImage:   cfg.ModalBaseImage,
				CPU:         cfg.ModalCPU,
				MemoryMiB:   cfg.ModalMemoryMiB,
			}),
		)
		analysisProvider, err := analysisRegistry.Get(cfg.DefaultAnalysisProvider)
		if err != nil {
			return nil, err
		}
		arxivClient := arxiv.NewClient(cfg.ArxivAPIURL, cfg.ArxivHTTPTimeout)
		arxivSyncer = ingest.NewService(
			logger,
			arxivClient,
			researchStore,
			cfg.ArxivCategories,
			cfg.ArxivMaxResults,
		)
		fullTextHydrator = fulltext.NewService(
			logger,
			researchStore,
			artifactStore,
			cfg.PDFHTTPTimeout,
			cfg.PDFMaxBytes,
		)
		scoutRunner = scout.NewService(logger, researchStore, analysisProvider)
		architectRunner = architect.NewService(logger, researchStore, analysisProvider)
		reviewerRunner = reviewer.NewService(logger, researchStore, analysisProvider)
		engineerService := engineer.NewService(logger, researchStore, providerRegistry, artifactStore, engineer.ServiceConfig{
			WorkspacesDir:                cfg.WorkspacesDir,
			DefaultProvider:              cfg.DefaultComputeProvider,
			DefaultModalBaseImage:        cfg.ModalBaseImage,
			DefaultNetworkPolicy:         engineer.NetworkPolicyRestricted,
			LocalExecTimeout:             cfg.LocalExecTimeout,
			LocalPromotionMaxRuntime:     cfg.LocalPromotionMaxRuntime,
			LocalPromotionMaxBudgetCents: cfg.LocalPromotionMaxBudgetCents,
		})
		engineerDispatcher = engineerService
		engineerSyncer = engineerService
		engineerReader = engineerService
		engineerController = engineerService
		chroniclerRunner = chronicler.NewService(logger, researchStore, artifactStore)
		manifestRebuilder = manifests.NewService(logger, researchStore, artifactStore)
		memoryService := memory.NewService(researchStore)
		memoryEmbedder = memoryService
		memorySearcher = memoryService
		if cfg.EnableOpenAlexDiscovery {
			openAlexClient := openalex.NewClient(cfg.OpenAlexAPIURL, cfg.OpenAlexHTTPTimeout)
			discoverySourceSyncer = discoverysources.NewService(
				logger,
				researchStore,
				"paper",
				"ai_ml",
				map[string]discoverysources.DiscoverRequest{
					"openalex": {
						Query:      cfg.OpenAlexQuery,
						MaxResults: cfg.OpenAlexMaxResults,
					},
				},
				openAlexClient,
			)
		}
		jobManager = jobs.NewManager(logger, researchStore)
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
		backgroundJobs = append(backgroundJobs, jobManager.Run)
		if cfg.EnableBackgroundJobs {
			discoveryLoop := automation.NewDiscoveryLoop(
				logger,
				arxivSyncer,
				discoverySourceSyncer,
				scoutRunner,
				architectRunner,
				engineerDispatcher,
				engineerSyncer,
				chroniclerRunner,
				manifestRebuilder,
				memoryEmbedder,
				cfg.DiscoveryInterval,
				cfg.DiscoveryRunOnStartup,
				cfg.ScoutRunLimit,
				cfg.ArchitectRunLimit,
				cfg.EngineerDispatchLimit,
				cfg.EngineerSyncLimit,
				cfg.MemoryEmbedLimit,
			)
			backgroundJobs = append(backgroundJobs, discoveryLoop.Run)
		}
	}

	handler := api.NewHandler(logger, func(ctx context.Context) error {
		return postgres.Ready(ctx, db)
	}, db, arxivSyncer, discoverySourceSyncer, fullTextHydrator, researchStore, scoutRunner, architectRunner, reviewerRunner, engineerDispatcher, engineerSyncer, engineerReader, engineerController, chroniclerRunner, manifestRebuilder, memoryEmbedder, memorySearcher, jobManager)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpserver.NewRouter(handler, cfg.HTTPRequestTimeout),
		ReadHeaderTimeout: 5 * time.Second,
	}

	return &App{
		cfg:            cfg,
		logger:         logger,
		db:             db,
		server:         server,
		backgroundJobs: backgroundJobs,
	}, nil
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
		if a.db != nil {
			a.db.Close()
		}
		return err
	case <-ctx.Done():
		a.logger.Info("shutdown signal received")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
		defer cancel()

		if err := a.server.Shutdown(shutdownCtx); err != nil {
			backgroundWG.Wait()
			if a.db != nil {
				a.db.Close()
			}
			return err
		}

		backgroundWG.Wait()

		if a.db != nil {
			a.db.Close()
		}

		return <-errCh
	}
}
