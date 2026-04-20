package mcpserver

import (
	"context"
	"net/http"
	"strings"
)

type sessionKey struct{}

type SessionContext struct {
	SessionID string `json:"session_id,omitempty"`
	Token     string `json:"token,omitempty"`
}

func WithSession(ctx context.Context, sc SessionContext) context.Context {
	return context.WithValue(ctx, sessionKey{}, sc)
}

func SessionFromContext(ctx context.Context) (SessionContext, bool) {
	value, ok := ctx.Value(sessionKey{}).(SessionContext)
	return value, ok
}

func contextFunc(ctx context.Context, r *http.Request) context.Context {
	return WithSession(ctx, sessionFromRequest(r))
}

func sessionFromRequest(r *http.Request) SessionContext {
	sc := SessionContext{}
	if r == nil {
		return sc
	}
	raw := strings.TrimSpace(r.Header.Get("Authorization"))
	if raw == "" {
		return sc
	}
	if strings.HasPrefix(raw, "Bearer ") {
		sc.Token = strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
	}
	if sc.Token == "" {
		return sc
	}
	parts := strings.SplitN(sc.Token, ":", 3)
	if len(parts) == 3 && parts[0] == "session" && strings.TrimSpace(parts[1]) != "" && strings.TrimSpace(parts[2]) != "" {
		sc.SessionID = strings.TrimSpace(parts[1])
	}
	return sc
}
