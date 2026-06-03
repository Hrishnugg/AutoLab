package httpserver

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/Hrishnugg/AutoLab/internal/api"
)

// RouterOptions configures NewRouter. A zero value is valid and means the
// same as legacy behavior (no admin-token protection), used by tests.
type RouterOptions struct {
	Timeout      time.Duration
	AdminToken   string
	MCPHandler   http.Handler
	MCPMountPath string
}

// requireAdminToken gates write requests to /admin/* by resolving the
// X-Operator-Token header against (1) operator_tokens rows in the DB and
// (2) the OPERATOR_ADMIN_TOKEN env fallback. On success it threads the
// resolved operator name onto the request context via api.WithOperatorName
// so handlers can attribute audit events to the real operator.
//
// The DB path is optional (pool may be nil in tests) — validator falls
// through to the env fallback cleanly. If neither path is configured
// (no DB + no env token), admin routes fail closed with 503.
func requireAdminToken(handler *api.Handler, envToken string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if envToken == "" && handler == nil {
				writeRouterError(w, http.StatusServiceUnavailable,
					"admin_token_not_configured",
					"No admin-token auth path configured; admin routes are disabled.")
				return
			}
			presented := r.Header.Get("X-Operator-Token")
			name, ok := handler.ValidateOperatorToken(r.Context(), presented, envToken)
			if !ok {
				writeRouterError(w, http.StatusUnauthorized,
					"invalid_admin_token",
					"Missing or invalid X-Operator-Token header.")
				return
			}
			ctx := api.WithOperatorName(r.Context(), name)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// writeRouterError mirrors internal/api/errors.go writeError; kept local to
// avoid an import cycle (httpserver already imports api for handler types).
func writeRouterError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code":    code,
		"message": message,
		"error":   code,
	})
}

// NewRouter builds the HTTP router with default options. Kept for backward
// compatibility with tests.
func NewRouter(handler *api.Handler, timeout time.Duration) http.Handler {
	return NewRouterWithOptions(handler, RouterOptions{Timeout: timeout})
}

