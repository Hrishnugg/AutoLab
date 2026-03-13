package httpserver

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Hrishnugg/AutoLab/internal/api"
)

func NewRouter(handler *api.Handler) http.Handler {
	router := chi.NewRouter()

	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	router.Use(middleware.Timeout(60 * time.Second))

	router.Get("/", handler.Index)
	router.Get("/healthz", handler.Healthz)
	router.Get("/readyz", handler.Readyz)

	router.Route("/api/v1", func(r chi.Router) {
		r.Get("/research-items", handler.ListResearchItems)
		r.Get("/scout/findings", handler.ListScoutFindings)
		r.Get("/threads", handler.ListThreads)
		r.Get("/proposals", handler.ListProposals)
		r.Get("/experiments", handler.ListExperiments)
		r.Get("/manifests/current", handler.CurrentManifest)
		r.Post("/admin/ingest/arxiv", handler.TriggerArxivIngest)
		r.Post("/admin/scout/run", handler.RunScout)
		r.Post("/admin/research-items/{id}/hydrate-full-text", handler.HydrateResearchItemFullText)
	})

	return router
}
