package mcpserver

import (
	"context"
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
	return item, nil
}