// NewRouterWithOptions is the preferred constructor and accepts the admin
// token alongside the timeout.
func NewRouterWithOptions(handler *api.Handler, opts RouterOptions) http.Handler {
	timeout := opts.Timeout
	adminToken := opts.AdminToken
	router := chi.NewRouter()

	router.Use(cors.Handler(cors.Options{
		AllowOriginFunc: func(r *http.Request, origin string) bool {
			parsed, err := url.Parse(origin)
			if err != nil {
				return false
			}

			host := strings.Trim(parsed.Hostname(), "[]")
			return host == "localhost" || host == "127.0.0.1" || host == "::1"
		},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	if timeout <= 0 {
		timeout = 15 * time.Minute
	}

	router.Get("/", handler.Index)
	router.Get("/healthz", handler.Healthz)
	router.Get("/readyz", handler.Readyz)

	if opts.MCPHandler != nil {
		router.Mount(normalizeMountPath(opts.MCPMountPath), opts.MCPHandler)
	}

	router.Route("/api/v1", func(r chi.Router) {
		r.Get("/ws", handler.LiveWebSocket)
		r.Group(func(r chi.Router) {
			r.Use(middleware.Timeout(timeout))

			r.Get("/research-items", handler.ListResearchItems)
			r.Get("/discovery/batches/{id}", handler.GetDiscoveryBatch)
			r.Get("/discovery/directions", handler.ListDiscoveryDirectionWatches)
			r.Get("/discovery/directions/{direction_key}/plans", handler.ListDiscoveryDirectionPlans)
			r.Get("/discovery/directions/{direction_key}", handler.GetDiscoveryDirectionDetail)
			r.Get("/discovery/plans/{id}", handler.GetDiscoveryDirectionPlan)
			r.Get("/discovery/tasks", handler.ListDiscoveryTasks)
			r.Get("/discovery/tasks/{id}", handler.GetDiscoveryTask)
			r.Get("/scout/findings", handler.ListScoutFindings)
			r.Get("/scout/evidence", handler.ListScoutEvidence)
			r.Get("/threads", handler.ListThreads)
			r.Get("/threads/{id}", handler.GetThreadDetail)
			r.Get("/threads/{id}/programs", handler.ListThreadPrograms)
			r.Get("/threads/{id}/backlog", handler.ListThreadBacklog)
			r.Get("/proposals", handler.ListProposals)
			r.Get("/proposals/{id}", handler.GetProposalDetail)
			r.Get("/reports", handler.ListReports)
			r.Get("/proposal-reviews", handler.ListProposalReviews)
			r.Get("/council/escalations", handler.ListCouncilEscalations)
			r.Get("/council/votes", handler.ListCouncilVotes)
			r.Get("/strategic-council/sessions", handler.ListStrategicCouncilSessions)
			r.Get("/strategic-council/sessions/{id}", handler.GetStrategicCouncilSession)
			r.Get("/strategic-council/votes", handler.ListStrategicCouncilVotes)
			r.Get("/allocations/threads", handler.ListThreadAllocations)
			r.Get("/allocations/policy", handler.GetAllocationPolicy)
			r.Get("/control-plane/overview", handler.GetControlPlaneOverview)
			r.Get("/taste/comparisons", handler.ListTasteComparisons)
			r.Get("/taste/comparisons/{id}", handler.GetTasteComparison)
			r.Get("/taste/backtests", handler.ListTasteBacktests)
			r.Get("/taste/backtests/{id}", handler.GetTasteBacktest)
			r.Get("/taste/diagnostics", handler.GetTasteDiagnostics)
			r.Get("/taste/metrics", handler.ListTasteMetrics)
			r.Get("/taste/convergence", handler.ListTasteConvergence)
			r.Get("/taste/internal-consistency", handler.ListTasteInternalConsistency)
			r.Get("/taste/outcomes", handler.ListTasteOutcomes)
			r.Get("/taste/threads", handler.ListTasteThreads)
			r.Get("/taste/portfolio", handler.GetTastePortfolio)
			r.Get("/jobs", handler.ListJobs)
			r.Get("/jobs/{id}", handler.GetJob)
			r.Get("/llm-runs", handler.ListLLMRuns)
			r.Get("/llm-runs/{id}", handler.GetLLMRun)
			r.Get("/prompt-versions", handler.ListPromptVersions)
			r.Get("/artifacts", handler.ListArtifacts)
			r.Get("/artifacts/{id}", handler.GetArtifact)
			r.Get("/artifacts/{id}/content", handler.GetArtifactContent)
			r.Get("/audit-events", handler.ListAuditEvents)
			r.Get("/experiments", handler.ListExperiments)
			r.Get("/experiments/{id}", handler.GetExperiment)
			r.Get("/experiments/{id}/engineer-session", handler.GetEngineerSessionForExperiment)
			r.Get("/engineer-sessions", handler.ListEngineerSessions)
			r.Get("/engineer-sessions/{sessionId}", handler.GetEngineerSession)
			r.Get("/engineer-sessions/{sessionId}/iterations", handler.ListEngineerIterationsForSession)
			r.Get("/engineer-iterations/{iterationId}/critic-reviews", handler.ListCriticReviewsForIteration)
			r.Get("/engineer-iterations/{iterationId}/tool-calls", handler.ListEngineerToolCallsForIteration)
			r.Get("/discovery", handler.ListDiscoveryEntries)
			r.Get("/memory/search", handler.SearchMemory)
			r.Get("/manifests", handler.ListManifests)
			r.Get("/manifests/current", handler.CurrentManifest)
			r.Get("/manifests/{id}", handler.GetManifest)
			r.Get("/threads/{id}/manifest", handler.GetThreadManifest)
			r.Get("/proposals/{id}/manifest", handler.GetProposalManifest)
			r.Post("/client-errors", handler.RecordClientError)
			r.Get("/admin/live-stats", handler.LiveStats)
			r.Get("/admin/metrics", handler.AdminMetrics)

			// Admin writes auth via either (a) a per-operator token stored
			// in operator_tokens or (b) the OPERATOR_ADMIN_TOKEN env var
			// (bootstrap / break-glass). The middleware threads the
			// resolved operator name onto the request context so audit
			// events can attribute actions.
			//
			// The adminToken env var is the gate for whether the
			// middleware is installed at all — when empty, admin routes
			// stay open for backward compat with tests and dev-without-env
			// setups. Deployments that want DB-only tokens should still
			// set OPERATOR_ADMIN_TOKEN to a break-glass value.
			r.Group(func(r chi.Router) {
				if adminToken != "" {
					r.Use(requireAdminToken(handler, adminToken))
				}
				r.Post("/experiments/{id}/cancel", handler.CancelExperiment)
				r.Post("/experiments/{id}/pause", handler.PauseExperiment)
				r.Post("/experiments/{id}/rerun", handler.RerunExperiment)
				r.Post("/admin/ingest/arxiv", handler.TriggerArxivIngest)
				r.Post("/admin/discovery/sync", handler.TriggerDiscoverySync)
				r.Post("/admin/discovery/directions/{direction_key}/status", handler.UpdateDiscoveryDirectionWatchStatus)
				r.Post("/admin/scout/run", handler.RunScout)
				r.Post("/admin/architect/run", handler.RunArchitect)
				r.Post("/admin/architect/threads/run", handler.RunArchitectThreadPlan)
				r.Post("/admin/review/run", handler.RunReview)
				r.Post("/admin/council/run", handler.RunCouncil)
				r.Post("/admin/council/escalations/{id}/resolve", handler.ResolveCouncilEscalation)
				r.Post("/admin/strategic-council/run", handler.RunStrategicCouncil)
				r.Post("/admin/strategic-council/sessions/{id}/resolve", handler.ResolveStrategicCouncilSession)
				r.Post("/admin/allocations/policy", handler.UpdateAllocationPolicy)
				r.Put("/admin/allocations/threads/{id}/override", handler.PutThreadAllocationOverride)
				r.Delete("/admin/allocations/threads/{id}/override", handler.DeleteThreadAllocationOverride)
				r.Post("/admin/threads/{id}/replan", handler.ReplanThread)
				r.Post("/admin/engineer/dispatch", handler.RunEngineerDispatch)
				r.Post("/admin/engineer/sync", handler.RunEngineerSync)
				r.Post("/admin/chronicler/run", handler.RunChronicler)
				r.Post("/admin/taste/backtest", handler.RunTasteBacktest)
				r.Post("/admin/taste/compare", handler.RunTasteComparison)
				r.Post("/admin/taste/convergence/run", handler.RunTasteConvergence)
				r.Post("/admin/taste/outcomes/backfill", handler.RunTasteOutcomeBackfill)
				r.Post("/admin/taste/internal-consistency/run", handler.RunTasteInternalConsistency)
				r.Post("/admin/manifests/rebuild", handler.RebuildManifest)
				r.Post("/admin/memory/embed", handler.RunMemoryEmbedding)
				r.Post("/admin/proposals/{id}/approve", handler.ApproveProposal)
				r.Post("/admin/research-items/{id}/hydrate-full-text", handler.HydrateResearchItemFullText)
				r.Get("/admin/tokens", handler.ListAdminTokens)
				r.Post("/admin/tokens", handler.IssueAdminToken)
				r.Post("/admin/tokens/{id}/revoke", handler.RevokeAdminToken)
			})
		})
	})

	return router
}

func normalizeMountPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/api/v1/mcp/engineer"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}
