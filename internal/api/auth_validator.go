package api

import (
	"context"
	"crypto/subtle"
)

// ValidateOperatorToken resolves a presented X-Operator-Token header to an
// operator name. Order:
//  1. DB-backed operator_tokens (per-operator, revocable)
//  2. Env-fallback OPERATOR_ADMIN_TOKEN (bootstrap / break-glass)
//
// Returns ("", false) when neither path matches. The resolved name gets
// threaded onto the request context via WithOperatorName so downstream
// handlers can attribute audit events to the real operator.
//
// Called only by the admin-token middleware in internal/httpserver. The
// env token is passed through as a separate arg so the middleware doesn't
// need to import internal/config.
func (h *Handler) ValidateOperatorToken(ctx context.Context, presented, envToken string) (string, bool) {
	if presented == "" {
		return "", false
	}

	// DB path first. A valid per-operator token always wins over the env
	// fallback so audit trails name the right human.
	if h != nil && h.research != nil && h.db != nil {
		if name, ok := h.research.ValidateOperatorToken(ctx, presented); ok {
			return name, true
		}
	}

	// Env fallback. Constant-time compare against OPERATOR_ADMIN_TOKEN.
	// Resolved name is "env" so audit events can tell bootstrap/CI calls
	// apart from real-human-with-DB-token calls.
	if envToken != "" && subtle.ConstantTimeCompare([]byte(presented), []byte(envToken)) == 1 {
		return "env", true
	}

	return "", false
}

// OperatorTokenAuthConfigured reports whether the admin-token middleware has
// at least one possible validation path. It does not assert that a presented
// token is valid, only that admin routes should challenge rather than report
// a missing auth configuration.
func (h *Handler) OperatorTokenAuthConfigured(envToken string) bool {
	if envToken != "" {
		return true
	}
	return h != nil && h.research != nil && h.db != nil
}
