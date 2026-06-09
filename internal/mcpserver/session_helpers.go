package mcpserver

import (
	"context"
	"crypto/subtle"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type engineerSessionContextLoader interface {
	GetEngineerSessionContext(ctx context.Context, sessionID string) (research.EngineerSessionContext, bool, error)
}

func currentEngineerSessionContext(ctx context.Context, loader engineerSessionContextLoader) (research.EngineerSessionContext, error) {
	if loader == nil {
		return research.EngineerSessionContext{}, toolError("research_store_unavailable", "research store is not configured")
	}

	sc, _ := SessionFromContext(ctx)
	if strings.TrimSpace(sc.Token) == "" {
		return research.EngineerSessionContext{}, toolError("missing_session_token", "Authorization bearer token is required")
	}
	if strings.TrimSpace(sc.SessionID) == "" {
		return research.EngineerSessionContext{}, toolError("invalid_session_token", "Authorization token must be Bearer session:<engineer_session_id>:<opaque>")
	}

	item, ok, err := loader.GetEngineerSessionContext(ctx, sc.SessionID)
	if err != nil {
		return research.EngineerSessionContext{}, toolError("session_context_lookup_failed", err.Error())
	}
	if !ok {
		return research.EngineerSessionContext{}, toolError("session_not_found", "engineer session was not found")
	}
	// Sessions created before the token hash existed have no stored hash and
	// keep the legacy session-id-only check; all new sessions get the full
	// constant-time token comparison.
	if stored := strings.TrimSpace(item.MCPTokenSHA256); stored != "" {
		presented := research.HashEngineerMCPToken(sc.Token)
		if subtle.ConstantTimeCompare([]byte(presented), []byte(stored)) != 1 {
			return research.EngineerSessionContext{}, toolError("invalid_session_token", "Authorization token does not match this engineer session")
		}
	}
	return item, nil
}
