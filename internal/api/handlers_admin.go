package api

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/live"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "autolab",
		"status":  "ok",
		"version": "dev",
		"docs": map[string]string{
			"spec":                  "automated-research-lab-spec.md",
			"implementation_plan":   "automated-research-lab-implementation-plan.md",
			"technical_design":      "automated-research-lab-technical-design.md",
			"current_api_namespace": "/api/v1",
		},
	})
}

// RecordClientError logs client-side rendering errors forwarded by the
// frontend ErrorBoundary. We accept the payload, log it via slog (so it
// lands in server logs and can be piped to any real telemetry backend),
// and return 204. Never errors — telemetry should be best-effort from the
// client's perspective.
func (h *Handler) RecordClientError(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Type  string `json:"type"`
		Route string `json:"route"`
		Error struct {
			Name    string `json:"name"`
			Message string `json:"message"`
			Stack   string `json:"stack,omitempty"`
		} `json:"error"`
		UserAgent      string `json:"user_agent"`
		At             string `json:"at"`
		ComponentStack string `json:"component_stack,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		// Silently accept — we don't want a malformed client payload to
		// surface as an error on the client; the goal is to capture what we
		// can and move on.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.logger.Error("client error reported",
		"route", payload.Route,
		"error_name", payload.Error.Name,
		"error_message", redactSecrets(payload.Error.Message),
		"error_stack", redactSecrets(payload.Error.Stack),
		"user_agent", payload.UserAgent,
		"at", payload.At,
		"component_stack", redactSecrets(payload.ComponentStack),
	)
	w.WriteHeader(http.StatusNoContent)
}

// redactSecrets scrubs obvious credential patterns before log emission so
// frontend telemetry can't leak tokens or API keys that slipped into an
// error message or stack trace. Coverage is deliberately broad, not
// exhaustive — callers should keep adding patterns as new leakage paths
// surface.
var secretRedactPatterns = []*regexp.Regexp{
	// Authorization: Bearer <jwt>. Pattern first so the bearer token is
	// redacted in full, not just the "Authorization: Bearer" prefix.
	regexp.MustCompile(`(?i)authorization\s*[:=]\s*bearer\s+[A-Za-z0-9\-._~+/=]+`),
	// Bearer headers that appear on their own.
	regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9\-._~+/=]{12,}`),
	// Quoted-value assignments: `password="..."` or `api_key="..."`.
	regexp.MustCompile(`(?i)(authorization|api[_-]?key|password|secret|token)\s*[:=]\s*"[^"]*"`),
	// Typed-value assignments (unquoted): `token=...`, `api_key: ...`.
	regexp.MustCompile(`(?i)(authorization|api[_-]?key|password|secret|token)\s*[:=]\s*[^\s&"',;)]+`),
	// Our own dev-token prefix (defence in depth if it ever lands in a message).
	regexp.MustCompile(`dev-operator-token-[A-Za-z0-9]{8,}`),
}

func redactSecrets(input string) string {
	if input == "" {
		return input
	}
	out := input
	for _, re := range secretRedactPatterns {
		out = re.ReplaceAllString(out, "[REDACTED]")
	}
	return out
}

// overviewCacheInvalidateTopics lists the broker topics whose events should
// invalidate the /control-plane/overview TTL cache immediately instead of
// waiting for the 15s TTL. Anything that affects the dashboard's aggregation
// belongs here.
var overviewCacheInvalidateTopics = map[string]struct{}{
	"control-plane": {},
	"proposals":     {},
	"experiments":   {},
	"jobs":          {},
	"discovery":     {},
	"manifests":     {},
	"reports":       {},
	"council":       {},
}

// StartOverviewCacheInvalidator subscribes to the live broker and invalidates
// the overview cache on every event whose topics overlap
// overviewCacheInvalidateTopics. The goroutine exits when ctx is cancelled.
func (h *Handler) StartOverviewCacheInvalidator(ctx context.Context, broker *live.Broker) {
	if h == nil || h.overviewCache == nil || broker == nil {
		return
	}
	_, ch, unsubscribe := broker.Subscribe()
	go func() {
		defer unsubscribe()
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-ch:
				if !ok {
					return
				}
				for _, topic := range event.Topics {
					if _, matched := overviewCacheInvalidateTopics[topic]; matched {
						h.overviewCache.Invalidate()
						break
					}
				}
			}
		}
	}()
}

// LiveStats returns broker observability counters (subscribers, total
// events published, total events dropped on buffer overflow, plus a
// per-subscriber snapshot). Surfaced on the /admin namespace because this
// is operator-only diagnostic data.
func (h *Handler) LiveStats(w http.ResponseWriter, r *http.Request) {
	if h.live == nil {
		writeError(w, http.StatusServiceUnavailable, "live_broker_unavailable",
			"Live broker is not configured on this server.")
		return
	}
	writeJSON(w, http.StatusOK, h.live.Stats())
}

// AdminMetrics exposes a point-in-time operator diagnostic snapshot:
// queue depth by workflow_kind, LLM token windows (1h/24h/7d), latency
// percentiles per provider over the last 24h, experiment cost windows
// (24h/7d), and Critic revise-rate health. No admin-token gate: diagnostic
// surface, mirrors LiveStats.
func (h *Handler) AdminMetrics(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}
	metrics, err := h.research.GetControlPlaneMetrics(r.Context())
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.logCriticReviseRateAlert(metrics)
	writeJSON(w, http.StatusOK, metrics)
}

func (h *Handler) logCriticReviseRateAlert(metrics research.ControlPlaneMetrics) {
	if h == nil || h.logger == nil || h.criticReviseRateAlert <= 0 || metrics.CriticReviewCount24h < 10 {
		return
	}
	if metrics.CriticReviseRate24h >= h.criticReviseRateAlert {
		return
	}
	h.logger.Warn("critic revise-rate below threshold",
		"rate", metrics.CriticReviseRate24h,
		"count", metrics.CriticReviewCount24h,
		"threshold", h.criticReviseRateAlert,
	)
}

func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}

func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	if h.readyCheck == nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.readyCheck(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}
